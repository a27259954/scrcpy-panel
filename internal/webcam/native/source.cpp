#include "source.h"

#include <ks.h>
#include <ksproxy.h>

#include "frames.h"

namespace {

constexpr LONGLONG kSecond = 10'000'000;  // Media Foundation counts in 100 ns
constexpr DWORD kStreamId = 0;

// Missing from the mingw-w64 headers.
constexpr GUID kStreamCategory = {0x2939e7b8, 0xa62e, 0x4579, {0xb6, 0x74, 0xd4, 0x07, 0x3d, 0xfa, 0xbb, 0xba}};
constexpr GUID kStreamIdAttribute = {0x11bd5120, 0xd124, 0x446b, {0x88, 0xe6, 0x17, 0x06, 0x02, 0x57, 0xff, 0xf9}};
constexpr GUID kFrameServerShared = {0x1cb378e9, 0xb279, 0x41d4, {0xaf, 0x97, 0x34, 0xa2, 0x43, 0xe6, 0x83, 0x20}};
constexpr GUID kFrameSourceTypes = {0x17145fd1, 0x1b2b, 0x423c, {0x80, 0x01, 0x2b, 0x68, 0x33, 0xed, 0x35, 0x88}};
constexpr UINT32 kFrameSourceColor = 1;
constexpr GUID kPinVideoCapture = {0xfb6c4281, 0x0353, 0x11d1, {0x90, 0x5f, 0x00, 0x00, 0xc0, 0xcc, 0x16, 0xba}};
constexpr GUID kIidKsControl = {0x28f54685, 0x06fd, 0x11d2, {0xb2, 0x7a, 0x00, 0xa0, 0xc9, 0x22, 0x31, 0x96}};
constexpr GUID kIidMediaStream2 = {0xc5bc37d6, 0x75c7, 0x46a1, {0xa1, 0x32, 0x81, 0xb5, 0xf7, 0x23, 0xc2, 0x0f}};

enum StreamState { kStopped, kPaused, kRunning };  // MF_STREAM_STATE

struct IMediaStream2 : IMFMediaStream {
    virtual HRESULT STDMETHODCALLTYPE SetStreamState(StreamState state) = 0;
    virtual HRESULT STDMETHODCALLTYPE GetStreamState(StreamState* state) = 0;
};

struct Settings {
    wchar_t pipe[128];
    UINT32 width, height, fps;
};

HRESULT makeType(UINT32 w, UINT32 h, UINT32 fps, IMFMediaType** out) {
    Ptr<IMFMediaType> t;
    CHECK(MFCreateMediaType(t.put()));
    CHECK(t->SetGUID(MF_MT_MAJOR_TYPE, MFMediaType_Video));
    CHECK(t->SetGUID(MF_MT_SUBTYPE, MFVideoFormat_NV12));
    CHECK(t->SetUINT64(MF_MT_FRAME_SIZE, static_cast<UINT64>(w) << 32 | h));
    CHECK(t->SetUINT64(MF_MT_FRAME_RATE, static_cast<UINT64>(fps) << 32 | 1));
    CHECK(t->SetUINT64(MF_MT_PIXEL_ASPECT_RATIO, 1ull << 32 | 1));
    CHECK(t->SetUINT32(MF_MT_INTERLACE_MODE, MFVideoInterlace_Progressive));
    CHECK(t->SetUINT32(MF_MT_ALL_SAMPLES_INDEPENDENT, TRUE));
    CHECK(t->SetUINT32(MF_MT_FIXED_SIZE_SAMPLES, TRUE));
    CHECK(t->SetUINT32(MF_MT_SAMPLE_SIZE, nv12Size(w, h)));
    CHECK(t->SetUINT32(MF_MT_DEFAULT_STRIDE, w));
    CHECK(t->SetUINT32(MF_MT_AVG_BITRATE, nv12Size(w, h) * 8 * fps));
    CHECK(t->SetUINT32(MF_MT_VIDEO_NOMINAL_RANGE, MFNominalRange_16_235));
    CHECK(t->SetUINT32(MF_MT_YUV_MATRIX, MFVideoTransferMatrix_BT709));
    CHECK(t->SetUINT32(MF_MT_VIDEO_PRIMARIES, MFVideoPrimaries_BT709));
    CHECK(t->SetUINT32(MF_MT_TRANSFER_FUNCTION, MFVideoTransFunc_709));
    *out = t.detach();
    return S_OK;
}

HRESULT setStreamAttributes(IMFAttributes* a) {
    CHECK(a->SetGUID(kStreamCategory, kPinVideoCapture));
    CHECK(a->SetUINT32(kStreamIdAttribute, kStreamId));
    CHECK(a->SetUINT32(kFrameServerShared, 1));
    return a->SetUINT32(kFrameSourceTypes, kFrameSourceColor);
}

// The event half that sources and streams have in common.
template <class Base>
class EventSource : public Base, public RefCount {
public:
    STDMETHODIMP GetEvent(DWORD flags, IMFMediaEvent** out) override {
        const Ptr<IMFMediaEventQueue> q = queue();  // may block, so not under the lock
        return q ? q->GetEvent(flags, out) : MF_E_SHUTDOWN;
    }
    STDMETHODIMP BeginGetEvent(IMFAsyncCallback* callback, IUnknown* state) override {
        const Ptr<IMFMediaEventQueue> q = queue();
        return q ? q->BeginGetEvent(callback, state) : MF_E_SHUTDOWN;
    }
    STDMETHODIMP EndGetEvent(IMFAsyncResult* result, IMFMediaEvent** out) override {
        const Ptr<IMFMediaEventQueue> q = queue();
        return q ? q->EndGetEvent(result, out) : MF_E_SHUTDOWN;
    }
    STDMETHODIMP QueueEvent(MediaEventType type, REFGUID extended, HRESULT status, const PROPVARIANT* value) override {
        const Ptr<IMFMediaEventQueue> q = queue();
        return q ? q->QueueEventParamVar(type, extended, status, value) : MF_E_SHUTDOWN;
    }

protected:
    HRESULT createQueue() { return MFCreateEventQueue(queue_.put()); }
    Ptr<IMFMediaEventQueue> queue() {
        Lock lock(lock_);
        return queue_;
    }
    HRESULT queueObject(MediaEventType type, IUnknown* object) {
        const Ptr<IMFMediaEventQueue> q = queue();
        return q ? q->QueueEventParamUnk(type, GUID_NULL, S_OK, object) : MF_E_SHUTDOWN;
    }
    HRESULT queueTime(MediaEventType type) {
        PROPVARIANT now = {};
        now.vt = VT_I8;
        now.hVal.QuadPart = MFGetSystemTime();
        return QueueEvent(type, GUID_NULL, S_OK, &now);
    }
    void closeQueue() {
        const Ptr<IMFMediaEventQueue> q = queue();
        if (!q) return;
        q->Shutdown();
        Lock lock(lock_);
        queue_.reset();
    }

    SRWLOCK lock_ = SRWLOCK_INIT;

private:
    Ptr<IMFMediaEventQueue> queue_;
};

class Stream : public EventSource<IMediaStream2> {
public:
    REFCOUNTED
    STDMETHODIMP QueryInterface(REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        if (iid == __uuidof(IUnknown) || iid == __uuidof(IMFMediaEventGenerator) || iid == __uuidof(IMFMediaStream) ||
            iid == kIidMediaStream2) {
            *out = static_cast<IMediaStream2*>(this);
            retain();
            return S_OK;
        }
        *out = nullptr;
        return E_NOINTERFACE;
    }

    HRESULT init(IMFMediaSource* source, const Settings& settings) {
        source_ = source;
        settings_ = settings;
        CHECK(createQueue());

        // The phone's own size first, then common ones for picky applications.
        const UINT32 sizes[][2] = {{settings.width, settings.height}, {1920, 1080}, {1280, 720}, {640, 480}, {640, 360}};
        Ptr<IMFMediaType> types[ARRAYSIZE(sizes)];
        IMFMediaType* list[ARRAYSIZE(sizes)];
        DWORD count = 0;
        for (const auto& s : sizes) {
            const bool native = count == 0;
            if (!native && s[0] == settings.width && s[1] == settings.height) continue;
            CHECK(makeType(s[0], s[1], settings.fps, types[count].put()));
            list[count] = types[count].get();
            count++;
        }
        CHECK(MFCreateStreamDescriptor(kStreamId, count, list, descriptor_.put()));
        CHECK(setStreamAttributes(descriptor_.get()));
        Ptr<IMFMediaTypeHandler> handler;
        CHECK(descriptor_->GetMediaTypeHandler(handler.put()));
        CHECK(handler->SetCurrentMediaType(list[0]));
        CHECK(MFCreateAttributes(attributes_.put(), 4));
        return setStreamAttributes(attributes_.get());
    }

    HRESULT start(IMFMediaType* type) {
        endThread();
        UINT64 size = 0, rate = 0;
        CHECK(type->GetUINT64(MF_MT_FRAME_SIZE, &size));
        CHECK(type->GetUINT64(MF_MT_FRAME_RATE, &rate));
        width_ = static_cast<UINT32>(size >> 32);
        height_ = static_cast<UINT32>(size);
        const UINT32 num = static_cast<UINT32>(rate >> 32), den = static_cast<UINT32>(rate);
        if (!num || !den || width_ < 2 || height_ < 2 || width_ > kMaxSide || height_ > kMaxSide) return MF_E_INVALIDMEDIATYPE;
        interval_ = kSecond * den / num;
        started_ = MFGetSystemTime();

        CHECK(receiver_.start(settings_.pipe));
        stop_ = CreateEventW(nullptr, TRUE, FALSE, nullptr);
        requested_ = CreateSemaphoreW(nullptr, 0, MAXLONG, nullptr);
        if (stop_ && requested_) thread_ = CreateThread(nullptr, 0, threadMain, this, 0, nullptr);
        if (!thread_) {
            const HRESULT hr = HRESULT_FROM_WIN32(GetLastError());
            endThread();
            return hr;
        }
        {
            Lock lock(lock_);
            state_ = kRunning;
        }
        return queueTime(MEStreamStarted);
    }

    HRESULT stop() {
        endThread();
        return queueTime(MEStreamStopped);
    }

    void shutdown() {
        endThread();
        closeQueue();
        Lock lock(lock_);
        source_.reset();
    }

    IMFStreamDescriptor* descriptor() const { return descriptor_.get(); }
    IMFAttributes* attributes() const { return attributes_.get(); }

    STDMETHODIMP GetMediaSource(IMFMediaSource** out) override {
        if (!out) return E_POINTER;
        Lock lock(lock_);
        *out = Ptr<IMFMediaSource>(source_).detach();
        return *out ? S_OK : MF_E_SHUTDOWN;
    }
    STDMETHODIMP GetStreamDescriptor(IMFStreamDescriptor** out) override {
        if (!out) return E_POINTER;
        *out = Ptr<IMFStreamDescriptor>(descriptor_).detach();
        return S_OK;
    }
    STDMETHODIMP RequestSample(IUnknown* token) override {
        Lock lock(lock_);
        if (state_ != kRunning) return MF_E_INVALIDREQUEST;
        if (pending_ == ARRAYSIZE(tokens_)) return MF_E_NOTACCEPTING;
        tokens_[(first_ + pending_++) % ARRAYSIZE(tokens_)] = Ptr<IUnknown>(token);
        ReleaseSemaphore(requested_, 1, nullptr);
        return S_OK;
    }
    STDMETHODIMP SetStreamState(StreamState state) override {
        Lock lock(lock_);
        if (state == state_) return S_OK;
        if (state == kStopped || state_ == kStopped) return MF_E_INVALID_STATE_TRANSITION;
        state_ = state;
        return S_OK;
    }
    STDMETHODIMP GetStreamState(StreamState* state) override {
        if (!state) return E_POINTER;
        Lock lock(lock_);
        *state = state_;
        return S_OK;
    }

private:
    static DWORD WINAPI threadMain(void* self) {
        static_cast<Stream*>(self)->run();
        return 0;
    }

    void run() {
        const HANDLE request[] = {stop_, requested_};
        while (WaitForMultipleObjects(2, request, FALSE, INFINITE) == WAIT_OBJECT_0 + 1) {
            if (!pace()) return;
            Ptr<IUnknown> token;
            {
                Lock lock(lock_);
                token = tokens_[first_];
                tokens_[first_].reset();
                first_ = (first_ + 1) % ARRAYSIZE(tokens_);
                pending_--;
            }
            deliver(token.get());
        }
    }

    // Waits until the next sample is due: a new frame, or a repetition when the
    // phone pauses. Returns false when stopping.
    bool pace() {
        const HANDLE events[] = {stop_, receiver_.arrived()};
        for (;;) {
            const LONGLONG patience = receiver_.connected() ? 3 * interval_ : interval_;
            // At first, give the picture time to arrive rather than show black.
            const LONGLONG due = last_ ? last_ + patience : started_ + kSecond / 2;
            const LONGLONG left = due - MFGetSystemTime();
            const DWORD wait = left <= 0 ? 0 : static_cast<DWORD>(left / 10'000 + 1);
            switch (WaitForMultipleObjects(2, events, FALSE, wait)) {
                case WAIT_TIMEOUT:
                    admit();
                    return true;
                case WAIT_OBJECT_0 + 1:
                    if (admit()) return true;
                    break;
                default:
                    return false;
            }
        }
    }

    // Drops frames the application did not ask for, such as every other one if it
    // wants 30 of 60. Frames arrive unevenly, so only the average rate counts: a
    // frame may be up to one interval early.
    bool admit() {
        const LONGLONG now = MFGetSystemTime();
        if (now < next_ - interval_) return false;
        next_ = (now > next_ ? now : next_) + interval_;
        return true;
    }

    HRESULT deliver(IUnknown* token) {
        const DWORD size = nv12Size(width_, height_);
        Ptr<IMFMediaBuffer> buffer;
        CHECK(MFCreateMemoryBuffer(size, buffer.put()));
        BYTE* data = nullptr;
        CHECK(buffer->Lock(&data, nullptr, nullptr));
        receiver_.copy(data, width_, height_);
        CHECK(buffer->Unlock());
        CHECK(buffer->SetCurrentLength(size));

        Ptr<IMFSample> sample;
        CHECK(MFCreateSample(sample.put()));
        CHECK(sample->AddBuffer(buffer.get()));
        LONGLONG now = MFGetSystemTime();
        if (now <= last_) now = last_ + 1;
        last_ = now;
        CHECK(sample->SetSampleTime(now));
        CHECK(sample->SetSampleDuration(interval_));
        if (token) CHECK(sample->SetUnknown(MFSampleExtension_Token, token));
        return queueObject(MEMediaSample, sample.get());
    }

    void endThread() {
        {
            Lock lock(lock_);
            state_ = kStopped;
        }
        if (thread_) {
            SetEvent(stop_);
            WaitForSingleObject(thread_, INFINITE);
        }
        HANDLE* const handles[] = {&thread_, &stop_, &requested_};
        for (HANDLE* h : handles) {
            if (*h) CloseHandle(*h);
            *h = nullptr;
        }
        receiver_.stop();
        for (auto& t : tokens_) t.reset();
        first_ = pending_ = 0;
        last_ = next_ = 0;
    }

    Settings settings_ = {};
    Ptr<IMFMediaSource> source_;
    Ptr<IMFStreamDescriptor> descriptor_;
    Ptr<IMFAttributes> attributes_;

    FrameReceiver receiver_;
    HANDLE thread_ = nullptr, stop_ = nullptr, requested_ = nullptr;
    UINT32 width_ = 0, height_ = 0;
    LONGLONG interval_ = 0, started_ = 0, last_ = 0, next_ = 0;

    // Guarded by lock_.
    StreamState state_ = kStopped;
    Ptr<IUnknown> tokens_[32];
    UINT32 first_ = 0, pending_ = 0;
};

class Source : public EventSource<IMFMediaSourceEx>, public IMFGetService, public IKsControl {
public:
    REFCOUNTED
    STDMETHODIMP QueryInterface(REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        if (iid == __uuidof(IUnknown) || iid == __uuidof(IMFMediaEventGenerator) || iid == __uuidof(IMFMediaSource) ||
            iid == __uuidof(IMFMediaSourceEx)) {
            *out = static_cast<IMFMediaSourceEx*>(this);
        } else if (iid == __uuidof(IMFGetService)) {
            *out = static_cast<IMFGetService*>(this);
        } else if (iid == kIidKsControl) {
            *out = static_cast<IKsControl*>(this);
        } else {
            *out = nullptr;
            return E_NOINTERFACE;
        }
        retain();
        return S_OK;
    }

    HRESULT init(IMFAttributes* activation, const Settings& settings) {
        CHECK(createQueue());
        CHECK(MFCreateAttributes(attributes_.put(), 8));
        CHECK(activation->CopyAllItems(attributes_.get()));
        Stream* stream = new Stream();
        const HRESULT hr = stream->init(this, settings);
        stream_ = Ptr<Stream>(stream);
        stream->Release();
        CHECK(hr);
        IMFStreamDescriptor* descriptor = stream->descriptor();
        CHECK(MFCreatePresentationDescriptor(1, &descriptor, presentation_.put()));
        return presentation_->SelectStream(0);
    }

    STDMETHODIMP GetCharacteristics(DWORD* out) override {
        if (!out) return E_POINTER;
        *out = MFMEDIASOURCE_IS_LIVE;
        return queue() ? S_OK : MF_E_SHUTDOWN;
    }
    STDMETHODIMP CreatePresentationDescriptor(IMFPresentationDescriptor** out) override {
        if (!out) return E_POINTER;
        return queue() ? presentation_->Clone(out) : MF_E_SHUTDOWN;
    }

    STDMETHODIMP Start(IMFPresentationDescriptor* presentation, const GUID* format, const PROPVARIANT* position) override {
        if (!presentation || !position) return E_INVALIDARG;
        if (format && *format != GUID_NULL) return MF_E_UNSUPPORTED_TIME_FORMAT;
        Lock lock(control_);
        if (!queue()) return MF_E_SHUTDOWN;
        DWORD count = 0;
        CHECK(presentation->GetStreamDescriptorCount(&count));
        if (count != 1) return E_INVALIDARG;
        BOOL selected = FALSE;
        Ptr<IMFStreamDescriptor> descriptor;
        CHECK(presentation->GetStreamDescriptorByIndex(0, &selected, descriptor.put()));
        if (selected) {
            Ptr<IMFMediaTypeHandler> handler;
            Ptr<IMFMediaType> type;
            CHECK(descriptor->GetMediaTypeHandler(handler.put()));
            CHECK(handler->GetCurrentMediaType(type.put()));
            CHECK(queueObject(announced_ ? MEUpdatedStream : MENewStream, static_cast<IMFMediaStream*>(stream_.get())));
            announced_ = true;
            CHECK(stream_->start(type.get()));
        }
        return queueTime(MESourceStarted);
    }
    STDMETHODIMP Stop() override {
        Lock lock(control_);
        if (!queue()) return MF_E_SHUTDOWN;
        CHECK(stream_->stop());
        return queueTime(MESourceStopped);
    }
    STDMETHODIMP Pause() override { return MF_E_INVALID_STATE_TRANSITION; }
    STDMETHODIMP Shutdown() override {
        Lock lock(control_);
        if (!queue()) return MF_E_SHUTDOWN;
        stream_->shutdown();
        closeQueue();
        return S_OK;
    }

    STDMETHODIMP GetSourceAttributes(IMFAttributes** out) override {
        if (!out) return E_POINTER;
        *out = Ptr<IMFAttributes>(attributes_).detach();
        return S_OK;
    }
    STDMETHODIMP GetStreamAttributes(DWORD id, IMFAttributes** out) override {
        if (!out) return E_POINTER;
        if (id != kStreamId) return MF_E_INVALIDSTREAMNUMBER;
        *out = Ptr<IMFAttributes>(stream_->attributes()).detach();
        return S_OK;
    }
    // Frames come from the CPU; Windows uploads them where it needs to.
    STDMETHODIMP SetD3DManager(IUnknown*) override { return S_OK; }

    STDMETHODIMP GetService(REFGUID, REFIID, void** out) override {
        if (out) *out = nullptr;
        return MF_E_UNSUPPORTED_SERVICE;
    }

    // There are no camera controls: the phone's are set by scrcpy.
    STDMETHODIMP KsProperty(PKSPROPERTY, ULONG, void*, ULONG, ULONG*) override { return noSuchSet; }
    STDMETHODIMP KsMethod(PKSMETHOD, ULONG, void*, ULONG, ULONG*) override { return noSuchSet; }
    STDMETHODIMP KsEvent(PKSEVENT, ULONG, void*, ULONG, ULONG*) override { return noSuchSet; }

private:
    static constexpr HRESULT noSuchSet = static_cast<HRESULT>(0x80070492);  // ERROR_SET_NOT_FOUND

    SRWLOCK control_ = SRWLOCK_INIT;  // serialises Start, Stop and Shutdown
    bool announced_ = false;
    Ptr<Stream> stream_;
    Ptr<IMFAttributes> attributes_;
    Ptr<IMFPresentationDescriptor> presentation_;
};

HRESULT readSettings(IMFAttributes* a, Settings& s) {
    UINT32 length = 0;
    CHECK(a->GetString(kPipeAttribute, s.pipe, ARRAYSIZE(s.pipe), &length));
    constexpr UINT32 prefix = ARRAYSIZE(kPipePrefix) - 1;
    if (length <= prefix || memcmp(s.pipe, kPipePrefix, prefix * sizeof(wchar_t)) != 0) return E_INVALIDARG;
    UINT64 size = 0;
    CHECK(a->GetUINT64(kSizeAttribute, &size));
    CHECK(a->GetUINT32(kRateAttribute, &s.fps));
    s.width = static_cast<UINT32>(size >> 32);
    s.height = static_cast<UINT32>(size);
    const bool valid = s.width >= 2 && s.height >= 2 && s.width <= kMaxSide && s.height <= kMaxSide &&
                       !((s.width | s.height) & 1) && s.fps >= 1 && s.fps <= 240;
    return valid ? S_OK : E_INVALIDARG;
}

// Windows creates this first, fills in the attributes and then asks it for the
// source.
class Activate : public IMFActivate, public RefCount {
public:
    REFCOUNTED
    STDMETHODIMP QueryInterface(REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        if (iid == __uuidof(IUnknown) || iid == __uuidof(IMFAttributes) || iid == __uuidof(IMFActivate)) {
            *out = static_cast<IMFActivate*>(this);
            retain();
            return S_OK;
        }
        *out = nullptr;
        return E_NOINTERFACE;
    }
    HRESULT init() { return MFCreateAttributes(a_.put(), 8); }

    STDMETHODIMP ActivateObject(REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        *out = nullptr;
        Lock lock(lock_);
        if (!source_) {
            Settings settings = {};
            CHECK(readSettings(a_.get(), settings));
            Source* source = new Source();
            const HRESULT hr = source->init(a_.get(), settings);
            if (SUCCEEDED(hr)) source_ = Ptr<Source>(source);
            else source->Shutdown();
            source->Release();
            CHECK(hr);
        }
        return source_->QueryInterface(iid, out);
    }
    STDMETHODIMP ShutdownObject() override {
        Lock lock(lock_);
        if (source_) source_->Shutdown();
        source_.reset();
        return S_OK;
    }
    STDMETHODIMP DetachObject() override {
        Lock lock(lock_);
        source_.reset();
        return S_OK;
    }

    // IMFAttributes
    STDMETHODIMP GetItem(REFGUID k, PROPVARIANT* v) override { return a_->GetItem(k, v); }
    STDMETHODIMP GetItemType(REFGUID k, MF_ATTRIBUTE_TYPE* t) override { return a_->GetItemType(k, t); }
    STDMETHODIMP CompareItem(REFGUID k, REFPROPVARIANT v, BOOL* r) override { return a_->CompareItem(k, v, r); }
    STDMETHODIMP Compare(IMFAttributes* o, MF_ATTRIBUTES_MATCH_TYPE t, BOOL* r) override { return a_->Compare(o, t, r); }
    STDMETHODIMP GetUINT32(REFGUID k, UINT32* v) override { return a_->GetUINT32(k, v); }
    STDMETHODIMP GetUINT64(REFGUID k, UINT64* v) override { return a_->GetUINT64(k, v); }
    STDMETHODIMP GetDouble(REFGUID k, double* v) override { return a_->GetDouble(k, v); }
    STDMETHODIMP GetGUID(REFGUID k, GUID* v) override { return a_->GetGUID(k, v); }
    STDMETHODIMP GetStringLength(REFGUID k, UINT32* n) override { return a_->GetStringLength(k, n); }
    STDMETHODIMP GetString(REFGUID k, LPWSTR v, UINT32 c, UINT32* n) override { return a_->GetString(k, v, c, n); }
    STDMETHODIMP GetAllocatedString(REFGUID k, LPWSTR* v, UINT32* n) override { return a_->GetAllocatedString(k, v, n); }
    STDMETHODIMP GetBlobSize(REFGUID k, UINT32* n) override { return a_->GetBlobSize(k, n); }
    STDMETHODIMP GetBlob(REFGUID k, UINT8* v, UINT32 c, UINT32* n) override { return a_->GetBlob(k, v, c, n); }
    STDMETHODIMP GetAllocatedBlob(REFGUID k, UINT8** v, UINT32* n) override { return a_->GetAllocatedBlob(k, v, n); }
    STDMETHODIMP GetUnknown(REFGUID k, REFIID i, LPVOID* v) override { return a_->GetUnknown(k, i, v); }
    STDMETHODIMP SetItem(REFGUID k, REFPROPVARIANT v) override { return a_->SetItem(k, v); }
    STDMETHODIMP DeleteItem(REFGUID k) override { return a_->DeleteItem(k); }
    STDMETHODIMP DeleteAllItems() override { return a_->DeleteAllItems(); }
    STDMETHODIMP SetUINT32(REFGUID k, UINT32 v) override { return a_->SetUINT32(k, v); }
    STDMETHODIMP SetUINT64(REFGUID k, UINT64 v) override { return a_->SetUINT64(k, v); }
    STDMETHODIMP SetDouble(REFGUID k, double v) override { return a_->SetDouble(k, v); }
    STDMETHODIMP SetGUID(REFGUID k, REFGUID v) override { return a_->SetGUID(k, v); }
    STDMETHODIMP SetString(REFGUID k, LPCWSTR v) override { return a_->SetString(k, v); }
    STDMETHODIMP SetBlob(REFGUID k, const UINT8* v, UINT32 n) override { return a_->SetBlob(k, v, n); }
    STDMETHODIMP SetUnknown(REFGUID k, IUnknown* v) override { return a_->SetUnknown(k, v); }
    STDMETHODIMP LockStore() override { return a_->LockStore(); }
    STDMETHODIMP UnlockStore() override { return a_->UnlockStore(); }
    STDMETHODIMP GetCount(UINT32* n) override { return a_->GetCount(n); }
    STDMETHODIMP GetItemByIndex(UINT32 i, GUID* k, PROPVARIANT* v) override { return a_->GetItemByIndex(i, k, v); }
    STDMETHODIMP CopyAllItems(IMFAttributes* o) override { return a_->CopyAllItems(o); }

private:
    SRWLOCK lock_ = SRWLOCK_INIT;
    Ptr<IMFAttributes> a_;
    Ptr<Source> source_;
};

}  // namespace

HRESULT createActivate(REFIID iid, void** out) {
    Activate* activate = new Activate();
    HRESULT hr = activate->init();
    if (SUCCEEDED(hr)) hr = activate->QueryInterface(iid, out);
    activate->Release();
    return hr;
}

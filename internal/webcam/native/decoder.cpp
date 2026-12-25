// H.264 decoding with the decoder that is part of Windows.
#include "com.h"

#include <mftransform.h>

#include "exports.h"
#include "frames.h"

namespace {

constexpr GUID kH264Decoder = {0x62ce7e72, 0x4c71, 0x4d20, {0xb1, 0x5d, 0x45, 0x28, 0x31, 0xa8, 0x7d, 0x9d}};
constexpr GUID kLowLatency = {0x9c27891a, 0xed7a, 0x40e1, {0x88, 0xe8, 0xb2, 0x27, 0x27, 0xa0, 0x24, 0xee}};

struct Decoder {
    Ptr<IMFTransform> transform;
    Ptr<IMFSample> decoded;
    UINT32 stride = 0, rows = 0;                  // of the decoded buffer
    UINT32 x = 0, y = 0, width = 0, height = 0;  // the visible part

    HRESULT init() {
        CHECK(CoCreateInstance(kH264Decoder, nullptr, CLSCTX_INPROC_SERVER, __uuidof(IMFTransform), transform.putVoid()));
        Ptr<IMFAttributes> attributes;
        if (SUCCEEDED(transform->GetAttributes(attributes.put()))) attributes->SetUINT32(kLowLatency, TRUE);
        Ptr<IMFMediaType> input;
        CHECK(MFCreateMediaType(input.put()));
        CHECK(input->SetGUID(MF_MT_MAJOR_TYPE, MFMediaType_Video));
        CHECK(input->SetGUID(MF_MT_SUBTYPE, MFVideoFormat_H264));
        CHECK(transform->SetInputType(0, input.get(), 0));
        CHECK(selectOutput());
        CHECK(transform->ProcessMessage(MFT_MESSAGE_NOTIFY_BEGIN_STREAMING, 0));
        return transform->ProcessMessage(MFT_MESSAGE_NOTIFY_START_OF_STREAM, 0);
    }

    HRESULT selectOutput() {
        for (DWORD i = 0;; i++) {
            Ptr<IMFMediaType> type;
            CHECK(transform->GetOutputAvailableType(0, i, type.put()));
            GUID subtype = {};
            CHECK(type->GetGUID(MF_MT_SUBTYPE, &subtype));
            if (subtype != MFVideoFormat_NV12) continue;
            CHECK(transform->SetOutputType(0, type.get(), 0));
            UINT64 size = 0;
            CHECK(type->GetUINT64(MF_MT_FRAME_SIZE, &size));
            width = static_cast<UINT32>(size >> 32);
            height = rows = static_cast<UINT32>(size);
            stride = width;
            type->GetUINT32(MF_MT_DEFAULT_STRIDE, &stride);
            x = y = 0;
            // The coded height is a multiple of 16, so 1080 lines arrive as 1088.
            MFVideoArea area = {};
            if (SUCCEEDED(type->GetBlob(MF_MT_MINIMUM_DISPLAY_APERTURE, reinterpret_cast<UINT8*>(&area), sizeof area, nullptr))) {
                x = area.OffsetX.value & ~1;
                y = area.OffsetY.value & ~1;
                width = area.Area.cx;
                height = area.Area.cy;
            }
            width &= ~1u;
            height &= ~1u;
            return S_OK;
        }
    }

    HRESULT push(const BYTE* data, UINT32 size, INT64 time) {
        Ptr<IMFMediaBuffer> buffer;
        CHECK(MFCreateMemoryBuffer(size, buffer.put()));
        BYTE* dst = nullptr;
        CHECK(buffer->Lock(&dst, nullptr, nullptr));
        memcpy(dst, data, size);
        CHECK(buffer->Unlock());
        CHECK(buffer->SetCurrentLength(size));
        Ptr<IMFSample> sample;
        CHECK(MFCreateSample(sample.put()));
        CHECK(sample->AddBuffer(buffer.get()));
        CHECK(sample->SetSampleTime(time));
        return transform->ProcessInput(0, sample.get(), 0);
    }

    HRESULT pull() {
        decoded.reset();
        for (;;) {
            MFT_OUTPUT_STREAM_INFO info = {};
            CHECK(transform->GetOutputStreamInfo(0, &info));
            MFT_OUTPUT_DATA_BUFFER output = {};
            Ptr<IMFSample> sample;
            if (!(info.dwFlags & (MFT_OUTPUT_STREAM_PROVIDES_SAMPLES | MFT_OUTPUT_STREAM_CAN_PROVIDE_SAMPLES))) {
                Ptr<IMFMediaBuffer> buffer;
                CHECK(MFCreateMemoryBuffer(info.cbSize, buffer.put()));
                CHECK(MFCreateSample(sample.put()));
                CHECK(sample->AddBuffer(buffer.get()));
                output.pSample = sample.get();
            }
            DWORD status = 0;
            const HRESULT hr = transform->ProcessOutput(0, 1, &output, &status);
            if (output.pEvents) output.pEvents->Release();
            if (hr == MF_E_TRANSFORM_NEED_MORE_INPUT) return S_FALSE;
            if (hr == MF_E_TRANSFORM_STREAM_CHANGE) {
                CHECK(selectOutput());
                continue;
            }
            CHECK(hr);
            if (!sample) {
                sample = Ptr<IMFSample>(output.pSample);
                output.pSample->Release();
            }
            decoded = sample;
            return S_OK;
        }
    }

    HRESULT copy(BYTE* dst, UINT32 capacity) {
        if (!decoded) return E_UNEXPECTED;
        if (capacity < nv12Size(width, height)) return E_NOT_SUFFICIENT_BUFFER;
        Ptr<IMFMediaBuffer> buffer;
        CHECK(decoded->ConvertToContiguousBuffer(buffer.put()));
        BYTE* src = nullptr;
        DWORD length = 0;
        CHECK(buffer->Lock(&src, nullptr, &length));
        const bool complete = length >= stride * rows * 3 / 2 && x + width <= stride && y + height <= rows;
        if (complete) {
            for (UINT32 r = 0; r < height; r++) memcpy(dst + r * width, src + (y + r) * stride + x, width);
            const BYTE* uv = src + stride * rows;
            for (UINT32 r = 0; r < height / 2; r++) memcpy(dst + (height + r) * width, uv + (y / 2 + r) * stride + x, width);
        }
        buffer->Unlock();
        return complete ? S_OK : E_UNEXPECTED;
    }
};

}  // namespace

EXPORT HRESULT WINAPI PanelDecoderCreate(void** out) {
    CHECK(MFStartup(MF_VERSION, MFSTARTUP_LITE));
    Decoder* d = new Decoder();
    const HRESULT hr = d->init();
    if (FAILED(hr)) {
        PanelDecoderDestroy(d);
        return hr;
    }
    *out = d;
    return S_OK;
}

EXPORT HRESULT WINAPI PanelDecoderPush(void* d, const BYTE* data, UINT32 size, INT64 time) {
    return static_cast<Decoder*>(d)->push(data, size, time);
}

EXPORT HRESULT WINAPI PanelDecoderPull(void* p, UINT32* width, UINT32* height) {
    Decoder* d = static_cast<Decoder*>(p);
    const HRESULT hr = d->pull();
    *width = d->width;
    *height = d->height;
    return hr;
}

EXPORT HRESULT WINAPI PanelDecoderCopy(void* d, BYTE* dst, UINT32 capacity) {
    return static_cast<Decoder*>(d)->copy(dst, capacity);
}

EXPORT void WINAPI PanelDecoderDestroy(void* d) {
    delete static_cast<Decoder*>(d);
    MFShutdown();
}

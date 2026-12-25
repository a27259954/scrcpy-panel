#include "frames.h"

namespace {

void fillBlack(BYTE* dst, UINT32 w, UINT32 h) {
    memset(dst, 16, w * h);
    memset(dst + w * h, 128, w * h / 2);
}

// Bilinear scaling of one plane with `channels` interleaved bytes per pixel.
void scalePlane(const BYTE* src, UINT32 sw, UINT32 sh, BYTE* dst, UINT32 stride, UINT32 dw, UINT32 dh, UINT32 channels) {
    const UINT32 stepX = (sw << 16) / dw, stepY = (sh << 16) / dh;
    for (UINT32 y = 0; y < dh; y++) {
        const UINT32 fy = y * stepY, y0 = fy >> 16, wy = (fy >> 8) & 255;
        const BYTE* top = src + y0 * sw * channels;
        const BYTE* bottom = y0 + 1 < sh ? top + sw * channels : top;
        BYTE* out = dst + y * stride;
        for (UINT32 x = 0; x < dw; x++) {
            const UINT32 fx = x * stepX, x0 = fx >> 16, wx = (fx >> 8) & 255;
            const UINT32 left = x0 * channels, right = x0 + 1 < sw ? left + channels : left;
            for (UINT32 c = 0; c < channels; c++) {
                const UINT32 a = top[left + c] * (256 - wx) + top[right + c] * wx;
                const UINT32 b = bottom[left + c] * (256 - wx) + bottom[right + c] * wx;
                *out++ = static_cast<BYTE>((a * (256 - wy) + b * wy) >> 16);
            }
        }
    }
}

}  // namespace

void fitNV12(const BYTE* src, UINT32 sw, UINT32 sh, BYTE* dst, UINT32 dw, UINT32 dh) {
    if (sw == dw && sh == dh) {
        memcpy(dst, src, nv12Size(dw, dh));
        return;
    }
    UINT32 w = dw, h = static_cast<UINT32>(static_cast<UINT64>(sh) * dw / sw);
    if (h > dh) {
        h = dh;
        w = static_cast<UINT32>(static_cast<UINT64>(sw) * dh / sh);
    }
    w = w < 2 ? 2 : w & ~1u;
    h = h < 2 ? 2 : h & ~1u;
    const UINT32 x = ((dw - w) / 2) & ~1u, y = ((dh - h) / 2) & ~1u;
    if (w != dw || h != dh) fillBlack(dst, dw, dh);
    scalePlane(src, sw, sh, dst + y * dw + x, dw, w, h, 1);
    scalePlane(src + sw * sh, sw / 2, sh / 2, dst + dw * dh + y / 2 * dw + x, dw, w / 2, h / 2, 2);
}

HRESULT FrameReceiver::start(const wchar_t* pipe) {
    stop();
    lstrcpynW(pipe_, pipe, ARRAYSIZE(pipe_));
    stop_ = CreateEventW(nullptr, TRUE, FALSE, nullptr);
    arrived_ = CreateEventW(nullptr, FALSE, FALSE, nullptr);
    io_ = CreateEventW(nullptr, TRUE, FALSE, nullptr);
    if (stop_ && arrived_ && io_) thread_ = CreateThread(nullptr, 0, threadMain, this, 0, nullptr);
    if (thread_) return S_OK;
    const HRESULT hr = HRESULT_FROM_WIN32(GetLastError());
    stop();
    return hr;
}

void FrameReceiver::stop() {
    if (thread_) {
        SetEvent(stop_);
        WaitForSingleObject(thread_, INFINITE);
    }
    HANDLE* const handles[] = {&thread_, &stop_, &arrived_, &io_};
    for (HANDLE* h : handles) {
        if (*h) CloseHandle(*h);
        *h = nullptr;
    }
    Frame* const frames[] = {&latest_, &incoming_};
    for (Frame* f : frames) {
        if (f->data) VirtualFree(f->data, 0, MEM_RELEASE);
        *f = Frame();
    }
}

void FrameReceiver::copy(BYTE* dst, UINT32 width, UINT32 height) {
    Lock lock(lock_);
    if (latest_.width) fitNV12(latest_.data, latest_.width, latest_.height, dst, width, height);
    else fillBlack(dst, width, height);
}

DWORD WINAPI FrameReceiver::threadMain(void* self) {
    static_cast<FrameReceiver*>(self)->run();
    return 0;
}

void FrameReceiver::run() {
    do {
        // Identification only: the pipe's owner must not be able to act as the
        // service that hosts us.
        const HANDLE pipe = CreateFileW(pipe_, GENERIC_READ, 0, nullptr, OPEN_EXISTING,
                                        FILE_FLAG_OVERLAPPED | SECURITY_SQOS_PRESENT | SECURITY_IDENTIFICATION, nullptr);
        if (pipe == INVALID_HANDLE_VALUE) continue;
        connected_ = true;
        while (receive(pipe)) SetEvent(arrived_);
        connected_ = false;
        CloseHandle(pipe);
        Lock lock(lock_);
        latest_.width = 0;
    } while (WaitForSingleObject(stop_, 200) == WAIT_TIMEOUT);
}

bool FrameReceiver::receive(HANDLE pipe) {
    FrameHeader h;
    if (!read(pipe, &h, sizeof h)) return false;
    if (h.magic != kFrameMagic || h.width < 2 || h.height < 2 || h.width > kMaxSide || h.height > kMaxSide ||
        (h.width | h.height) & 1 || h.size != nv12Size(h.width, h.height)) {
        return false;
    }
    if (incoming_.capacity < h.size) {
        if (incoming_.data) VirtualFree(incoming_.data, 0, MEM_RELEASE);
        incoming_ = Frame();
        incoming_.data = static_cast<BYTE*>(VirtualAlloc(nullptr, h.size, MEM_COMMIT | MEM_RESERVE, PAGE_READWRITE));
        if (!incoming_.data) return false;
        incoming_.capacity = h.size;
    }
    if (!read(pipe, incoming_.data, h.size)) return false;
    incoming_.width = h.width;
    incoming_.height = h.height;
    Lock lock(lock_);
    const Frame old = latest_;
    latest_ = incoming_;
    incoming_ = old;
    return true;
}

bool FrameReceiver::read(HANDLE pipe, void* dst, DWORD size) {
    BYTE* p = static_cast<BYTE*>(dst);
    while (size) {
        OVERLAPPED io = {};
        io.hEvent = io_;
        DWORD n = 0;
        if (!ReadFile(pipe, p, size, nullptr, &io) && GetLastError() != ERROR_IO_PENDING) return false;
        const HANDLE events[] = {stop_, io_};
        if (WaitForMultipleObjects(2, events, FALSE, INFINITE) == WAIT_OBJECT_0) {
            CancelIoEx(pipe, &io);
            GetOverlappedResult(pipe, &io, &n, TRUE);
            return false;
        }
        if (!GetOverlappedResult(pipe, &io, &n, TRUE) || n == 0) return false;
        p += n;
        size -= n;
    }
    return true;
}

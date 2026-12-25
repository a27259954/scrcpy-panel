// Receives frames from scrcpy-panel over a named pipe.
#pragma once
#include "com.h"

// Precedes every frame. The pixels follow as tightly packed NV12.
struct FrameHeader {
    UINT32 magic;
    UINT32 width;
    UINT32 height;
    UINT32 size;
};
constexpr UINT32 kFrameMagic = 0x31465053;  // "SPF1"
constexpr UINT32 kMaxSide = 8192;

constexpr UINT32 nv12Size(UINT32 width, UINT32 height) { return width * height * 3 / 2; }

class FrameReceiver {
public:
    ~FrameReceiver() { stop(); }
    HRESULT start(const wchar_t* pipe);
    void stop();
    // Signalled when a frame that was not copied yet is available.
    HANDLE arrived() const { return arrived_; }
    bool connected() const { return connected_; }
    // Writes the latest frame, scaled to fit, or black if there is none.
    void copy(BYTE* dst, UINT32 width, UINT32 height);

private:
    static DWORD WINAPI threadMain(void* self);
    void run();
    bool read(HANDLE pipe, void* dst, DWORD size);
    bool receive(HANDLE pipe);

    wchar_t pipe_[128] = {};
    HANDLE thread_ = nullptr, stop_ = nullptr, arrived_ = nullptr, io_ = nullptr;
    volatile bool connected_ = false;

    struct Frame {
        BYTE* data = nullptr;
        UINT32 capacity = 0, width = 0, height = 0;
    };
    SRWLOCK lock_ = SRWLOCK_INIT;
    Frame latest_, incoming_;  // latest_ is guarded by lock_
};

// Scales NV12 into dst, keeping the aspect ratio and filling the rest with black.
void fitNV12(const BYTE* src, UINT32 sw, UINT32 sh, BYTE* dst, UINT32 dw, UINT32 dh);

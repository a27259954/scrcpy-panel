// Functions scrcpy-panel calls. They must all be used from one thread that
// initialised COM.
#pragma once
#include <windows.h>

#define EXPORT extern "C" __declspec(dllexport)

EXPORT HRESULT WINAPI PanelDecoderCreate(void** decoder);
EXPORT HRESULT WINAPI PanelDecoderPush(void* decoder, const BYTE* data, UINT32 size, INT64 time);
// Decodes the next frame. Returns S_FALSE if that needs more data.
EXPORT HRESULT WINAPI PanelDecoderPull(void* decoder, UINT32* width, UINT32* height);
// Writes the frame of the last successful pull to dst as tightly packed NV12.
EXPORT HRESULT WINAPI PanelDecoderCopy(void* decoder, BYTE* dst, UINT32 capacity);
EXPORT void WINAPI PanelDecoderDestroy(void* decoder);

// Makes the camera appear in Windows until it is destroyed or the process ends.
EXPORT HRESULT WINAPI PanelCameraCreate(const wchar_t* name, const wchar_t* pipe, UINT32 width, UINT32 height, UINT32 fps, void** camera);
EXPORT void WINAPI PanelCameraDestroy(void* camera);

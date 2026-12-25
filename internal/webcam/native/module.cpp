// Entry points: COM activation for Windows, and the camera for scrcpy-panel.
#include <initguid.h>  // defines the GUIDs of the headers below in this file

#include "com.h"

#include "exports.h"
#include "source.h"

LONG g_objects = 0;

void* operator new(size_t size) {
    void* p = HeapAlloc(GetProcessHeap(), HEAP_ZERO_MEMORY, size);
    if (!p) __fastfail(FAST_FAIL_FATAL_APP_EXIT);
    return p;
}
void operator delete(void* p) noexcept { if (p) HeapFree(GetProcessHeap(), 0, p); }
void operator delete(void* p, size_t) noexcept { operator delete(p); }
extern "C" void __cxa_pure_virtual() { __fastfail(FAST_FAIL_FATAL_APP_EXIT); }

namespace {

class Factory : public IClassFactory, public RefCount {
public:
    REFCOUNTED
    STDMETHODIMP QueryInterface(REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        if (iid == __uuidof(IUnknown) || iid == __uuidof(IClassFactory)) {
            *out = static_cast<IClassFactory*>(this);
            retain();
            return S_OK;
        }
        *out = nullptr;
        return E_NOINTERFACE;
    }
    STDMETHODIMP CreateInstance(IUnknown* outer, REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        *out = nullptr;
        return outer ? CLASS_E_NOAGGREGATION : createActivate(iid, out);
    }
    STDMETHODIMP LockServer(BOOL lock) override {
        if (lock) InterlockedIncrement(&g_objects);
        else InterlockedDecrement(&g_objects);
        return S_OK;
    }
};

// mfvirtualcamera.h, which mingw-w64 does not have.
struct IVirtualCamera : IMFAttributes {
    virtual HRESULT STDMETHODCALLTYPE AddDeviceSourceInfo(LPCWSTR) = 0;
    virtual HRESULT STDMETHODCALLTYPE AddProperty(const void*, ULONG, const BYTE*, ULONG) = 0;
    virtual HRESULT STDMETHODCALLTYPE AddRegistryEntry(LPCWSTR, LPCWSTR, DWORD, const BYTE*, ULONG) = 0;
    virtual HRESULT STDMETHODCALLTYPE Start(IMFAsyncCallback*) = 0;
    virtual HRESULT STDMETHODCALLTYPE Stop() = 0;
    virtual HRESULT STDMETHODCALLTYPE Remove() = 0;
    virtual HRESULT STDMETHODCALLTYPE GetMediaSource(IMFMediaSource**) = 0;
    virtual HRESULT STDMETHODCALLTYPE SendCameraProperty(REFGUID, ULONG, ULONG, void*, ULONG, void*, ULONG, ULONG*) = 0;
    virtual HRESULT STDMETHODCALLTYPE CreateSyncEvent(REFGUID, ULONG, ULONG, HANDLE, IUnknown**) = 0;
    virtual HRESULT STDMETHODCALLTYPE CreateSyncSemaphore(REFGUID, ULONG, ULONG, HANDLE, LONG, IUnknown**) = 0;
    virtual HRESULT STDMETHODCALLTYPE Shutdown() = 0;
};
enum { kSoftwareCameraSource = 0, kSessionLifetime = 0, kCurrentUser = 0 };
using CreateVirtualCamera = HRESULT(WINAPI*)(int type, int lifetime, int access, LPCWSTR name, LPCWSTR source,
                                             const GUID* categories, ULONG count, IVirtualCamera** out);

}  // namespace

EXPORT HRESULT WINAPI DllGetClassObject(REFCLSID clsid, REFIID iid, void** out) {
    if (!out) return E_POINTER;
    *out = nullptr;
    if (clsid != kCameraClsid) return CLASS_E_CLASSNOTAVAILABLE;
    Factory* factory = new Factory();
    const HRESULT hr = factory->QueryInterface(iid, out);
    factory->Release();
    return hr;
}

EXPORT HRESULT WINAPI DllCanUnloadNow() { return g_objects == 0 ? S_OK : S_FALSE; }

BOOL WINAPI DllMain(HINSTANCE module, DWORD reason, void*) {
    if (reason == DLL_PROCESS_ATTACH) DisableThreadLibraryCalls(module);
    return TRUE;
}

EXPORT HRESULT WINAPI PanelCameraCreate(const wchar_t* name, const wchar_t* pipe, UINT32 width, UINT32 height, UINT32 fps, void** out) {
    // Loaded on demand: the function only exists since Windows 11.
    const HMODULE library = LoadLibraryExW(L"mfsensorgroup.dll", nullptr, LOAD_LIBRARY_SEARCH_SYSTEM32);
    const auto create = library ? reinterpret_cast<CreateVirtualCamera>(reinterpret_cast<void*>(GetProcAddress(library, "MFCreateVirtualCamera"))) : nullptr;
    if (!create) return E_NOTIMPL;
    wchar_t clsid[40];
    StringFromGUID2(kCameraClsid, clsid, ARRAYSIZE(clsid));
    Ptr<IVirtualCamera> camera;
    CHECK(create(kSoftwareCameraSource, kSessionLifetime, kCurrentUser, name, clsid, nullptr, 0, camera.put()));
    HRESULT hr = camera->SetString(kPipeAttribute, pipe);
    if (SUCCEEDED(hr)) hr = camera->SetUINT64(kSizeAttribute, static_cast<UINT64>(width) << 32 | height);
    if (SUCCEEDED(hr)) hr = camera->SetUINT32(kRateAttribute, fps);
    if (SUCCEEDED(hr)) hr = camera->Start(nullptr);
    if (FAILED(hr)) {
        camera->Shutdown();
        return hr;
    }
    *out = camera.detach();
    return S_OK;
}

EXPORT void WINAPI PanelCameraDestroy(void* p) {
    IVirtualCamera* camera = static_cast<IVirtualCamera*>(p);
    camera->Remove();
    camera->Shutdown();
    camera->Release();
}

// Small COM helpers. The component is loaded into a Windows service, so it uses
// neither exceptions nor the C++ standard library.
#pragma once
#include <windows.h>
#include <mfapi.h>
#include <mferror.h>
#include <mfidl.h>

#define CHECK(expr)                      \
    do {                                 \
        const HRESULT hr_ = (expr);      \
        if (FAILED(hr_)) return hr_;     \
    } while (0)

template <class T>
class Ptr {
public:
    Ptr() = default;
    Ptr(T* p) : p_(p) { if (p_) p_->AddRef(); }
    Ptr(const Ptr& o) : Ptr(o.p_) {}
    ~Ptr() { reset(); }
    Ptr& operator=(const Ptr& o) {
        if (o.p_) o.p_->AddRef();
        reset();
        p_ = o.p_;
        return *this;
    }
    void reset() {
        T* old = p_;
        p_ = nullptr;
        if (old) old->Release();
    }
    T** put() { reset(); return &p_; }
    void** putVoid() { return reinterpret_cast<void**>(put()); }
    T* get() const { return p_; }
    T* detach() { T* p = p_; p_ = nullptr; return p; }
    T* operator->() const { return p_; }
    explicit operator bool() const { return p_ != nullptr; }

private:
    T* p_ = nullptr;
};

class Lock {
public:
    explicit Lock(SRWLOCK& l) : l_(l) { AcquireSRWLockExclusive(&l_); }
    ~Lock() { ReleaseSRWLockExclusive(&l_); }
    Lock(const Lock&) = delete;
    Lock& operator=(const Lock&) = delete;

private:
    SRWLOCK& l_;
};

// Counts live objects for DllCanUnloadNow.
extern LONG g_objects;

class RefCount {
public:
    RefCount() { InterlockedIncrement(&g_objects); }
    virtual ~RefCount() { InterlockedDecrement(&g_objects); }
    ULONG retain() { return InterlockedIncrement(&refs_); }
    ULONG release() {
        const ULONG n = InterlockedDecrement(&refs_);
        if (n == 0) delete this;
        return n;
    }

private:
    LONG refs_ = 1;
};

#define REFCOUNTED                                                  \
    STDMETHODIMP_(ULONG) AddRef() override { return retain(); }     \
    STDMETHODIMP_(ULONG) Release() override { return release(); }

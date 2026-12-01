#pragma once

#include "containers.h"
#include "win32_common.h"

#include <atomic>
#include <cstring>
#include <string_view>

namespace filetomb {

inline std::atomic<long> g_module_locks{0};
inline HMODULE g_module_handle = nullptr;
inline bool g_running_in_dll = false;

inline void ModuleAddRef() noexcept {
    g_module_locks.fetch_add(1, std::memory_order_relaxed);
}

inline void ModuleRelease() noexcept {
    g_module_locks.fetch_sub(1, std::memory_order_acq_rel);
}

inline long ModuleLockCount() noexcept {
    return g_module_locks.load(std::memory_order_acquire);
}

inline void SetModuleInstance(HMODULE module_handle, bool in_dll) noexcept {
    g_module_handle = module_handle;
    g_running_in_dll = in_dll;
}

inline HMODULE GetModuleInstance() noexcept {
    return g_module_handle;
}

inline bool IsRunningInDll() noexcept {
    return g_running_in_dll;
}

// Returns the full path of the DLL (or host EXE when linked into unit tests).
inline WideStr GetModulePathW() noexcept {
    WideStr buffer;
    size_t capacity = MAX_PATH;
    for (;;) {
        if (!buffer.Resize(capacity)) {
            return {};
        }
        const DWORD written = GetModuleFileNameW(
            g_module_handle, buffer.Data(), static_cast<DWORD>(buffer.Size()));
        if (written == 0) {
            return {};
        }
        if (written < buffer.Size()) {
            buffer.Resize(written);
            return buffer;
        }
        if (capacity >= 32768u) {
            return {};
        }
        capacity *= 2u;
    }
}

inline HRESULT AllocCoTaskMemString(std::wstring_view text, PWSTR* out) noexcept {
    if (!out) {
        return E_POINTER;
    }
    *out = nullptr;
    const size_t bytes = (text.size() + 1u) * sizeof(wchar_t);
    auto* mem = static_cast<wchar_t*>(CoTaskMemAlloc(bytes));
    if (!mem) {
        return E_OUTOFMEMORY;
    }
    if (!text.empty()) {
        std::memcpy(mem, text.data(), text.size() * sizeof(wchar_t));
    }
    mem[text.size()] = L'\0';
    *out = mem;
    return S_OK;
}

template <typename T>
class ComPtr {
  public:
    ComPtr() noexcept = default;
    ComPtr(std::nullptr_t) noexcept {}

    explicit ComPtr(T* ptr) noexcept : ptr_(ptr) {
        if (ptr_) {
            ptr_->AddRef();
        }
    }

    ComPtr(const ComPtr& other) noexcept : ptr_(other.ptr_) {
        if (ptr_) {
            ptr_->AddRef();
        }
    }

    ComPtr(ComPtr&& other) noexcept : ptr_(other.ptr_) {
        other.ptr_ = nullptr;
    }

    ~ComPtr() {
        Reset();
    }

    ComPtr& operator=(const ComPtr& other) noexcept {
        if (this != &other) {
            if (other.ptr_) {
                other.ptr_->AddRef();
            }
            Reset();
            ptr_ = other.ptr_;
        }
        return *this;
    }

    ComPtr& operator=(ComPtr&& other) noexcept {
        if (this != &other) {
            Reset();
            ptr_ = other.ptr_;
            other.ptr_ = nullptr;
        }
        return *this;
    }

    T* Get() const noexcept { return ptr_; }
    T* operator->() const noexcept { return ptr_; }
    explicit operator bool() const noexcept { return ptr_ != nullptr; }

    T** Put() noexcept {
        Reset();
        return &ptr_;
    }

    void Attach(T* ptr) noexcept {
        Reset();
        ptr_ = ptr;
    }

    T* Detach() noexcept {
        T* out = ptr_;
        ptr_ = nullptr;
        return out;
    }

    void Reset(T* ptr = nullptr) noexcept {
        if (ptr_) {
            ptr_->Release();
        }
        ptr_ = ptr;
    }

  private:
    T* ptr_ = nullptr;
};

class UniqueHandle {
  public:
    UniqueHandle() noexcept = default;
    explicit UniqueHandle(HANDLE handle) noexcept : handle_(handle) {}

    UniqueHandle(const UniqueHandle&) = delete;
    UniqueHandle& operator=(const UniqueHandle&) = delete;

    UniqueHandle(UniqueHandle&& other) noexcept : handle_(other.handle_) {
        other.handle_ = nullptr;
    }

    UniqueHandle& operator=(UniqueHandle&& other) noexcept {
        if (this != &other) {
            Reset(other.Release());
        }
        return *this;
    }

    ~UniqueHandle() {
        Reset();
    }

    HANDLE Get() const noexcept { return handle_; }
    explicit operator bool() const noexcept { return IsValid(handle_); }

    HANDLE* Put() noexcept {
        Reset();
        return &handle_;
    }

    HANDLE Release() noexcept {
        HANDLE out = handle_;
        handle_ = nullptr;
        return out;
    }

    void Reset(HANDLE handle = nullptr) noexcept {
        if (IsValid(handle_)) {
            CloseHandle(handle_);
        }
        handle_ = handle;
    }

  private:
    static bool IsValid(HANDLE h) noexcept {
        return h != nullptr && h != INVALID_HANDLE_VALUE;
    }

    HANDLE handle_ = nullptr;
};

class CoTaskMemWideString {
  public:
    CoTaskMemWideString() noexcept = default;
    CoTaskMemWideString(const CoTaskMemWideString&) = delete;
    CoTaskMemWideString& operator=(const CoTaskMemWideString&) = delete;

    ~CoTaskMemWideString() {
        Reset();
    }

    PWSTR Get() const noexcept { return ptr_; }
    PWSTR* Put() noexcept {
        Reset();
        return &ptr_;
    }

    void Reset() noexcept {
        if (ptr_) {
            CoTaskMemFree(ptr_);
            ptr_ = nullptr;
        }
    }

  private:
    PWSTR ptr_ = nullptr;
};

}  // namespace filetomb

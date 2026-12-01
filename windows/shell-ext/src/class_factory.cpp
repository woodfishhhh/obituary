#include "class_factory.h"

#include "com_helpers.h"
#include "containers.h"

#include <atomic>

namespace filetomb {
namespace {

class ClassFactory final : public IClassFactory {
  public:
    explicit ClassFactory(MenuContext context) noexcept : context_(context) {
        ModuleAddRef();
    }

    ~ClassFactory() {
        ModuleRelease();
    }

    IFACEMETHODIMP QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (IsEqualIID(riid, IID_IUnknown) || IsEqualIID(riid, IID_IClassFactory)) {
            *ppv = static_cast<IClassFactory*>(this);
            AddRef();
            return S_OK;
        }
        return E_NOINTERFACE;
    }

    IFACEMETHODIMP_(ULONG) AddRef() override {
        return static_cast<ULONG>(ref_count_.fetch_add(1, std::memory_order_relaxed) + 1);
    }

    IFACEMETHODIMP_(ULONG) Release() override {
        const long remaining = ref_count_.fetch_sub(1, std::memory_order_acq_rel) - 1;
        if (remaining == 0) {
            HeapDelete(this);
        }
        return static_cast<ULONG>(remaining);
    }

    IFACEMETHODIMP CreateInstance(IUnknown* pUnkOuter, REFIID riid, void** ppvObject) override {
        if (!ppvObject) {
            return E_POINTER;
        }
        *ppvObject = nullptr;
        if (pUnkOuter != nullptr) {
            return CLASS_E_NOAGGREGATION;
        }
        return CreateRootCommand(context_, riid, ppvObject);
    }

    IFACEMETHODIMP LockServer(BOOL fLock) override {
        if (fLock) {
            ModuleAddRef();
        } else {
            ModuleRelease();
        }
        return S_OK;
    }

  private:
    std::atomic<long> ref_count_{1};
    MenuContext context_;
};

}  // namespace

HRESULT CreateClassFactory(MenuContext context, REFIID riid, void** ppv) noexcept {
    if (!ppv) {
        return E_POINTER;
    }
    *ppv = nullptr;
    auto* factory = HeapNew<ClassFactory>(context);
    if (!factory) {
        return E_OUTOFMEMORY;
    }
    const HRESULT hr = factory->QueryInterface(riid, ppv);
    factory->Release();
    return hr;
}

}  // namespace filetomb

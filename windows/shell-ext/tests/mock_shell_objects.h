#pragma once

#include "../src/com_helpers.h"
#include "../src/win32_common.h"

#include <atomic>
#include <string>
#include <utility>
#include <vector>

namespace filetomb::test {

class MockBareSite final : public IUnknown {
  public:
    IFACEMETHODIMP QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (IsEqualIID(riid, IID_IUnknown)) {
            *ppv = static_cast<IUnknown*>(this);
            AddRef();
            return S_OK;
        }
        return E_NOINTERFACE;
    }

    IFACEMETHODIMP_(ULONG) AddRef() override {
        return static_cast<ULONG>(ref_.fetch_add(1, std::memory_order_relaxed) + 1);
    }

    IFACEMETHODIMP_(ULONG) Release() override {
        const long rem = ref_.fetch_sub(1, std::memory_order_acq_rel) - 1;
        if (rem == 0) {
            delete this;
        }
        return static_cast<ULONG>(rem);
    }

  private:
    std::atomic<long> ref_{1};
};

class MockShellItem final : public IShellItem {
  public:
    MockShellItem(std::wstring path, bool is_virtual)
        : path_(std::move(path)), is_virtual_(is_virtual) {}

    IFACEMETHODIMP QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (IsEqualIID(riid, IID_IUnknown) || IsEqualIID(riid, IID_IShellItem)) {
            *ppv = static_cast<IShellItem*>(this);
            AddRef();
            return S_OK;
        }
        return E_NOINTERFACE;
    }

    IFACEMETHODIMP_(ULONG) AddRef() override {
        return static_cast<ULONG>(ref_.fetch_add(1, std::memory_order_relaxed) + 1);
    }

    IFACEMETHODIMP_(ULONG) Release() override {
        const long rem = ref_.fetch_sub(1, std::memory_order_acq_rel) - 1;
        if (rem == 0) {
            delete this;
        }
        return static_cast<ULONG>(rem);
    }

    IFACEMETHODIMP BindToHandler(IBindCtx*, REFGUID, REFIID, void** ppv) override {
        if (ppv) {
            *ppv = nullptr;
        }
        return E_NOTIMPL;
    }

    IFACEMETHODIMP GetParent(IShellItem** ppsi) override {
        if (ppsi) {
            *ppsi = nullptr;
        }
        return E_NOTIMPL;
    }

    IFACEMETHODIMP GetDisplayName(SIGDN sigdnName, LPWSTR* ppszName) override {
        if (!ppszName) {
            return E_POINTER;
        }
        *ppszName = nullptr;
        if (sigdnName == SIGDN_FILESYSPATH) {
            if (is_virtual_) {
                return E_FAIL;
            }
            return AllocCoTaskMemString(path_, ppszName);
        }
        return E_NOTIMPL;
    }

    IFACEMETHODIMP GetAttributes(SFGAOF, SFGAOF* psfgaoAttribs) override {
        if (psfgaoAttribs) {
            *psfgaoAttribs = 0;
        }
        return E_NOTIMPL;
    }

    IFACEMETHODIMP Compare(IShellItem*, SICHINTF, int* piOrder) override {
        if (piOrder) {
            *piOrder = 0;
        }
        return E_NOTIMPL;
    }

  private:
    std::atomic<long> ref_{1};
    std::wstring path_;
    bool is_virtual_ = false;
};

class MockShellItemArray final : public IShellItemArray {
  public:
    explicit MockShellItemArray(std::vector<ComPtr<IShellItem>> items)
        : items_(std::move(items)) {}

    IFACEMETHODIMP QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (IsEqualIID(riid, IID_IUnknown) || IsEqualIID(riid, IID_IShellItemArray)) {
            *ppv = static_cast<IShellItemArray*>(this);
            AddRef();
            return S_OK;
        }
        return E_NOINTERFACE;
    }

    IFACEMETHODIMP_(ULONG) AddRef() override {
        return static_cast<ULONG>(ref_.fetch_add(1, std::memory_order_relaxed) + 1);
    }

    IFACEMETHODIMP_(ULONG) Release() override {
        const long rem = ref_.fetch_sub(1, std::memory_order_acq_rel) - 1;
        if (rem == 0) {
            delete this;
        }
        return static_cast<ULONG>(rem);
    }

    IFACEMETHODIMP BindToHandler(IBindCtx*, REFGUID, REFIID, void** ppvOut) override {
        if (ppvOut) {
            *ppvOut = nullptr;
        }
        return E_NOTIMPL;
    }

    IFACEMETHODIMP GetPropertyStore(GETPROPERTYSTOREFLAGS, REFIID, void** ppv) override {
        if (ppv) {
            *ppv = nullptr;
        }
        return E_NOTIMPL;
    }

    IFACEMETHODIMP GetPropertyDescriptionList(REFPROPERTYKEY, REFIID, void** ppv) override {
        if (ppv) {
            *ppv = nullptr;
        }
        return E_NOTIMPL;
    }

    IFACEMETHODIMP GetAttributes(SIATTRIBFLAGS, SFGAOF, SFGAOF* psfgaoAttribs) override {
        if (psfgaoAttribs) {
            *psfgaoAttribs = 0;
        }
        return E_NOTIMPL;
    }

    IFACEMETHODIMP GetCount(DWORD* pdwNumItems) override {
        if (!pdwNumItems) {
            return E_POINTER;
        }
        *pdwNumItems = static_cast<DWORD>(items_.size());
        return S_OK;
    }

    IFACEMETHODIMP GetItemAt(DWORD dwIndex, IShellItem** ppsi) override {
        if (!ppsi) {
            return E_POINTER;
        }
        *ppsi = nullptr;
        if (dwIndex >= items_.size()) {
            return E_INVALIDARG;
        }
        *ppsi = items_[dwIndex].Get();
        (*ppsi)->AddRef();
        return S_OK;
    }

    IFACEMETHODIMP EnumItems(IEnumShellItems** ppenumShellItems) override {
        if (ppenumShellItems) {
            *ppenumShellItems = nullptr;
        }
        return E_NOTIMPL;
    }

  private:
    std::atomic<long> ref_{1};
    std::vector<ComPtr<IShellItem>> items_;
};

class MockShellView final : public IShellView, public IFolderView {
  public:
    explicit MockShellView(ComPtr<IShellItem> folder_item)
        : folder_item_(std::move(folder_item)) {}

    IFACEMETHODIMP QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (IsEqualIID(riid, IID_IUnknown) || IsEqualIID(riid, IID_IShellView)) {
            *ppv = static_cast<IShellView*>(this);
        } else if (IsEqualIID(riid, IID_IFolderView)) {
            *ppv = static_cast<IFolderView*>(this);
        } else {
            return E_NOINTERFACE;
        }
        AddRef();
        return S_OK;
    }

    IFACEMETHODIMP_(ULONG) AddRef() override {
        return static_cast<ULONG>(ref_.fetch_add(1, std::memory_order_relaxed) + 1);
    }

    IFACEMETHODIMP_(ULONG) Release() override {
        const long rem = ref_.fetch_sub(1, std::memory_order_acq_rel) - 1;
        if (rem == 0) {
            delete this;
        }
        return static_cast<ULONG>(rem);
    }

    // IOleWindow
    IFACEMETHODIMP GetWindow(HWND* phwnd) override {
        if (phwnd) {
            *phwnd = nullptr;
        }
        return E_NOTIMPL;
    }
    IFACEMETHODIMP ContextSensitiveHelp(BOOL) override { return E_NOTIMPL; }

    // IShellView
    IFACEMETHODIMP TranslateAccelerator(MSG*) override { return E_NOTIMPL; }
    IFACEMETHODIMP EnableModeless(BOOL) override { return E_NOTIMPL; }
    IFACEMETHODIMP UIActivate(UINT) override { return E_NOTIMPL; }
    IFACEMETHODIMP Refresh() override { return E_NOTIMPL; }
    IFACEMETHODIMP CreateViewWindow(IShellView*, LPCFOLDERSETTINGS, IShellBrowser*, RECT*, HWND*) override {
        return E_NOTIMPL;
    }
    IFACEMETHODIMP DestroyViewWindow() override { return E_NOTIMPL; }
    IFACEMETHODIMP GetCurrentInfo(LPFOLDERSETTINGS) override { return E_NOTIMPL; }
    IFACEMETHODIMP AddPropertySheetPages(DWORD, LPFNSVADDPROPSHEETPAGE, LPARAM) override { return E_NOTIMPL; }
    IFACEMETHODIMP SaveViewState() override { return E_NOTIMPL; }
    IFACEMETHODIMP SelectItem(PCUITEMID_CHILD, SVSIF) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetItemObject(UINT, REFIID, void** ppv) override {
        if (ppv) {
            *ppv = nullptr;
        }
        return E_NOTIMPL;
    }

    // IFolderView
    IFACEMETHODIMP GetCurrentViewMode(UINT*) override { return E_NOTIMPL; }
    IFACEMETHODIMP SetCurrentViewMode(UINT) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetFolder(REFIID riid, void** ppv) override {
        if (!ppv) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (!folder_item_) {
            return E_FAIL;
        }
        return folder_item_->QueryInterface(riid, ppv);
    }
    IFACEMETHODIMP Item(int, PITEMID_CHILD*) override { return E_NOTIMPL; }
    IFACEMETHODIMP ItemCount(UINT, int*) override { return E_NOTIMPL; }
    IFACEMETHODIMP Items(UINT, REFIID, void**) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetSelectionMarkedItem(int*) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetFocusedItem(int*) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetItemPosition(PCUITEMID_CHILD, POINT*) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetSpacing(POINT*) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetDefaultSpacing(POINT*) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetAutoArrange() override { return E_NOTIMPL; }
    IFACEMETHODIMP SelectItem(int, DWORD) override { return E_NOTIMPL; }
    IFACEMETHODIMP SelectAndPositionItems(UINT, PCUITEMID_CHILD_ARRAY, POINT*, DWORD) override {
        return E_NOTIMPL;
    }

  private:
    std::atomic<long> ref_{1};
    ComPtr<IShellItem> folder_item_;
};

class MockShellBrowser final : public IShellBrowser {
  public:
    explicit MockShellBrowser(ComPtr<IShellView> view) : view_(std::move(view)) {}

    IFACEMETHODIMP QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (IsEqualIID(riid, IID_IUnknown) || IsEqualIID(riid, IID_IShellBrowser)) {
            *ppv = static_cast<IShellBrowser*>(this);
            AddRef();
            return S_OK;
        }
        return E_NOINTERFACE;
    }

    IFACEMETHODIMP_(ULONG) AddRef() override {
        return static_cast<ULONG>(ref_.fetch_add(1, std::memory_order_relaxed) + 1);
    }

    IFACEMETHODIMP_(ULONG) Release() override {
        const long rem = ref_.fetch_sub(1, std::memory_order_acq_rel) - 1;
        if (rem == 0) {
            delete this;
        }
        return static_cast<ULONG>(rem);
    }

    // IOleWindow
    IFACEMETHODIMP GetWindow(HWND* phwnd) override {
        if (phwnd) {
            *phwnd = nullptr;
        }
        return E_NOTIMPL;
    }
    IFACEMETHODIMP ContextSensitiveHelp(BOOL) override { return E_NOTIMPL; }

    // IShellBrowser
    IFACEMETHODIMP InsertMenusSB(HMENU, LPOLEMENUGROUPWIDTHS) override { return E_NOTIMPL; }
    IFACEMETHODIMP SetMenuSB(HMENU, HOLEMENU, HWND) override { return E_NOTIMPL; }
    IFACEMETHODIMP RemoveMenusSB(HMENU) override { return E_NOTIMPL; }
    IFACEMETHODIMP SetStatusTextSB(LPCWSTR) override { return E_NOTIMPL; }
    IFACEMETHODIMP EnableModelessSB(BOOL) override { return E_NOTIMPL; }
    IFACEMETHODIMP TranslateAcceleratorSB(MSG*, WORD) override { return E_NOTIMPL; }
    IFACEMETHODIMP BrowseObject(PCUIDLIST_RELATIVE, UINT) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetViewStateStream(DWORD, IStream**) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetControlWindow(UINT, HWND*) override { return E_NOTIMPL; }
    IFACEMETHODIMP SendControlMsg(UINT, UINT, WPARAM, LPARAM, LRESULT*) override { return E_NOTIMPL; }
    IFACEMETHODIMP QueryActiveShellView(IShellView** ppshv) override {
        if (!ppshv) {
            return E_POINTER;
        }
        *ppshv = nullptr;
        if (!view_) {
            return E_FAIL;
        }
        *ppshv = view_.Get();
        (*ppshv)->AddRef();
        return S_OK;
    }
    IFACEMETHODIMP OnViewWindowActive(IShellView*) override { return E_NOTIMPL; }
    IFACEMETHODIMP SetToolbarItems(LPTBBUTTONSB, UINT, UINT) override { return E_NOTIMPL; }

  private:
    std::atomic<long> ref_{1};
    ComPtr<IShellView> view_;
};

class MockBrowserSite final : public IServiceProvider {
  public:
    explicit MockBrowserSite(ComPtr<IShellBrowser> browser) : browser_(std::move(browser)) {}

    IFACEMETHODIMP QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (IsEqualIID(riid, IID_IUnknown) || IsEqualIID(riid, IID_IServiceProvider)) {
            *ppv = static_cast<IServiceProvider*>(this);
            AddRef();
            return S_OK;
        }
        return E_NOINTERFACE;
    }

    IFACEMETHODIMP_(ULONG) AddRef() override {
        return static_cast<ULONG>(ref_.fetch_add(1, std::memory_order_relaxed) + 1);
    }

    IFACEMETHODIMP_(ULONG) Release() override {
        const long rem = ref_.fetch_sub(1, std::memory_order_acq_rel) - 1;
        if (rem == 0) {
            delete this;
        }
        return static_cast<ULONG>(rem);
    }

    IFACEMETHODIMP QueryService(REFGUID guidService, REFIID riid, void** ppvObject) override {
        if (!ppvObject) {
            return E_POINTER;
        }
        *ppvObject = nullptr;
        if (IsEqualGUID(guidService, SID_STopLevelBrowser) && browser_) {
            return browser_->QueryInterface(riid, ppvObject);
        }
        return E_NOINTERFACE;
    }

  private:
    std::atomic<long> ref_{1};
    ComPtr<IShellBrowser> browser_;
};

inline ComPtr<IUnknown> MakeBrowserSiteForFolder(std::wstring folder_path, bool is_virtual) {
    ComPtr<IShellItem> folder;
    folder.Attach(new MockShellItem(std::move(folder_path), is_virtual));
    ComPtr<IShellView> view;
    view.Attach(static_cast<IShellView*>(new MockShellView(std::move(folder))));
    ComPtr<IShellBrowser> browser;
    browser.Attach(new MockShellBrowser(std::move(view)));
    ComPtr<IUnknown> site;
    site.Attach(static_cast<IUnknown*>(new MockBrowserSite(std::move(browser))));
    return site;
}

inline ComPtr<IShellItemArray> MakeItemArray(
    const std::vector<std::pair<std::wstring, bool>>& entries) {
    std::vector<ComPtr<IShellItem>> items;
    items.reserve(entries.size());
    for (const auto& [path, is_virtual] : entries) {
        ComPtr<IShellItem> item;
        item.Attach(new MockShellItem(path, is_virtual));
        items.push_back(std::move(item));
    }
    ComPtr<IShellItemArray> arr;
    arr.Attach(new MockShellItemArray(std::move(items)));
    return arr;
}

}  // namespace filetomb::test

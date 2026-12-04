#include "commands.h"

#include "../res/resource.h"
#include "clsid.h"
#include "com_helpers.h"
#include "containers.h"
#include "i18n.h"
#include "launcher.h"

#include <algorithm>
#include <array>
#include <atomic>
#include <string_view>

namespace filetomb {
namespace {

constexpr DWORD kStateProbeLimit = 64u;

#define FILETOMB_WIDE_CAT(s) L##s
#define FILETOMB_WIDE_STR(s) FILETOMB_WIDE_CAT(s)
#define FILETOMB_STRINGIZE_RAW(x) #x
#define FILETOMB_STRINGIZE(x) FILETOMB_STRINGIZE_RAW(x)
#define FILETOMB_WIDE_NUM(x) FILETOMB_WIDE_STR(FILETOMB_STRINGIZE(x))

struct CommandSpec {
    GUID canonical_id;
    i18n::TextId title_id;
    const wchar_t* action;
    bool is_separator;
    bool is_background;
};

constexpr std::array<CommandSpec, 7> kSelectionSpecs = {{
    {kCmdGuidMark1d, i18n::TextId::kExpire1d, L"1d", false, false},
    {kCmdGuidMark7d, i18n::TextId::kExpire7d, L"7d", false, false},
    {kCmdGuidMark30d, i18n::TextId::kExpire30d, L"30d", false, false},
    {kCmdGuidSeparator, i18n::TextId::kRootTitle, L"", true, false},
    {kCmdGuidSpare, i18n::TextId::kSpareForever, L"spare", false, false},
    {kCmdGuidBury, i18n::TextId::kBuryNow, L"bury", false, false},
    {kCmdGuidResurrect, i18n::TextId::kResurrectLatest, L"resurrect", false, false},
}};

constexpr std::array<CommandSpec, 2> kBackgroundSpecs = {{
    {kCmdGuidPolicy, i18n::TextId::kFolderPolicy, L"policy", false, true},
    {kCmdGuidResurrect, i18n::TextId::kResurrectLatest, L"resurrect", false, true},
}};

enum class TargetAvailability {
    kHasFileSystemPath,
    kVirtualOnly,
    kNoContextProvided,
};

bool TryGetItemFileSystemPath(IShellItem* item, WideStr* out_path) noexcept {
    if (!item || !out_path) {
        return false;
    }
    CoTaskMemWideString raw;
    if (FAILED(item->GetDisplayName(SIGDN_FILESYSPATH, raw.Put())) || !raw.Get() || raw.Get()[0] == L'\0') {
        return false;
    }
    return out_path->Assign(raw.Get());
}

bool ResolveFolderFromSite(IUnknown* site, WideStr* out_path, bool* out_had_folder_view) noexcept {
    if (out_had_folder_view) {
        *out_had_folder_view = false;
    }
    if (!site || !out_path) {
        return false;
    }
    ComPtr<IServiceProvider> service_provider;
    if (FAILED(site->QueryInterface(IID_IServiceProvider, reinterpret_cast<void**>(service_provider.Put())))) {
        return false;
    }
    ComPtr<IShellBrowser> browser;
    if (FAILED(service_provider->QueryService(
            SID_STopLevelBrowser, IID_IShellBrowser, reinterpret_cast<void**>(browser.Put())))) {
        return false;
    }
    ComPtr<IShellView> shell_view;
    if (FAILED(browser->QueryActiveShellView(shell_view.Put())) || !shell_view) {
        return false;
    }
    ComPtr<IFolderView> folder_view;
    if (FAILED(shell_view->QueryInterface(IID_IFolderView, reinterpret_cast<void**>(folder_view.Put())))) {
        return false;
    }
    if (out_had_folder_view) {
        *out_had_folder_view = true;
    }
    ComPtr<IShellItem> folder_item;
    if (FAILED(folder_view->GetFolder(IID_IShellItem, reinterpret_cast<void**>(folder_item.Put())))) {
        return false;
    }
    return TryGetItemFileSystemPath(folder_item.Get(), out_path);
}

bool HasFileSystemPathInArray(IShellItemArray* items, DWORD count) noexcept {
    const DWORD limit = std::min(count, kStateProbeLimit);
    WideStr path;
    for (DWORD i = 0; i < limit; ++i) {
        ComPtr<IShellItem> item;
        if (SUCCEEDED(items->GetItemAt(i, item.Put())) && TryGetItemFileSystemPath(item.Get(), &path)) {
            return true;
        }
    }
    return false;
}

TargetAvailability ResolveTargetAvailability(
    IShellItemArray* items, IUnknown* site, bool is_background) noexcept {
    if (items != nullptr) {
        DWORD count = 0;
        if (SUCCEEDED(items->GetCount(&count)) && count > 0) {
            return HasFileSystemPathInArray(items, count)
                       ? TargetAvailability::kHasFileSystemPath
                       : TargetAvailability::kVirtualOnly;
        }
        if (!is_background) {
            return TargetAvailability::kVirtualOnly;
        }
    }
    if (is_background && site != nullptr) {
        WideStr folder;
        bool had_folder_view = false;
        if (ResolveFolderFromSite(site, &folder, &had_folder_view)) {
            return TargetAvailability::kHasFileSystemPath;
        }
        if (had_folder_view) {
            return TargetAvailability::kVirtualOnly;
        }
    }
    return TargetAvailability::kNoContextProvided;
}

OwnedVec<WideStr> CollectFileSystemPaths(
    IShellItemArray* items, IUnknown* site, bool is_background) noexcept {
    OwnedVec<WideStr> paths;
    if (items != nullptr) {
        DWORD count = 0;
        if (SUCCEEDED(items->GetCount(&count))) {
            paths.Reserve(count);
            for (DWORD i = 0; i < count; ++i) {
                ComPtr<IShellItem> item;
                WideStr path;
                if (SUCCEEDED(items->GetItemAt(i, item.Put())) && TryGetItemFileSystemPath(item.Get(), &path)) {
                    paths.PushBack(std::move(path));
                }
            }
        }
    }
    if (paths.Empty() && is_background && site != nullptr) {
        WideStr folder;
        if (ResolveFolderFromSite(site, &folder, nullptr)) {
            paths.PushBack(std::move(folder));
        }
    }
    return paths;
}

class SubCommand final : public IExplorerCommand, public IObjectWithSite {
  public:
    explicit SubCommand(const CommandSpec& spec) noexcept : spec_(spec) {
        ModuleAddRef();
    }

    ~SubCommand() {
        ModuleRelease();
    }

    IFACEMETHODIMP QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (IsEqualIID(riid, IID_IUnknown) || IsEqualIID(riid, IID_IExplorerCommand)) {
            *ppv = static_cast<IExplorerCommand*>(this);
        } else if (IsEqualIID(riid, IID_IObjectWithSite)) {
            *ppv = static_cast<IObjectWithSite*>(this);
        } else {
            return E_NOINTERFACE;
        }
        AddRef();
        return S_OK;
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

    IFACEMETHODIMP GetTitle(IShellItemArray*, LPWSTR* ppszName) override {
        if (!ppszName) {
            return E_POINTER;
        }
        *ppszName = nullptr;
        if (spec_.is_separator) {
            return E_NOTIMPL;
        }
        return AllocCoTaskMemString(i18n::CurrentText(spec_.title_id), ppszName);
    }

    IFACEMETHODIMP GetIcon(IShellItemArray*, LPWSTR* ppszIcon) override {
        if (!ppszIcon) {
            return E_POINTER;
        }
        *ppszIcon = nullptr;
        return E_NOTIMPL;
    }

    IFACEMETHODIMP GetToolTip(IShellItemArray*, LPWSTR* ppszInfotip) override {
        if (!ppszInfotip) {
            return E_POINTER;
        }
        *ppszInfotip = nullptr;
        return E_NOTIMPL;
    }

    IFACEMETHODIMP GetCanonicalName(GUID* pguidCommandName) override {
        if (!pguidCommandName) {
            return E_POINTER;
        }
        *pguidCommandName = spec_.canonical_id;
        return S_OK;
    }

    IFACEMETHODIMP GetState(IShellItemArray* psiItemArray, BOOL, EXPCMDSTATE* pCmdState) override {
        if (!pCmdState) {
            return E_POINTER;
        }
        if (spec_.is_separator || std::wstring_view(spec_.action) == L"resurrect") {
            *pCmdState = ECS_ENABLED;
            return S_OK;
        }
        const auto availability = ResolveTargetAvailability(psiItemArray, site_.Get(), spec_.is_background);
        *pCmdState = (availability == TargetAvailability::kVirtualOnly) ? ECS_HIDDEN : ECS_ENABLED;
        return S_OK;
    }

    IFACEMETHODIMP Invoke(IShellItemArray* psiItemArray, IBindCtx*) override {
        if (spec_.is_separator) {
            return S_OK;
        }
        const auto paths = CollectFileSystemPaths(psiItemArray, site_.Get(), spec_.is_background);
        const std::wstring_view action(spec_.action);
        if (paths.Empty() && action != L"resurrect") {
            return S_OK;
        }
        return launcher::LaunchFromModuleDir(action, paths);
    }

    IFACEMETHODIMP GetFlags(EXPCMDFLAGS* pFlags) override {
        if (!pFlags) {
            return E_POINTER;
        }
        *pFlags = spec_.is_separator ? ECF_ISSEPARATOR : ECF_DEFAULT;
        return S_OK;
    }

    IFACEMETHODIMP EnumSubCommands(IEnumExplorerCommand** ppEnum) override {
        if (!ppEnum) {
            return E_POINTER;
        }
        *ppEnum = nullptr;
        return E_NOTIMPL;
    }

    IFACEMETHODIMP SetSite(IUnknown* pUnkSite) override {
        site_ = ComPtr<IUnknown>(pUnkSite);
        return S_OK;
    }

    IFACEMETHODIMP GetSite(REFIID riid, void** ppvSite) override {
        if (!ppvSite) {
            return E_POINTER;
        }
        *ppvSite = nullptr;
        if (!site_) {
            return E_FAIL;
        }
        return site_->QueryInterface(riid, ppvSite);
    }

  private:
    std::atomic<long> ref_count_{1};
    CommandSpec spec_;
    ComPtr<IUnknown> site_;
};

class EnumCommands final : public IEnumExplorerCommand {
  public:
    EnumCommands(OwnedVec<ComPtr<IExplorerCommand>> commands, size_t index = 0) noexcept
        : commands_(std::move(commands)), index_(index) {
        ModuleAddRef();
    }

    ~EnumCommands() {
        ModuleRelease();
    }

    IFACEMETHODIMP QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (IsEqualIID(riid, IID_IUnknown) || IsEqualIID(riid, IID_IEnumExplorerCommand)) {
            *ppv = static_cast<IEnumExplorerCommand*>(this);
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

    IFACEMETHODIMP Next(ULONG celt, IExplorerCommand** pUICommand, ULONG* pceltFetched) override {
        if (!pUICommand) {
            return E_POINTER;
        }
        if (celt > 1u && !pceltFetched) {
            return E_INVALIDARG;
        }
        ULONG fetched = 0;
        while (fetched < celt && index_ < commands_.Size()) {
            IExplorerCommand* cmd = commands_[index_].Get();
            cmd->AddRef();
            pUICommand[fetched] = cmd;
            ++fetched;
            ++index_;
        }
        if (pceltFetched) {
            *pceltFetched = fetched;
        }
        return fetched == celt ? S_OK : S_FALSE;
    }

    IFACEMETHODIMP Skip(ULONG celt) override {
        const size_t remaining = commands_.Size() - index_;
        if (celt <= remaining) {
            index_ += celt;
            return S_OK;
        }
        index_ = commands_.Size();
        return S_FALSE;
    }

    IFACEMETHODIMP Reset() override {
        index_ = 0;
        return S_OK;
    }

    IFACEMETHODIMP Clone(IEnumExplorerCommand** ppenum) override {
        if (!ppenum) {
            return E_POINTER;
        }
        *ppenum = nullptr;
        OwnedVec<ComPtr<IExplorerCommand>> copy(commands_);
        if (copy.Size() != commands_.Size()) {
            return E_OUTOFMEMORY;
        }
        auto* cloned = HeapNew<EnumCommands>(std::move(copy), index_);
        if (!cloned) {
            return E_OUTOFMEMORY;
        }
        *ppenum = cloned;
        return S_OK;
    }

  private:
    std::atomic<long> ref_count_{1};
    OwnedVec<ComPtr<IExplorerCommand>> commands_;
    size_t index_ = 0;
};

template <size_t N>
HRESULT BuildSubCommandEnum(
    const std::array<CommandSpec, N>& specs,
    IUnknown* site,
    IEnumExplorerCommand** ppEnum) noexcept {
    OwnedVec<ComPtr<IExplorerCommand>> items;
    if (!items.Reserve(N)) {
        return E_OUTOFMEMORY;
    }
    for (const auto& spec : specs) {
        auto* sub = HeapNew<SubCommand>(spec);
        if (!sub) {
            return E_OUTOFMEMORY;
        }
        ComPtr<IExplorerCommand> owned;
        owned.Attach(static_cast<IExplorerCommand*>(sub));
        if (site != nullptr) {
            sub->SetSite(site);
        }
        if (!items.PushBack(std::move(owned))) {
            return E_OUTOFMEMORY;
        }
    }
    auto* enumerator = HeapNew<EnumCommands>(std::move(items));
    if (!enumerator) {
        return E_OUTOFMEMORY;
    }
    *ppEnum = enumerator;
    return S_OK;
}

class RootCommand final : public IExplorerCommand, public IObjectWithSite {
  public:
    explicit RootCommand(MenuContext context) noexcept : context_(context) {
        ModuleAddRef();
    }

    ~RootCommand() {
        ModuleRelease();
    }

    IFACEMETHODIMP QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv) {
            return E_POINTER;
        }
        *ppv = nullptr;
        if (IsEqualIID(riid, IID_IUnknown) || IsEqualIID(riid, IID_IExplorerCommand)) {
            *ppv = static_cast<IExplorerCommand*>(this);
        } else if (IsEqualIID(riid, IID_IObjectWithSite)) {
            *ppv = static_cast<IObjectWithSite*>(this);
        } else {
            return E_NOINTERFACE;
        }
        AddRef();
        return S_OK;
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

    IFACEMETHODIMP GetTitle(IShellItemArray*, LPWSTR* ppszName) override {
        return AllocCoTaskMemString(i18n::CurrentText(i18n::TextId::kRootTitle), ppszName);
    }

    IFACEMETHODIMP GetIcon(IShellItemArray*, LPWSTR* ppszIcon) override {
        if (!ppszIcon) {
            return E_POINTER;
        }
        *ppszIcon = nullptr;
        WideStr icon_ref = GetModulePathW();
        if (icon_ref.Empty() || !icon_ref.Append(L",-" FILETOMB_WIDE_NUM(IDI_FILETOMB))) {
            return E_FAIL;
        }
        return AllocCoTaskMemString(icon_ref.View(), ppszIcon);
    }

    IFACEMETHODIMP GetToolTip(IShellItemArray*, LPWSTR* ppszInfotip) override {
        if (!ppszInfotip) {
            return E_POINTER;
        }
        *ppszInfotip = nullptr;
        return E_NOTIMPL;
    }

    IFACEMETHODIMP GetCanonicalName(GUID* pguidCommandName) override {
        if (!pguidCommandName) {
            return E_POINTER;
        }
        *pguidCommandName = (context_ == MenuContext::kBackground)
                                ? kClsidBackgroundCommand
                                : kClsidSelectionCommand;
        return S_OK;
    }

    IFACEMETHODIMP GetState(IShellItemArray* psiItemArray, BOOL, EXPCMDSTATE* pCmdState) override {
        if (!pCmdState) {
            return E_POINTER;
        }
        const bool is_background = (context_ == MenuContext::kBackground);
        const auto availability = ResolveTargetAvailability(psiItemArray, site_.Get(), is_background);
        *pCmdState = (availability == TargetAvailability::kVirtualOnly) ? ECS_HIDDEN : ECS_ENABLED;
        return S_OK;
    }

    IFACEMETHODIMP Invoke(IShellItemArray*, IBindCtx*) override {
        return S_OK;
    }

    IFACEMETHODIMP GetFlags(EXPCMDFLAGS* pFlags) override {
        if (!pFlags) {
            return E_POINTER;
        }
        *pFlags = ECF_HASSUBCOMMANDS;
        return S_OK;
    }

    IFACEMETHODIMP EnumSubCommands(IEnumExplorerCommand** ppEnum) override {
        if (!ppEnum) {
            return E_POINTER;
        }
        *ppEnum = nullptr;
        if (context_ == MenuContext::kBackground) {
            return BuildSubCommandEnum(kBackgroundSpecs, site_.Get(), ppEnum);
        }
        return BuildSubCommandEnum(kSelectionSpecs, site_.Get(), ppEnum);
    }

    IFACEMETHODIMP SetSite(IUnknown* pUnkSite) override {
        site_ = ComPtr<IUnknown>(pUnkSite);
        return S_OK;
    }

    IFACEMETHODIMP GetSite(REFIID riid, void** ppvSite) override {
        if (!ppvSite) {
            return E_POINTER;
        }
        *ppvSite = nullptr;
        if (!site_) {
            return E_FAIL;
        }
        return site_->QueryInterface(riid, ppvSite);
    }

  private:
    std::atomic<long> ref_count_{1};
    MenuContext context_;
    ComPtr<IUnknown> site_;
};

}  // namespace

HRESULT CreateRootCommand(MenuContext context, REFIID riid, void** ppv) noexcept {
    if (!ppv) {
        return E_POINTER;
    }
    *ppv = nullptr;
    auto* cmd = HeapNew<RootCommand>(context);
    if (!cmd) {
        return E_OUTOFMEMORY;
    }
    const HRESULT hr = cmd->QueryInterface(riid, ppv);
    cmd->Release();
    return hr;
}

}  // namespace filetomb

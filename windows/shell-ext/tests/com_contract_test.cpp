#include "../res/resource.h"
#include "../src/clsid.h"
#include "../src/com_helpers.h"
#include "../src/containers.h"
#include "../src/i18n.h"
#include "../src/launcher.h"
#include "mock_shell_objects.h"

#include <shellapi.h>
#include <winver.h>

#include <cstdint>
#include <cstdio>
#include <cstring>
#include <string>
#include <vector>

namespace {

using namespace filetomb;
using namespace filetomb::test;

using DllGetClassObjectFn = HRESULT(STDAPICALLTYPE*)(REFCLSID, REFIID, LPVOID*);
using DllCanUnloadNowFn = HRESULT(STDAPICALLTYPE*)();

struct TestContext {
    int passed = 0;
    int failed = 0;
};

TestContext g_ctx;

bool CheckTrue(bool cond, const char* expr, const char* file, int line) {
    if (!cond) {
        std::fprintf(stderr, "FAIL [%s:%d]: expected true: %s\n", file, line, expr);
        ++g_ctx.failed;
        return false;
    }
    return true;
}

bool CheckEqWstr(std::wstring_view actual, std::wstring_view expected, const char* file, int line) {
    if (actual != expected) {
        std::fprintf(stderr, "FAIL [%s:%d]: wide string mismatch\n", file, line);
        ++g_ctx.failed;
        return false;
    }
    return true;
}

#define EXPECT_TRUE(cond)                                            \
    if (!CheckTrue(static_cast<bool>(cond), #cond, __FILE__, __LINE__)) { \
        return;                                                      \
    }

#define EXPECT_EQ_WSTR(actual, expected)                             \
    if (!CheckEqWstr((actual), (expected), __FILE__, __LINE__)) {    \
        return;                                                      \
    }

class ScopedEnvVar {
  public:
    ScopedEnvVar(const wchar_t* name, const wchar_t* new_value) : name_(name) {
        const DWORD needed = GetEnvironmentVariableW(name, nullptr, 0);
        if (needed > 0) {
            had_old_ = true;
            old_value_.resize(needed);
            const DWORD written = GetEnvironmentVariableW(name, old_value_.data(), needed);
            old_value_.resize(written);
        }
        SetEnvironmentVariableW(name, new_value);
    }

    ~ScopedEnvVar() {
        SetEnvironmentVariableW(name_.c_str(), had_old_ ? old_value_.c_str() : nullptr);
    }

    void Set(const wchar_t* value) {
        SetEnvironmentVariableW(name_.c_str(), value);
    }

  private:
    std::wstring name_;
    bool had_old_ = false;
    std::wstring old_value_;
};

struct LoadedShellDll {
    HMODULE module = nullptr;
    DllGetClassObjectFn get_class_object = nullptr;
    DllCanUnloadNowFn can_unload_now = nullptr;
    std::wstring path;

    ~LoadedShellDll() {
        if (module) {
            FreeLibrary(module);
        }
    }
};

WideStr MakeWideStr(std::wstring_view s) {
    WideStr w;
    w.Assign(s);
    return w;
}

OwnedVec<WideStr> MakeWideVec(const std::vector<std::wstring>& items) {
    OwnedVec<WideStr> out;
    out.Reserve(items.size());
    for (const auto& s : items) {
        out.PushBack(MakeWideStr(s));
    }
    return out;
}

std::wstring ExeDirectory() {
    const std::wstring exe(GetModulePathW().View());
    const size_t sep = exe.find_last_of(L"\\/");
    return sep == std::wstring::npos ? L"." : exe.substr(0, sep);
}

bool LoadShellDll(const std::wstring& dll_path, LoadedShellDll* out) {
    out->path = dll_path;
    out->module = LoadLibraryW(dll_path.c_str());
    if (!out->module) {
        return false;
    }
    out->get_class_object = reinterpret_cast<DllGetClassObjectFn>(
        reinterpret_cast<void*>(GetProcAddress(out->module, "DllGetClassObject")));
    out->can_unload_now = reinterpret_cast<DllCanUnloadNowFn>(
        reinterpret_cast<void*>(GetProcAddress(out->module, "DllCanUnloadNow")));
    return out->get_class_object != nullptr && out->can_unload_now != nullptr;
}

HRESULT CreateCommandFromDll(
    const LoadedShellDll& dll, REFCLSID clsid, ComPtr<IExplorerCommand>* out) {
    ComPtr<IClassFactory> factory;
    HRESULT hr = dll.get_class_object(clsid, IID_IClassFactory, reinterpret_cast<void**>(factory.Put()));
    if (FAILED(hr)) {
        return hr;
    }
    return factory->CreateInstance(nullptr, IID_IExplorerCommand, reinterpret_cast<void**>(out->Put()));
}

std::vector<ComPtr<IExplorerCommand>> CollectSubCommands(IExplorerCommand* root) {
    std::vector<ComPtr<IExplorerCommand>> subs;
    ComPtr<IEnumExplorerCommand> enumerator;
    if (FAILED(root->EnumSubCommands(enumerator.Put())) || !enumerator) {
        return subs;
    }
    for (;;) {
        IExplorerCommand* raw = nullptr;
        ULONG fetched = 0;
        const HRESULT hr = enumerator->Next(1, &raw, &fetched);
        if (FAILED(hr) || fetched == 0 || !raw) {
            break;
        }
        ComPtr<IExplorerCommand> item;
        item.Attach(raw);
        subs.push_back(std::move(item));
        if (hr == S_FALSE) {
            break;
        }
    }
    return subs;
}

std::wstring QueryTitle(IExplorerCommand* cmd) {
    CoTaskMemWideString title;
    if (FAILED(cmd->GetTitle(nullptr, title.Put())) || !title.Get()) {
        return {};
    }
    return std::wstring(title.Get());
}

std::wstring ReadVersionString(const std::wstring& file_path, const wchar_t* field) {
    DWORD handle = 0;
    const DWORD size = GetFileVersionInfoSizeW(file_path.c_str(), &handle);
    if (size == 0) {
        return {};
    }
    std::vector<BYTE> data(size);
    if (!GetFileVersionInfoW(file_path.c_str(), 0, size, data.data())) {
        return {};
    }
    const std::wstring query = std::wstring(L"\\StringFileInfo\\040904b0\\") + field;
    void* val = nullptr;
    UINT len = 0;
    if (!VerQueryValueW(data.data(), query.c_str(), &val, &len) || !val || len == 0) {
        return {};
    }
    return std::wstring(static_cast<const wchar_t*>(val));
}

struct StubCapture {
    std::vector<std::string> argv_utf8;
    std::string stdin_bytes;
};

bool ReadUint32(const std::string& data, size_t* pos, uint32_t* out) {
    if (*pos + 4u > data.size()) {
        return false;
    }
    const auto* p = reinterpret_cast<const unsigned char*>(data.data() + *pos);
    *out = static_cast<uint32_t>(p[0]) | (static_cast<uint32_t>(p[1]) << 8) |
           (static_cast<uint32_t>(p[2]) << 16) | (static_cast<uint32_t>(p[3]) << 24);
    *pos += 4u;
    return true;
}

bool ParseStubCaptureFile(const std::wstring& path, StubCapture* out) {
    UniqueHandle file(CreateFileW(
        path.c_str(), GENERIC_READ, FILE_SHARE_READ, nullptr, OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL, nullptr));
    if (!file) {
        return false;
    }
    std::string raw;
    char buf[8192];
    for (;;) {
        DWORD n = 0;
        if (!ReadFile(file.Get(), buf, sizeof(buf), &n, nullptr)) {
            return false;
        }
        if (n == 0) {
            break;
        }
        raw.append(buf, n);
    }
    size_t pos = 0;
    uint32_t argc = 0;
    if (!ReadUint32(raw, &pos, &argc)) {
        return false;
    }
    out->argv_utf8.clear();
    for (uint32_t i = 0; i < argc; ++i) {
        uint32_t len = 0;
        if (!ReadUint32(raw, &pos, &len) || pos + len > raw.size()) {
            return false;
        }
        out->argv_utf8.emplace_back(raw.data() + pos, len);
        pos += len;
    }
    uint32_t stdin_len = 0;
    if (!ReadUint32(raw, &pos, &stdin_len) || pos + stdin_len != raw.size()) {
        return false;
    }
    out->stdin_bytes.assign(raw.data() + pos, stdin_len);
    return true;
}

std::string WideToUtf8Test(std::wstring_view text) {
    OwnedVec<WideStr> single;
    single.PushBack(MakeWideStr(text));
    ByteStr out;
    launcher::EncodePathsUtf8Nul(single, &out);
    return std::string(out.View());
}

std::vector<std::wstring> BuildLargePathBatch() {
    std::vector<std::wstring> paths;
    paths.reserve(550);
    for (int i = 0; i < 550; ++i) {
        paths.push_back(
            L"C:\\\u6D4B\u8BD5 \u76EE\u5F55\\nested_workspace_long_directory_segment_abcdefghijklmnopqrstuvwxyz_0123456789\\batch_sub_" +
            std::to_wstring(i) +
            L"\\file & % ! ' $(echo) \u6587\u4EF6\u5893\u7891_item_" + std::to_wstring(i) + L".txt");
    }
    return paths;
}

std::wstring MakeTempTestDir(const wchar_t* tag) {
    wchar_t temp_root[MAX_PATH]{};
    GetTempPathW(MAX_PATH, temp_root);
    const std::wstring dir = std::wstring(temp_root) + L"filetomb-shell-test-" + tag + L"-" +
                             std::to_wstring(GetCurrentProcessId()) + L"-" +
                             std::to_wstring(GetTickCount64());
    CreateDirectoryW(dir.c_str(), nullptr);
    return dir;
}

void RemoveTempFileAndDir(const std::wstring& dir, const std::vector<std::wstring>& files) {
    for (const auto& f : files) {
        DeleteFileW(f.c_str());
    }
    RemoveDirectoryW(dir.c_str());
}

void TestDllExportsAndVersionResource(const std::wstring& dll_path) {
    LoadedShellDll dll;
    EXPECT_TRUE(LoadShellDll(dll_path, &dll));
    EXPECT_TRUE(dll.can_unload_now() == S_OK);

    EXPECT_EQ_WSTR(ReadVersionString(dll_path, L"ProductName"), L"FileTomb \u6587\u4EF6\u5893\u7891");
    EXPECT_EQ_WSTR(ReadVersionString(dll_path, L"FileDescription"), L"FileTomb Windows 11 Explorer Context Menu");
    EXPECT_EQ_WSTR(ReadVersionString(dll_path, L"OriginalFilename"), L"filetomb-shell.dll");
    ++g_ctx.passed;
}

void TestClassFactoryDispatchAndLocks(const std::wstring& dll_path) {
    LoadedShellDll dll;
    EXPECT_TRUE(LoadShellDll(dll_path, &dll));

    constexpr CLSID kUnknown = {
        0x11111111u, 0x2222u, 0x3333u, {0x44u, 0x55u, 0x66u, 0x77u, 0x88u, 0x99u, 0xaau, 0xbbu}};
    ComPtr<IClassFactory> missing;
    EXPECT_TRUE(dll.get_class_object(kUnknown, IID_IClassFactory, reinterpret_cast<void**>(missing.Put())) ==
                CLASS_E_CLASSNOTAVAILABLE);

    {
        ComPtr<IClassFactory> sel_factory;
        EXPECT_TRUE(SUCCEEDED(dll.get_class_object(
            kClsidSelectionCommand, IID_IClassFactory, reinterpret_cast<void**>(sel_factory.Put()))));
        EXPECT_TRUE(dll.can_unload_now() == S_FALSE);

        ComPtr<IUnknown> outer;
        outer.Attach(new MockBareSite());
        ComPtr<IExplorerCommand> agg;
        EXPECT_TRUE(sel_factory->CreateInstance(
                        outer.Get(), IID_IExplorerCommand, reinterpret_cast<void**>(agg.Put())) ==
                    CLASS_E_NOAGGREGATION);

        EXPECT_TRUE(SUCCEEDED(sel_factory->LockServer(TRUE)));
        EXPECT_TRUE(dll.can_unload_now() == S_FALSE);
        EXPECT_TRUE(SUCCEEDED(sel_factory->LockServer(FALSE)));
    }
    EXPECT_TRUE(dll.can_unload_now() == S_OK);
    ++g_ctx.passed;
}

void TestI18nResolutionLogic() {
    using i18n::Language;
    using i18n::ResolveLanguageFrom;

    EXPECT_TRUE(ResolveLanguageFrom(L"", L"", L"zh-CN") == Language::kChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"zh-CN") == Language::kChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"AUTO", L"zh-Hans") == Language::kChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"zh-Hans-CN") == Language::kChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"zh-SG") == Language::kChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"zh") == Language::kChinese);

    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"zh-TW") == Language::kTraditionalChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"zh-HK") == Language::kTraditionalChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"zh-MO") == Language::kTraditionalChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"zh-Hant") == Language::kTraditionalChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"zh-Hant-TW") == Language::kTraditionalChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"ja") == Language::kJapanese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"ja-JP") == Language::kJapanese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"en-US") == Language::kEnglish);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"ko-KR") == Language::kEnglish);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"POSIX") == Language::kEnglish);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"auto", L"") == Language::kEnglish);

    EXPECT_TRUE(ResolveLanguageFrom(L"", L"zh-CN", L"en-US") == Language::kChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"zh-TW", L"en-US") == Language::kTraditionalChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"ja", L"en-US") == Language::kJapanese);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"en", L"zh-CN") == Language::kEnglish);
    EXPECT_TRUE(ResolveLanguageFrom(L"", L"invalid-value", L"zh-CN") == Language::kEnglish);

    EXPECT_TRUE(ResolveLanguageFrom(L"en", L"zh-CN", L"zh-CN") == Language::kEnglish);
    EXPECT_TRUE(ResolveLanguageFrom(L"zh-CN", L"en", L"en-US") == Language::kChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"zh-TW", L"en", L"en-US") == Language::kTraditionalChinese);
    EXPECT_TRUE(ResolveLanguageFrom(L"ja-JP", L"zh-CN", L"en-US") == Language::kJapanese);

    EXPECT_TRUE(i18n::ReadRegistryLanguageValue(
                    HKEY_CURRENT_USER, L"Software\\FileTomb\\__ContractTestNonExistent__", L"Language")
                    .Empty());
    ++g_ctx.passed;
}

void TestDynamicBilingualMenusAndIcon(const std::wstring& dll_path) {
    LoadedShellDll dll;
    EXPECT_TRUE(LoadShellDll(dll_path, &dll));

    ScopedEnvVar lang_env(L"OBIT_LANG", L"zh-CN");
    {
        ComPtr<IExplorerCommand> sel_root;
        ComPtr<IExplorerCommand> bg_root;
        EXPECT_TRUE(SUCCEEDED(CreateCommandFromDll(dll, kClsidSelectionCommand, &sel_root)));
        EXPECT_TRUE(SUCCEEDED(CreateCommandFromDll(dll, kClsidBackgroundCommand, &bg_root)));

        EXPCMDFLAGS sel_flags = ECF_DEFAULT;
        EXPCMDFLAGS bg_flags = ECF_DEFAULT;
        EXPECT_TRUE(SUCCEEDED(sel_root->GetFlags(&sel_flags)) && (sel_flags & ECF_HASSUBCOMMANDS) != 0);
        EXPECT_TRUE(SUCCEEDED(bg_root->GetFlags(&bg_flags)) && (bg_flags & ECF_HASSUBCOMMANDS) != 0);

        GUID sel_canon{};
        GUID bg_canon{};
        EXPECT_TRUE(SUCCEEDED(sel_root->GetCanonicalName(&sel_canon)) &&
                    IsEqualGUID(sel_canon, kClsidSelectionCommand));
        EXPECT_TRUE(SUCCEEDED(bg_root->GetCanonicalName(&bg_canon)) &&
                    IsEqualGUID(bg_canon, kClsidBackgroundCommand));

        const std::wstring expected_icon = dll_path + L",-101";
        CoTaskMemWideString sel_icon;
        CoTaskMemWideString bg_icon;
        EXPECT_TRUE(SUCCEEDED(sel_root->GetIcon(nullptr, sel_icon.Put())) && sel_icon.Get() != nullptr);
        EXPECT_TRUE(SUCCEEDED(bg_root->GetIcon(nullptr, bg_icon.Put())) && bg_icon.Get() != nullptr);
        EXPECT_EQ_WSTR(sel_icon.Get(), expected_icon);
        EXPECT_EQ_WSTR(bg_icon.Get(), expected_icon);

        HICON large_icon = nullptr;
        HICON small_icon = nullptr;
        const UINT extracted = ExtractIconExW(dll_path.c_str(), -IDI_FILETOMB, &large_icon, &small_icon, 1);
        EXPECT_TRUE(extracted >= 1u && (large_icon != nullptr || small_icon != nullptr));
        if (large_icon) {
            DestroyIcon(large_icon);
        }
        if (small_icon) {
            DestroyIcon(small_icon);
        }
        HICON loaded_icon = static_cast<HICON>(
            LoadImageW(dll.module, MAKEINTRESOURCEW(IDI_FILETOMB), IMAGE_ICON, 32, 32, 0));
        EXPECT_TRUE(loaded_icon != nullptr);
        DestroyIcon(loaded_icon);

        EXPECT_EQ_WSTR(QueryTitle(sel_root.Get()), L"\u6587\u4EF6\u5893\u7891");
        EXPECT_EQ_WSTR(QueryTitle(bg_root.Get()), L"\u6587\u4EF6\u5893\u7891");

        const auto sel_subs = CollectSubCommands(sel_root.Get());
        EXPECT_TRUE(sel_subs.size() == 7u);

        const std::wstring expected_sel_zh[7] = {
            L"\u8BBE\u5BFF\u547D \u00B7 1 \u5929",
            L"\u8BBE\u5BFF\u547D \u00B7 7 \u5929",
            L"\u8BBE\u5BFF\u547D \u00B7 30 \u5929",
            L"",
            L"\u9976\u547D\uFF08\u6C38\u4E45\u4FDD\u7559\uFF09",
            L"\u73B0\u5728\u57CB\u6389\uFF08\u53EF\u6062\u590D\uFF09",
            L"\u590D\u6D3B\u6700\u8FD1\u4E0B\u846C\u7684",
        };
        const GUID expected_sel_guids[7] = {
            kCmdGuidMark1d,
            kCmdGuidMark7d,
            kCmdGuidMark30d,
            kCmdGuidSeparator,
            kCmdGuidSpare,
            kCmdGuidBury,
            kCmdGuidResurrect,
        };
        for (size_t i = 0; i < sel_subs.size(); ++i) {
            EXPCMDFLAGS flags = ECF_DEFAULT;
            EXPECT_TRUE(SUCCEEDED(sel_subs[i]->GetFlags(&flags)));
            EXPECT_TRUE((flags & ECF_HASSUBCOMMANDS) == 0);
            ComPtr<IEnumExplorerCommand> nested;
            EXPECT_TRUE(sel_subs[i]->EnumSubCommands(nested.Put()) == E_NOTIMPL && !nested);

            GUID canon{};
            EXPECT_TRUE(SUCCEEDED(sel_subs[i]->GetCanonicalName(&canon)) &&
                        IsEqualGUID(canon, expected_sel_guids[i]));
            EXPCMDSTATE st = ECS_DISABLED;
            EXPECT_TRUE(SUCCEEDED(sel_subs[i]->GetState(nullptr, FALSE, &st)) && st == ECS_ENABLED);

            if (i == 3u) {
                EXPECT_TRUE((flags & ECF_ISSEPARATOR) != 0);
                CoTaskMemWideString sep_title;
                EXPECT_TRUE(sel_subs[i]->GetTitle(nullptr, sep_title.Put()) == E_NOTIMPL &&
                            sep_title.Get() == nullptr);
            } else {
                EXPECT_TRUE((flags & ECF_ISSEPARATOR) == 0);
                EXPECT_EQ_WSTR(QueryTitle(sel_subs[i].Get()), expected_sel_zh[i]);
            }
        }

        const auto bg_subs = CollectSubCommands(bg_root.Get());
        EXPECT_TRUE(bg_subs.size() == 2u);
        const std::wstring expected_bg_zh[2] = {
            L"\u8BBE\u7F6E\u6587\u4EF6\u5939\u7B56\u7565",
            L"\u590D\u6D3B\u6700\u8FD1\u4E0B\u846C\u7684",
        };
        const GUID expected_bg_guids[2] = {kCmdGuidPolicy, kCmdGuidResurrect};
        for (size_t i = 0; i < bg_subs.size(); ++i) {
            EXPCMDFLAGS flags = ECF_DEFAULT;
            EXPECT_TRUE(SUCCEEDED(bg_subs[i]->GetFlags(&flags)));
            EXPECT_TRUE((flags & ECF_HASSUBCOMMANDS) == 0 && (flags & ECF_ISSEPARATOR) == 0);
            ComPtr<IEnumExplorerCommand> nested;
            EXPECT_TRUE(bg_subs[i]->EnumSubCommands(nested.Put()) == E_NOTIMPL && !nested);

            GUID canon{};
            EXPECT_TRUE(SUCCEEDED(bg_subs[i]->GetCanonicalName(&canon)) &&
                        IsEqualGUID(canon, expected_bg_guids[i]));
            EXPECT_EQ_WSTR(QueryTitle(bg_subs[i].Get()), expected_bg_zh[i]);
        }

        lang_env.Set(L"en");
        EXPECT_EQ_WSTR(QueryTitle(sel_root.Get()), L"FileTomb");
        EXPECT_EQ_WSTR(QueryTitle(bg_root.Get()), L"FileTomb");

        const std::wstring expected_sel_en[7] = {
            L"Expire in 1 day",
            L"Expire in 7 days",
            L"Expire in 30 days",
            L"",
            L"Spare (Keep forever)",
            L"Bury now (recoverable)",
            L"Resurrect the most recent burial",
        };
        for (size_t i = 0; i < sel_subs.size(); ++i) {
            if (i != 3u) {
                EXPECT_EQ_WSTR(QueryTitle(sel_subs[i].Get()), expected_sel_en[i]);
            }
        }
        EXPECT_EQ_WSTR(QueryTitle(bg_subs[0].Get()), L"Set folder policy");
        EXPECT_EQ_WSTR(QueryTitle(bg_subs[1].Get()), L"Resurrect the most recent burial");

        lang_env.Set(L"zh-TW");
        EXPECT_EQ_WSTR(QueryTitle(sel_root.Get()), L"\u6587\u4EF6\u5893\u7891");
        EXPECT_EQ_WSTR(QueryTitle(bg_root.Get()), L"\u6587\u4EF6\u5893\u7891");
        const std::wstring expected_sel_zhtw[7] = {
            L"\u8A2D\u58FD\u547D \u00B7 1 \u5929",
            L"\u8A2D\u58FD\u547D \u00B7 7 \u5929",
            L"\u8A2D\u58FD\u547D \u00B7 30 \u5929",
            L"",
            L"\u9952\u547D\uFF08\u6C38\u4E45\u4FDD\u7559\uFF09",
            L"\u7ACB\u5373\u4E0B\u846C\uFF08\u53EF\u9084\u539F\uFF09",
            L"\u5FA9\u6D3B\u6700\u8FD1\u4E0B\u846C\u7684\u9805\u76EE",
        };
        for (size_t i = 0; i < sel_subs.size(); ++i) {
            if (i != 3u) {
                EXPECT_EQ_WSTR(QueryTitle(sel_subs[i].Get()), expected_sel_zhtw[i]);
            }
        }
        EXPECT_EQ_WSTR(QueryTitle(bg_subs[0].Get()), L"\u8A2D\u5B9A\u8CC7\u6599\u593E\u653F\u7B56");
        EXPECT_EQ_WSTR(QueryTitle(bg_subs[1].Get()), L"\u5FA9\u6D3B\u6700\u8FD1\u4E0B\u846C\u7684\u9805\u76EE");

        lang_env.Set(L"ja");
        EXPECT_EQ_WSTR(QueryTitle(sel_root.Get()), L"FileTomb");
        EXPECT_EQ_WSTR(QueryTitle(bg_root.Get()), L"FileTomb");
        const std::wstring expected_sel_ja[7] = {
            L"\u5BFF\u547D\u3092\u8A2D\u5B9A \u00B7 1 \u65E5",
            L"\u5BFF\u547D\u3092\u8A2D\u5B9A \u00B7 7 \u65E5",
            L"\u5BFF\u547D\u3092\u8A2D\u5B9A \u00B7 30 \u65E5",
            L"",
            L"\u4FDD\u8B77\uFF08\u6C38\u4E45\u4FDD\u6301\uFF09",
            L"\u4ECA\u3059\u3050\u57CB\u846C\uFF08\u5FA9\u5143\u53EF\u80FD\uFF09",
            L"\u76F4\u524D\u306E\u57CB\u846C\u3092\u5FA9\u6D3B",
        };
        for (size_t i = 0; i < sel_subs.size(); ++i) {
            if (i != 3u) {
                EXPECT_EQ_WSTR(QueryTitle(sel_subs[i].Get()), expected_sel_ja[i]);
            }
        }
        EXPECT_EQ_WSTR(QueryTitle(bg_subs[0].Get()), L"\u30D5\u30A9\u30EB\u30C0\u30FC\u30DD\u30EA\u30B7\u30FC\u3092\u8A2D\u5B9A");
        EXPECT_EQ_WSTR(QueryTitle(bg_subs[1].Get()), L"\u76F4\u524D\u306E\u57CB\u846C\u3092\u5FA9\u6D3B");
    }

    EXPECT_TRUE(dll.can_unload_now() == S_OK);
    ++g_ctx.passed;
}

void TestEnumeratorContract(const std::wstring& dll_path) {
    LoadedShellDll dll;
    EXPECT_TRUE(LoadShellDll(dll_path, &dll));

    {
        ComPtr<IExplorerCommand> sel_root;
        EXPECT_TRUE(SUCCEEDED(CreateCommandFromDll(dll, kClsidSelectionCommand, &sel_root)));

        ComPtr<IEnumExplorerCommand> en;
        EXPECT_TRUE(SUCCEEDED(sel_root->EnumSubCommands(en.Put())) && en);

        IExplorerCommand* batch[2]{};
        EXPECT_TRUE(en->Next(2, batch, nullptr) == E_INVALIDARG);

        ULONG fetched = 0;
        EXPECT_TRUE(en->Next(2, batch, &fetched) == S_OK && fetched == 2u);
        batch[0]->Release();
        batch[1]->Release();

        ComPtr<IEnumExplorerCommand> cloned;
        EXPECT_TRUE(SUCCEEDED(en->Clone(cloned.Put())) && cloned);
        EXPECT_TRUE(en->Skip(4) == S_OK);
        EXPECT_TRUE(en->Skip(2) == S_FALSE);

        ULONG remaining = 0;
        IExplorerCommand* one = nullptr;
        while (cloned->Next(1, &one, &fetched) == S_OK && fetched == 1u) {
            ++remaining;
            one->Release();
        }
        EXPECT_TRUE(remaining == 5u);

        EXPECT_TRUE(SUCCEEDED(en->Reset()));
        EXPECT_TRUE(en->Skip(7) == S_OK);
    }

    EXPECT_TRUE(dll.can_unload_now() == S_OK);
    ++g_ctx.passed;
}

void TestSitePropagationAndVirtualItems(const std::wstring& dll_path) {
    LoadedShellDll dll;
    EXPECT_TRUE(LoadShellDll(dll_path, &dll));

    {
        ComPtr<IExplorerCommand> sel_root;
        ComPtr<IExplorerCommand> bg_root;
        EXPECT_TRUE(SUCCEEDED(CreateCommandFromDll(dll, kClsidSelectionCommand, &sel_root)));
        EXPECT_TRUE(SUCCEEDED(CreateCommandFromDll(dll, kClsidBackgroundCommand, &bg_root)));

        ComPtr<IObjectWithSite> bg_site_iface;
        EXPECT_TRUE(SUCCEEDED(bg_root->QueryInterface(
            IID_IObjectWithSite, reinterpret_cast<void**>(bg_site_iface.Put()))));
        ComPtr<IUnknown> existing_site;
        EXPECT_TRUE(bg_site_iface->GetSite(IID_IUnknown, reinterpret_cast<void**>(existing_site.Put())) == E_FAIL);

        ComPtr<IUnknown> fs_site = MakeBrowserSiteForFolder(L"C:\\Users\\demo\\Documents", false);
        EXPECT_TRUE(SUCCEEDED(bg_site_iface->SetSite(fs_site.Get())));

        ComPtr<IUnknown> fetched_site;
        EXPECT_TRUE(SUCCEEDED(bg_site_iface->GetSite(
            IID_IUnknown, reinterpret_cast<void**>(fetched_site.Put()))));
        EXPECT_TRUE(fetched_site.Get() == fs_site.Get());

        const auto bg_subs = CollectSubCommands(bg_root.Get());
        EXPECT_TRUE(bg_subs.size() == 2u);
        for (const auto& sub : bg_subs) {
            ComPtr<IObjectWithSite> sub_site_iface;
            EXPECT_TRUE(SUCCEEDED(sub->QueryInterface(
                IID_IObjectWithSite, reinterpret_cast<void**>(sub_site_iface.Put()))));
            ComPtr<IUnknown> sub_site;
            EXPECT_TRUE(SUCCEEDED(sub_site_iface->GetSite(
                IID_IUnknown, reinterpret_cast<void**>(sub_site.Put()))));
            EXPECT_TRUE(sub_site.Get() == fs_site.Get());
        }

        EXPCMDSTATE state = ECS_DISABLED;
        EXPECT_TRUE(SUCCEEDED(bg_root->GetState(nullptr, FALSE, &state)) && state == ECS_ENABLED);

        ComPtr<IUnknown> virtual_site = MakeBrowserSiteForFolder(L"", true);
        EXPECT_TRUE(SUCCEEDED(bg_site_iface->SetSite(virtual_site.Get())));
        EXPECT_TRUE(SUCCEEDED(bg_root->GetState(nullptr, FALSE, &state)) && state == ECS_HIDDEN);

        const auto bg_virtual_subs = CollectSubCommands(bg_root.Get());
        EXPECT_TRUE(SUCCEEDED(bg_virtual_subs[0]->GetState(nullptr, FALSE, &state)) && state == ECS_HIDDEN);
        EXPECT_TRUE(SUCCEEDED(bg_virtual_subs[0]->Invoke(nullptr, nullptr)));

        EXPECT_TRUE(SUCCEEDED(bg_site_iface->SetSite(nullptr)));

        const auto fs_items = MakeItemArray({{L"C:\\temp\\notes.txt", false}});
        const auto virtual_items = MakeItemArray({{L"", true}, {L"", true}});
        EXPECT_TRUE(SUCCEEDED(sel_root->GetState(fs_items.Get(), FALSE, &state)) && state == ECS_ENABLED);
        EXPECT_TRUE(SUCCEEDED(sel_root->GetState(virtual_items.Get(), FALSE, &state)) && state == ECS_HIDDEN);

        const auto sel_subs = CollectSubCommands(sel_root.Get());
        EXPECT_TRUE(SUCCEEDED(sel_subs[0]->GetState(virtual_items.Get(), FALSE, &state)) && state == ECS_HIDDEN);
        EXPECT_TRUE(SUCCEEDED(sel_subs[4]->GetState(virtual_items.Get(), FALSE, &state)) && state == ECS_HIDDEN);
        EXPECT_TRUE(SUCCEEDED(sel_subs[5]->GetState(virtual_items.Get(), FALSE, &state)) && state == ECS_HIDDEN);
        EXPECT_TRUE(SUCCEEDED(sel_subs[0]->Invoke(virtual_items.Get(), nullptr)));
    }

    EXPECT_TRUE(dll.can_unload_now() == S_OK);
    ++g_ctx.passed;
}

void TestContainerOverflowGuards() {
    constexpr size_t kSizeMax = static_cast<size_t>(-1);
    const volatile size_t near_max_chars = ByteStr::kMaxChars - 16u;

    ByteStr bytes;
    EXPECT_TRUE(!bytes.Reserve(kSizeMax));
    EXPECT_TRUE(!bytes.Reserve(ByteStr::kMaxChars + 1u));
    EXPECT_TRUE(!bytes.Resize(kSizeMax));
    EXPECT_TRUE(!bytes.AppendRepeat(kSizeMax, 'a'));
    EXPECT_TRUE(!bytes.AppendRepeat(kSizeMax - 1u, 'a'));
    EXPECT_TRUE(bytes.Assign("abc"));
    EXPECT_TRUE(!bytes.AppendRepeat(kSizeMax - 2u, 'x'));
    EXPECT_TRUE(!bytes.AppendRepeat((kSizeMax / 2u) + 16u, 'x'));
    // Exercises the doubling loop cap without overflowing or hanging.
    EXPECT_TRUE(!bytes.AppendRepeat(near_max_chars, 'x'));
    EXPECT_TRUE(bytes.View() == "abc");

    WideStr wide;
    EXPECT_TRUE(!wide.Reserve(kSizeMax));
    EXPECT_TRUE(!wide.Reserve(WideStr::kMaxChars + 1u));
    EXPECT_TRUE(wide.Assign(L"ok"));
    EXPECT_TRUE(!wide.AppendRepeat(WideStr::kMaxChars, L'z'));
    EXPECT_EQ_WSTR(wide.View(), L"ok");

    OwnedVec<int> vec;
    EXPECT_TRUE(!vec.Reserve(kSizeMax));
    EXPECT_TRUE(!vec.Reserve(OwnedVec<int>::kMaxCap + 1u));
    EXPECT_TRUE(!vec.Resize(kSizeMax));
    EXPECT_TRUE(vec.PushBack(42));
    EXPECT_TRUE(vec.Size() == 1u && vec[0] == 42);
    ++g_ctx.passed;
}

void TestLauncherFormattingAndLargeEncoding() {
    EXPECT_TRUE(launcher::IsAllowedAction(L"1d"));
    EXPECT_TRUE(launcher::IsAllowedAction(L"7d"));
    EXPECT_TRUE(launcher::IsAllowedAction(L"30d"));
    EXPECT_TRUE(launcher::IsAllowedAction(L"spare"));
    EXPECT_TRUE(launcher::IsAllowedAction(L"bury"));
    EXPECT_TRUE(launcher::IsAllowedAction(L"resurrect"));
    EXPECT_TRUE(launcher::IsAllowedAction(L"policy"));
    EXPECT_TRUE(!launcher::IsAllowedAction(L""));
    EXPECT_TRUE(!launcher::IsAllowedAction(L"2d"));
    EXPECT_TRUE(!launcher::IsAllowedAction(L"BURY"));
    EXPECT_TRUE(!launcher::IsAllowedAction(L"1d & calc"));
    EXPECT_TRUE(!launcher::IsAllowedAction(L"--help"));

    WideStr cmd;
    EXPECT_TRUE(launcher::ComposeLaunchCommandLine(
        L"C:\\Program Files\\FileTomb\\obitd.exe",
        L"C:\\Program Files\\FileTomb\\obit.exe",
        L"7d",
        &cmd));
    EXPECT_EQ_WSTR(
        cmd.View(),
        L"\"C:\\Program Files\\FileTomb\\obitd.exe\" --context-menu-stdin "
        L"\"C:\\Program Files\\FileTomb\\obit.exe\" 7d");
    EXPECT_TRUE(!launcher::ComposeLaunchCommandLine(L"C:\\a\\obitd.exe", L"C:\\a\\obit.exe", L"bad", &cmd));

    WideStr obitd_exe;
    WideStr obit_exe;
    EXPECT_TRUE(launcher::ResolveSiblingExecutables(
        L"C:\\Users\\alice\\AppData\\Local\\FileTomb\\filetomb-shell.dll", &obitd_exe, &obit_exe));
    EXPECT_EQ_WSTR(obitd_exe.View(), L"C:\\Users\\alice\\AppData\\Local\\FileTomb\\obitd.exe");
    EXPECT_EQ_WSTR(obit_exe.View(), L"C:\\Users\\alice\\AppData\\Local\\FileTomb\\obit.exe");

    OwnedVec<WideStr> empty_paths;
    ByteStr payload;
    EXPECT_TRUE(launcher::EncodePathsUtf8Nul(empty_paths, &payload));
    EXPECT_TRUE(payload.Empty());

    const auto many_paths = MakeWideVec(BuildLargePathBatch());
    EXPECT_TRUE(launcher::EncodePathsUtf8Nul(many_paths, &payload));
    EXPECT_TRUE(payload.Size() > 65536u);
    EXPECT_TRUE(payload.Back() != '\0');

    size_t nul_count = 0;
    for (char ch : payload.View()) {
        if (ch == '\0') {
            ++nul_count;
        }
    }
    EXPECT_TRUE(nul_count == 549u);
    ++g_ctx.passed;
}

void TestEndToEndPipeAndComInvoke(const std::wstring& build_dir) {
    const std::wstring src_dll = build_dir + L"\\filetomb-shell.dll";
    const std::wstring src_stub = build_dir + L"\\stdin_stub.exe";
    const std::wstring temp_dir = MakeTempTestDir(L"e2e");

    const std::wstring temp_dll = temp_dir + L"\\filetomb-shell.dll";
    const std::wstring temp_obitd = temp_dir + L"\\obitd.exe";
    const std::wstring temp_obit = temp_dir + L"\\obit.exe";
    const std::wstring capture_large = temp_dir + L"\\capture_large.bin";
    const std::wstring capture_empty = temp_dir + L"\\capture_empty.bin";
    const std::wstring capture_com = temp_dir + L"\\capture_com.bin";

    struct Cleanup {
        std::wstring dir;
        std::vector<std::wstring> files;
        ~Cleanup() { RemoveTempFileAndDir(dir, files); }
    } cleanup{temp_dir, {capture_large, capture_empty, capture_com, temp_obit, temp_obitd, temp_dll}};

    EXPECT_TRUE(CopyFileW(src_dll.c_str(), temp_dll.c_str(), FALSE) != FALSE);
    EXPECT_TRUE(CopyFileW(src_stub.c_str(), temp_obitd.c_str(), FALSE) != FALSE);
    {
        UniqueHandle dummy(CreateFileW(
            temp_obit.c_str(), GENERIC_WRITE, 0, nullptr, CREATE_ALWAYS, FILE_ATTRIBUTE_NORMAL, nullptr));
        EXPECT_TRUE(static_cast<bool>(dummy));
    }

    const WideStr obitd_w = MakeWideStr(temp_obitd);
    const WideStr obit_w = MakeWideStr(temp_obit);

    // Part A: 550 long paths (> 75 KB) over real anonymous pipe with Chinese & shell metachars.
    const auto many_paths = MakeWideVec(BuildLargePathBatch());
    ByteStr expected_large;
    EXPECT_TRUE(launcher::EncodePathsUtf8Nul(many_paths, &expected_large));
    EXPECT_TRUE(expected_large.Size() > 65536u);

    {
        ScopedEnvVar stub_out(L"FILETOMB_STUB_OUT", capture_large.c_str());
        UniqueHandle child;
        EXPECT_TRUE(SUCCEEDED(
            launcher::LaunchWithStdin(obitd_w, obit_w, L"7d", many_paths, child.Put())));
        EXPECT_TRUE(static_cast<bool>(child));
        EXPECT_TRUE(WaitForSingleObject(child.Get(), 10000u) == WAIT_OBJECT_0);
        DWORD exit_code = 999u;
        EXPECT_TRUE(GetExitCodeProcess(child.Get(), &exit_code) && exit_code == 0u);
    }
    StubCapture cap_large;
    EXPECT_TRUE(ParseStubCaptureFile(capture_large, &cap_large));
    EXPECT_TRUE(cap_large.argv_utf8.size() == 4u);
    EXPECT_TRUE(cap_large.argv_utf8[1] == "--context-menu-stdin");
    EXPECT_TRUE(cap_large.argv_utf8[2] == WideToUtf8Test(temp_obit));
    EXPECT_TRUE(cap_large.argv_utf8[3] == "7d");
    EXPECT_TRUE(cap_large.stdin_bytes == std::string(expected_large.View()));

    // Part B: Empty stdin allowed for resurrect.
    {
        ScopedEnvVar stub_out(L"FILETOMB_STUB_OUT", capture_empty.c_str());
        OwnedVec<WideStr> none;
        UniqueHandle child;
        EXPECT_TRUE(SUCCEEDED(
            launcher::LaunchWithStdin(obitd_w, obit_w, L"resurrect", none, child.Put())));
        EXPECT_TRUE(WaitForSingleObject(child.Get(), 10000u) == WAIT_OBJECT_0);
        DWORD exit_code = 999u;
        EXPECT_TRUE(GetExitCodeProcess(child.Get(), &exit_code) && exit_code == 0u);
    }
    StubCapture cap_empty;
    EXPECT_TRUE(ParseStubCaptureFile(capture_empty, &cap_empty));
    EXPECT_TRUE(cap_empty.argv_utf8.size() == 4u);
    EXPECT_TRUE(cap_empty.argv_utf8[1] == "--context-menu-stdin");
    EXPECT_TRUE(cap_empty.argv_utf8[2] == WideToUtf8Test(temp_obit));
    EXPECT_TRUE(cap_empty.argv_utf8[3] == "resurrect");
    EXPECT_TRUE(cap_empty.stdin_bytes.empty());

    // Part C: Full COM Invoke via loaded filetomb-shell.dll (Background policy + IObjectWithSite).
    const std::wstring folder_path = L"C:\\\u6D4B\u8BD5 \u76EE\u5F55\\a & b % ! ' $(echo)";
    {
        LoadedShellDll temp_loaded;
        EXPECT_TRUE(LoadShellDll(temp_dll, &temp_loaded));
        ScopedEnvVar stub_out(L"FILETOMB_STUB_OUT", capture_com.c_str());

        {
            ComPtr<IExplorerCommand> bg_root;
            EXPECT_TRUE(SUCCEEDED(CreateCommandFromDll(temp_loaded, kClsidBackgroundCommand, &bg_root)));
            ComPtr<IObjectWithSite> site_iface;
            EXPECT_TRUE(SUCCEEDED(bg_root->QueryInterface(
                IID_IObjectWithSite, reinterpret_cast<void**>(site_iface.Put()))));
            ComPtr<IUnknown> folder_site = MakeBrowserSiteForFolder(folder_path, false);
            EXPECT_TRUE(SUCCEEDED(site_iface->SetSite(folder_site.Get())));

            const auto bg_subs = CollectSubCommands(bg_root.Get());
            EXPECT_TRUE(bg_subs.size() == 2u);
            EXPECT_TRUE(SUCCEEDED(bg_subs[0]->Invoke(nullptr, nullptr)));
        }

        bool captured = false;
        for (int attempt = 0; attempt < 200; ++attempt) {
            if (GetFileAttributesW(capture_com.c_str()) != INVALID_FILE_ATTRIBUTES) {
                StubCapture cap_com;
                if (ParseStubCaptureFile(capture_com, &cap_com)) {
                    EXPECT_TRUE(cap_com.argv_utf8.size() == 4u);
                    EXPECT_TRUE(cap_com.argv_utf8[1] == "--context-menu-stdin");
                    EXPECT_TRUE(cap_com.argv_utf8[2] == WideToUtf8Test(temp_obit));
                    EXPECT_TRUE(cap_com.argv_utf8[3] == "policy");
                    EXPECT_TRUE(cap_com.stdin_bytes == WideToUtf8Test(folder_path));
                    captured = true;
                    break;
                }
            }
            Sleep(25);
        }
        EXPECT_TRUE(captured);

        for (int attempt = 0; attempt < 100 && temp_loaded.can_unload_now() != S_OK; ++attempt) {
            Sleep(10);
        }
        EXPECT_TRUE(temp_loaded.can_unload_now() == S_OK);
    }
    ++g_ctx.passed;
}

}  // namespace

int wmain() {
    const HRESULT co_hr = CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);
    if (FAILED(co_hr)) {
        std::fprintf(stderr, "CoInitializeEx failed: 0x%08lx\n", static_cast<unsigned long>(co_hr));
        return 1;
    }

    const std::wstring dir = ExeDirectory();
    const std::wstring dll_path = dir + L"\\filetomb-shell.dll";

    const auto run = [](const char* name, auto&& fn) {
        const int prev_failed = g_ctx.failed;
        fn();
        if (g_ctx.failed == prev_failed) {
            std::printf("PASS %s\n", name);
        } else {
            std::printf("FAIL %s\n", name);
        }
    };

    run("TestDllExportsAndVersionResource", [&] { TestDllExportsAndVersionResource(dll_path); });
    run("TestClassFactoryDispatchAndLocks", [&] { TestClassFactoryDispatchAndLocks(dll_path); });
    run("TestI18nResolutionLogic", [&] { TestI18nResolutionLogic(); });
    run("TestDynamicBilingualMenusAndIcon", [&] { TestDynamicBilingualMenusAndIcon(dll_path); });
    run("TestEnumeratorContract", [&] { TestEnumeratorContract(dll_path); });
    run("TestSitePropagationAndVirtualItems", [&] { TestSitePropagationAndVirtualItems(dll_path); });
    run("TestContainerOverflowGuards", [&] { TestContainerOverflowGuards(); });
    run("TestLauncherFormattingAndLargeEncoding", [&] { TestLauncherFormattingAndLargeEncoding(); });
    run("TestEndToEndPipeAndComInvoke", [&] { TestEndToEndPipeAndComInvoke(dir); });

    CoUninitialize();
    std::printf("\nSummary: %d passed, %d failed\n", g_ctx.passed, g_ctx.failed);
    return g_ctx.failed == 0 ? 0 : 1;
}

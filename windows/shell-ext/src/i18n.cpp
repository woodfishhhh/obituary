#include "i18n.h"

#include <winreg.h>

namespace filetomb::i18n {
namespace {

wchar_t ToAsciiLower(wchar_t ch) noexcept {
    if (ch >= L'A' && ch <= L'Z') {
        return static_cast<wchar_t>(ch - L'A' + L'a');
    }
    return ch;
}

bool EqualsAsciiIgnoreCase(std::wstring_view a, std::wstring_view b) noexcept {
    if (a.size() != b.size()) {
        return false;
    }
    for (size_t i = 0; i < a.size(); ++i) {
        if (ToAsciiLower(a[i]) != ToAsciiLower(b[i])) {
            return false;
        }
    }
    return true;
}

std::wstring_view TrimAndUnquote(std::wstring_view s) noexcept {
    auto is_trim = [](wchar_t ch) noexcept {
        return ch == L' ' || ch == L'\t' || ch == L'\r' || ch == L'\n' || ch == L'"' || ch == L'\'';
    };
    while (!s.empty() && is_trim(s.front())) {
        s.remove_prefix(1);
    }
    while (!s.empty() && is_trim(s.back())) {
        s.remove_suffix(1);
    }
    return s;
}

bool IsPosixLocale(std::wstring_view s) noexcept {
    if (EqualsAsciiIgnoreCase(s, L"c") || EqualsAsciiIgnoreCase(s, L"posix")) {
        return true;
    }
    if (s.size() > 2 && ToAsciiLower(s[0]) == L'c' && s[1] == L'.') {
        return true;
    }
    return s.size() > 6 && EqualsAsciiIgnoreCase(SliceView(s, 0, 6), L"posix.");
}

bool IsTraditionalChineseSubtag(std::wstring_view part) noexcept {
    return EqualsAsciiIgnoreCase(part, L"hant") || EqualsAsciiIgnoreCase(part, L"tw") ||
           EqualsAsciiIgnoreCase(part, L"hk") || EqualsAsciiIgnoreCase(part, L"mo") ||
           EqualsAsciiIgnoreCase(part, L"cht");
}

}  // namespace

bool IsSimplifiedChineseTag(std::wstring_view raw) noexcept {
    raw = TrimAndUnquote(raw);
    if (raw.empty() || IsPosixLocale(raw)) {
        return false;
    }
    const size_t cut = raw.find_first_of(L".@");
    if (cut != std::wstring_view::npos) {
        raw = SliceView(raw, 0, cut);
    }
    size_t pos = 0;
    size_t subtag_index = 0;
    while (pos < raw.size()) {
        const size_t next = raw.find_first_of(L"-_", pos);
        const size_t len = (next == std::wstring_view::npos) ? (raw.size() - pos) : (next - pos);
        if (len > 0) {
            const auto part = SliceView(raw, pos, len);
            if (subtag_index == 0) {
                if (!EqualsAsciiIgnoreCase(part, L"zh")) {
                    return false;
                }
            } else if (IsTraditionalChineseSubtag(part)) {
                return false;
            }
            ++subtag_index;
        }
        if (next == std::wstring_view::npos) {
            break;
        }
        pos = next + 1;
    }
    return subtag_index > 0;
}

Language ResolveLanguageFrom(
    std::wstring_view env_override,
    std::wstring_view registry_value,
    std::wstring_view system_ui_language) noexcept {
    const auto env_trimmed = TrimAndUnquote(env_override);
    if (!env_trimmed.empty()) {
        return IsSimplifiedChineseTag(env_trimmed) ? Language::kChinese : Language::kEnglish;
    }
    const auto reg_trimmed = TrimAndUnquote(registry_value);
    if (!reg_trimmed.empty() && !EqualsAsciiIgnoreCase(reg_trimmed, L"auto")) {
        return IsSimplifiedChineseTag(reg_trimmed) ? Language::kChinese : Language::kEnglish;
    }
    return IsSimplifiedChineseTag(system_ui_language) ? Language::kChinese : Language::kEnglish;
}

WideStr ReadRegistryLanguageValue(
    HKEY root, const wchar_t* subkey, const wchar_t* value_name) noexcept {
    DWORD bytes = 0;
    const LONG probe = RegGetValueW(root, subkey, value_name, RRF_RT_REG_SZ, nullptr, nullptr, &bytes);
    if (probe != ERROR_SUCCESS || bytes < sizeof(wchar_t)) {
        return {};
    }
    WideStr out;
    if (!out.Resize(bytes / sizeof(wchar_t))) {
        return {};
    }
    DWORD actual_bytes = bytes;
    const LONG rc = RegGetValueW(
        root, subkey, value_name, RRF_RT_REG_SZ, nullptr, out.Data(), &actual_bytes);
    if (rc != ERROR_SUCCESS) {
        return {};
    }
    out.Resize(actual_bytes / sizeof(wchar_t));
    while (!out.Empty() && out.Back() == L'\0') {
        out.PopBack();
    }
    return out;
}

WideStr ReadSystemPreferredUILanguage() noexcept {
    ULONG num_languages = 0;
    ULONG buffer_chars = 0;
    if (!GetUserPreferredUILanguages(MUI_LANGUAGE_NAME, &num_languages, nullptr, &buffer_chars) ||
        buffer_chars == 0) {
        return {};
    }
    WideStr buffer;
    if (!buffer.Resize(buffer_chars)) {
        return {};
    }
    if (!GetUserPreferredUILanguages(
            MUI_LANGUAGE_NAME, &num_languages, buffer.Data(), &buffer_chars) ||
        num_languages == 0) {
        return {};
    }
    const size_t first_end = buffer.View().find(L'\0');
    if (first_end != std::wstring_view::npos) {
        buffer.Resize(first_end);
    }
    return buffer;
}

WideStr ReadEnvLanguageOverride() noexcept {
    const DWORD needed = GetEnvironmentVariableW(L"OBIT_LANG", nullptr, 0);
    if (needed == 0) {
        return {};
    }
    WideStr out;
    if (!out.Resize(needed)) {
        return {};
    }
    const DWORD written = GetEnvironmentVariableW(L"OBIT_LANG", out.Data(), needed);
    if (written == 0 || written >= needed) {
        return {};
    }
    out.Resize(written);
    return out;
}

Language CurrentLanguage() noexcept {
    const WideStr env = ReadEnvLanguageOverride();
    if (!TrimAndUnquote(env.View()).empty()) {
        return ResolveLanguageFrom(env.View(), {}, {});
    }
    const WideStr reg = ReadRegistryLanguageValue(
        HKEY_CURRENT_USER, kShellRegSubkey, kShellRegLanguageValue);
    const auto reg_trimmed = TrimAndUnquote(reg.View());
    if (!reg_trimmed.empty() && !EqualsAsciiIgnoreCase(reg_trimmed, L"auto")) {
        return ResolveLanguageFrom({}, reg.View(), {});
    }
    const WideStr sys = ReadSystemPreferredUILanguage();
    return ResolveLanguageFrom({}, reg.View(), sys.View());
}

std::wstring_view TextFor(TextId id, Language lang) noexcept {
    if (lang == Language::kChinese) {
        switch (id) {
            case TextId::kRootTitle:
                return L"\u6587\u4EF6\u5893\u7891";                                      // 文件墓碑
            case TextId::kExpire1d:
                return L"\u8BBE\u5BFF\u547D \u00B7 1 \u5929";                            // 设寿命 · 1 天
            case TextId::kExpire7d:
                return L"\u8BBE\u5BFF\u547D \u00B7 7 \u5929";                            // 设寿命 · 7 天
            case TextId::kExpire30d:
                return L"\u8BBE\u5BFF\u547D \u00B7 30 \u5929";                           // 设寿命 · 30 天
            case TextId::kSpareForever:
                return L"\u9976\u547D\uFF08\u6C38\u4E45\u4FDD\u7559\uFF09";              // 饶命（永久保留）
            case TextId::kBuryNow:
                return L"\u73B0\u5728\u57CB\u6389\uFF08\u53EF\u6062\u590D\uFF09";        // 现在埋掉（可恢复）
            case TextId::kResurrectLatest:
                return L"\u590D\u6D3B\u6700\u8FD1\u4E0B\u846C\u7684";                    // 复活最近下葬的
            case TextId::kFolderPolicy:
                return L"\u8BBE\u7F6E\u6587\u4EF6\u5939\u7B56\u7565";                    // 设置文件夹策略
        }
    }
    switch (id) {
        case TextId::kRootTitle:
            return L"FileTomb";
        case TextId::kExpire1d:
            return L"Expire in 1 day";
        case TextId::kExpire7d:
            return L"Expire in 7 days";
        case TextId::kExpire30d:
            return L"Expire in 30 days";
        case TextId::kSpareForever:
            return L"Spare (Keep forever)";
        case TextId::kBuryNow:
            return L"Bury now (recoverable)";
        case TextId::kResurrectLatest:
            return L"Resurrect the most recent burial";
        case TextId::kFolderPolicy:
            return L"Set folder policy";
    }
    return L"FileTomb";
}

std::wstring_view CurrentText(TextId id) noexcept {
    return TextFor(id, CurrentLanguage());
}

}  // namespace filetomb::i18n

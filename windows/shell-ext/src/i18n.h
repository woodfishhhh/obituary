#pragma once

#include "containers.h"
#include "win32_common.h"

#include <string_view>

namespace filetomb::i18n {

inline constexpr wchar_t kShellRegSubkey[] = L"Software\\FileTomb\\Shell";
inline constexpr wchar_t kShellRegLanguageValue[] = L"Language";

enum class Language {
    kEnglish,
    kChinese,
    kTraditionalChinese,
    kJapanese,
};

enum class TextId {
    kRootTitle,
    kExpire1d,
    kExpire7d,
    kExpire30d,
    kSpareForever,
    kBuryNow,
    kResurrectLatest,
    kFolderPolicy,
};

Language ParseLanguageTag(std::wstring_view raw) noexcept;
bool IsSimplifiedChineseTag(std::wstring_view raw) noexcept;

Language ResolveLanguageFrom(
    std::wstring_view env_override,
    std::wstring_view registry_value,
    std::wstring_view system_ui_language) noexcept;

WideStr ReadRegistryLanguageValue(HKEY root, const wchar_t* subkey, const wchar_t* value_name) noexcept;
WideStr ReadSystemPreferredUILanguage() noexcept;
WideStr ReadEnvLanguageOverride() noexcept;

Language CurrentLanguage() noexcept;
std::wstring_view TextFor(TextId id, Language lang) noexcept;
std::wstring_view CurrentText(TextId id) noexcept;

}  // namespace filetomb::i18n

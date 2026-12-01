#pragma once

#include "containers.h"
#include "win32_common.h"

#include <string_view>

namespace filetomb::launcher {

bool IsAllowedAction(std::wstring_view action) noexcept;
WideStr QuoteWindowsArg(std::wstring_view arg) noexcept;

bool ComposeLaunchCommandLine(
    std::wstring_view obitd_exe,
    std::wstring_view obit_exe,
    std::wstring_view action,
    WideStr* out_cmd_line) noexcept;

bool EncodePathsUtf8Nul(const OwnedVec<WideStr>& paths, ByteStr* out_payload) noexcept;

bool ResolveSiblingExecutables(
    std::wstring_view dll_path,
    WideStr* out_obitd_exe,
    WideStr* out_obit_exe) noexcept;

bool IsRegularFilePath(const WideStr& path) noexcept;

HRESULT LaunchWithStdin(
    const WideStr& obitd_exe,
    const WideStr& obit_exe,
    std::wstring_view action,
    const OwnedVec<WideStr>& paths,
    HANDLE* out_process = nullptr) noexcept;

HRESULT LaunchFromModuleDir(std::wstring_view action, const OwnedVec<WideStr>& paths) noexcept;

}  // namespace filetomb::launcher

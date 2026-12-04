#include "launcher.h"

#include "com_helpers.h"

#include <algorithm>
#include <climits>

namespace filetomb::launcher {
namespace {

constexpr DWORD kPipeWriteChunkBytes = 65536u;

struct PipeWriterContext {
    UniqueHandle write_pipe;
    ByteStr payload;
    HMODULE pinned_module = nullptr;
};

void WriteAllToPipe(HANDLE pipe, const ByteStr& payload) noexcept {
    size_t offset = 0;
    while (offset < payload.Size()) {
        const size_t remaining = payload.Size() - offset;
        const DWORD to_write =
            static_cast<DWORD>(std::min<size_t>(remaining, kPipeWriteChunkBytes));
        DWORD written = 0;
        if (!WriteFile(pipe, payload.Data() + offset, to_write, &written, nullptr) || written == 0) {
            break;
        }
        offset += written;
    }
}

DWORD WINAPI PipeWriterThreadProc(LPVOID param) noexcept {
    auto* ctx = static_cast<PipeWriterContext*>(param);
    HMODULE pinned = ctx->pinned_module;
    WriteAllToPipe(ctx->write_pipe.Get(), ctx->payload);
    ctx->write_pipe.Reset();
    HeapDelete(ctx);
    ModuleRelease();
    if (pinned != nullptr) {
        FreeLibraryAndExitThread(pinned, 0);
    }
    return 0;
}

void DispatchPipePayload(UniqueHandle write_pipe, ByteStr payload) noexcept {
    if (payload.Empty()) {
        write_pipe.Reset();
        return;
    }
    auto* ctx = HeapNew<PipeWriterContext>();
    if (!ctx) {
        WriteAllToPipe(write_pipe.Get(), payload);
        write_pipe.Reset();
        return;
    }
    ctx->write_pipe = std::move(write_pipe);
    ctx->payload = std::move(payload);
    if (IsRunningInDll()) {
        if (!GetModuleHandleExW(
                GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS,
                reinterpret_cast<LPCWSTR>(&PipeWriterThreadProc),
                &ctx->pinned_module) ||
            ctx->pinned_module == nullptr) {
            ctx->pinned_module = nullptr;
            WriteAllToPipe(ctx->write_pipe.Get(), ctx->payload);
            ctx->write_pipe.Reset();
            HeapDelete(ctx);
            return;
        }
    }
    ModuleAddRef();
    HANDLE thread = CreateThread(nullptr, 0, &PipeWriterThreadProc, ctx, 0, nullptr);
    if (thread != nullptr) {
        CloseHandle(thread);
        return;
    }
    ModuleRelease();
    if (ctx->pinned_module != nullptr) {
        FreeLibrary(ctx->pinned_module);
    }
    WriteAllToPipe(ctx->write_pipe.Get(), ctx->payload);
    ctx->write_pipe.Reset();
    HeapDelete(ctx);
}

bool ShouldRetryWithoutBreakaway(DWORD err) noexcept {
    return err == ERROR_INVALID_PARAMETER || err == ERROR_NOT_SUPPORTED || err == ERROR_BAD_ARGUMENTS;
}

bool PopulateProcThreadAttributes(
    LPPROC_THREAD_ATTRIBUTE_LIST attr_list,
    HANDLE* inheritable_handle,
    DWORD* breakaway_policy,
    bool with_breakaway) noexcept {
    if (!UpdateProcThreadAttribute(
            attr_list,
            0,
            PROC_THREAD_ATTRIBUTE_HANDLE_LIST,
            inheritable_handle,
            sizeof(HANDLE),
            nullptr,
            nullptr)) {
        return false;
    }
    if (!with_breakaway) {
        return true;
    }
    return UpdateProcThreadAttribute(
               attr_list,
               0,
               PROC_THREAD_ATTRIBUTE_DESKTOP_APP_POLICY,
               breakaway_policy,
               sizeof(DWORD),
               nullptr,
               nullptr) != FALSE;
}

bool RunCreateProcessWithAttrs(
    const WideStr& application,
    const WideStr& command_line,
    HANDLE read_pipe,
    LPPROC_THREAD_ATTRIBUTE_LIST attr_list,
    PROCESS_INFORMATION* out_pi,
    DWORD* out_err) noexcept {
    STARTUPINFOEXW si{};
    si.StartupInfo.cb = sizeof(STARTUPINFOEXW);
    si.StartupInfo.dwFlags = STARTF_USESTDHANDLES | STARTF_USESHOWWINDOW;
    si.StartupInfo.wShowWindow = SW_HIDE;
    si.StartupInfo.hStdInput = read_pipe;
    si.StartupInfo.hStdOutput = INVALID_HANDLE_VALUE;
    si.StartupInfo.hStdError = INVALID_HANDLE_VALUE;
    si.lpAttributeList = attr_list;

    WideStr mutable_cmd;
    if (!mutable_cmd.Assign(command_line.View())) {
        *out_err = ERROR_OUTOFMEMORY;
        return false;
    }
    const BOOL ok = CreateProcessW(
        application.CStr(),
        mutable_cmd.Data(),
        nullptr,
        nullptr,
        TRUE,
        EXTENDED_STARTUPINFO_PRESENT | CREATE_NO_WINDOW,
        nullptr,
        nullptr,
        &si.StartupInfo,
        out_pi);
    if (!ok) {
        *out_err = GetLastError();
        return false;
    }
    return true;
}

bool StartChildWithPipe(
    const WideStr& application,
    const WideStr& command_line,
    HANDLE read_pipe,
    bool with_breakaway,
    PROCESS_INFORMATION* out_pi,
    DWORD* out_err) noexcept {
    const DWORD attr_count = with_breakaway ? 2u : 1u;
    SIZE_T attr_bytes = 0;
    InitializeProcThreadAttributeList(nullptr, attr_count, 0, &attr_bytes);
    if (attr_bytes == 0) {
        *out_err = GetLastError();
        return false;
    }

    OwnedVec<BYTE> attr_storage;
    if (!attr_storage.Resize(attr_bytes)) {
        *out_err = ERROR_OUTOFMEMORY;
        return false;
    }
    auto* attr_list = reinterpret_cast<LPPROC_THREAD_ATTRIBUTE_LIST>(attr_storage.Data());
    if (!InitializeProcThreadAttributeList(attr_list, attr_count, 0, &attr_bytes)) {
        *out_err = GetLastError();
        return false;
    }

    HANDLE inheritable_handle = read_pipe;
    DWORD breakaway_policy = PROCESS_CREATION_DESKTOP_APP_BREAKAWAY_ENABLE_PROCESS_TREE |
                             PROCESS_CREATION_DESKTOP_APP_BREAKAWAY_OVERRIDE;
    bool ok = PopulateProcThreadAttributes(
        attr_list, &inheritable_handle, &breakaway_policy, with_breakaway);
    if (ok) {
        ok = RunCreateProcessWithAttrs(application, command_line, read_pipe, attr_list, out_pi, out_err);
    } else {
        *out_err = GetLastError();
    }
    DeleteProcThreadAttributeList(attr_list);
    return ok;
}

bool CreateStdinPipe(UniqueHandle* read_pipe, UniqueHandle* write_pipe, DWORD* out_err) noexcept {
    SECURITY_ATTRIBUTES sa{};
    sa.nLength = sizeof(sa);
    sa.bInheritHandle = TRUE;
    if (!CreatePipe(read_pipe->Put(), write_pipe->Put(), &sa, 0)) {
        *out_err = GetLastError();
        return false;
    }
    if (!SetHandleInformation(write_pipe->Get(), HANDLE_FLAG_INHERIT, 0)) {
        *out_err = GetLastError();
        return false;
    }
    return true;
}

}  // namespace

bool IsAllowedAction(std::wstring_view action) noexcept {
    return action == L"1d" || action == L"7d" || action == L"30d" || action == L"spare" ||
           action == L"bury" || action == L"resurrect" || action == L"policy";
}

WideStr QuoteWindowsArg(std::wstring_view arg) noexcept {
    WideStr out;
    if (!out.Reserve(arg.size() + 2u) || !out.PushBack(L'"')) {
        return {};
    }
    size_t backslashes = 0;
    for (wchar_t ch : arg) {
        if (ch == L'\\') {
            ++backslashes;
            continue;
        }
        if (ch == L'"') {
            if (!out.AppendRepeat(backslashes * 2u + 1u, L'\\') || !out.PushBack(L'"')) {
                return {};
            }
            backslashes = 0;
            continue;
        }
        if (backslashes > 0) {
            if (!out.AppendRepeat(backslashes, L'\\')) {
                return {};
            }
            backslashes = 0;
        }
        if (!out.PushBack(ch)) {
            return {};
        }
    }
    if (backslashes > 0 && !out.AppendRepeat(backslashes * 2u, L'\\')) {
        return {};
    }
    if (!out.PushBack(L'"')) {
        return {};
    }
    return out;
}

bool ComposeLaunchCommandLine(
    std::wstring_view obitd_exe,
    std::wstring_view obit_exe,
    std::wstring_view action,
    WideStr* out_cmd_line) noexcept {
    if (!out_cmd_line || obitd_exe.empty() || obit_exe.empty() || !IsAllowedAction(action)) {
        return false;
    }
    if (obitd_exe.find(L'\0') != std::wstring_view::npos ||
        obit_exe.find(L'\0') != std::wstring_view::npos) {
        return false;
    }
    const WideStr quoted_obitd = QuoteWindowsArg(obitd_exe);
    const WideStr quoted_obit = QuoteWindowsArg(obit_exe);
    if (quoted_obitd.Empty() || quoted_obit.Empty()) {
        return false;
    }
    out_cmd_line->Clear();
    return out_cmd_line->Append(quoted_obitd.View()) &&
           out_cmd_line->Append(L" --context-menu-stdin ") &&
           out_cmd_line->Append(quoted_obit.View()) &&
           out_cmd_line->PushBack(L' ') &&
           out_cmd_line->Append(action);
}

bool EncodePathsUtf8Nul(const OwnedVec<WideStr>& paths, ByteStr* out_payload) noexcept {
    if (!out_payload) {
        return false;
    }
    out_payload->Clear();
    bool wrote_any = false;
    for (const auto& path : paths) {
        if (path.Empty()) {
            continue;
        }
        if (path.Size() > static_cast<size_t>(INT_MAX)) {
            return false;
        }
        const int src_len = static_cast<int>(path.Size());
        const int utf8_len = WideCharToMultiByte(
            CP_UTF8, WC_ERR_INVALID_CHARS, path.Data(), src_len, nullptr, 0, nullptr, nullptr);
        if (utf8_len <= 0) {
            return false;
        }
        if (wrote_any && !out_payload->PushBack('\0')) {
            return false;
        }
        const size_t base = out_payload->Size();
        if (!out_payload->Resize(base + static_cast<size_t>(utf8_len))) {
            return false;
        }
        const int converted = WideCharToMultiByte(
            CP_UTF8,
            WC_ERR_INVALID_CHARS,
            path.Data(),
            src_len,
            out_payload->Data() + base,
            utf8_len,
            nullptr,
            nullptr);
        if (converted != utf8_len) {
            return false;
        }
        wrote_any = true;
    }
    return true;
}

bool ResolveSiblingExecutables(
    std::wstring_view dll_path,
    WideStr* out_obitd_exe,
    WideStr* out_obit_exe) noexcept {
    if (!out_obitd_exe || !out_obit_exe) {
        return false;
    }
    const size_t sep = dll_path.find_last_of(L"\\/");
    if (sep == std::wstring_view::npos || sep == 0) {
        return false;
    }
    const std::wstring_view dir = SliceView(dll_path, 0, sep);
    out_obitd_exe->Clear();
    out_obit_exe->Clear();
    return out_obitd_exe->Append(dir) && out_obitd_exe->Append(L"\\obitd.exe") &&
           out_obit_exe->Append(dir) && out_obit_exe->Append(L"\\obit.exe");
}

bool IsRegularFilePath(const WideStr& path) noexcept {
    if (path.Empty()) {
        return false;
    }
    const DWORD attrs = GetFileAttributesW(path.CStr());
    return attrs != INVALID_FILE_ATTRIBUTES && (attrs & FILE_ATTRIBUTE_DIRECTORY) == 0;
}

HRESULT LaunchWithStdin(
    const WideStr& obitd_exe,
    const WideStr& obit_exe,
    std::wstring_view action,
    const OwnedVec<WideStr>& paths,
    HANDLE* out_process) noexcept {
    if (out_process) {
        *out_process = nullptr;
    }
    if (!IsAllowedAction(action)) {
        return E_INVALIDARG;
    }
    if (!IsRegularFilePath(obitd_exe) || !IsRegularFilePath(obit_exe)) {
        return HRESULT_FROM_WIN32(ERROR_FILE_NOT_FOUND);
    }

    WideStr cmd_line;
    if (!ComposeLaunchCommandLine(obitd_exe.View(), obit_exe.View(), action, &cmd_line)) {
        return E_INVALIDARG;
    }
    ByteStr payload;
    if (!EncodePathsUtf8Nul(paths, &payload)) {
        return E_INVALIDARG;
    }

    UniqueHandle read_pipe;
    UniqueHandle write_pipe;
    DWORD err = ERROR_SUCCESS;
    if (!CreateStdinPipe(&read_pipe, &write_pipe, &err)) {
        return HRESULT_FROM_WIN32(err);
    }

    PROCESS_INFORMATION pi{};
    bool started = StartChildWithPipe(obitd_exe, cmd_line, read_pipe.Get(), true, &pi, &err);
    if (!started && ShouldRetryWithoutBreakaway(err)) {
        started = StartChildWithPipe(obitd_exe, cmd_line, read_pipe.Get(), false, &pi, &err);
    }
    if (!started) {
        return HRESULT_FROM_WIN32(err);
    }

    if (pi.hThread != nullptr) {
        CloseHandle(pi.hThread);
    }
    if (out_process) {
        *out_process = pi.hProcess;
    } else if (pi.hProcess != nullptr) {
        CloseHandle(pi.hProcess);
    }

    read_pipe.Reset();
    DispatchPipePayload(std::move(write_pipe), std::move(payload));
    return S_OK;
}

HRESULT LaunchFromModuleDir(std::wstring_view action, const OwnedVec<WideStr>& paths) noexcept {
    const WideStr dll_path = GetModulePathW();
    WideStr obitd_exe;
    WideStr obit_exe;
    if (!ResolveSiblingExecutables(dll_path.View(), &obitd_exe, &obit_exe)) {
        return HRESULT_FROM_WIN32(ERROR_FILE_NOT_FOUND);
    }
    return LaunchWithStdin(obitd_exe, obit_exe, action, paths, nullptr);
}

}  // namespace filetomb::launcher

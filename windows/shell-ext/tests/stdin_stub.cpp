#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif

#ifndef NOMINMAX
#define NOMINMAX
#endif

#ifndef UNICODE
#define UNICODE
#endif

#ifndef _UNICODE
#define _UNICODE
#endif

#include <windows.h>
#include <shellapi.h>

#include <cstdint>
#include <string>
#include <vector>

namespace {

std::string WideToUtf8(const wchar_t* text) {
    if (!text || text[0] == L'\0') {
        return {};
    }
    const int needed = WideCharToMultiByte(CP_UTF8, 0, text, -1, nullptr, 0, nullptr, nullptr);
    if (needed <= 1) {
        return {};
    }
    std::string out(static_cast<size_t>(needed - 1), '\0');
    WideCharToMultiByte(CP_UTF8, 0, text, -1, out.data(), needed, nullptr, nullptr);
    return out;
}

void AppendUint32(std::string* buf, uint32_t value) {
    buf->push_back(static_cast<char>(value & 0xFFu));
    buf->push_back(static_cast<char>((value >> 8) & 0xFFu));
    buf->push_back(static_cast<char>((value >> 16) & 0xFFu));
    buf->push_back(static_cast<char>((value >> 24) & 0xFFu));
}

bool WriteAll(HANDLE file, const std::string& data) {
    size_t offset = 0;
    while (offset < data.size()) {
        const DWORD chunk = static_cast<DWORD>(
            (data.size() - offset) > 65536u ? 65536u : (data.size() - offset));
        DWORD written = 0;
        if (!WriteFile(file, data.data() + offset, chunk, &written, nullptr) || written == 0) {
            return false;
        }
        offset += written;
    }
    return true;
}

}  // namespace

// Minimal GUI-subsystem receiver stub mirroring obitd.exe (--context-menu-stdin).
// Captures exact argv and raw stdin bytes into the file pointed to by FILETOMB_STUB_OUT.
int WINAPI wWinMain(HINSTANCE, HINSTANCE, PWSTR, int) {
    wchar_t out_path[4096]{};
    const DWORD path_len = GetEnvironmentVariableW(L"FILETOMB_STUB_OUT", out_path, 4096);
    if (path_len == 0 || path_len >= 4096) {
        return 2;
    }

    int argc = 0;
    LPWSTR* argv = CommandLineToArgvW(GetCommandLineW(), &argc);
    if (!argv) {
        return 3;
    }

    std::string captured_stdin;
    HANDLE stdin_handle = GetStdHandle(STD_INPUT_HANDLE);
    if (stdin_handle != nullptr && stdin_handle != INVALID_HANDLE_VALUE) {
        char buffer[8192];
        for (;;) {
            DWORD read_bytes = 0;
            const BOOL ok = ReadFile(stdin_handle, buffer, sizeof(buffer), &read_bytes, nullptr);
            if (!ok || read_bytes == 0) {
                break;
            }
            captured_stdin.append(buffer, read_bytes);
        }
    }

    // Binary capture record:
    //   uint32 argc
    //   for each arg: uint32 byte_len, bytes[byte_len] (UTF-8)
    //   uint32 stdin_len, stdin_bytes[stdin_len]
    std::string record;
    AppendUint32(&record, static_cast<uint32_t>(argc));
    for (int i = 0; i < argc; ++i) {
        const std::string arg_utf8 = WideToUtf8(argv[i]);
        AppendUint32(&record, static_cast<uint32_t>(arg_utf8.size()));
        record.append(arg_utf8);
    }
    LocalFree(argv);

    AppendUint32(&record, static_cast<uint32_t>(captured_stdin.size()));
    record.append(captured_stdin);

    HANDLE out_file = CreateFileW(
        out_path, GENERIC_WRITE, 0, nullptr, CREATE_ALWAYS, FILE_ATTRIBUTE_NORMAL, nullptr);
    if (out_file == INVALID_HANDLE_VALUE) {
        return 4;
    }
    const bool ok = WriteAll(out_file, record);
    CloseHandle(out_file);
    return ok ? 0 : 5;
}

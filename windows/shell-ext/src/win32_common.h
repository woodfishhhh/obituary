#pragma once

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

#ifndef _WIN32_WINNT
#define _WIN32_WINNT 0x0A00
#endif

#ifndef NTDDI_VERSION
#define NTDDI_VERSION 0x0A000003
#endif

#include <windows.h>
#include <objbase.h>
#include <ocidl.h>
#include <servprov.h>
#include <shlguid.h>
#include <shlobj.h>
#include <shobjidl.h>

// Fallback definitions for Windows 10 RS2+ Desktop App breakaway attributes
// so both MSVC Windows SDKs and MinGW-w64 headers compile cleanly.
#ifndef PROC_THREAD_ATTRIBUTE_DESKTOP_APP_POLICY
#define PROC_THREAD_ATTRIBUTE_DESKTOP_APP_POLICY static_cast<DWORD_PTR>(0x00020012u)
#endif

#ifndef PROCESS_CREATION_DESKTOP_APP_BREAKAWAY_ENABLE_PROCESS_TREE
#define PROCESS_CREATION_DESKTOP_APP_BREAKAWAY_ENABLE_PROCESS_TREE 0x01u
#endif

#ifndef PROCESS_CREATION_DESKTOP_APP_BREAKAWAY_OVERRIDE
#define PROCESS_CREATION_DESKTOP_APP_BREAKAWAY_OVERRIDE 0x04u
#endif

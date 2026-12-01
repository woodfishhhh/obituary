#pragma once

#include "win32_common.h"

namespace filetomb {

enum class MenuContext {
    kSelection,
    kBackground,
};

HRESULT CreateRootCommand(MenuContext context, REFIID riid, void** ppv) noexcept;

}  // namespace filetomb

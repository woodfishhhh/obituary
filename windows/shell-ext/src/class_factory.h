#pragma once

#include "commands.h"

namespace filetomb {

HRESULT CreateClassFactory(MenuContext context, REFIID riid, void** ppv) noexcept;

}  // namespace filetomb

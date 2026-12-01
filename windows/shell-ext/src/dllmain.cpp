#include "class_factory.h"
#include "clsid.h"
#include "com_helpers.h"

BOOL WINAPI DllMain(HINSTANCE hinstDLL, DWORD fdwReason, LPVOID) {
    if (fdwReason == DLL_PROCESS_ATTACH) {
        filetomb::SetModuleInstance(hinstDLL, true);
        DisableThreadLibraryCalls(hinstDLL);
    }
    return TRUE;
}

STDAPI DllGetClassObject(REFCLSID rclsid, REFIID riid, LPVOID* ppv) {
    if (!ppv) {
        return E_POINTER;
    }
    *ppv = nullptr;
    if (IsEqualCLSID(rclsid, filetomb::kClsidSelectionCommand)) {
        return filetomb::CreateClassFactory(filetomb::MenuContext::kSelection, riid, ppv);
    }
    if (IsEqualCLSID(rclsid, filetomb::kClsidBackgroundCommand)) {
        return filetomb::CreateClassFactory(filetomb::MenuContext::kBackground, riid, ppv);
    }
    return CLASS_E_CLASSNOTAVAILABLE;
}

STDAPI DllCanUnloadNow(void) {
    return filetomb::ModuleLockCount() == 0 ? S_OK : S_FALSE;
}

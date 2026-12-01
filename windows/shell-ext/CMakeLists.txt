cmake_minimum_required(VERSION 3.20)
project(filetomb_shell_ext LANGUAGES CXX RC)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

if(MSVC)
    set(CMAKE_MSVC_RUNTIME_LIBRARY "MultiThreaded")
    string(REGEX REPLACE "/W[0-4]" "" CMAKE_CXX_FLAGS "${CMAKE_CXX_FLAGS}")
    string(REGEX REPLACE "/GR-?" "" CMAKE_CXX_FLAGS "${CMAKE_CXX_FLAGS}")
endif()

set(FILETOMB_VERSION "2.0.0" CACHE STRING "FileTomb semantic version (MAJOR.MINOR.PATCH)")
option(FILETOMB_BUILD_TESTS "Build native COM contract tests" ON)

if(FILETOMB_VERSION MATCHES "^([0-9]+)\\.([0-9]+)\\.([0-9]+)")
    set(FILETOMB_VER_MAJOR "${CMAKE_MATCH_1}")
    set(FILETOMB_VER_MINOR "${CMAKE_MATCH_2}")
    set(FILETOMB_VER_PATCH "${CMAKE_MATCH_3}")
else()
    message(FATAL_ERROR "FILETOMB_VERSION '${FILETOMB_VERSION}' must start with MAJOR.MINOR.PATCH")
endif()

configure_file(
    "${CMAKE_CURRENT_SOURCE_DIR}/res/version_gen.h.in"
    "${CMAKE_CURRENT_BINARY_DIR}/generated/version_gen.h"
    @ONLY
)

add_library(filetomb-shell SHARED
    src/dllmain.cpp
    src/class_factory.cpp
    src/commands.cpp
    src/i18n.cpp
    src/launcher.cpp
    res/shell_ext.rc
    res/shell_ext.def
)

set_target_properties(filetomb-shell PROPERTIES
    OUTPUT_NAME "filetomb-shell"
    PREFIX ""
    SUFFIX ".dll"
)

target_include_directories(filetomb-shell PRIVATE
    "${CMAKE_CURRENT_SOURCE_DIR}/src"
    "${CMAKE_CURRENT_SOURCE_DIR}/res"
    "${CMAKE_CURRENT_BINARY_DIR}/generated"
)

target_compile_definitions(filetomb-shell PRIVATE
    UNICODE
    _UNICODE
    WIN32_LEAN_AND_MEAN
    NOMINMAX
    _WIN32_WINNT=0x0A00
    NTDDI_VERSION=0x0A000003
    FILETOMB_USE_GENERATED_VERSION
)

target_link_libraries(filetomb-shell PRIVATE
    ole32
    shell32
    advapi32
    uuid
)

if(MSVC)
    set_property(TARGET filetomb-shell PROPERTY MSVC_RUNTIME_LIBRARY "MultiThreaded")
    target_compile_options(filetomb-shell PRIVATE
        $<$<COMPILE_LANGUAGE:CXX>:/O2 /W4 /WX /utf-8 /GR->
    )
    target_link_options(filetomb-shell PRIVATE
        /OPT:REF
        /OPT:ICF
    )
else()
    target_compile_options(filetomb-shell PRIVATE
        $<$<COMPILE_LANGUAGE:CXX>:-Os -fno-exceptions -fno-rtti -ffunction-sections -fdata-sections -Wall -Wextra -Werror -finput-charset=UTF-8 -fexec-charset=UTF-8>
    )
    target_link_options(filetomb-shell PRIVATE
        -static-libgcc
        -static-libstdc++
        -Wl,--gc-sections
        -s
    )
endif()

if(FILETOMB_BUILD_TESTS)
    enable_testing()

    add_executable(stdin_stub WIN32
        tests/stdin_stub.cpp
    )
    target_compile_definitions(stdin_stub PRIVATE
        UNICODE
        _UNICODE
        WIN32_LEAN_AND_MEAN
        NOMINMAX
        _WIN32_WINNT=0x0A00
    )
    target_link_libraries(stdin_stub PRIVATE
        shell32
    )
    if(MSVC)
        set_property(TARGET stdin_stub PROPERTY MSVC_RUNTIME_LIBRARY "MultiThreaded")
        target_compile_options(stdin_stub PRIVATE /O2 /W4 /WX /utf-8)
        target_link_options(stdin_stub PRIVATE /ENTRY:wWinMainCRTStartup)
    else()
        target_compile_options(stdin_stub PRIVATE -O2 -Wall -Wextra -Werror -finput-charset=UTF-8 -fexec-charset=UTF-8)
        target_link_options(stdin_stub PRIVATE -municode -static-libgcc -static-libstdc++ -pthread -Wl,--gc-sections -s)
    endif()

    add_executable(com_contract_test
        tests/com_contract_test.cpp
        src/i18n.cpp
        src/launcher.cpp
    )
    target_include_directories(com_contract_test PRIVATE
        "${CMAKE_CURRENT_SOURCE_DIR}/src"
        "${CMAKE_CURRENT_SOURCE_DIR}/res"
    )
    target_compile_definitions(com_contract_test PRIVATE
        UNICODE
        _UNICODE
        WIN32_LEAN_AND_MEAN
        NOMINMAX
        _WIN32_WINNT=0x0A00
        NTDDI_VERSION=0x0A000003
    )
    target_link_libraries(com_contract_test PRIVATE
        ole32
        shell32
        advapi32
        user32
        uuid
        version
    )
    if(MSVC)
        set_property(TARGET com_contract_test PROPERTY MSVC_RUNTIME_LIBRARY "MultiThreaded")
        target_compile_options(com_contract_test PRIVATE /O2 /W4 /WX /utf-8)
    else()
        target_compile_options(com_contract_test PRIVATE -O2 -Wall -Wextra -Werror -finput-charset=UTF-8 -fexec-charset=UTF-8)
        target_link_options(com_contract_test PRIVATE -municode -static-libgcc -static-libstdc++ -pthread)
    endif()

    add_dependencies(com_contract_test filetomb-shell stdin_stub)
    add_test(NAME com_contract_test COMMAND com_contract_test)
endif()

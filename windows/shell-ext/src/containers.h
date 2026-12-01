#pragma once

#include "win32_common.h"

#include <algorithm>
#include <cstring>
#include <new>
#include <string_view>
#include <utility>

namespace filetomb {

// Heap-backed object allocation without C++ exception/libstdc++ runtime dependency.
template <typename T, typename... Args>
T* HeapNew(Args&&... args) noexcept {
    void* mem = HeapAlloc(GetProcessHeap(), 0, sizeof(T));
    if (!mem) {
        return nullptr;
    }
    return ::new (mem) T(std::forward<Args>(args)...);
}

template <typename T>
void HeapDelete(T* ptr) noexcept {
    if (!ptr) {
        return;
    }
    ptr->~T();
    HeapFree(GetProcessHeap(), 0, ptr);
}

inline std::wstring_view SliceView(
    std::wstring_view s, size_t pos, size_t count = std::wstring_view::npos) noexcept {
    if (pos >= s.size()) {
        return {};
    }
    const size_t avail = s.size() - pos;
    return std::wstring_view(s.data() + pos, count < avail ? count : avail);
}

template <typename T>
class OwnedVec {
  public:
    OwnedVec() noexcept = default;

    OwnedVec(const OwnedVec& other) noexcept {
        if (Reserve(other.size_)) {
            for (size_t i = 0; i < other.size_; ++i) {
                ::new (data_ + i) T(other.data_[i]);
            }
            size_ = other.size_;
        }
    }

    OwnedVec(OwnedVec&& other) noexcept
        : data_(other.data_), size_(other.size_), cap_(other.cap_) {
        other.data_ = nullptr;
        other.size_ = 0;
        other.cap_ = 0;
    }

    ~OwnedVec() {
        Reset();
    }

    OwnedVec& operator=(const OwnedVec& other) noexcept {
        if (this != &other) {
            OwnedVec copy(other);
            *this = std::move(copy);
        }
        return *this;
    }

    OwnedVec& operator=(OwnedVec&& other) noexcept {
        if (this != &other) {
            Reset();
            data_ = other.data_;
            size_ = other.size_;
            cap_ = other.cap_;
            other.data_ = nullptr;
            other.size_ = 0;
            other.cap_ = 0;
        }
        return *this;
    }

    static constexpr size_t kMaxCap = (static_cast<size_t>(-1) >> 1) / sizeof(T);

    bool Reserve(size_t new_cap) noexcept {
        if (new_cap <= cap_) {
            return true;
        }
        if (new_cap > kMaxCap) {
            return false;
        }
        auto* next = static_cast<T*>(HeapAlloc(GetProcessHeap(), 0, new_cap * sizeof(T)));
        if (!next) {
            return false;
        }
        for (size_t i = 0; i < size_; ++i) {
            ::new (next + i) T(std::move(data_[i]));
            data_[i].~T();
        }
        if (data_) {
            HeapFree(GetProcessHeap(), 0, data_);
        }
        data_ = next;
        cap_ = new_cap;
        return true;
    }

    bool Resize(size_t new_size) noexcept {
        if (new_size < size_) {
            for (size_t i = new_size; i < size_; ++i) {
                data_[i].~T();
            }
            size_ = new_size;
            return true;
        }
        if (!Reserve(new_size)) {
            return false;
        }
        for (size_t i = size_; i < new_size; ++i) {
            ::new (data_ + i) T();
        }
        size_ = new_size;
        return true;
    }

    bool PushBack(const T& value) noexcept {
        if (!EnsureSpaceForOne()) {
            return false;
        }
        ::new (data_ + size_) T(value);
        ++size_;
        return true;
    }

    bool PushBack(T&& value) noexcept {
        if (!EnsureSpaceForOne()) {
            return false;
        }
        ::new (data_ + size_) T(std::move(value));
        ++size_;
        return true;
    }

    void Clear() noexcept {
        for (size_t i = 0; i < size_; ++i) {
            data_[i].~T();
        }
        size_ = 0;
    }

    void Reset() noexcept {
        Clear();
        if (data_) {
            HeapFree(GetProcessHeap(), 0, data_);
            data_ = nullptr;
        }
        cap_ = 0;
    }

    T* Data() noexcept { return data_; }
    const T* Data() const noexcept { return data_; }
    size_t Size() const noexcept { return size_; }
    bool Empty() const noexcept { return size_ == 0; }
    T& operator[](size_t i) noexcept { return data_[i]; }
    const T& operator[](size_t i) const noexcept { return data_[i]; }
    T* begin() noexcept { return data_; }
    T* end() noexcept { return data_ + size_; }
    const T* begin() const noexcept { return data_; }
    const T* end() const noexcept { return data_ + size_; }

  private:
    bool EnsureSpaceForOne() noexcept {
        if (size_ < cap_) {
            return true;
        }
        constexpr size_t kInitialCap = kMaxCap < 8u ? kMaxCap : 8u;
        if (cap_ >= kMaxCap) {
            return false;
        }
        const size_t grown =
            cap_ == 0 ? kInitialCap : (cap_ > (kMaxCap / 2u) ? kMaxCap : (cap_ * 2u));
        return Reserve(grown);
    }

    T* data_ = nullptr;
    size_t size_ = 0;
    size_t cap_ = 0;
};

template <typename CharT>
class BasicHeapString {
  public:
    using ViewType = std::basic_string_view<CharT>;

    BasicHeapString() noexcept = default;

    BasicHeapString(const BasicHeapString& other) noexcept {
        Assign(other.View());
    }

    BasicHeapString(BasicHeapString&& other) noexcept
        : data_(other.data_), size_(other.size_), cap_(other.cap_) {
        other.data_ = nullptr;
        other.size_ = 0;
        other.cap_ = 0;
    }

    ~BasicHeapString() {
        if (data_) {
            HeapFree(GetProcessHeap(), 0, data_);
        }
    }

    BasicHeapString& operator=(const BasicHeapString& other) noexcept {
        if (this != &other) {
            Assign(other.View());
        }
        return *this;
    }

    BasicHeapString& operator=(BasicHeapString&& other) noexcept {
        if (this != &other) {
            if (data_) {
                HeapFree(GetProcessHeap(), 0, data_);
            }
            data_ = other.data_;
            size_ = other.size_;
            cap_ = other.cap_;
            other.data_ = nullptr;
            other.size_ = 0;
            other.cap_ = 0;
        }
        return *this;
    }

    static constexpr size_t kMaxCap = (static_cast<size_t>(-1) >> 1) / sizeof(CharT);
    static constexpr size_t kMaxChars = kMaxCap - 1u;

    bool Reserve(size_t chars) noexcept {
        if (chars > kMaxChars) {
            return false;
        }
        const size_t needed = chars + 1u;
        if (needed <= cap_) {
            return true;
        }
        auto* next = static_cast<CharT*>(HeapAlloc(GetProcessHeap(), 0, needed * sizeof(CharT)));
        if (!next) {
            return false;
        }
        if (size_ > 0 && data_) {
            std::memcpy(next, data_, size_ * sizeof(CharT));
        }
        next[size_] = CharT{0};
        if (data_) {
            HeapFree(GetProcessHeap(), 0, data_);
        }
        data_ = next;
        cap_ = needed;
        return true;
    }

    bool Resize(size_t new_size) noexcept {
        if (new_size > size_ && !Reserve(new_size)) {
            return false;
        }
        if (new_size > size_) {
            std::memset(data_ + size_, 0, (new_size - size_) * sizeof(CharT));
        }
        size_ = new_size;
        if (data_) {
            data_[size_] = CharT{0};
        }
        return true;
    }

    bool Assign(ViewType text) noexcept {
        Clear();
        return Append(text);
    }

    bool Append(ViewType text) noexcept {
        if (text.empty()) {
            return true;
        }
        if (!EnsureAdditional(text.size())) {
            return false;
        }
        std::memcpy(data_ + size_, text.data(), text.size() * sizeof(CharT));
        size_ += text.size();
        data_[size_] = CharT{0};
        return true;
    }

    bool AppendRepeat(size_t count, CharT ch) noexcept {
        if (count == 0) {
            return true;
        }
        if (!EnsureAdditional(count)) {
            return false;
        }
        for (size_t i = 0; i < count; ++i) {
            data_[size_ + i] = ch;
        }
        size_ += count;
        data_[size_] = CharT{0};
        return true;
    }

    bool PushBack(CharT ch) noexcept {
        if (!EnsureAdditional(1u)) {
            return false;
        }
        data_[size_] = ch;
        ++size_;
        data_[size_] = CharT{0};
        return true;
    }

    void PopBack() noexcept {
        if (size_ > 0) {
            --size_;
            data_[size_] = CharT{0};
        }
    }

    void Clear() noexcept {
        size_ = 0;
        if (data_) {
            data_[0] = CharT{0};
        }
    }

    CharT* Data() noexcept { return data_; }
    const CharT* Data() const noexcept { return data_ ? data_ : EmptyLiteral(); }
    const CharT* CStr() const noexcept { return Data(); }
    size_t Size() const noexcept { return size_; }
    bool Empty() const noexcept { return size_ == 0; }
    CharT Back() const noexcept { return data_[size_ - 1u]; }
    ViewType View() const noexcept { return ViewType(Data(), size_); }

  private:
    static const CharT* EmptyLiteral() noexcept {
        static constexpr CharT kEmpty[1] = {CharT{0}};
        return kEmpty;
    }

    bool EnsureAdditional(size_t extra) noexcept {
        if (extra > kMaxChars - size_) {
            return false;
        }
        const size_t target = size_ + extra;
        const size_t needed = target + 1u;
        if (needed <= cap_) {
            return true;
        }
        size_t grown = cap_ == 0 ? 32u : cap_;
        while (grown < needed) {
            if (grown > (kMaxCap / 2u)) {
                grown = needed;
                break;
            }
            grown *= 2u;
        }
        return Reserve(grown - 1u);
    }

    CharT* data_ = nullptr;
    size_t size_ = 0;
    size_t cap_ = 0;
};

using WideStr = BasicHeapString<wchar_t>;
using ByteStr = BasicHeapString<char>;

}  // namespace filetomb

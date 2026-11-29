<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vitepress';
import { useBlog } from './blog';

interface LightboxItem {
  src: string;
  alt: string;
  caption: string;
}

const route = useRoute();
const { c } = useBlog();
const active = ref<LightboxItem | null>(null);
const closeBtn = ref<HTMLButtonElement | null>(null);
let triggerEl: HTMLElement | null = null;
let prevOverflow = '';
let scrollLocked = false;

const ZOOMABLE_SELECTOR = '.post .banner .stage img, .post .post-body figure img, .post .vp-doc img';

function lockScroll() {
  if (scrollLocked) return;
  prevOverflow = document.documentElement.style.overflow;
  document.documentElement.style.overflow = 'hidden';
  scrollLocked = true;
}

function unlockScroll() {
  if (!scrollLocked) return;
  document.documentElement.style.overflow = prevOverflow;
  scrollLocked = false;
}

function close() {
  if (!active.value) return;
  active.value = null;
  unlockScroll();
  if (triggerEl && triggerEl.isConnected) {
    triggerEl.focus({ preventScroll: true });
  }
  triggerEl = null;
}

function isEligibleImage(img: HTMLImageElement): boolean {
  if (img.classList.contains('no-lightbox') || img.hasAttribute('data-no-lightbox')) return false;
  if (img.closest('a, button, .lb-backdrop')) return false;
  const src = img.currentSrc || img.src;
  if (!src || /\.svg(\?|$)/i.test(src)) return false;
  if (img.naturalWidth > 0 && img.naturalHeight > 0 && img.naturalWidth < 120 && img.naturalHeight < 120) return false;
  return true;
}

function openForImage(img: HTMLImageElement) {
  if (!isEligibleImage(img)) return;
  const src = img.currentSrc || img.src;
  const alt = img.alt || '';
  const figCaption = img.closest('figure')?.querySelector('figcaption')?.textContent?.trim() || '';
  triggerEl = img;
  active.value = { src, alt, caption: figCaption || alt };
  lockScroll();
  nextTick(() => closeBtn.value?.focus({ preventScroll: true }));
}

function onDocumentClick(event: MouseEvent) {
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  const target = event.target;
  if (!(target instanceof HTMLImageElement)) return;
  if (!target.matches(ZOOMABLE_SELECTOR)) return;
  openForImage(target);
}

function onKeyDown(event: KeyboardEvent) {
  if (event.key === 'Escape' && active.value) {
    event.preventDefault();
    close();
  }
}

watch(() => route.path, () => close());

onMounted(() => {
  document.addEventListener('click', onDocumentClick);
  window.addEventListener('keydown', onKeyDown);
});

onBeforeUnmount(() => {
  document.removeEventListener('click', onDocumentClick);
  window.removeEventListener('keydown', onKeyDown);
  unlockScroll();
});
</script>

<template>
  <Transition name="lb-fade">
    <div
      v-if="active"
      class="lb-backdrop"
      role="dialog"
      aria-modal="true"
      :aria-label="c.lightboxDialog"
      @click.self="close"
    >
      <button
        ref="closeBtn"
        type="button"
        class="lb-close"
        :aria-label="c.lightboxClose"
        :title="c.lightboxClose"
        @click="close"
      >
        <svg viewBox="0 0 24 24" width="22" height="22" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round">
          <path d="M6 6l12 12M18 6L6 18" />
        </svg>
      </button>
      <figure class="lb-figure" @click.self="close">
        <img class="lb-img" :src="active.src" :alt="active.alt" decoding="async" @click.stop>
        <figcaption v-if="active.caption" class="lb-caption" @click.stop>{{ active.caption }}</figcaption>
      </figure>
    </div>
  </Transition>
</template>

<style scoped>
.lb-backdrop {
  position: fixed;
  inset: 0;
  z-index: 200;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 2.5rem 1.25rem 1.5rem;
  background: rgb(9 13 24 / 0.88);
  backdrop-filter: blur(6px);
  cursor: zoom-out;
}
.lb-close {
  position: fixed;
  top: 1rem;
  right: 1rem;
  z-index: 201;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.75rem;
  height: 2.75rem;
  padding: 0;
  border: 1px solid rgb(255 255 255 / 0.22);
  border-radius: 999px;
  background: rgb(17 24 39 / 0.78);
  color: #f8fafc;
  cursor: pointer;
  transition: background-color 180ms, transform 180ms var(--b-ease), border-color 180ms;
}
.lb-close:hover {
  background: rgb(30 41 59 / 0.95);
  border-color: rgb(255 255 255 / 0.45);
  transform: scale(1.06);
}
.lb-close:focus-visible {
  outline: 2px solid #5aa6ff;
  outline-offset: 3px;
}
.lb-figure {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  max-width: 100%;
  max-height: 100%;
  margin: 0;
  gap: 0.9rem;
}
.lb-img {
  display: block;
  max-width: 92vw;
  max-height: 82vh;
  width: auto;
  height: auto;
  object-fit: contain;
  border-radius: 12px;
  box-shadow: 0 24px 80px rgb(0 0 0 / 0.6), 0 0 0 1px rgb(255 255 255 / 0.12);
  cursor: default;
}
.lb-caption {
  max-width: min(92vw, 52rem);
  margin: 0;
  padding: 0.45rem 1rem;
  border-radius: 10px;
  background: rgb(15 23 42 / 0.72);
  color: rgb(241 245 249 / 0.95);
  font-size: 0.9375rem;
  line-height: 1.6;
  text-align: center;
  text-wrap: pretty;
  cursor: text;
}
.lb-fade-enter-active,
.lb-fade-leave-active {
  transition: opacity 200ms var(--b-ease);
}
.lb-fade-enter-active .lb-img,
.lb-fade-leave-active .lb-img {
  transition: transform 220ms var(--b-ease);
}
.lb-fade-enter-from,
.lb-fade-leave-to {
  opacity: 0;
}
.lb-fade-enter-from .lb-img,
.lb-fade-leave-to .lb-img {
  transform: scale(0.96);
}
@media (max-width: 639px) {
  .lb-backdrop { padding: 3.5rem 0.75rem 1rem; }
  .lb-img { max-width: 95vw; max-height: 78vh; border-radius: 8px; }
  .lb-caption { font-size: 0.875rem; }
}
@media (prefers-reduced-motion: reduce) {
  .lb-fade-enter-active,
  .lb-fade-leave-active,
  .lb-fade-enter-active .lb-img,
  .lb-fade-leave-active .lb-img,
  .lb-close {
    transition: none;
  }
}
</style>

import assert from "node:assert/strict";
import { test } from "node:test";
import {
  computeTransitionRadius,
  effectiveDarkForVariant,
  isFixedDarkLook,
  lookSupportsColorMode,
  nextToggledColorMode,
  parseColorMode,
  resolveColorMode,
  resolveInitialRootMode,
  supportsColorMode,
} from "./color_mode_state.ts";

test("parseColorMode accepts light, dark, system and falls back to system", () => {
  assert.equal(parseColorMode("light"), "light");
  assert.equal(parseColorMode("dark"), "dark");
  assert.equal(parseColorMode("system"), "system");
  assert.equal(parseColorMode(null), "system");
  assert.equal(parseColorMode(undefined), "system");
  assert.equal(parseColorMode("auto"), "system");
});

test("resolveColorMode resolves explicit and system preferences", () => {
  assert.equal(resolveColorMode("light", true), "light");
  assert.equal(resolveColorMode("light", false), "light");
  assert.equal(resolveColorMode("dark", true), "dark");
  assert.equal(resolveColorMode("dark", false), "dark");
  assert.equal(resolveColorMode("system", true), "dark");
  assert.equal(resolveColorMode("system", false), "light");
});

test("nextToggledColorMode flips resolved light/dark cleanly", () => {
  assert.equal(nextToggledColorMode("light"), "dark");
  assert.equal(nextToggledColorMode("dark"), "light");
});

test("effectiveDarkForVariant switches only variants with darkTokens and leaves fixed looks intact", () => {
  const calendar = { dark: false, darkTokens: { "--bg": "#0B0E14" } };
  const night = { dark: true };
  const mica = { dark: false };

  assert.equal(supportsColorMode(calendar), true);
  assert.equal(supportsColorMode(night), false);
  assert.equal(supportsColorMode(mica), false);

  assert.equal(effectiveDarkForVariant(calendar, "light"), false);
  assert.equal(effectiveDarkForVariant(calendar, "dark"), true);

  assert.equal(effectiveDarkForVariant(night, "light"), true);
  assert.equal(effectiveDarkForVariant(night, "dark"), true);

  assert.equal(effectiveDarkForVariant(mica, "light"), false);
  assert.equal(effectiveDarkForVariant(mica, "dark"), false);
});

test("resolveInitialRootMode and look capability helpers stay consistent", () => {
  assert.equal(lookSupportsColorMode("calendar"), true);
  assert.equal(lookSupportsColorMode("night"), false);
  assert.equal(lookSupportsColorMode("mica"), false);
  assert.equal(isFixedDarkLook("night"), true);
  assert.equal(isFixedDarkLook("vigil"), true);
  assert.equal(isFixedDarkLook("tunnel"), true);
  assert.equal(isFixedDarkLook("calendar"), false);
  assert.equal(isFixedDarkLook("mica"), false);
  assert.equal(resolveInitialRootMode("calendar", "dark", false), "dark");
  assert.equal(resolveInitialRootMode("calendar", "system", true), "dark");
  assert.equal(resolveInitialRootMode("calendar", "system", false), "light");
  assert.equal(resolveInitialRootMode("night", "light", false), "dark");
  assert.equal(resolveInitialRootMode("vigil", "light", false), "dark");
  assert.equal(resolveInitialRootMode("tunnel", "light", false), "dark");
  assert.equal(resolveInitialRootMode("mica", "dark", true), "light");
});

test("computeTransitionRadius reaches the farthest viewport corner", () => {
  assert.equal(computeTransitionRadius(0, 0, 300, 400), 500);
  assert.equal(computeTransitionRadius(150, 200, 300, 400), 250);
});

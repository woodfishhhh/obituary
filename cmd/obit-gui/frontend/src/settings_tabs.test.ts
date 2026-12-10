import assert from "node:assert/strict";
import { test } from "node:test";
import {
  nextSettingsTabOnKey,
  resolveActiveSettingsTab,
  resolveSettingsTabs,
  sectionDomId,
} from "./settings_tabs.ts";

test("resolveSettingsTabs omits empty optional categories cleanly", () => {
  assert.deepEqual(
    resolveSettingsTabs({ hasIntegration: true, hasAdvanced: true }),
    ["general", "cleanup", "integration", "advanced", "about"],
  );
  assert.deepEqual(
    resolveSettingsTabs({ hasIntegration: false, hasAdvanced: true }),
    ["general", "cleanup", "advanced", "about"],
  );
  assert.deepEqual(
    resolveSettingsTabs({ hasIntegration: true, hasAdvanced: false }),
    ["general", "cleanup", "integration", "about"],
  );
  assert.deepEqual(
    resolveSettingsTabs({ hasIntegration: false, hasAdvanced: false }),
    ["general", "cleanup", "about"],
  );
});

test("resolveActiveSettingsTab prioritizes cross-page target over remembered tab with safe fallback", () => {
  const full = resolveSettingsTabs({ hasIntegration: true, hasAdvanced: true });
  assert.equal(resolveActiveSettingsTab("cleanup", "integration", full), "cleanup");
  assert.equal(resolveActiveSettingsTab(null, "integration", full), "integration");
  assert.equal(resolveActiveSettingsTab(undefined, undefined, full), "general");

  const withoutAdvanced = resolveSettingsTabs({ hasIntegration: true, hasAdvanced: false });
  assert.equal(resolveActiveSettingsTab("advanced", "cleanup", withoutAdvanced), "cleanup");
  assert.equal(resolveActiveSettingsTab("advanced", "advanced", withoutAdvanced), "general");
});

test("nextSettingsTabOnKey wraps around and supports Home/End", () => {
  const tabs = resolveSettingsTabs({ hasIntegration: true, hasAdvanced: false });
  assert.equal(nextSettingsTabOnKey("ArrowRight", "general", tabs), "cleanup");
  assert.equal(nextSettingsTabOnKey("ArrowRight", "about", tabs), "general");
  assert.equal(nextSettingsTabOnKey("ArrowLeft", "general", tabs), "about");
  assert.equal(nextSettingsTabOnKey("ArrowDown", "cleanup", tabs), "integration");
  assert.equal(nextSettingsTabOnKey("ArrowUp", "cleanup", tabs), "general");
  assert.equal(nextSettingsTabOnKey("Home", "integration", tabs), "general");
  assert.equal(nextSettingsTabOnKey("End", "general", tabs), "about");
  assert.equal(nextSettingsTabOnKey("Enter", "general", tabs), null);
});

test("nextSettingsTabOnKey ignores non-navigation keys even when current tab is unavailable", () => {
  const tabs = resolveSettingsTabs({ hasIntegration: true, hasAdvanced: false });
  assert.equal(nextSettingsTabOnKey("Enter", "advanced", tabs), null);
  assert.equal(nextSettingsTabOnKey("Tab", "advanced", tabs), null);
  assert.equal(nextSettingsTabOnKey("Escape", "advanced", tabs), null);
  assert.equal(nextSettingsTabOnKey("ArrowRight", "advanced", tabs), "general");
  assert.equal(nextSettingsTabOnKey("ArrowLeft", "advanced", tabs), "about");
  assert.equal(nextSettingsTabOnKey("Home", "advanced", tabs), "general");
  assert.equal(nextSettingsTabOnKey("End", "advanced", tabs), "about");
});

test("sectionDomId maps deep-link sections to stable DOM anchors", () => {
  assert.equal(sectionDomId("about"), "about");
  assert.equal(sectionDomId("quota"), "settings-section-quota");
  assert.equal(sectionDomId("proposal-mode"), "settings-section-proposal-mode");
});

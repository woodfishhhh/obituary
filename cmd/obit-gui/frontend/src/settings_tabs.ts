// Pure category-tab catalog, deep-link resolution, and keyboard tab cycling
// for the desktop Settings page. Kept DOM-free so node --test exercises every
// branch directly.

export type SettingsTabId = "general" | "cleanup" | "integration" | "advanced" | "about";
export type SettingsSectionId = "quota" | "proposal-mode" | "about";

export interface SettingsTarget {
  tab: SettingsTabId;
  section?: SettingsSectionId;
}

export interface SettingsNavRequest extends SettingsTarget {
  seq: number;
}

export interface SettingsAvailability {
  hasIntegration: boolean;
  hasAdvanced: boolean;
}

export const ALL_SETTINGS_TABS: readonly SettingsTabId[] = [
  "general",
  "cleanup",
  "integration",
  "advanced",
  "about",
] as const;

export function resolveSettingsTabs(avail: SettingsAvailability): SettingsTabId[] {
  return ALL_SETTINGS_TABS.filter((id) => {
    if (id === "integration") return avail.hasIntegration;
    if (id === "advanced") return avail.hasAdvanced;
    return true;
  });
}

// Explicit cross-page navigation targets always take priority over the
// remembered tab from earlier in the session; unavailable tabs gracefully
// fall back to the remembered tab or the first available tab ("general").
export function resolveActiveSettingsTab(
  requested: SettingsTabId | null | undefined,
  remembered: SettingsTabId | null | undefined,
  available: readonly SettingsTabId[],
): SettingsTabId {
  if (requested && available.includes(requested)) return requested;
  if (remembered && available.includes(remembered)) return remembered;
  return available[0] ?? "general";
}

export function sectionDomId(section: SettingsSectionId): string {
  if (section === "about") return "about";
  return `settings-section-${section}`;
}

export function nextSettingsTabOnKey(
  key: string,
  current: SettingsTabId,
  available: readonly SettingsTabId[],
): SettingsTabId | null {
  if (available.length <= 1) return null;
  const idx = available.indexOf(current);
  switch (key) {
    case "ArrowRight":
    case "ArrowDown":
      return idx < 0 ? available[0] : available[(idx + 1) % available.length];
    case "ArrowLeft":
    case "ArrowUp":
      return idx < 0 ? available[available.length - 1] : available[(idx - 1 + available.length) % available.length];
    case "Home":
      return available[0];
    case "End":
      return available[available.length - 1];
    default:
      return null;
  }
}

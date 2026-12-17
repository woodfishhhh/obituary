import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { onboardingApi, useApi } from "./api";
import { sizeUnit, useSizeUnitChoice } from "./bytes";
import { DropIngestProvider, ReopenOnboardingProvider } from "./components/DropIngestModal";
import HealthGuardBanner from "./components/HealthGuardBanner";
import { HealthGuardProvider } from "./components/HealthGuardContext";
import { applyNavigationToDialogFlags, resolveAllModalVisibility } from "./components/health_guard_state";
import OnboardingWizard from "./components/OnboardingWizard";
import { SpaceRadarProvider } from "./components/SpaceRadarContext";
import { useColorMode } from "./color_mode";
import { effectiveDarkForVariant } from "./color_mode_state";
import { RefreshContext, useLoad } from "./hooks";
import { lang, toTag } from "./i18n";
import type { SettingsNavRequest, SettingsTabId, SettingsTarget } from "./settings_tabs";
import type { PageId } from "./shell";
import { cjkJa, cjkZhTW, serifJa, serifZhTW, type Variant } from "./theme";
import { ConfirmProvider, FrameProvider, NavProvider, PageBoundary, SettingsNavProvider, ToastProvider } from "./ui";

export type { PageId } from "./shell";

export const navFor = (v: Variant): PageId[] =>
  // In the order things happen: due for burial, then the graveyard.
  v.home === "horizon" ? ["horizon", "decisions", "settings", "logs"] : ["upcoming", "graveyard", "decisions", "settings", "logs"];

// The window: shared providers around the variant's own shell. The page
// chosen survives a change of variant when the new one has it too.
export default function App({ variant, page: forced, style }: { variant: Variant; page?: PageId; style?: CSSProperties }) {
  const api = useApi();
  const nav = useMemo(() => navFor(variant), [variant]);
  const navRef = useRef(nav);
  navRef.current = nav;
  const [chosen, setPageState] = useState<PageId | null>(null);
  const [settingsTab, setSettingsTab] = useState<SettingsTabId>("general");
  const [settingsRequest, setSettingsRequest] = useState<SettingsNavRequest | null>(null);
  const settingsNavSeqRef = useRef(0);
  const setPage = useCallback((nextPage: PageId, target?: SettingsTarget) => {
    setPageState(nextPage);
    if (nextPage === "settings" && target) {
      setSettingsTab(target.tab);
      setSettingsRequest({ ...target, seq: ++settingsNavSeqRef.current });
    }
  }, []);
  const consumeSettingsRequest = useCallback((seq: number) => {
    setSettingsRequest((cur) => (cur?.seq === seq ? null : cur));
  }, []);
  const settingsNav = useMemo(
    () => ({ tab: settingsTab, setTab: setSettingsTab, request: settingsRequest, consumeRequest: consumeSettingsRequest }),
    [settingsTab, settingsRequest, consumeSettingsRequest],
  );
  const [radarOpen, setRadarOpen] = useState(false);
  const [healthOpen, setHealthOpen] = useState(false);
  const handleRadarOpenChange = useCallback((next: boolean) => {
    setRadarOpen(next);
    if (next) setHealthOpen(false);
  }, []);
  const handleHealthOpenChange = useCallback((next: boolean) => {
    setHealthOpen(next);
    if (next) setRadarOpen(false);
  }, []);
  const openRadar = useCallback(() => {
    if (api.ScanSpaceRadar) handleRadarOpenChange(true);
  }, [api, handleRadarOpenChange]);
  useEffect(() => {
    let active = true;
    const applyPage = (raw: unknown) => {
      if (!active) return;
      const next = applyNavigationToDialogFlags({ page: null, radarOpen: false, healthOpen: false }, raw, navRef.current, Boolean(api.ScanSpaceRadar));
      if (next.page) {
        setPage(next.page as PageId);
        setRadarOpen(false);
        setHealthOpen(false);
      } else if (next.radarOpen) {
        setHealthOpen(false);
        setRadarOpen(true);
      }
    };
    api.InitialPage?.().then(applyPage, () => {});
    const off = window.runtime?.EventsOn?.("obit:navigate", applyPage);
    return () => {
      active = false;
      off?.();
    };
  }, [api]);
  const [version, setVersion] = useState(0);
  const [onbKey, setOnbKey] = useState(0);
  const [onboardingOpen, setOnboardingOpen] = useState(false);
  const bump = useCallback(() => setVersion((n) => n + 1), []);
  const refresh = useMemo(() => ({ version, bump }), [version, bump]);
  const [frame, setFrame] = useState<HTMLElement | null>(null);
  const reopenOnboarding = useCallback(async () => {
    setRadarOpen(false);
    setHealthOpen(false);
    await api.ResetOnboarding?.();
    await onboardingApi()?.Reset?.();
    setOnbKey((k) => k + 1);
  }, [api]);
  const { data: s } = useLoad(() => api.Summary(), [api, version]);
  const page = chosen && nav.includes(chosen) ? chosen : forced && nav.includes(forced) ? forced : nav[0];
  const { Shell } = variant;
  const language = lang();
  const displaySizeUnit = useSizeUnitChoice()?.unit ?? sizeUnit();
  const colorMode = useColorMode();
  const effectiveDark = colorMode ? effectiveDarkForVariant(variant, colorMode.resolved) : variant.dark;
  const paletteTokens = effectiveDark && variant.darkTokens ? { ...variant.tokens, ...variant.darkTokens } : variant.tokens;
  const baseTokens = language === "en" && variant.tokensEn ? { ...paletteTokens, ...variant.tokensEn } : paletteTokens;
  const usesSerif = typeof baseTokens["--display"] === "string" && baseTokens["--display"].includes("Obit Serif");
  const tokens = language === "zh-TW"
    ? { ...baseTokens, "--font": cjkZhTW, ...(usesSerif ? { "--display": serifZhTW } : {}) }
    : language === "ja"
      ? { ...baseTokens, "--font": cjkJa, ...(usesSerif ? { "--display": serifJa } : {}) }
      : baseTokens;
  const dialogs = resolveAllModalVisibility(false, radarOpen, healthOpen);

  return (
    <div className="obit" ref={setFrame} data-nav={variant.nav} data-variant={variant.id} data-dark={effectiveDark} data-color-mode={effectiveDark ? "dark" : "light"} data-lang={language} data-size-unit={displaySizeUnit} lang={toTag(language)} style={{ ...(tokens as CSSProperties), ...style, position: "relative" }}>
      <FrameProvider value={frame}>
        <RefreshContext.Provider value={refresh}>
          <ToastProvider>
            <ConfirmProvider>
              {/* Keyed by language: the shell's memoised labels are rebuilt on a switch. */}
              <NavProvider value={setPage}>
                <SettingsNavProvider value={settingsNav}>
                <ReopenOnboardingProvider value={reopenOnboarding}>
                  <DropIngestProvider container={frame} blocked={onboardingOpen || dialogs.showRadar || dialogs.showHealth}>
                    <SpaceRadarProvider open={dialogs.showRadar} onOpenChange={handleRadarOpenChange}>
                      <HealthGuardProvider
                        detailsOpen={dialogs.showHealth}
                        onDetailsOpenChange={handleHealthOpenChange}
                        onOpenRadar={api.ScanSpaceRadar ? openRadar : undefined}
                      >
                        <HealthGuardBanner />
                        <div className="obit-stage">
                          <PageBoundary key={`${variant.id}:${page}:${language}`} onHome={() => setPage(nav[0])}>
                            <Shell key={language} page={page} nav={nav} setPage={setPage} summary={s} refresh={bump} />
                          </PageBoundary>
                        </div>
                        <OnboardingWizard
                          key={onbKey}
                          container={frame}
                          suppressed={dialogs.showRadar || dialogs.showHealth}
                          onDone={bump}
                          onOpenRadar={api.ScanSpaceRadar ? openRadar : undefined}
                          onOpenChange={setOnboardingOpen}
                        />
                      </HealthGuardProvider>
                    </SpaceRadarProvider>
                  </DropIngestProvider>
                </ReopenOnboardingProvider>
                </SettingsNavProvider>
              </NavProvider>
            </ConfirmProvider>
          </ToastProvider>
        </RefreshContext.Provider>
      </FrameProvider>
    </div>
  );
}

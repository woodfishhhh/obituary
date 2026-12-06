import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { onboardingApi, useApi } from "./api";
import { DropIngestProvider, ReopenOnboardingProvider } from "./components/DropIngestModal";
import OnboardingWizard from "./components/OnboardingWizard";
import { SpaceRadarProvider } from "./components/SpaceRadarContext";
import { applyNavigationToUiState } from "./components/space_radar_state";
import { RefreshContext, useLoad } from "./hooks";
import { lang, toTag } from "./i18n";
import type { PageId } from "./shell";
import { cjkJa, cjkZhTW, serifJa, serifZhTW, type Variant } from "./theme";
import { ConfirmProvider, FrameProvider, NavProvider, PageBoundary, ToastProvider } from "./ui";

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
  const [chosen, setPage] = useState<PageId | null>(null);
  const [radarOpen, setRadarOpen] = useState(false);
  const openRadar = useCallback(() => {
    if (api.ScanSpaceRadar) setRadarOpen(true);
  }, [api]);
  useEffect(() => {
    let active = true;
    const applyPage = (raw: unknown) => {
      if (!active) return;
      const next = applyNavigationToUiState({ page: null, radarOpen: false }, raw, navRef.current, Boolean(api.ScanSpaceRadar));
      if (next.page) {
        setPage(next.page as PageId);
        setRadarOpen(false);
      } else if (next.radarOpen) {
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
    await api.ResetOnboarding?.();
    await onboardingApi()?.Reset?.();
    setOnbKey((k) => k + 1);
  }, [api]);
  const { data: s } = useLoad(() => api.Summary(), [api, version]);
  const page = chosen && nav.includes(chosen) ? chosen : forced && nav.includes(forced) ? forced : nav[0];
  const { Shell } = variant;
  const language = lang();
  const baseTokens = language === "en" && variant.tokensEn ? { ...variant.tokens, ...variant.tokensEn } : variant.tokens;
  const usesSerif = typeof baseTokens["--display"] === "string" && baseTokens["--display"].includes("Obit Serif");
  const tokens = language === "zh-TW"
    ? { ...baseTokens, "--font": cjkZhTW, ...(usesSerif ? { "--display": serifZhTW } : {}) }
    : language === "ja"
      ? { ...baseTokens, "--font": cjkJa, ...(usesSerif ? { "--display": serifJa } : {}) }
      : baseTokens;

  return (
    <div className="obit" ref={setFrame} data-nav={variant.nav} data-variant={variant.id} data-dark={variant.dark} data-lang={language} lang={toTag(language)} style={{ ...(tokens as CSSProperties), ...style, position: "relative" }}>
      <FrameProvider value={frame}>
        <RefreshContext.Provider value={refresh}>
          <ToastProvider>
            <ConfirmProvider>
              {/* Keyed by language: the shell's memoised labels are rebuilt on a switch. */}
              <NavProvider value={setPage}>
                <ReopenOnboardingProvider value={reopenOnboarding}>
                  <DropIngestProvider container={frame} blocked={onboardingOpen || radarOpen}>
                    <SpaceRadarProvider open={radarOpen} onOpenChange={setRadarOpen}>
                      <PageBoundary key={`${variant.id}:${page}:${language}`} onHome={() => setPage(nav[0])}>
                        <Shell key={language} page={page} nav={nav} setPage={setPage} summary={s} refresh={bump} />
                      </PageBoundary>
                      <OnboardingWizard
                        key={onbKey}
                        container={frame}
                        suppressed={radarOpen}
                        onDone={bump}
                        onOpenRadar={api.ScanSpaceRadar ? openRadar : undefined}
                        onOpenChange={setOnboardingOpen}
                      />
                    </SpaceRadarProvider>
                  </DropIngestProvider>
                </ReopenOnboardingProvider>
              </NavProvider>
            </ConfirmProvider>
          </ToastProvider>
        </RefreshContext.Provider>
      </FrameProvider>
    </div>
  );
}

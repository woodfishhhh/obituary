import { useCallback, useMemo, useState, type CSSProperties } from "react";
import { useApi } from "./api";
import OnboardingWizard from "./components/OnboardingWizard";
import { RefreshContext, useLoad } from "./hooks";
import { lang } from "./i18n";
import type { PageId } from "./shell";
import type { Variant } from "./theme";
import { ConfirmProvider, FrameProvider, NavProvider, PageBoundary, ToastProvider } from "./ui";

export type { PageId } from "./shell";

export const navFor = (v: Variant): PageId[] =>
  // In the order things happen: due for burial, then the graveyard.
  v.home === "horizon" ? ["horizon", "decisions", "settings", "logs"] : ["upcoming", "graveyard", "decisions", "settings", "logs"];

// The window: shared providers around the variant's own shell. The page
// chosen survives a change of variant when the new one has it too.
export default function App({ variant, page: forced, style }: { variant: Variant; page?: PageId; style?: CSSProperties }) {
  const api = useApi();
  const nav = navFor(variant);
  const [chosen, setPage] = useState<PageId | null>(null);
  const [version, setVersion] = useState(0);
  const bump = useCallback(() => setVersion((n) => n + 1), []);
  const refresh = useMemo(() => ({ version, bump }), [version, bump]);
  const [frame, setFrame] = useState<HTMLElement | null>(null);
  const { data: s } = useLoad(() => api.Summary(), [api, version]);
  const page = chosen && nav.includes(chosen) ? chosen : forced && nav.includes(forced) ? forced : nav[0];
  const { Shell } = variant;
  const language = lang();
  const tokens = language === "en" && variant.tokensEn ? { ...variant.tokens, ...variant.tokensEn } : variant.tokens;

  return (
    <div className="obit" ref={setFrame} data-nav={variant.nav} data-variant={variant.id} data-dark={variant.dark} data-lang={language} lang={language === "zh" ? "zh-CN" : "en"} style={{ ...(tokens as CSSProperties), ...style, position: "relative" }}>
      <FrameProvider value={frame}>
        <RefreshContext.Provider value={refresh}>
          <ToastProvider>
            <ConfirmProvider>
              {/* Keyed by language: the shell's memoised labels are rebuilt on a switch. */}
              <NavProvider value={setPage}>
                <PageBoundary key={`${variant.id}:${page}:${language}`} onHome={() => setPage(nav[0])}>
                  <Shell key={language} page={page} nav={nav} setPage={setPage} summary={s} refresh={bump} />
                </PageBoundary>
                <OnboardingWizard container={frame} onDone={bump} />
              </NavProvider>
            </ConfirmProvider>
          </ToastProvider>
        </RefreshContext.Provider>
      </FrameProvider>
    </div>
  );
}

import { StrictMode, useCallback, useEffect, useMemo, useState } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import { ApiContext, defaultApi, useApi } from "./api";
import { AppearanceContext, savedLook, saveLook } from "./appearance";
import { cachedSizeUnit, cacheSizeUnit, parseSizeUnit, setSizeUnit, SizeUnitContext, type SizeUnit } from "./bytes";
import { looks } from "./catalog";
import { applyRootColorMode, ColorModeProvider, initRootColorMode, useColorMode } from "./color_mode";
import { effectiveDarkForVariant } from "./color_mode_state";
import { cachedLang, cacheLang, fromTag, LangContext, normalizePlatform, setLang, systemLang, t, type Lang, type Platform } from "./i18n";
import "./styles.css";
import type { Variant } from "./theme";

// The look the app starts with until the user picks another under 设置 > 外观.
const SHIPPED = "calendar";

// Apply root color-mode before React mounts to prevent a light flash on dark startup.
initRootColorMode(savedLook(SHIPPED));

function Root() {
  const api = useApi();
  const [variant, setVariant] = useState<Variant | null>(null);
  const [loading, setLoading] = useState<string>();
  // The backend owns the language (config.toml, shared with the tray and the
  // context menu). Until it answers, nothing is drawn; an older backend
  // without the field, or none at all, falls back to Windows' language.
  const [current, setCurrent] = useState<Lang | null>(null);
  const [unit, setUnit] = useState<SizeUnit>(() => cachedSizeUnit() ?? "mb");
  const [contextMenu, setContextMenu] = useState(false);
  const [platform, setPlatform] = useState<Platform>("windows");
  useEffect(() => {
    let live = true;
    api.Settings().then(
      (s) => {
        if (live) {
          setContextMenu(s.capabilities?.contextMenu === true);
          setPlatform(normalizePlatform(s.capabilities?.platform));
          const nextUnit = parseSizeUnit(s.effectiveSizeUnit ?? s.sizeUnit) ?? "mb";
          cacheSizeUnit(nextUnit);
          setUnit(nextUnit);
        }
        return fromTag(s.effectiveLanguage) ?? systemLang();
      },
      () => cachedLang() ?? systemLang(),
    ).then((next) => { if (live) { cacheLang(next); setCurrent(next); } });
    return () => { live = false; };
  }, [api]);
  if (current) setLang(current);
  setSizeUnit(unit);
  useEffect(() => { if (current) document.title = t("brand"); }, [current]);
  const langChoice = useMemo(() => ({
    lang: current ?? systemLang(),
    platform,
    contextMenu,
    adopt: (tag?: string) => { const next = fromTag(tag); if (next) { cacheLang(next); setCurrent(next); } },
  }), [current, platform, contextMenu]);
  const sizeUnitChoice = useMemo(() => ({
    unit,
    adopt: (raw?: string) => { const next = parseSizeUnit(raw); if (next) { cacheSizeUnit(next); setUnit(next); } },
  }), [unit]);

  // Each look is its own chunk, fetched the first time it is shown. A saved
  // id that no longer ships, or a chunk that fails to load, falls back to
  // the default.
  const show = useCallback(async (id: string, remember: boolean) => {
    const look = looks.find((l) => l.id === id) ?? looks.find((l) => l.id === SHIPPED)!;
    setLoading(look.id);
    try {
      const next = await look.load();
      setVariant(next);
      if (remember) saveLook(next.id);
    } catch (error) {
      if (look.id === SHIPPED) throw error;
      await show(SHIPPED, true);
    } finally {
      setLoading((l) => (l === look.id ? undefined : l));
    }
  }, []);

  useEffect(() => { void show(savedLook(SHIPPED), false); }, [show]);

  const colorMode = useColorMode();
  useEffect(() => {
    if (!variant || !colorMode) return;
    applyRootColorMode(effectiveDarkForVariant(variant, colorMode.resolved) ? "dark" : "light");
  }, [variant, colorMode]);

  const appearance = useMemo(
    () => (variant ? { current: variant.id, looks, loading, choose: (id: string) => { void show(id, true); } } : null),
    [variant, loading, show],
  );
  if (!variant || !current) return null;
  return (
    <LangContext.Provider value={langChoice}>
      <SizeUnitContext.Provider value={sizeUnitChoice}>
        <AppearanceContext.Provider value={appearance}>
          <App variant={variant} />
        </AppearanceContext.Provider>
      </SizeUnitContext.Provider>
    </LangContext.Provider>
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ApiContext.Provider value={defaultApi()}>
      <ColorModeProvider>
        <Root />
      </ColorModeProvider>
    </ApiContext.Provider>
  </StrictMode>,
);

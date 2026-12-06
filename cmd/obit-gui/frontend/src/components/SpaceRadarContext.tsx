import { Radar } from "lucide-react";
import { createContext, useContext, useMemo, type ReactNode } from "react";
import { useApi } from "../api";
import { t } from "../i18n";
import SpaceRadarModal from "./SpaceRadarModal";

export interface SpaceRadarContextValue {
  canOpen: boolean;
  openRadar: () => void;
  hasProvider: boolean;
}

const SpaceRadarContext = createContext<SpaceRadarContextValue>({
  canOpen: false,
  openRadar: () => {},
  hasProvider: false,
});

export function useSpaceRadar() {
  return useContext(SpaceRadarContext);
}

export function SpaceRadarProvider({
  open,
  onOpenChange,
  children,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  children: ReactNode;
}) {
  const api = useApi();
  const canOpen = Boolean(api.ScanSpaceRadar);
  const value = useMemo<SpaceRadarContextValue>(
    () => ({
      canOpen,
      openRadar: () => {
        if (canOpen) onOpenChange(true);
      },
      hasProvider: true,
    }),
    [canOpen, onOpenChange],
  );

  return (
    <SpaceRadarContext.Provider value={value}>
      {children}
      {canOpen ? <SpaceRadarModal open={open} onOpenChange={onOpenChange} /> : null}
    </SpaceRadarContext.Provider>
  );
}

export function SpaceRadarQuickButton({ compact = false }: { compact?: boolean }) {
  const { canOpen, openRadar } = useSpaceRadar();
  if (!canOpen) return null;
  return (
    <button
      type="button"
      className={`radar-quick-btn${compact ? " compact" : ""}`}
      onClick={openRadar}
      title={t("radar.quickHint")}
    >
      <Radar size={14} aria-hidden />
      <span>{t("radar.quickBtn")}</span>
    </button>
  );
}

export function SpaceRadarQuickBanner() {
  const { canOpen, openRadar } = useSpaceRadar();
  if (!canOpen) return null;
  return (
    <div className="radar-quick-banner" role="region" aria-label={t("radar.quickBtn")}>
      <span className="radar-quick-banner-ico"><Radar size={16} aria-hidden /></span>
      <div className="radar-quick-banner-copy">
        <b>{t("radar.quickBtn")}</b>
        <span>{t("radar.quickHint")}</span>
      </div>
      <button type="button" className="radar-quick-btn" onClick={openRadar}>
        <Radar size={14} aria-hidden />
        <span>{t("radar.openBtn")}</span>
      </button>
    </div>
  );
}

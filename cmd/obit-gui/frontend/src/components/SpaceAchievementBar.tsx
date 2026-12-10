import { Archive, Flame, Radar, Share2, Sparkles } from "lucide-react";
import { useState } from "react";
import { useApi } from "../api";
import { bytes } from "../format";
import { useLoad, useRefresh } from "../hooks";
import { t } from "../i18n";
import AchievementCardModal from "./AchievementCardModal";
import { useSpaceRadar } from "./SpaceRadarContext";
import SpaceRadarModal from "./SpaceRadarModal";

// Compact space achievement banner placed in the Graveyard header.
// Prominently surfaces truly freed space (purgedBytes) alongside currently
// recoverable graveyard storage (graveBytes) and rescued items (resurrected),
// with a lightweight local-only redacted share card trigger.
export default function SpaceAchievementBar({ graveBytes, compact = false }: { graveBytes?: number; compact?: boolean }) {
  const api = useApi();
  const { version } = useRefresh();
  const radar = useSpaceRadar();
  const [cardOpen, setCardOpen] = useState(false);
  const [localRadarOpen, setLocalRadarOpen] = useState(false);
  const canOpenRadar = radar.hasProvider ? radar.canOpen : Boolean(api.ScanSpaceRadar);
  const handleOpenRadar = () => {
    if (radar.hasProvider) {
      radar.openRadar();
    } else {
      setLocalRadarOpen(true);
    }
  };
  const { data } = useLoad(
    () => (api.SpaceStats ? api.SpaceStats().catch(() => null) : Promise.resolve(null)),
    [api, version],
  );
  if (!data) return null;

  const recoverable = graveBytes ?? data.graveBytes;

  return (
    <>
      <div className={`space-bar-wrap${compact ? " compact" : ""}`}>
        <div className={`space-bar${compact ? " compact" : ""}`} role="region" aria-label={t("space.label")}>
          <div className="space-metrics">
            <div className="space-stat primary">
              <span className="space-stat-label"><Flame size={12.5} aria-hidden /><span>{t("space.freed")}</span></span>
              <b className="space-stat-val">{bytes(data.purgedBytes)}</b>
            </div>
            <div className="space-stat">
              <span className="space-stat-label"><Archive size={12.5} aria-hidden /><span>{t("space.recoverable")}</span></span>
              <b className="space-stat-val">{bytes(recoverable)}</b>
            </div>
            <div className="space-stat">
              <span className="space-stat-label"><Sparkles size={12.5} aria-hidden /><span>{t("space.rescued")}</span></span>
              <b className="space-stat-val">{t("space.rescuedCount", data.resurrected)}</b>
            </div>
          </div>
          <div className="space-actions">
            {canOpenRadar ? (
              <button
                type="button"
                className="space-radar-btn"
                onClick={handleOpenRadar}
                title={t("radar.openBtn")}
              >
                <Radar size={13.5} aria-hidden />
                <span>{t("radar.openBtn")}</span>
              </button>
            ) : null}
            <button
              type="button"
              className="space-share-btn"
              onClick={() => setCardOpen(true)}
              title={t("space.shareBtn")}
            >
              <Share2 size={13.5} aria-hidden />
              <span>{t("space.shareBtn")}</span>
            </button>
          </div>
        </div>
      </div>
      <AchievementCardModal
        open={cardOpen}
        onOpenChange={setCardOpen}
        stats={{
          purgedBytes: data.purgedBytes,
          graveBytes: recoverable,
          resurrected: data.resurrected,
        }}
      />
      {!radar.hasProvider && api.ScanSpaceRadar ? (
        <SpaceRadarModal open={localRadarOpen} onOpenChange={setLocalRadarOpen} />
      ) : null}
    </>
  );
}

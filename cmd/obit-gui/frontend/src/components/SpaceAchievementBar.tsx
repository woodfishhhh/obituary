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
      <div className={`space-bar${compact ? " compact" : ""}`} role="region" aria-label={t("space.label")}>
        <div className="space-stat primary">
          <span className="space-stat-label"><Flame size={13} aria-hidden />{t("space.freed")}</span>
          <b className="space-stat-val">{bytes(data.purgedBytes)}</b>
        </div>
        <span className="space-sep" aria-hidden />
        <div className="space-stat">
          <span className="space-stat-label"><Archive size={13} aria-hidden />{t("space.recoverable")}</span>
          <b className="space-stat-val">{bytes(recoverable)}</b>
        </div>
        <span className="space-sep" aria-hidden />
        <div className="space-stat">
          <span className="space-stat-label"><Sparkles size={13} aria-hidden />{t("space.rescued")}</span>
          <b className="space-stat-val">{t("space.rescuedCount", data.resurrected)}</b>
        </div>
        <span className="space-sep" aria-hidden />
        {canOpenRadar ? (
          <>
            <button
              type="button"
              className="space-radar-btn"
              onClick={handleOpenRadar}
              title={t("radar.openBtn")}
            >
              <Radar size={13} aria-hidden />
              <span>{t("radar.openBtn")}</span>
            </button>
            <span className="space-sep" aria-hidden />
          </>
        ) : null}
        <button
          type="button"
          className="space-share-btn"
          onClick={() => setCardOpen(true)}
          title={t("space.shareBtn")}
        >
          <Share2 size={13} aria-hidden />
          <span>{t("space.shareBtn")}</span>
        </button>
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

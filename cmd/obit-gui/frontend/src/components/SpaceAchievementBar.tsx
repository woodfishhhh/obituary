import { Archive, Flame, Sparkles } from "lucide-react";
import { useApi } from "../api";
import { bytes } from "../format";
import { useLoad, useRefresh } from "../hooks";
import { t } from "../i18n";

// Compact space achievement banner placed in the Graveyard header.
// Prominently surfaces truly freed space (purgedBytes) alongside currently
// recoverable graveyard storage (graveBytes) and rescued items (resurrected).
export default function SpaceAchievementBar({ graveBytes, compact = false }: { graveBytes?: number; compact?: boolean }) {
  const api = useApi();
  const { version } = useRefresh();
  const { data } = useLoad(
    () => (api.SpaceStats ? api.SpaceStats().catch(() => null) : Promise.resolve(null)),
    [api, version],
  );
  if (!data) return null;

  const recoverable = graveBytes ?? data.graveBytes;

  return (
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
    </div>
  );
}

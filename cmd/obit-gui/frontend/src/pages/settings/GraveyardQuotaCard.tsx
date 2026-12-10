import { HardDrive } from "lucide-react";
import { useEffect, useState } from "react";
import { errorText, useApi } from "../../api";
import { bytes } from "../../format";
import { useRefresh } from "../../hooks";
import { t } from "../../i18n";
import type { Settings as SettingsData } from "../../types";
import { Button, GraveQuotaBar, useConfirm, useToast } from "../../ui";
import { Switch } from "./SettingsControls";

const quotaPresets: [string, string, "MB" | "GB", string][] = [
  ["1GB", "1", "GB", "1 GB"],
  ["5GB", "5", "GB", "5 GB"],
  ["10GB", "10", "GB", "10 GB"],
  ["20GB", "20", "GB", "20 GB"],
];

function splitQuotaLimit(maxBytes: number): { amount: string; unit: "MB" | "GB" } {
  if (!maxBytes || maxBytes <= 0) return { amount: "5", unit: "GB" };
  const GiB = 1024 ** 3;
  const MiB = 1024 ** 2;
  if (maxBytes >= GiB && maxBytes % GiB === 0) return { amount: String(maxBytes / GiB), unit: "GB" };
  if (maxBytes >= MiB) return { amount: String(Number((maxBytes / MiB).toFixed(2))), unit: "MB" };
  return { amount: String(Number((maxBytes / MiB).toFixed(3))), unit: "MB" };
}

export default function GraveyardQuotaCard({ s, highlighted = false }: { s: SettingsData; highlighted?: boolean }) {
  const api = useApi();
  const { bump } = useRefresh();
  const confirm = useConfirm();
  const toast = useToast();
  const currentMax = s.graveyardMaxBytes ?? 0;
  const saved = splitQuotaLimit(currentMax);
  const [enabled, setEnabled] = useState(currentMax > 0);
  const [amount, setAmount] = useState(saved.amount);
  const [unit, setUnit] = useState<"MB" | "GB">(saved.unit);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const next = splitQuotaLimit(currentMax);
    setEnabled(currentMax > 0);
    setAmount(next.amount);
    setUnit(next.unit);
  }, [currentMax, s.graveyardMaxSize]);

  const parsed = Number(amount.trim());
  const valid = Number.isFinite(parsed) && parsed > 0;
  const candidate = valid ? `${parsed}${unit}` : "";
  const candidateBytes = valid ? Math.round(parsed * (unit === "GB" ? 1024 ** 3 : 1024 ** 2)) : 0;
  const dirty = enabled && (currentMax <= 0 || candidateBytes !== currentMax);

  async function toggleEnabled() {
    if (enabled) {
      if (currentMax <= 0) {
        setEnabled(false);
        return;
      }
      setBusy(true);
      try {
        const plan = await api.PlanGraveyardMaxSize!("");
        const receipt = await api.ApplyPlan(plan.id);
        if (receipt.error) {
          toast(t("quota.savedError", t("quota.unlimited"), receipt.error), "error");
        } else {
          toast(t("quota.savedUnlimited"));
        }
      } catch (error) {
        toast(errorText(error), "error");
      } finally {
        bump();
        setBusy(false);
      }
      return;
    }
    setEnabled(true);
  }

  async function saveLimit() {
    if (!valid || !candidate) {
      toast(t("quota.invalid"), "error");
      return;
    }
    setBusy(true);
    try {
      const plan = await api.PlanGraveyardMaxSize!(candidate);
      if (!plan.changes.length) {
        toast(t("set.already"));
        return;
      }
      const preview = plan.quotaPreview ?? (api.PreviewGraveyardQuotaEviction ? await api.PreviewGraveyardQuotaEviction(candidate) : null);
      if (preview && preview.maxBytes > 0 && preview.beforeBytes > preview.maxBytes) {
        const failed = preview.failedCount ?? 0;
        const ok = await confirm({
          title: t("quota.lowerTitle"),
          body: (
            <>
              <p>
                {preview.purgedCount > 0
                  ? t("quota.lowerBody", bytes(preview.beforeBytes), bytes(preview.maxBytes), preview.purgedCount, bytes(preview.freedBytes), bytes(preview.afterBytes))
                  : t("quota.lowerBlockedBody", bytes(preview.beforeBytes), bytes(preview.maxBytes), failed)}
              </p>
              {preview.purgedCount > 0 && failed > 0 ? <p>{t("quota.evictFailed", failed)}</p> : null}
              {preview.items?.length ? (
                <ul>{preview.items.map((item) => <li key={item.id}>{item.path} ({bytes(item.size)})</li>)}</ul>
              ) : null}
            </>
          ),
          ok: t("quota.lowerOk"),
          danger: true,
        });
        if (!ok) return;
      }
      const receipt = await api.ApplyPlan(plan.id);
      const ev = receipt.quotaEviction;
      const failed = ev?.failedCount ?? 0;
      if (receipt.error) {
        if (ev && ev.purgedCount > 0) {
          toast(t("quota.savedEvictedError", bytes(ev.maxBytes), ev.purgedCount, bytes(ev.freedBytes), receipt.error), "error");
        } else {
          toast(t("quota.savedError", `${parsed} ${unit}`, receipt.error), "error");
        }
      } else if (ev && ev.purgedCount > 0 && failed > 0) {
        toast(t("quota.savedEvictedPartial", bytes(ev.maxBytes), ev.purgedCount, bytes(ev.freedBytes), bytes(ev.afterBytes), failed), "error");
      } else if (ev && ev.purgedCount > 0) {
        toast(t("quota.savedEvicted", bytes(ev.maxBytes), ev.purgedCount, bytes(ev.freedBytes), bytes(ev.afterBytes)));
      } else if (failed > 0) {
        toast(t("quota.savedBlocked", `${parsed} ${unit}`, failed), "error");
      } else {
        toast(t("quota.saved", `${parsed} ${unit}`));
      }
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      bump();
      setBusy(false);
    }
  }

  return (
    <>
      <div className="section-title">{t("quota.title")}</div>
      <section
        id="settings-section-quota"
        className={`card quota-card${highlighted ? " settings-highlight" : ""}`}
        aria-label={t("quota.title")}
      >
        <div className="quota-head">
          <span className="setting-icon"><HardDrive aria-hidden /></span>
          <div className="quota-head-info">
            <div className="quota-head-title">
              <span>{t("quota.title")}</span>
              <span className={`tag${currentMax > 0 ? " ok" : ""}`}>{currentMax > 0 ? bytes(currentMax) : t("quota.unlimited")}</span>
            </div>
            <div className="quota-usage-row">
              <span>{t("quota.usage", bytes(s.graveBytes ?? 0), s.graveCount ?? 0)}</span>
            </div>
            {currentMax > 0 ? <GraveQuotaBar used={s.graveBytes ?? 0} max={currentMax} /> : null}
          </div>
          <Switch on={enabled} label={t("quota.limitToggle")} onToggle={toggleEnabled} />
        </div>
        {enabled ? (
          <div className="quota-controls">
            <div className="quota-presets" role="group" aria-label={t("quota.presets")}>
              <span className="hint">{t("quota.presets")}</span>
              {quotaPresets.map(([key, n, u, label]) => (
                <button key={key} type="button" className="quota-preset" aria-pressed={amount === n && unit === u}
                  onClick={() => { setAmount(n); setUnit(u); }}>
                  {label}
                </button>
              ))}
            </div>
            <div className="quota-custom">
              <span className="hint">{t("quota.custom")}</span>
              <input className="input" type="number" min={1} step="any" style={{ width: 96 }} aria-label={t("quota.custom")} value={amount} onChange={(e) => setAmount(e.target.value)} />
              <select className="select" aria-label={t("set.unitLabel")} value={unit} onChange={(e) => setUnit(e.target.value as "MB" | "GB")}>
                <option value="MB">MB</option>
                <option value="GB">GB</option>
              </select>
              <Button kind="primary" disabled={busy || !valid || !dirty} onClick={saveLimit}>{t("quota.save")}</Button>
            </div>
            <p className="quota-note">{t("quota.planAHint")}</p>
          </div>
        ) : (
          <p className="quota-note">{t("quota.desc")}</p>
        )}
      </section>
    </>
  );
}

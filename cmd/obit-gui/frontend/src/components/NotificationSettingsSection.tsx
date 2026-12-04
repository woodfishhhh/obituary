import { Bell, CalendarClock, HardDrive, ShieldAlert } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";
import { errorText, useApi } from "../api";
import { t } from "../i18n";
import type { NotificationSettings } from "../types";
import { Button, useToast } from "../ui";

const MAX_MILESTONE_MB = 1048576;

const DEFAULT_NOTIFICATIONS: NotificationSettings = {
  enabled: true,
  upcomingDigest: true,
  attentionAlerts: true,
  spaceMilestones: true,
  spaceMilestoneMb: 500,
};

interface Props {
  notifications?: NotificationSettings;
  onSaved: () => void;
}

export default function NotificationSettingsSection({ notifications, onSaved }: Props) {
  const api = useApi();
  const toast = useToast();
  const current = notifications ?? DEFAULT_NOTIFICATIONS;
  const [state, setState] = useState<NotificationSettings>(current);
  const [mbText, setMbText] = useState(String(current.spaceMilestoneMb));
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    const next = notifications ?? DEFAULT_NOTIFICATIONS;
    setState(next);
    setMbText(String(next.spaceMilestoneMb));
  }, [notifications]);

  if (!api.UpdateNotifications) return null;

  async function save(next: NotificationSettings) {
    if (saving || !api.UpdateNotifications) return;
    setSaving(true);
    try {
      const saved = await api.UpdateNotifications(next);
      setState(saved);
      setMbText(String(saved.spaceMilestoneMb));
      toast(t("notif.saved"));
      onSaved();
    } catch (error) {
      setState(current);
      toast(errorText(error), "error");
    } finally {
      setSaving(false);
    }
  }

  async function saveThreshold() {
    const parsed = Math.floor(Number(mbText));
    if (!Number.isFinite(parsed) || parsed < 1 || parsed > MAX_MILESTONE_MB || String(parsed) !== mbText.trim()) {
      toast(t("notif.invalidThreshold"), "error");
      return;
    }
    await save({ ...state, spaceMilestoneMb: parsed });
  }

  const subStyle = state.enabled ? undefined : { opacity: 0.55 };

  return (
    <>
      <div className="section-title">{t("notif.title")}</div>
      <p className="hint section-deck">{t("notif.deck")}</p>
      <div className="card">
        <Row icon={Bell} label={t("notif.enabled")} desc={t("notif.enabledDesc")}>
          <button
            type="button"
            role="switch"
            className="switch"
            aria-checked={state.enabled}
            aria-label={t("notif.enabled")}
            disabled={saving}
            onClick={() => void save({ ...state, enabled: !state.enabled })}
          />
        </Row>
        <div style={subStyle}>
          <Row icon={CalendarClock} label={t("notif.upcoming")} desc={t("notif.upcomingDesc")}>
            <button
              type="button"
              role="switch"
              className="switch"
              aria-checked={state.upcomingDigest}
              aria-label={t("notif.upcoming")}
              disabled={saving || !state.enabled}
              onClick={() => void save({ ...state, upcomingDigest: !state.upcomingDigest })}
            />
          </Row>
          <Row icon={ShieldAlert} label={t("notif.attention")} desc={t("notif.attentionDesc")}>
            <button
              type="button"
              role="switch"
              className="switch"
              aria-checked={state.attentionAlerts}
              aria-label={t("notif.attention")}
              disabled={saving || !state.enabled}
              onClick={() => void save({ ...state, attentionAlerts: !state.attentionAlerts })}
            />
          </Row>
          <Row
            icon={HardDrive}
            label={t("notif.milestones")}
            desc={
              <>
                <div>{t("notif.milestonesDesc")}</div>
                {state.spaceMilestones ? (
                  <div className="toolbar" style={{ marginTop: 8, marginBottom: 0 }}>
                    <span className="hint">{t("notif.threshold")}</span>
                    <input
                      className="input"
                      type="number"
                      min={1}
                      max={MAX_MILESTONE_MB}
                      style={{ width: 96 }}
                      aria-label={t("notif.threshold")}
                      disabled={saving || !state.enabled}
                      value={mbText}
                      onChange={(e) => setMbText(e.target.value)}
                    />
                    <span className="hint">{t("notif.thresholdUnit")}</span>
                    {mbText.trim() !== String(state.spaceMilestoneMb) ? (
                      <Button kind="primary" disabled={saving || !state.enabled} onClick={() => void saveThreshold()}>
                        {t("notif.saveThreshold")}
                      </Button>
                    ) : null}
                  </div>
                ) : null}
              </>
            }
          >
            <button
              type="button"
              role="switch"
              className="switch"
              aria-checked={state.spaceMilestones}
              aria-label={t("notif.milestones")}
              disabled={saving || !state.enabled}
              onClick={() => void save({ ...state, spaceMilestones: !state.spaceMilestones })}
            />
          </Row>
        </div>
      </div>
    </>
  );
}

function Row({ icon: Icon, label, desc, children }: { icon: typeof Bell; label: string; desc: ReactNode; children: ReactNode }) {
  return (
    <div className="setting">
      <span className="setting-icon"><Icon aria-hidden /></span>
      <span className="setting-label">{label}</span>
      <div className="setting-desc">{desc}</div>
      {children}
    </div>
  );
}

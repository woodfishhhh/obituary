import { Camera, Check, Download, FolderInput, FolderOpen, Monitor, Pencil, Plus, ShieldCheck, Trash2, X } from "lucide-react";
import { useState } from "react";
import { errorText, useApi } from "../api";
import { lifespanText, when } from "../format";
import { useRefresh } from "../hooks";
import { t } from "../i18n";
import type { Settings as SettingsData, WatchPolicy } from "../types";
import { Button, useConfirm, useNavigate, useToast } from "../ui";
import WatchFilterEditor, {
  draftToWatchFilters,
  emptyWatchFilterDraft,
  hasAnyWatchFilter,
  isWatchFilterWidening,
  policyToFilterDraft,
  policyToFilters,
  WatchFilterBadges,
  watchFiltersEqual,
  type WatchFilterDraft,
} from "./WatchFilterEditor";
import "./FolderPolicySection.css";
import SuggestedFoldersCard from "./SuggestedFoldersCard";

const watchActive = (p: WatchPolicy) => p.consent === undefined || (p.consent === "approved" && (p.approvedRev ?? 0) === (p.rev ?? 0));
const ages = (): [string, string][] => [["first-seen", t("set.age.firstSeen")], ["modified", t("set.age.modified")]];

function normPath(p?: string) {
  return (p ?? "").trim().replace(/[\\/]+$/, "").toLowerCase();
}

function sameDir(a?: string, b?: string) {
  const na = normPath(a);
  const nb = normPath(b);
  return Boolean(na && nb && na === nb);
}

function matchesPolicyDir(p: WatchPolicy, target?: string) {
  if (!target) return false;
  if (sameDir(p.path, target)) return true;
  return Boolean(p.aliases?.some((alias) => sameDir(alias, target)));
}

function parseLifespan(raw: string): { count: string; unit: "h" | "d" | "w" } {
  const m = /^\s*(\d+)\s*([hdw])\s*$/i.exec(raw);
  if (m) {
    const unit = m[2].toLowerCase() as "h" | "d" | "w";
    return { count: m[1], unit };
  }
  return { count: "14", unit: "d" };
}

interface PresetDef {
  key: "downloads" | "desktop" | "screenshots";
  icon: typeof Download;
  title: string;
  desc: string;
  path?: string;
  defaultLifespan: string;
}

export default function FolderPolicySection({ s, policies }: { s: SettingsData; policies: WatchPolicy[] }) {
  const api = useApi();
  const { bump } = useRefresh();
  const confirm = useConfirm();
  const navigate = useNavigate();
  const toast = useToast();

  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editCount, setEditCount] = useState("14");
  const [editUnit, setEditUnit] = useState<"h" | "d" | "w">("d");
  const [editAge, setEditAge] = useState("first-seen");
  const [editFilters, setEditFilters] = useState<WatchFilterDraft>(emptyWatchFilterDraft);
  const [savingId, setSavingId] = useState<number | null>(null);

  const presets: PresetDef[] = [
    {
      key: "downloads",
      icon: Download,
      title: t("set.preset.downloads"),
      desc: t("set.preset.downloadsDesc"),
      path: s.downloads,
      defaultLifespan: "30d",
    },
    {
      key: "desktop",
      icon: Monitor,
      title: t("set.preset.desktop"),
      desc: t("set.preset.desktopDesc"),
      path: s.desktop,
      defaultLifespan: "14d",
    },
    {
      key: "screenshots",
      icon: Camera,
      title: t("set.preset.screenshots"),
      desc: t("set.preset.screenshotsDesc"),
      path: s.screenshots,
      defaultLifespan: "30d",
    },
  ];

  function beginEdit(p: WatchPolicy) {
    const parsed = parseLifespan(p.lifespan);
    setEditingId(p.id);
    setEditCount(parsed.count);
    setEditUnit(parsed.unit);
    setEditAge(p.age === "modified" ? "modified" : "first-seen");
    setEditFilters(policyToFilterDraft(p));
  }

  async function enablePreset(preset: PresetDef) {
    if (!preset.path || busyKey) return;
    setBusyKey(preset.key);
    try {
      const fn = api.SetWatchApproved ?? api.SetWatch;
      const reply = await fn.call(api, preset.path, preset.defaultLifespan, "first-seen");
      if (reply.error) {
        toast(reply.error, "error");
        return;
      }
      toast(t("set.preset.enabledToast", preset.title, lifespanText(preset.defaultLifespan)));
      bump();
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      setBusyKey(null);
    }
  }

  async function saveEdit(p: WatchPolicy) {
    const n = Math.max(1, Math.floor(Number(editCount) || 0));
    const lifespan = `${n}${editUnit}`;
    const parsed = draftToWatchFilters(editFilters);
    if (parsed.invalidExt) {
      toast(t("filter.invalidExt", parsed.invalidExt), "error");
      return;
    }
    if (parsed.invalidSizeRange || !parsed.filters) {
      toast(t("filter.invalidSizeRange"), "error");
      return;
    }
    const oldFilters = policyToFilters(p);
    const nextFilters = parsed.filters;
    const filtersChanged = !watchFiltersEqual(oldFilters, nextFilters);
    const timingChanged = p.lifespan !== lifespan || p.age !== editAge;
    const widening = filtersChanged && isWatchFilterWidening(oldFilters, nextFilters);
    let widenConfirmed = false;
    if (widening && watchActive(p)) {
      const ok = await confirm({
        title: t("filter.widenTitle"),
        body: <p>{t("filter.widenBody")}</p>,
        ok: t("filter.widenConfirm"),
      });
      if (!ok) return;
      widenConfirmed = true;
    }
    setSavingId(p.id);
    let committedStep = false;
    try {
      if (filtersChanged && api.UpdateWatchWithFilters) {
        const reply = await api.UpdateWatchWithFilters(p.id, lifespan, editAge, nextFilters, widenConfirmed);
        if (reply.error) {
          toast(reply.error, "error");
          return;
        }
      } else if (filtersChanged && !widening && api.UpdateWatchFilters) {
        const fReply = await api.UpdateWatchFilters(p.id, nextFilters, widenConfirmed);
        if (fReply.error) {
          toast(fReply.error, "error");
          return;
        }
        committedStep = true;
        if (timingChanged) {
          const reply = api.UpdateWatch
            ? await api.UpdateWatch(p.id, lifespan, editAge)
            : await api.SetWatch(p.path, lifespan, editAge);
          if (reply.error) {
            toast(reply.error, "error");
            bump();
            return;
          }
        }
      } else {
        if (timingChanged || !filtersChanged) {
          const reply = api.UpdateWatch
            ? await api.UpdateWatch(p.id, lifespan, editAge)
            : await api.SetWatch(p.path, lifespan, editAge);
          if (reply.error) {
            toast(reply.error, "error");
            return;
          }
          committedStep = true;
        }
        if (filtersChanged && api.UpdateWatchFilters) {
          const fReply = await api.UpdateWatchFilters(p.id, nextFilters, widenConfirmed);
          if (fReply.error) {
            toast(fReply.error, "error");
            if (committedStep) bump();
            return;
          }
        }
      }
      toast(timingChanged ? t("set.watchUpdated", lifespanText(lifespan)) : t("filter.savedToast"));
      setEditingId(null);
      bump();
    } catch (error) {
      if (committedStep) bump();
      toast(errorText(error), "error");
    } finally {
      setSavingId(null);
    }
  }

  return (
    <>
      <div className="section-title">{t("set.watches")}</div>
      <p className="hint section-deck">{t("set.watchesDeck")}</p>

      <div className="fp-presets-label">{t("set.preset.title")}</div>
      <div className="fp-presets">
        {presets.map((preset) => {
          const Icon = preset.icon;
          const existing = preset.path ? policies.find((p) => matchesPolicyDir(p, preset.path)) : undefined;
          const active = existing ? watchActive(existing) : false;
          const missing = !preset.path;
          return (
            <div key={preset.key} className={`fp-preset${existing ? " active" : ""}${missing ? " missing" : ""}`}>
              <div className="fp-preset-head">
                <span className="fp-preset-icon"><Icon aria-hidden /></span>
                <div className="fp-preset-title">
                  <b>{preset.title}</b>
                  {existing ? (
                    active ? (
                      <span className="tag ok">{t("set.preset.enabled", lifespanText(existing.lifespan))}</span>
                    ) : (
                      <button
                        type="button"
                        className="tag warn tag-action"
                        title={t("set.watchPendingGo")}
                        onClick={() => navigate?.("decisions")}
                      >
                        {t("set.preset.pending", lifespanText(existing.lifespan))}
                      </button>
                    )
                  ) : missing ? (
                    <span className="tag">{t("set.preset.missing")}</span>
                  ) : null}
                </div>
              </div>
              <div>
                <p className="fp-preset-desc">{preset.desc}</p>
                {preset.path ? <span className="fp-preset-path" title={preset.path}>{preset.path}</span> : null}
              </div>
              <div className="fp-preset-foot">
                {existing ? (
                  <Button kind="ghost" icon={Pencil} onClick={() => beginEdit(existing)}>{t("set.watchEdit")}</Button>
                ) : (
                  <Button
                    kind="primary"
                    disabled={missing || busyKey !== null}
                    onClick={() => enablePreset(preset)}
                  >
                    {t("set.preset.enable", lifespanText(preset.defaultLifespan))}
                  </Button>
                )}
              </div>
            </div>
          );
        })}
      </div>

      <div className="card list">
        {policies.length === 0 ? (
          <div className="row watch-none"><FolderInput aria-hidden /><span className="hint">{t("set.noWatchesText")}</span></div>
        ) : policies.map((p) => {
          const isEditing = editingId === p.id;
          const isDesktop = matchesPolicyDir(p, s.desktop);
          const editN = Math.max(1, Math.floor(Number(editCount) || 0));
          return (
            <div key={p.id} className="fp-policy-item">
              <div className="fp-policy-row">
                <div className="fp-policy-path">
                  <span className="name-sub" title={p.path}>{p.path}</span>
                  {isDesktop ? (
                    <span className="tag ok"><ShieldCheck style={{ width: 12, height: 12, marginRight: 3 }} aria-hidden />{t("set.watchDesktopNote")}</span>
                  ) : null}
                  <WatchFilterBadges p={p} />
                </div>
                <span className="tag">{lifespanText(p.lifespan)}</span>
                {watchActive(p) ? (
                  <span className="tag ok">{t("set.watchOn")}</span>
                ) : (
                  <button
                    type="button"
                    className="tag warn tag-action"
                    title={t("set.watchPendingGo")}
                    onClick={() => navigate?.("decisions")}
                  >
                    {t("set.watchPending")}
                  </button>
                )}
                <span className="hint">{ages().find(([v]) => v === p.age)?.[1] ?? p.age}</span>
                <span className="when">{when(p.createdAt)}</span>
                <span className="fp-policy-acts">
                  <Button
                    kind="ghost"
                    icon={Pencil}
                    aria-label={t("set.watchEdit")}
                    onClick={() => (isEditing ? setEditingId(null) : beginEdit(p))}
                  />
                  <Button
                    kind="ghost"
                    icon={Trash2}
                    aria-label={t("set.removeWatch")}
                    onClick={async () => {
                      if (!await confirm({ title: t("set.askRemoveWatch"), body: <><p>{t("set.removeWatchBody")}</p><ul><li>{p.path}</li></ul></>, ok: t("set.remove"), danger: true })) return;
                      await api.RemoveWatch(p.path);
                      if (isEditing) setEditingId(null);
                      bump();
                    }}
                  />
                </span>
              </div>
              {isEditing ? (
                <div className="fp-edit-panel">
                  <div className="fp-quick-chips" role="group" aria-label={t("col.lifespan")}>
                    {(["7", "14", "30"] as const).map((d) => (
                      <button
                        key={d}
                        type="button"
                        className="fp-chip"
                        aria-pressed={editUnit === "d" && editCount === d}
                        onClick={() => { setEditCount(d); setEditUnit("d"); }}
                      >
                        {lifespanText(`${d}d`)}
                      </button>
                    ))}
                  </div>
                  <input
                    className="input"
                    type="number"
                    min={1}
                    max={999}
                    style={{ width: 64 }}
                    aria-label={t("col.lifespan")}
                    value={editCount}
                    onChange={(e) => setEditCount(e.target.value)}
                  />
                  <select
                    className="select"
                    aria-label={t("set.unitLabel")}
                    value={editUnit}
                    onChange={(e) => setEditUnit(e.target.value as "h" | "d" | "w")}
                  >
                    <option value="h">{t("unit.hour", editN)}</option>
                    <option value="d">{t("unit.day", editN)}</option>
                    <option value="w">{t("unit.week", editN)}</option>
                  </select>
                  <select
                    className="select"
                    aria-label={t("set.ageLabel")}
                    value={editAge}
                    onChange={(e) => setEditAge(e.target.value)}
                  >
                    {ages().map(([v, label]) => <option key={v} value={v}>{label}</option>)}
                  </select>
                  <span className="grow" />
                  <Button kind="ghost" icon={X} disabled={savingId === p.id} onClick={() => setEditingId(null)}>
                    {t("set.watchCancelEdit")}
                  </Button>
                  <Button kind="primary" icon={Check} disabled={savingId === p.id} onClick={() => saveEdit(p)}>
                    {t("set.save")}
                  </Button>
                  {api.UpdateWatchFilters ? (
                    <WatchFilterEditor
                      draft={editFilters}
                      onChange={setEditFilters}
                      defaultOpen={hasAnyWatchFilter(p)}
                      policyPath={p.path}
                    />
                  ) : null}
                </div>
              ) : null}
            </div>
          );
        })}
      </div>

      <AddWatchForm downloads={s.downloads} desktop={s.desktop} screenshots={s.screenshots} />
      <SuggestedFoldersCard policies={policies} />
    </>
  );
}

function AddWatchForm({ downloads, desktop, screenshots }: { downloads?: string; desktop?: string; screenshots?: string }) {
  const api = useApi();
  const { bump } = useRefresh();
  const toast = useToast();
  const [path, setPath] = useState("");
  const [count, setCount] = useState("2");
  const [unit, setUnit] = useState<"h" | "d" | "w">("w");
  const [age, setAge] = useState("first-seen");
  const n = Math.max(1, Math.floor(Number(count) || 0));
  const lifespan = `${n}${unit}`;

  async function pick() {
    try {
      const chosen = await api.PickFolder!();
      if (chosen) setPath(chosen);
    } catch (error) {
      toast(errorText(error), "error");
    }
  }

  return (
    <div className="card watch-add">
      <div className="toolbar" style={{ margin: 0 }}>
        <input className="input grow" placeholder={t("set.watchPath")} aria-label={t("set.watchPathLabel")} value={path} onChange={(e) => setPath(e.target.value)} />
        {api.PickFolder ? <Button icon={FolderOpen} onClick={pick}>{t("set.pickFolder")}</Button> : null}
        {downloads ? <Button kind="ghost" onClick={() => setPath(downloads)}>{t("set.useDownloads")}</Button> : null}
        {desktop ? <Button kind="ghost" onClick={() => setPath(desktop)}>{t("set.preset.desktop")}</Button> : null}
        {screenshots ? <Button kind="ghost" onClick={() => setPath(screenshots)}>{t("set.preset.screenshots")}</Button> : null}
      </div>
      <div className="toolbar watch-rule">
        <span>{t("set.watchEach")}</span>
        <input className="input" type="number" min={1} max={999} style={{ width: 64 }} aria-label={t("col.lifespan")} value={count} onChange={(e) => setCount(e.target.value)} />
        <select className="select" aria-label={t("set.unitLabel")} value={unit} onChange={(e) => setUnit(e.target.value as "h" | "d" | "w")}>
          <option value="h">{t("unit.hour", n)}</option>
          <option value="d">{t("unit.day", n)}</option>
          <option value="w">{t("unit.week", n)}</option>
        </select>
        <span>{t("set.watchAfter")}</span>
        <select className="select" aria-label={t("set.ageLabel")} value={age} onChange={(e) => setAge(e.target.value)}>
          {ages().map(([v, label]) => <option key={v} value={v}>{label}</option>)}
        </select>
        <span className="grow" />
        <Button kind="primary" icon={Plus} onClick={async () => {
          if (!path.trim()) { toast(t("set.needPath"), "error"); return; }
          const fn = age === "first-seen" && api.SetWatchApproved ? api.SetWatchApproved : api.SetWatch;
          const reply = await fn.call(api, path.trim(), lifespan, age);
          if (reply.error) { toast(reply.error, "error"); return; }
          toast(reply.policy?.consent === "approved" ? t("set.watchAddedActive") : t("set.watchAdded"));
          setPath("");
          bump();
        }}>{t("set.addWatch")}</Button>
      </div>
      <p className="hint watch-preview">{path.trim() ? t("set.watchPreview", path.trim(), lifespanText(lifespan), age === "modified") : t("set.watchHint")}</p>
    </div>
  );
}

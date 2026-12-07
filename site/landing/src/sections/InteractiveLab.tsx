import { useState } from "react";
import {
  ArchiveRestoreIcon,
  CheckCircle2Icon,
  ClockIcon,
  DownloadIcon,
  HardDriveIcon,
  InboxIcon,
  RadarIcon,
  RotateCcwIcon,
  ShieldAlertIcon,
  SparklesIcon,
} from "lucide-react";
import { BorderBeam } from "@/components/ui/border-beam";
import { isMirror } from "@/config";
import type { Copy } from "@/copy";
import { getLabCopy, type LabCopy } from "@/copy/lab";
import { brand } from "@/lib/brand";
import {
  RADAR_BUBBLES,
  advanceLabStep,
  estimateSpaceSavings,
  sumRadarSelection,
  type EstimatorInput,
  type LabStep,
  type RadarCategoryId,
  type ScenarioId,
} from "@/lib/lab-state";
import { useOs } from "@/lib/os";
import { resolveDownload, useRelease } from "@/lib/release";
import { cn } from "@/lib/utils";

type LabTab = "challenge" | "radar" | "capsule" | "estimator";

const focusRing = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-cobalt";

function ChallengePanel({ t }: { t: LabCopy["challenge"] }) {
  const [scenario, setScenario] = useState<ScenarioId>("desktop");
  const [step, setStep] = useState<LabStep>(0);
  const sc = t.scenarios[scenario];

  const switchScenario = (next: ScenarioId) => {
    setScenario(next);
    setStep(0);
  };

  const statusText =
    step === 0 ? t.statusIdle : step === 1 ? t.statusGuarded : step === 2 ? t.statusBuried : t.statusRestored;

  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,7fr)_minmax(0,5fr)] lg:items-center">
      <div className="flex flex-col gap-4 rounded-2xl border border-line bg-paper p-5 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div role="radiogroup" aria-label={t.scenarioLabel} className="inline-flex rounded-full border border-line bg-paper-2 p-0.5">
            {(["desktop", "agent"] as ScenarioId[]).map((id) => (
              <button
                key={id}
                type="button"
                role="radio"
                aria-checked={scenario === id}
                onClick={() => switchScenario(id)}
                className={cn(
                  "min-h-8 rounded-full px-3.5 text-xs font-medium transition-colors",
                  focusRing,
                  scenario === id ? "bg-cobalt text-white shadow-xs" : "text-ink-2 hover:text-ink",
                )}
              >
                {t.scenarios[id].label}
              </button>
            ))}
          </div>
          <span
            className={cn(
              "inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-semibold tabular-nums",
              step === 3 ? "bg-ok/12 text-ok" : "bg-soft text-cobalt",
            )}
          >
            {step === 3 ? <CheckCircle2Icon className="size-3.5" aria-hidden="true" /> : null}
            {step === 3 ? t.cleared : t.progress(step)}
          </span>
        </div>

        <div className="h-2 overflow-hidden rounded-full bg-paper-3">
          <div
            className={cn("h-full rounded-full transition-all duration-300", step === 3 ? "bg-ok" : "bg-cobalt")}
            style={{ width: `${(step / 3) * 100}%` }}
          />
        </div>

        <div className="rounded-xl border border-line bg-paper-2 p-4 font-mono text-xs text-ink">
          <div className="flex items-center justify-between gap-2 text-[11px] text-muted">
            <span>{sc.targetFile}</span>
            <span className={cn("font-sans font-semibold", step === 3 ? "text-ok" : step === 2 ? "text-on-gold" : "text-cobalt")}>
              {statusText}
            </span>
          </div>
          <div className="mt-2 rounded-lg bg-paper px-3 py-2 text-ink">{sc.triggerCmd}</div>
          {step >= 1 ? (
            <p className="mt-2.5 flex items-start gap-2 font-sans text-xs leading-relaxed text-cobalt">
              <ShieldAlertIcon className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
              <span>{sc.guardMsg}</span>
            </p>
          ) : null}
          {step >= 2 ? (
            <p className="mt-2 flex items-start gap-2 font-sans text-xs leading-relaxed text-on-gold">
              <ClockIcon className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
              <span>{sc.graveMsg}</span>
            </p>
          ) : null}
          {step >= 3 ? (
            <p className="mt-2 flex items-start gap-2 font-sans text-xs leading-relaxed text-ok">
              <ArchiveRestoreIcon className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
              <span>{sc.restoredMsg}</span>
            </p>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          {step !== 3 ? (
            <button
              type="button"
              onClick={() => setStep((s) => advanceLabStep(s))}
              className={cn(
                "inline-flex min-h-10 items-center gap-2 rounded-full bg-cobalt px-5 text-sm font-medium text-white shadow-xs transition-colors hover:bg-cobalt-deep",
                focusRing,
              )}
            >
              {t.actions[step]}
            </button>
          ) : (
            <button
              type="button"
              onClick={() => setStep(0)}
              className={cn(
                "inline-flex min-h-10 items-center gap-2 rounded-full border border-line-2 bg-paper-2 px-4 text-sm font-medium text-ink transition-colors hover:bg-paper-3",
                focusRing,
              )}
            >
              <RotateCcwIcon className="size-4" aria-hidden="true" />
              {t.replay}
            </button>
          )}
        </div>
      </div>

      <ol className="flex flex-col gap-3">
        {t.steps.map((label, idx) => {
          const done = step > idx;
          const active = step === idx;
          return (
            <li
              key={label}
              className={cn(
                "flex items-center gap-3 rounded-2xl border p-4 transition-colors",
                done
                  ? "border-ok/30 bg-ok/8 text-ink"
                  : active
                    ? "border-cobalt/40 bg-soft/70 text-ink shadow-xs"
                    : "border-line bg-paper text-ink-2",
              )}
            >
              <span
                aria-hidden="true"
                className={cn(
                  "grid size-7 shrink-0 place-items-center rounded-full text-xs font-semibold",
                  done ? "bg-ok text-white" : active ? "bg-cobalt text-white" : "border border-line bg-paper-2 text-muted",
                )}
              >
                {done ? "✓" : idx + 1}
              </span>
              <span className="text-sm font-semibold">{label}</span>
            </li>
          );
        })}
      </ol>
    </div>
  );
}

function RadarPanel({ t }: { t: LabCopy["radar"] }) {
  const [selected, setSelected] = useState<Set<RadarCategoryId>>(() => new Set(["apps", "installers", "archives"]));
  const [applied, setApplied] = useState(false);

  const toggle = (id: RadarCategoryId) => {
    setApplied(false);
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const sum = sumRadarSelection(selected);

  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,6fr)_minmax(0,6fr)] lg:items-center">
      <div className="rounded-2xl border border-line bg-paper p-4 shadow-xs">
        <svg viewBox="0 0 360 256" role="img" aria-label={t.title} className="h-auto w-full select-none">
          <defs>
            <radialGradient id="radar-bg" cx="50%" cy="50%" r="55%">
              <stop offset="0%" stopColor="var(--color-soft)" stopOpacity="0.9" />
              <stop offset="100%" stopColor="var(--color-paper-2)" stopOpacity="0.2" />
            </radialGradient>
          </defs>
          <rect x="0" y="0" width="360" height="256" rx="16" fill="url(#radar-bg)" />
          <circle cx="180" cy="128" r="108" fill="none" stroke="var(--color-line)" strokeDasharray="4 4" />
          <circle cx="180" cy="128" r="64" fill="none" stroke="var(--color-line)" strokeDasharray="4 4" />
          {RADAR_BUBBLES.map((b) => {
            const on = selected.has(b.id);
            return (
              <g
                key={b.id}
                role="button"
                tabIndex={0}
                aria-pressed={on}
                aria-label={`${t.categories[b.id].label} ${b.gb} GB`}
                onClick={() => toggle(b.id)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    toggle(b.id);
                  }
                }}
                className={cn("group cursor-pointer", focusRing)}
              >
                <circle
                  cx={b.cx}
                  cy={b.cy}
                  r={b.r + 4}
                  fill="none"
                  stroke="var(--color-cobalt)"
                  strokeWidth={2.5}
                  className="pointer-events-none opacity-0 transition-opacity group-focus-visible:opacity-100"
                />
                <circle
                  cx={b.cx}
                  cy={b.cy}
                  r={b.r}
                  fill={on ? "var(--color-cobalt)" : "var(--color-paper)"}
                  fillOpacity={on ? 0.9 : 0.95}
                  stroke={on ? "var(--color-gold)" : "var(--color-line-2)"}
                  strokeWidth={on ? 2.5 : 1.5}
                />
                <text x={b.cx} y={b.cy - 4} textAnchor="middle" fill={on ? "#ffffff" : "var(--color-ink)"} fontSize="13" fontWeight="700">
                  {b.gb.toFixed(1)} GB
                </text>
                <text x={b.cx} y={b.cy + 13} textAnchor="middle" fill={on ? "#e6efff" : "var(--color-ink-2)"} fontSize="9.5" fontWeight="500">
                  {t.categories[b.id].shortLabel}
                </text>
              </g>
            );
          })}
        </svg>
        <p className="mt-2.5 flex items-center gap-2 text-xs font-medium text-cobalt">
          <RadarIcon className="size-3.5 shrink-0" aria-hidden="true" />
          <span>{t.readonlyNote}</span>
        </p>
      </div>

      <div className="flex flex-col gap-3">
        <div>
          <h3 className="text-lg font-semibold text-ink">{t.title}</h3>
          <p className="mt-1 text-sm text-ink-2">{t.subtitle}</p>
        </div>
        <ul className="grid gap-2">
          {RADAR_BUBBLES.map((b) => {
            const on = selected.has(b.id);
            const cat = t.categories[b.id];
            return (
              <li key={b.id}>
                <button
                  type="button"
                  aria-pressed={on}
                  onClick={() => toggle(b.id)}
                  className={cn(
                    "flex w-full items-center justify-between gap-3 rounded-xl border px-3.5 py-2.5 text-left transition-colors",
                    focusRing,
                    on ? "border-cobalt/50 bg-soft/75 text-ink" : "border-line bg-paper text-ink-2 hover:border-glint",
                  )}
                >
                  <div className="min-w-0">
                    <div className="text-xs font-semibold text-ink">{cat.label}</div>
                    <div className="truncate text-[11px] text-muted">{cat.hint}</div>
                  </div>
                  <span className="shrink-0 font-mono text-xs font-semibold text-cobalt tabular-nums">{b.gb.toFixed(1)} GB</span>
                </button>
              </li>
            );
          })}
        </ul>
        <div className="flex flex-wrap items-center justify-between gap-2.5 rounded-xl border border-line bg-paper px-4 py-3">
          <span className="text-xs font-semibold text-ink tabular-nums">
            {applied ? t.applied7d(sum.gb) : t.selectedSummary(sum.gb, sum.files)}
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={sum.gb <= 0}
              onClick={() => setApplied(true)}
              className={cn(
                "min-h-9 rounded-full bg-cobalt px-4 text-xs font-medium text-white transition-colors hover:bg-cobalt-deep disabled:opacity-45",
                focusRing,
              )}
            >
              {t.apply7d}
            </button>
            <button
              type="button"
              onClick={() => {
                setSelected(new Set(["apps", "installers", "archives"]));
                setApplied(false);
              }}
              className={cn("min-h-9 rounded-full border border-line-2 bg-paper-2 px-3 text-xs text-ink-2 hover:text-ink", focusRing)}
            >
              {t.reset}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

function CapsulePanel({ t }: { t: LabCopy["capsule"] }) {
  const [ttlIdx, setTtlIdx] = useState(1);
  const [dropped, setDropped] = useState<string[]>([t.samples[0].name]);

  const drop = (name: string) => {
    setDropped((prev) => (prev.includes(name) ? prev : [name, ...prev]));
  };

  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,6fr)_minmax(0,6fr)] lg:items-center">
      <div className="flex flex-col gap-3">
        <div>
          <h3 className="text-lg font-semibold text-ink">{t.title}</h3>
          <p className="mt-1 text-sm text-ink-2">{t.subtitle}</p>
        </div>
        <div className="grid gap-2 sm:grid-cols-2">
          {t.samples.map((s) => {
            const inside = dropped.includes(s.name);
            return (
              <button
                key={s.name}
                type="button"
                onClick={() => drop(s.name)}
                className={cn(
                  "flex flex-col gap-1 rounded-xl border p-3 text-left transition-colors",
                  focusRing,
                  inside ? "border-ok/40 bg-ok/8 text-ink" : "border-line bg-paper text-ink hover:border-cobalt/50 hover:bg-soft/40",
                )}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate font-mono text-xs font-semibold">{s.name}</span>
                  <span className="shrink-0 rounded-full bg-paper-3 px-2 py-0.5 text-[10px] font-medium text-ink-2">{s.tag}</span>
                </div>
                <div className="flex items-center justify-between text-[11px] text-muted">
                  <span>{s.size}</span>
                  <span className={inside ? "font-semibold text-ok" : "text-cobalt"}>{inside ? `✓ ${t.ttls[ttlIdx]}` : t.dropAction}</span>
                </div>
              </button>
            );
          })}
        </div>
      </div>

      <div className="flex flex-col items-center gap-4 rounded-2xl border border-line bg-paper p-6 shadow-xs">
        <div className="flex items-center gap-2">
          <span className="text-xs font-medium text-muted">{t.ttlLabel}:</span>
          <div role="radiogroup" aria-label={t.ttlLabel} className="inline-flex rounded-full border border-line bg-paper-2 p-0.5">
            {t.ttls.map((label, idx) => (
              <button
                key={label}
                type="button"
                role="radio"
                aria-checked={ttlIdx === idx}
                onClick={() => setTtlIdx(idx)}
                className={cn(
                  "min-h-7 rounded-full px-3 text-xs font-medium transition-colors",
                  focusRing,
                  ttlIdx === idx ? "bg-cobalt text-white" : "text-ink-2 hover:text-ink",
                )}
              >
                {label}
              </button>
            ))}
          </div>
        </div>

        <div className="relative flex w-full max-w-sm flex-col items-center gap-2 rounded-full border-2 border-dashed border-cobalt/45 bg-soft/50 px-6 py-5 text-center shadow-glow-soft">
          <InboxIcon className="size-6 text-cobalt" aria-hidden="true" />
          <div className="text-sm font-semibold text-ink">{t.droppedCount(dropped.length)}</div>
          <div className="text-xs text-ink-2">{dropped.length === 0 ? t.dropHint : dropped.slice(0, 3).join(" · ")}</div>
        </div>

        <button
          type="button"
          onClick={() => setDropped([])}
          className={cn("min-h-8 rounded-full border border-line-2 bg-paper-2 px-3.5 text-xs text-ink-2 hover:text-ink", focusRing)}
        >
          {t.reset}
        </button>
      </div>
    </div>
  );
}

function EstimatorPanel({ t }: { t: LabCopy["estimator"] }) {
  const [input, setInput] = useState<EstimatorInput>({
    downloadsGbPerMonth: 6,
    chatAppsGbPerMonth: 8,
    capturesGbPerMonth: 4,
    devCacheGbPerMonth: 10,
  });
  const est = estimateSpaceSavings(input);

  const fields: { key: keyof EstimatorInput; label: string; max: number }[] = [
    { key: "downloadsGbPerMonth", label: t.sliders.downloads, max: 40 },
    { key: "chatAppsGbPerMonth", label: t.sliders.chat, max: 40 },
    { key: "capturesGbPerMonth", label: t.sliders.captures, max: 30 },
    { key: "devCacheGbPerMonth", label: t.sliders.dev, max: 60 },
  ];

  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,7fr)_minmax(0,5fr)] lg:items-center">
      <div className="flex flex-col gap-3.5 rounded-2xl border border-line bg-paper p-5 shadow-xs">
        <div>
          <h3 className="text-lg font-semibold text-ink">{t.title}</h3>
          <p className="mt-1 text-sm text-ink-2">{t.subtitle}</p>
        </div>
        {fields.map((f) => (
          <label key={f.key} className="flex flex-col gap-1.5">
            <div className="flex items-center justify-between text-xs font-medium text-ink">
              <span>{f.label}</span>
              <span className="font-mono font-semibold text-cobalt tabular-nums">
                {input[f.key]} {t.unitPerMonth}
              </span>
            </div>
            <input
              type="range"
              min={0}
              max={f.max}
              step={1}
              value={input[f.key]}
              onChange={(e) => setInput((prev) => ({ ...prev, [f.key]: Number(e.target.value) }))}
              className="h-2 w-full cursor-pointer accent-cobalt"
            />
          </label>
        ))}
      </div>

      <div className="flex flex-col gap-4 rounded-2xl border border-glint bg-paper p-6 shadow-glow-soft">
        <div className="flex items-center gap-2 text-xs font-semibold text-cobalt">
          <HardDriveIcon className="size-4" aria-hidden="true" />
          <span>{t.yearlyLabel}</span>
        </div>
        <div className="flex items-baseline gap-2">
          <span className="text-5xl font-semibold tracking-tight text-ink tabular-nums">{est.yearlyGb}</span>
          <span className="text-lg font-semibold text-cobalt">{t.unitPerYear}</span>
        </div>
        <p className="text-xs text-muted">{t.monthlyLabel(est.monthlyGb)}</p>
        <div className="flex h-3 overflow-hidden rounded-full bg-paper-3">
          {est.breakdown.map((b, i) => (
            <div
              key={b.key}
              style={{ width: `${b.pct}%` }}
              className={cn(
                "h-full transition-all duration-200",
                i === 0 ? "bg-cobalt" : i === 1 ? "bg-sky" : i === 2 ? "bg-gold" : "bg-ok",
              )}
            />
          ))}
        </div>
      </div>
    </div>
  );
}

export function InteractiveLab({ c }: { c: Copy }) {
  const t = getLabCopy(c.lang);
  const [tab, setTab] = useState<LabTab>("challenge");
  const [os] = useOs();
  const snap = useRelease();
  const dl = resolveDownload(snap, os);

  const tabs: { id: LabTab; label: string }[] = [
    { id: "challenge", label: t.tabs.challenge },
    { id: "radar", label: t.tabs.radar },
    { id: "capsule", label: t.tabs.capsule },
    { id: "estimator", label: t.tabs.estimator },
  ];

  return (
    <section id="sandbox" aria-labelledby="sandbox-head" className="relative border-t border-line bg-paper-2/60 py-20 md:py-28">
      <div className="mx-auto max-w-[1240px] px-6 md:px-10">
        <div className="mb-8 flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
          <div>
            <span className="inline-flex items-center gap-1.5 rounded-full border border-glint bg-soft px-3.5 py-1 text-xs font-semibold text-cobalt">
              <SparklesIcon className="size-3.5" aria-hidden="true" />
              {t.badge}
            </span>
            <h2 id="sandbox-head" className="mt-4 max-w-[20ch] text-[clamp(1.9rem,3.2vw,3rem)] leading-[1.08] font-semibold tracking-[-0.02em] text-ink">
              {t.head}
            </h2>
          </div>
          <p className="max-w-[48ch] text-base leading-relaxed text-ink-2">{t.lead}</p>
        </div>

        <div className="relative overflow-hidden rounded-3xl border border-line bg-paper-2 p-5 shadow-card md:p-7">
          <div role="tablist" aria-label={t.badge} className="mb-6 flex flex-wrap gap-2">
            {tabs.map((item) => (
              <button
                key={item.id}
                type="button"
                role="tab"
                aria-selected={tab === item.id}
                onClick={() => setTab(item.id)}
                className={cn(
                  "min-h-10 rounded-full px-4 text-sm font-medium transition-colors",
                  focusRing,
                  tab === item.id ? "bg-cobalt text-white shadow-xs" : "border border-line bg-paper text-ink-2 hover:text-ink",
                )}
              >
                {item.label}
              </button>
            ))}
          </div>

          {tab === "challenge" ? <ChallengePanel t={t.challenge} /> : null}
          {tab === "radar" ? <RadarPanel t={t.radar} /> : null}
          {tab === "capsule" ? <CapsulePanel t={t.capsule} /> : null}
          {tab === "estimator" ? <EstimatorPanel t={t.estimator} /> : null}

          <div className="mt-6 flex flex-wrap items-center justify-between gap-3 border-t border-line pt-5">
            <p className="text-sm font-medium text-ink-2">{t.cta.ready}</p>
            <div className="flex flex-wrap items-center gap-2.5">
              <a
                href={dl.primary.url}
                className={cn(
                  "inline-flex min-h-10 items-center gap-2 rounded-full bg-cobalt px-5 text-sm font-medium text-white shadow-xs transition-colors hover:bg-cobalt-deep",
                  focusRing,
                )}
              >
                <DownloadIcon className="size-4" aria-hidden="true" />
                {c.hero.primary[os]} · v{dl.version}
              </a>
              {isMirror ? (
                <span className="rounded-full bg-ok/12 px-3 py-1 text-xs font-semibold text-ok">{t.cta.mirrorTag}</span>
              ) : null}
              <a
                href="#install"
                className={cn(
                  "inline-flex min-h-10 items-center rounded-full border border-line-2 bg-paper px-4 text-sm font-medium text-ink-2 transition-colors hover:text-ink",
                  focusRing,
                )}
              >
                {t.cta.installLink}
              </a>
            </div>
          </div>

          <BorderBeam size={220} duration={10} colorFrom={brand.sky} colorTo={brand.gold} borderWidth={2} />
        </div>
      </div>
    </section>
  );
}

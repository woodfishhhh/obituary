import { useState } from "react";
import { ArchiveRestoreIcon, CheckIcon, ClockIcon, FolderClockIcon, MousePointerClickIcon, ShieldIcon } from "lucide-react";
import { Reveal } from "@/components/ui/reveal";
import type { Copy } from "@/copy";
import { cn } from "@/lib/utils";

function RightClickMock({ f }: { f: Copy["features"]["cards"]["rightClick"] }) {
  const [picked, setPicked] = useState(1);
  const choice = f.choices[picked];
  return (
    <div className="flex h-full flex-col justify-between gap-3">
      <div className="flex items-center justify-between gap-2 rounded-xl border border-line bg-paper px-3.5 py-2.5 shadow-xs">
        <div className="flex min-w-0 items-center gap-2.5">
          <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-soft text-cobalt">
            <ClockIcon className="size-4" aria-hidden="true" />
          </span>
          <div className="min-w-0">
            <div className="truncate font-mono text-xs font-medium text-ink">{f.sampleFile}</div>
            <div className="text-[11px] text-muted">{f.unchanged}</div>
          </div>
        </div>
        <span className="shrink-0 rounded-full bg-soft px-2.5 py-0.5 text-[11px] font-semibold text-cobalt">
          {choice.badge}
        </span>
      </div>

      <div className="rounded-2xl border border-line bg-paper p-2.5 shadow-node">
        <div className="flex items-center justify-between px-2 py-1 text-xs font-semibold text-ink">
          <span className="flex items-center gap-1.5">
            <MousePointerClickIcon className="size-3.5 text-cobalt" aria-hidden="true" />
            {f.menuTitle}
          </span>
          <span className="text-[11px] font-normal text-muted">{f.menuHint}</span>
        </div>
        <div role="radiogroup" aria-label={f.menuTitle} className="mt-1.5 grid grid-cols-3 gap-1.5">
          {f.choices.map((c, idx) => (
            <button
              key={c.label}
              type="button"
              role="radio"
              aria-checked={picked === idx}
              onClick={() => setPicked(idx)}
              className={cn(
                "min-h-9 rounded-xl border px-2 py-1.5 text-xs font-medium transition-colors",
                picked === idx
                  ? "border-cobalt bg-cobalt text-white shadow-xs"
                  : "border-line bg-paper-2 text-ink-2 hover:border-glint hover:text-ink",
              )}
            >
              {c.label}
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}

function FolderPolicyMock({ f }: { f: Copy["features"]["cards"]["folders"] }) {
  const [spared, setSpared] = useState(true);
  return (
    <div className="flex h-full flex-col justify-between gap-2.5">
      <div className="flex flex-col gap-1.5">
        {f.rules.map((r) => (
          <div key={r.name} className="flex items-center justify-between gap-2 rounded-xl border border-line bg-paper px-3 py-1.5 shadow-xs">
            <span className="flex min-w-0 items-center gap-2 text-xs font-semibold text-ink">
              <FolderClockIcon className="size-3.5 shrink-0 text-cobalt" aria-hidden="true" />
              <span className="truncate">{r.name}</span>
            </span>
            <span className="shrink-0 rounded-full bg-paper-3 px-2.5 py-0.5 text-[11px] font-medium text-ink-2">
              {r.ttl}
            </span>
          </div>
        ))}
      </div>

      <div className="flex items-center justify-between gap-2 rounded-xl border border-line bg-paper px-3.5 py-2.5 shadow-xs">
        <div className="min-w-0">
          <div className="truncate text-xs font-semibold text-ink">{f.importantFile}</div>
          <div className={cn("text-[11px]", spared ? "text-ok" : "text-muted")}>
            {spared ? f.sparedState : f.pendingState}
          </div>
        </div>
        <button
          type="button"
          aria-pressed={spared}
          onClick={() => setSpared((s) => !s)}
          className={cn(
            "inline-flex min-h-8 shrink-0 items-center gap-1 rounded-full border px-3 text-xs font-medium transition-colors",
            spared
              ? "border-ok/30 bg-ok/10 text-ok hover:bg-ok/15"
              : "border-line-2 bg-paper-2 text-ink-2 hover:border-cobalt/40 hover:text-ink",
          )}
        >
          <ShieldIcon className="size-3.5" aria-hidden="true" />
          {spared ? f.sparedBtn : f.spareBtn}
        </button>
      </div>

      <div className="flex items-center gap-2 rounded-xl border border-glint/80 bg-soft/70 px-3 py-2 text-[11px] font-medium text-cobalt">
        <CheckIcon className="size-3.5 shrink-0" aria-hidden="true" />
        <span>{f.confirmNotice}</span>
      </div>
    </div>
  );
}

function GraveyardMock({ f }: { f: Copy["features"]["cards"]["graveyard"] }) {
  const [restored, setRestored] = useState(false);
  return (
    <div className="flex h-full flex-col justify-between gap-3">
      <div className="rounded-2xl border border-line bg-paper p-3.5 shadow-xs">
        <div className="flex items-center justify-between gap-2">
          <span className="truncate font-mono text-xs font-semibold text-ink">{f.sampleFile}</span>
          <span
            className={cn(
              "shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-semibold",
              restored ? "bg-ok/10 text-ok" : "bg-cream/80 text-on-gold",
            )}
          >
            {restored ? f.restoredTag : f.buriedTag}
          </span>
        </div>
        <p className="mt-2 text-xs leading-relaxed text-ink-2">
          {restored ? f.restoredPath : f.buriedPath}
        </p>
        <div className="mt-3 flex items-center justify-between gap-2 border-t border-line pt-2.5">
          <span className="text-[11px] text-muted">{f.noOverwrite}</span>
          <button
            type="button"
            onClick={() => setRestored((r) => !r)}
            className={cn(
              "inline-flex min-h-8 shrink-0 items-center gap-1.5 rounded-full px-3 text-xs font-medium transition-colors",
              restored
                ? "border border-line-2 bg-paper-2 text-ink-2 hover:text-ink"
                : "bg-cobalt text-white hover:bg-cobalt-deep",
            )}
          >
            <ArchiveRestoreIcon className="size-3.5" aria-hidden="true" />
            {restored ? f.resetBtn : f.restoreBtn}
          </button>
        </div>
      </div>

      <div className="flex items-center justify-between rounded-xl border border-line bg-paper px-3 py-2 text-[11px] text-muted">
        <span>{f.trayNote}</span>
        <span className="inline-flex items-center gap-1.5 font-medium text-cobalt">
          <span className="size-2 rounded-full bg-ok" aria-hidden="true" />
          {f.trayQuiet}
        </span>
      </div>
    </div>
  );
}

export function Features({ c }: { c: Copy }) {
  const f = c.features;
  const items = [
    { key: "rightClick", title: f.cards.rightClick.title, line: f.cards.rightClick.line, visual: <RightClickMock f={f.cards.rightClick} /> },
    { key: "folders", title: f.cards.folders.title, line: f.cards.folders.line, visual: <FolderPolicyMock f={f.cards.folders} /> },
    { key: "graveyard", title: f.cards.graveyard.title, line: f.cards.graveyard.line, visual: <GraveyardMock f={f.cards.graveyard} /> },
  ] as const;

  return (
    <section id="features" aria-labelledby="features-head" className="relative border-t border-line bg-paper py-20 md:py-28">
      <div className="mx-auto max-w-[1240px] px-6 md:px-10">
        <div className="mb-12 grid gap-5 lg:grid-cols-2 lg:items-end">
          <h2 id="features-head" className="max-w-[18ch] text-[clamp(2rem,3.4vw,3.15rem)] leading-[1.08] font-semibold tracking-[-0.02em]">
            {f.head}
          </h2>
          <p className="max-w-[46ch] text-lg text-ink-2">{f.lead}</p>
        </div>

        <ol className="grid grid-cols-1 gap-6 lg:grid-cols-3">
          {items.map((item, idx) => (
            <li key={item.key} className="flex min-w-0">
              <Reveal delay={0.07 * idx} className="flex w-full">
                <article className="flex w-full flex-col overflow-hidden rounded-3xl border border-line bg-paper shadow-card">
                  <div className="min-h-[14.5rem] border-b border-line bg-paper-2 p-5">
                    {item.visual}
                  </div>
                  <div className="flex flex-1 flex-col gap-2.5 p-6">
                    <div className="flex items-center gap-2.5">
                      <span
                        aria-hidden="true"
                        className="grid size-7 shrink-0 place-items-center rounded-full border border-glint bg-soft font-mono text-xs font-semibold text-cobalt"
                      >
                        {idx + 1}
                      </span>
                      <h3 className="text-xl leading-snug font-semibold tracking-[-0.01em] text-ink">{item.title}</h3>
                    </div>
                    <p className="text-[15px] leading-relaxed text-ink-2">{item.line}</p>
                  </div>
                </article>
              </Reveal>
            </li>
          ))}
        </ol>
      </div>
    </section>
  );
}

import { useEffect, useId, useRef, useState } from "react";
import { ChevronDownIcon, ShieldCheckIcon } from "lucide-react";
import type { Copy, Os } from "@/copy";
import { siteLink } from "@/lib/links";
import { cn } from "@/lib/utils";

export type GuideTab = "windows" | "macos";

export interface SecurityGuideTrigger {
  tab: GuideTab;
  seq: number;
}

export function securityGuideTabForFile(fileName: string): GuideTab | null {
  const lower = fileName.toLowerCase();
  if (lower.endsWith(".exe") || (lower.endsWith(".zip") && lower.includes("windows"))) {
    return "windows";
  }
  if (lower.endsWith(".dmg") || (lower.endsWith(".tar.gz") && lower.includes("darwin"))) {
    return "macos";
  }
  return null;
}

function WinStepOneSvg({ title, moreInfo }: { title: string; moreInfo: string }) {
  return (
    <svg viewBox="0 0 280 128" role="img" aria-hidden="true" className="h-auto w-full rounded-xl border border-line bg-[#0b4fd6]">
      <rect x="0" y="0" width="280" height="24" fill="#083ca8" />
      <circle cx="14" cy="12" r="3.5" fill="#93c5fd" />
      <rect x="26" y="9" width="94" height="6" rx="3" fill="#dbeafe" opacity="0.85" />
      <text x="18" y="47" fill="#ffffff" fontSize="11.5" fontWeight="600" fontFamily="system-ui, sans-serif">
        {title}
      </text>
      <rect x="18" y="57" width="212" height="5" rx="2.5" fill="#bfdbfe" opacity="0.7" />
      <rect x="18" y="67" width="166" height="5" rx="2.5" fill="#bfdbfe" opacity="0.55" />
      <rect x="14" y="81" width="76" height="24" rx="7" fill="#f8e000" fillOpacity="0.22" stroke="#f8e000" strokeWidth="1.8" />
      <text x="52" y="96.5" textAnchor="middle" fill="#fef08a" fontSize="11" fontWeight="700" textDecoration="underline" fontFamily="system-ui, sans-serif">
        {moreInfo}
      </text>
      <rect x="196" y="92" width="66" height="22" rx="6" fill="#ffffff" fillOpacity="0.16" stroke="#ffffff" strokeOpacity="0.35" />
      <rect x="210" y="100" width="38" height="5" rx="2.5" fill="#ffffff" opacity="0.7" />
    </svg>
  );
}

function WinStepTwoSvg({ title, runAnyway }: { title: string; runAnyway: string }) {
  return (
    <svg viewBox="0 0 280 128" role="img" aria-hidden="true" className="h-auto w-full rounded-xl border border-line bg-[#0b4fd6]">
      <rect x="0" y="0" width="280" height="24" fill="#083ca8" />
      <circle cx="14" cy="12" r="3.5" fill="#93c5fd" />
      <rect x="26" y="9" width="94" height="6" rx="3" fill="#dbeafe" opacity="0.85" />
      <text x="18" y="45" fill="#ffffff" fontSize="11.5" fontWeight="600" fontFamily="system-ui, sans-serif">
        {title}
      </text>
      <rect x="18" y="54" width="142" height="5" rx="2.5" fill="#bfdbfe" opacity="0.7" />
      <rect x="18" y="64" width="112" height="5" rx="2.5" fill="#bfdbfe" opacity="0.5" />
      <rect x="108" y="86" width="84" height="26" rx="7" fill="#f8e000" stroke="#ffffff" strokeWidth="1.5" />
      <text x="150" y="102.5" textAnchor="middle" fill="#111522" fontSize="11" fontWeight="700" fontFamily="system-ui, sans-serif">
        {runAnyway}
      </text>
      <rect x="200" y="88" width="62" height="22" rx="6" fill="#ffffff" fillOpacity="0.16" stroke="#ffffff" strokeOpacity="0.35" />
      <rect x="214" y="96.5" width="34" height="5" rx="2.5" fill="#ffffff" opacity="0.65" />
    </svg>
  );
}

function MacStepOneSvg({ title, done }: { title: string; done: string }) {
  return (
    <svg viewBox="0 0 280 128" role="img" aria-hidden="true" className="h-auto w-full rounded-xl border border-line bg-paper-2">
      <rect x="34" y="14" width="212" height="100" rx="14" fill="#ffffff" stroke="#d0d6e2" strokeWidth="1.2" />
      <circle cx="140" cy="37" r="11" fill="#eaf0ff" stroke="#0048e8" strokeWidth="1.4" />
      <path d="M140 31v7M140 42h.01" stroke="#0048e8" strokeWidth="2" strokeLinecap="round" />
      <text x="140" y="63" textAnchor="middle" fill="#111522" fontSize="10.5" fontWeight="600" fontFamily="system-ui, sans-serif">
        {title}
      </text>
      <rect x="74" y="71" width="132" height="4.5" rx="2.25" fill="#d0d6e2" />
      <rect x="92" y="84" width="96" height="21" rx="7" fill="#0048e8" />
      <text x="140" y="98" textAnchor="middle" fill="#ffffff" fontSize="10.5" fontWeight="600" fontFamily="system-ui, sans-serif">
        {done}
      </text>
    </svg>
  );
}

function MacStepTwoSvg({ pathLabel, openAnyway }: { pathLabel: string; openAnyway: string }) {
  return (
    <svg viewBox="0 0 280 128" role="img" aria-hidden="true" className="h-auto w-full rounded-xl border border-line bg-paper-2">
      <rect x="14" y="14" width="252" height="100" rx="14" fill="#ffffff" stroke="#d0d6e2" strokeWidth="1.2" />
      <circle cx="28" cy="28" r="3.5" fill="#e6e9f0" />
      <circle cx="39" cy="28" r="3.5" fill="#e6e9f0" />
      <circle cx="50" cy="28" r="3.5" fill="#e6e9f0" />
      <text x="64" y="31.5" fill="#646c80" fontSize="9.5" fontWeight="600" fontFamily="system-ui, sans-serif">
        {pathLabel}
      </text>
      <line x1="14" y1="42" x2="266" y2="42" stroke="#e6e9f0" />
      <rect x="26" y="54" width="128" height="6" rx="3" fill="#3a4256" opacity="0.8" />
      <rect x="26" y="67" width="102" height="5" rx="2.5" fill="#94a3b8" opacity="0.6" />
      <rect x="166" y="64" width="88" height="28" rx="8" fill="#0048e8" stroke="#f8e000" strokeWidth="2" />
      <text x="210" y="82" textAnchor="middle" fill="#ffffff" fontSize="11" fontWeight="700" fontFamily="system-ui, sans-serif">
        {openAnyway}
      </text>
    </svg>
  );
}

export interface SecurityGuideProps {
  c: Copy;
  os: Os;
  trigger?: SecurityGuideTrigger | null;
  className?: string;
}

export function SecurityGuide({ c, os, trigger = null, className }: SecurityGuideProps) {
  const g = c.hero.security;
  const [open, setOpen] = useState(false);
  const [tab, setTab] = useState<GuideTab>(() => (os === "macos" ? "macos" : "windows"));
  const [highlighted, setHighlighted] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerId = useId();
  const panelId = useId();

  useEffect(() => {
    if (os === "macos") setTab("macos");
    else if (os === "windows") setTab("windows");
  }, [os]);

  useEffect(() => {
    if (!trigger) return;
    setTab(trigger.tab);
    setOpen(true);
    setHighlighted(true);
    const highlightTimer = window.setTimeout(() => setHighlighted(false), 1800);
    const scrollTimer = window.setTimeout(() => {
      const el = rootRef.current;
      if (!el) return;
      const rect = el.getBoundingClientRect();
      if (rect.top < 0 || rect.bottom > window.innerHeight) {
        const reduced = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
        el.scrollIntoView({ behavior: reduced ? "auto" : "smooth", block: "nearest" });
      }
    }, 220);
    return () => {
      window.clearTimeout(highlightTimer);
      window.clearTimeout(scrollTimer);
    };
  }, [trigger]);

  const active = g[tab];

  return (
    <div
      ref={rootRef}
      data-open={open ? "true" : undefined}
      className={cn(
        "mx-auto mt-6 w-full max-w-[44rem] rounded-2xl border border-line bg-paper/90 text-left shadow-sm backdrop-blur transition-[border-color,box-shadow] duration-300",
        open && "border-glint shadow-card",
        highlighted && "border-cobalt/55 ring-2 ring-cobalt/15",
        className,
      )}
    >
      <button
        id={triggerId}
        type="button"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen((prev) => !prev)}
        className="flex min-h-12 w-full cursor-pointer items-center justify-between gap-3 rounded-2xl px-4 py-3 text-left text-sm font-medium text-ink select-none sm:px-5"
      >
        <span className="flex min-w-0 items-center gap-2.5 leading-snug">
          <ShieldCheckIcon className="size-4.5 shrink-0 text-cobalt" aria-hidden="true" />
          <span>{g.summary}</span>
        </span>
        <ChevronDownIcon
          className={cn(
            "size-4 shrink-0 text-muted transition-transform duration-300 ease-out-soft",
            open && "rotate-180 text-cobalt",
          )}
          aria-hidden="true"
        />
      </button>

      <div
        id={panelId}
        role="region"
        aria-labelledby={triggerId}
        aria-hidden={!open}
        inert={!open}
        className={cn(
          "grid transition-[grid-template-rows,opacity] duration-300 ease-out-soft",
          open ? "grid-rows-[1fr] opacity-100" : "grid-rows-[0fr] opacity-0",
        )}
      >
        <div className="min-h-0 overflow-hidden">
          <div className="border-t border-line px-4 pt-4 pb-5 sm:px-5">
            <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
              <p className="text-xs leading-relaxed text-muted sm:text-sm">{g.intro}</p>
              <div role="tablist" aria-label={g.tabLabel} className="inline-flex rounded-full border border-line bg-paper-2 p-0.5 text-xs">
                {(["windows", "macos"] as const).map((id) => (
                  <button
                    key={id}
                    type="button"
                    role="tab"
                    aria-selected={tab === id}
                    onClick={() => setTab(id)}
                    className={cn(
                      "min-h-8 rounded-full px-3 font-medium whitespace-nowrap transition-colors",
                      tab === id ? "bg-cobalt text-white shadow-xs" : "text-ink-2 hover:text-ink",
                    )}
                  >
                    {g.tabs[id]}
                  </button>
                ))}
              </div>
            </div>

            <ol className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              {active.steps.map((step, idx) => (
                <li key={step.title} className="flex flex-col gap-2.5 rounded-2xl border border-line bg-paper-2/70 p-3">
                  {tab === "windows" ? (
                    idx === 0 ? (
                      <WinStepOneSvg title={g.windows.svgTitle} moreInfo={g.windows.svgMoreInfo} />
                    ) : (
                      <WinStepTwoSvg title={g.windows.svgTitle} runAnyway={g.windows.svgRunAnyway} />
                    )
                  ) : idx === 0 ? (
                    <MacStepOneSvg title={g.macos.svgTitle} done={g.macos.svgDone} />
                  ) : (
                    <MacStepTwoSvg pathLabel={g.macos.svgPath} openAnyway={g.macos.svgOpenAnyway} />
                  )}
                  <div className="px-1">
                    <div className="flex items-center gap-2 text-sm font-semibold text-ink">
                      <span className="grid size-5 shrink-0 place-items-center rounded-full bg-soft font-mono text-xs font-semibold text-cobalt">
                        {idx + 1}
                      </span>
                      <span>{step.title}</span>
                    </div>
                    <p className="mt-1 text-xs leading-relaxed text-ink-2">{step.line}</p>
                  </div>
                </li>
              ))}
            </ol>

            <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-line pt-3 text-xs text-muted">
              <span>{g.note}</span>
              <a
                href={siteLink(`${c.docs}code-signing`)}
                className="font-medium text-cobalt underline-offset-4 hover:underline"
              >
                {g.policyLink} →
              </a>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

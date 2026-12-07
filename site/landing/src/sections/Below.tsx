import { lazy, Suspense } from "react";
import { TerminalSquareIcon } from "lucide-react";
import type { Copy } from "@/copy";
import { Agents } from "@/sections/Agents";
import { Community } from "@/sections/Community";
import { Features } from "@/sections/Features";
import { Install } from "@/sections/Install";
import { InteractiveLab } from "@/sections/InteractiveLab";
import { Lifecycle } from "@/sections/Lifecycle";
import { Promises } from "@/sections/Promises";
import { WindowLooks } from "@/sections/WindowLooks";

// The sections that use the animation library load after the first screen. The built pages already
// contain their HTML (scripts/prerender.mjs waits for them), so nothing is missing while they arrive.
const Flow = lazy(() => import("@/sections/FlowLazy"));
const Story = lazy(() => import("@/sections/StoryLazy"));

function DevZoneIntro({ c }: { c: Copy }) {
  const d = c.devZone;
  return (
    <section id="developers" aria-labelledby="developers-head" className="relative border-t border-line bg-paper pt-24 pb-16 md:pt-32 md:pb-20">
      <div className="mx-auto max-w-[1240px] px-6 md:px-10">
        <div className="overflow-hidden rounded-3xl border border-glint/80 bg-paper-2 p-7 shadow-card md:p-11">
          <span className="inline-flex items-center gap-2 rounded-full border border-glint bg-soft px-3.5 py-1 text-xs font-semibold text-cobalt">
            <TerminalSquareIcon className="size-3.5" aria-hidden="true" />
            {d.badge}
          </span>
          <div className="mt-5 grid gap-6 lg:grid-cols-2 lg:items-end">
            <h2 id="developers-head" className="max-w-[18ch] text-[clamp(2rem,3.4vw,3.15rem)] leading-[1.08] font-semibold tracking-[-0.02em] text-ink">
              {d.head}
            </h2>
            <div className="flex flex-col gap-3">
              <p className="max-w-[50ch] text-base leading-relaxed text-ink-2 md:text-lg">{d.lead}</p>
              <p className="text-xs font-medium text-muted md:text-sm">{c.hero.compat}</p>
            </div>
          </div>
          <ul className="mt-7 grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {d.highlights.map((item) => (
              <li key={item.title} className="rounded-2xl border border-line bg-paper p-4">
                <div className="text-sm font-semibold text-ink">{item.title}</div>
                <p className="mt-1 text-xs leading-relaxed text-ink-2">{item.line}</p>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </section>
  );
}

// Everything under the first screen, one chunk, loaded by App when the visitor needs it (lib/idle.ts).
export default function Below({ c }: { c: Copy }) {
  return (
    <>
      <Features c={c} />
      <InteractiveLab c={c} />
      <WindowLooks c={c} />
      <Lifecycle c={c} />
      <DevZoneIntro c={c} />
      <Agents c={c} />
      <Suspense fallback={null}><Flow c={c} /></Suspense>
      <Suspense fallback={null}><Story c={c} /></Suspense>
      <Promises c={c} />
      <Install c={c} />
      <Community c={c} />
    </>
  );
}

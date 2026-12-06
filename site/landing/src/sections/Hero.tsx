import { useState } from "react";
import { ArrowDownIcon, DownloadIcon, TerminalSquareIcon } from "lucide-react";
import { Rise } from "@/components/ui/rise";
import { BorderBeam } from "@/components/ui/border-beam";
import { RotatingTagline } from "@/components/ui/rotating-word";
import { ShimmerLink } from "@/components/ui/shimmer-link";
import { SecurityGuide, securityGuideTabForFile, type SecurityGuideTrigger } from "@/components/security-guide";
import { Window } from "@/components/window";
import { isMirror } from "@/config";
import type { Copy } from "@/copy";
import { brand } from "@/lib/brand";
import { osList, useOs } from "@/lib/os";
import { resolveDownload, useRelease } from "@/lib/release";
import { cn } from "@/lib/utils";

const osNames = { windows: "Windows", macos: "macOS", linux: "Linux" } as const;

// All three sentences share one cell, so the button and the line below are as wide and as tall as
// the longest: switching the system changes the words, not the layout.
function Swap({ texts, active }: { texts: readonly string[]; active: number }) {
  return (
    <span className="inline-grid">
      {texts.map((t, i) => (
        <span key={t} aria-hidden={i === active ? undefined : true} className={cn("col-start-1 row-start-1", i === active ? undefined : "invisible")}>
          {t}
        </span>
      ))}
    </span>
  );
}

export function Hero({ c }: { c: Copy }) {
  const h = c.hero;
  const [os, setOs] = useOs();
  const [guideTrigger, setGuideTrigger] = useState<SecurityGuideTrigger | null>(null);
  const snap = useRelease();
  const dl = resolveDownload(snap, os);
  const active = osList.indexOf(os);
  const words = h.tagline.words;
  const triggerGuideForFile = (fileName: string) => {
    const tab = securityGuideTabForFile(fileName);
    if (!tab) return;
    setGuideTrigger((prev) => ({ tab, seq: (prev?.seq ?? 0) + 1 }));
  };
  const pkgLabel =
    dl.kind === "exe"
      ? h.downloadMeta.winExe
      : dl.kind === "zip"
        ? h.downloadMeta.winZip
        : dl.kind === "dmg"
          ? h.downloadMeta.macDmg
          : dl.kind === "deb"
            ? h.downloadMeta.linuxDeb
            : h.downloadMeta.linuxTar;

  return (
    <section aria-labelledby="hero-head" className="relative isolate overflow-hidden pt-[4.5rem]">
      {/* A dot field fading out from the centre, soft washes in the logo's colours, and a glow the window floats on. */}
      <div aria-hidden="true" className="dot-field fade-edges absolute inset-0 -z-10" />
      <div aria-hidden="true" className="absolute -top-48 -left-40 -z-10 size-[56rem] bg-[radial-gradient(closest-side,color-mix(in_oklab,var(--color-glint)_70%,transparent),transparent)]" />
      <div aria-hidden="true" className="absolute -top-24 -right-40 -z-10 size-[46rem] bg-[radial-gradient(closest-side,color-mix(in_oklab,var(--color-cream)_70%,transparent),transparent)]" />
      <div aria-hidden="true" className="absolute top-[28rem] left-1/2 -z-10 h-[30rem] w-[min(78rem,120vw)] -translate-x-1/2 rounded-[50%] [mask-image:radial-gradient(closest-side,black_55%,transparent)] bg-[conic-gradient(from_200deg_at_50%_50%,var(--color-sky)_0%,var(--color-glint)_30%,var(--color-cream)_58%,var(--color-glint)_82%,var(--color-sky)_100%)] opacity-40" />

      <div className="mx-auto flex max-w-[1240px] flex-col items-center px-6 pt-10 text-center md:px-10 md:pt-14 lg:pt-16">
        <div>
          <RotatingTagline label={h.tagline.label} before={h.tagline.before} words={words} after={h.tagline.after} />
        </div>

        <div>
          <h1 id="hero-head" className="mt-6 max-w-[20ch] text-[clamp(2.2rem,5.6vw,4.9rem)] leading-[1.08] font-semibold tracking-[-0.035em] text-balance hyphens-none text-ink md:mt-7">
            {h.before}
            <span className="brand-text">{h.highlight}</span>
            {h.after}
          </h1>
        </div>

        <div>
          <p className="mt-5 max-w-[54ch] text-base leading-relaxed text-balance text-ink-2 sm:text-lg md:text-xl">
            {h.line}
          </p>
        </div>

        <div className="mt-7 flex w-full flex-col items-center">
          <div role="radiogroup" aria-label={h.systemLabel} className="inline-flex rounded-full border border-line bg-paper/85 p-0.5 text-sm shadow-xs backdrop-blur">
            {osList.map((o) => (
              <button
                key={o}
                type="button"
                role="radio"
                aria-checked={os === o}
                onClick={() => setOs(o)}
                className={cn(
                  "min-h-9 rounded-full px-4 font-medium whitespace-nowrap transition-colors",
                  os === o ? "bg-ink text-paper" : "text-ink-2 hover:bg-paper-3 hover:text-ink",
                )}
              >
                {osNames[o]}
              </button>
            ))}
          </div>

          <div className="mt-4 flex flex-wrap items-center justify-center gap-2.5 sm:gap-3">
            <ShimmerLink
              href={dl.primary.url}
              onClick={() => triggerGuideForFile(dl.primary.name)}
              background="var(--color-cobalt)"
              shimmerColor={brand.gold}
              shimmerDuration="2.6s"
              className="h-12 gap-2.5 px-7 text-base font-medium shadow-glow-soft"
            >
              <DownloadIcon className="size-4.5 shrink-0" aria-hidden="true" />
              <Swap texts={osList.map((o) => h.primary[o])} active={active} />
            </ShimmerLink>
            <div className="flex flex-wrap items-center justify-center gap-2 sm:gap-3">
              <a
                href="#features"
                className="inline-flex h-11 items-center gap-1.5 rounded-full border border-line-2 bg-paper/80 px-4 text-sm font-medium text-ink backdrop-blur transition-colors hover:border-cobalt/40 hover:bg-soft sm:h-12 sm:px-6 sm:text-base"
              >
                {h.secondary}
                <ArrowDownIcon className="size-4 text-muted" aria-hidden="true" />
              </a>
              <a
                href="#developers"
                className="inline-flex h-11 items-center gap-1.5 rounded-full border border-line bg-paper-2/85 px-4 text-sm font-medium text-ink-2 backdrop-blur transition-colors hover:border-cobalt/40 hover:bg-soft hover:text-cobalt sm:h-12 sm:px-5"
              >
                <TerminalSquareIcon className="size-4 text-cobalt" aria-hidden="true" />
                {h.devCta}
              </a>
            </div>
          </div>

          <div className="mt-3.5 flex flex-wrap items-center justify-center gap-x-3 gap-y-1.5 text-xs text-muted sm:text-sm">
            <span className="font-medium text-ink-2">
              v{dl.version} · {pkgLabel}
            </span>
            {dl.hasWinInstaller && dl.portable ? (
              <>
                <span aria-hidden="true">·</span>
                <a
                  href={dl.portable.url}
                  onClick={() => triggerGuideForFile(dl.portable!.name)}
                  className="text-cobalt underline-offset-4 hover:underline"
                >
                  {h.downloadMeta.portableZip}
                </a>
              </>
            ) : null}
            {!dl.hasWinInstaller && os === "windows" ? (
              <>
                <span aria-hidden="true">·</span>
                <a href="#install" className="text-cobalt underline-offset-4 hover:underline">
                  {h.downloadMeta.oneClickScript}
                </a>
              </>
            ) : null}
            {os === "linux" && dl.portable ? (
              <>
                <span aria-hidden="true">·</span>
                <a href="#install" className="text-cobalt underline-offset-4 hover:underline">
                  {h.downloadMeta.otherDistros}
                </a>
              </>
            ) : null}
            <span aria-hidden="true">·</span>
            {isMirror ? (
              <span className="font-medium text-ok">{h.downloadMeta.mirrorActive}</span>
            ) : (
              <a
                href={dl.primary.mirrorUrl}
                onClick={() => triggerGuideForFile(dl.primary.name)}
                className="font-medium text-cobalt underline-offset-4 hover:underline"
              >
                {h.downloadMeta.mirrorFast}
              </a>
            )}
          </div>

          <p className="mt-2 text-xs text-muted">
            <Swap texts={osList.map((o) => h.terms[o])} active={active} />
          </p>

          <SecurityGuide c={c} os={os} trigger={guideTrigger} />
        </div>
      </div>

      {/* The app's own calendar, running on sample data: hover a file, click to extend it, drag it to another day. */}
      <div className="mx-auto mt-10 max-w-[1180px] px-4 pb-20 md:mt-12 md:px-8 md:pb-28">
        <Rise delay={0.35}>
          <figure className="relative overflow-hidden rounded-2xl bg-paper shadow-[0_50px_120px_-40px_rgb(0_72_232/0.45)] ring-1 ring-ink/10 md:rounded-3xl">
            <Window c={c} look="calendar" page="upcoming" interactive height={600} minScale={0.72} />
            <BorderBeam size={220} duration={9} colorFrom={brand.sky} colorTo={brand.gold} borderWidth={2} />
          </figure>
          <ul className="mt-6 flex flex-wrap items-center justify-center gap-x-6 gap-y-2 text-sm text-muted">
            {c.demo.tips.map((tip, i) => (
              <li key={tip} className="inline-flex items-center gap-2">
                <span aria-hidden="true" className="grid size-5 place-items-center rounded-full border border-line-2 bg-paper text-[11px] font-semibold text-cobalt">
                  {i + 1}
                </span>
                {tip}
              </li>
            ))}
          </ul>
        </Rise>
      </div>
    </section>
  );
}

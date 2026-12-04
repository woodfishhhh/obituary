import * as Dialog from "@radix-ui/react-dialog";
import { Check, Copy, Download, ShieldCheck, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { bytes } from "../format";
import { lang, t } from "../i18n";
import { Button, useFrame, useToast } from "../ui";

export interface AchievementStats {
  purgedBytes: number;
  graveBytes: number;
  resurrected: number;
}

const CARD_W = 720;
const CARD_H = 420;

function safeNonNegative(n: number): number {
  return Number.isFinite(n) && n > 0 ? n : 0;
}

function roundRectPath(ctx: CanvasRenderingContext2D, x: number, y: number, w: number, h: number, r: number) {
  const rad = Math.min(r, w / 2, h / 2);
  ctx.beginPath();
  ctx.moveTo(x + rad, y);
  ctx.arcTo(x + w, y, x + w, y + h, rad);
  ctx.arcTo(x + w, y + h, x, y + h, rad);
  ctx.arcTo(x, y + h, x, y, rad);
  ctx.arcTo(x, y, x + w, y, rad);
  ctx.closePath();
}

function drawBrandMark(ctx: CanvasRenderingContext2D, x: number, y: number, size: number) {
  ctx.save();
  ctx.translate(x, y);
  const s = size / 32;
  ctx.scale(s, s);
  // Cobalt tombstone arch
  const grad = ctx.createLinearGradient(0, 0, 32, 32);
  grad.addColorStop(0, "#0048E8");
  grad.addColorStop(1, "#0078F8");
  ctx.fillStyle = grad;
  ctx.beginPath();
  ctx.moveTo(6, 28);
  ctx.lineTo(6, 14);
  ctx.arc(16, 14, 10, Math.PI, 0, false);
  ctx.lineTo(26, 28);
  ctx.closePath();
  ctx.fill();
  // Gold base bar
  ctx.fillStyle = "#F8E000";
  roundRectPath(ctx, 4, 26, 24, 3.5, 1.75);
  ctx.fill();
  // Minimal inner highlight
  ctx.fillStyle = "rgba(255,255,255,0.88)";
  roundRectPath(ctx, 11, 13, 10, 2.4, 1.2);
  ctx.fill();
  roundRectPath(ctx, 13, 18, 6, 2.2, 1.1);
  ctx.fill();
  ctx.restore();
}

function fontStackFor(l: string): string {
  switch (l) {
    case "zh-TW":
      return '"Segoe UI", "Microsoft JhengHei UI", "PingFang TC", sans-serif';
    case "ja":
      return '"Segoe UI", "Yu Gothic UI", "Hiragino Sans", sans-serif';
    case "zh":
      return '"Segoe UI", "Microsoft YaHei UI", "PingFang SC", sans-serif';
    default:
      return '"Manrope", "Segoe UI", system-ui, sans-serif';
  }
}

function drawAchievementCard(canvas: HTMLCanvasElement, stats: AchievementStats) {
  const dpr = Math.max(2, Math.min(3, typeof window !== "undefined" ? window.devicePixelRatio || 2 : 2));
  canvas.width = CARD_W * dpr;
  canvas.height = CARD_H * dpr;
  const ctx = canvas.getContext("2d");
  if (!ctx) return;

  ctx.save();
  ctx.scale(dpr, dpr);

  const purged = safeNonNegative(stats.purgedBytes);
  const grave = safeNonNegative(stats.graveBytes);
  const rescued = Math.floor(safeNonNegative(stats.resurrected));
  const isZero = purged === 0 && grave === 0 && rescued === 0;
  const font = fontStackFor(lang());
  const mono = '"JetBrains Mono", "Cascadia Mono", Consolas, monospace';

  // Background card surface
  const bg = ctx.createLinearGradient(0, 0, CARD_W, CARD_H);
  bg.addColorStop(0, "#0B1221");
  bg.addColorStop(0.55, "#101A33");
  bg.addColorStop(1, "#0D162B");
  roundRectPath(ctx, 0, 0, CARD_W, CARD_H, 24);
  ctx.fillStyle = bg;
  ctx.fill();

  // Soft radial brand highlights (cobalt + gold)
  const glow1 = ctx.createRadialGradient(120, 70, 10, 120, 70, 280);
  glow1.addColorStop(0, "rgba(0, 120, 248, 0.28)");
  glow1.addColorStop(1, "rgba(0, 120, 248, 0)");
  ctx.fillStyle = glow1;
  ctx.fillRect(0, 0, CARD_W, CARD_H);

  const glow2 = ctx.createRadialGradient(620, 360, 10, 620, 360, 250);
  glow2.addColorStop(0, "rgba(248, 224, 0, 0.14)");
  glow2.addColorStop(1, "rgba(248, 224, 0, 0)");
  ctx.fillStyle = glow2;
  ctx.fillRect(0, 0, CARD_W, CARD_H);

  // Subtle inner frame border
  roundRectPath(ctx, 1, 1, CARD_W - 2, CARD_H - 2, 23);
  ctx.strokeStyle = "rgba(255, 255, 255, 0.11)";
  ctx.lineWidth = 1.5;
  ctx.stroke();

  // Header: Brand mark + title + pill
  drawBrandMark(ctx, 38, 34, 34);
  ctx.fillStyle = "#F5F8FF";
  ctx.font = `700 18px ${font}`;
  ctx.textBaseline = "middle";
  const brandTitle = lang() === "zh" || lang() === "zh-TW" ? "文件墓碑 FileTomb" : "FileTomb";
  ctx.fillText(brandTitle, 82, 52);

  // Tagline on right
  ctx.fillStyle = "rgba(210, 224, 255, 0.72)";
  ctx.font = `500 12.5px ${font}`;
  ctx.textAlign = "right";
  ctx.fillText(t("space.cardTagline"), CARD_W - 38, 52);
  ctx.textAlign = "left";

  // Headline
  ctx.fillStyle = "#FFFFFF";
  ctx.font = `700 24px ${font}`;
  ctx.textBaseline = "alphabetic";
  ctx.fillText(isZero ? t("space.cardZeroHeadline") : t("space.cardHeadline"), 38, 118);

  if (isZero) {
    ctx.fillStyle = "rgba(210, 224, 255, 0.74)";
    ctx.font = `400 13.5px ${font}`;
    ctx.fillText(t("space.cardZeroSub"), 38, 144);
  }

  // Primary metric panel (Space freed)
  const panelY = isZero ? 168 : 146;
  const panelH = 128;
  const primaryW = 340;
  roundRectPath(ctx, 38, panelY, primaryW, panelH, 16);
  const primaryFill = ctx.createLinearGradient(38, panelY, 38 + primaryW, panelY + panelH);
  primaryFill.addColorStop(0, "rgba(0, 72, 232, 0.34)");
  primaryFill.addColorStop(1, "rgba(0, 120, 248, 0.16)");
  ctx.fillStyle = primaryFill;
  ctx.fill();
  ctx.strokeStyle = "rgba(80, 160, 255, 0.42)";
  ctx.lineWidth = 1;
  ctx.stroke();

  ctx.fillStyle = "#8BC2FF";
  ctx.font = `600 13.5px ${font}`;
  ctx.fillText(t("space.freed"), 60, panelY + 34, primaryW - 44);

  ctx.fillStyle = "#FFFFFF";
  ctx.font = `800 44px ${font}`;
  ctx.fillText(bytes(purged), 60, panelY + 94, primaryW - 44);

  // Two secondary metric panels on the right
  const rightX = 38 + primaryW + 16;
  const rightW = CARD_W - 38 - rightX;
  const subH = (panelH - 12) / 2;
  const subLabelMaxW = Math.max(80, rightW - 166);
  const subValueMaxW = 104;

  const drawSubCard = (y: number, label: string, value: string, accent: string) => {
    roundRectPath(ctx, rightX, y, rightW, subH, 14);
    ctx.fillStyle = "rgba(255, 255, 255, 0.06)";
    ctx.fill();
    ctx.strokeStyle = "rgba(255, 255, 255, 0.11)";
    ctx.lineWidth = 1;
    ctx.stroke();

    ctx.fillStyle = accent;
    ctx.beginPath();
    ctx.arc(rightX + 18, y + subH / 2, 4, 0, Math.PI * 2);
    ctx.fill();

    ctx.fillStyle = "rgba(210, 224, 255, 0.78)";
    ctx.font = `500 13px ${font}`;
    ctx.textBaseline = "middle";
    ctx.fillText(label, rightX + 32, y + subH / 2, subLabelMaxW);

    ctx.fillStyle = "#F5F8FF";
    ctx.font = `700 20px ${font}`;
    ctx.textAlign = "right";
    ctx.fillText(value, rightX + rightW - 18, y + subH / 2, subValueMaxW);
    ctx.textAlign = "left";
    ctx.textBaseline = "alphabetic";
  };

  drawSubCard(panelY, t("space.recoverable"), bytes(grave), "#60A5FA");
  drawSubCard(panelY + subH + 12, t("space.rescued"), t("space.rescuedCount", rescued), "#F8E000");

  // Footer divider + privacy assurance + watermark
  const footerY = CARD_H - 54;
  ctx.strokeStyle = "rgba(255, 255, 255, 0.1)";
  ctx.lineWidth = 1;
  ctx.beginPath();
  ctx.moveTo(38, footerY - 14);
  ctx.lineTo(CARD_W - 38, footerY - 14);
  ctx.stroke();

  ctx.fillStyle = "rgba(186, 206, 245, 0.65)";
  ctx.font = `400 12px ${font}`;
  ctx.textBaseline = "middle";
  ctx.fillText(t("space.cardSubtitle"), 38, footerY + 12);

  ctx.fillStyle = "#F8E000";
  ctx.font = `600 13px ${mono}`;
  ctx.textAlign = "right";
  ctx.fillText("filetomb.woodfish.site", CARD_W - 38, footerY + 12);

  ctx.restore();
}

async function copyTextSafe(text: string): Promise<boolean> {
  if (typeof window !== "undefined" && window.runtime?.ClipboardSetText) {
    try {
      const ok = await window.runtime.ClipboardSetText(text);
      if (ok !== false) return true;
    } catch {
      // Fall back to navigator.clipboard below.
    }
  }
  if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // Fall back to execCommand below.
    }
  }
  if (typeof document === "undefined") return false;
  const el = document.createElement("textarea");
  el.value = text;
  el.setAttribute("readonly", "");
  el.style.position = "fixed";
  el.style.opacity = "0";
  document.body.appendChild(el);
  el.select();
  let ok = false;
  try {
    ok = document.execCommand("copy");
  } catch {
    ok = false;
  }
  document.body.removeChild(el);
  return ok;
}

export default function AchievementCardModal({
  open,
  onOpenChange,
  stats,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  stats: AchievementStats;
}) {
  const frame = useFrame();
  const toast = useToast();
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const [copied, setCopied] = useState(false);
  const [fallbackText, setFallbackText] = useState<string | null>(null);

  const purged = safeNonNegative(stats.purgedBytes);
  const grave = safeNonNegative(stats.graveBytes);
  const rescued = Math.floor(safeNonNegative(stats.resurrected));
  const isZero = purged === 0 && grave === 0 && rescued === 0;
  const shareText = isZero
    ? t("space.cardShareTextZero")
    : t("space.cardShareText", bytes(purged), bytes(grave), rescued);

  useEffect(() => {
    if (!open) {
      setCopied(false);
      setFallbackText(null);
      return;
    }
    const raf = requestAnimationFrame(() => {
      if (canvasRef.current) drawAchievementCard(canvasRef.current, stats);
    });
    return () => cancelAnimationFrame(raf);
  }, [open, purged, grave, rescued]);

  async function handleSavePng() {
    const canvas = canvasRef.current;
    if (!canvas) return;
    try {
      const triggerDownload = (url: string, revoke: boolean) => {
        const a = document.createElement("a");
        a.href = url;
        a.download = "filetomb-space-card.png";
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        if (revoke) setTimeout(() => URL.revokeObjectURL(url), 1000);
      };
      if (canvas.toBlob) {
        await new Promise<void>((resolve, reject) => {
          canvas.toBlob((blob) => {
            if (!blob) {
              reject(new Error("empty blob"));
              return;
            }
            triggerDownload(URL.createObjectURL(blob), true);
            resolve();
          }, "image/png");
        });
      } else {
        triggerDownload(canvas.toDataURL("image/png"), false);
      }
      toast(t("space.cardSavedPng"));
    } catch {
      toast(t("space.cardSaveFailed"), "error");
    }
  }

  async function handleCopyText() {
    const ok = await copyTextSafe(shareText);
    if (ok) {
      setCopied(true);
      setFallbackText(null);
      toast(t("space.cardCopiedText"));
      setTimeout(() => setCopied(false), 2000);
    } else {
      setFallbackText(shareText);
      toast(t("space.cardCopyFallback"), "error");
    }
  }

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal container={frame ?? undefined}>
        <Dialog.Overlay className="overlay" />
        <Dialog.Content className="dialog achieve-dialog" aria-describedby={undefined}>
          <div className="achieve-head">
            <div className="achieve-title-wrap">
              <Dialog.Title asChild><h3>{t("space.cardTitle")}</h3></Dialog.Title>
              <span className="achieve-privacy">
                <ShieldCheck size={13} aria-hidden />
                {t("space.cardSubtitle")}
              </span>
            </div>
            <Dialog.Close asChild>
              <Button kind="ghost" icon={X} aria-label={t("close")} title={t("close")} />
            </Dialog.Close>
          </div>
          <div className="achieve-preview">
            <canvas
              ref={canvasRef}
              className="achieve-canvas"
              role="img"
              aria-label={t("space.cardPreviewAlt")}
            />
          </div>
          {fallbackText ? (
            <div className="achieve-fallback">
              <span className="hint">{t("space.cardCopyFallback")}</span>
              <textarea
                className="input achieve-fallback-input"
                readOnly
                rows={3}
                value={fallbackText}
                onFocus={(e) => e.currentTarget.select()}
              />
            </div>
          ) : null}
          <div className="dialog-actions">
            <Button icon={copied ? Check : Copy} onClick={handleCopyText}>
              {t("space.cardCopyText")}
            </Button>
            <Button kind="primary" icon={Download} onClick={handleSavePng}>
              {t("space.cardSavePng")}
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

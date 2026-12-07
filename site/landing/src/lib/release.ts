import { useEffect, useSyncExternalStore } from "react";
import { isMirror, urls, version as fallbackVersion } from "@/config";
import type { Os } from "@/copy";

export interface ReleaseAsset {
  name: string;
  url: string;
  mirrorUrl: string;
}

export interface ReleaseSnapshot {
  version: string;
  assets: readonly string[];
  directUrls?: Readonly<Record<string, string>>;
}

export interface OsDownload {
  version: string;
  primary: ReleaseAsset;
  portable: ReleaseAsset | null;
  arm64: ReleaseAsset | null;
  hasWinInstaller: boolean;
  kind: "exe" | "zip" | "dmg" | "deb" | "tar";
}

const fallbackAssets: readonly string[] = [
  "checksums.txt",
  `FileTomb-Setup-${fallbackVersion}-windows-amd64.exe`,
  `FileTomb-${fallbackVersion}-darwin-universal.dmg`,
  `obituary_${fallbackVersion}_darwin_amd64.tar.gz`,
  `obituary_${fallbackVersion}_darwin_arm64.tar.gz`,
  `obituary_${fallbackVersion}_linux_amd64.deb`,
  `obituary_${fallbackVersion}_linux_amd64.tar.gz`,
  `obituary_${fallbackVersion}_linux_arm64.tar.gz`,
  `obituary_${fallbackVersion}_windows_amd64.zip`,
  `obituary_${fallbackVersion}_windows_arm64.zip`,
];

const generated = import.meta.glob<{ version?: string; assets?: string[] }>("../generated/release.json", {
  eager: true,
  import: "default",
});
const baked = Object.values(generated)[0];
const initial: ReleaseSnapshot = {
  version: baked?.version || fallbackVersion,
  assets: baked?.assets?.length ? baked.assets : fallbackAssets,
};

function normalizeVersion(raw: string): string {
  // Strip unsafe URL/path characters before removing leading 'v'/'.' prefixes so
  // inputs like "/v3.0.0" or "v/v3.0.0" never produce double-v or double-slash URLs.
  const cleaned = raw
    .trim()
    .replace(/[^0-9A-Za-z._+-]/g, "")
    .replace(/\.{2,}/g, ".")
    .replace(/^[v.]+/i, "");
  return cleaned && /[0-9]/.test(cleaned) ? cleaned : fallbackVersion;
}

function normalizeAssetName(name: string): string {
  const segments = name
    .trim()
    .split(/[\\/]+/)
    .map((s) => s.replace(/[^0-9A-Za-z._+-]/g, ""))
    .filter((s) => s.length > 0 && s !== "." && s !== "..");
  return segments[segments.length - 1] ?? "";
}

function validDirectUrl(url: string | undefined): string | undefined {
  if (typeof url !== "string") return undefined;
  const trimmed = url.trim();
  if (!trimmed.startsWith("https://")) return undefined;
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol !== "https:") return undefined;
    if (!parsed.hostname) return undefined;
    if (parsed.pathname.length <= 1 || parsed.pathname.includes("//")) return undefined;
    if (/\/vv\d/i.test(parsed.pathname)) return undefined;
    return parsed.toString();
  } catch {
    return undefined;
  }
}

const githubAssetUrl = (ver: string, name: string) =>
  `${urls.repo.replace(/\/+$/, "")}/releases/download/v${normalizeVersion(ver)}/${normalizeAssetName(name)}`;
const mirrorAssetUrl = (ver: string, name: string) =>
  `${urls.machine.replace(/\/+$/, "")}/download/v${normalizeVersion(ver)}/${normalizeAssetName(name)}`;

function makeAsset(snap: ReleaseSnapshot, name: string): ReleaseAsset {
  const cleanName = normalizeAssetName(name);
  const mirrorUrl = mirrorAssetUrl(snap.version, cleanName);
  const direct = validDirectUrl(snap.directUrls?.[name] ?? snap.directUrls?.[cleanName]);
  const url = isMirror ? mirrorUrl : (direct ?? githubAssetUrl(snap.version, cleanName));
  return { name: cleanName, url, mirrorUrl };
}

function findAsset(assets: readonly string[], patterns: readonly RegExp[]): string | undefined {
  for (const p of patterns) {
    const hit = assets.find((n) => {
      const clean = normalizeAssetName(n);
      return clean.length > 0 && p.test(clean);
    });
    if (hit) return hit;
  }
  return undefined;
}

export function resolveDownload(snap: ReleaseSnapshot, os: Os): OsDownload {
  const { assets } = snap;
  const version = normalizeVersion(snap.version);
  const normalizedSnap: ReleaseSnapshot = { ...snap, version };
  if (os === "windows") {
    const exe = findAsset(assets, [/^FileTomb-Setup-.*windows-amd64\.exe$/i, /setup.*\.exe$/i]);
    const x64Zip = findAsset(assets, [/windows_amd64\.zip$/i]) ?? `obituary_${version}_windows_amd64.zip`;
    const armZip = findAsset(assets, [/windows_arm64\.zip$/i]);
    if (exe) {
      return {
        version,
        primary: makeAsset(normalizedSnap, exe),
        portable: makeAsset(normalizedSnap, x64Zip),
        arm64: armZip ? makeAsset(normalizedSnap, armZip) : null,
        hasWinInstaller: true,
        kind: "exe",
      };
    }
    return {
      version,
      primary: makeAsset(normalizedSnap, x64Zip),
      portable: null,
      arm64: armZip ? makeAsset(normalizedSnap, armZip) : null,
      hasWinInstaller: false,
      kind: "zip",
    };
  }
  if (os === "macos") {
    const dmg = findAsset(assets, [/^FileTomb-.*darwin-universal\.dmg$/i, /darwin_universal\.dmg$/i, /\.dmg$/i]);
    const armTar = findAsset(assets, [/darwin_arm64\.tar\.gz$/i]);
    if (dmg) {
      return {
        version,
        primary: makeAsset(normalizedSnap, dmg),
        portable: null,
        arm64: armTar ? makeAsset(normalizedSnap, armTar) : null,
        hasWinInstaller: false,
        kind: "dmg",
      };
    }
    const tar = armTar ?? `obituary_${version}_darwin_arm64.tar.gz`;
    return {
      version,
      primary: makeAsset(normalizedSnap, tar),
      portable: null,
      arm64: null,
      hasWinInstaller: false,
      kind: "tar",
    };
  }
  const deb = findAsset(assets, [/linux_amd64\.deb$/i, /\.deb$/i]);
  const x64Tar = findAsset(assets, [/linux_amd64\.tar\.gz$/i]);
  const armTar = findAsset(assets, [/linux_arm64\.tar\.gz$/i]);
  if (deb) {
    return {
      version,
      primary: makeAsset(normalizedSnap, deb),
      portable: x64Tar ? makeAsset(normalizedSnap, x64Tar) : null,
      arm64: armTar ? makeAsset(normalizedSnap, armTar) : null,
      hasWinInstaller: false,
      kind: "deb",
    };
  }
  const tar = x64Tar ?? `obituary_${version}_linux_amd64.tar.gz`;
  return {
    version,
    primary: makeAsset(normalizedSnap, tar),
    portable: null,
    arm64: armTar ? makeAsset(normalizedSnap, armTar) : null,
    hasWinInstaller: false,
    kind: "tar",
  };
}

let current: ReleaseSnapshot = initial;
let fetched = false;
const listeners = new Set<() => void>();
const emit = () => listeners.forEach((l) => l());
const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => {
    listeners.delete(l);
  };
};
const getSnapshot = () => current;
const getServerSnapshot = () => initial;

// Dynamically checks the latest GitHub Release on the client (non-mirror builds only) so newly
// published assets appear immediately without waiting for a site rebuild.
export function useRelease(): ReleaseSnapshot {
  const snap = useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);
  useEffect(() => {
    if (isMirror || fetched) return;
    fetched = true;
    const ctrl = new AbortController();
    const timer = window.setTimeout(() => ctrl.abort(), 6000);
    fetch("https://api.github.com/repos/woodfishhhh/obituary/releases/latest", {
      headers: { Accept: "application/vnd.github+json" },
      signal: ctrl.signal,
    })
      .then((res) => (res.ok ? res.json() : null))
      .then((data: { tag_name?: string; assets?: { name?: string; browser_download_url?: string }[] } | null) => {
        if (!data?.tag_name || !Array.isArray(data.assets)) return;
        const ver = normalizeVersion(data.tag_name);
        const assets: string[] = [];
        const directUrls: Record<string, string> = {};
        for (const a of data.assets) {
          if (typeof a?.name === "string" && a.name) {
            assets.push(a.name);
            const cleanDirect = validDirectUrl(a.browser_download_url);
            if (cleanDirect) {
              directUrls[a.name] = cleanDirect;
            }
          }
        }
        if (ver && assets.length > 0) {
          current = { version: ver, assets, directUrls };
          emit();
        }
      })
      .catch(() => {
        // Offline or rate-limited: keep the verified build-time fallback.
      })
      .finally(() => window.clearTimeout(timer));
    return () => {
      window.clearTimeout(timer);
      ctrl.abort();
    };
  }, []);
  return snap;
}

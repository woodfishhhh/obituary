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
  `obituary_${fallbackVersion}_darwin_amd64.tar.gz`,
  `obituary_${fallbackVersion}_darwin_arm64.tar.gz`,
  `obituary_${fallbackVersion}_darwin_universal.dmg`,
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

const githubAssetUrl = (ver: string, name: string) => `${urls.repo}/releases/download/v${ver}/${name}`;
const mirrorAssetUrl = (ver: string, name: string) => `${urls.machine}download/v${ver}/${name}`;

function makeAsset(snap: ReleaseSnapshot, name: string): ReleaseAsset {
  const mirrorUrl = mirrorAssetUrl(snap.version, name);
  const url = isMirror ? mirrorUrl : (snap.directUrls?.[name] ?? githubAssetUrl(snap.version, name));
  return { name, url, mirrorUrl };
}

function findAsset(assets: readonly string[], patterns: readonly RegExp[]): string | undefined {
  for (const p of patterns) {
    const hit = assets.find((n) => p.test(n));
    if (hit) return hit;
  }
  return undefined;
}

export function resolveDownload(snap: ReleaseSnapshot, os: Os): OsDownload {
  const { assets, version } = snap;
  if (os === "windows") {
    const exe = findAsset(assets, [/^FileTomb-Setup-.*windows-amd64\.exe$/i, /setup.*\.exe$/i]);
    const x64Zip = findAsset(assets, [/windows_amd64\.zip$/i]) ?? `obituary_${version}_windows_amd64.zip`;
    const armZip = findAsset(assets, [/windows_arm64\.zip$/i]);
    if (exe) {
      return {
        version,
        primary: makeAsset(snap, exe),
        portable: makeAsset(snap, x64Zip),
        arm64: armZip ? makeAsset(snap, armZip) : null,
        hasWinInstaller: true,
        kind: "exe",
      };
    }
    return {
      version,
      primary: makeAsset(snap, x64Zip),
      portable: null,
      arm64: armZip ? makeAsset(snap, armZip) : null,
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
        primary: makeAsset(snap, dmg),
        portable: null,
        arm64: armTar ? makeAsset(snap, armTar) : null,
        hasWinInstaller: false,
        kind: "dmg",
      };
    }
    const tar = armTar ?? `obituary_${version}_darwin_arm64.tar.gz`;
    return {
      version,
      primary: makeAsset(snap, tar),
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
      primary: makeAsset(snap, deb),
      portable: x64Tar ? makeAsset(snap, x64Tar) : null,
      arm64: armTar ? makeAsset(snap, armTar) : null,
      hasWinInstaller: false,
      kind: "deb",
    };
  }
  const tar = x64Tar ?? `obituary_${version}_linux_amd64.tar.gz`;
  return {
    version,
    primary: makeAsset(snap, tar),
    portable: null,
    arm64: armTar ? makeAsset(snap, armTar) : null,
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

// Dynamically checks the latest GitHub Release on the client (non-mirror builds only) so when
// v2.1.0 publishes FileTomb-Setup-*-windows-amd64.exe, the download button upgrades seamlessly
// without ever serving a 404 before release.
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
        const ver = data.tag_name.replace(/^v/i, "");
        const assets: string[] = [];
        const directUrls: Record<string, string> = {};
        for (const a of data.assets) {
          if (typeof a?.name === "string" && a.name) {
            assets.push(a.name);
            if (typeof a.browser_download_url === "string" && a.browser_download_url.startsWith("https://")) {
              directUrls[a.name] = a.browser_download_url;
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

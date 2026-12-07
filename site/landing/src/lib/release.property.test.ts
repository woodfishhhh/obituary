import { describe, expect, it } from "vitest";
import fc from "fast-check";
import type { Os } from "@/copy";
import { resolveDownload, type ReleaseAsset, type ReleaseSnapshot } from "./release";

function assertValidAsset(asset: ReleaseAsset) {
  expect(asset.name.length).toBeGreaterThan(0);
  expect(asset.url).toMatch(/^https:\/\//);
  expect(asset.mirrorUrl).toMatch(/^https:\/\/cn\.obituary\.woodfish\.site\/download\/v[^/]+\/[^/]+$/);
  // No double slashes in path portion of either URL
  expect(asset.url.replace(/^https:\/\//, "")).not.toContain("//");
  expect(asset.mirrorUrl.replace(/^https:\/\//, "")).not.toContain("//");
  // Never double-v prefix like /download/vv2.4.0/
  expect(asset.url).not.toMatch(/\/vv\d/);
  expect(asset.mirrorUrl).not.toMatch(/\/vv\d/);
}

describe("lib/release cross-OS asset resolution property invariants", () => {
  it("Property: resolveDownload never yields empty URLs, double slashes, or double-v prefixes across arbitrary snapshots & OSes", () => {
    const versionArb = fc.constantFrom("2.4.0", "v2.4.0", "2.5.1", "v3.0.0", " 2.4.0 ", "");
    const assetNameArb = fc.constantFrom(
      "FileTomb-Setup-2.4.0-windows-amd64.exe",
      "obituary_2.4.0_windows_amd64.zip",
      "obituary_2.4.0_windows_arm64.zip",
      "FileTomb-2.4.0-darwin-universal.dmg",
      "obituary_2.4.0_darwin_arm64.tar.gz",
      "obituary_2.4.0_linux_amd64.deb",
      "obituary_2.4.0_linux_amd64.tar.gz",
      "obituary_2.4.0_linux_arm64.tar.gz",
      "/obituary_2.4.0_windows_amd64.zip",
      "checksums.txt",
    );
    const osArb = fc.constantFrom<Os>("windows", "macos", "linux");
    const directUrlArb = fc.dictionary(
      assetNameArb,
      fc.constantFrom("", "   ", "https://github.com/woodfishhhh/obituary/releases/download/v2.4.0/FileTomb-Setup-2.4.0-windows-amd64.exe"),
    );

    fc.assert(
      fc.property(versionArb, fc.array(assetNameArb, { maxLength: 10 }), directUrlArb, osArb, (version, assets, directUrls, os) => {
        const snap: ReleaseSnapshot = { version, assets, directUrls };
        const dl = resolveDownload(snap, os);
        expect(dl.version.length).toBeGreaterThan(0);
        expect(dl.version).not.toMatch(/^v/i);
        assertValidAsset(dl.primary);
        if (dl.portable) assertValidAsset(dl.portable);
        if (dl.arm64) assertValidAsset(dl.arm64);
      }),
      { numRuns: 200 },
    );
  });
});

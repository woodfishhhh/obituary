import { describe, expect, it } from "vitest";
import fc from "fast-check";
import type { Os } from "@/copy";
import { resolveDownload, type ReleaseAsset, type ReleaseSnapshot } from "./release";

function assertValidAsset(asset: ReleaseAsset) {
  expect(asset.name.length).toBeGreaterThan(0);
  expect(asset.name).not.toContain("/");
  expect(asset.name).not.toContain("\\");

  for (const rawUrl of [asset.url, asset.mirrorUrl]) {
    const parsed = new URL(rawUrl);
    expect(parsed.protocol).toBe("https:");
    expect(parsed.hostname.length).toBeGreaterThan(0);
    expect(parsed.pathname.length).toBeGreaterThan(1);
    expect(parsed.pathname).not.toContain("//");
    expect(parsed.pathname).not.toMatch(/\/vv\d/i);
  }
  expect(asset.mirrorUrl).toMatch(/^https:\/\/cn\.obituary\.woodfish\.site\/download\/v[^/]+\/[^/]+$/);
}

describe("lib/release cross-OS asset resolution property invariants", () => {
  it("Counterexamples: strips slash-prefixed versions, internal asset slashes, and bare https:// directUrls", () => {
    const slashVer = resolveDownload({ version: "/v3.0.0", assets: [] }, "windows");
    expect(slashVer.version).toBe("3.0.0");
    assertValidAsset(slashVer.primary);

    const doubleVVer = resolveDownload({ version: "v/v3.0.0", assets: [] }, "windows");
    expect(doubleVVer.version).toBe("3.0.0");
    assertValidAsset(doubleVVer.primary);

    const nestedAsset = resolveDownload({ version: "2.4.0", assets: ["a//windows_amd64.zip"] }, "windows");
    expect(nestedAsset.primary.name).toBe("windows_amd64.zip");
    assertValidAsset(nestedAsset.primary);

    const bareHttps = resolveDownload(
      {
        version: "2.4.0",
        assets: ["FileTomb-Setup-2.4.0-windows-amd64.exe"],
        directUrls: { "FileTomb-Setup-2.4.0-windows-amd64.exe": "https://" },
      },
      "windows",
    );
    assertValidAsset(bareHttps.primary);
    expect(bareHttps.primary.url).not.toBe("https://");
  });

  it("Property: resolveDownload never yields empty URLs, double slashes, bare hosts, or double-v prefixes across adversarial snapshots & OSes", () => {
    const knownVersionArb = fc.constantFrom(
      "2.4.0",
      "v2.4.0",
      "/v3.0.0",
      "v/v3.0.0",
      "///v/V3.0.0",
      "../v2.5.1",
      "vvv",
      "...",
      " 2.4.0 ",
      "",
    );
    const versionArb = fc.oneof(knownVersionArb, fc.string());

    const knownAssetArb = fc.constantFrom(
      "FileTomb-Setup-2.4.0-windows-amd64.exe",
      "obituary_2.4.0_windows_amd64.zip",
      "obituary_2.4.0_windows_arm64.zip",
      "FileTomb-2.4.0-darwin-universal.dmg",
      "obituary_2.4.0_darwin_arm64.tar.gz",
      "obituary_2.4.0_linux_amd64.deb",
      "obituary_2.4.0_linux_amd64.tar.gz",
      "obituary_2.4.0_linux_arm64.tar.gz",
      "/obituary_2.4.0_windows_amd64.zip",
      "a//windows_amd64.zip",
      "../nested//FileTomb-Setup-2.4.0-windows-amd64.exe",
      "///",
      "checksums.txt",
    );
    const assetNameArb = fc.oneof(knownAssetArb, fc.string());

    const osArb = fc.constantFrom<Os>("windows", "macos", "linux");
    const directUrlValArb = fc.oneof(
      fc.constantFrom(
        "",
        "   ",
        "https://",
        "https:///",
        "https://example.com",
        "https://example.com//a.exe",
        "https://example.com/download/vv3.0.0/a.exe",
        "http://insecure.example/a.exe",
        "https://github.com/woodfishhhh/obituary/releases/download/v2.4.0/FileTomb-Setup-2.4.0-windows-amd64.exe",
      ),
      fc.string(),
    );
    const directUrlArb = fc.dictionary(assetNameArb, directUrlValArb);

    fc.assert(
      fc.property(versionArb, fc.array(assetNameArb, { maxLength: 10 }), directUrlArb, osArb, (version, assets, directUrls, os) => {
        const snap: ReleaseSnapshot = { version, assets, directUrls };
        const dl = resolveDownload(snap, os);
        expect(dl.version.length).toBeGreaterThan(0);
        expect(dl.version).not.toMatch(/^v/i);
        expect(dl.version).not.toContain("/");
        assertValidAsset(dl.primary);
        if (dl.portable) assertValidAsset(dl.portable);
        if (dl.arm64) assertValidAsset(dl.arm64);
      }),
      { numRuns: 300 },
    );
  });
});

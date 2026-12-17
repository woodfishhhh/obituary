import assert from "node:assert/strict";
import { test } from "node:test";
import { bytes, parseSizeUnit, setSizeUnit } from "./bytes.ts";

test("bytes defaults to decimal SI units matching Go sizeunit.Format", () => {
  setSizeUnit("mb");
  assert.equal(bytes(-10), "0 B");
  assert.equal(bytes(0), "0 B");
  assert.equal(bytes(999), "999 B");
  assert.equal(bytes(1000), "1.0 KB");
  assert.equal(bytes(1500), "1.5 KB");
  assert.equal(bytes(999_949), "999.9 KB");
  assert.equal(bytes(999_950), "1.0 MB");
  assert.equal(bytes(540_500_000), "540.5 MB");
  assert.equal(bytes(5_000_000_000), "5.0 GB");
  assert.equal(bytes(3 * 1000 ** 4), "3.0 TB");
});

test("bytes switches cleanly to binary IEC MiB units", () => {
  try {
    setSizeUnit("mib");
    assert.equal(bytes(1023), "1023 B");
    assert.equal(bytes(1024), "1.0 KiB");
    assert.equal(bytes(1536), "1.5 KiB");
    assert.equal(bytes(1048524), "1023.9 KiB");
    assert.equal(bytes(1048525), "1.0 MiB");
    assert.equal(bytes(566_755_328), "540.5 MiB");
    assert.equal(bytes(5 * 1024 ** 3), "5.0 GiB");
    assert.equal(bytes(3 * 1024 ** 4), "3.0 TiB");
  } finally {
    setSizeUnit("mb");
  }
  assert.equal(parseSizeUnit("decimal"), "mb");
  assert.equal(parseSizeUnit("binary"), "mib");
  assert.equal(parseSizeUnit("invalid"), null);
});

import assert from "node:assert/strict";
import { test } from "node:test";
import { en } from "./i18n/en.ts";
import { ja } from "./i18n/ja.ts";
import { zh } from "./i18n/zh-CN.ts";
import { zhTW } from "./i18n/zh-TW.ts";
import { fromTag, normalizePlatform, toTag } from "./i18n/index.ts";

test("calendar metadata keeps a visible separator after the source", () => {
  assert.equal(en["cal.meta"]("Manual", "24 hours"), "Manual,\u00a0lifespan 24 hours");
  assert.equal(zh["cal.meta"]("手动", "24 小时"), "手动，寿命 24 小时");
  assert.equal(zhTW["cal.meta"]("手動", "24 小時"), "手動，壽命 24 小時");
  assert.equal(ja["cal.meta"]("手動", "24時間"), "手動、寿命 24時間");
});

test("all four message tables share the exact same key set, value kinds, and calendar batch copy", () => {
  const baseKeys = Object.keys(zh).sort();
  for (const [name, table] of [["en", en], ["zh-TW", zhTW], ["ja", ja]] as const) {
    assert.deepEqual(Object.keys(table).sort(), baseKeys, `${name} keys differ from zh-CN`);
    for (const key of baseKeys) {
      const k = key as keyof typeof zh;
      assert.equal(typeof table[k], typeof zh[k], `${name}.${key} kind mismatch`);
      if (typeof table[k] === "string" && (zh[k] as string).length > 0 && !(name === "en" && key === "tn.dueSmall")) {
        assert.ok((table[k] as string).trim().length > 0, `${name}.${key} must not be blank`);
      }
      if (typeof table[k] === "function" && typeof zh[k] === "function") {
        assert.equal((table[k] as (...args: never[]) => string).length <= (zh[k] as (...args: never[]) => string).length, true, `${name}.${key} arity exceeds zh-CN`);
      }
    }
  }
  assert.equal(zh["cal.buriedToast"](3), "已将 3 项移入墓地");
  assert.equal(en["cal.buriedToast"](1), "Moved 1 item to the graveyard");
  assert.equal(en["cal.buriedToast"](3), "Moved 3 items to the graveyard");
  assert.equal(zh["ask.buryNow"](12), "确定将选中的 12 项立即移入墓地吗？");
  assert.equal(en["ask.buryNow"](12), "Move these 12 items to the graveyard now?");
  assert.equal(zh["dec.allLineBurialBatch"](9, "D:\\dl", 3), "#9  D:\\dl（3 项立即移入墓地）");
  assert.equal(en["dec.allLineBurialBatch"](9, "D:\\dl", 3), "#9  D:\\dl (3 items move to graveyard now)");
  assert.equal(zh["dec.aggregateSummaryItems"](3, 5, "1 KiB"), "3 项 · 5 个文件 · 1 KiB");
  assert.equal(en["dec.aggregateSummaryItems"](3, 5, "1 KiB"), "3 items · 5 files · 1 KiB");
});

test("BCP 47 language tags normalize across zh-CN, zh-TW, ja, and en", () => {
  for (const [raw, want] of [
    ["zh-CN", "zh"],
    ["zh-Hans", "zh"],
    ["zh-Hans-CN", "zh"],
    ["zh_CN", "zh"],
    ["zh-TW", "zh-TW"],
    ["zh-HK", "zh-TW"],
    ["zh-MO", "zh-TW"],
    ["zh-Hant", "zh-TW"],
    ["ZH-Hant-TW", "zh-TW"],
    ["ja", "ja"],
    ["ja-JP", "ja"],
    ["ja_JP", "ja"],
    ["en", "en"],
    ["en-US", "en"],
    ["fr-FR", null],
    ["", null],
  ] as const) {
    assert.equal(fromTag(raw), want, `fromTag(${raw})`);
  }
  assert.equal(toTag("zh"), "zh-CN");
  assert.equal(toTag("zh-TW"), "zh-TW");
  assert.equal(toTag("ja"), "ja");
  assert.equal(toTag("en"), "en");
});

test("macOS platform copy across all four languages contains zero Windows terminology leaks", () => {
  assert.equal(normalizePlatform("darwin"), "darwin");
  assert.equal(normalizePlatform("linux"), "linux");
  assert.equal(normalizePlatform("windows"), "windows");
  assert.equal(normalizePlatform(undefined), "windows");

  const forbidden = /资源管理器|注册表|显示更多选项|檔案總管|登錄機碼|顯示更多選項|エクスプローラー|レジストリ|その他のオプションを表示|\bExplorer\b|\bregistry\b|Show more options|desktop\.ini/i;
  const macKeys = [
    "showInFolderMac",
    "up.quietAllMac",
    "nt.quietAllMac",
    "vg.noLitAllMac",
    "cal.upQuietTextMac",
    "set.section.contextMenuMac",
    "set.action.contextMenuMac",
    "set.menuDescMac",
    "onb.menu.optionDescMac",
    "onb.menu.readyMac",
    "onb.desktop.safeMac",
    "rec.finderTitle",
    "rec.finderHint",
    "rec.finderOwnedNote",
    "rec.finderFallbackOwned",
    "rec.ask.dismissFinder",
    "upd.cliLinkTitle",
    "upd.cliLinkDesc",
    "health.banner.appBundleLocation",
    "health.banner.loginItemDisabled",
    "health.btn.openLoginItems",
    "health.issue.bundle.title",
    "health.issue.bundle.desc",
    "health.issue.bundle.translocationDesc",
    "health.issue.daemon.loginItemTitle",
    "health.issue.daemon.loginItemDesc",
    "health.issue.autostart.loginItemTitle",
    "health.issue.autostart.loginItemDesc",
  ] as const;

  for (const [name, table] of [["zh-CN", zh], ["en", en], ["zh-TW", zhTW], ["ja", ja]] as const) {
    for (const key of macKeys) {
      assert.equal(forbidden.test(table[key]), false, `${name}.${key} leaked Windows term: ${table[key]}`);
    }
    assert.equal(forbidden.test(table["rec.finderReason"](3)), false, `${name}.rec.finderReason leaked Windows term`);
    assert.equal(forbidden.test(table["rec.ask.dismissFinderBody"]("/Users/demo/Desktop", 2)), false, `${name}.rec.ask.dismissFinderBody leaked Windows term`);
    assert.equal(forbidden.test(table["rec.ask.dismissFinderBody"]("/Users/demo/Desktop", 0)), false, `${name}.rec.ask.dismissFinderBody(0) leaked Windows term`);
  }
});

// 多语言词典完整性与语言规范化测试（覆盖 zh-CN / zh-TW / ja / en）
import assert from "node:assert/strict";
import fs from "node:fs";
import vm from "node:vm";
import ts from "typescript";

function loadTsModule(relPath, mockRequire = () => ({})) {
  const src = fs.readFileSync(new URL(relPath, import.meta.url), "utf8");
  const out = ts.transpileModule(src, {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2020,
      jsx: ts.JsxEmit.React,
    },
  }).outputText;
  const module = { exports: {} };
  vm.runInNewContext(out, {
    module,
    exports: module.exports,
    require: mockRequire,
  });
  return module.exports;
}

function flatten(obj, prefix = "") {
  const out = {};
  for (const [k, v] of Object.entries(obj || {})) {
    const key = prefix ? `${prefix}.${k}` : k;
    if (v && typeof v === "object" && !Array.isArray(v)) {
      Object.assign(out, flatten(v, key));
    } else {
      out[key] = v;
    }
  }
  return out;
}

function extractPlaceholders(str) {
  const matches = String(str).match(/\{\{?\w+\}?\}/g) || [];
  return [...new Set(matches)].sort();
}

const zhCN = loadTsModule("../src/lib/i18n/locales/zh-CN.ts").default;
const zhTW = loadTsModule("../src/lib/i18n/locales/zh-TW.ts").default;
const ja = loadTsModule("../src/lib/i18n/locales/ja.ts").default;
const en = loadTsModule("../src/lib/i18n/locales/en.ts").default;

const locales = { "zh-CN": zhCN, "zh-TW": zhTW, ja, en };
const flattened = Object.fromEntries(
  Object.entries(locales).map(([code, dict]) => [code, flatten(dict)])
);

const baseKeys = Object.keys(flattened["zh-CN"]).sort();
assert.ok(baseKeys.length > 1300, `expected >1300 keys, got ${baseKeys.length}`);

// 允许空字符串的个别语言单位（如英文/日文前缀页码）
const ALLOW_EMPTY = new Set(["statsBar.unit", "stats.page", "stats.pageSuffix", "continueReading.chapterUnit"]);

for (const [code, map] of Object.entries(flattened)) {
  const keys = Object.keys(map).sort();
  const missing = baseKeys.filter((k) => !(k in map));
  const extra = keys.filter((k) => !(k in flattened["zh-CN"]));
  assert.deepEqual(missing, [], `[${code}] missing keys: ${missing.slice(0, 10).join(", ")}`);
  assert.deepEqual(extra, [], `[${code}] extra keys: ${extra.slice(0, 10).join(", ")}`);

  for (const key of baseKeys) {
    const val = map[key];
    assert.equal(typeof val, "string", `[${code}] ${key} must be string`);
    if (!ALLOW_EMPTY.has(key)) {
      assert.ok(val.trim().length > 0, `[${code}] ${key} must not be empty`);
    }
    const basePh = extractPlaceholders(flattened["zh-CN"][key]);
    const currPh = extractPlaceholders(val);
    assert.deepEqual(currPh, basePh, `[${code}] placeholder mismatch at ${key}: ${currPh} vs ${basePh}`);
  }
}

// 检查 zh-TW 是否残留常见纯简体专用字（忽略多语种列表项与已知品牌/专有标识）
const simplifiedOnlyChars = /[体页书签阅读设历统计数据标类删图简载错误扫隐语网络宽选项个为门开关国说话请让点击显时间长电脑机动画视频听声转换导进这们发实现际处业务应该将对与给从仅无单双条边栏钮链确认编辑储备览试验权账录离线云缩滤镜压档]/;
const zhTwAllowlist = new Set(["settings.aboutI18nLanguages", "ecosystem.miniProgram.qrLabel"]);
const zhTwIssues = [];
for (const [key, val] of Object.entries(flattened["zh-TW"])) {
  if (zhTwAllowlist.has(key)) continue;
  const m = val.match(simplifiedOnlyChars);
  if (m) zhTwIssues.push(`${key}: "${val}" (matched '${m[0]}')`);
}
assert.deepEqual(zhTwIssues, [], `zh-TW contains simplified chars:\n${zhTwIssues.join("\n")}`);

// 测试 context.tsx 中的 normalizeLocale / isSupportedLocale / SUPPORTED_LOCALES
const ctx = loadTsModule("../src/lib/i18n/context.tsx", (id) => {
  if (id === "react") {
    return {
      createContext: () => ({ Provider: () => null }),
      useContext: () => ({}),
      useState: (v) => [typeof v === "function" ? v() : v, () => {}],
      useCallback: (fn) => fn,
      useEffect: () => {},
    };
  }
  if (id === "./locales/zh-CN") return { default: zhCN };
  if (id === "./locales/zh-TW") return { default: zhTW };
  if (id === "./locales/ja") return { default: ja };
  if (id === "./locales/en") return { default: en };
  throw new Error(`unexpected require: ${id}`);
});

assert.deepEqual(
  Array.from(ctx.SUPPORTED_LOCALES, (o) => o.code),
  ["zh-CN", "zh-TW", "ja", "en"]
);
assert.equal(ctx.isSupportedLocale("zh-CN"), true);
assert.equal(ctx.isSupportedLocale("zh-TW"), true);
assert.equal(ctx.isSupportedLocale("ja"), true);
assert.equal(ctx.isSupportedLocale("en"), true);
assert.equal(ctx.isSupportedLocale("fr"), false);

assert.equal(ctx.normalizeLocale("zh"), "zh-CN");
assert.equal(ctx.normalizeLocale("zh-CN"), "zh-CN");
assert.equal(ctx.normalizeLocale("zh-Hans-CN"), "zh-CN");
assert.equal(ctx.normalizeLocale("zh-TW"), "zh-TW");
assert.equal(ctx.normalizeLocale("zh_HK"), "zh-TW");
assert.equal(ctx.normalizeLocale("zh-MO"), "zh-TW");
assert.equal(ctx.normalizeLocale("zh-Hant"), "zh-TW");
assert.equal(ctx.normalizeLocale("ja"), "ja");
assert.equal(ctx.normalizeLocale("ja-JP"), "ja");
assert.equal(ctx.normalizeLocale("en"), "en");
assert.equal(ctx.normalizeLocale("en-US"), "en");
assert.equal(ctx.normalizeLocale(""), "zh-CN");

console.log(`i18n tests passed (${baseKeys.length} keys x 4 locales verified)`);

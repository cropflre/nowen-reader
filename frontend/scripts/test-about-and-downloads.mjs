import assert from "node:assert/strict";
import fs from "node:fs";
import vm from "node:vm";
import ts from "typescript";
import * as React from "react";
import * as jsxRuntime from "react/jsx-runtime";
import * as icons from "lucide-react";
import { renderToStaticMarkup } from "react-dom/server";

function loadTsModule(relativePath, dependencies = {}) {
  const source = fs.readFileSync(new URL(relativePath, import.meta.url), "utf8");
  const transpiled = ts.transpileModule(source, {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2020,
      jsx: ts.JsxEmit.ReactJSX,
    },
  }).outputText;
  const module = { exports: {} };
  vm.runInNewContext(transpiled, {
    module,
    exports: module.exports,
    require(name) {
      assert.ok(name in dependencies, `Unexpected dependency in ${relativePath}: ${name}`);
      return dependencies[name];
    },
  });
  return module.exports;
}

// 1. Verify About panel official website & official X links match nowen-note
const settingsSource = fs.readFileSync(new URL("../src/app/settings/page.tsx", import.meta.url), "utf8");

const websiteLink = settingsSource.match(/<a[\s\S]*?href="https:\/\/nowen\.cn\/"[\s\S]*?<\/a>/)?.[0];
assert.ok(websiteLink, "AboutPanel must link to official website https://nowen.cn/");
assert.ok(websiteLink.includes('target="_blank"'), "Official website link must open in a new tab");
assert.ok(websiteLink.includes('rel="noopener noreferrer"'), "Official website link must set rel=noopener noreferrer");
assert.ok(websiteLink.includes("aboutWebsite"), "Official website link must use localized aboutWebsite label");

const officialXLink = settingsSource.match(/<a[\s\S]*?href="https:\/\/x\.com\/NowenLabs"[\s\S]*?<\/a>/)?.[0];
assert.ok(officialXLink, "AboutPanel must link to official X https://x.com/NowenLabs");
assert.ok(officialXLink.includes('target="_blank"'), "Official X link must open in a new tab");
assert.ok(officialXLink.includes('rel="noopener noreferrer"'), "Official X link must set rel=noopener noreferrer");
assert.ok(officialXLink.includes("aboutOfficialX"), "Official X link must use localized aboutOfficialX label");
assert.ok(officialXLink.includes("@NowenLabs"), "Official X link must include @NowenLabs handle");
assert.ok(
  officialXLink.includes("M18.901 1.153h3.68"),
  "Official X link must render the same X SVG icon as nowen-note",
);

assert.ok(settingsSource.includes('"download"'), "Settings page must register the download tab");
assert.ok(settingsSource.includes("<DownloadPanel />"), "Settings page must render DownloadPanel");
assert.ok(settingsSource.includes("aboutContributors"), "AboutPanel must render Contributors section");
assert.ok(settingsSource.includes("GITHUB_CONTRIBUTORS_PAGE_URL"), "AboutPanel must link to GitHub contributors page");

// 2. Verify locale dictionaries define all required About & Download strings
const zhLocale = loadTsModule("../src/lib/i18n/locales/zh-CN.ts").default;
const enLocale = loadTsModule("../src/lib/i18n/locales/en.ts").default;
const zhTwLocale = loadTsModule("../src/lib/i18n/locales/zh-TW.ts").default;
const jaLocale = loadTsModule("../src/lib/i18n/locales/ja.ts").default;

assert.equal(zhLocale.settings.aboutWebsite, "Nowen 官网");
assert.equal(zhLocale.settings.aboutOfficialX, "官方 X");
assert.equal(enLocale.settings.aboutWebsite, "Nowen Website");
assert.equal(enLocale.settings.aboutOfficialX, "Official X");
assert.equal(zhTwLocale.settings.aboutWebsite, "Nowen 官網");
assert.equal(zhTwLocale.settings.aboutOfficialX, "官方 X");
assert.equal(jaLocale.settings.aboutWebsite, "Nowen公式サイト");
assert.equal(jaLocale.settings.aboutOfficialX, "公式 X");

for (const [name, locale] of [
  ["zh-CN", zhLocale],
  ["zh-TW", zhTwLocale],
  ["ja", jaLocale],
  ["en", enLocale],
]) {
  assert.ok(locale.settings?.aboutContributors?.trim(), `${name} missing settings.aboutContributors`);
  assert.ok(locale.settings?.aboutContributorsDesc?.trim(), `${name} missing settings.aboutContributorsDesc`);
  assert.ok(locale.settings?.aboutContributorsViewAll?.trim(), `${name} missing settings.aboutContributorsViewAll`);
  assert.ok(locale.download?.title?.trim(), `${name} missing download.title`);
  assert.ok(locale.download?.navTitle?.trim(), `${name} missing download.navTitle`);
  assert.ok(locale.download?.dockerTitle?.trim(), `${name} missing download.dockerTitle`);
  assert.ok(locale.download?.asset?.["android-arm64"]?.trim(), `${name} missing download.asset.android-arm64`);
  assert.ok(locale.download?.platform?.android?.trim(), `${name} missing download.platform.android`);
}

// 3. Verify release-downloads pure logic against real nowen-reader release assets
const releaseDownloads = loadTsModule("../src/lib/release-downloads.ts");

const realV131Assets = [
  {
    name: "android-signing-cert.sha256",
    size: 65,
    contentType: "application/octet-stream",
    browserDownloadUrl: "https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/android-signing-cert.sha256",
  },
  {
    name: "nowen-reader-v1.3.1-armeabi-v7a.apk",
    size: 25656966,
    contentType: "application/vnd.android.package-archive",
    browserDownloadUrl: "https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/nowen-reader-v1.3.1-armeabi-v7a.apk",
  },
  {
    name: "nowen-reader-v1.3.1-arm64-v8a.apk",
    size: 27332566,
    contentType: "application/vnd.android.package-archive",
    browserDownloadUrl: "https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/nowen-reader-v1.3.1-arm64-v8a.apk",
  },
  {
    name: "nowen-reader-v1.3.1-x86_64.apk",
    size: 28962074,
    contentType: "application/vnd.android.package-archive",
    browserDownloadUrl: "https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/nowen-reader-v1.3.1-x86_64.apk",
  },
  {
    name: "release-info.json",
    size: 212,
    contentType: "application/json",
    browserDownloadUrl: "https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/release-info.json",
  },
  {
    name: "SHA256SUMS",
    size: 399,
    contentType: "application/octet-stream",
    browserDownloadUrl: "https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/SHA256SUMS",
  },
  {
    name: "nowen-reader-v1.3.1-fnos-signed.fpk",
    size: 1024 * 1024 * 2,
    contentType: "application/octet-stream",
    browserDownloadUrl: "https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/nowen-reader-v1.3.1-fnos-signed.fpk",
  },
];

assert.equal(releaseDownloads.isUserDownloadAsset("SHA256SUMS"), false);
assert.equal(releaseDownloads.isUserDownloadAsset("android-signing-cert.sha256"), false);
assert.equal(releaseDownloads.isUserDownloadAsset("release-info.json"), false);
assert.equal(releaseDownloads.isUserDownloadAsset("latest.yml"), false);
assert.equal(releaseDownloads.isUserDownloadAsset("nowen-reader-v1.3.1-arm64-v8a.apk"), true);
assert.equal(releaseDownloads.isUserDownloadAsset("nowen-reader-v1.3.1-fnos-signed.fpk"), true);

const grouped = releaseDownloads.groupReleaseAssets(realV131Assets);
assert.deepEqual([...grouped.keys()], ["android", "nas"]);
const androidItems = grouped.get("android");
assert.equal(androidItems.length, 3);
assert.equal(androidItems[0].category, "android-arm64");
assert.equal(androidItems[0].recommended, true);
assert.equal(androidItems[1].category, "android-armv7");
assert.equal(androidItems[2].category, "android-x86_64");
assert.equal(grouped.get("nas")[0].category, "fpk");

assert.deepEqual([...releaseDownloads.orderPlatforms(grouped, "android")], ["android", "nas"]);
assert.equal(
  releaseDownloads.resolveDownloadUrl("https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/a.apk", null),
  "https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/a.apk",
);
assert.equal(
  releaseDownloads.resolveDownloadUrl(
    "https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/a.apk",
    releaseDownloads.MIRROR_SOURCES[0],
  ),
  "https://ghproxy.net/https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/a.apk",
);
assert.equal(releaseDownloads.formatFileSize(27332566), "26.1 MB");
assert.equal(releaseDownloads.detectCurrentPlatform("Mozilla/5.0 (Linux; Android 15)"), "android");
assert.equal(releaseDownloads.detectCurrentPlatform("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"), "macos");

// 4. Verify DownloadPanel renders cleanly
const { DownloadPanel } = loadTsModule("../src/components/settings/DownloadPanel.tsx", {
  react: React,
  "react/jsx-runtime": jsxRuntime,
  "lucide-react": icons,
  "@/api/releases": { fetchLatestRelease: () => new Promise(() => {}) },
  "@/lib/clipboard": { copyText: async () => {} },
  "@/lib/i18n": { useTranslation: () => zhLocale },
  "@/lib/release-downloads": releaseDownloads,
});

const html = renderToStaticMarkup(React.createElement(DownloadPanel));
assert.ok(html.includes("客户端下载"), "DownloadPanel should render localized heading");
assert.ok(html.includes("GitHub 官方"), "DownloadPanel should render GitHub direct source pill");
assert.ok(html.includes("ghproxy.net"), "DownloadPanel should render mirror source pills");
assert.ok(html.includes("https://github.com/cropflre/nowen-reader/releases/latest"), "DownloadPanel should link to nowen-reader releases");
assert.ok(html.includes("Docker 一键部署"), "DownloadPanel should render Docker quick deployment section");
assert.ok(html.includes("cropflre/nowen-reader:latest"), "DownloadPanel should include nowen-reader Docker image");
assert.ok(html.includes("6680:3000"), "DownloadPanel should map port 6680:3000");

// 5. Verify fetchLatestRelease falls back to direct GitHub API when backend returns 404 or unavailable
const githubPayload = {
  tag_name: "v1.3.1",
  name: "v1.3.1",
  html_url: "https://github.com/cropflre/nowen-reader/releases/tag/v1.3.1",
  published_at: "2026-12-19T14:56:37Z",
  prerelease: false,
  draft: false,
  assets: [
    {
      name: "nowen-reader-v1.3.1-arm64-v8a.apk",
      size: 27332566,
      content_type: "application/vnd.android.package-archive",
      browser_download_url: "https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/nowen-reader-v1.3.1-arm64-v8a.apk",
    },
  ],
};

function loadReleasesApi(apiGet, mockFetch) {
  const source = fs.readFileSync(new URL("../src/api/releases.ts", import.meta.url), "utf8");
  const transpiled = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
  }).outputText;
  const module = { exports: {} };
  vm.runInNewContext(transpiled, {
    module,
    exports: module.exports,
    fetch: mockFetch,
    require(name) {
      if (name === "@/lib/apiClient") return { apiClient: { get: apiGet } };
      if (name === "@/lib/base-path") return { apiPath: (p) => p };
      throw new Error(`Unexpected dependency: ${name}`);
    },
  });
  return module.exports;
}

{
  let directHits = 0;
  const { fetchLatestRelease } = loadReleasesApi(
    async () => {
      throw { status: 404, message: "endpoint not found" };
    },
    async (url) => {
      directHits += 1;
      assert.equal(url, "https://api.github.com/repos/cropflre/nowen-reader/releases/latest");
      return { ok: true, status: 200, json: async () => githubPayload };
    },
  );
  const res = await fetchLatestRelease();
  assert.equal(directHits, 1, "Should fall back to direct GitHub API when backend returns 404");
  assert.equal(res.available, true);
  assert.equal(res.version, "1.3.1");
  assert.equal(res.assets.length, 1);
}

{
  let directHits = 0;
  const { fetchLatestRelease } = loadReleasesApi(
    async () => ({ available: true, tag: "v1.3.1", version: "1.3.1", name: "v1.3.1", htmlUrl: "", publishedAt: "", prerelease: false, draft: false, assets: [] }),
    async () => {
      directHits += 1;
      throw new Error("should not call direct GitHub API when backend succeeds");
    },
  );
  const res = await fetchLatestRelease();
  assert.equal(directHits, 0);
  assert.equal(res.available, true);
}

// 6. Verify fetchContributors falls back from backend 404 -> direct GitHub -> built-in seed
{
  const { fetchContributors } = loadReleasesApi(
    async () => {
      throw { status: 404, message: "endpoint not found" };
    },
    async (url) => {
      assert.equal(url, "https://api.github.com/repos/cropflre/nowen-reader/contributors?per_page=30");
      return {
        ok: true,
        status: 200,
        json: async () => [
          { login: "cropflre", avatar_url: "https://avatars.githubusercontent.com/u/21305704?v=4", html_url: "https://github.com/cropflre", type: "User", contributions: 695 },
          { login: "dependabot[bot]", avatar_url: "", html_url: "", type: "Bot", contributions: 3 },
          { login: "zoffyultraman", avatar_url: "https://avatars.githubusercontent.com/u/18696463?v=4", html_url: "https://github.com/zoffyultraman", type: "User", contributions: 181 },
        ],
      };
    },
  );
  const list = await fetchContributors();
  assert.equal(list.length, 2, "Bot accounts should be filtered out");
  assert.equal(list[0].login, "cropflre");
  assert.equal(list[0].contributions, 695);
  assert.equal(list[1].login, "zoffyultraman");
}

{
  const { fetchContributors } = loadReleasesApi(
    async () => {
      throw new Error("offline");
    },
    async () => {
      throw new Error("offline");
    },
  );
  const list = await fetchContributors();
  assert.ok(list.length >= 2, "Offline fallback should return core contributors");
  assert.equal(list[0].login, "cropflre");
}

console.log("About official links & DownloadPanel tests passed.");

// 听书神经语音 Web 端辅助函数测试：跨端角色哈希、多角色选音、本地偏好容错、清单请求参数。
import assert from "node:assert/strict";
import fs from "node:fs";
import vm from "node:vm";
import ts from "typescript";

const source = ts.transpileModule(fs.readFileSync(new URL("../src/lib/tts-api.ts", import.meta.url), "utf8"), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
}).outputText;

function loadModule({ storage = {}, fetchImpl } = {}) {
  const module = { exports: {} };
  const localStorage = {
    getItem: (key) => (key in storage ? storage[key] : null),
    setItem: (key, value) => {
      storage[key] = String(value);
    },
    removeItem: (key) => {
      delete storage[key];
    },
  };
  const events = [];
  const window = {
    dispatchEvent: (event) => events.push(event),
  };
  vm.runInNewContext(source, {
    module,
    exports: module.exports,
    require: (name) => {
      if (name === "@/lib/base-path") return { apiPath: (path) => `/base${path}` };
      throw new Error(`unexpected import ${name}`);
    },
    TextEncoder,
    URLSearchParams,
    AbortController,
    setTimeout,
    clearTimeout,
    CustomEvent: class CustomEvent {
      constructor(type, init) {
        this.type = type;
        this.detail = init?.detail;
      }
    },
    localStorage,
    window,
    fetch: fetchImpl ?? (() => Promise.reject(new Error("offline"))),
    Promise,
    Error,
    JSON,
    Math,
    Date,
  });
  return { api: module.exports, storage, events };
}

const { api } = loadModule();

// 1. 跨端角色哈希：与 Go service.SpeakerHash、Flutter audioBookSpeakerHash 相同的 FNV-1a 32 位向量
for (const [input, expected] of [
  ["", 0x811c9dc5],
  ["a", 0xe40c292c],
  ["foobar", 0xbf9cf968],
  ["林舟", 0xfaf276eb],
]) {
  assert.equal(api.speakerHash(input), expected, `speakerHash(${JSON.stringify(input)})`);
}
assert.equal(api.speakerHash("  FooBar "), api.speakerHash("foobar"), "speakerHash trims and lowercases");

// 2. 性别与角色推断（与 Go NormalizeAudiobookGender 一致）
assert.equal(api.normalizeGender("男"), "male");
assert.equal(api.normalizeGender(" Female "), "female");
assert.equal(api.normalizeGender("unknown"), "");
assert.equal(api.inferVoiceRole({ voiceRole: "thought" }), "thought");
assert.equal(api.inferVoiceRole({ type: "dialogue", gender: "女" }), "female");
assert.equal(api.inferVoiceRole({ type: "dialogue", gender: "" }), "narrator", "dialogue without gender falls back to narrator");
assert.equal(api.inferVoiceRole({ type: "system" }), "system");
assert.equal(api.inferVoiceRole({}), "narrator");

// 3. 浏览器朗读的多角色选音：同一角色稳定落在同一音色，池为空回落旁白
const voice = (name, lang = "zh-CN", isDefault = false) => ({ name, voiceURI: name, lang, default: isDefault });
const voices = [
  voice("Google US English", "en-US", true),
  voice("Microsoft Xiaoxiao Online (Natural) - Chinese (Mainland)"),
  voice("Microsoft Yunxi Online (Natural) - Chinese (Mainland)"),
  voice("Microsoft Yunjian Online (Natural) - Chinese (Mainland)"),
  voice("Microsoft Xiaoyi Online (Natural) - Chinese (Mainland)"),
];
assert.equal(api.pickBrowserVoice(voices, "narrator", "").name, voices[1].name, "narrator uses the first zh voice");
const males = [voices[2], voices[3]];
const linZhou = api.pickBrowserVoice(voices, "male", "林舟");
assert.equal(linZhou.name, males[0xfaf276eb % 2].name, "male speaker indexed by speakerHash % pool size");
assert.equal(api.pickBrowserVoice(voices, "male", " 林舟 ").name, linZhou.name, "same speaker keeps the same voice");
assert.ok(/Xiao/.test(api.pickBrowserVoice(voices, "female", "苏晴").name), "female pool only holds female voices");
assert.equal(api.pickBrowserVoice([voices[0], voices[1]], "male", "林舟").name, voices[1].name, "empty pool falls back to narrator");
assert.equal(api.pickBrowserVoice([voices[0]], "narrator", ""), null, "no Chinese voice → null (browser default)");

// 3b. 角色表序号 castIndex：按出场顺序轮转系统音色，轮完一圈换音高；没有男声时借旁白并压低音高
{
  const profile = (role, speaker, castIndex) => api.pickBrowserVoiceProfile(voices, role, speaker, castIndex);
  const first = profile("male", "张三", 0);
  const second = profile("male", "李四", 1);
  const third = profile("male", "王五", 2);
  assert.equal(first.voice.name, males[0].name, "castIndex 0 → first male voice");
  assert.equal(second.voice.name, males[1].name, "castIndex 1 → second male voice");
  assert.equal(first.pitch, 1);
  assert.equal(second.pitch, 1, "the first round keeps the natural pitch");
  assert.equal(third.voice.name, males[0].name, "castIndex wraps around the system voices");
  assert.notEqual(third.pitch, first.pitch, "…but the next round uses a different pitch");
  const signatures = new Set([0, 1, 2, 3, 4, 5].map((i) => `${profile("male", `角色${i}`, i).voice.name}@${profile("male", "", i).pitch}`));
  assert.equal(signatures.size, 6, "the first 6 male roles sound different with only 2 male voices");
  assert.equal(
    profile("male", "林舟", -1).voice.name,
    api.pickBrowserVoice(voices, "male", "林舟").name,
    "without castIndex the speaker hash still picks the voice",
  );
  assert.equal(profile("narrator", "", 3).pitch, 1, "narrator ignores castIndex");
  assert.equal(profile("thought", "", -1).pitch, 0.95);
  const borrowed = api.pickBrowserVoiceProfile([voices[0], voices[1]], "male", "张三", 0);
  assert.equal(borrowed.voice.name, voices[1].name, "no male voice → borrow the narrator voice");
  assert.ok(borrowed.pitch < 0.8, `borrowed male voice is pitched down, got ${borrowed.pitch}`);
  const borrowedFemale = api.pickBrowserVoiceProfile([voices[0], voices[2]], "female", "苏晴", 0);
  assert.ok(borrowedFemale.pitch > 1.1, `borrowed female voice is pitched up, got ${borrowedFemale.pitch}`);
}

// 4. 本地偏好：缺省值、旧版 textReaderAiTts 迁移、脏数据容错、保存后广播事件
assert.deepEqual({ ...api.loadWebTtsPreferences() }, { engine: "auto", aiScript: false, multiVoice: true, voice: "" });
{
  const { api: migrated } = loadModule({ storage: { textReaderAiTts: "true" } });
  assert.deepEqual({ ...migrated.loadWebTtsPreferences() }, { engine: "auto", aiScript: true, multiVoice: true, voice: "" });
  const { api: broken } = loadModule({ storage: { "nowen-tts-web-preferences-v1": "{not json" } });
  assert.deepEqual({ ...broken.loadWebTtsPreferences() }, { engine: "auto", aiScript: false, multiVoice: true, voice: "" });
  const { api: odd } = loadModule({
    storage: { "nowen-tts-web-preferences-v1": JSON.stringify({ engine: "bogus", aiScript: "yes", multiVoice: false, voice: 42 }) },
  });
  assert.deepEqual({ ...odd.loadWebTtsPreferences() }, { engine: "auto", aiScript: false, multiVoice: false, voice: "" });
}
{
  const { api: saver, storage, events } = loadModule();
  saver.saveWebTtsPreferences({ engine: "browser", aiScript: true, multiVoice: false, voice: "zh-CN-YunxiNeural" });
  assert.deepEqual({ ...saver.loadWebTtsPreferences() }, { engine: "browser", aiScript: true, multiVoice: false, voice: "zh-CN-YunxiNeural" });
  assert.ok(storage["nowen-tts-web-preferences-v1"]);
  assert.equal(storage.textReaderAiTts, "true");
  assert.equal(events[0]?.type, saver.TTS_PREFERENCES_EVENT);
}

// 5. 清单请求：BASE_PATH 由 apiPath 处理，参数与服务端契约一致
{
  const calls = [];
  const { api: client } = loadModule({
    fetchImpl: (url, init) => {
      calls.push({ url, init });
      return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve({ segments: [] }) });
    },
  });
  await client.fetchAudiobookManifest({ comicId: "a/b c", chapterIndex: 3, source: "ai", multiVoice: false, voice: "zh-CN-YunxiNeural" });
  assert.equal(
    calls[0].url,
    "/base/api/comics/a%2Fb%20c/chapter/3/audiobook/manifest?source=ai&voice=zh-CN-YunxiNeural&multiVoice=0",
  );
  await client.fetchAudiobookManifest({ comicId: "x", chapterIndex: 0 });
  assert.equal(calls[1].url, "/base/api/comics/x/chapter/0/audiobook/manifest?source=auto", "defaults: auto source, multi-voice on");
}

// 6. 错误体：code 与 message 透传给调用方（用于 409 manifest_stale 等分支）
{
  const { api: client } = loadModule({
    fetchImpl: () =>
      Promise.resolve({ ok: false, status: 409, json: () => Promise.resolve({ error: "清单已过期", code: "manifest_stale" }) }),
  });
  await assert.rejects(client.fetchAudiobookManifest({ comicId: "x", chapterIndex: 1 }), (error) => {
    assert.equal(error.status, 409);
    assert.equal(error.code, "manifest_stale");
    assert.equal(error.message, "清单已过期");
    return true;
  });
}

// 7. 服务状态：离线时返回 null，不抛错
{
  const { api: client } = loadModule();
  assert.equal(await client.fetchTtsStatus(true), null);
}

console.log("TTS helper tests passed (speaker hash, multi-voice picking, preferences, manifest requests).");

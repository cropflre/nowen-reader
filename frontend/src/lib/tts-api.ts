import { apiPath } from "@/lib/base-path";

// ============================================================
// 听书神经语音：类型、请求与本地偏好（与 docs/AUDIOBOOK_NEURAL_TTS.md 第 3、6 节一致）
// ============================================================

export type TtsVoiceRole = "narrator" | "male" | "female" | "thought" | "system";

export interface TtsCasting {
  narrator: string;
  male: string[];
  female: string[];
  thought: string;
  system: string;
}

export interface TtsStatus {
  enabled: boolean;
  canUse: boolean;
  provider: string;
  format: string;
  mimeType: string;
  defaultRate: number;
  restrictToAIUsers: boolean;
  maxTextLength: number;
  casting?: TtsCasting;
}

export interface TtsVoice {
  id: string;
  name: string;
  locale: string;
  gender: string;
  description?: string;
  roles?: string[];
}

export interface TtsVoiceList {
  provider: string;
  source: "builtin" | "remote" | "config" | string;
  voices: TtsVoice[];
  casting?: TtsCasting;
  /** 推荐的角色音色（设置页「恢复推荐音色池」）；自定义服务没有。 */
  defaultCasting?: TtsCasting;
  warning?: string;
}

export interface TtsManifestSegment {
  index: number;
  type: string;
  speaker: string;
  gender?: string;
  emotion?: string;
  text: string;
  pauseAfterMs: number;
  paragraph: number;
  voiceRole: TtsVoiceRole | string;
  voiceSlot: number;
  /**
   * 说话人在本书角色表中的序号（男、女分别从 0 起，按首次出场分配）。只有带名字的男女角色才有；
   * 浏览器朗读回退时据此在系统音色里轮转，与服务端一样让前几个同性别角色互不撞声。
   */
  castIndex?: number;
  voice?: string;
  audioKey?: string;
  /** 相对部署根、不含 BASE_PATH，用 apiPath() 请求，不要自行拼参数。 */
  audioUrl?: string;
  cached: boolean;
}

export interface TtsManifest {
  version: number;
  comicId: string;
  chapterIndex: number;
  title: string;
  contentHash: string;
  source: "ai" | "plain" | string;
  model?: string;
  recap?: string;
  tts: {
    enabled: boolean;
    provider?: string;
    format?: string;
    mimeType?: string;
    rate: number;
    multiVoice: boolean;
    casting?: TtsCasting;
  };
  segmentCount: number;
  cachedCount: number;
  segments: TtsManifestSegment[];
  warning?: string;
  generatedAt?: string;
}

export interface EdgeTtsSettings {
  casting: TtsCasting;
  pitch: number;
  volume: number;
}

export interface OpenAITtsSettings {
  preset: string;
  baseUrl: string;
  apiKey: string;
  model: string;
  format: string;
  voices: string[];
  emotionField: "" | "instructions" | "emotion" | string;
  casting: TtsCasting;
}

export interface OpenAITtsPreset {
  id: string;
  name: string;
  baseUrl: string;
  model: string;
  voices: string[] | null;
  emotionField: string;
  casting: TtsCasting;
  note?: string;
}

export interface TtsConfig {
  enabled: boolean;
  provider: "edge" | "openai" | string;
  restrictToAIUsers: boolean;
  defaultRate: number;
  cacheMaxMB: number;
  maxConcurrency: number;
  timeoutSec: number;
  edge: EdgeTtsSettings;
  openai: OpenAITtsSettings;
  /** 默认音色池版本，由服务端维护（旧版默认男声池加载时自动升级）。 */
  castingVersion?: number;
}

export interface TtsConfigResponse extends TtsConfig {
  hasApiKey: boolean;
  presets: OpenAITtsPreset[];
}

export interface TtsTestResult {
  success: boolean;
  provider?: string;
  voice?: string;
  format?: string;
  mimeType?: string;
  bytes?: number;
  latencyMs?: number;
  audio?: string;
  error?: string;
  code?: string;
}

export interface TtsCacheStats {
  entries: number;
  bytes: number;
  maxBytes: number;
}

/** 服务端错误：`{"error": "...", "code": "..."}`。 */
export class TtsApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly code: string,
  ) {
    super(message);
    this.name = "TtsApiError";
  }
}

async function readError(res: Response): Promise<TtsApiError> {
  let message = `HTTP ${res.status}`;
  let code = "";
  try {
    const data = await res.json();
    if (data && typeof data === "object") {
      message = typeof data.error === "string" && data.error ? data.error : message;
      code = typeof data.code === "string" ? data.code : "";
    }
  } catch {
    // 非 JSON 错误体
  }
  return new TtsApiError(message, res.status, code);
}

async function getJson<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(apiPath(path), init);
  if (!res.ok) throw await readError(res);
  return (await res.json()) as T;
}

// ---------- 状态（短时缓存，阅读器每次开播都会用到） ----------

let statusCache: { value: TtsStatus | null; at: number } | null = null;
let statusInflight: Promise<TtsStatus | null> | null = null;

/** `/api/tts/status`；失败（离线、未登录）返回 null。可用时缓存 2 分钟，不可用时 20 秒。 */
export function fetchTtsStatus(force = false): Promise<TtsStatus | null> {
  const now = Date.now();
  if (!force && statusCache) {
    const ttl = statusCache.value?.canUse ? 120_000 : 20_000;
    if (now - statusCache.at < ttl) return Promise.resolve(statusCache.value);
  }
  if (!force && statusInflight) return statusInflight;
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 4000);
  statusInflight = getJson<TtsStatus>("/api/tts/status", { signal: controller.signal })
    .then((value) => {
      statusCache = { value, at: Date.now() };
      return value;
    })
    .catch(() => {
      statusCache = { value: null, at: Date.now() };
      return null;
    })
    .finally(() => {
      clearTimeout(timer);
      statusInflight = null;
    });
  return statusInflight;
}

export function invalidateTtsStatus(): void {
  statusCache = null;
}

export function fetchTtsVoices(options: { provider?: string; refresh?: boolean; locale?: string } = {}): Promise<TtsVoiceList> {
  const params = new URLSearchParams();
  if (options.provider) params.set("provider", options.provider);
  if (options.refresh) params.set("refresh", "1");
  if (options.locale) params.set("locale", options.locale);
  const query = params.toString();
  return getJson<TtsVoiceList>(`/api/tts/voices${query ? `?${query}` : ""}`);
}

export interface ManifestRequest {
  comicId: string;
  chapterIndex: number;
  source?: "auto" | "ai" | "plain";
  voice?: string;
  multiVoice?: boolean;
  signal?: AbortSignal;
}

export function fetchAudiobookManifest(request: ManifestRequest): Promise<TtsManifest> {
  const params = new URLSearchParams();
  params.set("source", request.source ?? "auto");
  if (request.voice) params.set("voice", request.voice);
  if (request.multiVoice === false) params.set("multiVoice", "0");
  const path = `/api/comics/${encodeURIComponent(request.comicId)}/chapter/${request.chapterIndex}/audiobook/manifest?${params}`;
  return getJson<TtsManifest>(path, { signal: request.signal });
}

/** 用户合成（走服务端缓存）：返回音频 Blob。 */
export async function synthesizeTts(
  body: { text: string; voice?: string; role?: string; speaker?: string; gender?: string; type?: string; rate?: number; emotion?: string; format?: string },
  signal?: AbortSignal,
): Promise<Blob> {
  const res = await fetch(apiPath("/api/tts/synthesize"), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    signal,
  });
  if (!res.ok) throw await readError(res);
  return res.blob();
}

// ---------- 管理员 ----------

export function fetchTtsConfig(): Promise<TtsConfigResponse> {
  return getJson<TtsConfigResponse>("/api/tts/config");
}

/** 合并语义：未出现的字段保持原值；apiKey 为空或含 **** 时保留原 Key，clearApiKey 才会清空。 */
export async function saveTtsConfig(config: Partial<TtsConfig> & { clearApiKey?: boolean }): Promise<TtsConfigResponse> {
  const data = await getJson<{ success: boolean; config: TtsConfigResponse }>("/api/tts/config", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(config),
  });
  invalidateTtsStatus();
  return data.config;
}

/** 试听：可带未保存的配置，不走缓存。失败时也返回 `{success:false,error,code}`。 */
export async function testTtsConfig(body: { config?: Partial<TtsConfig> & { clearApiKey?: boolean }; text?: string; voice?: string }): Promise<TtsTestResult> {
  const res = await fetch(apiPath("/api/tts/test"), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  try {
    return (await res.json()) as TtsTestResult;
  } catch {
    return { success: false, error: `HTTP ${res.status}` };
  }
}

export function fetchTtsCacheStats(): Promise<TtsCacheStats> {
  return getJson<TtsCacheStats>("/api/tts/cache");
}

export async function clearTtsCache(): Promise<void> {
  await getJson<{ success: boolean }>("/api/tts/cache", { method: "DELETE" });
}

// ---------- 本地偏好（每个浏览器各自保存） ----------

export type WebTtsEngine = "auto" | "browser";

export interface WebTtsPreferences {
  /** auto：优先服务器神经语音，失败回退浏览器朗读；browser：只用浏览器朗读。 */
  engine: WebTtsEngine;
  /** 开启后调用 AI 识别章节角色/性别/情绪（每章首次生成后缓存复用），多角色配音依赖此剧本。 */
  aiScript: boolean;
  multiVoice: boolean;
  /** 覆盖旁白音色，空为服务器设置。 */
  voice: string;
}

const PREFS_KEY = "nowen-tts-web-preferences-v1";
const LEGACY_AI_TTS_KEY = "textReaderAiTts";
export const TTS_PREFERENCES_EVENT = "nowen-tts-preferences-change";

export function loadWebTtsPreferences(): WebTtsPreferences {
  const fallback: WebTtsPreferences = { engine: "auto", aiScript: false, multiVoice: true, voice: "" };
  if (typeof window === "undefined") return fallback;
  try {
    const legacyAi = localStorage.getItem(LEGACY_AI_TTS_KEY) === "true";
    const raw = localStorage.getItem(PREFS_KEY);
    if (!raw) return { ...fallback, aiScript: legacyAi };
    const data = JSON.parse(raw) as Partial<WebTtsPreferences>;
    return {
      engine: data.engine === "browser" ? "browser" : "auto",
      aiScript: typeof data.aiScript === "boolean" ? data.aiScript : legacyAi,
      multiVoice: data.multiVoice !== false,
      voice: typeof data.voice === "string" ? data.voice : "",
    };
  } catch {
    return fallback;
  }
}

export function saveWebTtsPreferences(preferences: WebTtsPreferences): void {
  try {
    localStorage.setItem(PREFS_KEY, JSON.stringify(preferences));
    localStorage.setItem(LEGACY_AI_TTS_KEY, String(preferences.aiScript));
    window.dispatchEvent(new CustomEvent(TTS_PREFERENCES_EVENT, { detail: preferences }));
  } catch {
    // 隐私模式下 localStorage 可能不可用
  }
}

// ---------- 多角色：浏览器朗读回退时也保持「同一角色同一音色」 ----------

/**
 * 跨端约定的角色哈希：FNV-1a 32 位，作用于去空白、转小写后的名字的 UTF-8 字节。
 * 必须与 Go 端 service.SpeakerHash、Flutter 端 audioBookSpeakerHash 完全一致。
 */
export function speakerHash(speaker: string): number {
  let hash = 0x811c9dc5;
  const bytes = new TextEncoder().encode(speaker.trim().toLowerCase());
  for (const byte of bytes) {
    hash ^= byte;
    hash = Math.imul(hash, 0x01000193) >>> 0;
  }
  return hash >>> 0;
}

/** 与 Go 端 NormalizeAudiobookGender 一致。 */
export function normalizeGender(gender: string | undefined): "male" | "female" | "" {
  switch ((gender ?? "").trim().toLowerCase()) {
    case "male":
    case "m":
    case "man":
    case "boy":
    case "男":
    case "男性":
    case "男声":
    case "男生":
      return "male";
    case "female":
    case "f":
    case "woman":
    case "girl":
    case "女":
    case "女性":
    case "女声":
    case "女生":
      return "female";
  }
  return "";
}

/** 服务端未给出 voiceRole 时（例如旧的 AI 剧本），按类型与性别推断角色。 */
export function inferVoiceRole(segment: { voiceRole?: string; type?: string; gender?: string }): TtsVoiceRole {
  const role = segment.voiceRole;
  if (role === "narrator" || role === "male" || role === "female" || role === "thought" || role === "system") return role;
  switch (segment.type) {
    case "dialogue": {
      const gender = normalizeGender(segment.gender);
      return gender || "narrator";
    }
    case "thought":
      return "thought";
    case "system":
      return "system";
    default:
      return "narrator";
  }
}

const MALE_HINTS = /(male|man|yun|kangkang|liang|jun|gang|hao|男|david|daniel|alex|tom|fred|aaron|thomas)/i;
const FEMALE_HINTS = /(female|woman|xiao|huihui|yaoyao|ting|mei|sin-ji|女|anna|samantha|victoria|karen|tessa|siri)/i;

function voiceGender(voice: SpeechSynthesisVoice): "male" | "female" | "" {
  const name = `${voice.name} ${voice.voiceURI}`;
  // 「Xiaoxiao」「Yunxi」等 Edge/Windows 神经音色名同时包含两类关键字时，以更具体的为准。
  if (/yun/i.test(name)) return "male";
  if (/xiao/i.test(name)) return "female";
  if (FEMALE_HINTS.test(name)) return "female";
  if (MALE_HINTS.test(name)) return "male";
  return "";
}

/**
 * 系统里同性别的音色往往只有一两个：音色轮完一圈后，后面的角色换一个音高，
 * 第一圈保持原音高。男声在原音高附近上下错开，女声同理。
 */
const MALE_PITCH_STEPS = [1, 0.82, 1.12, 0.9, 1.05];
const FEMALE_PITCH_STEPS = [1, 1.12, 0.9, 1.06, 0.95];
/** 系统没有对应性别的音色时借用旁白音色，靠明显的音高差区分男女角色。 */
const BORROWED_MALE_PITCH = 0.72;
const BORROWED_FEMALE_PITCH = 1.2;

export interface BrowserVoiceProfile {
  voice: SpeechSynthesisVoice | null;
  /** SpeechSynthesisUtterance.pitch（0–2，1 为原音高）。 */
  pitch: number;
}

/**
 * 浏览器朗读的多角色选音：旁白用首选中文音色；男女角色在对应性别的系统音色里轮转——
 * 有角色表序号 castIndex 时按序号（与服务端一致，前几个同性别角色互不撞声），
 * 否则按 speakerHash 取模；音色不够用时再用音高区分。心理活动、系统提示沿用旁白并略降音高。
 */
export function pickBrowserVoiceProfile(
  voices: SpeechSynthesisVoice[],
  role: TtsVoiceRole,
  speaker: string,
  castIndex = -1,
  lang = "zh",
): BrowserVoiceProfile {
  const local = voices.filter((voice) => voice.lang.toLowerCase().startsWith(lang));
  const pool = local.length > 0 ? local : voices.filter((voice) => voice.lang.toLowerCase().includes("cn"));
  const narrator = pool.find((voice) => voice.default) ?? pool[0] ?? null;
  if (role !== "male" && role !== "female") {
    return { voice: narrator, pitch: role === "thought" ? 0.95 : role === "system" ? 0.9 : 1 };
  }
  const slot = Number.isInteger(castIndex) && castIndex >= 0 ? castIndex : speaker.trim() ? speakerHash(speaker) : 0;
  const steps = role === "male" ? MALE_PITCH_STEPS : FEMALE_PITCH_STEPS;
  const candidates = pool.filter((voice) => voiceGender(voice) === role);
  if (candidates.length === 0) {
    const borrowed = role === "male" ? BORROWED_MALE_PITCH : BORROWED_FEMALE_PITCH;
    return { voice: narrator, pitch: Math.round(borrowed * steps[slot % steps.length] * 100) / 100 };
  }
  const round = Math.floor(slot / candidates.length);
  return { voice: candidates[slot % candidates.length], pitch: steps[round % steps.length] };
}

/** 只要音色、不关心音高时的简写（设置页试听用）。 */
export function pickBrowserVoice(
  voices: SpeechSynthesisVoice[],
  role: TtsVoiceRole,
  speaker: string,
  lang = "zh",
): SpeechSynthesisVoice | null {
  return pickBrowserVoiceProfile(voices, role, speaker, -1, lang).voice;
}

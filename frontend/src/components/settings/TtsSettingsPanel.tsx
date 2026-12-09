"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  CheckCircle2,
  Headphones,
  Loader2,
  Play,
  RefreshCw,
  RotateCcw,
  Save,
  Server,
  Square,
  Trash2,
  XCircle,
} from "lucide-react";
import { useAuth } from "@/lib/auth-context";
import { useAIStatus } from "@/hooks/useAIStatus";
import { useToast } from "@/components/Toast";
import {
  clearTtsCache,
  fetchTtsCacheStats,
  fetchTtsConfig,
  fetchTtsStatus,
  fetchTtsVoices,
  inferVoiceRole,
  loadWebTtsPreferences,
  pickBrowserVoice,
  saveTtsConfig,
  saveWebTtsPreferences,
  synthesizeTts,
  testTtsConfig,
  type TtsCacheStats,
  type TtsCasting,
  type TtsConfig,
  type TtsConfigResponse,
  type TtsStatus,
  type TtsVoice,
  type WebTtsPreferences,
} from "@/lib/tts-api";

const SAMPLE_TEXT = "夜色渐深，林舟推开木门，轻声说：“我回来了。”屋里的灯，还亮着。";

const inputClass =
  "w-full rounded-lg border border-border bg-card px-2 py-1.5 text-xs text-foreground outline-none placeholder:text-muted/50 focus:border-accent";
const buttonClass =
  "flex items-center gap-1.5 rounded-lg border border-border bg-card px-3 py-1.5 text-xs text-foreground transition-colors hover:bg-card-hover disabled:opacity-50";

function ToggleSwitch({ checked, onChange, label }: { checked: boolean; onChange: (value: boolean) => void; label: string }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      onClick={() => onChange(!checked)}
      className={`relative h-5 w-9 shrink-0 rounded-full transition-colors ${checked ? "bg-accent" : "bg-border"}`}
    >
      <span
        className={`absolute left-0.5 top-0.5 h-4 w-4 rounded-full bg-white transition-transform ${checked ? "translate-x-4" : "translate-x-0"}`}
      />
    </button>
  );
}

function formatBytes(bytes: number): string {
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

let previewSilenceUrl: string | null = null;

/** 生成 40ms 静音 WAV，用于在用户点击的同一调用栈内解锁 <audio>（避免异步 fetch 后被自动播放策略拦截）。 */
function getPreviewSilenceUrl(): string {
  if (previewSilenceUrl) return previewSilenceUrl;
  const sampleRate = 8000;
  const samples = Math.round((sampleRate * 40) / 1000);
  const buffer = new ArrayBuffer(44 + samples * 2);
  const view = new DataView(buffer);
  const writeAscii = (offset: number, text: string) => {
    for (let i = 0; i < text.length; i++) view.setUint8(offset + i, text.charCodeAt(i));
  };
  writeAscii(0, "RIFF");
  view.setUint32(4, 36 + samples * 2, true);
  writeAscii(8, "WAVE");
  writeAscii(12, "fmt ");
  view.setUint32(16, 16, true);
  view.setUint16(20, 1, true);
  view.setUint16(22, 1, true);
  view.setUint32(24, sampleRate, true);
  view.setUint32(28, sampleRate * 2, true);
  view.setUint16(32, 2, true);
  view.setUint16(34, 16, true);
  writeAscii(36, "data");
  view.setUint32(40, samples * 2, true);
  previewSilenceUrl = URL.createObjectURL(new Blob([buffer], { type: "audio/wav" }));
  return previewSilenceUrl;
}

/** 试听：同一时间只播放一段。 */
function usePreviewPlayer() {
  const audioRef = useRef<HTMLAudioElement | null>(null);
  const urlRef = useRef<string | null>(null);
  const [playing, setPlaying] = useState(false);

  const ensureAudio = useCallback(() => {
    if (!audioRef.current) {
      const audio = new Audio();
      audio.preload = "auto";
      audioRef.current = audio;
    }
    return audioRef.current;
  }, []);

  const stop = useCallback(() => {
    if (audioRef.current) {
      audioRef.current.onended = null;
      audioRef.current.onerror = null;
      audioRef.current.pause();
    }
    if (urlRef.current) {
      URL.revokeObjectURL(urlRef.current);
      urlRef.current = null;
    }
    if (typeof window !== "undefined" && "speechSynthesis" in window) window.speechSynthesis.cancel();
    setPlaying(false);
  }, []);

  const prime = useCallback(() => {
    if (typeof window === "undefined") return;
    const audio = ensureAudio();
    try {
      audio.onended = null;
      audio.onerror = null;
      audio.src = getPreviewSilenceUrl();
      const result = audio.play();
      if (result) result.catch(() => undefined);
    } catch {
      // ignore
    }
  }, [ensureAudio]);

  const playSource = useCallback(
    async (source: Blob | string) => {
      stop();
      const audio = ensureAudio();
      const src = typeof source === "string" ? source : URL.createObjectURL(source);
      if (typeof source !== "string") urlRef.current = src;
      await new Promise<void>((resolve, reject) => {
        let started = false;
        const onEnded = () => {
          setPlaying(false);
        };
        const onError = () => {
          setPlaying(false);
          if (!started) {
            started = true;
            reject(new Error("浏览器无法解码或加载该音频（请检查安全策略或音频格式）"));
          }
        };
        audio.onended = onEnded;
        audio.onerror = onError;
        audio.src = src;
        setPlaying(true);
        audio.play().then(
          () => {
            started = true;
            resolve();
          },
          (error: unknown) => {
            setPlaying(false);
            if (started) return;
            started = true;
            const name = (error as { name?: string })?.name;
            if (name === "AbortError") {
              resolve();
              return;
            }
            if (name === "NotAllowedError") {
              reject(new Error("浏览器拦截了自动播放，请再次点击试听"));
            } else {
              reject(error instanceof Error ? error : new Error(String(error)));
            }
          },
        );
      });
    },
    [ensureAudio, stop],
  );

  const speak = useCallback(
    (text: string) => {
      stop();
      if (typeof window === "undefined" || !("speechSynthesis" in window)) return false;
      const utterance = new SpeechSynthesisUtterance(text);
      utterance.lang = "zh-CN";
      const voice = pickBrowserVoice(window.speechSynthesis.getVoices(), inferVoiceRole({}), "");
      if (voice) utterance.voice = voice;
      utterance.onend = () => setPlaying(false);
      utterance.onerror = () => setPlaying(false);
      setPlaying(true);
      window.speechSynthesis.speak(utterance);
      return true;
    },
    [stop],
  );

  useEffect(() => stop, [stop]);
  return { playing, prime, playSource, speak, stop };
}

export function TtsSettingsPanel() {
  const { user } = useAuth();
  const { aiConfigured, aiSystemConfigured } = useAIStatus();
  const isAdmin = user?.role === "admin";
  const toast = useToast();
  const preview = usePreviewPlayer();

  const [status, setStatus] = useState<TtsStatus | null>(null);
  const [statusLoading, setStatusLoading] = useState(true);
  const [prefs, setPrefs] = useState<WebTtsPreferences>(() => loadWebTtsPreferences());
  const [voices, setVoices] = useState<TtsVoice[]>([]);
  const [sampleText, setSampleText] = useState(SAMPLE_TEXT);
  const [previewing, setPreviewing] = useState(false);

  const refreshStatus = useCallback(async () => {
    setStatusLoading(true);
    const value = await fetchTtsStatus(true);
    setStatus(value);
    setStatusLoading(false);
    if (value?.enabled) {
      fetchTtsVoices({ locale: "zh" })
        .then((list) => setVoices(list.voices ?? []))
        .catch(() => setVoices([]));
    }
  }, []);

  useEffect(() => {
    void refreshStatus();
  }, [refreshStatus]);

  const updatePrefs = (patch: Partial<WebTtsPreferences>) => {
    const next = { ...prefs, ...patch };
    setPrefs(next);
    saveWebTtsPreferences(next);
  };

  const handlePreview = async () => {
    if (preview.playing) {
      preview.stop();
      return;
    }
    const text = sampleText.trim() || SAMPLE_TEXT;
    if (prefs.engine === "auto" && status?.canUse) {
      preview.prime();
      setPreviewing(true);
      try {
        const blob = await synthesizeTts({ text: text.slice(0, 500), voice: prefs.voice || undefined });
        await preview.playSource(blob);
      } catch (error) {
        toast.error(`试听失败：${error instanceof Error ? error.message : String(error)}，改用浏览器朗读`);
        preview.speak(text);
      } finally {
        setPreviewing(false);
      }
      return;
    }
    if (!preview.speak(text)) toast.warning("当前浏览器不支持语音朗读");
  };

  const statusText = (() => {
    if (statusLoading) return "正在检测服务器语音…";
    if (!status) return "无法连接服务器语音服务，将使用浏览器朗读";
    if (!status.enabled) return "服务器未开启神经语音，将使用浏览器朗读";
    if (!status.canUse) return "服务器语音仅限开通 AI 的用户使用，将使用浏览器朗读";
    return `服务器神经语音可用（${status.provider === "openai" ? "OpenAI 兼容" : "Edge"} · ${status.format}）`;
  })();

  return (
    <div className="space-y-6">
      <div className="flex items-center gap-2">
        <Headphones className="h-5 w-5 text-accent" />
        <h3 className="text-sm font-medium text-foreground">听书语音</h3>
      </div>

      {/* 个人偏好（保存在本浏览器） */}
      <div className="space-y-4 rounded-xl bg-background p-4">
        <div className="flex items-start justify-between gap-3">
          <div className="flex min-w-0 items-start gap-2">
            {status?.canUse ? (
              <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-green-500" />
            ) : (
              <XCircle className="mt-0.5 h-4 w-4 shrink-0 text-muted" />
            )}
            <span className="text-xs text-muted">{statusText}</span>
          </div>
          <button type="button" onClick={() => void refreshStatus()} className={buttonClass} disabled={statusLoading}>
            <RefreshCw className={`h-3 w-3 ${statusLoading ? "animate-spin" : ""}`} />
            刷新
          </button>
        </div>

        <div className="space-y-1.5 border-t border-border/30 pt-3">
          <span className="text-xs text-muted">朗读方式</span>
          <div className="grid gap-2 sm:grid-cols-2">
            {([
              ["auto", "优先服务器神经语音", "接近真人的音色与多角色；不可用时自动回退浏览器朗读"],
              ["browser", "仅浏览器朗读", "使用系统自带的语音，不请求服务器"],
            ] as const).map(([value, title, desc]) => (
              <button
                key={value}
                type="button"
                onClick={() => updatePrefs({ engine: value })}
                className={`rounded-lg border px-3 py-2 text-left transition-colors ${
                  prefs.engine === value ? "border-accent bg-accent/10" : "border-border bg-card hover:bg-card-hover"
                }`}
              >
                <span className="block text-xs font-medium text-foreground">{title}</span>
                <span className="mt-0.5 block text-[10px] text-muted">{desc}</span>
              </button>
            ))}
          </div>
        </div>

        <div className="space-y-3">
          <div className="flex items-center justify-between gap-3">
            <div>
              <span className="block text-xs text-foreground">AI 多角色剧本</span>
              <span className="block text-[10px] text-muted">
                {aiConfigured
                  ? "由 AI 识别章节中的旁白、角色姓名、性别与情绪（每章首次生成后缓存复用，可能消耗服务端 AI 额度）"
                  : aiSystemConfigured
                    ? "服务端已配置 AI，但当前账号尚未开通 AI 权限；仅能复用已有缓存剧本，否则按单音色规则朗读"
                    : "尚未配置 AI 服务（可在「设置 → AI 服务」配置）；未开启 AI 剧本时仅使用旁白单音色"}
              </span>
            </div>
            <ToggleSwitch checked={prefs.aiScript} onChange={(value) => updatePrefs({ aiScript: value })} label="AI 多角色剧本" />
          </div>

          <div className="flex items-center justify-between gap-3">
            <div>
              <span className="block text-xs text-foreground">多角色配音</span>
              <span className="block text-[10px] text-muted">男女角色、心理活动使用不同音色，同一角色跨章节保持一致（依赖「AI 多角色剧本」识别角色）</span>
            </div>
            <ToggleSwitch checked={prefs.multiVoice} onChange={(value) => updatePrefs({ multiVoice: value })} label="多角色配音" />
          </div>

          {prefs.multiVoice && !prefs.aiScript && (
            <p className="rounded-lg bg-amber-500/10 px-2.5 py-1.5 text-[10px] text-amber-400">
              {aiConfigured
                ? "当前未开启「AI 多角色剧本」，听书会走规则分段并只使用旁白音色；开启上方「AI 多角色剧本」即可按角色切换不同音色。"
                : "多角色配音需要 AI 识别说话人与性别；未配置或未开启 AI 剧本时，听书将使用单一旁白音色。"}
            </p>
          )}
        </div>

        {status?.enabled && (
          <div className="space-y-1.5">
            <span className="text-xs text-muted">旁白音色</span>
            <select
              value={prefs.voice}
              onChange={(event) => updatePrefs({ voice: event.target.value })}
              className={inputClass}
            >
              <option value="">跟随服务器设置{status.casting?.narrator ? `（${status.casting.narrator}）` : ""}</option>
              {voices.map((voice) => (
                <option key={voice.id} value={voice.id}>
                  {voice.name || voice.id}
                  {voice.gender ? ` · ${voice.gender === "male" ? "男" : voice.gender === "female" ? "女" : voice.gender}` : ""}
                  {voice.description ? ` · ${voice.description}` : ""}
                </option>
              ))}
              {prefs.voice && !voices.some((voice) => voice.id === prefs.voice) && (
                <option value={prefs.voice}>{prefs.voice}</option>
              )}
            </select>
          </div>
        )}

        <div className="space-y-1.5 border-t border-border/30 pt-3">
          <span className="text-xs text-muted">试听</span>
          <textarea
            value={sampleText}
            onChange={(event) => setSampleText(event.target.value)}
            rows={2}
            maxLength={500}
            className={`${inputClass} resize-none`}
          />
          <button type="button" onClick={() => void handlePreview()} className={buttonClass} disabled={previewing}>
            {previewing ? (
              <Loader2 className="h-3 w-3 animate-spin" />
            ) : preview.playing ? (
              <Square className="h-3 w-3" />
            ) : (
              <Play className="h-3 w-3" />
            )}
            {preview.playing ? "停止" : "试听"}
          </button>
        </div>
      </div>

      {isAdmin && <TtsServerSettings onSaved={() => void refreshStatus()} preview={preview} />}
    </div>
  );
}

// ============================================================
// 管理员：服务端 TTS 配置
// ============================================================

type Draft = TtsConfig & { clearApiKey?: boolean };

function toDraft(config: TtsConfigResponse): Draft {
  const { hasApiKey: _hasApiKey, presets: _presets, ...rest } = config;
  // Key 在 GET 中已脱敏：输入框留空表示保留原 Key。
  return { ...rest, openai: { ...rest.openai, apiKey: "" }, clearApiKey: false };
}

function emptyCasting(): TtsCasting {
  return { narrator: "", male: [], female: [], thought: "", system: "" };
}

function TtsServerSettings({
  onSaved,
  preview,
}: {
  onSaved: () => void;
  preview: ReturnType<typeof usePreviewPlayer>;
}) {
  const toast = useToast();
  const [config, setConfig] = useState<TtsConfigResponse | null>(null);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<{ ok: boolean; message: string } | null>(null);
  const [edgeVoices, setEdgeVoices] = useState<TtsVoice[]>([]);
  const [edgeDefaultCasting, setEdgeDefaultCasting] = useState<TtsCasting | null>(null);
  const [edgeVoiceSource, setEdgeVoiceSource] = useState("");
  const [loadingVoices, setLoadingVoices] = useState(false);
  const [cache, setCache] = useState<TtsCacheStats | null>(null);
  const [clearing, setClearing] = useState(false);

  const load = useCallback(async () => {
    try {
      const value = await fetchTtsConfig();
      setConfig(value);
      setDraft(toDraft(value));
      setLoadError(null);
    } catch (error) {
      setLoadError(error instanceof Error ? error.message : String(error));
    }
    fetchTtsCacheStats().then(setCache).catch(() => setCache(null));
  }, []);

  const loadEdgeVoices = useCallback(async (refresh = false) => {
    setLoadingVoices(true);
    try {
      const list = await fetchTtsVoices({ provider: "edge", refresh, locale: "zh" });
      setEdgeVoices(list.voices ?? []);
      setEdgeDefaultCasting(list.defaultCasting ?? null);
      setEdgeVoiceSource(list.source + (list.warning ? `（${list.warning}）` : ""));
    } catch {
      setEdgeVoices([]);
    } finally {
      setLoadingVoices(false);
    }
  }, []);

  useEffect(() => {
    void load();
    void loadEdgeVoices();
  }, [load, loadEdgeVoices]);

  const dirty = useMemo(() => {
    if (!config || !draft) return false;
    return JSON.stringify(toDraft(config)) !== JSON.stringify(draft);
  }, [config, draft]);

  if (loadError) {
    return (
      <div className="rounded-xl bg-background p-4 text-xs text-red-400">
        读取服务器语音配置失败：{loadError}
        <button type="button" onClick={() => void load()} className={`${buttonClass} mt-2`}>
          <RefreshCw className="h-3 w-3" />
          重试
        </button>
      </div>
    );
  }
  if (!config || !draft) {
    return (
      <div className="flex items-center justify-center py-6">
        <Loader2 className="h-5 w-5 animate-spin text-muted" />
      </div>
    );
  }

  const update = (patch: Partial<Draft>) => setDraft({ ...draft, ...patch });
  const updateOpenAI = (patch: Partial<Draft["openai"]>) => setDraft({ ...draft, openai: { ...draft.openai, ...patch } });
  const updateEdge = (patch: Partial<Draft["edge"]>) => setDraft({ ...draft, edge: { ...draft.edge, ...patch } });

  const isEdge = draft.provider !== "openai";
  const casting = (isEdge ? draft.edge.casting : draft.openai.casting) ?? emptyCasting();
  const setCasting = (next: TtsCasting) => (isEdge ? updateEdge({ casting: next }) : updateOpenAI({ casting: next }));
  const voiceOptions: TtsVoice[] = isEdge
    ? edgeVoices
    : (draft.openai.voices ?? []).map((id) => ({ id, name: id, locale: "", gender: "" }));
  // 推荐音色：Edge 为服务端内置默认（含声线变体）；OpenAI 兼容服务为所选预设的默认。
  const presetCasting = config.presets.find((item) => item.id === draft.openai.preset)?.casting;
  const recommendedCasting = isEdge ? edgeDefaultCasting : presetCasting?.narrator ? presetCasting : null;

  const applyPreset = (presetId: string) => {
    const preset = config.presets.find((item) => item.id === presetId);
    if (!preset) {
      updateOpenAI({ preset: presetId });
      return;
    }
    updateOpenAI({
      preset: preset.id,
      baseUrl: preset.baseUrl || draft.openai.baseUrl,
      model: preset.model || draft.openai.model,
      voices: preset.voices && preset.voices.length > 0 ? [...preset.voices] : draft.openai.voices,
      emotionField: preset.emotionField ?? "",
      casting: preset.casting && preset.casting.narrator ? { ...preset.casting } : draft.openai.casting,
    });
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      const saved = await saveTtsConfig(draft);
      setConfig(saved);
      setDraft(toDraft(saved));
      toast.success("听书语音配置已保存");
      onSaved();
      fetchTtsCacheStats().then(setCache).catch(() => undefined);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "保存失败");
    } finally {
      setSaving(false);
    }
  };

  const handleTest = async () => {
    preview.prime();
    setTesting(true);
    setTestResult(null);
    try {
      const result = await testTtsConfig({ config: draft, text: SAMPLE_TEXT });
      if (result.success && result.audio) {
        const summary = `${result.provider} · ${result.voice} · ${result.latencyMs} ms · ${formatBytes(result.bytes ?? 0)}`;
        try {
          await preview.playSource(result.audio);
          setTestResult({ ok: true, message: summary });
        } catch (playError) {
          const reason = playError instanceof Error ? playError.message : String(playError);
          setTestResult({ ok: false, message: `合成成功（${summary}），但播放失败：${reason}` });
        }
      } else {
        setTestResult({ ok: false, message: result.error || "测试失败" });
      }
    } catch (error) {
      setTestResult({ ok: false, message: error instanceof Error ? error.message : String(error) });
    } finally {
      setTesting(false);
    }
  };

  const handleClearCache = async () => {
    if (!window.confirm("清空服务器上的听书音频缓存？剧本缓存不受影响，之后首次播放会重新合成。")) return;
    setClearing(true);
    try {
      await clearTtsCache();
      setCache(await fetchTtsCacheStats());
      toast.success("音频缓存已清空");
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "清理失败");
    } finally {
      setClearing(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center gap-2">
        <Server className="h-4 w-4 text-blue-400" />
        <span className="text-sm font-medium text-foreground">服务器语音合成（管理员）</span>
      </div>

      <div className="space-y-3 rounded-xl bg-background p-4">
        <div className="flex items-center justify-between gap-3">
          <div>
            <span className="block text-xs text-foreground">启用服务器神经语音</span>
            <span className="block text-[10px] text-muted">关闭后 App 与网页只使用端侧语音包或系统朗读</span>
          </div>
          <ToggleSwitch checked={draft.enabled} onChange={(value) => update({ enabled: value })} label="启用服务器神经语音" />
        </div>
        <div className="flex items-center justify-between gap-3">
          <div>
            <span className="block text-xs text-foreground">仅限开通 AI 的用户</span>
            <span className="block text-[10px] text-muted">开启后只有管理员和已开通 AI 的用户可以使用服务器语音</span>
          </div>
          <ToggleSwitch checked={draft.restrictToAIUsers} onChange={(value) => update({ restrictToAIUsers: value })} label="仅限开通 AI 的用户" />
        </div>

        <div className="grid gap-3 border-t border-border/30 pt-3 sm:grid-cols-2">
          <label className="space-y-1">
            <span className="text-xs text-muted">语音服务</span>
            <select value={draft.provider} onChange={(event) => update({ provider: event.target.value })} className={inputClass}>
              <option value="edge">Edge 神经语音（免费，无需 Key）</option>
              <option value="openai">OpenAI 兼容接口（OpenAI、SiliconFlow、自托管 CosyVoice 等）</option>
            </select>
          </label>
          <label className="space-y-1">
            <span className="text-xs text-muted">默认语速（客户端会再按用户倍速播放）</span>
            <input
              type="number"
              min={0.5}
              max={3}
              step={0.05}
              value={draft.defaultRate}
              onChange={(event) => update({ defaultRate: Number(event.target.value) })}
              className={inputClass}
            />
          </label>
          <label className="space-y-1">
            <span className="text-xs text-muted">音频缓存上限（MB）</span>
            <input
              type="number"
              min={16}
              step={64}
              value={draft.cacheMaxMB}
              onChange={(event) => update({ cacheMaxMB: Math.round(Number(event.target.value)) })}
              className={inputClass}
            />
          </label>
          <label className="space-y-1">
            <span className="text-xs text-muted">同时合成数（1–16）</span>
            <input
              type="number"
              min={1}
              max={16}
              value={draft.maxConcurrency}
              onChange={(event) => update({ maxConcurrency: Math.round(Number(event.target.value)) })}
              className={inputClass}
            />
          </label>
          <label className="space-y-1">
            <span className="text-xs text-muted">单次合成超时（秒，5–300）</span>
            <input
              type="number"
              min={5}
              max={300}
              value={draft.timeoutSec}
              onChange={(event) => update({ timeoutSec: Math.round(Number(event.target.value)) })}
              className={inputClass}
            />
          </label>
        </div>

        {isEdge ? (
          <div className="space-y-3 border-t border-border/30 pt-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-xs text-muted">
                Edge 音色 {edgeVoices.length > 0 ? `· ${edgeVoices.length} 个（${edgeVoiceSource}）` : ""}
              </span>
              <button type="button" onClick={() => void loadEdgeVoices(true)} className={buttonClass} disabled={loadingVoices}>
                <RefreshCw className={`h-3 w-3 ${loadingVoices ? "animate-spin" : ""}`} />
                加载在线完整音色表
              </button>
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <label className="space-y-1">
                <span className="text-xs text-muted">音高偏移（Hz，-50–50）</span>
                <input
                  type="number"
                  min={-50}
                  max={50}
                  value={draft.edge.pitch}
                  onChange={(event) => updateEdge({ pitch: Math.round(Number(event.target.value)) })}
                  className={inputClass}
                />
              </label>
              <label className="space-y-1">
                <span className="text-xs text-muted">音量偏移（%，-50–50）</span>
                <input
                  type="number"
                  min={-50}
                  max={50}
                  value={draft.edge.volume}
                  onChange={(event) => updateEdge({ volume: Math.round(Number(event.target.value)) })}
                  className={inputClass}
                />
              </label>
            </div>
          </div>
        ) : (
          <div className="space-y-3 border-t border-border/30 pt-3">
            <div className="grid gap-3 sm:grid-cols-2">
              <label className="space-y-1">
                <span className="text-xs text-muted">预设</span>
                <select value={draft.openai.preset} onChange={(event) => applyPreset(event.target.value)} className={inputClass}>
                  {config.presets.map((preset) => (
                    <option key={preset.id} value={preset.id}>
                      {preset.name}
                    </option>
                  ))}
                </select>
              </label>
              <label className="space-y-1">
                <span className="text-xs text-muted">接口地址（/v1，会请求 /audio/speech）</span>
                <input
                  value={draft.openai.baseUrl}
                  onChange={(event) => updateOpenAI({ baseUrl: event.target.value })}
                  placeholder="https://api.openai.com/v1"
                  className={inputClass}
                />
              </label>
              <label className="space-y-1">
                <span className="text-xs text-muted">API Key</span>
                <input
                  type="password"
                  autoComplete="new-password"
                  value={draft.openai.apiKey}
                  onChange={(event) => updateOpenAI({ apiKey: event.target.value })}
                  placeholder={config.hasApiKey ? `已设置 ${config.openai.apiKey}（留空不修改）` : "sk-..."}
                  className={inputClass}
                />
                {config.hasApiKey && (
                  <span className="flex items-center gap-1.5 text-[10px] text-muted">
                    <input
                      type="checkbox"
                      checked={!!draft.clearApiKey}
                      onChange={(event) => update({ clearApiKey: event.target.checked })}
                      className="h-3 w-3 accent-accent"
                    />
                    保存时清除已保存的 Key
                  </span>
                )}
              </label>
              <label className="space-y-1">
                <span className="text-xs text-muted">模型</span>
                <input
                  value={draft.openai.model}
                  onChange={(event) => updateOpenAI({ model: event.target.value })}
                  placeholder="gpt-4o-mini-tts"
                  className={inputClass}
                />
              </label>
              <label className="space-y-1">
                <span className="text-xs text-muted">音频格式</span>
                <select value={draft.openai.format} onChange={(event) => updateOpenAI({ format: event.target.value })} className={inputClass}>
                  {["mp3", "opus", "aac", "flac", "wav"].map((format) => (
                    <option key={format} value={format}>
                      {format}
                    </option>
                  ))}
                </select>
              </label>
              <label className="space-y-1">
                <span className="text-xs text-muted">情绪透传</span>
                <select
                  value={draft.openai.emotionField}
                  onChange={(event) => updateOpenAI({ emotionField: event.target.value })}
                  className={inputClass}
                >
                  <option value="">不透传</option>
                  <option value="instructions">instructions（gpt-4o-mini-tts 风格指令）</option>
                  <option value="emotion">emotion 字段（部分 CosyVoice / IndexTTS 网关）</option>
                </select>
              </label>
            </div>
            <label className="block space-y-1">
              <span className="text-xs text-muted">可用音色（逗号分隔，第一个为默认旁白）</span>
              <input
                value={(draft.openai.voices ?? []).join(", ")}
                onChange={(event) =>
                  updateOpenAI({
                    voices: event.target.value
                      .split(/[,，\n]/)
                      .map((item) => item.trim())
                      .filter(Boolean),
                  })
                }
                className={inputClass}
              />
            </label>
          </div>
        )}

        <CastingEditor casting={casting} voices={voiceOptions} recommended={recommendedCasting} onChange={setCasting} />

        <div className="flex flex-wrap items-center gap-2 border-t border-border/30 pt-3">
          <button type="button" onClick={() => void handleSave()} className={buttonClass} disabled={saving || !dirty}>
            {saving ? <Loader2 className="h-3 w-3 animate-spin" /> : <Save className="h-3 w-3" />}
            保存
          </button>
          <button type="button" onClick={() => void handleTest()} className={buttonClass} disabled={testing}>
            {testing ? <Loader2 className="h-3 w-3 animate-spin" /> : <Play className="h-3 w-3" />}
            试听当前配置（不保存）
          </button>
          {testResult && (
            <span className={`flex items-center gap-1 text-[10px] ${testResult.ok ? "text-green-400" : "text-red-400"}`}>
              {testResult.ok ? <CheckCircle2 className="h-3 w-3" /> : <XCircle className="h-3 w-3" />}
              {testResult.message}
            </span>
          )}
        </div>
        <p className="text-[10px] text-muted">
          使用 Edge 或云端服务时，章节文字会发送给第三方语音服务；如有顾虑，可改用自托管的 OpenAI 兼容服务或关闭服务器语音。
        </p>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-background p-4">
        <div>
          <span className="block text-xs text-foreground">服务器音频缓存</span>
          <span className="block text-[10px] text-muted">
            {cache ? `${cache.entries} 段 · ${formatBytes(cache.bytes)} / ${formatBytes(cache.maxBytes)}` : "—"}
          </span>
        </div>
        <button type="button" onClick={() => void handleClearCache()} className={buttonClass} disabled={clearing || !cache || cache.entries === 0}>
          {clearing ? <Loader2 className="h-3 w-3 animate-spin" /> : <Trash2 className="h-3 w-3 text-red-400" />}
          清空音频缓存
        </button>
      </div>
    </div>
  );
}

/**
 * 多角色音色：旁白 / 心理活动 / 系统提示为单选；男女角色为音色池，每本书按角色首次出场顺序
 * 依次分配池中的音色（之后固定不变），池里有几个音色，前几个同性别角色就互不撞声。
 */
function CastingEditor({
  casting,
  voices,
  recommended,
  onChange,
}: {
  casting: TtsCasting;
  voices: TtsVoice[];
  recommended?: TtsCasting | null;
  onChange: (casting: TtsCasting) => void;
}) {
  const sameCasting = (a: TtsCasting, b: TtsCasting) =>
    (a.narrator ?? "") === (b.narrator ?? "") &&
    (a.thought ?? "") === (b.thought ?? "") &&
    (a.system ?? "") === (b.system ?? "") &&
    (a.male ?? []).join("|") === (b.male ?? []).join("|") &&
    (a.female ?? []).join("|") === (b.female ?? []).join("|");
  const canRestore = !!recommended && !sameCasting(casting, recommended);
  const single = (key: "narrator" | "thought" | "system", label: string) => {
    const value = casting[key] ?? "";
    return (
      <label className="space-y-1">
        <span className="text-xs text-muted">{label}</span>
        <select value={value} onChange={(event) => onChange({ ...casting, [key]: event.target.value })} className={inputClass}>
          <option value="">{key === "narrator" ? "（默认）" : "同旁白"}</option>
          {voices.map((voice) => (
            <option key={voice.id} value={voice.id}>
              {voice.name && voice.name !== voice.id ? `${voice.name}（${voice.id}）` : voice.id}
            </option>
          ))}
          {value && !voices.some((voice) => voice.id === value) && <option value={value}>{value}</option>}
        </select>
      </label>
    );
  };

  const pool = (key: "male" | "female", label: string) => {
    const selected = casting[key] ?? [];
    const candidates = voices.filter((voice) => !voice.gender || voice.gender === key || selected.includes(voice.id));
    const extra = selected.filter((id) => !candidates.some((voice) => voice.id === id));
    const toggle = (id: string) =>
      onChange({ ...casting, [key]: selected.includes(id) ? selected.filter((item) => item !== id) : [...selected, id] });
    return (
      <div className="space-y-1">
        <span className="text-xs text-muted">
          {label}（已选 {selected.length}）
        </span>
        <div className="flex max-h-28 flex-wrap gap-1.5 overflow-y-auto">
          {[...candidates.map((voice) => ({ id: voice.id, name: voice.name || voice.id })), ...extra.map((id) => ({ id, name: id }))].map(
            (voice) => (
              <button
                key={voice.id}
                type="button"
                title={voice.id}
                onClick={() => toggle(voice.id)}
                className={`rounded-full border px-2 py-0.5 text-[10px] transition-colors ${
                  selected.includes(voice.id) ? "border-accent bg-accent/15 text-accent" : "border-border text-muted hover:text-foreground"
                }`}
              >
                {voice.name}
              </button>
            ),
          )}
          {candidates.length === 0 && extra.length === 0 && <span className="text-[10px] text-muted">暂无可选音色</span>}
        </div>
      </div>
    );
  };

  return (
    <div className="space-y-3 border-t border-border/30 pt-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-xs font-medium text-foreground">多角色配音</span>
        {recommended && (
          <button
            type="button"
            onClick={() =>
              onChange({ ...recommended, male: [...(recommended.male ?? [])], female: [...(recommended.female ?? [])] })
            }
            className={buttonClass}
            disabled={!canRestore}
            title={`推荐的男声池有 ${recommended.male?.length ?? 0} 个音色、女声池有 ${recommended.female?.length ?? 0} 个音色`}
          >
            <RotateCcw className="h-3 w-3" />
            {canRestore ? "恢复推荐音色池" : "已是推荐音色池"}
          </button>
        )}
      </div>
      <div className="grid gap-3 sm:grid-cols-3">
        {single("narrator", "旁白")}
        {single("thought", "心理活动")}
        {single("system", "系统提示")}
      </div>
      {pool("male", "男性角色音色池")}
      {pool("female", "女性角色音色池")}
      <p className="text-[10px] text-muted">
        每本书按角色首次出场的顺序依次使用池中的音色，之后固定不变：池里有几个音色，前几个同性别角色就互不撞声。
        Edge 的「·低沉」「·苍老」「·清亮」「·沉稳」是同一音色调整音高与语速得到的声线变体。
      </p>
    </div>
  );
}

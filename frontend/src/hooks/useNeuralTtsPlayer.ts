"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { apiPath } from "@/lib/base-path";
import {
  fetchAudiobookManifest,
  inferVoiceRole,
  pickBrowserVoiceProfile,
  synthesizeTts,
  type TtsManifest,
} from "@/lib/tts-api";

// ============================================================
// Web 听书：章节清单 + 单个 <audio> 顺序播放，预取当前句及其后 2 句。
//
// - 每句音频用 fetch 拉成 Blob：能拿到 409 manifest_stale / 503 tts_retry 等状态码，
//   也能命中浏览器 HTTP 缓存（带 k 的音频是 immutable）。
// - 全程复用同一个 <audio>：在用户点击时先「解锁」一次，之后自动翻章也能继续出声（iOS Safari）。
// - 句间停顿 pauseAfterMs 用同一个元素播放静音 WAV，倍速时一起缩短，息屏/后台时媒体会话不中断。
// - 某句没有音频（tts_segment_skipped）或请求失败时，这一句改用 speechSynthesis 朗读；
//   连续失败两次则本章剩余部分都用浏览器朗读，避免每句都等超时。
// ============================================================

export interface NeuralStartOptions {
  comicId: string;
  chapterIndex: number;
  /** 从第几句开始（断点续听）。 */
  startIndex?: number;
  /** 断点记录的 contentHash；与当前清单不一致（章节被修改）时回到章首。 */
  expectedContentHash?: string;
  source: "auto" | "ai" | "plain";
  multiVoice: boolean;
  voice?: string;
  includeRecap?: boolean;
  /** 媒体会话（锁屏/通知）显示的标题。 */
  title?: string;
}

/** started：已开始播放；unavailable：服务端不可用，调用方应回退浏览器朗读；cancelled：期间被停止。 */
export type NeuralStartResult = "started" | "unavailable" | "cancelled";

interface UseNeuralTtsPlayerOptions {
  rate: number;
  /** 本章最后一句播完。 */
  onChapterEnd: () => void;
  /** 用户在锁屏/通知/耳机上点了停止。 */
  onExternalStop?: () => void;
  /** 播放状态变化（用于同步外部的暂停按钮）。 */
  onPausedChange?: (paused: boolean) => void;
}

export interface NeuralTtsPlayer {
  active: boolean;
  loading: boolean;
  paused: boolean;
  /** 本章部分或全部句子已回退为浏览器朗读。 */
  degraded: boolean;
  manifest: TtsManifest | null;
  currentIndex: number;
  /** 在用户手势中同步调用，解锁音频播放。 */
  prime: () => void;
  start: (options: NeuralStartOptions) => Promise<NeuralStartResult>;
  pause: () => void;
  resume: () => void;
  stop: () => void;
  seek: (index: number) => void;
}

const PREFETCH_AHEAD = 2;
const MANIFEST_TIMEOUT_MS = 20_000;
const AI_MANIFEST_TIMEOUT_MS = 180_000;

class StaleManifestError extends Error {}
class FatalNeuralError extends Error {}

interface Run {
  id: number;
  controller: AbortController;
  options: NeuralStartOptions;
  staleRefreshed: boolean;
}

interface CachedAudio {
  promise: Promise<string | null>;
  url?: string;
}

// ---------- 静音 WAV（句间停顿 / 解锁） ----------

const silenceUrls = new Map<number, string>();

function writeAscii(view: DataView, offset: number, text: string) {
  for (let i = 0; i < text.length; i++) view.setUint8(offset + i, text.charCodeAt(i));
}

function silenceUrl(ms: number): string {
  const duration = Math.max(20, Math.min(4000, Math.round(ms / 10) * 10));
  const cached = silenceUrls.get(duration);
  if (cached) return cached;
  const sampleRate = 8000;
  const samples = Math.round((sampleRate * duration) / 1000);
  const buffer = new ArrayBuffer(44 + samples * 2);
  const view = new DataView(buffer);
  writeAscii(view, 0, "RIFF");
  view.setUint32(4, 36 + samples * 2, true);
  writeAscii(view, 8, "WAVE");
  writeAscii(view, 12, "fmt ");
  view.setUint32(16, 16, true);
  view.setUint16(20, 1, true); // PCM
  view.setUint16(22, 1, true); // mono
  view.setUint32(24, sampleRate, true);
  view.setUint32(28, sampleRate * 2, true);
  view.setUint16(32, 2, true);
  view.setUint16(34, 16, true);
  writeAscii(view, 36, "data");
  view.setUint32(40, samples * 2, true);
  const url = URL.createObjectURL(new Blob([buffer], { type: "audio/wav" }));
  silenceUrls.set(duration, url);
  return url;
}

function abortableDelay(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal.aborted) return resolve();
    const timer = setTimeout(done, ms);
    function done() {
      clearTimeout(timer);
      signal.removeEventListener("abort", done);
      resolve();
    }
    signal.addEventListener("abort", done);
  });
}

async function errorCode(res: Response): Promise<string> {
  try {
    const data = await res.json();
    return typeof data?.code === "string" ? data.code : "";
  } catch {
    return "";
  }
}

function applyRate(audio: HTMLAudioElement, rate: number) {
  const pitch = audio as HTMLAudioElement & { webkitPreservesPitch?: boolean; mozPreservesPitch?: boolean };
  pitch.preservesPitch = true;
  pitch.webkitPreservesPitch = true;
  pitch.mozPreservesPitch = true;
  // 换 src 会把 playbackRate 重置为 defaultPlaybackRate，两者都要设置。
  audio.defaultPlaybackRate = rate;
  audio.playbackRate = rate;
}

export function useNeuralTtsPlayer({ rate, onChapterEnd, onExternalStop, onPausedChange }: UseNeuralTtsPlayerOptions): NeuralTtsPlayer {
  const [active, setActive] = useState(false);
  const [loading, setLoading] = useState(false);
  const [paused, setPausedState] = useState(false);
  const [degraded, setDegradedState] = useState(false);
  const [manifest, setManifestState] = useState<TtsManifest | null>(null);
  const [currentIndex, setCurrentIndex] = useState(0);

  const audioRef = useRef<HTMLAudioElement | null>(null);
  const runRef = useRef<Run | null>(null);
  const runCounter = useRef(0);
  const manifestRef = useRef<TtsManifest | null>(null);
  const indexRef = useRef(0);
  const rateRef = useRef(rate);
  const pausedRef = useRef(false);
  const degradedRef = useRef(false);
  const failuresRef = useRef(0);
  const speakingRef = useRef(false);
  const primedRef = useRef(false);
  const cacheRef = useRef(new Map<number, CachedAudio>());

  const onChapterEndRef = useRef(onChapterEnd);
  onChapterEndRef.current = onChapterEnd;
  const onExternalStopRef = useRef(onExternalStop);
  onExternalStopRef.current = onExternalStop;
  const onPausedChangeRef = useRef(onPausedChange);
  onPausedChangeRef.current = onPausedChange;

  const ensureAudio = useCallback(() => {
    if (!audioRef.current) {
      const audio = new Audio();
      audio.preload = "auto";
      applyRate(audio, rateRef.current);
      audioRef.current = audio;
    }
    return audioRef.current;
  }, []);

  const setPaused = useCallback((value: boolean) => {
    pausedRef.current = value;
    setPausedState(value);
    onPausedChangeRef.current?.(value);
    if (typeof navigator !== "undefined" && "mediaSession" in navigator) {
      try {
        navigator.mediaSession.playbackState = value ? "paused" : "playing";
      } catch {
        // 部分浏览器不支持写入 playbackState
      }
    }
  }, []);

  const markDegraded = useCallback(() => {
    if (degradedRef.current) return;
    degradedRef.current = true;
    setDegradedState(true);
  }, []);

  const clearCache = useCallback(() => {
    for (const entry of cacheRef.current.values()) {
      if (entry.url) URL.revokeObjectURL(entry.url);
    }
    cacheRef.current.clear();
  }, []);

  useEffect(() => {
    rateRef.current = rate;
    if (audioRef.current) applyRate(audioRef.current, rate);
  }, [rate]);

  // ---------- 音频获取 ----------

  const fetchSegment = useCallback(
    (index: number, run: Run): CachedAudio => {
      const entry: CachedAudio = { promise: Promise.resolve(null) };
      const segment = manifestRef.current?.segments[index];
      const audioUrl = segment?.audioUrl;
      if (!audioUrl) return entry;
      entry.promise = (async () => {
        for (let attempt = 0; attempt < 3; attempt++) {
          if (run.controller.signal.aborted) return null;
          try {
            const res = await fetch(apiPath(audioUrl), {
              signal: run.controller.signal,
              headers: { Accept: "audio/*, */*" },
            });
            if (res.ok) {
              const blob = await res.blob();
              if (blob.size === 0) return null;
              if (run.controller.signal.aborted) return null;
              entry.url = URL.createObjectURL(blob);
              failuresRef.current = 0;
              return entry.url;
            }
            const code = await errorCode(res);
            if (res.status === 409) throw new StaleManifestError(code);
            if (res.status === 503 && code === "tts_retry" && attempt < 2) continue;
            if (res.status === 401 || res.status === 403 || (res.status === 503 && code !== "tts_retry")) {
              throw new FatalNeuralError(code || `HTTP ${res.status}`);
            }
            // 上游失败 / 超时：这一句改用浏览器朗读；连续两次则整章回退，避免每句都等超时。
            failuresRef.current += 1;
            if (failuresRef.current >= 2) markDegraded();
            return null;
          } catch (error) {
            if (error instanceof StaleManifestError || error instanceof FatalNeuralError) throw error;
            if (run.controller.signal.aborted) return null;
            if (attempt === 0) {
              await abortableDelay(600, run.controller.signal);
              continue;
            }
            failuresRef.current += 1;
            if (failuresRef.current >= 2) markDegraded();
            return null;
          }
        }
        return null;
      })();
      // 预取的请求可能没人等待，避免未处理的 rejection。
      entry.promise.catch(() => undefined);
      return entry;
    },
    [markDegraded],
  );

  const getSegmentAudio = useCallback(
    (index: number, run: Run): Promise<string | null> => {
      if (degradedRef.current) return Promise.resolve(null);
      let entry = cacheRef.current.get(index);
      if (!entry) {
        entry = fetchSegment(index, run);
        cacheRef.current.set(index, entry);
      }
      return entry.promise;
    },
    [fetchSegment],
  );

  const prefetchWindow = useCallback(
    (index: number, run: Run) => {
      const segments = manifestRef.current?.segments ?? [];
      for (const [key, entry] of cacheRef.current) {
        if (key < index - 1) {
          if (entry.url) URL.revokeObjectURL(entry.url);
          cacheRef.current.delete(key);
        }
      }
      if (degradedRef.current) return;
      for (let k = index; k <= index + PREFETCH_AHEAD && k < segments.length; k++) {
        if (!cacheRef.current.has(k) && segments[k].audioUrl) {
          cacheRef.current.set(k, fetchSegment(k, run));
        }
      }
    },
    [fetchSegment],
  );

  // ---------- 播放原语 ----------

  /** 播放一段音频直到结束；返回 false 表示出错或被取消。 */
  const playUrl = useCallback(
    (url: string, run: Run): Promise<boolean> => {
      const audio = ensureAudio();
      return new Promise((resolve) => {
        const signal = run.controller.signal;
        if (signal.aborted) return resolve(false);
        let settled = false;
        const finish = (ok: boolean) => {
          if (settled) return;
          settled = true;
          audio.removeEventListener("ended", onEnded);
          audio.removeEventListener("error", onError);
          signal.removeEventListener("abort", onAbort);
          resolve(ok);
        };
        const onEnded = () => finish(true);
        const onError = () => finish(false);
        const onAbort = () => {
          audio.pause();
          finish(false);
        };
        audio.addEventListener("ended", onEnded);
        audio.addEventListener("error", onError);
        signal.addEventListener("abort", onAbort);
        audio.src = url;
        applyRate(audio, rateRef.current);
        if (pausedRef.current) return; // resume() 时再 play()
        audio.play().catch((error: unknown) => {
          const name = (error as { name?: string })?.name;
          if (name === "AbortError") return; // src 被替换
          if (name === "NotAllowedError") {
            // 浏览器拦截了自动播放：停在暂停态，等用户点击播放。
            setPaused(true);
            return;
          }
          finish(false);
        });
      });
    },
    [ensureAudio, setPaused],
  );

  const playSilence = useCallback(
    async (ms: number, run: Run) => {
      if (ms <= 0) return;
      const ok = await playUrl(silenceUrl(ms), run);
      if (!ok && !run.controller.signal.aborted) {
        await abortableDelay(ms / Math.max(rateRef.current, 0.1), run.controller.signal);
      }
    },
    [playUrl],
  );

  /** 浏览器朗读一句（多角色按角色表序号 / speakerHash 选系统音色，音色不够时用音高区分）。 */
  const speakFallback = useCallback(
    (
      segment: { text: string; speaker?: string; voiceRole?: string; type?: string; gender?: string; castIndex?: number },
      run: Run,
    ): Promise<void> => {
      const signal = run.controller.signal;
      if (typeof window === "undefined" || !("speechSynthesis" in window) || !segment.text.trim()) {
        return abortableDelay(300, signal);
      }
      return new Promise((resolve) => {
        if (signal.aborted) return resolve();
        const synth = window.speechSynthesis;
        const utterance = new SpeechSynthesisUtterance(segment.text);
        utterance.lang = "zh-CN";
        const role = inferVoiceRole(segment);
        const { voice, pitch } = pickBrowserVoiceProfile(synth.getVoices(), role, segment.speaker ?? "", segment.castIndex ?? -1);
        if (voice) utterance.voice = voice;
        utterance.rate = Math.min(Math.max(rateRef.current, 0.5), 2);
        utterance.pitch = pitch;
        utterance.volume = role === "thought" ? 0.85 : 1;
        let settled = false;
        const finish = () => {
          if (settled) return;
          settled = true;
          speakingRef.current = false;
          signal.removeEventListener("abort", onAbort);
          resolve();
        };
        const onAbort = () => {
          synth.cancel();
          finish();
        };
        utterance.onend = finish;
        utterance.onerror = finish;
        signal.addEventListener("abort", onAbort);
        speakingRef.current = true;
        synth.speak(utterance);
        if (pausedRef.current) synth.pause();
      });
    },
    [],
  );

  // ---------- 主循环 ----------

  const refreshManifest = useCallback(
    async (index: number, run: Run): Promise<number | null> => {
      if (run.staleRefreshed) return null;
      run.staleRefreshed = true;
      const old = manifestRef.current?.segments[index];
      try {
        const next = await fetchAudiobookManifest({
          comicId: run.options.comicId,
          chapterIndex: run.options.chapterIndex,
          source: run.options.source,
          voice: run.options.voice,
          multiVoice: run.options.multiVoice,
          signal: run.controller.signal,
        });
        if (run.controller.signal.aborted || next.segments.length === 0) return null;
        clearCache();
        manifestRef.current = next;
        setManifestState(next);
        const matched = old ? next.segments.findIndex((segment) => segment.text === old.text) : -1;
        return matched >= 0 ? matched : Math.min(index, next.segments.length - 1);
      } catch {
        return null;
      }
    },
    [clearCache],
  );

  const runFrom = useCallback(
    async (startIndex: number, run: Run) => {
      const signal = run.controller.signal;
      let index = startIndex;
      while (!signal.aborted) {
        const segments = manifestRef.current?.segments ?? [];
        if (index >= segments.length) break;
        indexRef.current = index;
        setCurrentIndex(index);
        prefetchWindow(index, run);
        let url: string | null = null;
        const pending = !cacheRef.current.get(index)?.url;
        if (pending) setLoading(true);
        try {
          url = await getSegmentAudio(index, run);
        } catch (error) {
          if (error instanceof StaleManifestError) {
            const next = await refreshManifest(index, run);
            if (next !== null) {
              index = next;
              continue;
            }
          } else {
            // 服务端关闭了 TTS / 无权限：本章剩余部分用浏览器朗读。
            markDegraded();
          }
          url = null;
        } finally {
          if (pending) setLoading(false);
        }
        if (signal.aborted) return;
        const segment = (manifestRef.current?.segments ?? [])[index];
        if (!segment) break;
        const played = url ? await playUrl(url, run) : false;
        if (signal.aborted) return;
        if (url && !played) {
          // 音频已拉取但 <audio> 播放失败（例如格式或浏览器策略受限）：累计两次后标记回退，避免静默误报“神经语音”。
          failuresRef.current += 1;
          if (failuresRef.current >= 2) markDegraded();
        }
        if (!played) await speakFallback(segment, run);
        if (signal.aborted) return;
        if (index < segments.length - 1 && segment.pauseAfterMs > 0) {
          await playSilence(segment.pauseAfterMs, run);
        }
        index++;
      }
      if (signal.aborted || runRef.current !== run) return;
      runRef.current = null;
      setActive(false);
      setLoading(false);
      clearCache();
      onChapterEndRef.current();
    },
    [clearCache, getSegmentAudio, markDegraded, playSilence, playUrl, prefetchWindow, refreshManifest, speakFallback],
  );

  // ---------- 控制 ----------

  const resetMediaSession = useCallback(() => {
    if (typeof navigator === "undefined" || !("mediaSession" in navigator)) return;
    try {
      navigator.mediaSession.metadata = null;
      navigator.mediaSession.playbackState = "none";
      for (const action of ["play", "pause", "previoustrack", "nexttrack", "stop"] as MediaSessionAction[]) {
        navigator.mediaSession.setActionHandler(action, null);
      }
    } catch {
      // ignore
    }
  }, []);

  const abortRun = useCallback(() => {
    const run = runRef.current;
    runRef.current = null;
    if (!run) return;
    run.controller.abort();
    if (speakingRef.current && typeof window !== "undefined" && "speechSynthesis" in window) {
      window.speechSynthesis.cancel();
      speakingRef.current = false;
    }
    // 没有进行中的播放时不要 pause()：那会打断 prime() 刚在用户手势里发起的解锁播放。
    audioRef.current?.pause();
    clearCache();
  }, [clearCache]);

  const stop = useCallback(() => {
    abortRun();
    const audio = audioRef.current;
    if (audio) {
      audio.removeAttribute("src");
      try {
        audio.load();
      } catch {
        // ignore
      }
    }
    manifestRef.current = null;
    setManifestState(null);
    setActive(false);
    setLoading(false);
    pausedRef.current = false;
    setPausedState(false);
    degradedRef.current = false;
    setDegradedState(false);
    failuresRef.current = 0;
    resetMediaSession();
  }, [abortRun, resetMediaSession]);

  const pause = useCallback(() => {
    if (!runRef.current) return;
    setPaused(true);
    audioRef.current?.pause();
    if (speakingRef.current) window.speechSynthesis?.pause();
  }, [setPaused]);

  const resume = useCallback(() => {
    if (!runRef.current) return;
    setPaused(false);
    if (speakingRef.current) {
      window.speechSynthesis?.resume();
      return;
    }
    const audio = audioRef.current;
    if (audio && audio.src && audio.paused && !audio.ended) {
      audio.play().catch(() => undefined);
    }
  }, [setPaused]);

  const seek = useCallback(
    (index: number) => {
      const run = runRef.current;
      const segments = manifestRef.current?.segments ?? [];
      if (!run || segments.length === 0) return;
      const target = Math.max(0, Math.min(segments.length - 1, index));
      // 结束当前播放，用新的 run 从目标句继续（保留清单与预取的音频）。
      run.controller.abort();
      if (speakingRef.current) {
        window.speechSynthesis?.cancel();
        speakingRef.current = false;
      }
      audioRef.current?.pause();
      const next: Run = {
        id: ++runCounter.current,
        controller: new AbortController(),
        options: run.options,
        staleRefreshed: run.staleRefreshed,
      };
      runRef.current = next;
      // 旧 run 已中止，其预取请求作废，重新预取。
      clearCache();
      if (pausedRef.current) setPaused(false);
      void runFrom(target, next);
    },
    [clearCache, runFrom, setPaused],
  );

  const controlsRef = useRef({ pause, resume, seek });
  controlsRef.current = { pause, resume, seek };

  const setupMediaSession = useCallback((title: string | undefined) => {
    if (typeof navigator === "undefined" || !("mediaSession" in navigator)) return;
    try {
      navigator.mediaSession.metadata = new MediaMetadata({ title: title || "听书", artist: "NowenReader" });
      navigator.mediaSession.playbackState = "playing";
    } catch {
      // ignore
    }
    const handlers: Array<[MediaSessionAction, () => void]> = [
      ["play", () => controlsRef.current.resume()],
      ["pause", () => controlsRef.current.pause()],
      ["previoustrack", () => controlsRef.current.seek(indexRef.current - 1)],
      ["nexttrack", () => controlsRef.current.seek(indexRef.current + 1)],
      ["stop", () => onExternalStopRef.current?.()],
    ];
    for (const [action, handler] of handlers) {
      try {
        navigator.mediaSession.setActionHandler(action, handler);
      } catch {
        // 不支持的动作
      }
    }
  }, []);

  const prime = useCallback(() => {
    if (typeof window === "undefined" || primedRef.current) return;
    const audio = ensureAudio();
    try {
      audio.src = silenceUrl(40);
      const result = audio.play();
      if (result) {
        result.then(() => {
          primedRef.current = true;
        }).catch(() => undefined);
      }
    } catch {
      // ignore
    }
  }, [ensureAudio]);

  const start = useCallback(
    async (options: NeuralStartOptions): Promise<NeuralStartResult> => {
      if (typeof window === "undefined") return "unavailable";
      abortRun();
      const run: Run = {
        id: ++runCounter.current,
        controller: new AbortController(),
        options,
        staleRefreshed: false,
      };
      runRef.current = run;
      manifestRef.current = null;
      setManifestState(null);
      degradedRef.current = false;
      setDegradedState(false);
      failuresRef.current = 0;
      pausedRef.current = false;
      setPausedState(false);
      setActive(true);
      setLoading(true);
      setCurrentIndex(options.startIndex ?? 0);

      const manifestController = new AbortController();
      const abortManifest = () => manifestController.abort();
      run.controller.signal.addEventListener("abort", abortManifest);
      const timer = setTimeout(abortManifest, options.source === "ai" ? AI_MANIFEST_TIMEOUT_MS : MANIFEST_TIMEOUT_MS);
      let loaded: TtsManifest;
      try {
        loaded = await fetchAudiobookManifest({
          comicId: options.comicId,
          chapterIndex: options.chapterIndex,
          source: options.source,
          voice: options.voice,
          multiVoice: options.multiVoice,
          signal: manifestController.signal,
        });
      } catch {
        if (runRef.current !== run) return "cancelled";
        runRef.current = null;
        setActive(false);
        setLoading(false);
        return "unavailable";
      } finally {
        clearTimeout(timer);
        run.controller.signal.removeEventListener("abort", abortManifest);
      }
      if (runRef.current !== run) return "cancelled";
      if (!loaded.tts?.enabled || loaded.segments.length === 0 || !loaded.segments.some((segment) => segment.audioUrl)) {
        runRef.current = null;
        setActive(false);
        setLoading(false);
        return "unavailable";
      }
      manifestRef.current = loaded;
      setManifestState(loaded);
      let startIndex = options.startIndex ?? 0;
      if (options.expectedContentHash && options.expectedContentHash !== loaded.contentHash) startIndex = 0;
      startIndex = Math.max(0, Math.min(loaded.segments.length - 1, startIndex));
      setCurrentIndex(startIndex);
      setupMediaSession(options.title || loaded.title);

      void (async () => {
        const recap = loaded.recap?.trim();
        if (options.includeRecap && recap && startIndex === 0) {
          try {
            const blob = await synthesizeTts({ text: recap.slice(0, 2900), role: "narrator" }, run.controller.signal);
            const url = URL.createObjectURL(blob);
            const played = await playUrl(url, run);
            URL.revokeObjectURL(url);
            if (!played && !run.controller.signal.aborted) await speakFallback({ text: recap, voiceRole: "narrator" }, run);
          } catch {
            if (!run.controller.signal.aborted) await speakFallback({ text: recap, voiceRole: "narrator" }, run);
          }
          if (!run.controller.signal.aborted) await playSilence(800, run);
        }
        if (runRef.current === run) await runFrom(startIndex, run);
      })();
      return "started";
    },
    [abortRun, playSilence, playUrl, runFrom, setupMediaSession, speakFallback],
  );

  // 卸载时停止并释放资源
  useEffect(() => {
    return () => {
      const run = runRef.current;
      runRef.current = null;
      run?.controller.abort();
      audioRef.current?.pause();
      for (const entry of cacheRef.current.values()) {
        if (entry.url) URL.revokeObjectURL(entry.url);
      }
      cacheRef.current.clear();
      if (typeof navigator !== "undefined" && "mediaSession" in navigator) {
        try {
          navigator.mediaSession.metadata = null;
        } catch {
          // ignore
        }
      }
    };
  }, []);

  return { active, loading, paused, degraded, manifest, currentIndex, prime, start, pause, resume, stop, seek };
}

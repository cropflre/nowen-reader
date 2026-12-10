/**
 * paperSound.ts — Procedural Web Audio API paper page-turn sound synthesizer.
 *
 * Generates realistic, subtle paper-rustle and page-settle acoustics purely in code
 * (zero external audio files, works offline and under any basePath).
 * Each turn subtly varies filter frequencies and envelope timing so repeated turns
 * sound organic rather than mechanical.
 */

const SOUND_PREF_KEY = "nowen-reader:page-flip-sound";

let sharedAudioCtx: AudioContext | null = null;
let lastPlayAt = 0;

function getAudioContext(): AudioContext | null {
  if (typeof window === "undefined") return null;
  const AudioCtx =
    window.AudioContext ||
    (window as unknown as { webkitAudioContext?: typeof AudioContext })
      .webkitAudioContext;
  if (!AudioCtx) return null;
  if (!sharedAudioCtx) {
    try {
      sharedAudioCtx = new AudioCtx();
    } catch {
      return null;
    }
  }
  if (sharedAudioCtx.state === "suspended") {
    void sharedAudioCtx.resume().catch(() => {});
  }
  return sharedAudioCtx;
}

export function loadPageFlipSoundEnabled(): boolean {
  if (typeof window === "undefined") return true;
  try {
    const raw = localStorage.getItem(SOUND_PREF_KEY);
    if (raw === null) return true;
    return raw === "1" || raw === "true";
  } catch {
    return true;
  }
}

export function savePageFlipSoundEnabled(enabled: boolean): void {
  if (typeof window === "undefined") return;
  try {
    localStorage.setItem(SOUND_PREF_KEY, enabled ? "1" : "0");
  } catch {
    // ignore storage errors
  }
}

export interface PaperSoundOptions {
  /** Whether sound is enabled */
  enabled?: boolean;
  /** Flip intensity 0.5..1.5 (e.g., faster flicks sound slightly crisper) */
  intensity?: number;
  /** Paper stock profile: "novel" (softer matte book paper) or "comic" (slightly crisper glossy paper) */
  paperType?: "novel" | "comic";
}

/**
 * Play a synthesized realistic paper-turn sound.
 * Safe to call inside pointer/key handlers; silently no-ops if disabled or unsupported.
 */
export function playPaperTurnSound(options: PaperSoundOptions = {}): void {
  const { enabled = true, intensity = 1, paperType = "novel" } = options;
  if (!enabled) return;

  const nowMs = performance.now();
  if (nowMs - lastPlayAt < 90) return;
  lastPlayAt = nowMs;

  const ctx = getAudioContext();
  if (!ctx) return;

  const now = ctx.currentTime;
  const clampIntensity = Math.min(1.4, Math.max(0.55, intensity));
  const jitter = 0.92 + Math.random() * 0.16;
  const duration = (paperType === "comic" ? 0.24 : 0.28) / Math.sqrt(clampIntensity);

  // ── 1. Pink-ish fibrous noise buffer for realistic paper grain ──
  const sampleRate = ctx.sampleRate;
  const length = Math.max(1, Math.floor(sampleRate * (duration + 0.08)));
  const buffer = ctx.createBuffer(1, length, sampleRate);
  const data = buffer.getChannelData(0);

  let b0 = 0;
  let b1 = 0;
  let b2 = 0;
  for (let i = 0; i < length; i++) {
    const white = Math.random() * 2 - 1;
    // Soft pink-noise filter for warm paper friction instead of harsh static
    b0 = 0.997 * b0 + white * 0.029;
    b1 = 0.985 * b1 + white * 0.032;
    b2 = 0.95 * b2 + white * 0.048;
    const pink = b0 + b1 + b2 + white * 0.06;
    // Slight micro-flutter modulation mimicking paper fibers catching air
    const flutter = 0.85 + 0.15 * Math.sin(i * 0.018);
    data[i] = pink * flutter;
  }

  // ── 2. Primary rustle swoosh (sweeping bandpass filter) ──
  const src = ctx.createBufferSource();
  src.buffer = buffer;

  const bp = ctx.createBiquadFilter();
  bp.type = "bandpass";
  const baseFreq = (paperType === "comic" ? 1350 : 1050) * jitter;
  bp.frequency.setValueAtTime(baseFreq * 0.72, now);
  bp.frequency.exponentialRampToValueAtTime(baseFreq * 2.15, now + duration * 0.42);
  bp.frequency.exponentialRampToValueAtTime(baseFreq * 0.62, now + duration);
  bp.Q.setValueAtTime(paperType === "comic" ? 1.5 : 1.15, now);

  const hiCut = ctx.createBiquadFilter();
  hiCut.type = "lowpass";
  hiCut.frequency.setValueAtTime(paperType === "comic" ? 5600 : 4200, now);

  const gain = ctx.createGain();
  const peakGain = (paperType === "comic" ? 0.2 : 0.17) * clampIntensity;
  gain.gain.setValueAtTime(0.0001, now);
  gain.gain.linearRampToValueAtTime(peakGain * 0.55, now + duration * 0.14);
  gain.gain.linearRampToValueAtTime(peakGain, now + duration * 0.48);
  gain.gain.exponentialRampToValueAtTime(0.0001, now + duration);

  src.connect(bp);
  bp.connect(hiCut);
  hiCut.connect(gain);
  gain.connect(ctx.destination);

  src.start(now);
  src.stop(now + duration + 0.02);

  // ── 3. Soft low-frequency paper-settle thump as the page lands ──
  const settleTime = now + duration * 0.72;
  const osc = ctx.createOscillator();
  osc.type = "triangle";
  osc.frequency.setValueAtTime(165 * jitter, settleTime);
  osc.frequency.exponentialRampToValueAtTime(62, settleTime + 0.065);

  const thumpGain = ctx.createGain();
  thumpGain.gain.setValueAtTime(0.0001, settleTime);
  thumpGain.gain.linearRampToValueAtTime(0.032 * clampIntensity, settleTime + 0.01);
  thumpGain.gain.exponentialRampToValueAtTime(0.0001, settleTime + 0.07);

  osc.connect(thumpGain);
  thumpGain.connect(ctx.destination);
  osc.start(settleTime);
  osc.stop(settleTime + 0.075);
}

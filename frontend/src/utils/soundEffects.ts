import onSoundUrl from '../assets/sounds/on.wav';
import offSoundUrl from '../assets/sounds/off.wav';

type SoundKind = 'on' | 'off';

export interface SoundPlayOptions {
  delayMs?: number;
}

const SOUND_URLS: Record<SoundKind, string> = {
  on: onSoundUrl,
  off: offSoundUrl,
};

const TARGET_GAIN = 0.096;
const MIN_GAIN = 0.0001;
const FADE_IN_SEC = 0.005;
const FADE_OUT_SEC = 0.03;
const INTERRUPT_FADE_SEC = 0.05;

let audioCtx: AudioContext | null = null;
const rawBufferCache: Partial<Record<SoundKind, Promise<ArrayBuffer | null>>> = {};
const decodedCache: Partial<Record<SoundKind, AudioBuffer>> = {};
const decodeInFlight: Partial<Record<SoundKind, Promise<AudioBuffer | null>>> = {};

let activePlayback: { source: AudioBufferSourceNode; gain: GainNode; startTime: number } | null =
  null;
let fallbackAudio: HTMLAudioElement | null = null;
let fallbackTimer: number | null = null;
let playToken = 0;

function getAudioContextConstructor(): typeof AudioContext | null {
  if (typeof window === 'undefined') return null;
  const win = window as Window & { webkitAudioContext?: typeof AudioContext };
  return window.AudioContext || win.webkitAudioContext || null;
}

function prefetchRawBuffer(kind: SoundKind): Promise<ArrayBuffer | null> {
  if (!rawBufferCache[kind]) {
    rawBufferCache[kind] =
      typeof fetch === 'function'
        ? fetch(SOUND_URLS[kind])
            .then((res) => (res.ok ? res.arrayBuffer() : null))
            .catch(() => null)
        : Promise.resolve(null);
  }
  return rawBufferCache[kind]!;
}

// Prefetch raw bytes eagerly on module load so first click has minimal latency,
// while deferring AudioContext creation until an actual user gesture.
if (typeof window !== 'undefined') {
  void prefetchRawBuffer('on');
  void prefetchRawBuffer('off');
}

function getOrCreateContext(): AudioContext | null {
  const Ctor = getAudioContextConstructor();
  if (!Ctor) return null;
  if (!audioCtx || audioCtx.state === 'closed') {
    try {
      audioCtx = new Ctor();
    } catch {
      return null;
    }
  }
  return audioCtx;
}

async function getDecodedBuffer(kind: SoundKind, ctx: AudioContext): Promise<AudioBuffer | null> {
  if (decodedCache[kind]) return decodedCache[kind]!;
  if (decodeInFlight[kind]) return decodeInFlight[kind]!;

  decodeInFlight[kind] = (async () => {
    try {
      const raw = await prefetchRawBuffer(kind);
      if (!raw) return null;
      const decoded = await ctx.decodeAudioData(raw.slice(0));
      decodedCache[kind] = decoded;
      return decoded;
    } catch {
      return null;
    } finally {
      delete decodeInFlight[kind];
    }
  })();

  return decodeInFlight[kind]!;
}

function clearFallbackTimer(): void {
  if (fallbackTimer !== null) {
    window.clearTimeout(fallbackTimer);
    fallbackTimer = null;
  }
}

function stopActivePlaybackSmoothly(ctx: AudioContext): void {
  if (!activePlayback) return;
  const { source, gain, startTime } = activePlayback;
  activePlayback = null;

  try {
    const now = ctx.currentTime;
    gain.gain.cancelScheduledValues(now);
    if (now < startTime) {
      // Scheduled in the future and not audible yet: cancel cleanly without a fade artifact.
      gain.gain.setValueAtTime(MIN_GAIN, now);
      source.stop();
      return;
    }
    const currentGain = Math.max(MIN_GAIN, gain.gain.value);
    gain.gain.setValueAtTime(currentGain, now);
    gain.gain.linearRampToValueAtTime(MIN_GAIN, now + INTERRUPT_FADE_SEC);
    source.stop(now + INTERRUPT_FADE_SEC + 0.01);
  } catch {
    try {
      source.stop();
    } catch {
      // Ignore already-stopped source errors.
    }
  }
}

function playFallbackAudio(kind: SoundKind, delayMs: number, token: number): void {
  if (typeof Audio === 'undefined') return;
  clearFallbackTimer();

  const trigger = () => {
    fallbackTimer = null;
    if (token !== playToken) return;
    try {
      if (fallbackAudio) {
        fallbackAudio.pause();
        fallbackAudio.currentTime = 0;
      }
      const audio = new Audio(SOUND_URLS[kind]);
      audio.volume = TARGET_GAIN;
      fallbackAudio = audio;
      void audio.play().catch(() => {});
    } catch {
      // Silent fallback when audio hardware or autoplay policy blocks playback.
    }
  };

  if (delayMs > 0) {
    fallbackTimer = window.setTimeout(trigger, delayMs);
  } else {
    trigger();
  }
}

/**
 * Plays a subtle, animation-synced ON/OFF tactile sound effect on VPN toggle actions.
 */
export function playVpnToggleSound(nextConnected: boolean, options?: SoundPlayOptions): void {
  const kind: SoundKind = nextConnected ? 'on' : 'off';
  const token = ++playToken;
  const requestedAt = typeof performance !== 'undefined' ? performance.now() : Date.now();
  const rawDelayMs = options?.delayMs ?? 0;
  const delaySec = Math.max(0, (Number.isFinite(rawDelayMs) ? rawDelayMs : 0) / 1000);

  clearFallbackTimer();

  const ctx = getOrCreateContext();
  if (!ctx) {
    playFallbackAudio(kind, delaySec * 1000, token);
    return;
  }

  void (async () => {
    try {
      if (ctx.state === 'suspended') {
        await ctx.resume();
      }
      const buffer = await getDecodedBuffer(kind, ctx);
      if (token !== playToken) return;

      const nowMs = typeof performance !== 'undefined' ? performance.now() : Date.now();
      const elapsedSec = Math.max(0, (nowMs - requestedAt) / 1000);
      const remainingDelaySec = Math.max(0, delaySec - elapsedSec);

      if (!buffer) {
        playFallbackAudio(kind, remainingDelaySec * 1000, token);
        return;
      }

      stopActivePlaybackSmoothly(ctx);

      const source = ctx.createBufferSource();
      source.buffer = buffer;

      const gain = ctx.createGain();
      const now = ctx.currentTime;
      const startAt = now + remainingDelaySec;
      const duration = Math.max(0.05, buffer.duration);
      const fadeInEnd = Math.min(startAt + FADE_IN_SEC, startAt + duration * 0.4);
      const fadeOutStart = Math.max(fadeInEnd, startAt + duration - FADE_OUT_SEC);

      gain.gain.setValueAtTime(MIN_GAIN, now);
      if (startAt > now) {
        gain.gain.setValueAtTime(MIN_GAIN, startAt);
      }
      gain.gain.linearRampToValueAtTime(TARGET_GAIN, fadeInEnd);
      gain.gain.setValueAtTime(TARGET_GAIN, fadeOutStart);
      gain.gain.linearRampToValueAtTime(MIN_GAIN, startAt + duration);

      source.connect(gain);
      gain.connect(ctx.destination);

      const entry = { source, gain, startTime: startAt };
      activePlayback = entry;

      source.onended = () => {
        if (activePlayback === entry) {
          activePlayback = null;
        }
        try {
          source.disconnect();
          gain.disconnect();
        } catch {
          // Ignore cleanup errors.
        }
      };

      source.start(startAt);
    } catch {
      if (token === playToken) {
        const nowMs = typeof performance !== 'undefined' ? performance.now() : Date.now();
        const elapsedSec = Math.max(0, (nowMs - requestedAt) / 1000);
        playFallbackAudio(kind, Math.max(0, delaySec - elapsedSec) * 1000, token);
      }
    }
  })();
}

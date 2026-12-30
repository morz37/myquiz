"use client";

import { useEffect, useRef, useState } from "react";
import { MEDIA_LIMITS, MEDIA_LIMIT_LABEL, formatBytes } from "@/lib/uploads";

export type AudioTarget = "question" | "answer";

export type AudioFragment = {
  blob: Blob;
  start: number;
  end: number;
  size: number;
  name: string;
};

const TARGET_BYTES = Math.floor(MEDIA_LIMITS.audio * 0.95);
const MP3_BITRATES = [192, 160, 128, 112, 96, 80, 64, 48, 32];

function fmtTime(sec: number): string {
  const total = Math.max(0, sec);
  const tenths = Math.round(total * 10);
  const m = Math.floor(tenths / 600);
  const s = (tenths - m * 600) / 10;
  return `${m}:${s.toFixed(1).padStart(4, "0")}`;
}

function pickBitrate(seconds: number): number | null {
  for (const kbps of MP3_BITRATES) {
    if (seconds * kbps * 125 <= TARGET_BYTES) return kbps;
  }
  return null;
}

function toInt16(channel: Float32Array, from: number, to: number): Int16Array {
  const out = new Int16Array(to - from);
  for (let i = from; i < to; i++) {
    let sample = channel[i] ?? 0;
    sample = Math.max(-1, Math.min(1, sample));
    out[i - from] = sample < 0 ? sample * 0x8000 : sample * 0x7fff;
  }
  return out;
}

async function encodeMp3(
  buffer: AudioBuffer,
  startSec: number,
  endSec: number,
  kbps: number,
  onProgress: (fraction: number) => void,
): Promise<Blob> {
  const { Mp3Encoder } = await import("@breezystack/lamejs");
  const sampleRate = buffer.sampleRate;
  const channels = Math.min(2, buffer.numberOfChannels);
  const from = Math.max(0, Math.floor(startSec * sampleRate));
  const to = Math.min(buffer.length, Math.ceil(endSec * sampleRate));
  const total = Math.max(1, to - from);

  const left = buffer.getChannelData(0);
  const right = channels > 1 ? buffer.getChannelData(1) : null;
  const encoder = new Mp3Encoder(channels, sampleRate, kbps);

  const chunk = 1152;
  const parts: Uint8Array[] = [];
  for (let i = from; i < to; i += chunk) {
    const stop = Math.min(to, i + chunk);
    const l = toInt16(left, i, stop);
    const r = right ? toInt16(right, i, stop) : undefined;
    const encoded = r ? encoder.encodeBuffer(l, r) : encoder.encodeBuffer(l);
    if (encoded.length > 0) parts.push(new Uint8Array(encoded));
    if ((i - from) % (chunk * 128) === 0) {
      onProgress((i - from) / total);
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
  }
  const tail = encoder.flush();
  if (tail.length > 0) parts.push(new Uint8Array(tail));
  onProgress(1);
  return new Blob(parts as BlobPart[], { type: "audio/mpeg" });
}

/**
 * Waveform trimmer: pick a fragment of the track and attach it to the question,
 * the answer, or both. Only the selected fragments are saved — a full track is
 * stored as-is, partial fragments are re-encoded to MP3.
 */
export function AudioEditorModal(props: {
  file: File;
  allowAnswer: boolean;
  onApply: (target: AudioTarget, fragment: AudioFragment) => void;
  onClose: () => void;
  /** When set, the selection is capped to this many seconds (short button sounds). */
  maxDuration?: number;
  /** Heading text; defaults to "Редактор музыки". */
  title?: string;
  /** Primary apply button label; defaults to "Сохранить в вопрос". */
  applyLabel?: string;
}) {
  const { file } = props;
  return <AudioEditor key={`${file.name}-${file.size}-${file.lastModified}`} {...props} />;
}

function AudioEditor({
  file,
  allowAnswer,
  onApply,
  onClose,
  maxDuration,
  title,
  applyLabel,
}: {
  file: File;
  allowAnswer: boolean;
  onApply: (target: AudioTarget, fragment: AudioFragment) => void;
  onClose: () => void;
  maxDuration?: number;
  title?: string;
  applyLabel?: string;
}) {
  const [buffer, setBuffer] = useState<AudioBuffer | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [start, setStart] = useState(0);
  const [end, setEnd] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [size, setSize] = useState({ w: 0, h: 0 });
  const [applied, setApplied] = useState<Partial<Record<AudioTarget, string>>>({});
  const [encoding, setEncoding] = useState<number | null>(null);

  const waveWrapRef = useRef<HTMLDivElement>(null);
  const waveRef = useRef<HTMLCanvasElement>(null);
  const overlayRef = useRef<HTMLCanvasElement>(null);
  const ctxRef = useRef<AudioContext | null>(null);
  const sourceRef = useRef<AudioBufferSourceNode | null>(null);
  const rafRef = useRef(0);
  const playFromRef = useRef(0);
  const rangeRef = useRef({ start: 0, end: 0 });
  const sizeRef = useRef({ w: 0, h: 0 });
  const playingRef = useRef(false);
  const dragRef = useRef<{ mode: "start" | "end" | "new"; anchor: number } | null>(null);

  const duration = buffer?.duration ?? 0;
  const minSel = Math.min(0.2, duration);
  // When maxDuration is set (short button sounds), the selection may never be
  // longer than that many seconds.
  const maxSel = maxDuration && maxDuration > 0 ? Math.min(maxDuration, duration) : duration;
  const selection = Math.max(0, end - start);
  const isFullTrack = duration > 0 && start <= 0.05 && end >= duration - 0.05;
  const withinMax = !maxDuration || duration <= maxDuration + 0.05;
  const directUpload = isFullTrack && withinMax && file.size <= MEDIA_LIMITS.audio;
  const kbps = buffer && !directUpload ? pickBitrate(selection) : null;
  const estBytes = directUpload
    ? file.size
    : kbps
      ? Math.ceil(selection * kbps * 125)
      : buffer
        ? Number.MAX_SAFE_INTEGER
        : 0;
  const tooBig = Boolean(buffer) && !directUpload && kbps === null;
  const busy = encoding !== null;

  useEffect(() => {
    rangeRef.current = { start, end };
  }, [start, end]);

  useEffect(() => {
    sizeRef.current = size;
  }, [size]);

  // ---- decode ----
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const raw = await file.arrayBuffer();
        const Ctor: typeof AudioContext =
          window.AudioContext ?? (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext!;
        const ctx = ctxRef.current ?? new Ctor();
        ctxRef.current = ctx;
        const decoded = await ctx.decodeAudioData(raw);
        if (cancelled) return;
        if (decoded.duration > 15 * 60) {
          setError("Трек слишком длинный для редактора (максимум 15 минут).");
          return;
        }
        setBuffer(decoded);
        setStart(0);
        setEnd(maxDuration && maxDuration > 0 ? Math.min(decoded.duration, maxDuration) : decoded.duration);
        setApplied({});
      } catch {
        if (!cancelled) setError("Не удалось прочитать аудиофайл. Попробуйте другой формат (MP3, M4A, WAV).");
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [file, maxDuration]);

  // ---- cleanup ----
  useEffect(() => {
    return () => {
      const src = sourceRef.current;
      if (src) {
        try {
          src.onended = null;
          src.stop();
        } catch {
          /* already stopped */
        }
      }
      cancelAnimationFrame(rafRef.current);
      void ctxRef.current?.close();
    };
  }, []);

  // ---- resize ----
  useEffect(() => {
    const el = waveWrapRef.current;
    if (!el) return;
    const measure = () => {
      const rect = el.getBoundingClientRect();
      setSize({ w: Math.max(1, Math.round(rect.width)), h: Math.max(1, Math.round(rect.height)) });
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [buffer]);

  // ---- drawing ----
  useEffect(() => {
    if (!buffer) return;
    drawWave();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [buffer, size.w, size.h]);

  useEffect(() => {
    if (!buffer) return;
    drawOverlay(playingRef.current ? playheadTime() : null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [buffer, start, end, size.w, size.h, playing]);

  function prepareCanvas(canvas: HTMLCanvasElement): CanvasRenderingContext2D | null {
    const dpr = window.devicePixelRatio || 1;
    const { w, h } = sizeRef.current;
    canvas.width = Math.max(1, Math.round(w * dpr));
    canvas.height = Math.max(1, Math.round(h * dpr));
    const ctx = canvas.getContext("2d");
    if (!ctx) return null;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    return ctx;
  }

  function drawWave() {
    const canvas = waveRef.current;
    if (!canvas || !buffer) return;
    const ctx = prepareCanvas(canvas);
    if (!ctx) return;
    const { w: W, h: H } = sizeRef.current;
    const len = buffer.length;
    const channels: Float32Array[] = [];
    for (let c = 0; c < buffer.numberOfChannels; c++) channels.push(buffer.getChannelData(c));
    const mid = H / 2;

    ctx.clearRect(0, 0, W, H);
    ctx.fillStyle = "rgba(129,140,248,0.7)";
    for (let x = 0; x < W; x++) {
      const from = Math.floor((x / W) * len);
      const to = Math.max(from + 1, Math.floor(((x + 1) / W) * len));
      const step = Math.max(1, Math.floor((to - from) / 24));
      let min = 1;
      let max = -1;
      for (let i = from; i < to; i += step) {
        let v = 0;
        for (const ch of channels) v += ch[i];
        v /= channels.length;
        if (v < min) min = v;
        if (v > max) max = v;
      }
      const y1 = mid - max * (mid - 2);
      const y2 = mid - min * (mid - 2);
      ctx.fillRect(x, y1, 1, Math.max(1, y2 - y1));
    }
  }

  function drawOverlay(playhead: number | null) {
    const canvas = overlayRef.current;
    if (!canvas || !buffer || duration <= 0) return;
    const ctx = prepareCanvas(canvas);
    if (!ctx) return;
    const { w: W, h: H } = sizeRef.current;
    const { start: s, end: e } = rangeRef.current;
    const x0 = (s / duration) * W;
    const x1 = (e / duration) * W;

    ctx.clearRect(0, 0, W, H);
    ctx.fillStyle = "rgba(0,0,0,0.55)";
    ctx.fillRect(0, 0, x0, H);
    ctx.fillRect(x1, 0, W - x1, H);

    ctx.strokeStyle = "rgba(99,102,241,0.9)";
    ctx.lineWidth = 1;
    ctx.strokeRect(x0 + 0.5, 0.5, Math.max(0, x1 - x0 - 1), H - 1);

    ctx.fillStyle = "rgba(165,180,252,1)";
    ctx.fillRect(Math.max(0, x0 - 2), 0, 4, H);
    ctx.fillRect(Math.max(0, Math.min(W - 4, x1 - 2)), 0, 4, H);

    if (playhead !== null && playhead >= s - 0.001 && playhead <= e + 0.001) {
      const xp = Math.max(0, Math.min(W, (playhead / duration) * W));
      ctx.fillStyle = "rgba(248,113,113,0.95)";
      ctx.fillRect(xp - 1, 0, 2, H);
    }
  }

  // ---- playback ----
  function playheadTime(): number {
    const ctx = ctxRef.current;
    if (!ctx) return rangeRef.current.start;
    return rangeRef.current.start + Math.max(0, ctx.currentTime - playFromRef.current);
  }

  function stopPlayback() {
    const src = sourceRef.current;
    sourceRef.current = null;
    if (src) {
      try {
        src.onended = null;
        src.stop();
      } catch {
        /* already stopped */
      }
    }
    cancelAnimationFrame(rafRef.current);
    playingRef.current = false;
    setPlaying(false);
    if (buffer) drawOverlay(null);
  }

  function togglePlay() {
    const ctx = ctxRef.current;
    if (!ctx || !buffer) return;
    if (playingRef.current) {
      stopPlayback();
      return;
    }
    const src = ctx.createBufferSource();
    src.buffer = buffer;
    src.connect(ctx.destination);
    if (ctx.state === "suspended") void ctx.resume();
    const s = rangeRef.current.start;
    playFromRef.current = ctx.currentTime;
    src.onended = () => {
      if (sourceRef.current !== src) return;
      sourceRef.current = null;
      cancelAnimationFrame(rafRef.current);
      playingRef.current = false;
      setPlaying(false);
      drawOverlay(null);
    };
    sourceRef.current = src;
    src.start(0, s, Math.max(0, rangeRef.current.end - s));
    playingRef.current = true;
    setPlaying(true);
    const tick = () => {
      if (!playingRef.current) return;
      drawOverlay(playheadTime());
      rafRef.current = requestAnimationFrame(tick);
    };
    tick();
  }

  // ---- selection ----
  function timeAt(clientX: number): number {
    const canvas = overlayRef.current;
    if (!canvas || duration <= 0) return 0;
    const rect = canvas.getBoundingClientRect();
    const frac = (clientX - rect.left) / Math.max(1, rect.width);
    return Math.max(0, Math.min(duration, frac * duration));
  }

  function grabThreshold(): number {
    const canvas = overlayRef.current;
    const width = canvas ? canvas.getBoundingClientRect().width : 1;
    return Math.max(0.05, (8 / Math.max(1, width)) * duration);
  }

  function clampStartValue(v: number): number {
    let s = Math.max(0, Math.min(v, end - minSel));
    if (end - s > maxSel) s = end - maxSel;
    return s;
  }

  function clampEndValue(v: number): number {
    let e = Math.min(duration, Math.max(v, start + minSel));
    if (e - start > maxSel) e = start + maxSel;
    return e;
  }

  function setRange(s: number, e: number) {
    let ns = Math.max(0, Math.min(s, duration));
    let ne = Math.max(0, Math.min(e, duration));
    if (ne < ns) [ns, ne] = [ne, ns];
    if (ne - ns > maxSel) ne = ns + maxSel;
    setStart(ns);
    setEnd(ne);
  }

  function onPointerDown(e: React.PointerEvent<HTMLCanvasElement>) {
    if (!buffer) return;
    stopPlayback();
    const t = timeAt(e.clientX);
    const th = grabThreshold();
    const dS = Math.abs(t - start);
    const dE = Math.abs(t - end);
    if (dS <= th && dS <= dE) {
      dragRef.current = { mode: "start", anchor: t };
    } else if (dE <= th) {
      dragRef.current = { mode: "end", anchor: t };
    } else {
      dragRef.current = { mode: "new", anchor: t };
      setRange(t, t);
    }
    e.currentTarget.setPointerCapture(e.pointerId);
  }

  function onPointerMove(e: React.PointerEvent<HTMLCanvasElement>) {
    const drag = dragRef.current;
    if (!drag || !buffer) return;
    const t = timeAt(e.clientX);
    if (drag.mode === "start") {
      setStart(clampStartValue(t));
    } else if (drag.mode === "end") {
      setEnd(clampEndValue(t));
    } else {
      const a = drag.anchor;
      let s = Math.min(a, t);
      let e = Math.max(a, t);
      if (e - s > maxSel) {
        if (t >= a) e = s + maxSel;
        else s = e - maxSel;
      }
      setRange(s, e);
    }
  }

  function onPointerUp(e: React.PointerEvent<HTMLCanvasElement>) {
    const drag = dragRef.current;
    dragRef.current = null;
    if (e.currentTarget.hasPointerCapture(e.pointerId)) {
      e.currentTarget.releasePointerCapture(e.pointerId);
    }
    if (drag?.mode === "new" && end - start < minSel) {
      const center = Math.max(0, Math.min(duration, start));
      setRange(center - minSel / 2, center + minSel / 2);
    }
  }

  // ---- fragment ----
  async function apply(target: AudioTarget) {
    if (!buffer || busy || tooBig) return;
    setError(null);
    stopPlayback();

    if (directUpload) {
      onApply(target, { blob: file, start, end, size: file.size, name: file.name });
      setApplied((a) => ({
        ...a,
        [target]: `полный трек · ${formatBytes(file.size)}`,
      }));
      return;
    }

    if (kbps === null) return;
    const bitrate: number = kbps;
    setEncoding(0);
    try {
      const blob = await encodeMp3(buffer, start, end, bitrate, (fraction) => setEncoding(fraction));
      if (blob.size > MEDIA_LIMITS.audio) {
        setError(`Фрагмент весит ${formatBytes(blob.size)} — больше лимита ${MEDIA_LIMIT_LABEL.audio}. Выберите фрагмент короче.`);
        return;
      }
      onApply(target, {
        blob,
        start,
        end,
        size: blob.size,
        name: `fragment-${target}.mp3`,
      });
      setApplied((a) => ({
        ...a,
        [target]: `${fmtTime(start)} – ${fmtTime(end)} · ${formatBytes(blob.size)} · MP3 ${bitrate} кбит/с`,
      }));
    } catch {
      setError("Не удалось закодировать фрагмент. Попробуйте выбрать другую область.");
    } finally {
      setEncoding(null);
    }
  }

  return (
    <div className="scrim fixed inset-0 z-50 flex items-center justify-center p-4">
      <div className="panel flex max-h-[92vh] w-full max-w-2xl flex-col overflow-auto rounded-3xl border border-white/10 p-5 shadow-2xl backdrop-blur-xl">
        <div className="flex items-start justify-between gap-3">
          <div>
            <h2 className="text-lg font-semibold text-white/90">{title ?? "Редактор музыки"}</h2>
            <p className="mt-0.5 truncate text-xs text-white/50">
              {file.name} · {formatBytes(file.size)}
            </p>
          </div>
          {buffer && (
            <button
              type="button"
              onClick={togglePlay}
              disabled={busy}
              className="rounded-xl border border-white/15 px-3 py-2 text-sm text-white/85 transition hover:bg-white/5 disabled:opacity-50"
            >
              {playing ? "■ Стоп" : "▶ Прослушать фрагмент"}
            </button>
          )}
        </div>

        {error && <p className="mt-3 text-sm text-red-400">{error}</p>}
        {!buffer && !error && <p className="mt-6 text-center text-sm text-white/50">Читаем аудио…</p>}

        {buffer && (
          <>
            <div
              ref={waveWrapRef}
              className="relative mt-4 h-40 w-full touch-none overflow-hidden rounded-2xl bg-black/60"
            >
              <canvas ref={waveRef} className="absolute inset-0 h-full w-full" />
              <canvas
                ref={overlayRef}
                className="absolute inset-0 h-full w-full cursor-crosshair"
                onPointerDown={onPointerDown}
                onPointerMove={onPointerMove}
                onPointerUp={onPointerUp}
                onPointerCancel={onPointerUp}
              />
            </div>
            <p className="mt-1 text-xs text-white/40">
              Выделите фрагмент мышью: тяните за края или нарисуйте область заново
            </p>
            {maxDuration ? (
              <p className="mt-1 text-xs text-white/50">
                Звук кнопки — не длиннее {maxDuration} с; фрагмент длиннее выделить не получится.
              </p>
            ) : null}

            <div className="mt-3 grid gap-2 sm:grid-cols-2">
              <label className="text-xs text-white/60">
                Начало: {fmtTime(start)}
                <input
                  type="range"
                  min={0}
                  max={duration}
                  step={0.01}
                  value={start}
                  onChange={(e) => setStart(clampStartValue(Number(e.target.value)))}
                  className="mt-1 w-full"
                />
              </label>
              <label className="text-xs text-white/60">
                Конец: {fmtTime(end)}
                <input
                  type="range"
                  min={0}
                  max={duration}
                  step={0.01}
                  value={end}
                  onChange={(e) => setEnd(clampEndValue(Number(e.target.value)))}
                  className="mt-1 w-full"
                />
              </label>
            </div>

            <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm">
              <span className="text-white/70">
                Фрагмент: <span className="font-semibold text-white/95">{fmtTime(selection)}</span>
              </span>
              <span className={tooBig ? "text-red-400" : "text-white/50"}>
                {directUpload
                  ? `${formatBytes(file.size)} — полный трек сохраним как есть`
                  : kbps
                    ? `≈ ${formatBytes(estBytes)} (MP3 ${kbps} кбит/с)`
                    : "слишком длинный фрагмент"}
              </span>
              <span className="text-white/40">полный трек: {fmtTime(duration)}</span>
            </div>

            {(applied.question || applied.answer) && (
              <div className="mt-3 flex flex-col gap-1 rounded-xl border border-emerald-400/30 bg-emerald-500/10 px-3 py-2 text-xs text-emerald-100">
                {applied.question && <span>✓ Фрагмент вопроса: {applied.question}</span>}
                {applied.answer && <span>✓ Фрагмент ответа: {applied.answer}</span>}
                <span className="text-emerald-200/70">Файлы загрузятся при сохранении вопроса — сохранятся только выбранные фрагменты.</span>
              </div>
            )}

            {tooBig && (
              <p className="mt-2 text-sm text-red-400">
                Даже в сжатом виде фрагмент не укладывается в {MEDIA_LIMIT_LABEL.audio}. Сократите выделение.
              </p>
            )}

            {encoding !== null && (
              <div className="mt-3">
                <div className="flex items-center justify-between text-xs text-white/60">
                  <span>Кодируем фрагмент…</span>
                  <span>{Math.round(encoding * 100)}%</span>
                </div>
                <div className="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-white/10">
                  <div className="h-full rounded-full bg-indigo-400" style={{ width: `${encoding * 100}%` }} />
                </div>
              </div>
            )}

            <div className="mt-4 flex flex-wrap gap-2">
              <button
                type="button"
                onClick={() => void apply("question")}
                disabled={tooBig || busy}
                className="accent-solid rounded-xl px-4 py-2 text-sm font-semibold text-white transition disabled:opacity-50"
              >
                {busy ? "Кодируем…" : (applyLabel ?? "Сохранить в вопрос")}
              </button>
              {allowAnswer && (
                <button
                  type="button"
                  onClick={() => void apply("answer")}
                  disabled={tooBig || busy}
                  className="rounded-xl border border-emerald-400/40 bg-emerald-500/10 px-4 py-2 text-sm font-semibold text-emerald-100 transition hover:bg-emerald-500/20 disabled:opacity-50"
                >
                  Сохранить в ответ
                </button>
              )}
              <button
                type="button"
                onClick={() => {
                  stopPlayback();
                  onClose();
                }}
                disabled={busy}
                className="ml-auto rounded-xl border border-white/15 px-4 py-2 text-sm text-white/80 transition hover:bg-white/5 disabled:opacity-50"
              >
                Закрыть
              </button>
            </div>
          </>
        )}

        {!buffer && error && (
          <div className="mt-4 flex justify-end">
            <button
              type="button"
              onClick={onClose}
              className="rounded-xl border border-white/15 px-4 py-2 text-sm text-white/80 transition hover:bg-white/5"
            >
              Закрыть
            </button>
          </div>
        )}
      </div>
    </div>
  );
}

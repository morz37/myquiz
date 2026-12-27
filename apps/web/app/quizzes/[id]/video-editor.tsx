"use client";

import { useEffect, useRef, useState } from "react";
import { formatBytes } from "@/lib/uploads";

const MAX_OUTPUT_DIM = 1280;
const MAX_FRAGMENT_S = 120;
const MIN_FRAGMENT_S = 0.5;
const ASPECTS: Array<{ label: string; value: number | undefined }> = [
  { label: "Оригинал", value: undefined },
  { label: "16:9", value: 16 / 9 },
  { label: "1:1", value: 1 },
  { label: "9:16", value: 9 / 16 },
];

function fmtTime(sec: number): string {
  const total = Math.max(0, sec);
  const tenths = Math.round(total * 10);
  const m = Math.floor(tenths / 600);
  const s = (tenths - m * 600) / 10;
  return `${m}:${s.toFixed(1).padStart(4, "0")}`;
}

function rotateSize(width: number, height: number, rotation: number) {
  const rotRad = (rotation * Math.PI) / 180;
  return {
    width: Math.abs(Math.cos(rotRad) * width) + Math.abs(Math.sin(rotRad) * height),
    height: Math.abs(Math.sin(rotRad) * width) + Math.abs(Math.cos(rotRad) * height),
  };
}

type Geometry = {
  outW: number;
  outH: number;
  cropX: number;
  cropY: number;
  scaleTotal: number;
  boxW: number;
  boxH: number;
  rotRad: number;
  vw: number;
  vh: number;
};

function computeGeometry(
  vw: number,
  vh: number,
  rotationDeg: number,
  aspect: number | undefined,
  scale: number,
): Geometry {
  const rotRad = (rotationDeg * Math.PI) / 180;
  const { width: boxW, height: boxH } = rotateSize(vw, vh, rotationDeg);
  let cropW = boxW;
  let cropH = boxH;
  if (aspect) {
    cropH = boxH;
    cropW = cropH * aspect;
    if (cropW > boxW) {
      cropW = boxW;
      cropH = cropW / aspect;
    }
  }
  const cropX = (boxW - cropW) / 2;
  const cropY = (boxH - cropH) / 2;
  const cap = Math.min(1, MAX_OUTPUT_DIM / Math.max(cropW, cropH));
  const scaleTotal = scale * cap;
  return {
    outW: Math.max(2, Math.round(cropW * scaleTotal)),
    outH: Math.max(2, Math.round(cropH * scaleTotal)),
    cropX,
    cropY,
    scaleTotal,
    boxW,
    boxH,
    rotRad,
    vw,
    vh,
  };
}

function drawVideoFrame(ctx: CanvasRenderingContext2D, video: HTMLVideoElement, g: Geometry) {
  ctx.setTransform(1, 0, 0, 1, 0, 0);
  ctx.clearRect(0, 0, g.outW, g.outH);
  ctx.save();
  ctx.scale(g.scaleTotal, g.scaleTotal);
  ctx.translate(-g.cropX, -g.cropY);
  ctx.translate(g.boxW / 2, g.boxH / 2);
  ctx.rotate(g.rotRad);
  ctx.drawImage(video, -g.vw / 2, -g.vh / 2);
  ctx.restore();
}

function pickMime(): string {
  const candidates = [
    "video/webm;codecs=vp9,opus",
    "video/webm;codecs=vp8,opus",
    "video/webm",
    "video/mp4",
  ];
  for (const c of candidates) {
    try {
      if (typeof MediaRecorder !== "undefined" && MediaRecorder.isTypeSupported(c)) return c;
    } catch {
      /* ignore */
    }
  }
  return "video/webm";
}

function exportSupported(): boolean {
  return (
    typeof MediaRecorder !== "undefined" &&
    typeof HTMLCanvasElement !== "undefined" &&
    typeof HTMLCanvasElement.prototype.captureStream === "function"
  );
}

export type VideoTarget = "question" | "answer";

/**
 * Video editor: rotate, crop (centered aspect presets), resize and pick a
 * fragment (start + length up to 2 minutes). Pressing play seeks to the chosen
 * start and plays from there; pressing a save button renders the fragment right
 * away (silently, with playback stopped) and attaches it to the question or the
 * answer.
 */
export function VideoEditorModal({
  file,
  maxBytes,
  allowAnswer,
  onApply,
  onClose,
}: {
  file: File;
  maxBytes: number;
  allowAnswer: boolean;
  onApply: (target: VideoTarget, blob: Blob, ext: string) => void;
  onClose: () => void;
}) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const graphRef = useRef<{ ctx: AudioContext; dest: MediaStreamAudioDestinationNode; monitor: GainNode } | null>(null);
  const rafRef = useRef(0);
  const geomRef = useRef<Geometry | null>(null);

  const [dims, setDims] = useState<{ w: number; h: number; duration: number } | null>(null);
  const [rotation, setRotation] = useState(0);
  const [aspect, setAspect] = useState<number | undefined>(16 / 9);
  const [scale, setScale] = useState(1);
  const [trimStart, setTrimStart] = useState(0);
  const [trimLength, setTrimLength] = useState(0);
  const [current, setCurrent] = useState(0);
  const [exporting, setExporting] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [playing, setPlaying] = useState(false);
  const [applied, setApplied] = useState<Partial<Record<VideoTarget, string>>>({});
  const [srcUrl] = useState(() => URL.createObjectURL(file));
  const supported = exportSupported();

  const duration = dims?.duration ?? 0;
  const maxLength = Math.max(MIN_FRAGMENT_S, Math.min(MAX_FRAGMENT_S, duration - trimStart));
  const end = Math.min(duration, trimStart + Math.min(trimLength, maxLength));
  const clipDuration = Math.max(MIN_FRAGMENT_S, end - trimStart);
  const busy = exporting !== null;
  const ext = (file.name.split(".").pop() ?? "mp4").toLowerCase();
  const canAttachAsIs = file.size <= maxBytes;

  const geometry = dims ? computeGeometry(dims.w, dims.h, rotation, aspect, scale) : null;
  useEffect(() => {
    geomRef.current = geometry;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [geometry?.outW, geometry?.outH, rotation, aspect, scale]);

  // muted looping preview mirrored on the canvas
  useEffect(() => {
    const draw = () => {
      const video = videoRef.current;
      const canvas = canvasRef.current;
      const g = geomRef.current;
      if (video && canvas && g) {
        if (canvas.width !== g.outW || canvas.height !== g.outH) {
          canvas.width = g.outW;
          canvas.height = g.outH;
        }
        const ctx = canvas.getContext("2d");
        if (ctx && video.readyState >= 2) drawVideoFrame(ctx, video, g);
      }
      rafRef.current = requestAnimationFrame(draw);
    };
    draw();
    return () => cancelAnimationFrame(rafRef.current);
  }, []);

  useEffect(() => {
    return () => {
      const graph = graphRef.current;
      graphRef.current = null;
      if (graph) void graph.ctx.close();
    };
  }, []);

  function seekTo(time: number) {
    const video = videoRef.current;
    if (!video || !duration) return;
    video.currentTime = Math.max(0, Math.min(duration, time));
    setCurrent(video.currentTime);
  }

  function setStart(value: number) {
    if (duration <= 0) return;
    const s = Math.max(0, Math.min(value, Math.max(0, duration - MIN_FRAGMENT_S)));
    setTrimStart(s);
    if (s + trimLength > duration) setTrimLength(Math.max(MIN_FRAGMENT_S, duration - s));
    if (!busy) seekTo(s);
  }

  function setLength(value: number) {
    if (duration <= 0) return;
    setTrimLength(Math.max(MIN_FRAGMENT_S, Math.min(value, maxLength)));
  }

  function playPreview() {
    const video = videoRef.current;
    if (!video || busy) return;
    video.muted = false;
    video.currentTime = trimStart;
    setCurrent(trimStart);
    void video.play().catch(() => {});
  }

  function pausePreview() {
    videoRef.current?.pause();
  }

  function stopPreview() {
    const video = videoRef.current;
    if (!video) return;
    video.pause();
    video.currentTime = trimStart;
    setCurrent(trimStart);
  }

  async function exportVideo(target: VideoTarget) {
    const video = videoRef.current;
    if (!video || !dims || duration <= 0 || busy) return;
    if (!supported) return;
    setError(null);
    const g = computeGeometry(dims.w, dims.h, rotation, aspect, scale);
    const clip = clipDuration;

    const canvas = document.createElement("canvas");
    canvas.width = g.outW;
    canvas.height = g.outH;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    const stream = canvas.captureStream(30);
    let monitor: GainNode | null = null;
    try {
      let graph = graphRef.current;
      if (!graph) {
        const Ctor: typeof AudioContext =
          window.AudioContext ?? (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext!;
        const audioCtx = new Ctor();
        const source = audioCtx.createMediaElementSource(video);
        const dest = audioCtx.createMediaStreamDestination();
        // Monitor path: sound is heard during normal preview and muted while
        // rendering. The recorder path always receives the full audio.
        const gain = audioCtx.createGain();
        source.connect(dest);
        source.connect(gain);
        gain.connect(audioCtx.destination);
        graph = { ctx: audioCtx, dest, monitor: gain };
        graphRef.current = graph;
      }
      monitor = graph.monitor;
      for (const track of graph.dest.stream.getAudioTracks()) stream.addTrack(track);
      if (graph.ctx.state === "suspended") await graph.ctx.resume();
    } catch {
      /* export without audio */
    }

    const mime = pickMime();
    const videoBitrate = Math.min(2_500_000, Math.max(400_000, Math.floor((maxBytes * 8 * 0.85) / clip)));
    let recorder: MediaRecorder;
    try {
      recorder = new MediaRecorder(stream, {
        mimeType: mime,
        videoBitsPerSecond: videoBitrate,
        audioBitsPerSecond: 128_000,
      });
    } catch {
      setError("Браузер не поддерживает перекодирование видео.");
      return;
    }

    const chunks: BlobPart[] = [];
    recorder.ondataavailable = (e) => {
      if (e.data.size > 0) chunks.push(e.data);
    };
    const finished = new Promise<Blob>((resolve) => {
      recorder.onstop = () => resolve(new Blob(chunks, { type: mime.split(";")[0] }));
    });

    setExporting(0);
    if (monitor) monitor.gain.setValueAtTime(0, monitor.context.currentTime);
    video.pause();
    video.muted = false;
    await new Promise<void>((resolve) => {
      const onSeeked = () => {
        video.removeEventListener("seeked", onSeeked);
        resolve();
      };
      video.addEventListener("seeked", onSeeked);
      video.currentTime = trimStart;
    });

    try {
      recorder.start(250);
      await video.play();
      await new Promise<void>((resolve) => {
        const step = () => {
          drawVideoFrame(ctx, video, g);
          setExporting(Math.min(1, (video.currentTime - trimStart) / clip));
          if (video.currentTime >= end - 0.03 || video.ended) {
            resolve();
            return;
          }
          rafRef.current = requestAnimationFrame(step);
        };
        step();
      });
      video.pause();
      recorder.stop();
      const blob = await finished;
      if (blob.size === 0) {
        setError("Не удалось сохранить видео. Попробуйте ещё раз.");
        return;
      }
      if (blob.size > maxBytes) {
        setError(
          `Получилось ${formatBytes(blob.size)} — больше лимита ${formatBytes(maxBytes)}. Сократите фрагмент или уменьшите масштаб.`,
        );
        return;
      }
      onApply(target, blob, mime.includes("mp4") ? "mp4" : "webm");
      setApplied((a) => ({
        ...a,
        [target]: `${fmtTime(trimStart)} – ${fmtTime(end)} · ${formatBytes(blob.size)}`,
      }));
    } catch {
      setError("Рендер видео прерван.");
      try {
        recorder.stop();
      } catch {
        /* already stopped */
      }
    } finally {
      setExporting(null);
      if (monitor) monitor.gain.setValueAtTime(1, monitor.context.currentTime);
      video.muted = false;
      video.pause();
      video.currentTime = trimStart;
      setCurrent(trimStart);
    }
  }

  function attachAsIs(target: VideoTarget) {
    if (!canAttachAsIs) {
      setError(`Файл больше ${formatBytes(maxBytes)} — добавить без обработки нельзя.`);
      return;
    }
    setError(null);
    onApply(target, file, ext);
    setApplied((a) => ({ ...a, [target]: `исходный файл · ${formatBytes(file.size)}` }));
  }

  return (
    <div className="scrim fixed inset-0 z-50 flex items-center justify-center p-4">
      <div className="panel flex max-h-[92vh] w-full max-w-2xl flex-col overflow-auto rounded-3xl border border-white/10 p-5 shadow-2xl backdrop-blur-xl">
        <div className="flex items-start justify-between gap-3">
          <div>
            <h2 className="text-lg font-semibold text-white/90">Редактор видео</h2>
            <p className="mt-0.5 truncate text-xs text-white/50">
              {file.name} · {formatBytes(file.size)}
            </p>
          </div>
          <div className="flex gap-2">
            <button
              type="button"
              title="Повернуть влево"
              onClick={() => setRotation((r) => (r + 270) % 360)}
              className="rounded-xl border border-white/15 px-3 py-1.5 text-sm text-white/85 transition hover:bg-white/5"
            >
              ⟲
            </button>
            <button
              type="button"
              title="Повернуть вправо"
              onClick={() => setRotation((r) => (r + 90) % 360)}
              className="rounded-xl border border-white/15 px-3 py-1.5 text-sm text-white/85 transition hover:bg-white/5"
            >
              ⟳
            </button>
          </div>
        </div>

        <div className="relative mt-4 flex h-64 w-full items-center justify-center overflow-hidden rounded-2xl bg-black">
          <video
            ref={videoRef}
            src={srcUrl}
            loop
            playsInline
            preload="auto"
            onLoadedMetadata={(e) => {
              const v = e.currentTarget;
              if (Number.isFinite(v.duration)) {
                setDims({ w: v.videoWidth, h: v.videoHeight, duration: v.duration });
                setTrimStart(0);
                setTrimLength(Math.min(MAX_FRAGMENT_S, Math.max(MIN_FRAGMENT_S, v.duration)));
              } else {
                setDims({ w: v.videoWidth, h: v.videoHeight, duration: 0 });
                v.currentTime = 1e7;
              }
              v.play().catch(() => {
                // Autoplay with sound may be blocked: keep the preview moving
                // silently until the user presses play.
                v.muted = true;
                void v.play().catch(() => {});
              });
            }}
            onDurationChange={(e) => {
              const v = e.currentTarget;
              if (!Number.isFinite(v.duration) || v.duration <= 0) return;
              setDims((d) => (d && d.duration >= v.duration ? d : { w: v.videoWidth, h: v.videoHeight, duration: v.duration }));
              setTrimStart(0);
              setTrimLength(Math.min(MAX_FRAGMENT_S, Math.max(MIN_FRAGMENT_S, v.duration)));
              v.currentTime = 0;
            }}
            onTimeUpdate={(e) => {
              const v = e.currentTarget;
              if (busy) return;
              setCurrent(v.currentTime);
              if (duration > 0 && v.currentTime > end) v.currentTime = trimStart;
            }}
            onPlay={() => setPlaying(true)}
            onPause={() => setPlaying(false)}
            onEnded={() => setPlaying(false)}
            className="pointer-events-none absolute inset-0 h-full w-full opacity-0"
          />
          <canvas ref={canvasRef} className="max-h-full max-w-full rounded-2xl" />
          {!dims && <p className="absolute text-sm text-white/50">Читаем видео…</p>}
          {busy && (
            <div className="absolute inset-0 flex flex-col items-center justify-center gap-2 rounded-2xl bg-black/75">
              <p className="text-sm font-semibold text-white/85">Рендер фрагмента…</p>
              <div className="h-1.5 w-2/3 overflow-hidden rounded-full bg-white/15">
                <div className="h-full rounded-full bg-indigo-400 transition-[width]" style={{ width: `${(exporting ?? 0) * 100}%` }} />
              </div>
              <p className="text-xs text-white/55">{Math.round((exporting ?? 0) * 100)}% · воспроизведение остановлено</p>
            </div>
          )}
        </div>

        <div className="mt-3 flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={playing ? pausePreview : playPreview}
            disabled={!dims || busy}
            className="accent-solid rounded-xl px-4 py-2 text-sm font-semibold text-white transition disabled:opacity-50"
          >
            {playing ? "⏸ Пауза" : "▶ Играть"}
          </button>
          <button
            type="button"
            onClick={stopPreview}
            disabled={!dims || busy}
            className="rounded-xl border border-white/15 px-4 py-2 text-sm text-white/85 transition hover:bg-white/5 disabled:opacity-50"
          >
            ■ Стоп
          </button>
          <span className="text-xs text-white/45">🔊 Звук включён</span>
          <span className="ml-auto text-xs text-white/45">
            Позиция: {fmtTime(current)} / {fmtTime(duration)}
          </span>
        </div>

        <div className="mt-3 flex flex-wrap items-center gap-2">
          {ASPECTS.map((a) => (
            <button
              key={a.label}
              type="button"
              onClick={() => setAspect(a.value)}
              disabled={busy}
              className={`rounded-xl border px-3 py-1.5 text-xs font-semibold transition disabled:opacity-50 ${
                aspect === a.value
                  ? "border-indigo-400/70 bg-indigo-500/20 text-white"
                  : "border-white/15 text-white/70 hover:bg-white/5"
              }`}
            >
              {a.label}
            </button>
          ))}
          <label className="ml-auto flex items-center gap-2 text-xs text-white/60">
            Размер: {Math.round(scale * 100)}%
            <input
              type="range"
              min={0.25}
              max={1}
              step={0.05}
              value={scale}
              onChange={(e) => setScale(Number(e.target.value))}
              disabled={busy}
              className="w-28"
            />
          </label>
        </div>

        {dims && duration > 0 ? (
          <>
            <label className="mt-3 block text-xs text-white/60">
              Начало фрагмента: {fmtTime(trimStart)}
              <input
                type="range"
                min={0}
                max={duration}
                step={0.1}
                value={trimStart}
                onChange={(e) => setStart(Number(e.target.value))}
                className="mt-1 w-full"
              />
            </label>
            <label className="mt-2 block text-xs text-white/60">
              Длина фрагмента: {fmtTime(clipDuration)} (макс. 2:00)
              <input
                type="range"
                min={MIN_FRAGMENT_S}
                max={Math.max(MIN_FRAGMENT_S, Math.min(MAX_FRAGMENT_S, duration - trimStart))}
                step={0.5}
                value={Math.min(trimLength, Math.max(MIN_FRAGMENT_S, Math.min(MAX_FRAGMENT_S, duration - trimStart)))}
                onChange={(e) => setLength(Number(e.target.value))}
                className="mt-1 w-full"
              />
            </label>
            <p className="mt-2 text-xs text-white/45">
              Фрагмент: {fmtTime(trimStart)} – {fmtTime(end)}
              {geometry ? ` · итог ${geometry.outW}×${geometry.outH}` : ""}
            </p>
          </>
        ) : null}

        {!supported && (
          <p className="mt-3 text-sm text-amber-300">
            Браузер не умеет перекодировать видео. Можно прикрепить исходный файл как есть
            {canAttachAsIs ? "" : ` (но он больше ${formatBytes(maxBytes)})`}.
          </p>
        )}

        {(applied.question || applied.answer) && (
          <div className="mt-3 flex flex-col gap-1 rounded-xl border border-emerald-400/30 bg-emerald-500/10 px-3 py-2 text-xs text-emerald-100">
            {applied.question && <span>✓ Фрагмент вопроса: {applied.question}</span>}
            {applied.answer && <span>✓ Фрагмент ответа: {applied.answer}</span>}
            <span className="text-emerald-200/70">
              Файлы загрузятся при сохранении вопроса — сохранятся только выбранные фрагменты.
            </span>
          </div>
        )}

        {error && <p className="mt-3 text-sm text-red-400">{error}</p>}

        <div className="mt-4 flex flex-wrap gap-2">
          {supported ? (
            <>
              <button
                type="button"
                onClick={() => void exportVideo("question")}
                disabled={!dims || busy}
                className="accent-solid rounded-xl px-4 py-2 text-sm font-semibold text-white transition disabled:opacity-50"
              >
                {busy ? "Рендер…" : "Сохранить в вопрос"}
              </button>
              {allowAnswer && (
                <button
                  type="button"
                  onClick={() => void exportVideo("answer")}
                  disabled={!dims || busy}
                  className="rounded-xl border border-emerald-400/40 bg-emerald-500/10 px-4 py-2 text-sm font-semibold text-emerald-100 transition hover:bg-emerald-500/20 disabled:opacity-50"
                >
                  Сохранить в ответ
                </button>
              )}
            </>
          ) : (
            <>
              <button
                type="button"
                onClick={() => attachAsIs("question")}
                disabled={!canAttachAsIs}
                className="accent-solid rounded-xl px-4 py-2 text-sm font-semibold text-white transition disabled:opacity-50"
              >
                Прикрепить в вопрос
              </button>
              {allowAnswer && (
                <button
                  type="button"
                  onClick={() => attachAsIs("answer")}
                  disabled={!canAttachAsIs}
                  className="rounded-xl border border-emerald-400/40 bg-emerald-500/10 px-4 py-2 text-sm font-semibold text-emerald-100 transition hover:bg-emerald-500/20 disabled:opacity-50"
                >
                  Прикрепить в ответ
                </button>
              )}
            </>
          )}
          <button
            type="button"
            onClick={onClose}
            disabled={busy}
            className="ml-auto rounded-xl border border-white/15 px-4 py-2 text-sm text-white/80 transition hover:bg-white/5 disabled:opacity-50"
          >
            Закрыть
          </button>
        </div>
      </div>
    </div>
  );
}

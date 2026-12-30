"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { createWarper, randomEffect, type WarpEffect, type Warper } from "@/lib/warp";

// Canvas resolution of the captured avatar (square, baked with the warp).
const SIZE = 512;

type Engine =
  | { kind: "gl"; warper: Warper }
  | { kind: "2d"; ctx: CanvasRenderingContext2D };

export function CameraCapture({
  onDone,
  onCancel,
}: {
  onDone: (blob: Blob) => void;
  onCancel: () => void;
}) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const engineRef = useRef<Engine | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const rafRef = useRef<number | null>(null);

  const [error, setError] = useState<string | null>(null);
  const [ready, setReady] = useState(false);
  const [effect, setEffect] = useState<WarpEffect>(() => randomEffect());
  const effectRef = useRef(effect);

  // Keep the engine's effect in sync with the chosen (random) effect.
  useEffect(() => {
    effectRef.current = effect;
    if (engineRef.current?.kind === "gl") {
      engineRef.current.warper.setEffect(effect);
    }
  }, [effect]);

  // Draw the current video frame to the canvas (used each rAF and on capture).
  const drawFrame = useCallback(() => {
    const video = videoRef.current;
    const canvas = canvasRef.current;
    const engine = engineRef.current;
    if (!video || !canvas || !engine) return;
    if (engine.kind === "gl") {
      engine.warper.render(video);
    } else if (video.videoWidth) {
      const size = Math.min(video.videoWidth, video.videoHeight);
      engine.ctx.drawImage(
        video,
        (video.videoWidth - size) / 2,
        (video.videoHeight - size) / 2,
        size,
        size,
        0,
        0,
        SIZE,
        SIZE,
      );
    }
  }, []);

  useEffect(() => {
    let cancelled = false;
    async function start() {
      try {
        const stream = await navigator.mediaDevices.getUserMedia({
          video: { facingMode: "user" },
          audio: false,
        });
        if (cancelled) {
          stream.getTracks().forEach((t) => t.stop());
          return;
        }
        streamRef.current = stream;
        if (!videoRef.current || !canvasRef.current) return;
        videoRef.current.srcObject = stream;
        await videoRef.current.play();

        const warper = createWarper(canvasRef.current);
        if (warper) {
          warper.setEffect(effectRef.current);
          engineRef.current = { kind: "gl", warper };
        } else {
          const ctx = canvasRef.current.getContext("2d");
          if (!ctx) {
            setError("Не удалось инициализировать обработку изображения.");
            return;
          }
          engineRef.current = { kind: "2d", ctx };
        }

        setReady(true);
        const loop = () => {
          drawFrame();
          rafRef.current = requestAnimationFrame(loop);
        };
        loop();
      } catch {
        setError("Нет доступа к камере. Разрешите доступ и попробуйте снова.");
      }
    }
    start();
    return () => {
      cancelled = true;
      if (rafRef.current !== null) cancelAnimationFrame(rafRef.current);
      streamRef.current?.getTracks().forEach((t) => t.stop());
      if (engineRef.current?.kind === "gl") engineRef.current.warper.dispose();
      engineRef.current = null;
    };
  }, [drawFrame]);

  function rollEffect() {
    setEffect((prev) => randomEffect(prev.name));
  }

  function capture() {
    const canvas = canvasRef.current;
    if (!canvas || !ready) return;
    drawFrame();
    canvas.toBlob(
      (blob) => {
        if (blob) onDone(blob);
      },
      "image/jpeg",
      0.9,
    );
  }

  return (
    <div className="scrim fixed inset-0 z-50 flex items-center justify-center p-4">
      <div className="glass w-full max-w-md p-5">
        <h2 className="text-lg font-semibold text-white/90">Сделайте селфи</h2>
        <div className="relative mt-4 aspect-square w-full overflow-hidden rounded-2xl bg-black">
          <canvas
            ref={canvasRef}
            width={SIZE}
            height={SIZE}
            className="h-full w-full object-cover"
          />
          {/* Hidden source frame; kept in the DOM so playback continues. */}
          <video
            ref={videoRef}
            playsInline
            muted
            className="pointer-events-none absolute h-px w-px opacity-0"
            aria-hidden="true"
          />
          {ready && (
            <div className="pointer-events-none absolute bottom-3 left-1/2 -translate-x-1/2 rounded-full bg-black/55 px-3 py-1 text-xs font-medium text-white/90">
              Эффект: {effect.name}
            </div>
          )}
        </div>
        {error && <p className="mt-2 text-sm text-red-400">{error}</p>}
        <div className="mt-5 flex items-center justify-between gap-3">
          <button
            type="button"
            onClick={rollEffect}
            disabled={!ready || Boolean(error)}
            className="rounded-xl border border-white/15 px-4 py-2 text-sm text-white/80 transition hover:bg-white/5 disabled:opacity-40"
          >
            🎲 Другой эффект
          </button>
          <div className="flex gap-3">
            <button
              type="button"
              onClick={onCancel}
              className="rounded-xl border border-white/15 px-4 py-2 text-sm text-white/80 hover:bg-white/5"
            >
              Отмена
            </button>
            <button
              type="button"
              onClick={capture}
              disabled={!ready || Boolean(error)}
              className="accent-solid rounded-xl px-4 py-2 text-sm font-semibold text-white disabled:opacity-60"
            >
              Снять
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

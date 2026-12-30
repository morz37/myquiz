"use client";

import Cropper, { type Area } from "react-easy-crop";
import { useState } from "react";

const ASPECTS: Array<{ label: string; value: number | undefined }> = [
  { label: "Оригинал", value: undefined },
  { label: "16:9", value: 16 / 9 },
  { label: "1:1", value: 1 },
  { label: "9:16", value: 9 / 16 },
];

function loadImage(src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error("Не удалось открыть изображение"));
    img.src = src;
  });
}

function rotateSize(width: number, height: number, rotation: number) {
  const rotRad = (rotation * Math.PI) / 180;
  return {
    width: Math.abs(Math.cos(rotRad) * width) + Math.abs(Math.sin(rotRad) * height),
    height: Math.abs(Math.sin(rotRad) * width) + Math.abs(Math.cos(rotRad) * height),
  };
}

async function cropToCanvas(src: string, area: Area, rotation: number): Promise<HTMLCanvasElement> {
  const img = await loadImage(src);
  const rotRad = (rotation * Math.PI) / 180;
  const { width: bBoxWidth, height: bBoxHeight } = rotateSize(img.naturalWidth, img.naturalHeight, rotation);

  const canvas = document.createElement("canvas");
  canvas.width = Math.round(bBoxWidth);
  canvas.height = Math.round(bBoxHeight);
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("canvas недоступен");

  ctx.translate(canvas.width / 2, canvas.height / 2);
  ctx.rotate(rotRad);
  ctx.translate(-img.naturalWidth / 2, -img.naturalHeight / 2);
  ctx.drawImage(img, 0, 0);

  const out = document.createElement("canvas");
  out.width = Math.max(1, Math.round(area.width));
  out.height = Math.max(1, Math.round(area.height));
  const outCtx = out.getContext("2d");
  if (!outCtx) throw new Error("canvas недоступен");
  outCtx.drawImage(
    canvas,
    Math.round(area.x),
    Math.round(area.y),
    Math.round(area.width),
    Math.round(area.height),
    0,
    0,
    out.width,
    out.height,
  );
  return out;
}

function fitTo(source: HTMLCanvasElement, maxDim: number): HTMLCanvasElement {
  const scale = Math.min(1, maxDim / Math.max(source.width, source.height));
  if (scale >= 1) return source;
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(source.width * scale));
  canvas.height = Math.max(1, Math.round(source.height * scale));
  const ctx = canvas.getContext("2d");
  if (!ctx) return source;
  ctx.drawImage(source, 0, 0, canvas.width, canvas.height);
  return canvas;
}

function toBlob(canvas: HTMLCanvasElement, type: string, quality: number): Promise<Blob | null> {
  return new Promise((resolve) => canvas.toBlob(resolve, type, quality));
}

/**
 * Re-encodes a canvas into a lightweight web format (WebP, with JPEG/PNG
 * fallback) aiming at maxBytes, downscaling when needed.
 */
async function encodeWebImage(canvas: HTMLCanvasElement, maxBytes: number): Promise<{ blob: Blob; ext: string }> {
  const maxDims = [1920, 1440, 1080, 800, 600];
  let best: { blob: Blob; ext: string } | null = null;

  for (const maxDim of maxDims) {
    const scaled = fitTo(canvas, maxDim);
    for (const [type, ext, qualities] of [
      ["image/webp", "webp", [0.85, 0.7, 0.55, 0.4]],
      ["image/jpeg", "jpg", [0.85, 0.7, 0.55, 0.4]],
    ] as const) {
      for (const quality of qualities) {
        const blob = await toBlob(scaled, type, quality);
        if (!blob) break;
        if (!best || blob.size < best.blob.size) best = { blob, ext };
        if (blob.size <= maxBytes) return { blob, ext };
      }
    }
  }

  if (best) return best;
  const png = await toBlob(canvas, "image/png", 1);
  if (!png) throw new Error("Не удалось сжать изображение");
  return { blob: png, ext: "png" };
}

/**
 * Image editor: rotate, crop (with aspect presets), zoom and automatic
 * compression into a web format before the file is attached to a question.
 */
export function ImageCropModal({
  src,
  maxBytes,
  onCancel,
  onDone,
}: {
  src: string;
  maxBytes: number;
  onCancel: () => void;
  onDone: (blob: Blob, ext: string) => void;
}) {
  const [crop, setCrop] = useState({ x: 0, y: 0 });
  const [zoom, setZoom] = useState(1);
  const [rotation, setRotation] = useState(0);
  const [aspect, setAspect] = useState<number | undefined>(16 / 9);
  const [area, setArea] = useState<Area | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function confirm() {
    if (!area) return;
    setBusy(true);
    setError(null);
    try {
      const canvas = await cropToCanvas(src, area, rotation);
      const variant = await encodeWebImage(canvas, maxBytes);
      onDone(variant.blob, variant.ext);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка");
      setBusy(false);
    }
  }

  return (
    <div className="scrim fixed inset-0 z-50 flex items-center justify-center p-4">
      <div className="panel w-full max-w-lg rounded-3xl border border-white/10 p-5 shadow-2xl backdrop-blur-xl">
        <div className="flex items-center justify-between gap-3">
          <h2 className="text-lg font-semibold text-white/90">Редактор изображения</h2>
          <div className="flex gap-2">
            <button
              type="button"
              onClick={() => setRotation((r) => r - 90)}
              title="Повернуть влево"
              className="rounded-xl border border-white/15 px-3 py-1.5 text-sm text-white/85 transition hover:bg-white/5"
            >
              ⟲
            </button>
            <button
              type="button"
              onClick={() => setRotation((r) => r + 90)}
              title="Повернуть вправо"
              className="rounded-xl border border-white/15 px-3 py-1.5 text-sm text-white/85 transition hover:bg-white/5"
            >
              ⟳
            </button>
          </div>
        </div>

        <div className="relative mt-4 h-72 w-full overflow-hidden rounded-2xl bg-black">
          <Cropper
            image={src}
            crop={crop}
            zoom={zoom}
            rotation={rotation}
            aspect={aspect}
            onCropChange={setCrop}
            onZoomChange={setZoom}
            onCropComplete={(_, pixels) => setArea(pixels)}
          />
        </div>

        <div className="mt-4 flex flex-wrap items-center gap-2">
          {ASPECTS.map((a) => (
            <button
              key={a.label}
              type="button"
              onClick={() => setAspect(a.value)}
              className={`rounded-xl border px-3 py-1.5 text-xs font-semibold transition ${
                aspect === a.value
                  ? "border-indigo-400/70 bg-indigo-500/20 text-white"
                  : "border-white/15 text-white/70 hover:bg-white/5"
              }`}
            >
              {a.label}
            </button>
          ))}
        </div>

        <label className="mt-4 block text-sm text-white/70">
          Масштаб
          <input
            type="range"
            min={1}
            max={3}
            step={0.1}
            value={zoom}
            onChange={(e) => setZoom(Number(e.target.value))}
            className="mt-1 w-full"
          />
        </label>

        <p className="mt-1 text-xs text-white/40">
          Изображение автоматически сожмётся в лёгкий web-формат (WebP/JPEG) и уменьшится при необходимости.
        </p>

        {error && <p className="mt-2 text-sm text-red-400">{error}</p>}

        <div className="mt-5 flex justify-end gap-3">
          <button
            type="button"
            onClick={onCancel}
            className="rounded-xl border border-white/15 px-4 py-2 text-sm text-white/80 hover:bg-white/5"
          >
            Отмена
          </button>
          <button
            type="button"
            onClick={() => void confirm()}
            disabled={busy || !area}
            className="accent-solid rounded-xl px-4 py-2 text-sm font-semibold text-white disabled:opacity-60"
          >
            {busy ? "Обработка…" : "Применить"}
          </button>
        </div>
      </div>
    </div>
  );
}

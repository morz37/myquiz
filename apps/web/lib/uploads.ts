"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { API_ORIGIN, api } from "./api";

export type MediaKind = "image" | "video" | "audio";

export const MEDIA_LIMITS: Record<MediaKind, number> = {
  image: 2 * 1024 * 1024,
  audio: 10 * 1024 * 1024,
  video: 20 * 1024 * 1024,
};

export const MEDIA_LIMIT_LABEL: Record<MediaKind, string> = {
  image: "2 МБ",
  audio: "10 МБ",
  video: "20 МБ",
};

/** Source files may be larger than the stored result: editors re-encode them. */
export const IMAGE_SOURCE_LIMIT = 30 * 1024 * 1024;
export const VIDEO_SOURCE_LIMIT = 150 * 1024 * 1024;
export const AUDIO_SOURCE_LIMIT = 30 * 1024 * 1024;

export const STORAGE_QUOTA_BYTES = 300 * 1024 * 1024;

const IMAGE_EXT = ["png", "jpg", "jpeg", "webp", "gif", "avif"];
const VIDEO_EXT = ["mp4", "m4v", "webm", "mov"];
const AUDIO_EXT = ["mp3", "m4a", "aac", "ogg", "oga", "opus", "wav", "flac", "weba"];

function extensionOf(name: string): string {
  const clean = name.split(/[?#]/)[0];
  const dot = clean.lastIndexOf(".");
  return dot >= 0 ? clean.slice(dot + 1).toLowerCase() : "";
}

export function mediaKindOf(file: { type?: string; name?: string }): MediaKind | null {
  const type = (file.type ?? "").toLowerCase();
  if (type.startsWith("image/")) return "image";
  if (type.startsWith("video/")) return "video";
  if (type.startsWith("audio/")) return "audio";
  const ext = extensionOf(file.name ?? "");
  if (IMAGE_EXT.includes(ext)) return "image";
  if (VIDEO_EXT.includes(ext)) return "video";
  if (AUDIO_EXT.includes(ext)) return "audio";
  return null;
}

export function mediaKindFromUrl(url: string | null | undefined): MediaKind | null {
  if (!url) return null;
  const ext = extensionOf(url);
  if (IMAGE_EXT.includes(ext)) return "image";
  if (VIDEO_EXT.includes(ext)) return "video";
  if (AUDIO_EXT.includes(ext)) return "audio";
  return "image";
}

/** Returns an error message when the file cannot be attached, or null. */
export function validateMediaFile(file: File): string | null {
  const kind = mediaKindOf(file);
  if (!kind) {
    return "Неподдерживаемый формат. Можно добавить фото, видео или музыку (MP3, M4A, WAV и другие).";
  }
  if (kind === "audio") {
    if (file.size > AUDIO_SOURCE_LIMIT) {
      return `Аудио слишком большое для обработки (максимум ${formatBytes(AUDIO_SOURCE_LIMIT)}): сохранится только выбранный фрагмент до ${MEDIA_LIMIT_LABEL.audio}.`;
    }
    return null;
  }
  if (kind === "image") {
    if (file.size > IMAGE_SOURCE_LIMIT) {
      return `Фото слишком большое для обработки (максимум ${formatBytes(IMAGE_SOURCE_LIMIT)}).`;
    }
    return null;
  }
  if (file.size > VIDEO_SOURCE_LIMIT) {
    return `Видео слишком большое для обработки (максимум ${formatBytes(VIDEO_SOURCE_LIMIT)}).`;
  }
  return null;
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) bytes = 0;
  const gb = bytes / 1024 ** 3;
  if (gb >= 1) return `${gb.toFixed(2).replace(".", ",")} ГБ`;
  const mb = bytes / 1024 ** 2;
  if (mb >= 1) {
    const rounded = mb >= 100 ? Math.round(mb) : Math.round(mb * 10) / 10;
    return `${rounded.toLocaleString("ru-RU")} МБ`;
  }
  const kb = bytes / 1024;
  if (kb >= 1) return `${Math.max(1, Math.round(kb)).toLocaleString("ru-RU")} КБ`;
  return `${Math.round(bytes)} Б`;
}

export type UploadedMedia = { id: string; url: string; kind: MediaKind; size_bytes: number };

export async function uploadMedia(blob: Blob, name: string): Promise<UploadedMedia> {
  const form = new FormData();
  form.append("file", blob, name);

  const res = await fetch(`${API_ORIGIN}/api/v1/uploads`, {
    method: "POST",
    body: form,
    credentials: "include",
  });

  const text = await res.text();
  const data = text
    ? (JSON.parse(text) as { id?: string; url?: string; kind?: MediaKind; size_bytes?: number; message?: string })
    : {};
  if (!res.ok) {
    throw new Error(data.message ?? "Не удалось загрузить файл");
  }
  return {
    id: data.id as string,
    url: data.url as string,
    kind: (data.kind as MediaKind) ?? "image",
    size_bytes: data.size_bytes ?? blob.size,
  };
}

export const storageUsageKey = ["storage-usage"] as const;

export type StorageUsage = {
  used_bytes: number;
  limit_bytes: number;
  remaining_bytes: number;
};

export function useStorageUsage(enabled = true) {
  return useQuery({
    queryKey: storageUsageKey,
    queryFn: () => api.get<StorageUsage>("/api/v1/storage"),
    enabled,
    staleTime: 15_000,
  });
}

export function useUploadMedia() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ blob, name }: { blob: Blob; name: string }) => uploadMedia(blob, name),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: storageUsageKey }),
  });
}

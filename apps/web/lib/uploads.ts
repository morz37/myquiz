"use client";

import { useMutation } from "@tanstack/react-query";

export function useUploadImage() {
  return useMutation({
    mutationFn: async (blob: Blob) => {
      const form = new FormData();
      form.append("file", blob, "image.png");

      const res = await fetch("/api/v1/uploads", {
        method: "POST",
        body: form,
        credentials: "include",
      });

      const text = await res.text();
      const data = text ? (JSON.parse(text) as { url?: string; message?: string }) : {};
      if (!res.ok) {
        throw new Error(data.message ?? "Не удалось загрузить изображение");
      }
      return data.url as string;
    },
  });
}

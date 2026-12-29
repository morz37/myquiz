"use client";

import { type MediaKind, mediaKindFromUrl } from "@/lib/uploads";

const defaultImage = "rounded-2xl object-contain";

/** Renders a media URL as an image, video player or audio player. */
export function MediaView({
  url,
  kind,
  className,
  imgClassName,
  videoClassName,
}: {
  url: string;
  /** Known media type. Overrides URL-based detection (needed for blob: previews). */
  kind?: MediaKind | null;
  className?: string;
  imgClassName?: string;
  videoClassName?: string;
}) {
  const resolved = kind ?? mediaKindFromUrl(url);

  if (resolved === "video") {
    return (
      <div className={className ?? ""}>
        <video
          src={url}
          controls
          playsInline
          preload="metadata"
          className={videoClassName ?? "max-h-[70vh] w-full rounded-2xl object-contain"}
        />
      </div>
    );
  }

  if (resolved === "audio") {
    return (
      <div className={className ?? ""}>
        <audio src={url} controls preload="metadata" className="w-full" />
      </div>
    );
  }

  return <img src={url} alt="" className={imgClassName ?? className ?? defaultImage} />;
}

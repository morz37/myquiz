"use client";

import { mediaKindFromUrl } from "@/lib/uploads";

const defaultImage = "rounded-2xl object-contain";

/** Renders a media URL as an image, video player or audio player. */
export function MediaView({
  url,
  className,
  imgClassName,
}: {
  url: string;
  className?: string;
  imgClassName?: string;
}) {
  const kind = mediaKindFromUrl(url);

  if (kind === "video") {
    return (
      <div className={className ?? ""}>
        <video src={url} controls playsInline preload="metadata" className="max-h-full w-full rounded-2xl" />
      </div>
    );
  }

  if (kind === "audio") {
    return (
      <div className={className ?? ""}>
        <audio src={url} controls preload="metadata" className="w-full" />
      </div>
    );
  }

  return <img src={url} alt="" className={imgClassName ?? className ?? defaultImage} />;
}

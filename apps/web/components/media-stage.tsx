"use client";

import { useEffect, useRef, useState } from "react";
import { mediaKindFromUrl } from "@/lib/uploads";

/** Playback intent for stage media driven by the game phase. */
export type StageMode = "play" | "pause" | "stop";

/** Animated equalizer bars: idle when paused, bouncing while the sound plays. */
export function Equalizer({ playing, className = "" }: { playing: boolean; className?: string }) {
  return (
    <div
      aria-hidden
      className={`flex h-16 items-end gap-1.5 text-indigo-300 ${playing ? "eq-playing" : ""} ${className}`}
    >
      {[0, 1, 2, 3, 4, 5, 6].map((i) => (
        <span
          key={i}
          className="eq-bar h-full w-1.5 rounded-full bg-current"
          style={{ animationDelay: `${i * 0.11}s` }}
        />
      ))}
    </div>
  );
}

/**
 * Plays an audio fragment on the big screen and shows an equalizer instead of
 * a player. "pause" keeps the position, "stop" rewinds to the beginning.
 */
export function AutoAudio({ url, mode }: { url: string; mode: StageMode }) {
  const ref = useRef<HTMLAudioElement>(null);
  const [playing, setPlaying] = useState(false);
  const [blocked, setBlocked] = useState(false);
  const [finished, setFinished] = useState(false);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (mode === "play") {
      if (!el.ended) {
        el.play()
          .then(() => setBlocked(false))
          .catch(() => setBlocked(true));
      }
    } else if (mode === "pause") {
      el.pause();
    } else {
      el.pause();
      el.currentTime = 0;
    }
  }, [mode, url]);

  const label = playing
    ? "звук играет…"
    : finished
      ? "фрагмент завершён"
      : mode === "pause"
        ? "звук на паузе"
        : mode === "play" && !blocked
          ? "звук включится автоматически"
          : undefined;

  return (
    <div className="flex flex-col items-center gap-2">
      <Equalizer playing={playing} />
      {blocked && (
        <button
          type="button"
          onClick={() => {
            const el = ref.current;
            if (!el) return;
            el.play()
              .then(() => setBlocked(false))
              .catch(() => {});
          }}
          className="accent-solid rounded-xl px-4 py-2 text-sm font-semibold text-white"
        >
          ▶ Включить звук
        </button>
      )}
      {label && <p className="text-sm text-white/45">{label}</p>}
      <audio
        ref={ref}
        src={url}
        preload="auto"
        className="hidden"
        onPlay={() => {
          setPlaying(true);
          setFinished(false);
        }}
        onPause={() => setPlaying(false)}
        onSeeked={(e) => {
          if (e.currentTarget.currentTime === 0) setFinished(false);
        }}
        onEnded={() => {
          setPlaying(false);
          setFinished(true);
        }}
      />
    </div>
  );
}

/**
 * Plays a video on the big screen without player controls, following the stage
 * mode. If the browser blocks audible autoplay, the clip starts muted and an
 * "unmute" button lets the host restore the sound with a user gesture.
 */
export function AutoVideo({ url, mode, className = "" }: { url: string; mode: StageMode; className?: string }) {
  const ref = useRef<HTMLVideoElement>(null);
  const [blocked, setBlocked] = useState(false);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (mode === "play") {
      el.muted = false;
      el.play()
        .then(() => setBlocked(false))
        .catch(() => {
          // Audible autoplay was blocked: play muted and offer an unmute button.
          el.muted = true;
          el.play()
            .then(() => setBlocked(true))
            .catch(() => {});
        });
    } else if (mode === "pause") {
      el.pause();
    } else {
      el.pause();
      el.currentTime = 0;
    }
  }, [url, mode]);

  function enableSound() {
    const el = ref.current;
    if (!el) return;
    el.muted = false;
    el.play()
      .then(() => setBlocked(false))
      .catch(() => {});
  }

  return (
    <div className="flex flex-col items-center gap-2">
      <video ref={ref} src={url} playsInline loop={false} className={className} />
      {blocked && (
        <button
          type="button"
          onClick={enableSound}
          className="accent-solid rounded-xl px-4 py-2 text-sm font-semibold text-white"
        >
          🔊 Включить звук
        </button>
      )}
    </div>
  );
}

/** Renders a question/answer media file for the big screen: equalizer for
 * audio, control-less video, plain image. */
export function StageMedia({
  url,
  mode = "play",
  className = "",
  imgClassName = "",
}: {
  url: string;
  mode?: StageMode;
  className?: string;
  imgClassName?: string;
}) {
  const kind = mediaKindFromUrl(url);
  if (kind === "audio") {
    return (
      <div className={className}>
        <AutoAudio key={url} url={url} mode={mode} />
      </div>
    );
  }
  if (kind === "video") {
    return (
      <AutoVideo
        key={url}
        url={url}
        mode={mode}
        className={className || "max-h-[45vh] w-full max-w-2xl rounded-3xl"}
      />
    );
  }
  return <img src={url} alt="" className={imgClassName || "max-h-[45vh] rounded-3xl object-contain"} />;
}

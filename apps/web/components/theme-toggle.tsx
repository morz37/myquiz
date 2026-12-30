"use client";

import { useSyncExternalStore } from "react";
import {
  getThemeServerSnapshot,
  getThemeSnapshot,
  setTheme,
  subscribeTheme,
  type Theme,
} from "@/lib/theme";

function VaderIcon({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 64 64" className={className} aria-hidden>
      <path
        fill="#12121a"
        stroke="currentColor"
        strokeWidth="1.2"
        strokeLinejoin="round"
        d="M32 3c-10 0-17 6-18 16l-5 3c-2.2 1.3-3.5 3.6-3.5 6.2 0 6.6 3 12.6 8 16.5L11 57l11-3.2c3.1 1 6.4 1.5 10 1.5s6.9-.5 10-1.5L53 57l-2.5-12.3c5-3.9 8-9.9 8-16.5 0-2.6-1.3-4.9-3.5-6.2l-5-3C49 9 42 3 32 3Z"
      />
      <path
        fill="#dfe3ea"
        d="M19.5 27.5c3.6-3.2 8.4-4 12.5-2.9l-2.6 6.9H16.8l2.7-4Zm25 0c-3.6-3.2-8.4-4-12.5-2.9l2.6 6.9h12.6l-2.7-4Z"
      />
      <path fill="#1b1b24" d="M23.5 34.5h17l-2.3 12.5H25.8L23.5 34.5Z" />
      <circle cx="32" cy="37.6" r="1.5" fill="#dfe3ea" />
      <g stroke="#9aa2b0" strokeWidth="1" strokeLinecap="round">
        <path d="M27.6 40.6 26.9 46M30.3 40.6 29.9 46M33.7 40.6 34.1 46M36.4 40.6 37.1 46" />
      </g>
    </svg>
  );
}

function R2D2Icon({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 64 64" className={className} aria-hidden>
      <rect x="11" y="40" width="7" height="18" rx="3" fill="#c9ccd4" stroke="#8b93a1" strokeWidth="1" />
      <rect x="46" y="40" width="7" height="18" rx="3" fill="#c9ccd4" stroke="#8b93a1" strokeWidth="1" />
      <rect x="19" y="33" width="26" height="24" rx="3" fill="#eef0f4" stroke="#9aa2b0" strokeWidth="1" />
      <rect x="21.5" y="36" width="21" height="3" rx="1" fill="#2b4bd0" />
      <rect x="23.5" y="41" width="17" height="2.6" rx="1" fill="#3b5bdb" />
      <rect x="23.5" y="46" width="17" height="2.6" rx="1" fill="#3b5bdb" />
      <path d="M19 33c0-8 5.8-14 13-14s13 6 13 14H19Z" fill="#eef0f4" stroke="#9aa2b0" strokeWidth="1" />
      <path d="M19 29h26v3.5H19z" fill="#2b4bd0" />
      <rect x="24" y="23" width="4.5" height="4.5" rx="1" fill="#2b4bd0" />
      <rect x="35.5" y="23" width="4.5" height="4.5" rx="1" fill="#2b4bd0" />
      <circle cx="32" cy="27.5" r="4.6" fill="#15161a" />
      <circle cx="32" cy="27.5" r="1.5" fill="#cfd3db" />
    </svg>
  );
}

export function ThemeToggle({ onChange }: { onChange?: (theme: Theme) => void } = {}) {
  const theme = useSyncExternalStore(subscribeTheme, getThemeSnapshot, getThemeServerSnapshot);

  function apply(next: Theme) {
    setTheme(next);
    onChange?.(next);
  }

  return (
    <div className="panel flex items-center gap-0.5 rounded-full border border-white/10 p-0.5 shadow-sm">
      <button
        type="button"
        onClick={() => apply("light")}
        aria-label="Светлая тема"
        aria-pressed={theme === "light"}
        title="Светлая сторона (R2-D2)"
        className={`flex h-9 w-9 items-center justify-center rounded-full transition ${
          theme === "light" ? "bg-white/15 ring-1 ring-white/15" : "opacity-50 hover:opacity-100"
        }`}
      >
        <R2D2Icon className="h-6 w-6" />
      </button>
      <button
        type="button"
        onClick={() => apply("dark")}
        aria-label="Тёмная тема"
        aria-pressed={theme === "dark"}
        title="Тёмная сторона (Дарт Вейдер)"
        className={`flex h-9 w-9 items-center justify-center rounded-full transition ${
          theme === "dark" ? "bg-white/15 ring-1 ring-white/15" : "opacity-50 hover:opacity-100"
        }`}
      >
        <VaderIcon className="h-6 w-6" />
      </button>
    </div>
  );
}

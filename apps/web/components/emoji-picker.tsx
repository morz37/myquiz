"use client";

import { useState } from "react";

import { EmojiBackground } from "./emoji-background";

// parseSingleEmoji accepts a typed/pasted value only when it is exactly one
// emoji grapheme (a pictograph, flag pair or ZWJ sequence), rejecting text,
// markup and multiple concatenated emojis so the "up to 3" rule holds.
function parseSingleEmoji(input: string): string | null {
  const s = input.trim();
  if (!s || s.length > 16 || /[A-Za-z0-9]/.test(s)) return null;
  try {
    const seg = new Intl.Segmenter(undefined, { granularity: "grapheme" });
    const parts = Array.from(seg.segment(s), (p) => p.segment);
    if (parts.length !== 1) return null;
    const glyph = parts[0];
    if (!/[\p{Extended_Pictographic}\p{Regional_Indicator}]/u.test(glyph)) return null;
    return glyph;
  } catch {
    return null;
  }
}

// A curated palette of native Unicode emojis. Kept server-validated too, so a
// crafted request cannot smuggle arbitrary text or markup into the background.
const PALETTE: string[] = [
  "🐷", "🐮", "🐔", "🐤", "🐥", "🐣", "🦄", "🐴", "🐶", "🐱",
  "🐭", "🐹", "🐰", "🦊", "🐻", "🐼", "🐨", "🐯", "🦁", "🐸",
  "🐵", "🐙", "🦋", "🐝", "🦉", "🐧", "🐢", "🐳", "🐬", "🦈",
  "🚗", "🚙", "🚕", "🏎️", "🏁", "🚓", "🚑", "🚒", "🚜", "🏍️",
  "🚀", "🛸", "✈️", "🚁", "⛵", "🚤", "🚲", "🛴", "🛹", "🎢",
  "⚽", "🏀", "🏈", "⚾", "🎾", "🏐", "🏓", "🏸", "🥊", "🎯",
  "🍕", "🍔", "🍟", "🌮", "🍣", "🍩", "🍪", "🍎", "🍌", "🍇",
  "🌟", "⭐", "✨", "🔥", "❄️", "🌈", "☀️", "🌙", "⚡", "💥",
  "🎉", "🎈", "🎁", "🎮", "🎸", "🎧", "📚", "💎", "👑", "🏆",
];

export function EmojiPicker({
  value,
  onChange,
  max = 3,
}: {
  value: string[];
  onChange: (next: string[]) => void;
  max?: number;
}) {
  const atLimit = value.length >= max;
  const [custom, setCustom] = useState("");
  const customValid = parseSingleEmoji(custom) !== null;

  const toggle = (emoji: string) => {
    if (value.includes(emoji)) {
      onChange(value.filter((e) => e !== emoji));
    } else if (!atLimit) {
      onChange([...value, emoji]);
    }
  };

  const addCustom = () => {
    const glyph = parseSingleEmoji(custom);
    if (glyph && !value.includes(glyph) && !atLimit) onChange([...value, glyph]);
    setCustom("");
  };

  return (
    <div className="flex flex-col gap-5">
      {/* Live preview of the future result card background */}
      <div>
        <p className="mb-2 text-sm font-medium text-white/70">Превью</p>
        <div className="question-modal panel relative flex h-36 flex-col items-center justify-center overflow-hidden rounded-2xl border border-white/10 p-4 text-center">
          {value.length > 0 && (
            <>
              <EmojiBackground emojis={value} seedKey="preview" />
              <div className="emoji-veil pointer-events-none absolute inset-0" />
            </>
          )}
          <div className="relative z-10 flex flex-col items-center gap-1.5">
            <span className="flex h-12 w-12 items-center justify-center rounded-full bg-white/10 text-lg font-semibold text-white/80">
              Я
            </span>
            <span className="text-base font-bold text-white/95">Ваш ник</span>
            <span className="text-sm font-semibold text-orange-300">Реакция: 0.609 с</span>
          </div>
        </div>
      </div>

      {/* Selected emojis (up to max) */}
      <div>
        <div className="mb-2 flex items-center justify-between">
          <p className="text-sm font-medium text-white/70">
            Выбрано <span className="text-white/45">{value.length}/{max}</span>
          </p>
          {value.length > 0 && (
            <button
              type="button"
              onClick={() => onChange([])}
              className="text-xs text-white/60 transition hover:text-white/90"
            >
              Очистить
            </button>
          )}
        </div>
        <div className="flex gap-2">
          {Array.from({ length: max }).map((_, i) => {
            const emoji = value[i];
            return emoji ? (
              <button
                key={i}
                type="button"
                onClick={() => onChange(value.filter((e) => e !== emoji))}
                aria-label={`Убрать ${emoji}`}
                title="Убрать"
                className="group relative flex h-14 w-14 items-center justify-center rounded-2xl border border-indigo-400/50 bg-indigo-500/15 text-3xl transition hover:border-red-400/60 hover:bg-red-500/15"
              >
                {emoji}
                <span className="absolute -right-1 -top-1 flex h-5 w-5 items-center justify-center rounded-full border border-white/20 bg-black/70 text-xs text-white/80 opacity-0 transition group-hover:opacity-100">
                  ✕
                </span>
              </button>
            ) : (
              <span
                key={i}
                className="flex h-14 w-14 items-center justify-center rounded-2xl border border-dashed border-white/15 text-white/20"
              >
                +
              </span>
            );
          })}
        </div>
      </div>

      {/* Palette */}
      <div>
        <p className="mb-2 text-sm font-medium text-white/70">Эмодзи</p>
        <div className="mb-2 flex gap-2">
          <input
            value={custom}
            onChange={(e) => setCustom(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                addCustom();
              }
            }}
            maxLength={16}
            placeholder="Введите или вставьте свой эмодзи"
            aria-label="Свой эмодзи"
            className="min-w-0 flex-1 rounded-xl border border-white/10 bg-black/30 px-3 py-2 text-sm text-white outline-none focus:border-indigo-400/60"
          />
          <button
            type="button"
            onClick={addCustom}
            disabled={!customValid || atLimit}
            className="rounded-xl border border-white/15 px-3 py-2 text-sm text-white/85 transition hover:bg-white/5 disabled:opacity-40"
          >
            Добавить
          </button>
        </div>
        <div className="grid max-h-56 grid-cols-8 gap-1.5 overflow-y-auto pr-1 sm:grid-cols-10">
          {PALETTE.map((emoji) => {
            const selected = value.includes(emoji);
            const disabled = !selected && atLimit;
            return (
              <button
                key={emoji}
                type="button"
                disabled={disabled}
                onClick={() => toggle(emoji)}
                aria-pressed={selected}
                className={`flex h-10 w-full items-center justify-center rounded-xl border text-2xl transition ${
                  selected
                    ? "border-indigo-400/70 bg-indigo-500/25"
                    : disabled
                      ? "cursor-default border-transparent opacity-25"
                      : "border-white/10 bg-black/20 hover:border-indigo-400/50 hover:bg-white/5"
                }`}
              >
                {emoji}
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
}

"use client";

import { useMemo } from "react";

type Tile = {
  emoji: string;
  left: number;
  top: number;
  size: number;
  rotate: number;
  opacity: number;
  blur: number;
  front: boolean;
};

// FNV-1a keeps the pattern stable for a given player/emoji set so it does not
// shuffle on every render or state broadcast.
function hashSeed(input: string): number {
  let h = 2166136261 >>> 0;
  for (let i = 0; i < input.length; i++) {
    h ^= input.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return h >>> 0;
}

function mulberry32(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

// buildTiles lays the emojis on a jittered grid: every cell gets one tile, but
// its position, size, rotation and depth are randomized, so the result looks
// loose and organic while still covering the whole card evenly. Positions are
// percentages (the grid intentionally bleeds past the edges so tiles clip).
function buildTiles(emojis: string[], seedKey: string): Tile[] {
  if (emojis.length === 0) return [];
  const rand = mulberry32(hashSeed(`${seedKey}|${emojis.join(",")}`));
  const cols = 6;
  const rows = 5;
  const cellW = 100 / cols;
  const cellH = 100 / rows;
  const tiles: Tile[] = [];

  for (let row = 0; row < rows; row++) {
    for (let col = 0; col < cols; col++) {
      const left = (col + 0.5) * cellW + (rand() - 0.5) * cellW * 0.95;
      const top = (row + 0.5) * cellH + (rand() - 0.5) * cellH * 0.95;
      const emoji = emojis[Math.floor(rand() * emojis.length)];
      const big = rand() < 0.25;
      const size = big ? 7 + rand() * 3 : 3.4 + rand() * 2.6;
      const rotate = (rand() - 0.5) * 70;
      const front = rand() >= 0.22;
      const depth = !front;
      const opacity = depth ? 0.38 + rand() * 0.25 : 0.72 + rand() * 0.26;
      // Only a few tiles are blurred for depth; blurring many nodes is costly
      // under the modal's backdrop-blur, so most depth comes from opacity/size.
      const soft = rand() < 0.12;
      const blur = soft ? 1 + rand() * 1.2 : 0;
      tiles.push({ emoji, left, top, size, rotate, opacity, blur, front });
    }
  }

  // Paint the blurred "background" tiles first so sharp tiles sit in front.
  tiles.sort((a, b) => Number(a.front) - Number(b.front));
  return tiles;
}

// EmojiBackground fills its (positioned) parent with a repeating pattern of the
// given emojis. The parent must be `relative` (or otherwise positioned) and clip
// overflow. Font sizes use container-query units so the pattern scales with the
// card on any screen resolution.
export function EmojiBackground({
  emojis,
  seedKey = "",
}: {
  emojis: string[];
  seedKey?: string;
}) {
  // Key the memo on the emoji content, not array identity: parent state (WS
  // broadcasts) recreates the array on every update, which would otherwise
  // rebuild the whole pattern unnecessarily.
  const emojiKey = emojis.join("\u0000");
  const tiles = useMemo(
    () => buildTiles(emojiKey ? emojiKey.split("\u0000") : [], seedKey),
    [emojiKey, seedKey],
  );

  if (tiles.length === 0) return null;

  return (
    <div
      aria-hidden="true"
      className="emoji-bg pointer-events-none absolute inset-0 overflow-hidden"
      style={{ containerType: "size" }}
    >
      {tiles.map((t, i) => (
        <span
          key={i}
          className="absolute select-none leading-none"
          style={{
            left: `${t.left}%`,
            top: `${t.top}%`,
            fontSize: `${t.size}cqw`,
            opacity: t.opacity,
            transform: `translate(-50%, -50%) rotate(${t.rotate}deg)`,
            filter: t.blur > 0 ? `blur(${t.blur}px)` : undefined,
            textShadow: "0 3px 10px rgba(0, 0, 0, 0.45)",
            zIndex: t.front ? 1 : 0,
          }}
        >
          {t.emoji}
        </span>
      ))}
    </div>
  );
}

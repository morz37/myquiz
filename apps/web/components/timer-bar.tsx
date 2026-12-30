"use client";

import { useEffect, useState } from "react";

export function TimerBar({ endsAt, totalMs }: { endsAt: number; totalMs: number }) {
  const [frac, setFrac] = useState(1);

  useEffect(() => {
    const tick = () => {
      const remaining = Math.max(0, endsAt - Date.now());
      setFrac(totalMs > 0 ? Math.min(1, remaining / totalMs) : 0);
    };
    const id = setInterval(tick, 100);
    return () => clearInterval(id);
  }, [endsAt, totalMs]);

  const low = frac < 0.25;

  return (
    <div
      className="h-2 w-full overflow-hidden rounded-full bg-white/10"
      role="progressbar"
      aria-label="Оставшееся время"
    >
      <div
        className={`h-full rounded-full transition-[width] duration-100 ease-linear ${
          low ? "bg-red-400" : "accent-solid"
        }`}
        style={{ width: `${frac * 100}%` }}
      />
    </div>
  );
}

"use client";

import { useEffect, useState } from "react";

export function Countdown({ deadline, totalMs }: { deadline: number; totalMs: number }) {
  const [remaining, setRemaining] = useState(() => Math.max(0, deadline - Date.now()));

  useEffect(() => {
    if (!deadline) return;
    const tick = () => setRemaining(Math.max(0, deadline - Date.now()));
    const id = setInterval(tick, 100);
    return () => clearInterval(id);
  }, [deadline]);

  if (!deadline) return null;

  const frac = totalMs > 0 ? Math.min(1, remaining / totalMs) : 0;
  const low = frac < 0.2;
  const secs = Math.ceil(remaining / 1000);

  return (
    <div className="flex flex-col items-center gap-2">
      <span
        aria-live="off"
        className={`text-4xl font-extrabold tabular-nums ${low ? "animate-pulse text-red-500" : "text-white"}`}
      >
        {secs}
      </span>
      <div className="h-2 w-full overflow-hidden rounded-full bg-white/10">
        <div
          className={`h-full rounded-full ${low ? "animate-pulse bg-red-500" : "bg-white"}`}
          style={{ width: `${frac * 100}%` }}
        />
      </div>
    </div>
  );
}

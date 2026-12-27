"use client";

import { useEffect, useRef, useSyncExternalStore } from "react";
import {
  getThemeServerSnapshot,
  getThemeSnapshot,
  subscribeTheme,
} from "@/lib/theme";

type Particle = {
  x: number;
  y: number;
  r: number;
  vx: number;
  vy: number;
  baseVx: number;
  baseVy: number;
  baseAlpha: number;
  twinkle: number;
  phase: number;
  big: boolean;
};

type EffectType = "correct" | "wrong";

const DARK_BG =
  "radial-gradient(1200px 600px at 12% -10%, rgba(56,132,255,0.18), transparent 60%)," +
  "radial-gradient(1000px 500px at 92% 0%, rgba(168,85,247,0.16), transparent 55%)," +
  "#050505";

const LIGHT_BG =
  "radial-gradient(1200px 620px at 12% -10%, rgba(245,178,58,0.5), transparent 60%)," +
  "radial-gradient(1000px 520px at 92% 0%, rgba(208,136,34,0.4), transparent 56%)," +
  "linear-gradient(180deg, #f2e1b7 0%, #e4cb95 100%)";

const DARK_RAYS = [
  "from-white/12 via-white/5 to-transparent",
  "from-white/10 via-white/4 to-transparent",
  "from-white/8 via-white/3 to-transparent",
];

const LIGHT_RAYS = [
  "from-amber-300/70 via-amber-200/30 to-transparent",
  "from-amber-200/60 via-amber-100/25 to-transparent",
  "from-amber-300/50 via-amber-200/20 to-transparent",
];

export function Backdrop() {
  const theme = useSyncExternalStore(subscribeTheme, getThemeSnapshot, getThemeServerSnapshot);
  const isLight = theme === "light";
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

    // Soft dot sprite drawn once, then reused via drawImage (fast).
    const dot = isLight ? "255,170,64" : "255,255,255";
    const sprite = document.createElement("canvas");
    sprite.width = 64;
    sprite.height = 64;
    const sctx = sprite.getContext("2d");
    if (sctx) {
      const g = sctx.createRadialGradient(32, 32, 0, 32, 32, 32);
      g.addColorStop(0, `rgba(${dot},1)`);
      g.addColorStop(0.4, `rgba(${dot},0.5)`);
      g.addColorStop(1, `rgba(${dot},0)`);
      sctx.fillStyle = g;
      sctx.fillRect(0, 0, 64, 64);
    }

    let width = 0;
    let height = 0;
    let particles: Particle[] = [];
    let raf = 0;
    let t = 0;

    let effectType: EffectType | null = null;
    let effectUntil = 0;

    function make(big: boolean, w: number, h: number): Particle {
      const vx = (Math.random() - 0.5) * 0.15;
      const vy = big ? (Math.random() - 0.5) * 0.1 : -0.12 - Math.random() * 0.28;
      return {
        x: Math.random() * w,
        y: Math.random() * h,
        r: big ? 4 + Math.random() * 9 : 0.6 + Math.random() * 1.5,
        vx,
        vy,
        baseVx: vx,
        baseVy: vy,
        baseAlpha: big ? 0.05 + Math.random() * 0.08 : 0.2 + Math.random() * 0.5,
        twinkle: 0.3 + Math.random() * 1.1,
        phase: Math.random() * Math.PI * 2,
        big,
      };
    }

    function init(w: number, h: number) {
      const small = Math.min(220, Math.round((w * h) / 13000));
      const big = Math.max(6, Math.round(small * 0.08));
      particles = [];
      for (let i = 0; i < small; i++) particles.push(make(false, w, h));
      for (let i = 0; i < big; i++) particles.push(make(true, w, h));
    }

    function resize() {
      const dpr = Math.min(window.devicePixelRatio || 1, 2);
      width = canvas!.clientWidth;
      height = canvas!.clientHeight;
      canvas!.width = Math.floor(width * dpr);
      canvas!.height = Math.floor(height * dpr);
      ctx!.setTransform(dpr, 0, 0, dpr, 0, 0);
      init(width, height);
    }

    function onEffect(e: Event) {
      const detail = (e as CustomEvent).detail as EffectType;
      if (detail !== "correct" && detail !== "wrong") return;
      effectType = detail;
      effectUntil = performance.now() + 1000;
      const cx = width / 2;
      const cy = height * 0.32;
      for (const p of particles) {
        if (p.big && Math.random() < 0.35) continue;
        if (detail === "correct") {
          const dx = p.x - cx;
          const dy = p.y - cy;
          const dist = Math.hypot(dx, dy) || 1;
          const spd = 3 + Math.random() * 5;
          p.vx = (dx / dist) * spd * 0.8 + (Math.random() - 0.5);
          p.vy = (dy / dist) * spd - 2 - Math.random() * 2.5;
        } else {
          p.vy = 5 + Math.random() * 7;
          p.vx = (Math.random() - 0.5) * 0.8;
        }
      }
    }

    function frame() {
      t += 0.016;
      const now = performance.now();
      const inEffect = now < effectUntil;

      ctx!.clearRect(0, 0, width, height);
      for (const p of particles) {
        if (inEffect) {
          if (effectType === "correct") {
            p.vx *= 0.96;
            p.vy *= 0.96;
            p.vy -= 0.04;
          } else {
            p.vy += 0.55;
            p.vx *= 0.98;
          }
        } else if (p.vx !== p.baseVx || p.vy !== p.baseVy) {
          p.vx += (p.baseVx - p.vx) * 0.08;
          p.vy += (p.baseVy - p.vy) * 0.08;
        }

        p.x += p.vx;
        p.y += p.vy;
        if (p.x < -30) p.x = width + 30;
        if (p.x > width + 30) p.x = -30;
        if (p.y < -30) p.y = height + 30;
        if (p.y > height + 1000) p.y = -30;

        const twinkle = 0.5 + 0.5 * Math.sin(t * p.twinkle + p.phase);
        const boost = inEffect && effectType === "correct" ? 1.8 : 1;
        ctx!.globalAlpha = Math.min(1, p.baseAlpha * twinkle * boost);
        const s = p.r * 3;
        ctx!.drawImage(sprite, p.x - s, p.y - s, s * 2, s * 2);
      }
      ctx!.globalAlpha = 1;

      raf = requestAnimationFrame(frame);
    }

    resize();
    window.addEventListener("resize", resize);
    window.addEventListener("myquiz:effect", onEffect);

    if (reduce) {
      // draw a single static frame
      ctx!.clearRect(0, 0, width, height);
      for (const p of particles) {
        ctx!.globalAlpha = p.baseAlpha;
        const s = p.r * 3;
        ctx!.drawImage(sprite, p.x - s, p.y - s, s * 2, s * 2);
      }
      ctx!.globalAlpha = 1;
    } else {
      raf = requestAnimationFrame(frame);
    }

    return () => {
      cancelAnimationFrame(raf);
      window.removeEventListener("resize", resize);
      window.removeEventListener("myquiz:effect", onEffect);
    };
  }, [isLight]);

  const rays = isLight ? LIGHT_RAYS : DARK_RAYS;

  return (
    <div data-backdrop aria-hidden className="pointer-events-none fixed inset-0 -z-10 overflow-hidden">
      <div className="absolute inset-0" style={{ background: isLight ? LIGHT_BG : DARK_BG }} />

      {/* Animated light rays */}
      <div className="absolute left-[6%] top-[-30%] h-[170%] w-[22%] rotate-[18deg]">
        <div className={`h-full w-full bg-gradient-to-b ${rays[0]} blur-3xl animate-[ray_20s_ease-in-out_infinite]`} />
      </div>
      <div className="absolute left-[42%] top-[-30%] h-[170%] w-[15%] rotate-[22deg]">
        <div className={`h-full w-full bg-gradient-to-b ${rays[1]} blur-3xl animate-[ray_26s_ease-in-out_infinite] [animation-delay:-9s]`} />
      </div>
      <div className="absolute left-[74%] top-[-30%] h-[170%] w-[20%] rotate-[14deg]">
        <div className={`h-full w-full bg-gradient-to-b ${rays[2]} blur-3xl animate-[ray_24s_ease-in-out_infinite] [animation-delay:-14s]`} />
      </div>

      <canvas ref={canvasRef} className="absolute inset-0 h-full w-full" />
    </div>
  );
}

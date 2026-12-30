"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { ApiRequestError } from "@/lib/api";
import { useLogout, useMe, useUpdateProfile } from "@/lib/auth";
import { useCreateQuiz } from "@/lib/quizzes";
import { formatBytes, useStorageUsage } from "@/lib/uploads";
import { ThemeToggle } from "@/components/theme-toggle";

const inputClass =
  "mt-1 w-full rounded-xl border border-white/10 bg-black/30 px-3 py-2 text-white outline-none focus:border-indigo-400/60";

const navItems = [
  { href: "/dashboard", label: "Мои квизы", key: "quizzes" },
  { href: "/history", label: "История игр", key: "history" },
];

function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "?";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[1][0]).toUpperCase();
}

export function HostShell({
  active,
  children,
}: {
  active: "quizzes" | "history";
  children: React.ReactNode;
}) {
  const router = useRouter();
  const { data: user, isLoading } = useMe();
  const logout = useLogout();
  const updateProfile = useUpdateProfile();
  const createQuiz = useCreateQuiz();

  const [menuOpen, setMenuOpen] = useState(false);
  const [profileOpen, setProfileOpen] = useState(false);
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");
  const [title, setTitle] = useState("");

  const storage = useStorageUsage(menuOpen);

  const usage = storage.data;
  const usedPercent = usage
    ? Math.min(100, Math.round((usage.used_bytes / Math.max(1, usage.limit_bytes)) * 100))
    : 0;
  const usedBarColor =
    usedPercent >= 90 ? "bg-red-400" : usedPercent >= 75 ? "bg-amber-400" : "bg-indigo-400";

  useEffect(() => {
    if (!isLoading && !user) router.replace("/login");
  }, [isLoading, user, router]);

  if (isLoading || !user) {
    return (
      <main className="flex flex-1 items-center justify-center p-6 text-white/50">Загрузка…</main>
    );
  }

  function openProfile() {
    setDisplayName(user?.display_name ?? "");
    setPassword("");
    setProfileOpen(true);
    setMenuOpen(false);
  }

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-1 flex-col gap-5 p-5">
      {/* Top bar */}
      <header className="flex items-center justify-between">
        <Link href="/dashboard" className="accent-text text-2xl font-extrabold tracking-tight">
          myquiz
        </Link>
        <div className="flex items-center gap-3">
          <div className="relative">
            <button
              onClick={() => setMenuOpen((v) => !v)}
              aria-label="Профиль"
              className="accent-solid flex h-11 w-11 items-center justify-center rounded-full text-sm font-bold text-white"
            >
              {initials(user.display_name)}
            </button>
            {menuOpen && (
              <div className="panel absolute right-0 top-14 z-20 flex w-56 flex-col gap-1 rounded-3xl border border-white/10 p-2 shadow-2xl backdrop-blur-xl">
                <div className="px-2 py-1">
                  <p className="text-sm font-medium text-white/95">{user.display_name}</p>
                  <p className="text-xs text-white/50">@{user.username}</p>
                </div>
                <div className="mx-1 rounded-xl border border-white/10 bg-black/20 px-3 py-2">
                  <div className="flex items-center justify-between text-xs">
                    <span className="text-white/60">Хранилище</span>
                    <span
                      className={
                        usedPercent >= 90
                          ? "text-red-300"
                          : usedPercent >= 75
                            ? "text-amber-300"
                            : "text-white/70"
                      }
                    >
                      {usage
                        ? `${formatBytes(usage.used_bytes)} из ${formatBytes(usage.limit_bytes)}`
                        : storage.isLoading
                          ? "…"
                          : "недоступно"}
                    </span>
                  </div>
                  <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-white/10">
                    <div className={`h-full rounded-full ${usedBarColor}`} style={{ width: `${usedPercent}%` }} />
                  </div>
                  <p className="mt-1 text-[11px] text-white/40">
                    {usage
                      ? `Осталось ${formatBytes(usage.remaining_bytes)} · ${usedPercent}% занято`
                      : storage.isLoading
                        ? "Загрузка…"
                        : ""}
                  </p>
                </div>
                <button
                  onClick={openProfile}
                  className="rounded-lg px-3 py-2 text-left text-sm text-white/85 hover:bg-white/5"
                >
                  Редактировать профиль
                </button>
                <button
                  onClick={() => logout.mutate()}
                  className="rounded-lg px-3 py-2 text-left text-sm text-red-300 hover:bg-red-500/10"
                >
                  Выйти
                </button>
              </div>
            )}
          </div>
          <ThemeToggle />
        </div>
      </header>

      <div className="flex flex-col gap-5 md:flex-row">
        {/* Sidebar */}
        <aside className="flex w-full shrink-0 flex-col gap-4 md:w-72">
          <div className="flex flex-col gap-3">
            <h2 className="text-2xl font-bold text-white/95">Меню</h2>
            <nav className="glass flex flex-col gap-1 p-3">
              {navItems.map((n) => (
                <Link
                  key={n.key}
                  href={n.href}
                  className={`rounded-xl px-3 py-2 text-sm transition ${
                    active === n.key ? "bg-white/10 text-white" : "text-white/70 hover:bg-white/5"
                  }`}
                >
                  {n.label}
                </Link>
              ))}
            </nav>
          </div>

          <form
            onSubmit={(e) => {
              e.preventDefault();
              createQuiz.mutate(
                { title, default_time_limit_s: 20, default_points: 1000, show_scores: true },
                {
                  onSuccess: (quiz) => {
                    setTitle("");
                    router.push(`/quizzes/${quiz.id}`);
                  },
                },
              );
            }}
            className="glass flex flex-col gap-3 p-4"
          >
            <h2 className="text-sm font-semibold text-white/85">Новый квиз</h2>
            <input
              required
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Название"
              className="rounded-xl border border-white/10 bg-black/30 px-3 py-2 text-sm text-white outline-none focus:border-indigo-400/60"
            />
            <button
              type="submit"
              disabled={createQuiz.isPending}
              className="accent-solid rounded-xl px-4 py-2 text-sm font-semibold text-white disabled:opacity-60"
            >
              {createQuiz.isPending ? "Создаём…" : "Создать квиз"}
            </button>
            {createQuiz.error instanceof ApiRequestError && (
              <p className="text-xs text-red-400">{createQuiz.error.message}</p>
            )}
          </form>
        </aside>

        {/* Content */}
        <div className="flex min-w-0 flex-1 flex-col gap-5">{children}</div>
      </div>

      {profileOpen && (
        <div className="scrim fixed inset-0 z-50 flex items-center justify-center p-4">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              updateProfile.mutate(
                { display_name: displayName, password: password || undefined },
                { onSuccess: () => setProfileOpen(false) },
              );
            }}
            className="panel w-full max-w-md rounded-3xl border border-white/10 p-6 shadow-2xl backdrop-blur-xl"
          >
            <h2 className="text-lg font-semibold text-white/90">Профиль</h2>
            <label className="mt-4 block text-sm text-white/70">
              Имя
              <input
                required
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                className={inputClass}
              />
            </label>
            <label className="mt-3 block text-sm text-white/70">
              Новый пароль (необязательно)
              <input
                type="password"
                minLength={4}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="оставьте пустым, чтобы не менять"
                className={inputClass}
              />
            </label>
            {updateProfile.error instanceof ApiRequestError && (
              <p className="mt-2 text-sm text-red-400">{updateProfile.error.message}</p>
            )}
            <div className="mt-5 flex gap-2">
              <button
                type="submit"
                disabled={updateProfile.isPending}
                className="accent-solid rounded-xl px-4 py-2 text-sm font-semibold text-white disabled:opacity-60"
              >
                {updateProfile.isPending ? "Сохраняем…" : "Сохранить"}
              </button>
              <button
                type="button"
                onClick={() => setProfileOpen(false)}
                className="rounded-xl border border-white/15 px-4 py-2 text-sm text-white/80 hover:bg-white/5"
              >
                Отмена
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
}

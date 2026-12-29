"use client";

import Link from "next/link";
import { useState } from "react";
import { ApiRequestError } from "@/lib/api";
import { useResetPassword } from "@/lib/auth";

export default function ResetPage() {
  const reset = useResetPassword();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [done, setDone] = useState(false);

  const errorMessage =
    reset.error instanceof ApiRequestError
      ? reset.error.message
      : reset.error
        ? "Не удалось сбросить пароль"
        : null;

  return (
    <main className="flex flex-1 items-center justify-center p-6">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          reset.mutate(
            { username, password },
            { onSuccess: () => setDone(true) },
          );
        }}
        className="glass w-full max-w-md p-8"
      >
        <h1 className="accent-text text-3xl font-bold">Сброс пароля</h1>
        <p className="mt-2 text-sm text-white/60">
          Введите ник и новый пароль. Почта не нужна.
        </p>

        <label className="mt-6 block text-sm text-white/70">
          Ник
          <input
            type="text"
            required
            autoComplete="username"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            className="mt-1 w-full rounded-xl border border-white/10 bg-black/30 px-4 py-3 text-white outline-none focus:border-indigo-400/60"
          />
        </label>

        <label className="mt-4 block text-sm text-white/70">
          Новый пароль
          <input
            type="password"
            required
            minLength={4}
            autoComplete="new-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className="mt-1 w-full rounded-xl border border-white/10 bg-black/30 px-4 py-3 text-white outline-none focus:border-indigo-400/60"
          />
        </label>

        {done && (
          <p className="mt-4 text-sm text-emerald-400">
            Пароль обновлён. Теперь можно войти с новым паролем.
          </p>
        )}
        {errorMessage && (
          <p className="mt-4 text-sm text-red-400">{errorMessage}</p>
        )}

        <button
          type="submit"
          disabled={reset.isPending}
          className="accent-solid mt-6 w-full rounded-2xl px-5 py-3 font-semibold text-white transition disabled:opacity-60"
        >
          {reset.isPending ? "Сохраняем…" : "Сбросить пароль"}
        </button>

        <p className="mt-4 text-center text-sm text-white/60">
          Вспомнили пароль?{" "}
          <Link href="/login" className="text-indigo-300 hover:underline">
            Войти
          </Link>
        </p>
      </form>
    </main>
  );
}

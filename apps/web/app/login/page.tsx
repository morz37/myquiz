"use client";

import Link from "next/link";
import { useState } from "react";
import { ApiRequestError } from "@/lib/api";
import { useLogin } from "@/lib/auth";

export default function LoginPage() {
  const login = useLogin();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");

  const errorMessage =
    login.error instanceof ApiRequestError
      ? login.error.message
      : login.error
        ? "Не удалось войти"
        : null;

  return (
    <main className="flex flex-1 items-center justify-center p-6">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          login.mutate({ username, password });
        }}
        className="glass w-full max-w-md p-8"
      >
        <h1 className="accent-text text-3xl font-bold">Вход</h1>
        <p className="mt-2 text-sm text-white/60">Кабинет ведущего</p>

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
          Пароль
          <input
            type="password"
            required
            minLength={4}
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className="mt-1 w-full rounded-xl border border-white/10 bg-black/30 px-4 py-3 text-white outline-none focus:border-indigo-400/60"
          />
        </label>

        {errorMessage && (
          <p className="mt-4 text-sm text-red-400">{errorMessage}</p>
        )}

        <button
          type="submit"
          disabled={login.isPending}
          className="accent-solid mt-6 w-full rounded-2xl px-5 py-3 font-semibold text-white transition disabled:opacity-60"
        >
          {login.isPending ? "Входим…" : "Войти"}
        </button>

        <p className="mt-4 text-center text-sm text-white/60">
          <Link href="/reset" className="text-indigo-300 hover:underline">
            Забыли пароль?
          </Link>
        </p>
        <p className="mt-2 text-center text-sm text-white/60">
          Нет аккаунта?{" "}
          <Link href="/register" className="text-indigo-300 hover:underline">
            Зарегистрироваться
          </Link>
        </p>
      </form>
    </main>
  );
}

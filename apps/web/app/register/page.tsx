"use client";

import Link from "next/link";
import { useState } from "react";
import { ApiRequestError } from "@/lib/api";
import { useRegister } from "@/lib/auth";

export default function RegisterPage() {
  const register = useRegister();
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");

  const errorMessage =
    register.error instanceof ApiRequestError
      ? register.error.message
      : register.error
        ? "Не удалось зарегистрироваться"
        : null;

  return (
    <main className="flex flex-1 items-center justify-center p-6">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          register.mutate({ email, password, display_name: displayName });
        }}
        className="glass w-full max-w-md p-8"
      >
        <h1 className="accent-text text-3xl font-bold">Регистрация</h1>
        <p className="mt-2 text-sm text-white/60">Создайте аккаунт ведущего</p>

        <label className="mt-6 block text-sm text-white/70">
          Имя
          <input
            type="text"
            required
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
            className="mt-1 w-full rounded-xl border border-white/10 bg-black/30 px-4 py-3 text-white outline-none focus:border-indigo-400/60"
          />
        </label>

        <label className="mt-4 block text-sm text-white/70">
          Email
          <input
            type="email"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            className="mt-1 w-full rounded-xl border border-white/10 bg-black/30 px-4 py-3 text-white outline-none focus:border-indigo-400/60"
          />
        </label>

        <label className="mt-4 block text-sm text-white/70">
          Пароль
          <input
            type="password"
            required
            minLength={8}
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
          disabled={register.isPending}
          className="accent-solid mt-6 w-full rounded-2xl px-5 py-3 font-semibold text-white transition disabled:opacity-60"
        >
          {register.isPending ? "Создаём…" : "Создать аккаунт"}
        </button>

        <p className="mt-4 text-center text-sm text-white/60">
          Уже есть аккаунт?{" "}
          <Link href="/login" className="text-indigo-300 hover:underline">
            Войти
          </Link>
        </p>
      </form>
    </main>
  );
}

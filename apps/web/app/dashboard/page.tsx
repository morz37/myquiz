"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { Stagger, StaggerItem } from "@/components/motion";
import { ApiRequestError } from "@/lib/api";
import { useLogout, useMe } from "@/lib/auth";
import { useCreateQuiz, useDeleteQuiz, useQuizzes } from "@/lib/quizzes";
import { useCreateRoom } from "@/lib/rooms";

export default function DashboardPage() {
  const router = useRouter();
  const { data: user, isLoading } = useMe();
  const logout = useLogout();

  const quizzes = useQuizzes();
  const createQuiz = useCreateQuiz();
  const deleteQuiz = useDeleteQuiz();
  const createRoom = useCreateRoom();

  const [title, setTitle] = useState("");
  const [timeLimit, setTimeLimit] = useState(20);
  const [points, setPoints] = useState(1000);

  useEffect(() => {
    if (!isLoading && !user) {
      router.replace("/login");
    }
  }, [isLoading, user, router]);

  if (isLoading || !user) {
    return (
      <main className="flex flex-1 items-center justify-center p-6">
        <p className="text-white/50">Загрузка…</p>
      </main>
    );
  }

  const createError =
    createQuiz.error instanceof ApiRequestError ? createQuiz.error.message : null;

  return (
    <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-6 p-6">
      <div className="glass flex items-start justify-between gap-4 p-6">
        <div>
          <h1 className="accent-text text-3xl font-bold">
            Привет, {user.display_name}
          </h1>
          <p className="mt-1 text-sm text-white/60">{user.email}</p>
        </div>
        <button
          onClick={() => logout.mutate()}
          disabled={logout.isPending}
          className="rounded-xl border border-white/15 px-4 py-2 text-sm text-white/80 transition hover:bg-white/5 disabled:opacity-60"
        >
          Выйти
        </button>
      </div>

      <form
        onSubmit={(e) => {
          e.preventDefault();
          createQuiz.mutate(
            {
              title,
              default_time_limit_s: timeLimit,
              default_points: points,
              show_scores: true,
            },
            {
              onSuccess: (quiz) => {
                setTitle("");
                router.push(`/quizzes/${quiz.id}`);
              },
            },
          );
        }}
        className="glass p-6"
      >
        <h2 className="text-lg font-semibold text-white/90">Новый квиз</h2>
        <div className="mt-4 flex flex-col gap-4 sm:flex-row sm:items-end">
          <label className="flex-1 text-sm text-white/70">
            Название
            <input
              required
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Мой квиз"
              className="mt-1 w-full rounded-xl border border-white/10 bg-black/30 px-4 py-3 text-white outline-none focus:border-indigo-400/60"
            />
          </label>
          <label className="text-sm text-white/70">
            Время (с)
            <input
              type="number"
              min={5}
              max={600}
              value={timeLimit}
              onChange={(e) => setTimeLimit(Number(e.target.value))}
              className="mt-1 w-24 rounded-xl border border-white/10 bg-black/30 px-3 py-3 text-white outline-none focus:border-indigo-400/60"
            />
          </label>
          <label className="text-sm text-white/70">
            Баллы
            <input
              type="number"
              min={0}
              max={10000}
              value={points}
              onChange={(e) => setPoints(Number(e.target.value))}
              className="mt-1 w-24 rounded-xl border border-white/10 bg-black/30 px-3 py-3 text-white outline-none focus:border-indigo-400/60"
            />
          </label>
          <button
            type="submit"
            disabled={createQuiz.isPending}
            className="accent-solid rounded-2xl px-5 py-3 font-semibold text-white transition disabled:opacity-60"
          >
            Создать
          </button>
        </div>
        {createError && <p className="mt-3 text-sm text-red-400">{createError}</p>}
      </form>

      <section className="flex flex-col gap-3">
        <h2 className="text-lg font-semibold text-white/90">Мои квизы</h2>
        {quizzes.isLoading && <p className="text-white/50">Загрузка…</p>}
        {quizzes.data?.length === 0 && (
          <p className="glass p-6 text-sm text-white/50">
            Пока нет квизов. Создайте первый выше.
          </p>
        )}
        <Stagger className="grid gap-3 sm:grid-cols-2">
          {quizzes.data?.map((quiz) => (
            <StaggerItem key={quiz.id} className="glass flex flex-col gap-3 p-5">
              <div>
                <h3 className="text-lg font-semibold text-white/95">{quiz.title}</h3>
                <p className="mt-1 text-xs text-white/50">
                  {quiz.question_count} вопр. · {quiz.default_time_limit_s} c ·{" "}
                  {quiz.default_points} баллов
                </p>
              </div>
              <div className="mt-auto flex gap-2">
                <button
                  onClick={() =>
                    createRoom.mutate(quiz.id, {
                      onSuccess: (res) => router.push(`/rooms/${res.room.code}`),
                    })
                  }
                  disabled={createRoom.isPending || quiz.question_count === 0}
                  title={quiz.question_count === 0 ? "Добавьте хотя бы один вопрос" : undefined}
                  className="accent-solid rounded-xl px-3 py-2 text-sm font-semibold text-white transition disabled:opacity-50"
                >
                  Запустить
                </button>
                <Link
                  href={`/quizzes/${quiz.id}`}
                  className="rounded-xl border border-white/15 px-3 py-2 text-sm text-white/85 transition hover:bg-white/5"
                >
                  Открыть
                </Link>
                <button
                  onClick={() => {
                    if (confirm(`Удалить квиз «${quiz.title}»?`)) {
                      deleteQuiz.mutate(quiz.id);
                    }
                  }}
                  className="rounded-xl border border-red-400/30 px-3 py-2 text-sm text-red-300 transition hover:bg-red-500/10"
                >
                  Удалить
                </button>
              </div>
            </StaggerItem>
          ))}
        </Stagger>
      </section>
    </main>
  );
}

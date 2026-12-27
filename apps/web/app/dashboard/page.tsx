"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { HostShell } from "@/components/host-shell";
import { Stagger, StaggerItem } from "@/components/motion";
import { useCreateRoom } from "@/lib/rooms";
import { useDeleteQuiz, useQuizzes } from "@/lib/quizzes";

export default function DashboardPage() {
  const router = useRouter();
  const quizzes = useQuizzes();
  const createRoom = useCreateRoom();
  const deleteQuiz = useDeleteQuiz();

  return (
    <HostShell active="quizzes">
      <section className="flex flex-col gap-3">
        <h1 className="text-2xl font-bold text-white/95">Мои квизы</h1>
        {quizzes.isLoading && <p className="text-white/50">Загрузка…</p>}
        {quizzes.data?.length === 0 && (
          <p className="glass p-6 text-sm text-white/50">
            Пока нет квизов. Создайте первый в блоке «Новый квиз» слева.
          </p>
        )}
        <Stagger className="grid gap-3 sm:grid-cols-2">
          {quizzes.data?.map((quiz) => (
            <StaggerItem key={quiz.id} className="glass flex flex-col gap-3 p-5">
              <div>
                <h3 className="text-lg font-semibold text-white/95">{quiz.title}</h3>
                <p className="mt-1 text-xs text-white/50">
                  {quiz.question_count} вопр. · {quiz.default_time_limit_s} c · {quiz.default_points} баллов
                </p>
              </div>
              <div className="mt-auto flex flex-wrap gap-2">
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
                    if (confirm(`Удалить квиз «${quiz.title}»?`)) deleteQuiz.mutate(quiz.id);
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
    </HostShell>
  );
}

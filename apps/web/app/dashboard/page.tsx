"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { HostShell } from "@/components/host-shell";
import { ConnectionCard } from "@/components/connection-card";
import { Select } from "@/components/select";
import { useConfirm } from "@/components/confirm-dialog";
import { useCreateRoom } from "@/lib/rooms";
import { useDeleteQuiz, useQuizzes } from "@/lib/quizzes";

type SortOrder = "new" | "old";

export default function DashboardPage() {
  const router = useRouter();
  const quizzes = useQuizzes();
  const createRoom = useCreateRoom();
  const deleteQuiz = useDeleteQuiz();
  const confirmAction = useConfirm();

  const [query, setQuery] = useState("");
  const [sort, setSort] = useState<SortOrder>("new");

  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    const list = (quizzes.data ?? []).filter((quiz) =>
      q ? quiz.title.toLowerCase().includes(q) : true,
    );
    return [...list].sort((a, b) => {
      const da = new Date(a.created_at).getTime();
      const db = new Date(b.created_at).getTime();
      return sort === "new" ? db - da : da - db;
    });
  }, [quizzes.data, query, sort]);

  return (
    <HostShell active="quizzes">
      <section className="flex flex-col gap-4">
        <h1 className="text-2xl font-bold text-white/95">Мои квизы</h1>

        <ConnectionCard />

        <div className="flex flex-wrap items-center gap-3">
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Поиск по названию квиза…"
            className="glass min-w-0 flex-1 px-4 py-3 text-white outline-none focus:border-indigo-400/60"
          />
          <Select
            value={sort}
            onChange={(v) => setSort(v as SortOrder)}
            ariaLabel="Сортировка"
            triggerClassName="glass px-4 py-3 text-white outline-none focus:border-indigo-400/60"
            options={[
              { value: "new", label: "Сначала новые" },
              { value: "old", label: "Сначала старые" },
            ]}
          />
        </div>

        {quizzes.isLoading && <p className="text-white/50">Загрузка…</p>}
        {!quizzes.isLoading && visible.length === 0 && (
          <p className="glass p-6 text-sm text-white/50">
            {query ? "Ничего не найдено." : "Пока нет квизов. Создайте первый в блоке «Новый квиз» слева."}
          </p>
        )}

        <div className="flex flex-col gap-2">
          {visible.map((quiz) => (
            <div key={quiz.id} className="glass flex flex-wrap items-center justify-between gap-3 p-4">
              <div className="min-w-0">
                <p className="font-semibold text-white/95">{quiz.title}</p>
                <p className="mt-0.5 text-xs text-white/50">
                  {quiz.question_count} вопр. · {quiz.default_time_limit_s} c · {quiz.default_points} баллов ·
                  создан {new Date(quiz.created_at).toLocaleDateString()}
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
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
                  Редактировать
                </Link>
                <button
                  onClick={async () => {
                    const ok = await confirmAction({
                      title: "Удалить квиз?",
                      description: `«${quiz.title}» будет удалён безвозвратно.`,
                      confirmLabel: "Удалить квиз",
                    });
                    if (ok) deleteQuiz.mutate(quiz.id);
                  }}
                  className="rounded-xl border border-red-400/30 px-3 py-2 text-sm text-red-300 transition hover:bg-red-500/10"
                >
                  Удалить
                </button>
              </div>
            </div>
          ))}
        </div>
      </section>
    </HostShell>
  );
}

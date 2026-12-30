"use client";

import Link from "next/link";
import { useState } from "react";
import { HostShell } from "@/components/host-shell";
import { useConfirm } from "@/components/confirm-dialog";
import { useDeleteAllRooms, useHostRooms } from "@/lib/rooms";

const roomStatusLabel: Record<string, string> = {
  lobby: "Лобби",
  playing: "Игра идёт",
  finished: "Завершена",
};

export default function HistoryPage() {
  const rooms = useHostRooms();
  const deleteAll = useDeleteAllRooms();
  const confirmAction = useConfirm();
  const [query, setQuery] = useState("");

  const filtered = (rooms.data ?? []).filter((r) => {
    const q = query.trim().toLowerCase();
    if (!q) return true;
    return r.quiz_title.toLowerCase().includes(q) || r.code.toLowerCase().includes(q);
  });

  async function clearHistory() {
    const ok = await confirmAction({
      title: "Очистить историю игр?",
      description: "Все записи об играх будут удалены безвозвратно.",
      confirmLabel: "Очистить",
    });
    if (!ok) return;
    deleteAll.mutate();
  }

  return (
    <HostShell active="history">
      <section className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h1 className="text-2xl font-bold text-white/95">История игр</h1>
          <button
            onClick={clearHistory}
            disabled={deleteAll.isPending || (rooms.data?.length ?? 0) === 0}
            className="rounded-xl border border-red-400/30 px-4 py-2 text-sm text-red-300 transition hover:bg-red-500/10 disabled:opacity-50"
          >
            {deleteAll.isPending ? "Удаляем…" : "Очистить историю"}
          </button>
        </div>

        <input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Поиск по названию квиза или коду комнаты…"
          className="glass w-full px-4 py-3 text-white outline-none focus:border-indigo-400/60"
        />

        {rooms.isLoading && <p className="text-white/50">Загрузка…</p>}
        {!rooms.isLoading && filtered.length === 0 && (
          <p className="glass p-6 text-sm text-white/50">
            {query ? "Ничего не найдено." : "История пуста."}
          </p>
        )}

        <div className="flex flex-col gap-2">
          {filtered.map((room) => (
            <div key={room.id} className="glass flex flex-wrap items-center justify-between gap-3 p-4">
              <div>
                <p className="font-semibold text-white/95">{room.quiz_title}</p>
                <p className="mt-0.5 text-xs text-white/50">
                  Код {room.code} · {roomStatusLabel[room.status] ?? room.status} ·{" "}
                  {new Date(room.created_at).toLocaleString()} · игроков: {room.participant_count}
                </p>
              </div>
              <Link
                href={`/rooms/${room.code}`}
                className="rounded-xl border border-white/15 px-3 py-2 text-sm text-white/85 transition hover:bg-white/5"
              >
                Открыть
              </Link>
            </div>
          ))}
        </div>
      </section>
    </HostShell>
  );
}

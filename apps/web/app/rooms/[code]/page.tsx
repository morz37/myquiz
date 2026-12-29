"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { usePathSegment } from "@/lib/route";
import { useJoinOrigin } from "@/lib/server";
import { desktop } from "@/lib/desktop";
import { Fragment, Suspense, useCallback, useEffect, useState } from "react";
import QRCode from "react-qr-code";
import { useMe } from "@/lib/auth";
import { type GameState, formatReaction, useGameSocket, useRoomControls } from "@/lib/game";
import { MediaView } from "@/components/media";
import { ThemeToggle } from "@/components/theme-toggle";

const phaseLabels: Record<string, string> = {
  waiting: "ожидание выбора",
  question_selected: "вопрос выбран",
  playing: "раунд запущен",
  answer_locked: "определён отвечающий",
  answer_revealed: "ответ показан",
  retry: "новая попытка",
  completed: "вопрос завершён",
};

export default function HostRoomPage() {
  return (
    <Suspense fallback={<Center>Загрузка…</Center>}>
      <Route />
    </Suspense>
  );
}

function Center({ children }: { children: React.ReactNode }) {
  return <main className="flex flex-1 items-center justify-center p-6 text-white/60">{children}</main>;
}

function Avatar({ url, name, size = 32 }: { url: string | null; name: string; size?: number }) {
  if (url) return <img src={url} alt="" className="rounded-full object-cover" style={{ width: size, height: size }} />;
  return (
    <span
      className="flex items-center justify-center rounded-full bg-white/10 text-xs font-semibold text-white/80"
      style={{ width: size, height: size }}
    >
      {name.slice(0, 1).toUpperCase()}
    </span>
  );
}

function Route() {
  const code = usePathSegment(1).toUpperCase();
  const router = useRouter();
  const { data: user, isLoading } = useMe();
  const [state, setState] = useState<GameState | null>(null);
  const [editScore, setEditScore] = useState<{ id: string; value: string } | null>(null);

  const onState = useCallback((s: GameState) => setState(s), []);
  const { connected } = useGameSocket(user ? `/api/v1/rooms/${code}/ws` : "", onState);
  const controls = useRoomControls(code);

  const origin = useJoinOrigin();
  useEffect(() => {
    if (!isLoading && !user) router.replace("/login");
  }, [isLoading, user, router]);

  if (isLoading) return <Center>Загрузка…</Center>;
  if (!user) return null;

  const joinUrl = origin ? `${origin}/r/${code}` : `/r/${code}`;
  const status = state?.status ?? "lobby";
  const c = state?.current ?? null;
  const phase = state?.phase ?? "waiting";
  const roundType = state?.round_type ?? "svoya";
  const buzzer = state?.buzzed[0];
  const buzzerScore = buzzer ? state?.scores.find((s) => s.participant_id === buzzer.participant_id) : undefined;

  return (
    <main className="mx-auto flex w-full max-w-5xl flex-1 flex-col gap-5 p-6">
      <div className="flex items-center justify-between">
        <Link href="/dashboard" className="accent-text text-sm hover:underline">
          ← К списку квизов
        </Link>
        <div className="flex items-center gap-3">
          <ThemeToggle onChange={(t) => controls.setTheme.mutate(t)} />
          <a
            href={`/rooms/${code}/screen`}
            target="_blank"
            rel="noreferrer"
            onClick={(e) => {
              // In the desktop app, open the board as a second window that can
              // go fullscreen on an external display (HDMI / AirPlay).
              const bridge = desktop();
              if (bridge) {
                e.preventDefault();
                void bridge.openBoard({ code });
              }
            }}
            className="rounded-xl border border-white/15 px-3 py-1.5 text-sm text-white/85 transition hover:bg-white/5"
          >
            Общий экран ↗
          </a>
          <span className={`text-xs ${connected ? "text-emerald-400" : "text-white/40"}`}>
            {connected ? "● подключено" : "○ соединение…"}
          </span>
        </div>
      </div>

      <div className="glass flex flex-col gap-4 p-6 sm:flex-row sm:items-center">
        <div className="flex-1">
          <p className="text-sm text-white/50">Код комнаты · {state?.quiz_title ?? ""}</p>
          <p className="accent-text text-4xl font-extrabold tracking-[0.2em]">{code}</p>
          <p className="mt-2 text-sm text-white/60">Игроков: {state?.scores.length ?? 0}</p>
          <div className="mt-3 truncate rounded-xl border border-white/10 bg-black/30 px-3 py-2 text-sm text-white/80">
            {joinUrl}
          </div>
        </div>
        <div className="rounded-2xl bg-white p-3">
          <QRCode value={joinUrl} size={104} />
        </div>
      </div>

      {status === "lobby" && (
        <button
          onClick={() => controls.start.mutate()}
          disabled={controls.start.isPending || (state?.scores.length ?? 0) === 0}
          className="accent-solid w-fit rounded-2xl px-6 py-3 font-semibold text-white disabled:opacity-50"
        >
          Начать игру
        </button>
      )}

      {status !== "lobby" && state && (
        <>
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-sm text-white/60">
              Раунд {state.round_index + 1} из {state.round_count}:{" "}
              <span className="text-white/85">{state.board[state.round_index]?.title}</span>
            </span>
            <div className="ml-auto flex gap-2">
              <button
                onClick={() => controls.setRound.mutate(state.round_index - 1)}
                disabled={state.round_index === 0 || controls.setRound.isPending}
                className="rounded-xl border border-white/15 px-3 py-1.5 text-sm text-white/80 hover:bg-white/5 disabled:opacity-50"
              >
                ← Раунд
              </button>
              <button
                onClick={() => controls.setRound.mutate(state.round_index + 1)}
                disabled={state.round_index >= state.round_count - 1 || controls.setRound.isPending}
                className="rounded-xl border border-white/15 px-3 py-1.5 text-sm text-white/80 hover:bg-white/5 disabled:opacity-50"
              >
                Раунд →
              </button>
              <button
                onClick={() => controls.end.mutate()}
                className="rounded-xl border border-red-400/30 px-3 py-1.5 text-sm text-red-300 hover:bg-red-500/10"
              >
                Завершить
              </button>
            </div>
          </div>

          {/* Board (svoya only) */}
          {roundType === "svoya" && (
          <div className="glass overflow-x-auto p-4">
            {(() => {
              const round = state.board[state.round_index];
              if (!round) return null;
              return (
                <div className="grid gap-2" style={{ gridTemplateColumns: `140px repeat(${round.values.length}, minmax(64px, 1fr))` }}>
                  <div />
                  {round.values.map((v) => (
                    <div key={v} className="rounded-lg bg-white/5 px-2 py-1 text-center text-sm font-semibold text-white/80">
                      {v}
                    </div>
                  ))}
                  {round.rows.map((row) => (
                    <Fragment key={row.category_id}>
                      <div className="flex items-center rounded-lg bg-white/5 px-3 py-2 text-sm font-semibold text-white/90">
                        {row.title}
                      </div>
                      {row.cells.map((cell, ci) => {
                        const active = cell.question_id && cell.question_id === c?.question_id && phase !== "completed";
                        return (
                          <button
                            key={ci}
                            onClick={() => cell.question_id && controls.select.mutate(cell.question_id)}
                            disabled={!cell.has_question || cell.answered || controls.select.isPending}
                            className={`rounded-lg border px-2 py-3 text-center text-base font-bold transition ${
                              active
                                ? "border-orange-400/70 bg-orange-500/20 text-orange-200"
                                : cell.answered
                                  ? "border-white/5 bg-black/20 text-white/20"
                                  : !cell.has_question
                                    ? "border-white/5 bg-black/10 text-white/15"
                                    : "border-white/10 bg-black/30 text-indigo-300 hover:border-indigo-400/60"
                            }`}
                          >
                            {cell.value}
                          </button>
                        );
                      })}
                    </Fragment>
                  ))}
                </div>
              );
            })()}
          </div>
          )}

          {/* Current question controls */}
          {c && (
            <div className="glass flex flex-col gap-4 p-6">
              <div className="flex items-center justify-between">
                <p className="text-sm text-white/50">
                  {c.category_title} · {c.value}
                </p>
                <p className="text-sm text-white/60">{phaseLabels[phase] ?? phase}</p>
              </div>

              {!c.question_hidden && (
                <div>
                  {c.question_text && <p className="text-2xl font-semibold text-white/95">{c.question_text}</p>}
                  {c.question_media_url && (
                    <MediaView
                      url={c.question_media_url}
                      className="mt-3 w-full max-w-xl"
                      imgClassName="mt-3 max-h-72 rounded-2xl object-contain"
                    />
                  )}
                </div>
              )}

              {roundType !== "choice" && (c.answer_text || c.answer_media_url) && (
                <div className="rounded-xl border border-emerald-400/30 bg-emerald-500/5 px-4 py-3">
                  <p className="text-xs text-emerald-200/70">Правильный ответ (для ведущего)</p>
                  {c.answer_text && <p className="text-lg font-semibold text-emerald-100">{c.answer_text}</p>}
                  {c.answer_media_url && !c.answer_text && (
                    <p className="text-sm text-emerald-200/70">
                      Файл ответа воспроизведётся на общем экране при показе ответа.
                    </p>
                  )}
                </div>
              )}

              {state.late_buzz && (
                <div className="rounded-2xl border border-orange-400/50 bg-orange-500/10 p-4">
                  <p className="font-semibold text-orange-100">Запрос после таймера</p>
                  <p className="mt-1 text-sm text-orange-200/90">
                    {state.late_buzz.nickname} нажал(а) после окончания времени · реакция{" "}
                    {formatReaction(state.late_buzz.reaction_ms)}. Принять ответ?
                  </p>
                  <div className="mt-3 flex flex-wrap gap-2">
                    <button
                      onClick={() => controls.lateAccept.mutate()}
                      className="rounded-2xl bg-emerald-500 px-4 py-2 text-sm font-semibold text-white hover:bg-emerald-400"
                    >
                      Принять ответ
                    </button>
                    <button
                      onClick={() => controls.lateDeny.mutate()}
                      className="rounded-2xl border border-white/15 px-4 py-2 text-sm font-semibold text-white/85 hover:bg-white/5"
                    >
                      Не принимать
                    </button>
                    <button
                      onClick={() => controls.replay.mutate()}
                      className="rounded-2xl border border-indigo-400/40 bg-indigo-500/10 px-4 py-2 text-sm font-semibold text-indigo-100 hover:bg-indigo-500/20"
                    >
                      Воспроизвести вопрос ещё раз
                    </button>
                  </div>
                </div>
              )}

              {buzzer && (
                <div className="flex items-center gap-3 rounded-2xl border border-orange-400/50 bg-orange-500/10 p-4">
                  <Avatar url={buzzerScore?.avatar_url ?? null} name={buzzer.nickname} size={48} />
                  <div className="flex-1">
                    <p className="font-semibold text-white/95">{buzzer.nickname}</p>
                    <p className="text-xs text-orange-200/80">нажал первым · реакция {formatReaction(buzzer.reaction_ms)}</p>
                  </div>
                </div>
              )}

              {roundType === "choice" && c.options.length > 0 && (
                <div className="grid gap-2 sm:grid-cols-2">
                  {c.options.map((o) => {
                    const correct = state.admin_correct_options.includes(o.index);
                    return (
                      <div
                        key={o.index}
                        className={`rounded-xl border px-4 py-3 ${
                          correct
                            ? "border-emerald-400/60 bg-emerald-500/15 text-emerald-100"
                            : "border-white/10 bg-black/20 text-white/85"
                        }`}
                      >
                        {o.text}
                      </div>
                    );
                  })}
                </div>
              )}

              {roundType !== "svoya" && (
                <div className="rounded-2xl border border-white/10 bg-black/20 p-4">
                  <p className="text-sm font-semibold text-white/85">Ответы игроков</p>
                  <ul className="mt-2 flex flex-col gap-1 text-sm">
                    {state.scores.map((s) => {
                      const ans = state.answers[s.participant_id];
                      const label =
                        ans === undefined
                          ? "—"
                          : roundType === "choice"
                            ? (c.options.find((o) => String(o.index) === ans)?.text ?? "—")
                            : ans;
                      return (
                        <li key={s.participant_id} className="flex items-center justify-between gap-3">
                          <span className="flex items-center gap-2 text-white/85">
                            <Avatar url={s.avatar_url} name={s.nickname} size={24} />
                            {s.nickname}
                          </span>
                          <span className="text-white/90">{label}</span>
                        </li>
                      );
                    })}
                  </ul>
                </div>
              )}

              <div className="flex flex-wrap gap-2">
                {roundType === "svoya" ? (
                  <>
                    {phase === "question_selected" && (
                      <>
                        <button onClick={() => controls.show.mutate()} className="accent-solid rounded-2xl px-5 py-3 font-semibold text-white">
                          Показать вопрос
                        </button>
                        <button onClick={() => controls.skip.mutate()} className="rounded-2xl border border-white/15 px-5 py-3 font-semibold text-white/85 hover:bg-white/5">
                          Пропустить
                        </button>
                      </>
                    )}

                    {(phase === "playing" || phase === "retry") && (
                      <>
                        {state.paused ? (
                          <button onClick={() => controls.resume.mutate()} className="accent-solid rounded-2xl px-5 py-3 font-semibold text-white">
                            Продолжить
                          </button>
                        ) : (
                          <button onClick={() => controls.stop.mutate()} className="rounded-2xl border border-white/15 px-5 py-3 font-semibold text-white/85 hover:bg-white/5">
                            Стоп
                          </button>
                        )}
                        <span className="self-center text-sm text-white/50">
                          {state.paused ? "пауза" : "ждём нажатий…"}
                        </span>
                        <button onClick={() => controls.replay.mutate()} className="rounded-2xl border border-indigo-400/40 bg-indigo-500/10 px-5 py-3 font-semibold text-indigo-100 hover:bg-indigo-500/20">
                          Повторить вопрос
                        </button>
                        <button onClick={() => controls.reveal.mutate()} className="rounded-2xl bg-amber-500 px-5 py-3 font-semibold text-white hover:bg-amber-400">
                          Показать ответ
                        </button>
                        <button onClick={() => controls.skip.mutate()} className="rounded-2xl border border-white/15 px-5 py-3 font-semibold text-white/85 hover:bg-white/5">
                          Пропустить
                        </button>
                      </>
                    )}

                    {(phase === "answer_locked" || phase === "answer_revealed") && (
                      <>
                        {buzzer ? (
                          <>
                            <button onClick={() => controls.correct.mutate()} className="rounded-2xl bg-emerald-500 px-5 py-3 font-semibold text-white hover:bg-emerald-400">
                              Правильно
                            </button>
                            <button onClick={() => controls.wrong.mutate()} className="rounded-2xl bg-red-500 px-5 py-3 font-semibold text-white hover:bg-red-400">
                              Неправильно
                            </button>
                            {!c?.revealed && (
                              <button onClick={() => controls.reveal.mutate()} className="rounded-2xl border border-white/15 px-5 py-3 font-semibold text-white/85 hover:bg-white/5">
                                Показать ответ
                              </button>
                            )}
                          </>
                        ) : (
                          <button onClick={() => controls.close.mutate()} className="rounded-2xl border border-white/15 px-5 py-3 font-semibold text-white/85 hover:bg-white/5">
                            Закрыть вопрос
                          </button>
                        )}
                      </>
                    )}

                    {phase === "completed" && (
                      <button
                        onClick={() => controls.close.mutate()}
                        className="rounded-2xl border border-white/15 px-5 py-3 font-semibold text-white/85 hover:bg-white/5"
                      >
                        Закрыть вопрос
                      </button>
                    )}
                  </>
                ) : (
                  <>
                    {phase === "playing" && (
                      <>
                        {state.paused ? (
                          <button onClick={() => controls.resume.mutate()} className="accent-solid rounded-2xl px-5 py-3 font-semibold text-white">
                            Продолжить
                          </button>
                        ) : (
                          <button onClick={() => controls.stop.mutate()} className="rounded-2xl border border-white/15 px-5 py-3 font-semibold text-white/85 hover:bg-white/5">
                            Стоп
                          </button>
                        )}
                        <button onClick={() => controls.complete.mutate()} className="rounded-2xl bg-emerald-500 px-5 py-3 font-semibold text-white hover:bg-emerald-400">
                          Завершить
                        </button>
                        <button onClick={() => controls.reveal.mutate()} className="rounded-2xl bg-amber-500 px-5 py-3 font-semibold text-white hover:bg-amber-400">
                          Показать ответ
                        </button>
                        <span className="self-center text-sm text-white/50">вопрос {state.question_index + 1} из {state.question_total}</span>
                      </>
                    )}
                    {(phase === "answer_revealed" || phase === "completed") && (
                      <button onClick={() => controls.show.mutate()} className="accent-solid rounded-2xl px-5 py-3 font-semibold text-white">
                        Следующий вопрос
                      </button>
                    )}
                  </>
                )}
              </div>

              {state.attempt_log.length > 0 && (
                <div className="text-sm text-white/60">
                  Попытки:{" "}
                  {state.attempt_log.map((a, i) => (
                    <span key={i} className={a.correct ? "text-emerald-300" : "text-red-300"}>
                      {i > 0 ? ", " : ""}
                      {a.nickname} ({formatReaction(a.reaction_ms)}{a.correct ? "" : ", неверно"})
                    </span>
                  ))}
                </div>
              )}
            </div>
          )}

          {roundType !== "svoya" && !c && (
            <div className="glass flex flex-wrap items-center justify-between gap-4 p-6">
              <p className="text-white/60">Вопросы проходятся по порядку. Нажмите, чтобы показать первый.</p>
              <button onClick={() => controls.show.mutate()} className="accent-solid rounded-2xl px-5 py-3 font-semibold text-white">
                Показать вопрос
              </button>
            </div>
          )}

          {/* Scores */}
          <div className="glass p-5">
            <h2 className="text-lg font-semibold text-white/90">Счёт</h2>
            {state.scores.length === 0 ? (
              <p className="mt-2 text-sm text-white/50">Пока нет игроков.</p>
            ) : (
              <ol className="mt-3 flex flex-col gap-2">
                {state.scores.map((s) => {
                  const editing = editScore?.id === s.participant_id;
                  return (
                    <li
                      key={s.participant_id}
                      className={`flex items-center gap-3 rounded-xl border px-4 py-2 ${
                        state.wrong_players.includes(s.participant_id)
                          ? "border-red-400/30 bg-red-500/5"
                          : "border-white/10 bg-black/20"
                      }`}
                    >
                      <Avatar url={s.avatar_url} name={s.nickname} size={32} />
                      <span className="flex-1 text-white/90">{s.nickname}</span>
                      {editing ? (
                        <form
                          onSubmit={(e) => {
                            e.preventDefault();
                            const value = Number(editScore.value);
                            if (Number.isFinite(value)) {
                              controls.setScore.mutate({
                                participantId: s.participant_id,
                                score: Math.round(value),
                              });
                            }
                            setEditScore(null);
                          }}
                          className="flex items-center gap-1"
                        >
                          <input
                            type="number"
                            autoFocus
                            value={editScore.value}
                            onChange={(e) => setEditScore({ id: s.participant_id, value: e.target.value })}
                            className="w-20 rounded-lg border border-white/15 bg-black/30 px-2 py-1 text-right text-sm text-white outline-none focus:border-indigo-400/60"
                          />
                          <button
                            type="submit"
                            className="rounded-lg border border-white/15 px-2 py-1 text-xs text-white/85 hover:bg-white/5"
                          >
                            OK
                          </button>
                          <button
                            type="button"
                            onClick={() => setEditScore(null)}
                            className="rounded-lg border border-white/15 px-2 py-1 text-xs text-white/70 hover:bg-white/5"
                            aria-label="Отмена"
                          >
                            ✕
                          </button>
                        </form>
                      ) : (
                        <>
                          <span className="font-semibold text-white/85">{s.score}</span>
                          <button
                            type="button"
                            onClick={() => setEditScore({ id: s.participant_id, value: String(s.score) })}
                            className="rounded-lg border border-white/10 px-2 py-1 text-xs text-white/60 hover:bg-white/5"
                            aria-label={`Изменить баллы: ${s.nickname}`}
                            title="Изменить баллы"
                          >
                            ✎
                          </button>
                        </>
                      )}
                    </li>
                  );
                })}
              </ol>
            )}
          </div>
        </>
      )}

      {status === "finished" && <p className="glass p-6 text-white/70">Игра завершена.</p>}
    </main>
  );
}

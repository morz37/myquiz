"use client";

import { useParams, useRouter } from "next/navigation";
import { Fragment, Suspense, useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";
import QRCode from "react-qr-code";
import { useMe } from "@/lib/auth";
import { type GameState, formatReaction, useGameSocket } from "@/lib/game";
import { Countdown } from "@/components/countdown";

const subscribeOrigin = () => () => {};

export default function ScreenPage() {
  return (
    <Suspense fallback={null}>
      <Route />
    </Suspense>
  );
}

function Route() {
  const params = useParams<{ code: string }>();
  const code = (typeof params?.code === "string" ? params.code : "").toUpperCase();
  const router = useRouter();
  const { data: user, isLoading } = useMe();
  const [state, setState] = useState<GameState | null>(null);

  const onState = useCallback((s: GameState) => setState(s), []);
  useGameSocket(user ? `/api/v1/rooms/${code}/ws` : "", onState);

  const origin = useSyncExternalStore(subscribeOrigin, () => window.location.origin, () => "");
  useEffect(() => {
    if (!isLoading && !user) router.replace("/login");
  }, [isLoading, user, router]);

  const prevResult = useRef("");
  useEffect(() => {
    const lr = state?.last_result ?? "";
    if (lr === prevResult.current) return;
    prevResult.current = lr;
    if (lr === "correct" || lr === "wrong") {
      window.dispatchEvent(new CustomEvent("myquiz:effect", { detail: lr }));
    }
  }, [state?.last_result]);

  if (isLoading || !user) return null;

  const joinUrl = origin ? `${origin}/r/${code}` : `/r/${code}`;
  const status = state?.status ?? "lobby";
  const phase = state?.phase ?? "waiting";
  const c = state?.current ?? null;
  const buzzer = state?.buzzed[0];
  const buzzerScore = buzzer ? state?.scores.find((s) => s.participant_id === buzzer.participant_id) : undefined;
  const showModal =
    Boolean(c) &&
    (phase === "playing" ||
      phase === "answer_locked" ||
      phase === "answer_revealed" ||
      phase === "retry" ||
      (phase === "completed" && Boolean(c?.revealed)));

  return (
    <div className="flex min-h-dvh flex-col p-6">
      <div className="flex items-center justify-between">
        <span className="accent-text text-xl font-semibold">{state?.quiz_title ?? "myquiz"}</span>
        <span className="text-sm text-white/40">Комната: {code}</span>
      </div>

      {status === "lobby" && (
        <div className="flex flex-1 flex-col items-center justify-center gap-6">
          <p className="text-white/60">Присоединяйтесь к игре</p>
          <p className="accent-text text-6xl font-extrabold tracking-[0.3em]">{code}</p>
          <div className="rounded-2xl bg-white p-4">
            <QRCode value={joinUrl} size={200} />
          </div>
          <p className="text-sm text-white/50">{joinUrl}</p>
          <div className="flex w-full max-w-2xl flex-wrap justify-center gap-3">
            {state?.scores.map((s) => (
              <div
                key={s.participant_id}
                className="flex items-center gap-3 rounded-2xl border border-white/10 bg-white/5 px-4 py-2"
              >
                <Avatar url={s.avatar_url} name={s.nickname} size={40} />
                <span className="text-white/90">{s.nickname}</span>
              </div>
            ))}
          </div>
          <p className="text-white/60">Игроков: {state?.scores.length ?? 0}</p>
        </div>
      )}

      {status !== "lobby" && status !== "finished" && state && (
        <div className="flex flex-1 items-center justify-center px-[10%]">
          {(() => {
            const round = state.board[state.round_index];
            if (!round) return null;
            return (
              <div
                className="grid w-full gap-3"
                style={{ gridTemplateColumns: `minmax(140px,180px) repeat(${round.values.length}, minmax(72px,1fr))` }}
              >
                <div />
                {round.values.map((v) => (
                  <div key={v} className="text-center text-xl font-bold text-white/60">
                    {v}
                  </div>
                ))}
                {round.rows.map((row) => (
                  <Fragment key={row.category_id}>
                    <div className="flex items-center rounded-2xl bg-white/5 px-4 py-4 text-lg font-semibold text-white/90">
                      {row.title}
                    </div>
                    {row.cells.map((cell, ci) => {
                      const active = cell.question_id && cell.question_id === c?.question_id && phase !== "completed";
                      return (
                        <div
                          key={ci}
                          className={`flex items-center justify-center rounded-2xl border px-3 py-5 text-2xl font-extrabold transition ${
                            active
                              ? "border-orange-400/70 bg-orange-500/20 text-orange-200"
                              : cell.answered
                                ? "border-white/5 bg-black/20 text-white/10 opacity-40"
                                : cell.has_question
                                  ? "border-white/10 bg-black/40 text-indigo-300"
                                  : "border-white/5 bg-black/20 text-white/10"
                          }`}
                        >
                          {cell.value}
                        </div>
                      );
                    })}
                  </Fragment>
                ))}
              </div>
            );
          })()}
        </div>
      )}

      {status !== "lobby" && status !== "finished" && c && c.deadline > 0 && !c.revealed && (
        <div className="mx-auto mt-4 w-full px-[10%]">
          <Countdown deadline={c.deadline} totalMs={c.time_limit_s * 1000} />
        </div>
      )}

      {status === "finished" && (
        <div className="flex flex-1 flex-col items-center justify-center gap-4">          <h1 className="accent-text text-5xl font-extrabold">Игра завершена</h1>
          <ol className="flex w-full max-w-xl flex-col gap-2">
            {state?.scores.map((s, i) => (
              <li key={s.participant_id} className="flex items-center gap-3 rounded-2xl border border-white/10 bg-black/30 px-5 py-3">
                <span className="w-6 text-white/40">{i + 1}</span>
                <Avatar url={s.avatar_url} name={s.nickname} size={44} />
                <span className="flex-1 text-lg text-white/90">{s.nickname}</span>
                <span className="text-lg font-bold text-white/90">{s.score}</span>
              </li>
            ))}
          </ol>
        </div>
      )}

      {showModal && c && (
        <div className="fixed inset-0 z-40 flex items-center justify-center bg-black/75 p-8">
          <div className="flex h-[80vh] w-full max-w-3xl flex-col overflow-hidden rounded-3xl border border-white/10 bg-[#0a0a0f]/95 p-8 text-center shadow-2xl backdrop-blur-xl">
            <p className="shrink-0 text-lg text-white/50">
              {c.category_title} · {c.value}
            </p>

            <div className="flex flex-1 flex-col items-center justify-center gap-6 overflow-auto">
              {buzzer ? (
                <div className="flex flex-col items-center gap-4">
                  <Avatar url={buzzerScore?.avatar_url ?? null} name={buzzer.nickname} size={160} />
                  <p className="text-4xl font-extrabold text-white/95">{buzzer.nickname}</p>
                  <p className="text-xl font-semibold text-orange-300">
                    Реакция: {formatReaction(buzzer.reaction_ms)}
                  </p>
                </div>
              ) : c.question_hidden ? (
                <p className="accent-text text-5xl font-extrabold">{c.category_title}</p>
              ) : (
                <>
                  <p className="text-4xl font-bold text-white/95">{c.question_text}</p>
                  {c.question_media_url && (
                    <img src={c.question_media_url} alt="" className="max-h-[45vh] rounded-3xl object-contain" />
                  )}
                </>
              )}
            </div>

            {c.revealed && (
              <div className="mt-4 shrink-0 rounded-3xl border border-emerald-400/40 bg-emerald-500/10 px-8 py-5">
                <p className="text-sm text-emerald-200/80">Ответ</p>
                <p className="text-3xl font-bold text-emerald-100">{c.answer_text}</p>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

function Avatar({ url, name, size = 40 }: { url: string | null; name: string; size?: number }) {
  const style = { width: size, height: size };
  if (url) return <img src={url} alt="" className="rounded-full object-cover" style={style} />;
  return (
    <span
      className="flex items-center justify-center rounded-full bg-white/10 font-semibold text-white/80"
      style={{ ...style, fontSize: size / 2.5 }}
    >
      {name.slice(0, 1).toUpperCase()}
    </span>
  );
}

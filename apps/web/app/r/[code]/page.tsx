"use client";

import Link from "next/link";
import { usePathSegment } from "@/lib/route";
import { Suspense, useCallback, useState } from "react";
import { ApiRequestError } from "@/lib/api";
import { type CurrentQuestion, type GameState, formatReaction, useGameSocket } from "@/lib/game";
import { Countdown } from "@/components/countdown";
import { ThemeToggle } from "@/components/theme-toggle";
import { EmojiPicker } from "@/components/emoji-picker";
import { useJoin, useParticipantMe, useRoomInfo, useUpdateEmojis, useUploadAvatar } from "@/lib/rooms";
import { CameraCapture } from "./camera";

export default function JoinPage() {
  return (
    <Suspense fallback={<Center>Загрузка…</Center>}>
      <Route />
    </Suspense>
  );
}

function Center({ children }: { children: React.ReactNode }) {
  return (
    <main className="flex flex-1 items-center justify-center p-6 text-white/60">{children}</main>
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

function Route() {
  const code = usePathSegment(1).toUpperCase();

  const info = useRoomInfo(code);
  const me = useParticipantMe(code);
  const join = useJoin(code);
  const uploadAvatar = useUploadAvatar(code);
  const updateEmojis = useUpdateEmojis(code);

  const [nickname, setNickname] = useState("");
  const [photo, setPhoto] = useState<Blob | null>(null);
  const [preview, setPreview] = useState<string | null>(null);
  const [cameraOpen, setCameraOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [showEmoji, setShowEmoji] = useState(false);
  const [draft, setDraft] = useState<string[]>([]);

  const [state, setState] = useState<GameState | null>(null);
  const inGame = Boolean(me.data);
  const onState = useCallback((s: GameState) => setState(s), []);
  const { send } = useGameSocket(inGame ? `/api/v1/r/${code}/ws` : "", onState);

  if (info.isLoading || me.isLoading) return <Center>Загрузка…</Center>;

  if (info.error || !info.data) {
    return (
      <Center>
        <span>
          Комната не найдена.{" "}
          <Link href="/" className="text-indigo-300 hover:underline">
            На главную
          </Link>
        </span>
      </Center>
    );
  }

  const roomInfo = info.data;
  const status = state?.status ?? roomInfo.status;

  // --- Join ---
  if (!inGame) {
    if (status !== "lobby") {
      return (
        <Center>
          <div className="glass w-full max-w-md p-8 text-center">
            <h1 className="text-2xl font-bold text-white/90">Игра уже началась</h1>
            <p className="mt-2 text-sm text-white/60">Присоединиться можно только в лобби.</p>
          </div>
        </Center>
      );
    }
    const joinError = join.error instanceof ApiRequestError ? join.error.message : null;

    return (
      <main className="flex flex-1 items-center justify-center p-6">
        <div className="fixed right-4 top-4 z-40">
          <ThemeToggle />
        </div>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            join.mutate(
              { nickname, emojis: draft },
              {
                onSuccess: () => {
                  if (photo) uploadAvatar.mutate(photo);
                },
              },
            );
          }}
          className="glass flex w-full max-w-md flex-col items-center p-8 text-center"
        >
          <p className="text-sm text-white/50">{roomInfo.quiz_title}</p>
          <h1 className="accent-text mt-1 text-3xl font-bold">Присоединиться</h1>

          <button
            type="button"
            onClick={() => setCameraOpen(true)}
            className="mt-6 flex h-28 w-28 items-center justify-center overflow-hidden rounded-full border-2 border-dashed border-white/20 text-sm text-white/60 transition hover:border-indigo-400/60"
          >
            {preview ? <img src={preview} alt="" className="h-full w-full object-cover" /> : "Селфи"}
          </button>

          <label className="mt-5 w-full text-left text-sm text-white/70">
            Ваш ник
            <input
              required
              maxLength={24}
              value={nickname}
              onChange={(e) => setNickname(e.target.value)}
              placeholder="Например, Жупел"
              className="mt-1 w-full rounded-xl border border-white/10 bg-black/30 px-4 py-3 text-center text-white outline-none focus:border-indigo-400/60"
            />
          </label>

          {/* Optional: choose the emoji background for the answer card */}
          <div className="mt-4 w-full text-left">
            <button
              type="button"
              onClick={() => setShowEmoji((v) => !v)}
              className="flex w-full items-center justify-between rounded-xl border border-white/10 bg-black/20 px-4 py-3 text-sm text-white/80 transition hover:bg-white/5"
            >
              <span>
                🎨 Фон при ответе{" "}
                <span className="text-white/45">
                  {draft.length > 0 ? `· ${draft.length}` : "необязательно"}
                </span>
              </span>
              <span className="text-white/50">{showEmoji ? "▲" : "▼"}</span>
            </button>
            {showEmoji && (
              <div className="mt-3 rounded-2xl border border-white/10 bg-black/20 p-3">
                <EmojiPicker value={draft} onChange={setDraft} max={3} />
              </div>
            )}
          </div>

          {joinError && <p className="mt-3 text-sm text-red-400">{joinError}</p>}

          <button
            type="submit"
            disabled={join.isPending || uploadAvatar.isPending}
            className="accent-solid mt-6 w-full rounded-2xl px-5 py-3 font-semibold text-white transition disabled:opacity-60"
          >
            {join.isPending || uploadAvatar.isPending ? "Входим…" : "Играть"}
          </button>

          {cameraOpen && (
            <CameraCapture
              onCancel={() => setCameraOpen(false)}
              onDone={(blob) => {
                setPhoto(blob);
                setPreview(URL.createObjectURL(blob));
                setCameraOpen(false);
              }}
            />
          )}
        </form>
      </main>
    );
  }

  // --- In game ---
  const participant = me.data!.participant;
  const myId = participant.id;
  const myScore = state?.scores.find((s) => s.participant_id === myId)?.score ?? participant.score;
  const showScores = state?.show_scores ?? true;
  const c = state?.current ?? null;
  const roundType = state?.round_type ?? "svoya";
  const myBuzz = state?.buzzed.find((b) => b.participant_id === myId);
  const otherBuzz = state?.buzzed[0];
  const lateBuzz = state?.late_buzz ?? null;
  const myLateBuzz = Boolean(lateBuzz && lateBuzz.participant_id === myId);
  const latePending = Boolean(lateBuzz) && !myLateBuzz;
  const isWrong = state?.wrong_players.includes(myId) ?? false;
  const isLateDenied = state?.late_denied.includes(myId) ?? false;
  const phase = state?.phase ?? "waiting";
  // After the question timer runs out the buzz stays available: the press is
  // sent to the host, who decides whether to accept the late answer.
  const canBuzz =
    !myBuzz &&
    !isWrong &&
    !myLateBuzz &&
    !isLateDenied &&
    !latePending &&
    (Boolean(state?.buzz_open) || (phase === "playing" && Boolean(c) && !c?.revealed));

  let buttonLabel = "Ждите";
  let buttonClass = "bg-white/10 text-white/50";
  if (isWrong) {
    buttonLabel = "Неверно";
    buttonClass = "bg-red-500/25 text-red-200";
  } else if (myBuzz) {
    buttonLabel = formatReaction(myBuzz.reaction_ms);
    buttonClass = "bg-orange-500 text-white";
  } else if (myLateBuzz) {
    buttonLabel = "Отправлено ведущему";
    buttonClass = "bg-orange-500/30 text-orange-100";
  } else if (isLateDenied) {
    buttonLabel = "Ведущий не принял";
    buttonClass = "bg-white/10 text-white/50";
  } else if (latePending) {
    buttonLabel = "Ведущий решает…";
    buttonClass = "bg-white/10 text-white/60";
  } else if (canBuzz) {
    buttonLabel = "Ответить!";
    buttonClass = "bg-orange-500 text-white hover:bg-orange-400";
  } else if (phase === "answer_locked" && otherBuzz) {
    buttonLabel = "Отвечает другой";
  } else if (phase === "question_selected" || phase === "waiting") {
    buttonLabel = "Ждите вопрос";
  } else if (phase === "completed" || phase === "answer_revealed") {
    buttonLabel = "Вопрос закрыт";
  }

  return (
    <main className="flex min-h-dvh flex-col p-6">
      {/* Theme toggle + card background settings above the question */}
      <div className="flex items-center justify-center gap-3 pt-1">
        <ThemeToggle />
        <button
          type="button"
          onClick={() => {
            setDraft(participant.emoji_bg ?? []);
            setSettingsOpen(true);
          }}
          className="rounded-xl border border-white/15 px-3 py-1.5 text-sm text-white/85 transition hover:bg-white/5"
        >
          🎨 Фон{(participant.emoji_bg?.length ?? 0) > 0 ? ` · ${participant.emoji_bg.length}` : ""}
        </button>
      </div>
      {/* Top: question */}
      <div className="pt-4 text-center">
        {!c ? (
          <p className="text-white/50">Ведущий выбирает вопрос…</p>
        ) : (
          <>
            <p className="text-sm text-white/40">
              {c.category_title} · {c.value}
            </p>
            {c.question_hidden ? (
              <p className="accent-text mt-2 text-2xl font-bold">{c.category_title}</p>
            ) : (
              <>
                {c.question_text ? (
                  <p className="mt-2 text-2xl font-semibold text-white/95">{c.question_text}</p>
                ) : (
                  <p className="mt-2 text-sm text-white/40">Смотрите на общий экран</p>
                )}
              </>
            )}
          </>
        )}
      </div>

      {/* Middle: answer control */}
      <div className="flex flex-1 items-center justify-center px-[5%] py-4">
        {roundType === "svoya" ? (
          <button
            type="button"
            disabled={!canBuzz}
            onClick={() => send({ type: "buzz" })}
            className={`flex h-56 w-56 select-none flex-col items-center justify-center rounded-full text-xl font-extrabold uppercase tracking-wide transition active:scale-95 disabled:cursor-default ${buttonClass}`}
            style={canBuzz || myBuzz ? { boxShadow: "0 0 50px rgba(249,115,22,0.55)" } : undefined}
          >
            {buttonLabel}
            {myBuzz && <span className="mt-1 text-xs font-semibold opacity-80">ваш ход</span>}
          </button>
        ) : c ? (
          <AnswerPanel key={c.question_id} c={c} state={state!} send={send} />
        ) : (
          <p className="text-white/50">Ведущий выбирает вопрос…</p>
        )}
      </div>

      {myBuzz && c && c.answer_deadline > 0 && (
        <div className="mx-auto w-full max-w-sm pb-2">
          <p className="mb-1 text-center text-sm font-semibold text-orange-300">Время на ответ</p>
          <Countdown deadline={c.answer_deadline} totalMs={c.answer_time_limit_s * 1000} />
        </div>
      )}

      {c && c.deadline > 0 && !c.revealed && (
        <div className="mx-auto w-full max-w-sm pb-2">
          <Countdown deadline={c.deadline} totalMs={c.time_limit_s * 1000} />
        </div>
      )}

      {/* Bottom: player info (single row, full width) */}
      <div className="flex w-full flex-col gap-3 px-[10%] pb-[10%]">
        <div className="flex w-full items-center gap-4">
          <Avatar url={participant.avatar_url} name={participant.nickname} size={56} />
          <span className="flex-1 truncate text-lg font-semibold text-white/95">{participant.nickname}</span>
          <span className="text-2xl font-bold text-white/95">
            {myScore} <span className="text-sm font-normal text-white/50">баллов</span>
          </span>
        </div>
        {showScores && state && state.scores.length > 0 && (
          <ol className="flex w-full flex-col gap-1">
            {state.scores.map((s, i) => (
              <li
                key={s.participant_id}
                className={`flex items-center gap-2 rounded-lg px-3 py-1 text-sm ${
                  s.participant_id === myId ? "bg-indigo-500/15 text-white" : "text-white/70"
                }`}
              >
                <span className="w-4 text-white/40">{i + 1}</span>
                <Avatar url={s.avatar_url} name={s.nickname} size={22} />
                <span className="flex-1 truncate">{s.nickname}</span>
                <span>{s.score}</span>
              </li>
            ))}
          </ol>
        )}
      </div>

      {settingsOpen && (
        <div className="scrim fixed inset-0 z-50 flex items-center justify-center p-4">
          <div className="panel flex max-h-[90vh] w-full max-w-md flex-col gap-5 overflow-y-auto rounded-3xl border border-white/10 p-5">
            <div className="flex items-center justify-between">
              <h2 className="text-lg font-semibold text-white/95">Фон карточки результата</h2>
              <button
                type="button"
                onClick={() => setSettingsOpen(false)}
                aria-label="Закрыть"
                className="rounded-lg border border-white/15 px-2 py-1 text-xs text-white/70 transition hover:bg-white/5"
              >
                ✕
              </button>
            </div>
            <EmojiPicker value={draft} onChange={setDraft} max={3} />
            {updateEmojis.isError && (
              <p className="text-sm text-red-400">Не удалось сохранить. Попробуйте ещё раз.</p>
            )}
            <div className="flex gap-3">
              <button
                type="button"
                onClick={() => setSettingsOpen(false)}
                className="flex-1 rounded-2xl border border-white/15 px-4 py-3 font-semibold text-white/85 transition hover:bg-white/5"
              >
                Отмена
              </button>
              <button
                type="button"
                onClick={() =>
                  updateEmojis.mutate(draft, { onSuccess: () => setSettingsOpen(false) })
                }
                disabled={updateEmojis.isPending}
                className="accent-solid flex-1 rounded-2xl px-4 py-3 font-semibold text-white transition disabled:opacity-60"
              >
                {updateEmojis.isPending ? "Сохраняем…" : "Сохранить"}
              </button>
            </div>
          </div>
        </div>
      )}
    </main>
  );
}

function AnswerPanel({
  c,
  state,
  send,
}: {
  c: CurrentQuestion;
  state: GameState;
  send: (payload: unknown) => void;
}) {
  const [choice, setChoice] = useState<number | null>(null);
  const [text, setText] = useState("");
  const [submitted, setSubmitted] = useState(false);

  if (c.type === "choice") {
    return (
      <div className="flex w-full max-w-md flex-col gap-3">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {c.options.map((o) => {
            const chosen = choice === o.index;
            const correct = c.revealed && state.correct_options.includes(o.index);
            let cls = "border-white/15 bg-black/30 text-white/90";
            if (c.revealed) {
              if (correct) cls = "border-emerald-400/60 bg-emerald-500/20 text-emerald-100";
              else if (chosen) cls = "border-red-400/60 bg-red-500/20 text-red-100";
              else cls = "border-white/10 bg-black/20 text-white/40";
            } else if (chosen) {
              cls = "border-indigo-400/70 bg-indigo-500/20 text-white";
            }
            return (
              <button
                key={o.index}
                type="button"
                disabled={c.revealed}
                onClick={() => setChoice(o.index)}
                className={`rounded-2xl border px-5 py-6 text-lg font-semibold transition ${cls}`}
              >
                {o.text}
              </button>
            );
          })}
        </div>
        <button
          type="button"
          disabled={choice === null || c.revealed}
          onClick={() => {
            if (choice !== null) {
              setSubmitted(true);
              send({ type: "answer", option: String(choice) });
            }
          }}
          className="accent-solid rounded-2xl px-5 py-4 text-lg font-semibold text-white disabled:opacity-60"
        >
          {submitted ? "Обновить ответ" : "Отправить ответ"}
        </button>
        {submitted && <p className="text-center text-xs text-emerald-400/80">Ответ отправлен — можно изменить</p>}
      </div>
    );
  }

  if (c.revealed) {
    const ok = text.trim().toLowerCase() === c.answer_text.trim().toLowerCase();
    return (
      <div className="w-full max-w-md text-center">
        <p className={`text-xl font-semibold ${ok ? "text-emerald-400" : "text-red-400"}`}>
          {ok ? "Верно!" : "Неверно"}
        </p>
        <p className="mt-2 text-sm text-white/60">Ваш ответ: {text || "—"}</p>
        <p className="mt-2 text-xs text-white/40">Правильный ответ показан на общем экране</p>
      </div>
    );
  }

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (text.trim()) {
          setSubmitted(true);
          send({ type: "answer", text: text.trim() });
        }
      }}
      className="flex w-full max-w-md flex-col gap-3"
    >
      <input
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder="Ваш ответ"
        className="w-full rounded-2xl border border-white/15 bg-black/30 px-5 py-4 text-center text-xl text-white outline-none focus:border-indigo-400/60"
      />
      <button
        type="submit"
        disabled={!text.trim()}
        className="accent-solid rounded-2xl px-5 py-4 text-lg font-semibold text-white disabled:opacity-60"
      >
        {submitted ? "Обновить ответ" : "Ответить"}
      </button>
      {submitted && <p className="text-center text-xs text-emerald-400/80">Ответ отправлен — можно изменить</p>}
    </form>
  );
}

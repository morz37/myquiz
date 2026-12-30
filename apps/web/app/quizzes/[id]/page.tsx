"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { usePathSegment } from "@/lib/route";
import { Suspense, createContext, useCallback, useContext, useEffect, useId, useRef, useState } from "react";
import { useMe } from "@/lib/auth";
import { useCreateRoom } from "@/lib/rooms";
import { Select } from "@/components/select";
import { useConfirm } from "@/components/confirm-dialog";
import {
  type AnswerOption,
  type Category,
  type Question,
  type QuizDetail,
  type Round,
  type RoundInput,
  useCreateCategory,
  useCreateQuestion,
  useCreateRound,
  useDeleteCategory,
  useDeleteQuestion,
  useDeleteQuiz,
  useDeleteRound,
  useQuiz,
  useReorderCategories,
  useReorderRounds,
  useUpdateCategory,
  useUpdateQuestion,
  useUpdateQuiz,
  useUpdateRound,
} from "@/lib/quizzes";
import {
  MEDIA_LIMITS,
  MEDIA_LIMIT_LABEL,
  type MediaKind,
  mediaKindFromUrl,
  mediaKindOf,
  useUploadMedia,
  validateMediaFile,
} from "@/lib/uploads";
import { MediaView } from "@/components/media";
import { AudioEditorModal, type AudioFragment, type AudioTarget } from "./audio-editor";
import { ImageCropModal } from "./image-crop";
import { VideoEditorModal } from "./video-editor";

const inputClass =
  "w-full rounded-xl border border-white/10 bg-black/30 px-4 py-3 text-white outline-none focus:border-indigo-400/60";
const smallInput =
  "rounded-xl border border-white/10 bg-black/30 px-3 py-2 text-white outline-none focus:border-indigo-400/60";
const btn =
  "rounded-xl border border-white/15 px-3 py-2 text-sm text-white/85 transition hover:bg-white/5 disabled:opacity-60";
const btnDanger =
  "rounded-xl border border-red-400/30 px-2 py-1 text-sm text-red-300 transition hover:bg-red-500/10";
const chip = "rounded-full border border-white/10 bg-black/20 px-2 py-0.5 text-xs text-white/55";

const roundTypes = [
  { value: "svoya", label: "Своя игра" },
  { value: "choice", label: "Вопросы с вариантами ответов" },
  { value: "text", label: "Напиши правильный ответ" },
];

export default function QuizPage() {
  return (
    <Suspense fallback={<Center>Загрузка…</Center>}>
      <Route />
    </Suspense>
  );
}

function Center({ children }: { children: React.ReactNode }) {
  return (
    <main className="flex flex-1 items-center justify-center p-6">
      <p className="text-white/60">{children}</p>
    </main>
  );
}

function Route() {
  const id = usePathSegment(1);
  const router = useRouter();
  const { data: user, isLoading } = useMe();
  const quiz = useQuiz(id);

  useEffect(() => {
    if (!isLoading && !user) router.replace("/login");
  }, [isLoading, user, router]);

  if (isLoading || quiz.isLoading) return <Center>Загрузка…</Center>;
  if (!user) return null;
  if (quiz.error || !quiz.data)
    return (
      <main className="mx-auto w-full max-w-4xl flex-1 p-6">
        <Link href="/dashboard" className="accent-text text-sm hover:underline">
          ← К списку квизов
        </Link>
        <p className="glass mt-4 p-6 text-white/70">Квиз не найден.</p>
      </main>
    );
  return <Editor detail={quiz.data} />;
}

type QuizSettingsPatch = {
  title?: string;
  description?: string;
  default_time_limit_s?: number;
  answer_time_limit_s?: number;
  show_scores?: boolean;
  correct_sound_media_id?: string | null;
  wrong_sound_media_id?: string | null;
};

/** Which answer-button sound a slot edits. */
type SoundTarget = "correct" | "wrong";

function TabButton({
  active,
  onClick,
  children,
}: {
  active: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`rounded-xl px-4 py-2 text-sm transition ${
        active ? "bg-white/10 text-white" : "text-white/60 hover:bg-white/5"
      }`}
    >
      {children}
    </button>
  );
}

type QDraft = {
  id: string | null;
  categoryId: string;
  columnIndex: number;
  question_text: string;
  answer_text: string;
  questionMedia: MediaSlot;
  answerMedia: MediaSlot;
  options: AnswerOption[];
};

type MediaSlot = {
  /** Id of the media already stored on the server. */
  id: string | null;
  /** URL of the media already stored on the server (for preview). */
  url: string | null;
  /** Newly picked media, uploaded only when the question is saved. */
  blob: Blob | null;
  name: string;
  /** Object URL preview for a freshly picked blob. */
  preview: string | null;
  /** Known media type, so blob: previews render with the right player. */
  kind: MediaKind | null;
};

const emptyMediaSlot = (): MediaSlot => ({ id: null, url: null, blob: null, name: "", preview: null, kind: null });

const mediaSlotFromQuestion = (id: string | null, url: string | null): MediaSlot => ({
  id,
  url,
  blob: null,
  name: "",
  preview: null,
  kind: url ? mediaKindFromUrl(url) : null,
});

function mediaPreviewUrl(slot: MediaSlot): string | null {
  return slot.preview ?? slot.url;
}

/** Reports whether a question draft has unsaved changes, keyed per panel. */
type DirtyReporter = (id: string, dirty: boolean) => void;
const DirtyContext = createContext<DirtyReporter>(() => {});

/** Structural comparison of two drafts (used to detect unsaved changes). */
function sameDraft(a: QDraft | null, b: QDraft | null): boolean {
  return JSON.stringify(a) === JSON.stringify(b);
}

/** Label for a question without text but with an attached media file. */
function questionLabel(questionText: string, mediaUrl: string | null): string {
  if (questionText.trim()) return questionText;
  const kind = mediaKindFromUrl(mediaUrl);
  if (!mediaUrl) return "пусто";
  if (kind === "audio") return "♪ музыка";
  if (kind === "video") return "▣ видео";
  return "◻ фото";
}

async function resolveMediaSlot(
  upload: ReturnType<typeof useUploadMedia>,
  slot: MediaSlot,
): Promise<string | null> {
  if (!slot.blob) return slot.id;
  const uploaded = await upload.mutateAsync({ blob: slot.blob, name: slot.name || "media" });
  return uploaded.id;
}

function toRoundInput(r: Round): RoundInput {
  return {
    type: r.type,
    title: r.title,
    host_comment: r.host_comment,
    negative_on_wrong: r.negative_on_wrong,
    answer_mode: r.answer_mode,
    first_value: r.first_value,
    value_step: r.value_step,
    column_count: r.column_count,
    timer_enabled: r.timer_enabled,
    question_display: r.question_display,
    host_picks_responder: r.host_picks_responder,
  };
}

function Editor({ detail }: { detail: QuizDetail }) {
  const router = useRouter();
  const updateQuiz = useUpdateQuiz(detail.id);
  const deleteQuiz = useDeleteQuiz();
  const createRound = useCreateRound(detail.id);
  const reorderRounds = useReorderRounds(detail.id);
  const createRoom = useCreateRoom();
  const confirmAction = useConfirm();

  const [dirtyIds, setDirtyIds] = useState<Set<string>>(() => new Set());
  const reportDirty = useCallback<DirtyReporter>((dirtyId, dirty) => {
    setDirtyIds((prev) => {
      if (prev.has(dirtyId) === dirty) return prev;
      const next = new Set(prev);
      if (dirty) next.add(dirtyId);
      else next.delete(dirtyId);
      return next;
    });
  }, []);
  const dirty = dirtyIds.size > 0;

  const [tab, setTab] = useState<"settings" | "rounds">("rounds");
  const [title, setTitle] = useState(detail.title);
  const [description, setDescription] = useState(detail.description);
  const [timeLimit, setTimeLimit] = useState(detail.default_time_limit_s);
  const [answerTime, setAnswerTime] = useState(detail.answer_time_limit_s);
  const [showScores, setShowScores] = useState(detail.show_scores);
  const [menuOpen, setMenuOpen] = useState(false);
  const [saved, setSaved] = useState(false);
  const savedTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const upload = useUploadMedia();
  const [correctSound, setCorrectSound] = useState<MediaSlot>(() =>
    mediaSlotFromQuestion(detail.correct_sound_media_id, detail.correct_sound_url),
  );
  const [wrongSound, setWrongSound] = useState<MediaSlot>(() =>
    mediaSlotFromQuestion(detail.wrong_sound_media_id, detail.wrong_sound_url),
  );
  const [soundAudioFile, setSoundAudioFile] = useState<File | null>(null);
  const [soundError, setSoundError] = useState<string | null>(null);
  const soundInputBase = useId();
  const correctInputId = `${soundInputBase}-correct`;
  const wrongInputId = `${soundInputBase}-wrong`;
  const soundTargetRef = useRef<SoundTarget>("correct");

  const saving = updateQuiz.isPending;

  function persist(patch: QuizSettingsPatch = {}) {
    updateQuiz.mutate(
      {
        title: patch.title ?? title,
        description: patch.description ?? description,
        default_time_limit_s: patch.default_time_limit_s ?? timeLimit,
        answer_time_limit_s: patch.answer_time_limit_s ?? answerTime,
        default_points: detail.default_points,
        show_scores: patch.show_scores ?? showScores,
        correct_sound_media_id:
          patch.correct_sound_media_id !== undefined ? patch.correct_sound_media_id : correctSound.id,
        wrong_sound_media_id:
          patch.wrong_sound_media_id !== undefined ? patch.wrong_sound_media_id : wrongSound.id,
      },
      {
        onSuccess: () => {
          setSaved(true);
          if (savedTimer.current) clearTimeout(savedTimer.current);
          savedTimer.current = setTimeout(() => setSaved(false), 2500);
        },
      },
    );
  }

  useEffect(() => {
    return () => {
      if (savedTimer.current) clearTimeout(savedTimer.current);
    };
  }, []);

  function handleSoundFile(file: File, target: SoundTarget) {
    soundTargetRef.current = target;
    const invalid = validateMediaFile(file);
    if (invalid) {
      setSoundError(invalid);
      return;
    }
    if (mediaKindOf(file) !== "audio") {
      setSoundError("Звук кнопки должен быть аудиофайлом (MP3, M4A, WAV и другие).");
      return;
    }
    setSoundError(null);
    setSoundAudioFile(file);
  }

  function onSoundFileFor(e: React.ChangeEvent<HTMLInputElement>, target: SoundTarget) {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (file) handleSoundFile(file, target);
  }

  async function applySoundFragment(fragment: AudioFragment) {
    const target = soundTargetRef.current;
    setSoundError(null);
    try {
      const uploaded = await upload.mutateAsync({ blob: fragment.blob, name: fragment.name });
      const slot: MediaSlot = {
        id: uploaded.id,
        url: uploaded.url,
        blob: null,
        name: fragment.name,
        preview: null,
        kind: "audio",
      };
      if (target === "wrong") {
        setWrongSound(slot);
        persist({ wrong_sound_media_id: uploaded.id });
      } else {
        setCorrectSound(slot);
        persist({ correct_sound_media_id: uploaded.id });
      }
    } catch (err) {
      setSoundError(err instanceof Error ? err.message : "Не удалось загрузить звук");
    } finally {
      setSoundAudioFile(null);
    }
  }

  function clearSound(target: SoundTarget) {
    if (target === "wrong") {
      setWrongSound(emptyMediaSlot());
      persist({ wrong_sound_media_id: null });
    } else {
      setCorrectSound(emptyMediaSlot());
      persist({ correct_sound_media_id: null });
    }
  }

  useEffect(() => {
    if (!dirty) return;
    const handler = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", handler);
    return () => window.removeEventListener("beforeunload", handler);
  }, [dirty]);

  async function guardNavigation(action: () => void) {
    if (!dirty) {
      action();
      return;
    }
    const ok = await confirmAction({
      title: "Покинуть страницу?",
      description: "Есть несохранённые изменения. Если уйти сейчас, они будут потеряны.",
      confirmLabel: "Уйти без сохранения",
      cancelLabel: "Остаться",
      singleStep: true,
    });
    if (ok) action();
  }

  function startPreview() {
    void guardNavigation(() => {
      createRoom.mutate(detail.id, {
        onSuccess: (res) => router.push(`/rooms/${res.room.code}`),
      });
    });
  }

  function moveRound(index: number, dir: -1 | 1) {
    const ids = detail.rounds.map((r) => r.id);
    const t = index + dir;
    if (t < 0 || t >= ids.length) return;
    [ids[index], ids[t]] = [ids[t], ids[index]];
    reorderRounds.mutate(ids);
  }

  return (
    <DirtyContext.Provider value={reportDirty}>
    <main className="mx-auto flex w-full max-w-7xl flex-1 flex-col gap-4 p-4 sm:p-6">
      {/* Sticky toolbar */}
      <div className="glass sticky top-2 z-20 flex flex-wrap items-center gap-2 px-3 py-2.5 sm:gap-3">
        <button
          type="button"
          onClick={() => void guardNavigation(() => router.push("/dashboard"))}
          aria-label="К списку квизов"
          className="rounded-xl border border-white/15 px-3 py-2 text-sm text-white/85 transition hover:bg-white/5"
        >
          ←
        </button>
        <input
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          onBlur={() => persist({ title })}
          placeholder="Название квиза"
          className="min-w-40 flex-1 rounded-xl border border-transparent bg-transparent px-2 py-1.5 text-lg font-semibold outline-none hover:border-white/10 focus:border-indigo-400/60"
        />
        {saving || saved ? (
          <span className="flex items-center gap-2 text-xs text-emerald-300">
            <span className="h-2 w-2 rounded-full bg-emerald-400" />
            {saving ? "Сохранение…" : "Сохранено"}
          </span>
        ) : null}
        <button
          type="button"
          onClick={startPreview}
          disabled={createRoom.isPending || detail.question_count === 0}
          title={detail.question_count === 0 ? "Добавьте хотя бы один вопрос" : undefined}
          className={btn}
        >
          ▶ Проверить
        </button>
        <button
          type="button"
          onClick={() => persist()}
          disabled={saving}
          className="accent-solid rounded-xl px-4 py-2 text-sm font-semibold text-white transition disabled:opacity-60"
        >
          {saving ? "Сохранение…" : "Сохранить"}
        </button>
        <div className="relative">
          <button
            type="button"
            onClick={() => setMenuOpen((v) => !v)}
            aria-label="Ещё"
            className={btn}
          >
            ⋯
          </button>
          {menuOpen && (
            <div className="glass absolute right-0 top-12 z-30 flex w-48 flex-col gap-1 p-2">
              <button
                type="button"
                onClick={async () => {
                  const ok = await confirmAction({
                    title: "Удалить квиз?",
                    description: `«${detail.title}» будет удалён безвозвратно.`,
                    confirmLabel: "Удалить квиз",
                  });
                  if (ok) {
                    deleteQuiz.mutate(detail.id, { onSuccess: () => router.push("/dashboard") });
                  }
                }}
                className="rounded-lg px-3 py-2 text-left text-sm text-red-300 hover:bg-red-500/10"
              >
                Удалить квиз
              </button>
            </div>
          )}
        </div>
      </div>

      {/* Tabs */}
      <div className="flex w-fit gap-1 rounded-2xl border border-white/10 bg-black/25 p-1">
        <TabButton active={tab === "settings"} onClick={() => setTab("settings")}>
          Общие настройки
        </TabButton>
        <TabButton active={tab === "rounds"} onClick={() => setTab("rounds")}>
          Раунды · {detail.rounds.length}
        </TabButton>
      </div>

      {tab === "settings" ? (
        <section className="glass flex flex-col gap-4 p-5 sm:p-6">
          <h1 className="accent-text text-2xl font-bold">Общие настройки квиза</h1>
          <label className="block text-sm text-white/70">
            Название
            <input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              onBlur={() => persist({ title })}
              className={`mt-1 ${inputClass}`}
            />
          </label>
          <label className="block text-sm text-white/70">
            Описание
            <textarea
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              onBlur={() => persist({ description })}
              rows={2}
              className={`mt-1 ${inputClass}`}
            />
          </label>
          <div className="flex flex-wrap items-center gap-6">
            <div className="flex items-center gap-3">
              <span className="whitespace-nowrap text-sm text-white/70">
                Время на вопрос по умолчанию (с)
              </span>
              <input
                type="number"
                min={5}
                max={600}
                value={timeLimit}
                onChange={(e) => setTimeLimit(Number(e.target.value))}
                onBlur={() => persist({ default_time_limit_s: timeLimit })}
                className={`w-24 ${smallInput}`}
              />
            </div>
            <div className="flex items-center gap-3">
              <span className="whitespace-nowrap text-sm text-white/70">Время на ответ (с)</span>
              <input
                type="number"
                min={0}
                max={600}
                value={answerTime}
                onChange={(e) => setAnswerTime(Number(e.target.value))}
                onBlur={() => persist({ answer_time_limit_s: answerTime })}
                className={`w-24 ${smallInput}`}
              />
              <span className="text-xs text-white/40">0 — без ограничения</span>
            </div>
            <span className="hidden h-8 w-px bg-white/10 sm:block" />
            <label className="flex items-center gap-2 text-sm text-white/80">
              <input
                type="checkbox"
                checked={showScores}
                onChange={(e) => {
                  setShowScores(e.target.checked);
                  persist({ show_scores: e.target.checked });
                }}
              />
              Показывать общий рейтинг игрокам во время игры
            </label>
          </div>

          <div className="border-t border-white/10 pt-4">
            <p className="text-sm font-semibold text-white/85">
              Звуки кнопок «Правильно» и «Неправильно»
            </p>
            <p className="mt-1 text-xs text-white/45">
              Короткие звуки до 3 секунд, которые прозвучат на общем экране, когда ведущий отметит ответ.
            </p>
            <div className="mt-3 grid gap-4 sm:grid-cols-2">
              <div>
                <p className="text-sm text-white/80">Правильно</p>
                <MediaZone
                  slot={correctSound}
                  emptyHint="Добавьте звук для правильного ответа (до 3 с)"
                  inputId={correctInputId}
                  onDropFile={(file) => handleSoundFile(file, "correct")}
                  onClear={() => clearSound("correct")}
                />
              </div>
              <div>
                <p className="text-sm text-white/80">Неправильно</p>
                <MediaZone
                  slot={wrongSound}
                  emptyHint="Добавьте звук для неправильного ответа (до 3 с)"
                  inputId={wrongInputId}
                  onDropFile={(file) => handleSoundFile(file, "wrong")}
                  onClear={() => clearSound("wrong")}
                />
              </div>
            </div>
            {soundError && <p className="mt-2 text-sm text-red-400">{soundError}</p>}
          </div>

          <input
            id={correctInputId}
            type="file"
            accept="audio/*"
            className="sr-only"
            onChange={(e) => onSoundFileFor(e, "correct")}
          />
          <input
            id={wrongInputId}
            type="file"
            accept="audio/*"
            className="sr-only"
            onChange={(e) => onSoundFileFor(e, "wrong")}
          />
          {soundAudioFile && (
            <AudioEditorModal
              file={soundAudioFile}
              allowAnswer={false}
              maxDuration={3}
              title="Звук кнопки"
              applyLabel="Сохранить звук"
              onApply={(_target, fragment) => void applySoundFragment(fragment)}
              onClose={() => setSoundAudioFile(null)}
            />
          )}
        </section>
      ) : (
        <section className="flex flex-col gap-4">
          {detail.rounds.map((round, i) => (
            <RoundCard
              key={round.id}
              quizId={detail.id}
              round={round}
              index={i}
              count={detail.rounds.length}
              onMoveUp={() => moveRound(i, -1)}
              onMoveDown={() => moveRound(i, 1)}
            />
          ))}

          <div className="flex justify-center">
            <button
              type="button"
              onClick={() =>
                createRound.mutate({
                  type: "svoya",
                  title: `Раунд ${detail.rounds.length + 1}`,
                  host_comment: "",
                  negative_on_wrong: true,
                  answer_mode: "voice",
                  first_value: 100,
                  value_step: 100,
                  column_count: 5,
                  timer_enabled: false,
                  question_display: "text",
                  host_picks_responder: false,
                })
              }
              disabled={createRound.isPending}
              className="accent-solid rounded-2xl px-5 py-3 font-semibold text-white disabled:opacity-60"
            >
              Добавить раунд
            </button>
          </div>
        </section>
      )}
    </main>
    </DirtyContext.Provider>
  );
}

function RoundCard({
  quizId,
  round,
  index,
  count,
  onMoveUp,
  onMoveDown,
}: {
  quizId: string;
  round: Round;
  index: number;
  count: number;
  onMoveUp: () => void;
  onMoveDown: () => void;
}) {
  const updateRound = useUpdateRound(quizId);
  const deleteRound = useDeleteRound(quizId);
  const createCategory = useCreateCategory(quizId);
  const reorderCategories = useReorderCategories(quizId);
  const confirmAction = useConfirm();

  const [local, setLocal] = useState<RoundInput>(() => toRoundInput(round));
  const [showComment, setShowComment] = useState(round.host_comment.length > 0);
  const [collapsed, setCollapsed] = useState(true);

  const questionCount = round.categories.reduce((n, c) => n + c.questions.length, 0);

  function toggleCollapse() {
    if (!collapsed) {
      // persist current edits before collapsing
      updateRound.mutate({ id: round.id, input: local });
      setCollapsed(true);
    } else {
      setCollapsed(false);
    }
  }

  function save(patch: Partial<RoundInput>) {
    const next = { ...local, ...patch };
    setLocal(next);
    updateRound.mutate({ id: round.id, input: next });
  }

  function changeType(type: string) {
    save({ type });
    if (type !== "svoya" && round.categories.length === 0) {
      createCategory.mutate({ roundId: round.id, input: { title: "Вопросы", host_comment: "" } });
    }
  }

  function moveCategory(i: number, dir: -1 | 1) {
    const ids = round.categories.map((c) => c.id);
    const t = i + dir;
    if (t < 0 || t >= ids.length) return;
    [ids[i], ids[t]] = [ids[t], ids[i]];
    reorderCategories.mutate({ roundId: round.id, ids });
  }

  return (
    <div className="glass flex flex-col gap-4 p-4 sm:p-6">
      <div className="flex flex-wrap items-center gap-2 sm:gap-3">
        <button
          type="button"
          onClick={toggleCollapse}
          aria-label={collapsed ? "Развернуть раунд" : "Свернуть раунд"}
          className={btn}
        >
          {collapsed ? "▸" : "▾"}
        </button>
        <span className="min-w-0 flex-1 truncate text-lg font-semibold text-white/90">
          {local.title || "Раунд"}
          <span className="ml-2 text-sm font-normal text-white/40">
            {roundTypes.find((t) => t.value === local.type)?.label}
          </span>
        </span>
        <span className={`${chip} hidden md:inline-flex`}>
          {round.categories.length} катег.
        </span>
        <span className={`${chip} hidden md:inline-flex`}>{questionCount} вопр.</span>
        {local.timer_enabled && <span className={`${chip} hidden md:inline-flex`}>⏱ таймер</span>}
        <button type="button" onClick={onMoveUp} disabled={index === 0} className={btn} aria-label="Раунд вверх">
          ↑
        </button>
        <button
          type="button"
          onClick={onMoveDown}
          disabled={index === count - 1}
          className={btn}
          aria-label="Раунд вниз"
        >
          ↓
        </button>
        <button
          type="button"
          onClick={async () => {
            const ok = await confirmAction({
              title: "Удалить раунд?",
              description: `«${round.title}» и все его вопросы будут удалены.`,
              confirmLabel: "Удалить раунд",
            });
            if (ok) deleteRound.mutate(round.id);
          }}
          className={btnDanger}
        >
          Удалить
        </button>
      </div>

      {!collapsed && (
        <>
          <div className="flex flex-col gap-2">
            <label className="text-sm text-white/70">
              Тип раунда
              <div className="mt-1">
                <Select
                  value={local.type}
                  onChange={changeType}
                  options={roundTypes}
                  triggerClassName={smallInput}
                />
              </div>
            </label>
            <input
              value={local.title}
              onChange={(e) => setLocal({ ...local, title: e.target.value })}
              onBlur={() => save({ title: local.title })}
              className={`${inputClass} text-lg font-semibold`}
              placeholder="Название раунда"
            />
          </div>

          {showComment ? (
            <textarea
              value={local.host_comment}
              onChange={(e) => setLocal({ ...local, host_comment: e.target.value })}
              onBlur={() => save({ host_comment: local.host_comment })}
              rows={2}
              placeholder="Комментарий для ведущего"
              className={inputClass}
            />
          ) : (
            <button type="button" onClick={() => setShowComment(true)} className={`${btn} w-fit`}>
              Добавить комментарий для ведущего
            </button>
          )}

          <div className="rounded-2xl border border-white/10 bg-black/20 p-4">
            <p className="text-sm font-semibold text-white/85">Режим игры</p>
            <div className="mt-1 flex flex-wrap gap-4 text-sm text-white/80">
              <label className="flex items-center gap-2">
                <input type="radio" checked={local.negative_on_wrong} onChange={() => save({ negative_on_wrong: true })} />
                Минус за неправильный ответ
              </label>
              <label className="flex items-center gap-2">
                <input type="radio" checked={!local.negative_on_wrong} onChange={() => save({ negative_on_wrong: false })} />
                Без минусов за неправильный ответ
              </label>
            </div>

            <p className="mt-3 text-sm font-semibold text-white/85">Режим ответов</p>
            <div className="mt-1 flex flex-wrap gap-4 text-sm text-white/80">
              <label className="flex items-center gap-2">
                <input type="radio" checked={local.answer_mode === "voice"} onChange={() => save({ answer_mode: "voice" })} />
                Голосом
              </label>
              <label className="flex items-center gap-2">
                <input type="radio" checked={local.answer_mode === "text"} onChange={() => save({ answer_mode: "text" })} />
                Текстом
              </label>
            </div>

            {local.type === "svoya" && (
              <>
                <p className="mt-3 text-sm font-semibold text-white/85">Колонки (баллы)</p>
                <div className="mt-1 flex flex-wrap items-end gap-3">
                  <label className="text-sm text-white/70">
                    Первая цена
                    <input
                      type="number"
                      min={0}
                      value={local.first_value}
                      onChange={(e) => setLocal({ ...local, first_value: Number(e.target.value) })}
                      onBlur={() => save({ first_value: local.first_value })}
                      className={`mt-1 block w-24 ${smallInput}`}
                    />
                  </label>
                  <label className="text-sm text-white/70">
                    Шаг
                    <input
                      type="number"
                      min={0}
                      value={local.value_step}
                      onChange={(e) => setLocal({ ...local, value_step: Number(e.target.value) })}
                      onBlur={() => save({ value_step: local.value_step })}
                      className={`mt-1 block w-24 ${smallInput}`}
                    />
                  </label>
                  <label className="text-sm text-white/70">
                    Колонок
                    <input
                      type="number"
                      min={1}
                      max={20}
                      value={local.column_count}
                      onChange={(e) => setLocal({ ...local, column_count: Number(e.target.value) })}
                      onBlur={() => save({ column_count: local.column_count })}
                      className={`mt-1 block w-20 ${smallInput}`}
                    />
                  </label>
                </div>
                <p className="mt-2 text-xs text-white/40">
                  Значения:{" "}
                  {Array.from(
                    { length: Math.max(0, local.column_count) },
                    (_, i) => local.first_value + i * local.value_step,
                  ).join(", ")}
                </p>

                <p className="mt-3 text-sm font-semibold text-white/85">При выборе вопроса</p>
                <div className="mt-1 flex flex-col gap-2 text-sm text-white/80">
                  <label className="flex items-center gap-2">
                    <input type="radio" checked={local.question_display === "text"} onChange={() => save({ question_display: "text" })} />
                    Сразу показывать текст вопроса
                  </label>
                  <label className="flex items-center gap-2">
                    <input type="radio" checked={local.question_display === "category_value"} onChange={() => save({ question_display: "category_value" })} />
                    Показывать категорию и стоимость вопроса
                  </label>
                </div>
              </>
            )}

            <label className="mt-3 flex items-center gap-2 text-sm text-white/80">
              <input type="checkbox" checked={local.timer_enabled} onChange={(e) => save({ timer_enabled: e.target.checked })} />
              Включить таймер
            </label>

            <label className="mt-3 flex items-center gap-2 text-sm text-white/80">
              <input type="checkbox" checked={local.host_picks_responder} onChange={(e) => save({ host_picks_responder: e.target.checked })} />
              Ведущий выбирает, кто отвечает
            </label>
          </div>

          {local.type === "svoya" ? (
            <div className="flex flex-col gap-4">
              {round.categories.map((category, ci) => (
                <CategoryCard
                  key={category.id}
                  quizId={quizId}
                  round={round}
                  category={category}
                  index={ci}
                  count={round.categories.length}
                  onMoveUp={() => moveCategory(ci, -1)}
                  onMoveDown={() => moveCategory(ci, 1)}
                />
              ))}
              <button
                type="button"
                onClick={() => createCategory.mutate({ roundId: round.id, input: { title: "Новая категория", host_comment: "" } })}
                disabled={createCategory.isPending}
                className={`${btn} w-fit`}
              >
                + Добавить категорию
              </button>
            </div>
          ) : (
            <QuestionsList quizId={quizId} round={round} category={round.categories[0] ?? null} />
          )}
        </>
      )}
    </div>
  );
}

// ---- SuedGame categories (rows × columns) ----

function toQDraft(categoryId: string, q: Question): QDraft {
  return {
    id: q.id,
    categoryId,
    columnIndex: q.column_index,
    question_text: q.question_text,
    answer_text: q.answer_text,
    questionMedia: mediaSlotFromQuestion(q.question_media_id, q.question_media_url),
    answerMedia: mediaSlotFromQuestion(q.answer_media_id, q.answer_media_url),
    options: q.options ?? [],
  };
}

function CategoryCard({
  quizId,
  round,
  category,
  index,
  count,
  onMoveUp,
  onMoveDown,
}: {
  quizId: string;
  round: Round;
  category: Category;
  index: number;
  count: number;
  onMoveUp: () => void;
  onMoveDown: () => void;
}) {
  const updateCategory = useUpdateCategory(quizId);
  const deleteCategory = useDeleteCategory(quizId);
  const createQuestion = useCreateQuestion(quizId);
  const updateQuestion = useUpdateQuestion(quizId);
  const deleteQuestion = useDeleteQuestion(quizId);
  const upload = useUploadMedia();
  const confirmAction = useConfirm();

  const [catTitle, setCatTitle] = useState(category.title);
  const [draft, setDraft] = useState<QDraft | null>(null);
  const [baseline, setBaseline] = useState<QDraft | null>(null);

  const dirtyId = useId();
  const reportDirty = useContext(DirtyContext);
  useEffect(() => {
    reportDirty(dirtyId, draft !== null && !sameDraft(draft, baseline));
  }, [draft, baseline, dirtyId, reportDirty]);
  useEffect(() => () => reportDirty(dirtyId, false), [dirtyId, reportDirty]);

  function openDraft(next: QDraft) {
    setDraft(next);
    setBaseline(next);
  }

  function closeDraft() {
    setDraft(null);
    setBaseline(null);
  }

  function onChange(patch: Partial<QDraft>) {
    setDraft((d) => (d ? { ...d, ...patch } : d));
  }

  async function saveDraft() {
    if (!draft) return;
    const input = {
      column_index: draft.columnIndex,
      question_text: draft.question_text,
      answer_text: draft.answer_text,
      question_media_id: await resolveMediaSlot(upload, draft.questionMedia),
      answer_media_id: await resolveMediaSlot(upload, draft.answerMedia),
      options: [],
    };
    if (draft.id) await updateQuestion.mutateAsync({ id: draft.id, input });
    else await createQuestion.mutateAsync({ categoryId: category.id, input });
    closeDraft();
  }

  return (
    <div className="rounded-2xl border border-white/10 bg-white/[0.03] p-4">
      <div className="flex items-center gap-2">
        <input
          value={catTitle}
          onChange={(e) => setCatTitle(e.target.value)}
          onBlur={() => updateCategory.mutate({ id: category.id, input: { title: catTitle, host_comment: category.host_comment } })}
          className={`${smallInput} flex-1`}
          placeholder="Категория"
        />
        <button type="button" onClick={onMoveUp} disabled={index === 0} className={btn} aria-label="Категория вверх">
          ↑
        </button>
        <button type="button" onClick={onMoveDown} disabled={index === count - 1} className={btn} aria-label="Категория вниз">
          ↓
        </button>
        <button
          type="button"
          onClick={async () => {
            const ok = await confirmAction({
              title: "Удалить категорию?",
              description: `«${category.title}» и её вопросы будут удалены.`,
              confirmLabel: "Удалить категорию",
            });
            if (ok) deleteCategory.mutate(category.id);
          }}
          className={btnDanger}
        >
          Удалить
        </button>
      </div>

      <div className="mt-3 flex flex-wrap gap-2">
        {round.values.map((value, col) => {
          const q = category.questions.find((x) => x.column_index === col);
          return (
            <button
              key={col}
              type="button"
              onClick={() =>
                q
                  ? openDraft(toQDraft(category.id, q))
                  : openDraft({
                      id: null,
                      categoryId: category.id,
                      columnIndex: col,
                      question_text: "",
                      answer_text: "",
                      questionMedia: emptyMediaSlot(),
                      answerMedia: emptyMediaSlot(),
                      options: [],
                    })
              }
              className={`flex min-w-24 flex-col items-start rounded-xl border px-3 py-2 text-left transition ${
                q ? "border-white/10 bg-black/30 hover:border-indigo-400/50" : "border-dashed border-white/15 hover:border-indigo-400/40"
              }`}
            >
              <span className="text-lg font-semibold text-white/90">{value}</span>
              <span className="line-clamp-1 max-w-40 text-xs text-white/50">
                {q ? questionLabel(q.question_text, q.question_media_url) : "пусто"}
              </span>
            </button>
          );
        })}
      </div>

      {draft && (
        <QuestionPanel
          roundType="svoya"
          header={`${category.title} • ${round.values[draft.columnIndex] ?? "?"}`}
          draft={draft}
          onChange={onChange}
          onSave={saveDraft}
          onDelete={
            draft.id
              ? async () => {
                  const ok = await confirmAction({
                    title: "Удалить вопрос?",
                    confirmLabel: "Удалить вопрос",
                  });
                  if (ok) {
                    deleteQuestion.mutate(draft.id!);
                    closeDraft();
                  }
                }
              : undefined
          }
          onClose={closeDraft}
          saving={createQuestion.isPending || updateQuestion.isPending}
          error={
            (createQuestion.error instanceof Error && createQuestion.error.message) ||
            (updateQuestion.error instanceof Error && updateQuestion.error.message) ||
            null
          }
        />
      )}
    </div>
  );
}

// ---- Choice / text rounds (single question list) ----

function QuestionsList({ quizId, round, category }: { quizId: string; round: Round; category: Category | null }) {
  const createQuestion = useCreateQuestion(quizId);
  const updateQuestion = useUpdateQuestion(quizId);
  const deleteQuestion = useDeleteQuestion(quizId);
  const upload = useUploadMedia();
  const confirmAction = useConfirm();

  const [draft, setDraft] = useState<QDraft | null>(null);
  const [baseline, setBaseline] = useState<QDraft | null>(null);

  const dirtyId = useId();
  const reportDirty = useContext(DirtyContext);
  useEffect(() => {
    reportDirty(dirtyId, draft !== null && !sameDraft(draft, baseline));
  }, [draft, baseline, dirtyId, reportDirty]);
  useEffect(() => () => reportDirty(dirtyId, false), [dirtyId, reportDirty]);

  if (!category) {
    return <p className="text-sm text-white/50">Контейнер вопросов ещё не создан.</p>;
  }

  function openDraft(next: QDraft) {
    setDraft(next);
    setBaseline(next);
  }

  function closeDraft() {
    setDraft(null);
    setBaseline(null);
  }

  function onChange(patch: Partial<QDraft>) {
    setDraft((d) => (d ? { ...d, ...patch } : d));
  }

  function newDraft(): QDraft {
    return {
      id: null,
      categoryId: category!.id,
      columnIndex: 0,
      question_text: "",
      answer_text: "",
      questionMedia: emptyMediaSlot(),
      answerMedia: emptyMediaSlot(),
      options:
        round.type === "choice"
          ? [
              { text: "", is_correct: true },
              { text: "", is_correct: false },
            ]
          : [],
    };
  }

  async function saveDraft() {
    if (!draft) return;
    const input = {
      column_index: 0,
      question_text: draft.question_text,
      answer_text: draft.answer_text,
      question_media_id: await resolveMediaSlot(upload, draft.questionMedia),
      answer_media_id: null,
      options: round.type === "choice" ? draft.options : [],
    };
    if (draft.id) await updateQuestion.mutateAsync({ id: draft.id, input });
    else await createQuestion.mutateAsync({ categoryId: category!.id, input });
    closeDraft();
  }

  return (
    <div className="flex flex-col gap-3">
      {category.questions.map((q) => (
        <div key={q.id} className="flex items-start justify-between gap-3 rounded-2xl border border-white/10 bg-white/[0.03] p-4">
          <div>
            <p className="font-medium text-white/95">{questionLabel(q.question_text, q.question_media_url)}</p>
            {round.type === "choice" ? (
              <ul className="mt-1 flex flex-col gap-0.5 text-sm">
                {q.options.map((o, i) => (
                  <li key={i} className={o.is_correct ? "text-emerald-300" : "text-white/60"}>
                    {o.is_correct ? "✓ " : "· "}
                    {o.text}
                  </li>
                ))}
              </ul>
            ) : (
              <p className="mt-1 text-sm text-emerald-300">Ответ: {q.answer_text}</p>
            )}
            {q.question_media_url && (
              <MediaView
                url={q.question_media_url}
                className="mt-2 w-fit"
                imgClassName="h-16 rounded-lg object-contain"
                videoClassName="max-h-16 w-auto rounded-lg object-contain"
              />
            )}
          </div>
          <div className="flex shrink-0 gap-1">
            <button type="button" onClick={() => openDraft(toQDraft(category.id, q))} className={btn}>
              Изменить
            </button>
            <button
              type="button"
              onClick={async () => {
                const ok = await confirmAction({
                  title: "Удалить вопрос?",
                  confirmLabel: "Удалить вопрос",
                });
                if (ok) deleteQuestion.mutate(q.id);
              }}
              className={btnDanger}
            >
              Удалить
            </button>
          </div>
        </div>
      ))}

      {draft ? (
        <QuestionPanel
          roundType={round.type}
          header="Вопрос"
          draft={draft}
          onChange={onChange}
          onSave={saveDraft}
          onDelete={
            draft.id
              ? async () => {
                  const ok = await confirmAction({
                    title: "Удалить вопрос?",
                    confirmLabel: "Удалить вопрос",
                  });
                  if (ok) {
                    deleteQuestion.mutate(draft.id!);
                    closeDraft();
                  }
                }
              : undefined
          }
          onClose={closeDraft}
          saving={createQuestion.isPending || updateQuestion.isPending}
          error={
            (createQuestion.error instanceof Error && createQuestion.error.message) ||
            (updateQuestion.error instanceof Error && updateQuestion.error.message) ||
            null
          }
        />
      ) : (
        <button type="button" onClick={() => openDraft(newDraft())} className={`${btn} w-fit`}>
          + Добавить вопрос
        </button>
      )}
    </div>
  );
}

// ---- Shared question editor ----

type MediaTarget = "question" | "answer";

const mediaHint = "Перетащите сюда фото, видео или музыку — или нажмите «Добавить файл». Файлы автоматически сжимаются перед сохранением";

/** Drop zone + preview + actions for one media slot of a question. */
function MediaZone({
  slot,
  emptyHint,
  inputId,
  onDropFile,
  onClear,
}: {
  slot: MediaSlot;
  emptyHint: string;
  /** Id of the file input this zone opens. A native <label> trigger is used so
   *  the file dialog opens reliably in Safari too. */
  inputId: string;
  onDropFile: (file: File) => void;
  onClear: () => void;
}) {
  const [over, setOver] = useState(false);
  const preview = mediaPreviewUrl(slot);
  const confirmAction = useConfirm();

  return (
    <div
      onDragOver={(e) => {
        e.preventDefault();
        e.stopPropagation();
        setOver(true);
      }}
      onDragLeave={(e) => {
        if (e.currentTarget.contains(e.relatedTarget as Node)) return;
        setOver(false);
      }}
      onDrop={(e) => {
        e.preventDefault();
        e.stopPropagation();
        setOver(false);
        const file = e.dataTransfer.files?.[0];
        if (file) onDropFile(file);
      }}
      className={`mt-2 rounded-xl border p-2 transition ${
        over
          ? "border-indigo-400/80 bg-indigo-500/10"
          : preview
            ? "border-white/10 bg-black/20"
            : "border-dashed border-white/15 bg-black/20 hover:border-indigo-400/40"
      }`}
    >
      {preview ? (
        <>
          <MediaView
            url={preview}
            kind={slot.kind}
            className="rounded-lg"
            imgClassName="max-h-40 rounded-lg object-contain"
          />
          <div className="mt-2 flex items-center gap-2">
            <span className="min-w-0 flex-1 truncate text-xs text-white/50">{slot.name || "файл"}</span>
            {slot.blob && (
              <span className="shrink-0 rounded-full border border-amber-400/30 bg-amber-400/15 px-2 py-0.5 text-xs text-amber-200">
                загрузится при сохранении
              </span>
            )}
            <label htmlFor={inputId} className={`shrink-0 cursor-pointer ${btn}`}>
              Заменить
            </label>
            <button
              type="button"
              onClick={async () => {
                const ok = await confirmAction({
                  title: "Удалить файл?",
                  description: "Файл будет удалён из вопроса.",
                  confirmLabel: "Удалить",
                });
                if (ok) onClear();
              }}
              className={`shrink-0 ${btnDanger}`}
            >
              Удалить
            </button>
          </div>
        </>
      ) : (
        <label htmlFor={inputId} className="block cursor-pointer py-2 text-center text-xs text-white/40">
          {emptyHint}
        </label>
      )}
    </div>
  );
}

function QuestionPanel({
  roundType,
  header,
  draft,
  onChange,
  onSave,
  onDelete,
  onClose,
  saving,
  error,
}: {
  roundType: string;
  header: string;
  draft: QDraft;
  onChange: (patch: Partial<QDraft>) => void;
  onSave: () => Promise<void>;
  onDelete?: () => void;
  onClose: () => void;
  saving: boolean;
  error: string | null;
}) {
  const [crop, setCrop] = useState<{ src: string; target: MediaTarget } | null>(null);
  const [videoFile, setVideoFile] = useState<File | null>(null);
  const [audioFile, setAudioFile] = useState<File | null>(null);
  const [localError, setLocalError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const fileInputBase = useId();
  const questionInputId = `${fileInputBase}-question`;
  const answerInputId = `${fileInputBase}-answer`;

  const savingNow = saving || busy;

  function setSlot(target: MediaTarget, slot: MediaSlot) {
    onChange(target === "question" ? { questionMedia: slot } : { answerMedia: slot });
  }

  function onFileFor(e: React.ChangeEvent<HTMLInputElement>, target: MediaTarget) {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (file) handleFile(file, target);
  }

  function handleFile(file: File, target: MediaTarget) {
    const invalid = validateMediaFile(file);
    if (invalid) {
      setLocalError(invalid);
      return;
    }
    setLocalError(null);
    const kind = mediaKindOf(file);
    if (kind === "image") {
      setCrop({ src: URL.createObjectURL(file), target });
      return;
    }
    if (kind === "video") {
      setVideoFile(file);
      return;
    }
    if (kind === "audio") {
      setAudioFile(file);
      return;
    }
    setSlot(target, {
      id: null,
      url: null,
      blob: file,
      name: file.name,
      preview: URL.createObjectURL(file),
      kind: mediaKindOf(file),
    });
  }

  function applyCrop(blob: Blob, ext: string) {
    const target: MediaTarget = crop?.target ?? "question";
    setCrop(null);
    setLocalError(null);
    setSlot(target, {
      id: null,
      url: null,
      blob,
      name: `${target === "answer" ? "answer" : "question"}.${ext}`,
      preview: URL.createObjectURL(blob),
      kind: "image",
    });
  }

  function applyVideo(target: MediaTarget, blob: Blob, ext: string) {
    if (blob.size > MEDIA_LIMITS.video) {
      setLocalError(`Видео не удалось уместить в ${MEDIA_LIMIT_LABEL.video}. Сократите клип.`);
      return;
    }
    setLocalError(null);
    setSlot(target, {
      id: null,
      url: null,
      blob,
      name: `video.${ext}`,
      preview: URL.createObjectURL(blob),
      kind: "video",
    });
  }

  function applyAudioFragment(target: AudioTarget, fragment: AudioFragment) {
    setLocalError(null);
    setSlot(target, {
      id: null,
      url: null,
      blob: fragment.blob,
      name: fragment.name,
      preview: URL.createObjectURL(fragment.blob),
      kind: "audio",
    });
  }

  function setOptionText(i: number, text: string) {
    onChange({ options: draft.options.map((o, idx) => (idx === i ? { ...o, text } : o)) });
  }
  function setCorrect(i: number) {
    onChange({ options: draft.options.map((o, idx) => ({ ...o, is_correct: idx === i })) });
  }
  function addOption() {
    onChange({ options: [...draft.options, { text: "", is_correct: false }] });
  }
  function removeOption(i: number) {
    const options = draft.options.filter((_, idx) => idx !== i);
    if (!options.some((o) => o.is_correct) && options.length > 0) options[0] = { ...options[0], is_correct: true };
    onChange({ options });
  }

  async function handleSave() {
    const hasQuestionMedia = Boolean(draft.questionMedia.blob ?? draft.questionMedia.url);
    const hasAnswerMedia = Boolean(draft.answerMedia.blob ?? draft.answerMedia.url);
    if (!draft.question_text.trim() && !hasQuestionMedia) {
      setLocalError("Добавьте текст вопроса или файл — что-то одно обязательно.");
      return;
    }
    if (roundType === "svoya" && !draft.answer_text.trim() && !hasAnswerMedia) {
      setLocalError("Добавьте текст ответа или файл — что-то одно обязательно.");
      return;
    }
    setBusy(true);
    setLocalError(null);
    try {
      await onSave();
    } catch (e) {
      setLocalError(e instanceof Error ? e.message : "Не удалось сохранить вопрос");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div
      className="mt-3 rounded-xl border border-indigo-400/30 bg-black/30 p-4"
      onDragOver={(e) => e.preventDefault()}
      onDrop={(e) => {
        e.preventDefault();
        const file = e.dataTransfer.files?.[0];
        if (file) handleFile(file, "question");
      }}
    >
      <div className="flex items-center gap-3">
        <span className="text-sm text-white/70">{header}</span>
        <span className="hidden text-xs text-white/35 sm:inline">файлы можно перетаскивать прямо сюда</span>
        {onDelete && (
          <button type="button" onClick={onDelete} className={`${btnDanger} ml-auto`}>
            Удалить
          </button>
        )}
      </div>

      <div className="mt-3 grid gap-4 sm:grid-cols-2">
        <div>
          <label className="text-xs uppercase tracking-wide text-white/40">Вопрос</label>
          <textarea
            value={draft.question_text}
            onChange={(e) => onChange({ question_text: e.target.value })}
            rows={5}
            placeholder="Текст вопроса (необязательно, если добавлен файл)"
            className={`mt-1 ${inputClass}`}
          />
          <MediaZone
            slot={draft.questionMedia}
            emptyHint={mediaHint}
            inputId={questionInputId}
            onDropFile={(file) => handleFile(file, "question")}
            onClear={() => setSlot("question", emptyMediaSlot())}
          />
        </div>

        <div>
          {roundType === "choice" ? (
            <fieldset>
              <legend className="text-xs uppercase tracking-wide text-white/40">Варианты (отметьте верный)</legend>
              <div className="mt-1 flex flex-col gap-2">
                {draft.options.map((o, i) => (
                  <div key={i} className="flex items-center gap-2">
                    <input type="radio" name="correct" checked={o.is_correct} onChange={() => setCorrect(i)} className="h-4 w-4 accent-indigo-500" />
                    <input
                      value={o.text}
                      onChange={(e) => setOptionText(i, e.target.value)}
                      placeholder={`Вариант ${i + 1}`}
                      className="flex-1 rounded-xl border border-white/10 bg-black/30 px-3 py-2 text-white outline-none focus:border-indigo-400/60"
                    />
                    {draft.options.length > 2 && (
                      <button type="button" onClick={() => removeOption(i)} className="text-sm text-red-300 hover:underline">
                        удалить
                      </button>
                    )}
                  </div>
                ))}
              </div>
              {draft.options.length < 8 && (
                <button type="button" onClick={addOption} className={`${btn} mt-2`}>
                  + Вариант
                </button>
              )}
            </fieldset>
          ) : (
            <>
              <label className="text-xs uppercase tracking-wide text-white/40">
                {roundType === "text" ? "Правильный ответ" : "Ответ"}
              </label>
              <textarea
                value={draft.answer_text}
                onChange={(e) => onChange({ answer_text: e.target.value })}
                rows={5}
                placeholder={
                  roundType === "text"
                    ? "Правильный ответ"
                    : roundType === "svoya"
                      ? "Текст ответа (необязательно, если добавлен файл)"
                      : "Текст ответа"
                }
                className={`mt-1 ${inputClass}`}
              />
              {roundType === "svoya" && (
                <MediaZone
                  slot={draft.answerMedia}
                  emptyHint={`Файл ответа: перетащите фото, видео или музыку сюда — или нажмите «Добавить файл»`}
                  inputId={answerInputId}
                  onDropFile={(file) => handleFile(file, "answer")}
                  onClear={() => setSlot("answer", emptyMediaSlot())}
                />
              )}
            </>
          )}
        </div>
      </div>

      {localError && <p className="mt-2 text-sm text-red-400">{localError}</p>}
      {error && <p className="mt-2 text-sm text-red-400">{error}</p>}

      <div className="mt-3 flex gap-2">
        <button
          type="button"
          onClick={() => void handleSave()}
          disabled={savingNow}
          className="accent-solid rounded-xl px-4 py-2 text-sm font-semibold text-white disabled:opacity-60"
        >
          {busy ? "Загрузка медиа…" : saving ? "Сохранение…" : "Сохранить вопрос"}
        </button>
        <button type="button" onClick={onClose} className={btn}>
          Закрыть
        </button>
      </div>

      <input
        id={questionInputId}
        type="file"
        accept="image/*,video/*,audio/*"
        className="sr-only"
        onChange={(e) => onFileFor(e, "question")}
      />
      <input
        id={answerInputId}
        type="file"
        accept="image/*,video/*,audio/*"
        className="sr-only"
        onChange={(e) => onFileFor(e, "answer")}
      />
      {crop && (
        <ImageCropModal
          src={crop.src}
          maxBytes={MEDIA_LIMITS.image}
          onCancel={() => setCrop(null)}
          onDone={applyCrop}
        />
      )}
      {videoFile && (
        <VideoEditorModal
          file={videoFile}
          maxBytes={MEDIA_LIMITS.video}
          allowAnswer={roundType === "svoya"}
          onApply={applyVideo}
          onClose={() => setVideoFile(null)}
        />
      )}
      {audioFile && (
        <AudioEditorModal
          file={audioFile}
          allowAnswer={roundType === "svoya"}
          onApply={applyAudioFragment}
          onClose={() => setAudioFile(null)}
        />
      )}
    </div>
  );
}

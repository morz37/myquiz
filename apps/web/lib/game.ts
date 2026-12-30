"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "./api";

export type BoardCell = {
  question_id: string;
  value: number;
  answered: boolean;
  has_question: boolean;
};
export type BoardRow = { category_id: string; title: string; cells: BoardCell[] };
export type BoardRound = { id: string; title: string; values: number[]; rows: BoardRow[] };

export type QuestionOption = { index: number; text: string };

export type CurrentQuestion = {
  question_id: string;
  type: string;
  category_title: string;
  round_title: string;
  value: number;
  display: string;
  question_text: string;
  question_media_url: string | null;
  answer_text: string;
  answer_media_url: string | null;
  options: QuestionOption[];
  time_limit_s: number;
  deadline: number;
  answer_time_limit_s: number;
  answer_deadline: number;
  question_hidden: boolean;
  revealed: boolean;
  negative_on_wrong: boolean;
  answer_mode: string;
  host_comment: string;
};

export type ScoreEntry = {
  participant_id: string;
  nickname: string;
  score: number;
  avatar_url: string | null;
  emoji_bg: string[];
};

export type BuzzEntry = { participant_id: string; nickname: string; reaction_ms: number };
export type AttemptEntry = {
  participant_id: string;
  nickname: string;
  reaction_ms: number;
  correct: boolean;
};

export type GameState = {
  type: string;
  status: string;
  quiz_title: string;
  show_scores: boolean;
  theme: string;
  round_type: string;
  round_index: number;
  round_count: number;
  question_index: number;
  question_total: number;
  board: BoardRound[];
  current: CurrentQuestion | null;
  scores: ScoreEntry[];
  phase: string;
  paused: boolean;
  buzz_open: boolean;
  buzzed: BuzzEntry[];
  late_buzz: BuzzEntry | null;
  late_denied: string[];
  replay_tick: number;
  wrong_players: string[];
  attempt_log: AttemptEntry[];
  correct_options: number[];
  last_result: string;
  answers: Record<string, string>;
  correct_sound_url: string | null;
  wrong_sound_url: string | null;
  admin_correct_options: number[];
};

function wsBase(): string {
  const env = process.env.NEXT_PUBLIC_API_ORIGIN;
  if (env) return env.replace(/^http/, "ws");
  if (typeof window !== "undefined") {
    const proto = window.location.protocol === "https:" ? "wss" : "ws";
    // The API is served from the same origin as the page (desktop build), so
    // reuse the page's host and port instead of guessing the API port.
    return `${proto}://${window.location.host}`;
  }
  return "ws://localhost:8080";
}

// formatReaction renders milliseconds as seconds.milliseconds (e.g. 609 -> "0.609 с").
export function formatReaction(ms: number): string {
  const safe = ms > 0 ? ms : 0;
  return `${(safe / 1000).toFixed(3)} с`;
}

export function useGameSocket(path: string, onState: (state: GameState) => void) {
  const callbackRef = useRef(onState);

  useEffect(() => {
    callbackRef.current = onState;
  }, [onState]);

  const socketRef = useRef<WebSocket | null>(null);
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    if (!path) return;
    let closed = false;
    let retry: ReturnType<typeof setTimeout> | null = null;

    const connect = () => {
      const ws = new WebSocket(wsBase() + path);
      socketRef.current = ws;
      ws.onopen = () => setConnected(true);
      ws.onmessage = (ev) => {
        try {
          const data = JSON.parse(ev.data) as GameState;
          if (data.type === "state") callbackRef.current(data);
        } catch {
          /* ignore */
        }
      };
      ws.onclose = () => {
        setConnected(false);
        if (!closed) retry = setTimeout(connect, 1500);
      };
      ws.onerror = () => ws.close();
    };

    connect();
    return () => {
      closed = true;
      if (retry) clearTimeout(retry);
      socketRef.current?.close();
    };
  }, [path]);

  const send = useCallback((payload: unknown) => {
    const ws = socketRef.current;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(payload));
    }
  }, []);

  return { connected, send };
}

export function useRoomControls(code: string) {
  const queryClient = useQueryClient();
  const invalidate = () =>
    queryClient.invalidateQueries({ queryKey: ["hostRoom", code] });
  const post = (path: string, body?: unknown) =>
    api.post(`/api/v1/rooms/${code}/${path}`, body);

  const start = useMutation({ mutationFn: () => post("start"), onSuccess: invalidate });
  const select = useMutation({
    mutationFn: (questionId: string) => post("select", { question_id: questionId }),
    onSuccess: invalidate,
  });
  const show = useMutation({ mutationFn: () => post("show"), onSuccess: invalidate });
  const skip = useMutation({ mutationFn: () => post("skip"), onSuccess: invalidate });
  const reveal = useMutation({ mutationFn: () => post("reveal"), onSuccess: invalidate });
  const correct = useMutation({ mutationFn: () => post("correct"), onSuccess: invalidate });
  const wrong = useMutation({ mutationFn: () => post("wrong"), onSuccess: invalidate });
  const complete = useMutation({ mutationFn: () => post("complete"), onSuccess: invalidate });
  const close = useMutation({ mutationFn: () => post("close"), onSuccess: invalidate });
  const stop = useMutation({ mutationFn: () => post("stop"), onSuccess: invalidate });
  const resume = useMutation({ mutationFn: () => post("resume"), onSuccess: invalidate });
  const lateAccept = useMutation({ mutationFn: () => post("late-accept"), onSuccess: invalidate });
  const lateDeny = useMutation({ mutationFn: () => post("late-deny"), onSuccess: invalidate });
  const replay = useMutation({ mutationFn: () => post("replay"), onSuccess: invalidate });
  const setRound = useMutation({
    mutationFn: (index: number) => post("round", { index }),
    onSuccess: invalidate,
  });
  const setTheme = useMutation({
    mutationFn: (theme: string) => post("theme", { theme }),
    onSuccess: invalidate,
  });
  const setScore = useMutation({
    mutationFn: (input: { participantId: string; score: number }) =>
      post("score", { participant_id: input.participantId, score: input.score }),
    onSuccess: invalidate,
  });
  const end = useMutation({ mutationFn: () => post("end"), onSuccess: invalidate });

  return { start, select, show, skip, reveal, correct, wrong, complete, close, stop, resume, lateAccept, lateDeny, replay, setRound, setTheme, setScore, end };
}

export function useCountdown(deadline?: number) {
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    if (!deadline) return;
    const id = setInterval(() => setNow(Date.now()), 250);
    return () => clearInterval(id);
  }, [deadline]);

  if (!deadline) return 0;
  return Math.max(0, Math.ceil((deadline - now) / 1000));
}

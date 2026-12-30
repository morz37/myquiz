"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "./api";

export type Quiz = {
  id: string;
  owner_id: string;
  title: string;
  description: string;
  default_time_limit_s: number;
  answer_time_limit_s: number;
  default_points: number;
  show_scores: boolean;
  correct_sound_media_id: string | null;
  wrong_sound_media_id: string | null;
  correct_sound_url: string | null;
  wrong_sound_url: string | null;
  created_at: string;
  updated_at: string;
  question_count: number;
};

export type AnswerOption = { text: string; is_correct: boolean };

export type Question = {
  id: string;
  category_id: string;
  column_index: number;
  question_text: string;
  answer_text: string;
  question_media_id: string | null;
  answer_media_id: string | null;
  question_media_url: string | null;
  answer_media_url: string | null;
  options: AnswerOption[];
  position: number;
};

export type Category = {
  id: string;
  round_id: string;
  title: string;
  host_comment: string;
  position: number;
  questions: Question[];
};

export type Round = {
  id: string;
  quiz_id: string;
  type: string;
  title: string;
  host_comment: string;
  negative_on_wrong: boolean;
  answer_mode: string;
  first_value: number;
  value_step: number;
  column_count: number;
  values: number[];
  timer_enabled: boolean;
  question_display: string;
  host_picks_responder: boolean;
  position: number;
  categories: Category[];
};

export type QuizDetail = Quiz & { rounds: Round[] };

export type QuizInput = {
  title: string;
  description?: string;
  default_time_limit_s: number;
  answer_time_limit_s?: number;
  default_points: number;
  show_scores?: boolean;
  correct_sound_media_id?: string | null;
  wrong_sound_media_id?: string | null;
};

export type RoundInput = {
  type: string;
  title: string;
  host_comment: string;
  negative_on_wrong: boolean;
  answer_mode: string;
  first_value: number;
  value_step: number;
  column_count: number;
  timer_enabled: boolean;
  question_display: string;
  host_picks_responder: boolean;
};

export type CategoryInput = { title: string; host_comment: string };

export type QuestionInput = {
  column_index: number;
  question_text: string;
  answer_text: string;
  question_media_id?: string | null;
  answer_media_id?: string | null;
  options?: AnswerOption[];
};

const quizzesKey = ["quizzes"] as const;
const quizKey = (id: string) => ["quiz", id] as const;

export function useQuizzes() {
  return useQuery({
    queryKey: quizzesKey,
    queryFn: async () => (await api.get<{ quizzes: Quiz[] }>("/api/v1/quizzes")).quizzes,
  });
}

export function useQuiz(id: string) {
  return useQuery({
    queryKey: quizKey(id),
    queryFn: () => api.get<QuizDetail>(`/api/v1/quizzes/${id}`),
    enabled: id.length > 0,
  });
}

export function useCreateQuiz() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: QuizInput) => api.post<Quiz>("/api/v1/quizzes", input),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: quizzesKey }),
  });
}

export function useUpdateQuiz(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: QuizInput) => api.put<Quiz>(`/api/v1/quizzes/${id}`, input),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: quizzesKey });
      queryClient.invalidateQueries({ queryKey: quizKey(id) });
    },
  });
}

export function useDeleteQuiz() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.del<void>(`/api/v1/quizzes/${id}`),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: quizzesKey }),
  });
}

function useQuizInvalidate(quizId: string) {
  const queryClient = useQueryClient();
  return () => {
    queryClient.invalidateQueries({ queryKey: quizKey(quizId) });
    queryClient.invalidateQueries({ queryKey: quizzesKey });
  };
}

export function useCreateRound(quizId: string) {
  const invalidate = useQuizInvalidate(quizId);
  return useMutation({
    mutationFn: (input: RoundInput) => api.post<Round>(`/api/v1/quizzes/${quizId}/rounds`, input),
    onSuccess: invalidate,
  });
}

export function useUpdateRound(quizId: string) {
  const invalidate = useQuizInvalidate(quizId);
  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: RoundInput }) =>
      api.put<Round>(`/api/v1/quizzes/${quizId}/rounds/${id}`, input),
    onSuccess: invalidate,
  });
}

export function useDeleteRound(quizId: string) {
  const invalidate = useQuizInvalidate(quizId);
  return useMutation({
    mutationFn: (id: string) => api.del<void>(`/api/v1/quizzes/${quizId}/rounds/${id}`),
    onSuccess: invalidate,
  });
}

export function useReorderRounds(quizId: string) {
  const invalidate = useQuizInvalidate(quizId);
  return useMutation({
    mutationFn: (ids: string[]) => api.put<void>(`/api/v1/quizzes/${quizId}/rounds/reorder`, { ids }),
    onSuccess: invalidate,
  });
}

export function useCreateCategory(quizId: string) {
  const invalidate = useQuizInvalidate(quizId);
  return useMutation({
    mutationFn: ({ roundId, input }: { roundId: string; input: CategoryInput }) =>
      api.post<Category>(`/api/v1/quizzes/${quizId}/rounds/${roundId}/categories`, input),
    onSuccess: invalidate,
  });
}

export function useUpdateCategory(quizId: string) {
  const invalidate = useQuizInvalidate(quizId);
  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: CategoryInput }) =>
      api.put<Category>(`/api/v1/quizzes/${quizId}/categories/${id}`, input),
    onSuccess: invalidate,
  });
}

export function useDeleteCategory(quizId: string) {
  const invalidate = useQuizInvalidate(quizId);
  return useMutation({
    mutationFn: (id: string) => api.del<void>(`/api/v1/quizzes/${quizId}/categories/${id}`),
    onSuccess: invalidate,
  });
}

export function useReorderCategories(quizId: string) {
  const invalidate = useQuizInvalidate(quizId);
  return useMutation({
    mutationFn: ({ roundId, ids }: { roundId: string; ids: string[] }) =>
      api.put<void>(`/api/v1/quizzes/${quizId}/rounds/${roundId}/categories/reorder`, { ids }),
    onSuccess: invalidate,
  });
}

export function useCreateQuestion(quizId: string) {
  const invalidate = useQuizInvalidate(quizId);
  return useMutation({
    mutationFn: ({ categoryId, input }: { categoryId: string; input: QuestionInput }) =>
      api.post<Question>(`/api/v1/quizzes/${quizId}/categories/${categoryId}/questions`, input),
    onSuccess: invalidate,
  });
}

export function useUpdateQuestion(quizId: string) {
  const invalidate = useQuizInvalidate(quizId);
  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: QuestionInput }) =>
      api.put<Question>(`/api/v1/quizzes/${quizId}/questions/${id}`, input),
    onSuccess: invalidate,
  });
}

export function useDeleteQuestion(quizId: string) {
  const invalidate = useQuizInvalidate(quizId);
  return useMutation({
    mutationFn: (id: string) => api.del<void>(`/api/v1/quizzes/${quizId}/questions/${id}`),
    onSuccess: invalidate,
  });
}

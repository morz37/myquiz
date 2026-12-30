"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { API_ORIGIN, ApiRequestError, api } from "./api";

export type Room = {
  id: string;
  code: string;
  quiz_id: string;
  host_id: string;
  status: string;
  current_question_index: number;
  created_at: string;
  started_at: string | null;
  ended_at: string | null;
};

export type Participant = {
  id: string;
  room_id: string;
  nickname: string;
  score: number;
  avatar_url: string | null;
  emoji_bg: string[];
  joined_at: string;
  last_seen_at: string;
};

export type RoomInfo = {
  code: string;
  status: string;
  quiz_title: string;
  question_count: number;
  participant_count: number;
};

export type HostRoom = {
  room: Room;
  participants: Participant[];
};

export type HostRoomSummary = {
  id: string;
  code: string;
  quiz_title: string;
  status: string;
  created_at: string;
  participant_count: number;
};

export function useHostRooms() {
  return useQuery({
    queryKey: ["hostRooms"],
    queryFn: async () =>
      (await api.get<{ rooms: HostRoomSummary[] }>("/api/v1/rooms")).rooms,
  });
}

export function useDeleteAllRooms() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => api.del<{ deleted: number }>("/api/v1/rooms"),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["hostRooms"] }),
  });
}

export function useCreateRoom() {
  return useMutation({
    mutationFn: (quizId: string) =>
      api.post<{ room: Room; join_path: string }>("/api/v1/rooms", { quiz_id: quizId }),
  });
}

export function useHostRoom(code: string) {
  return useQuery({
    queryKey: ["hostRoom", code],
    queryFn: () => api.get<HostRoom>(`/api/v1/rooms/${code}`),
    enabled: code.length > 0,
    refetchInterval: 3000,
  });
}

export function useRoomInfo(code: string) {
  return useQuery({
    queryKey: ["roomInfo", code],
    queryFn: () => api.get<RoomInfo>(`/api/v1/r/${code}/info`),
    enabled: code.length > 0,
    retry: false,
  });
}

export function useJoin(code: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: { nickname: string; emojis?: string[] }) =>
      api.post<{ participant: Participant; room_status: string }>(`/api/v1/r/${code}/join`, {
        nickname: input.nickname,
        emoji_bg: input.emojis ?? [],
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["participantMe", code] }),
  });
}

export function useParticipantMe(code: string) {
  return useQuery({
    queryKey: ["participantMe", code],
    queryFn: async () => {
      try {
        return await api.get<{ participant: Participant; room_status: string }>(
          `/api/v1/r/${code}/me`,
        );
      } catch (err) {
        if (err instanceof ApiRequestError && err.status === 401) {
          return null;
        }
        throw err;
      }
    },
    enabled: code.length > 0,
    retry: false,
  });
}

export function useUpdateEmojis(code: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (emojis: string[]) =>
      api.put<{ participant: Participant }>(`/api/v1/r/${code}/emoji`, { emoji_bg: emojis }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["participantMe", code] }),
  });
}

export function useUploadAvatar(code: string) {  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (file: Blob) => {
      const form = new FormData();
      form.append("file", file, "avatar.png");
      const res = await fetch(`${API_ORIGIN}/api/v1/r/${code}/avatar`, {
        method: "POST",
        body: form,
        credentials: "include",
      });
      const text = await res.text();
      const data = text ? (JSON.parse(text) as { url?: string; message?: string }) : {};
      if (!res.ok) throw new Error(data.message ?? "Не удалось загрузить фото");
      return data.url as string;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["participantMe", code] }),
  });
}

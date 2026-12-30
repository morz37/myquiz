"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { ApiRequestError, api } from "./api";

export type HostUser = {
  id: string;
  username: string;
  display_name: string;
  created_at: string;
};

export const meQueryKey = ["me"] as const;

export function useMe() {
  return useQuery<HostUser | null>({
    queryKey: meQueryKey,
    queryFn: async () => {
      try {
        return await api.get<HostUser>("/api/v1/me");
      } catch (err) {
        if (err instanceof ApiRequestError && err.status === 401) {
          return null;
        }
        throw err;
      }
    },
    staleTime: 30_000,
  });
}

export function useLogin() {
  const queryClient = useQueryClient();
  const router = useRouter();

  return useMutation({
    mutationFn: (input: { username: string; password: string }) =>
      api.post<HostUser>("/api/v1/auth/login", input),
    onSuccess: (user) => {
      queryClient.setQueryData(meQueryKey, user);
      router.push("/dashboard");
    },
  });
}

export function useRegister() {
  const queryClient = useQueryClient();
  const router = useRouter();

  return useMutation({
    mutationFn: (input: { username: string; password: string; display_name?: string }) =>
      api.post<HostUser>("/api/v1/auth/register", input),
    onSuccess: (user) => {
      queryClient.setQueryData(meQueryKey, user);
      router.push("/dashboard");
    },
  });
}

export function useResetPassword() {
  return useMutation({
    mutationFn: (input: { username: string; password: string }) =>
      api.post<void>("/api/v1/auth/reset-password", input),
  });
}

export function useLogout() {
  const queryClient = useQueryClient();
  const router = useRouter();

  return useMutation({
    mutationFn: () => api.post<void>("/api/v1/auth/logout"),
    onSuccess: () => {
      queryClient.setQueryData(meQueryKey, null);
      router.push("/login");
    },
  });
}

export function useUpdateProfile() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: { display_name: string; password?: string }) =>
      api.put<HostUser>("/api/v1/me", input),
    onSuccess: (user) => queryClient.setQueryData(meQueryKey, user),
  });
}

"use client";

import { useQuery } from "@tanstack/react-query";
import { useSyncExternalStore } from "react";
import { api } from "./api";

const subscribe = () => () => {};

export type ConnectionInfo = {
  hostname: string;
  mdns: string;
  ip: string;
  port: string;
  scheme: string;
  origins: string[];
};

// useConnection returns how players should reach this host on the local network
// (LAN IP and Bonjour name).
export function useConnection() {
  return useQuery({
    queryKey: ["serverConnection"],
    queryFn: () => api.get<ConnectionInfo>("/api/v1/server/connection"),
    staleTime: 60_000,
  });
}

export type NetworkInfo = {
  sharing_active: boolean;
  ips: string[];
  mdns: string;
  https: boolean;
};

// useNetwork returns detected local-network modes (mode A vs offline mode C).
export function useNetwork() {
  return useQuery({
    queryKey: ["serverNetwork"],
    queryFn: () => api.get<NetworkInfo>("/api/v1/server/network"),
    staleTime: 5_000,
    refetchInterval: 10_000,
  });
}

// isLoopbackOrigin reports whether an origin points at this same machine
// (localhost / 127.0.0.1 / ::1), independent of http or https.
export function isLoopbackOrigin(origin: string): boolean {
  if (origin === "") return true;
  try {
    const host = new URL(origin).hostname.replace(/^\[|\]$/g, "");
    return host === "localhost" || host === "127.0.0.1" || host === "::1";
  } catch {
    return false;
  }
}

// useJoinOrigin returns the origin to build player join links and QR codes
// from. When the host page is open on a loopback address (the desktop window,
// which is https://127.0.0.1), the server-reported LAN address is used
// instead, so players on phones get a reachable URL.
export function useJoinOrigin(): string {
  const { data } = useConnection();
  const windowOrigin = useSyncExternalStore(
    subscribe,
    () => window.location.origin,
    () => "",
  );

  const lan = data?.origins?.[0] ?? "";
  return isLoopbackOrigin(windowOrigin) && lan ? lan : windowOrigin || lan;
}

"use client";

import { useSyncExternalStore } from "react";

const subscribe = () => () => {};

// Reads a positional segment of the current URL path.
//
// The static export renders dynamic routes with a single placeholder param, so
// useParams would return that placeholder ("_") instead of the real value. The
// browser URL always carries the true segment, so we read it here. The server
// snapshot is empty, so nothing is fetched during prerender.
export function usePathSegment(index: number): string {
  return useSyncExternalStore(
    subscribe,
    () => {
      const parts = window.location.pathname.split("/").filter(Boolean);
      return parts[index] ?? "";
    },
    () => "",
  );
}

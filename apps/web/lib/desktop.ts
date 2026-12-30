"use client";

export type DisplayInfo = {
  id: number;
  index: number;
  label: string;
  primary: boolean;
  bounds: { x: number; y: number; width: number; height: number };
};

export type DesktopBridge = {
  server: () => Promise<{ port: number; dataDir: string }>;
  listDisplays: () => Promise<DisplayInfo[]>;
  openBoard: (opts: { code: string; displayId?: number }) => Promise<void>;
  closeBoard: () => Promise<void>;
  openSettings: (pane?: "sharing") => Promise<void>;
};

declare global {
  interface Window {
    myquiz?: DesktopBridge;
  }
}

// desktop returns the Electron bridge when running inside the desktop app, or
// undefined in a plain browser (where "open board" falls back to a new tab).
export function desktop(): DesktopBridge | undefined {
  return typeof window !== "undefined" ? window.myquiz : undefined;
}

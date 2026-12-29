"use client";

import { motion } from "framer-motion";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
} from "react";

export type ConfirmOptions = {
  title: string;
  description?: string;
  confirmLabel?: string;
  cancelLabel?: string;
  /** Skip the extra "Подтвердите ещё раз" step (used for non-destructive prompts). */
  singleStep?: boolean;
};

type ConfirmFn = (options: ConfirmOptions) => Promise<boolean>;

const ConfirmContext = createContext<ConfirmFn>(() => Promise.resolve(false));

export function useConfirm() {
  return useContext(ConfirmContext);
}

export function ConfirmProvider({ children }: { children: React.ReactNode }) {
  const [pending, setPending] = useState<{
    options: ConfirmOptions;
    resolve: (value: boolean) => void;
  } | null>(null);

  const confirm = useCallback<ConfirmFn>(
    (options) =>
      new Promise<boolean>((resolve) => {
        setPending({ options, resolve });
      }),
    [],
  );

  function settle(value: boolean) {
    pending?.resolve(value);
    setPending(null);
  }

  return (
    <ConfirmContext.Provider value={confirm}>
      {children}
      {pending && (
        <ConfirmModal
          options={pending.options}
          onCancel={() => settle(false)}
          onConfirm={() => settle(true)}
        />
      )}
    </ConfirmContext.Provider>
  );
}

function ConfirmModal({
  options,
  onCancel,
  onConfirm,
}: {
  options: ConfirmOptions;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const [step, setStep] = useState<"ask" | "confirm">("ask");

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") onCancel();
    }
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [onCancel]);

  const cancelLabel = options.cancelLabel ?? "Отмена";
  const confirmLabel = options.confirmLabel ?? "Удалить";
  const isFinal = options.singleStep || step === "confirm";

  return (
    <motion.div
      className="scrim fixed inset-0 z-[70] flex items-center justify-center p-4"
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      onClick={onCancel}
      role="dialog"
      aria-modal="true"
      aria-label={options.title}
    >
      <motion.div
        onClick={(e) => e.stopPropagation()}
        className="panel w-full max-w-sm rounded-3xl border border-white/10 p-6 shadow-2xl backdrop-blur-xl"
        initial={{ opacity: 0, scale: 0.96, y: 8 }}
        animate={{ opacity: 1, scale: 1, y: 0 }}
        transition={{ duration: 0.18, ease: [0.22, 1, 0.36, 1] }}
      >
        <div className="flex flex-col items-center text-center">
          <div className="flex h-12 w-12 items-center justify-center rounded-full bg-red-500/15 text-red-500">
            {options.singleStep ? (
              <svg viewBox="0 0 24 24" className="h-6 w-6" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                <path d="M12 9v4M12 17h.01M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0Z" />
              </svg>
            ) : (
              <svg viewBox="0 0 24 24" className="h-6 w-6" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                <path d="M3 6h18M8 6V4h8v2M6 6l1 14h10l1-14M10 11v6M14 11v6" />
              </svg>
            )}
          </div>
          <h2 className="mt-4 text-lg font-semibold text-white/95">{options.title}</h2>
          <p className="mt-1 text-sm text-white/60">
            {isFinal && !options.singleStep
              ? "Подтвердите удаление ещё раз — отменить будет нельзя."
              : options.description ?? "Это действие нельзя отменить."}
          </p>
        </div>

        <div className="mt-6 flex gap-2">
          {!isFinal ? (
            <>
              <button
                type="button"
                onClick={onCancel}
                className="flex-1 rounded-xl border border-white/15 px-4 py-2.5 text-sm text-white/85 transition hover:bg-white/5"
              >
                {cancelLabel}
              </button>
              <button
                type="button"
                autoFocus
                onClick={() => setStep("confirm")}
                className="accent-solid flex-1 rounded-xl px-4 py-2.5 text-sm font-semibold transition"
              >
                Продолжить
              </button>
            </>
          ) : (
            <>
              <button
                type="button"
                onClick={() => (options.singleStep ? onCancel() : setStep("ask"))}
                className="flex-1 rounded-xl border border-white/15 px-4 py-2.5 text-sm text-white/85 transition hover:bg-white/5"
              >
                {options.singleStep ? cancelLabel : "Назад"}
              </button>
              <button
                type="button"
                autoFocus
                onClick={onConfirm}
                className={`flex-1 rounded-xl px-4 py-2.5 text-sm font-semibold transition ${
                  options.singleStep ? "accent-solid" : "bg-red-600 text-[#fff] hover:bg-red-500"
                }`}
              >
                {confirmLabel}
              </button>
            </>
          )}
        </div>
      </motion.div>
    </motion.div>
  );
}

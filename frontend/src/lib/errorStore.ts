import { api } from "./api";

export type ErrorSource = "render" | "error" | "promise";

export interface AppError {
  message: string;
  detail: string;
  source: ErrorSource;
  at: number;
}

let current: AppError | null = null;
const listeners = new Set<() => void>();

function emit() {
  for (const listener of listeners) listener();
}

export function reportError(error: unknown, source: ErrorSource): AppError {
  const message =
    error instanceof Error
      ? error.message
      : typeof error === "string"
        ? error
        : "Unknown error";
  const detail = (() => {
    if (error instanceof Error && error.stack) return error.stack;
    if (typeof error === "object" && error !== null) {
      try {
        return JSON.stringify(error);
      } catch {
        return String(error);
      }
    }
    return String(error ?? "");
  })();

  current = { message, detail, source, at: Date.now() };
  console.error(`[Daystack] ${source} error:`, error);
  emit();

  if (typeof window !== "undefined") {
    api
      .logClientError(`${source}: ${message}`, detail)
      .catch(() => undefined);
  }
  return current;
}

export function getAppError(): AppError | null {
  return current;
}

export function clearError() {
  if (!current) return;
  current = null;
  emit();
}

export function subscribeAppErrors(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/** Installs window-level handlers for uncaught errors and promise rejections. */
export function installGlobalErrorHandlers(): () => void {
  if (typeof window === "undefined") return () => undefined;

  const onError = (event: ErrorEvent) => {
    reportError(event.error ?? event.message, "error");
  };
  const onRejection = (event: PromiseRejectionEvent) => {
    event.preventDefault();
    reportError(event.reason, "promise");
  };

  window.addEventListener("error", onError);
  window.addEventListener("unhandledrejection", onRejection);
  return () => {
    window.removeEventListener("error", onError);
    window.removeEventListener("unhandledrejection", onRejection);
  };
}

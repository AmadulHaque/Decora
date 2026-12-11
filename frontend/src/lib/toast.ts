export type ToastTone = "success" | "error" | "info";

export interface ToastAction {
  label: string;
  onClick: () => void;
}

export interface ToastRecord {
  id: number;
  message: string;
  tone: ToastTone;
  duration: number;
  action?: ToastAction;
  leaving: boolean;
}

export interface ToastOptions {
  tone?: ToastTone;
  duration?: number;
  action?: ToastAction;
}

let nextId = 1;
let toasts: ToastRecord[] = [];
const listeners = new Set<() => void>();

function emit() {
  for (const listener of listeners) listener();
}

function remove(id: number) {
  toasts = toasts.filter((t) => t.id !== id);
  emit();
}

export function toast(message: string, options: ToastOptions = {}): number {
  const record: ToastRecord = {
    id: nextId++,
    message,
    tone: options.tone ?? "success",
    duration: options.duration ?? 4200,
    action: options.action,
    leaving: false,
  };
  toasts = [...toasts, record];
  emit();
  if (record.duration > 0) {
    window.setTimeout(() => dismissToast(record.id), record.duration);
  }
  return record.id;
}

export function dismissToast(id: number) {
  const found = toasts.find((t) => t.id === id);
  if (!found || found.leaving) return;
  toasts = toasts.map((t) => (t.id === id ? { ...t, leaving: true } : t));
  emit();
  const reduced =
    typeof window !== "undefined" &&
    window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
  window.setTimeout(() => remove(id), reduced ? 0 : 180);
}

export function getToasts(): ToastRecord[] {
  return toasts;
}

export function subscribeToasts(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

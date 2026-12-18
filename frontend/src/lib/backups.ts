import type {
  BackupJob,
  BackupProgress,
  BackupRun,
  BackupScheduleKind,
} from "./types";

const WEEKDAYS = [
  "Sunday",
  "Monday",
  "Tuesday",
  "Wednesday",
  "Thursday",
  "Friday",
  "Saturday",
];

const ENGINE_LABELS: Record<string, string> = {
  postgresql: "PostgreSQL",
  mysql: "MySQL / MariaDB",
  mongodb: "MongoDB",
  redis: "Redis",
};

export function engineLabel(engine?: string): string {
  const key = (engine || "").toLowerCase();
  if (key === "postgres") return "PostgreSQL";
  if (key === "mariadb") return "MySQL / MariaDB";
  return ENGINE_LABELS[key] ?? (engine || "Database");
}

export function weekdayLabel(value: number): string {
  return WEEKDAYS[value] ?? WEEKDAYS[0];
}

export function scheduleLabel(job: {
  scheduleKind: BackupScheduleKind | string;
  scheduleTime?: string;
  scheduleWeekday?: number;
}): string {
  switch (job.scheduleKind) {
    case "daily":
      return `Daily at ${job.scheduleTime || "02:00"}`;
    case "weekly":
      return `Weekly on ${weekdayLabel(job.scheduleWeekday ?? 0)} at ${job.scheduleTime || "02:00"}`;
    default:
      return "Manual only";
  }
}

export function storageModeFor(job: BackupJob): "local" | "remote" | "both" {
  const local = Boolean(job.targetLocalDir);
  const remote = Boolean(job.targetRemoteDir);
  if (local && remote) return "both";
  if (remote) return "remote";
  return "local";
}

export function destinationFor(job: BackupJob): string {
  if (job.destination) return job.destination;
  const local = Boolean(job.targetLocalDir);
  const remote = Boolean(job.targetRemoteDir);
  if (local && remote) return "both";
  if (remote) return "server";
  return "local";
}

export function storageTargetLabel(job: BackupJob): string {
  const destination = destinationFor(job);
  if (destination === "s3") {
    const bucket = job.s3Bucket || "bucket";
    const prefix = (job.s3Prefix || "").replace(/^\/+|\/+$/g, "");
    return `S3 · ${bucket}${prefix ? `/${prefix}` : ""}`;
  }
  if (destination === "google_drive") return "Google Drive";
  if (destination === "server") return "Same server folder";
  if (destination === "both") return "This computer + server";
  return "Local download";
}

export function jobSourceLabel(job: BackupJob): string {
  const server = job.serverName || "Server";
  if (job.type === "database" && job.databaseRef) {
    const db = job.databaseRef.database || "database";
    const engine = engineLabel(job.databaseRef.engine);
    return `${server} → ${engine} · ${db}`;
  }
  return `${server} → ${job.sourcePath || "folder"}`;
}

export function retentionLabel(job: BackupJob): string {
  const parts: string[] = [];
  if (job.keepLastN > 0) parts.push(`keep last ${job.keepLastN}`);
  if (job.keepDays > 0) parts.push(`keep ${job.keepDays} days`);
  return parts.length > 0 ? parts.join(" · ") : "Keep all";
}

export function runStatusLabel(status?: string): string {
  switch (status) {
    case "running":
      return "Running";
    case "success":
      return "Success";
    case "failed":
      return "Failed";
    case "cancelled":
      return "Cancelled";
    default:
      return "Never run";
  }
}

export function runStatusTone(status?: string): "ok" | "warn" | "danger" | "muted" | "info" {
  switch (status) {
    case "success":
      return "ok";
    case "failed":
      return "danger";
    case "running":
      return "info";
    case "cancelled":
      return "warn";
    default:
      return "muted";
  }
}

export function triggerLabel(trigger?: string): string {
  switch (trigger) {
    case "manual":
      return "Manual";
    case "scheduled":
      return "Scheduled";
    case "missed-catchup":
      return "Missed catch-up";
    case "restore-safety":
      return "Safety before restore";
    default:
      return trigger || "Manual";
  }
}

export function formatBytesHuman(size?: number): string {
  const value = Number(size) || 0;
  if (value < 1024) return `${value} B`;
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`;
  if (value < 1024 * 1024 * 1024) return `${(value / (1024 * 1024)).toFixed(1)} MB`;
  return `${(value / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

export function formatDurationMs(ms?: number): string {
  const value = Math.max(0, Number(ms) || 0);
  if (value < 1000) return `${value} ms`;
  const seconds = value / 1000;
  if (seconds < 60) return `${seconds.toFixed(seconds < 10 ? 1 : 0)} s`;
  const minutes = Math.floor(seconds / 60);
  const rest = Math.round(seconds % 60);
  return `${minutes}m ${rest}s`;
}

export function formatDateTime(value?: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString(undefined, {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function formatDateClock(value?: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString(undefined, {
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function formatRelativeTime(value?: string, now: Date = new Date()): string {
  if (!value) return "never";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  const diff = Math.max(0, now.getTime() - date.getTime());
  const minutes = Math.floor(diff / 60000);
  if (minutes < 1) return "just now";
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  return `${days}d ago`;
}

export function looksProductionTarget(serverName?: string, database?: string): boolean {
  const text = `${serverName || ""} ${database || ""}`.toLowerCase();
  return text.includes("prod") || text.includes("production") || text.includes("live");
}

export function progressPercent(done?: number, total?: number): number {
  if (!total || total <= 0) return 0;
  return Math.max(0, Math.min(100, Math.round(((done || 0) / total) * 100)));
}

export function runFileName(run: BackupRun): string {
  if (run.fileName) return run.fileName;
  const source = run.localPath || run.remotePath || "";
  const parts = source.split(/[\\/]/);
  return parts[parts.length - 1] || "No file";
}

export function runProgressLabel(run: BackupRun): string {
  if (run.status === "running") return "Running";
  if (run.status === "success") return "Success";
  if (run.status === "failed") return "Failed";
  if (run.status === "cancelled") return "Cancelled";
  return "Never run";
}

export function phaseLabel(phase?: string): string {
  switch (phase) {
    case "queued":
      return "Queued";
    case "prepare":
      return "Preparing";
    case "safety":
      return "Safety backup";
    case "dump":
      return "Backing up";
    case "checksum":
      return "Verifying";
    case "download":
      return "Downloading";
    case "upload":
      return "Uploading";
    case "verify":
      return "Testing backup";
    case "move":
      return "Saving";
    case "restore":
      return "Restoring";
    case "done":
      return "Done";
    case "failed":
      return "Failed";
    case "cancelled":
      return "Cancelled";
    default:
      return phase || "Running";
  }
}

export function backupProgressText(
  progress?: BackupProgress | null,
  fallback = "Running",
): string {
  if (!progress) return fallback;
  const base = phaseLabel(progress.phase);
  const total = progress.bytesTotal ?? progress.total ?? 0;
  const done = progress.bytesDone ?? progress.done ?? 0;
  if (total > 0) return `${base} ${progressPercent(done, total)}%`;
  if (progress.message) return progress.message;
  return base;
}

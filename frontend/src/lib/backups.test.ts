import { describe, expect, it } from "vitest";
import {
  engineLabel,
  formatBytesHuman,
  formatDurationMs,
  formatRelativeTime,
  jobSourceLabel,
  looksProductionTarget,
  progressPercent,
  retentionLabel,
  runStatusLabel,
  runStatusTone,
  scheduleLabel,
  storageTargetLabel,
  triggerLabel,
  weekdayLabel,
} from "./backups";
import type { BackupJob, BackupRun } from "./types";

const baseJob: BackupJob = {
  id: "job-1",
  name: "PostgreSQL nightly",
  type: "database",
  serverId: "srv-1",
  serverName: "Production VPS",
  databaseRef: { databaseId: "db-1", engine: "postgresql", database: "appdb" },
  scheduleKind: "daily",
  scheduleTime: "02:30",
  scheduleWeekday: 0,
  targetLocalDir: "/backups",
  targetRemoteDir: "/var/backups/decora",
  keepLastN: 7,
  keepDays: 30,
  compression: true,
  enabled: true,
  overdue: false,
  lastFailed: false,
  createdAt: "2026-12-17T00:00:00Z",
  updatedAt: "2026-12-17T00:00:00Z",
};

describe("backups helpers", () => {
  it("formats engine, weekday, schedule and source labels", () => {
    expect(engineLabel("postgresql")).toBe("PostgreSQL");
    expect(engineLabel("mysql")).toBe("MySQL / MariaDB");
    expect(engineLabel("mongodb")).toBe("MongoDB");
    expect(engineLabel("redis")).toBe("Redis");
    expect(weekdayLabel(0)).toBe("Sunday");
    expect(weekdayLabel(6)).toBe("Saturday");
    expect(scheduleLabel({ scheduleKind: "manual" })).toBe("Manual only");
    expect(scheduleLabel({ scheduleKind: "daily", scheduleTime: "02:30" })).toBe("Daily at 02:30");
    expect(
      scheduleLabel({ scheduleKind: "weekly", scheduleTime: "03:15", scheduleWeekday: 3 }),
    ).toBe("Weekly on Wednesday at 03:15");
    expect(jobSourceLabel(baseJob)).toBe("Production VPS → PostgreSQL · appdb");
    expect(
      jobSourceLabel({
        ...baseJob,
        type: "files",
        databaseRef: undefined,
        sourcePath: "/var/www/app/storage",
      }),
    ).toBe("Production VPS → /var/www/app/storage");
  });

  it("derives destination and retention summaries", () => {
    expect(storageTargetLabel(baseJob)).toBe("This computer + server");
    expect(storageTargetLabel({ ...baseJob, targetRemoteDir: "" })).toBe("Local download");
    expect(storageTargetLabel({ ...baseJob, targetLocalDir: "" })).toBe("Same server folder");
    expect(storageTargetLabel({ ...baseJob, destination: "s3", s3Bucket: "bkt", s3Prefix: "decora" })).toBe(
      "S3 · bkt/decora",
    );
    expect(storageTargetLabel({ ...baseJob, destination: "google_drive" })).toBe("Google Drive");
    expect(storageTargetLabel({ ...baseJob, destination: "local" })).toBe("Local download");
    expect(retentionLabel(baseJob)).toBe("keep last 7 · keep 30 days");
    expect(retentionLabel({ ...baseJob, keepLastN: 0, keepDays: 0 })).toBe("Keep all");
    expect(retentionLabel({ ...baseJob, keepDays: 0 })).toBe("keep last 7");
  });

  it("maps statuses, tones and triggers", () => {
    expect(runStatusLabel("success")).toBe("Success");
    expect(runStatusLabel(undefined)).toBe("Never run");
    expect(runStatusTone("failed")).toBe("danger");
    expect(runStatusTone("running")).toBe("info");
    expect(runStatusTone("cancelled")).toBe("warn");
    expect(runStatusTone("success")).toBe("ok");
    expect(triggerLabel("restore-safety")).toBe("Safety before restore");
    expect(triggerLabel("missed-catchup")).toBe("Missed catch-up");
  });

  it("formats sizes, durations, relative times and progress", () => {
    expect(formatBytesHuman(0)).toBe("0 B");
    expect(formatBytesHuman(2048)).toBe("2.0 KB");
    expect(formatBytesHuman(1024 * 1024 * 5)).toBe("5.0 MB");
    expect(formatDurationMs(450)).toBe("450 ms");
    expect(formatDurationMs(1500)).toBe("1.5 s");
    expect(formatDurationMs(125000)).toBe("2m 5s");
    const now = new Date("2026-12-17T12:00:00Z");
    expect(formatRelativeTime("2026-12-17T11:58:00Z", now)).toBe("2m ago");
    expect(formatRelativeTime("2026-12-17T10:00:00Z", now)).toBe("2h ago");
    expect(formatRelativeTime("2026-12-15T12:00:00Z", now)).toBe("2d ago");
    expect(formatRelativeTime("", now)).toBe("never");
    expect(progressPercent(50, 200)).toBe(25);
    expect(progressPercent(1, 0)).toBe(0);
  });

  it("detects production-looking targets and extracts run file names", () => {
    expect(looksProductionTarget("Production VPS", "appdb")).toBe(true);
    expect(looksProductionTarget("Staging", "restore_test")).toBe(false);
    expect(looksProductionTarget("Staging", "live_db")).toBe(true);
    const run: BackupRun = {
      id: "r1",
      trigger: "manual",
      status: "success",
      startedAt: "2026-12-17T00:00:00Z",
      durationMs: 1000,
      sizeBytes: 100,
      verified: true,
      createdByApp: true,
      fileName: "backup-pg-20261217.dump",
    };
    expect(run.fileName).toBe("backup-pg-20261217.dump");
  });
});

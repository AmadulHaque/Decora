import { useCallback, useEffect, useRef, useState } from "react";
import { EventsOn } from "../../wailsjs/runtime/runtime";
import { api, errorMessage } from "../lib/api";
import { formatBytesHuman, runFileName } from "../lib/backups";
import { useCachedQuery } from "../lib/cache";
import { toast } from "../lib/toast";
import type {
  BackupHistoryResult,
  BackupJob,
  BackupMissedDue,
  BackupProgress,
  BackupRestore,
  BackupRun,
  BackupsSummary,
  DatabaseRecord,
  ServerRecord,
  SettingsMap,
} from "../lib/types";
import BackupJobForm from "../components/BackupJobForm";
import BackupRetentionDialog from "../components/BackupRetentionDialog";
import BackupRestoreDialog from "../components/BackupRestoreDialog";
import ConfirmDialog from "../components/ConfirmDialog";
import BackupJobsList from "./backups/BackupJobsList";
import BackupHistory from "./backups/BackupHistory";

const HISTORY_LIMIT = 50;

export default function BackupsTab(props: {
  refreshKey: number;
  settings: SettingsMap;
  servers: ServerRecord[];
  databases: DatabaseRecord[];
  onDataChanged: () => void;
  embedded?: boolean;
  serverId?: string;
}) {
  const [view, setView] = useState<"jobs" | "history">("jobs");
  const [tick, setTick] = useState(0);
  const [jobFormOpen, setJobFormOpen] = useState(false);
  const [editingJob, setEditingJob] = useState<BackupJob | undefined>();
  const [retentionJob, setRetentionJob] = useState<BackupJob | null>(null);
  const [restoreRun, setRestoreRun] = useState<BackupRun | null>(null);
  const [pendingDelete, setPendingDelete] = useState<BackupRun | null>(null);
  const [progressByRun, setProgressByRun] = useState<Record<string, BackupProgress>>({});
  const [downloadingId, setDownloadingId] = useState<string | undefined>();
  const [actionError, setActionError] = useState("");

  const [searchInput, setSearchInput] = useState("");
  const [search, setSearch] = useState("");
  const [historyJobId, setHistoryJobId] = useState("");
  const [historyServerId, setHistoryServerId] = useState("");
  const [historyStatus, setHistoryStatus] = useState("");
  const [historyFrom, setHistoryFrom] = useState("");
  const [historyTo, setHistoryTo] = useState("");
  const [offset, setOffset] = useState(0);
  const finishedRuns = useRef<Set<string>>(new Set());

  const refreshKey = props.refreshKey + tick;

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(searchInput.trim());
      setOffset(0);
    }, 220);
    return () => window.clearTimeout(timer);
  }, [searchInput]);

  const jobsQuery = useCachedQuery<BackupJob[]>(
    "backups:jobs",
    () => api.getBackupJobs(),
    refreshKey,
  );
  const summaryQuery = useCachedQuery<BackupsSummary>(
    "backups:summary",
    () => api.getBackupsSummary(),
    refreshKey,
  );
  const missedQuery = useCachedQuery<BackupMissedDue[]>(
    "backups:missed",
    () => api.getMissedBackupJobs(),
    refreshKey,
  );
  const historyEnabled = view === "history";
  const effectiveServerId = props.serverId || "";
  const filterKey = `${search}|${historyJobId}|${effectiveServerId || historyServerId}|${historyStatus}|${historyFrom}|${historyTo}|${offset}`;
  const historyQuery = useCachedQuery<BackupHistoryResult>(
    `backups:history:${props.serverId ? `server:${props.serverId}:` : ""}${filterKey}`,
    () =>
      api.getBackupHistory({
        search: search || undefined,
        jobId: historyJobId || undefined,
        serverId: effectiveServerId || historyServerId || undefined,
        status: historyStatus || undefined,
        from: historyFrom || undefined,
        to: historyTo || undefined,
        limit: HISTORY_LIMIT,
        offset,
      }),
    refreshKey,
    historyEnabled,
  );
  const restoresQuery = useCachedQuery<BackupRestore[]>(
    "backups:restores:all",
    () => api.listBackupRestores(""),
    refreshKey,
    historyEnabled,
  );

  const bump = useCallback(() => {
    setTick((value) => value + 1);
    props.onDataChanged();
  }, [props.onDataChanged]);

  useEffect(() => {
    const offProgress = EventsOn("backups:progress", (payload: unknown) => {
      const p = payload as BackupProgress;
      const key = p?.runId || p?.restoreId;
      if (!key) return;
      setProgressByRun((prev) => ({ ...prev, [key]: p }));
    });
    const offRun = EventsOn("backups:run", (payload: unknown) => {
      const run = payload as BackupRun;
      if (!run?.id) return;
      bump();
      if (run.status === "running" || finishedRuns.current.has(run.id)) return;
      finishedRuns.current.add(run.id);
      const name = run.jobName || "Backup";
      if (run.status === "failed") {
        toast(`${name} failed: ${run.errorMessage || "see history"}`, { tone: "error" });
      } else if (run.status === "cancelled") {
        toast(`${name} cancelled`, { tone: "info" });
      } else if (run.status === "success" && run.trigger === "manual") {
        toast(`Backup finished · ${name} · ${formatBytesHuman(run.sizeBytes)}`);
      }
    });
    const offRetention = EventsOn("backups:retention", (payload: unknown) => {
      const data = payload as {
        result?: { failed?: unknown[]; removed?: unknown[] };
      };
      bump();
      const failed = data?.result?.failed?.length ?? 0;
      if (failed > 0) {
        toast(`${failed} old backup${failed === 1 ? "" : "s"} could not be removed`, {
          tone: "error",
        });
      }
    });
    const offAlert = EventsOn("backups:alert", (payload: unknown) => {
      const data = payload as { kind?: string; jobName?: string; message?: string };
      bump();
      if (data?.kind === "overdue") {
        toast(data.message || `Backup overdue: ${data.jobName || "job"}`, { tone: "error" });
      }
    });
    const offRestore = EventsOn("backups:restore", (payload: unknown) => {
      if (payload) bump();
    });
    return () => {
      if (typeof offProgress === "function") offProgress();
      if (typeof offRun === "function") offRun();
      if (typeof offRetention === "function") offRetention();
      if (typeof offAlert === "function") offAlert();
      if (typeof offRestore === "function") offRestore();
    };
  }, [bump]);

  async function startRun(job: BackupJob) {
    setActionError("");
    try {
      const run = await api.runBackupJob(job.id);
      finishedRuns.current.delete(run.id);
      setProgressByRun((prev) => ({
        ...prev,
        [run.id]: { runId: run.id, jobId: job.id, phase: "queued", message: "Starting" },
      }));
      bump();
    } catch (e) {
      const message = errorMessage(e);
      setActionError(message);
      toast(message, { tone: "error" });
    }
  }

  async function cancelRun(runId: string) {
    setActionError("");
    try {
      await api.cancelBackupRun(runId);
    } catch (e) {
      const message = errorMessage(e);
      setActionError(message);
      toast(message, { tone: "error" });
    }
  }

  async function toggleJob(job: BackupJob, enabled: boolean) {
    setActionError("");
    try {
      await api.setBackupJobEnabled(job.id, enabled);
      toast(enabled ? `Enabled “${job.name}”` : `Paused “${job.name}”`);
      bump();
    } catch (e) {
      const message = errorMessage(e);
      setActionError(message);
      toast(message, { tone: "error" });
    }
  }

  async function runAllDue() {
    setActionError("");
    try {
      const runs = props.serverId
        ? await Promise.all(
            (missedQuery.data ?? [])
              .filter((item) => item.serverId === props.serverId)
              .map((item) => api.runBackupJob(item.jobId)),
          )
        : await api.runAllDueBackups();
      if (runs.length === 0) {
        toast("No backups are due.", { tone: "info" });
      } else {
        toast(`Started ${runs.length} due backup${runs.length === 1 ? "" : "s"}`);
        setProgressByRun((prev) => {
          const next = { ...prev };
          for (const run of runs) {
            finishedRuns.current.delete(run.id);
            next[run.id] = { runId: run.id, jobId: run.jobId, phase: "queued", message: "Starting" };
          }
          return next;
        });
      }
      bump();
    } catch (e) {
      const message = errorMessage(e);
      setActionError(message);
      toast(message, { tone: "error" });
    }
  }

  function openHistory(jobId?: string) {
    setView("history");
    setHistoryJobId(jobId || "");
    setOffset(0);
    setActionError("");
  }

  function resetFilters() {
    setSearchInput("");
    setSearch("");
    setHistoryJobId("");
    setHistoryServerId("");
    setHistoryStatus("");
    setHistoryFrom("");
    setHistoryTo("");
    setOffset(0);
  }

  async function download(run: BackupRun) {
    setDownloadingId(run.id);
    setActionError("");
    try {
      const updated = await api.downloadBackupRun(run.id);
      toast(`Downloaded to ${updated.localPath || "this computer"}`);
      bump();
    } catch (e) {
      const message = errorMessage(e);
      setActionError(message);
      toast(message, { tone: "error" });
    } finally {
      setDownloadingId(undefined);
    }
  }

  async function reveal(run: BackupRun) {
    setActionError("");
    try {
      await api.revealBackupRun(run.id);
    } catch (e) {
      const message = errorMessage(e);
      setActionError(message);
      toast(message, { tone: "error" });
    }
  }

  async function deleteRun(run: BackupRun) {
    await api.deleteBackupRun(run.id, true);
    toast(`Deleted ${runFileName(run)}`);
    setPendingDelete(null);
    bump();
  }

  const jobs = (jobsQuery.data ?? []).filter(
    (job) => !props.serverId || job.serverId === props.serverId,
  );
  const missed = (missedQuery.data ?? []).filter(
    (item) => !props.serverId || item.serverId === props.serverId,
  );
  const restores = (restoresQuery.data ?? []).filter(
    (restore) => !props.serverId || restore.targetServerId === props.serverId,
  );
  const summary: BackupsSummary | undefined = props.serverId
    ? {
        totalJobs: jobs.length,
        runningJobs: jobs.filter((job) => job.lastRun?.status === "running").length,
        failedLastJobs: jobs.filter((job) => job.lastFailed).length,
        overdueJobs: jobs.filter((job) => job.overdue).length,
        missedDue: missed.length,
        lastSuccessAt: jobs
          .map((job) => job.lastRun)
          .filter((run): run is BackupRun => Boolean(run && run.status === "success"))
          .sort((a, b) => b.startedAt.localeCompare(a.startedAt))[0]?.startedAt,
        lastSuccessJob: "",
      }
    : summaryQuery.data;
  const error = actionError || (view === "jobs" ? jobsQuery.error : historyQuery.error);
  const toHistoryJob = (value: string) => {
    setHistoryJobId(value);
    setOffset(0);
  };
  const toHistoryServer = (value: string) => {
    setHistoryServerId(value);
    setOffset(0);
  };
  const toHistoryStatus = (value: string) => {
    setHistoryStatus(value);
    setOffset(0);
  };
  const toHistoryFrom = (value: string) => {
    setHistoryFrom(value);
    setOffset(0);
  };
  const toHistoryTo = (value: string) => {
    setHistoryTo(value);
    setOffset(0);
  };

  return (
    <>
      <div className={props.embedded ? "server-backups-embedded svc-page" : undefined}>
        {props.embedded && (
          <div className="svc-subbar server-backups-bar">
            <div className="segmented">
              <button
                type="button"
                className={view === "jobs" ? "active" : ""}
                onClick={() => setView("jobs")}
              >
                Jobs
              </button>
              <button
                type="button"
                className={view === "history" ? "active" : ""}
                onClick={() => openHistory(historyJobId || undefined)}
              >
                History
              </button>
            </div>
            <div className="ws-grow" />
            <span className="proc-summary">
              {jobs.length} {jobs.length === 1 ? "job" : "jobs"}
            </span>
          </div>
        )}
        {view === "jobs" ? (
          <BackupJobsList
            jobs={jobs}
            summary={summary}
            missed={missed}
            loading={jobsQuery.loading}
            error={error}
            progressByRun={progressByRun}
            onNew={() => {
              setEditingJob(undefined);
              setJobFormOpen(true);
            }}
            onOpenHistory={openHistory}
            onRun={(job) => void startRun(job)}
            onCancelRun={(runId) => void cancelRun(runId)}
            onEdit={(job) => {
              setEditingJob(job);
              setJobFormOpen(true);
            }}
            onToggle={(job, enabled) => void toggleJob(job, enabled)}
            onRetention={(job) => setRetentionJob(job)}
            onRunAllDue={() => void runAllDue()}
          />
        ) : (
          <BackupHistory
            jobs={jobs}
            servers={props.serverId ? props.servers.filter((s) => s.id === props.serverId) : props.servers}
            history={historyQuery.data}
            restores={restores}
            loading={historyQuery.loading}
            error={error}
            search={searchInput}
            jobId={historyJobId}
            serverId={props.serverId || historyServerId}
            status={historyStatus}
            from={historyFrom}
            to={historyTo}
            offset={offset}
            limit={HISTORY_LIMIT}
            progressByRun={progressByRun}
            downloadingId={downloadingId}
            onSearch={setSearchInput}
            onJob={toHistoryJob}
            onServer={toHistoryServer}
            onStatus={toHistoryStatus}
            onFrom={toHistoryFrom}
            onTo={toHistoryTo}
            onReset={resetFilters}
            onOffset={setOffset}
            onBack={() => setView("jobs")}
            onDownload={(run) => void download(run)}
            onReveal={(run) => void reveal(run)}
            onRestore={(run) => setRestoreRun(run)}
            onDelete={(run) => setPendingDelete(run)}
          />
        )}
      </div>

      {jobFormOpen && (
        <BackupJobForm
          editing={editingJob}
          servers={props.servers}
          databases={props.databases}
          defaultLocalDir={props.settings.backups_local_dir || ""}
          lockedServerId={props.serverId}
          onClose={() => {
            setJobFormOpen(false);
            setEditingJob(undefined);
          }}
          onSaved={(job) => {
            setJobFormOpen(false);
            setEditingJob(undefined);
            toast(`Saved “${job.name}”`);
            bump();
          }}
        />
      )}

      {retentionJob && (
        <BackupRetentionDialog
          job={retentionJob}
          onClose={() => setRetentionJob(null)}
          onCleaned={bump}
        />
      )}

      {restoreRun && (
        <BackupRestoreDialog
          run={restoreRun}
          jobs={jobs}
          servers={props.servers}
          databases={props.databases}
          onClose={() => setRestoreRun(null)}
          onRestored={bump}
        />
      )}

      {pendingDelete && (
        <ConfirmDialog
          title="Delete backup?"
          message={
            <p>
              Delete backup <strong className="mono">{runFileName(pendingDelete)}</strong>? This
              removes the backup from this computer, the server and its cloud destination, and
              removes it from history.
              {pendingDelete.jobName ? ` Job: ${pendingDelete.jobName}.` : ""}
            </p>
          }
          warning="This cannot be undone."
          confirmLabel="Delete backup"
          danger
          onConfirm={() => deleteRun(pendingDelete)}
          onClose={() => setPendingDelete(null)}
        />
      )}
    </>
  );
}

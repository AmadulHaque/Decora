import { useMemo, useState } from "react";
import { ClipboardSetText } from "../../../wailsjs/runtime/runtime";
import { api, errorMessage } from "../../lib/api";
import {
  backupProgressText,
  engineLabel,
  formatBytesHuman,
  formatDateTime,
  formatDurationMs,
  runFileName,
  runStatusLabel,
  runStatusTone,
  triggerLabel,
} from "../../lib/backups";
import { toast } from "../../lib/toast";
import type {
  BackupArchiveTestResult,
  BackupHistoryResult,
  BackupJob,
  BackupProgress,
  BackupRestore,
  BackupRun,
  ServerRecord,
} from "../../lib/types";
import { Icon, Spinner } from "../../components/ui";

function dotFor(tone: string): string {
  if (tone === "ok") return "";
  if (tone === "warn") return "warn";
  if (tone === "danger") return "error";
  if (tone === "info") return "warn";
  return "off";
}

async function copyPath(value: string) {
  try {
    const ok = await ClipboardSetText(value);
    if (ok !== false) {
      toast("Path copied");
      return;
    }
  } catch {
    // fall through
  }
  try {
    await navigator.clipboard.writeText(value);
    toast("Path copied");
  } catch {
    toast("Clipboard is not available", { tone: "error" });
  }
}

export default function BackupHistory(props: {
  jobs: BackupJob[];
  servers: ServerRecord[];
  history?: BackupHistoryResult;
  restores: BackupRestore[];
  loading: boolean;
  error: string;
  search: string;
  jobId: string;
  serverId: string;
  status: string;
  from: string;
  to: string;
  offset: number;
  limit: number;
  progressByRun: Record<string, BackupProgress>;
  downloadingId?: string;
  onSearch: (value: string) => void;
  onJob: (value: string) => void;
  onServer: (value: string) => void;
  onStatus: (value: string) => void;
  onFrom: (value: string) => void;
  onTo: (value: string) => void;
  onReset: () => void;
  onOffset: (offset: number) => void;
  onBack: () => void;
  onDownload: (run: BackupRun) => void;
  onReveal: (run: BackupRun) => void;
  onRestore: (run: BackupRun) => void;
  onDelete: (run: BackupRun) => void;
}) {
  const [tab, setTab] = useState<"runs" | "restores">("runs");
  const [expandedRun, setExpandedRun] = useState<string | null>(null);
  const [expandedRestore, setExpandedRestore] = useState<string | null>(null);
  const [testBusy, setTestBusy] = useState<string | null>(null);
  const [testResults, setTestResults] = useState<Record<string, BackupArchiveTestResult>>({});

  const runs = props.history?.runs ?? [];
  const total = props.history?.total ?? 0;
  const filtered = Boolean(
    props.search.trim() || props.jobId || props.serverId || props.status || props.from || props.to,
  );
  const pageStart = total === 0 ? 0 : props.offset + 1;
  const pageEnd = Math.min(total, props.offset + props.limit);
  const restores = useMemo(() => props.restores, [props.restores]);

  async function testOpen(run: BackupRun) {
    setTestBusy(run.id);
    try {
      const result = await api.testBackupRun(run.id);
      setTestResults((prev) => ({ ...prev, [run.id]: result }));
    } catch (e) {
      setTestResults((prev) => ({
        ...prev,
        [run.id]: { ok: false, message: errorMessage(e) },
      }));
    } finally {
      setTestBusy(null);
    }
  }

  return (
    <div className="scroll-page">
      <div className="page-pad">
        <div className="page-narrow bkp-page">
          <div className="bkp-history-head">
            <div className="bkp-detail-title">
              <button type="button" className="btn ghost small" onClick={props.onBack}>
                <Icon name="chevronLeft" size={13} /> Backups
              </button>
              <span className="bkp-hero-mark">
                <Icon name="list" size={18} />
              </span>
              <div>
                <div className="bkp-detail-name-row">
                  <h2>Backup history</h2>
                  <span className="home-section-count">{total} backups</span>
                </div>
                <div className="bkp-hero-meta">
                  <span>
                    <Icon name="shield" size={12} /> Every run, checksum and restore is recorded here
                  </span>
                </div>
              </div>
            </div>
          </div>

          <div className="bkp-tabs" role="tablist" aria-label="Backup history type">
            <button
              type="button"
              role="tab"
              aria-selected={tab === "runs"}
              className={`bkp-tab ${tab === "runs" ? "active" : ""}`}
              onClick={() => setTab("runs")}
            >
              Backups <span className="home-section-count">{total}</span>
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === "restores"}
              className={`bkp-tab ${tab === "restores" ? "active" : ""}`}
              onClick={() => setTab("restores")}
            >
              Restores <span className="home-section-count">{restores.length}</span>
            </button>
          </div>

          {props.error && <div className="form-error bkp-error">{props.error}</div>}

          {tab === "runs" ? (
            <>
              <div className="bkp-history-filters">
                <div className="filter-search bkp-history-search">
                  <Icon name="search" size={13} />
                  <input
                    aria-label="Search history"
                    placeholder="Search backups"
                    value={props.search}
                    onChange={(e) => props.onSearch(e.target.value)}
                  />
                </div>
                <select
                  aria-label="Filter by job"
                  value={props.jobId}
                  onChange={(e) => props.onJob(e.target.value)}
                >
                  <option value="">All jobs</option>
                  {props.jobs.map((job) => (
                    <option key={job.id} value={job.id}>
                      {job.name}
                    </option>
                  ))}
                </select>
                <select
                  aria-label="Filter by server"
                  value={props.serverId}
                  onChange={(e) => props.onServer(e.target.value)}
                >
                  <option value="">All servers</option>
                  {props.servers.map((server) => (
                    <option key={server.id} value={server.id}>
                      {server.name}
                    </option>
                  ))}
                </select>
                <select
                  aria-label="Filter by status"
                  value={props.status}
                  onChange={(e) => props.onStatus(e.target.value)}
                >
                  <option value="">All statuses</option>
                  <option value="success">Success</option>
                  <option value="failed">Failed</option>
                  <option value="running">Running</option>
                  <option value="cancelled">Cancelled</option>
                </select>
                <input
                  type="date"
                  aria-label="From date"
                  value={props.from}
                  onChange={(e) => props.onFrom(e.target.value)}
                />
                <input
                  type="date"
                  aria-label="To date"
                  value={props.to}
                  onChange={(e) => props.onTo(e.target.value)}
                />
                {filtered && (
                  <button type="button" className="btn ghost small" onClick={props.onReset}>
                    Clear
                  </button>
                )}
              </div>

              {props.loading && !props.history ? (
                <div className="service-card bkp-loading">
                  <Spinner size={14} /> Loading history…
                </div>
              ) : runs.length === 0 ? (
                <div className="service-card bkp-empty-inline">
                  {filtered ? "No backups match these filters." : "No backup history yet."}
                </div>
              ) : (
                <>
                  <div className="service-card bkp-table-card">
                    <div className="bkp-table-wrap">
                      <table className="data-table bkp-table">
                        <thead>
                          <tr>
                            <th aria-label="Expand" />
                            <th>Status</th>
                            <th>Job</th>
                            <th>Server</th>
                            <th>Started</th>
                            <th className="num">Size</th>
                            <th className="num">Duration</th>
                          </tr>
                        </thead>
                        <tbody>
                          {runs.map((run) => {
                            const tone = runStatusTone(run.status);
                            const open = expandedRun === run.id;
                            const progress = props.progressByRun[run.id];
                            const testResult = testResults[run.id];
                            return (
                              <RunRows
                                key={run.id}
                                run={run}
                                tone={tone}
                                open={open}
                                progress={progress}
                                testResult={testResult}
                                testBusy={testBusy === run.id}
                                downloading={props.downloadingId === run.id}
                                onToggle={() => setExpandedRun(open ? null : run.id)}
                                onDownload={() => props.onDownload(run)}
                                onReveal={() => props.onReveal(run)}
                                onRestore={() => props.onRestore(run)}
                                onDelete={() => props.onDelete(run)}
                                onTestOpen={() => void testOpen(run)}
                                onCopy={(value) => void copyPath(value)}
                              />
                            );
                          })}
                        </tbody>
                      </table>
                    </div>
                  </div>
                  <div className="bkp-history-foot">
                    <span className="text-faint text-small">
                      Showing {pageStart}–{pageEnd} of {total}
                    </span>
                    <div className="bkp-pager">
                      <button
                        type="button"
                        className="btn secondary small"
                        disabled={props.offset <= 0}
                        onClick={() => props.onOffset(Math.max(0, props.offset - props.limit))}
                      >
                        <Icon name="chevronLeft" size={12} /> Previous
                      </button>
                      <button
                        type="button"
                        className="btn secondary small"
                        disabled={props.offset + props.limit >= total}
                        onClick={() => props.onOffset(props.offset + props.limit)}
                      >
                        Next <Icon name="chevronRight" size={12} />
                      </button>
                    </div>
                  </div>
                </>
              )}
            </>
          ) : restores.length === 0 ? (
            <div className="service-card bkp-empty-inline">No restores yet.</div>
          ) : (
            <div className="service-card bkp-table-card">
              <div className="bkp-table-wrap">
                <table className="data-table bkp-table">
                  <thead>
                    <tr>
                      <th aria-label="Expand" />
                      <th>Status</th>
                      <th>Source backup</th>
                      <th>Target</th>
                      <th>Engine</th>
                      <th>Started</th>
                      <th>Verified</th>
                      <th>Safety</th>
                    </tr>
                  </thead>
                  <tbody>
                    {restores.map((restore) => {
                      const tone = runStatusTone(restore.status);
                      const open = expandedRestore === restore.id;
                      return (
                        <RestoreRows
                          key={restore.id}
                          restore={restore}
                          tone={tone}
                          open={open}
                          onToggle={() => setExpandedRestore(open ? null : restore.id)}
                        />
                      );
                    })}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function RunRows(props: {
  run: BackupRun;
  tone: string;
  open: boolean;
  progress?: BackupProgress;
  testResult?: BackupArchiveTestResult;
  testBusy: boolean;
  downloading: boolean;
  onToggle: () => void;
  onDownload: () => void;
  onReveal: () => void;
  onRestore: () => void;
  onDelete: () => void;
  onTestOpen: () => void;
  onCopy: (value: string) => void;
}) {
  const run = props.run;
  return (
    <>
      <tr className="clickable bkp-row" onClick={props.onToggle}>
        <td>
          <button
            type="button"
            className="icon-button small bkp-expand"
            aria-label={props.open ? "Collapse backup" : "Expand backup"}
            onClick={(e) => {
              e.stopPropagation();
              props.onToggle();
            }}
          >
            <Icon name={props.open ? "chevronDown" : "chevronRight"} size={14} />
          </button>
        </td>
        <td>
          <span className={`bkp-badge tone-${props.tone}`}>
            <span className={`status-dot ${dotFor(props.tone)}`} />
            {runStatusLabel(run.status)}
          </span>
          {run.status === "running" && props.progress && (
            <div className="bkp-sub">{backupProgressText(props.progress)}</div>
          )}
        </td>
        <td>
          <div className="bkp-row-title">{run.jobName || "Safety backup"}</div>
          <div className="bkp-sub">{triggerLabel(run.trigger)}</div>
        </td>
        <td className="muted">{run.serverName || "—"}</td>
        <td className="muted">{formatDateTime(run.startedAt)}</td>
        <td className="num muted">
          {run.sizeBytes > 0 ? formatBytesHuman(run.sizeBytes) : "—"}
        </td>
        <td className="num muted">
          {run.durationMs > 0 ? formatDurationMs(run.durationMs) : "—"}
        </td>
      </tr>
      {props.open && (
        <tr className="bkp-detail-row">
          <td colSpan={7}>
            <div className="bkp-detail-grid">
              <div className="bkp-detail-kv">
                <span>File</span>
                <strong className="mono">{runFileName(run)}</strong>
              </div>
              <div className="bkp-detail-kv">
                <span>Checksum (SHA-256)</span>
                <strong className="mono bkp-checksum">{run.checksumSha256 || "—"}</strong>
              </div>
              <div className="bkp-detail-kv">
                <span>Verified</span>
                <strong>
                  {run.verified ? (
                    <span className="bkp-badge tone-ok">
                      <span className="status-dot" /> Verified
                    </span>
                  ) : (
                    <span className="bkp-badge tone-muted">Not verified</span>
                  )}
                </strong>
              </div>
              <div className="bkp-detail-kv">
                <span>Trigger</span>
                <strong>
                  {triggerLabel(run.trigger)}
                  {run.scheduledFor ? ` · ${formatDateTime(run.scheduledFor)}` : ""}
                </strong>
              </div>
              <div className="bkp-detail-kv bkp-detail-wide">
                <span>Local file</span>
                <div className="bkp-path-row">
                  <span className="mono bkp-path">{run.localPath || "Not on this computer"}</span>
                  {run.localPath && (
                    <button
                      type="button"
                      className="btn ghost small"
                      onClick={() => props.onCopy(run.localPath || "")}
                    >
                      <Icon name="copy" size={12} /> Copy path
                    </button>
                  )}
                </div>
              </div>
              <div className="bkp-detail-kv bkp-detail-wide">
                <span>Server file</span>
                <div className="bkp-path-row">
                  <span className="mono bkp-path">{run.remotePath || "Not kept on the server"}</span>
                  {run.remotePath && (
                    <button
                      type="button"
                      className="btn ghost small"
                      onClick={() => props.onCopy(run.remotePath || "")}
                    >
                      <Icon name="copy" size={12} /> Copy path
                    </button>
                  )}
                </div>
              </div>
              {run.destinationDetail && (
                <div className="bkp-detail-kv bkp-detail-wide">
                  <span>Destination</span>
                  <div className="bkp-path-row">
                    <span className="mono bkp-path">{run.destinationDetail}</span>
                    <button
                      type="button"
                      className="btn ghost small"
                      onClick={() => props.onCopy(run.destinationDetail || "")}
                    >
                      <Icon name="copy" size={12} /> Copy
                    </button>
                  </div>
                </div>
              )}
              {run.prunedAt && (
                <div className="bkp-detail-kv">
                  <span>Retention</span>
                  <strong>Pruned {formatDateTime(run.prunedAt)}</strong>
                </div>
              )}
              {run.pruneError && (
                <div className="bkp-detail-kv bkp-detail-wide">
                  <span>Retention error</span>
                  <div className="form-error">{run.pruneError}</div>
                </div>
              )}
              {(run.errorMessage || run.errorDetail) && (
                <div className="bkp-detail-kv bkp-detail-wide">
                  <span>Error</span>
                  <div className="form-error">{run.errorMessage || "Backup failed."}</div>
                  {run.errorDetail && (
                    <details className="bkp-error-details">
                      <summary>Show details</summary>
                      <pre>{run.errorDetail}</pre>
                    </details>
                  )}
                </div>
              )}
            </div>
            <div className="bkp-detail-actions">
              {(run.remotePath || run.destinationDetail) && (
                <button
                  type="button"
                  className="btn secondary small"
                  disabled={props.downloading}
                  onClick={props.onDownload}
                >
                  {props.downloading ? <Spinner size={12} /> : <Icon name="download" size={13} />}
                  Download
                </button>
              )}
              {run.localPath && (
                <button type="button" className="btn secondary small" onClick={props.onReveal}>
                  <Icon name="folder" size={13} /> Open folder
                </button>
              )}
              <button
                type="button"
                className="btn secondary small"
                disabled={props.testBusy}
                onClick={props.onTestOpen}
              >
                {props.testBusy ? <Spinner size={12} /> : <Icon name="check" size={13} />}
                Test open
              </button>
              {run.status === "success" && run.verified && (
                <button type="button" className="btn primary small" onClick={props.onRestore}>
                  <Icon name="refresh" size={13} /> Restore
                </button>
              )}
              <div className="bkp-detail-spacer" />
              <button type="button" className="btn danger small" onClick={props.onDelete}>
                <Icon name="trash" size={13} /> Delete
              </button>
            </div>
            {props.testResult && (
              <div className={`bkp-test-result ${props.testResult.ok ? "ok" : "error"}`}>
                <div className="bkp-test-title">
                  <Icon name={props.testResult.ok ? "check" : "warning"} size={13} />
                  {props.testResult.ok ? "Test open passed" : "Test open failed"} ·{" "}
                  {props.testResult.message}
                </div>
                {props.testResult.entries && props.testResult.entries.length > 0 && (
                  <div className="bkp-entry-list mono">
                    {props.testResult.entries.slice(0, 20).map((entry) => (
                      <span key={entry}>{entry}</span>
                    ))}
                    {props.testResult.entries.length > 20 && (
                      <span>+{props.testResult.entries.length - 20} more</span>
                    )}
                  </div>
                )}
              </div>
            )}
          </td>
        </tr>
      )}
    </>
  );
}

function RestoreRows(props: {
  restore: BackupRestore;
  tone: string;
  open: boolean;
  onToggle: () => void;
}) {
  const restore = props.restore;
  return (
    <>
      <tr className="clickable bkp-row" onClick={props.onToggle}>
        <td>
          <button
            type="button"
            className="icon-button small bkp-expand"
            aria-label={props.open ? "Collapse restore" : "Expand restore"}
            onClick={(e) => {
              e.stopPropagation();
              props.onToggle();
            }}
          >
            <Icon name={props.open ? "chevronDown" : "chevronRight"} size={14} />
          </button>
        </td>
        <td>
          <span className={`bkp-badge tone-${props.tone}`}>
            <span className={`status-dot ${dotFor(props.tone)}`} />
            {runStatusLabel(restore.status)}
          </span>
        </td>
        <td>
          <div className="bkp-row-title">{restore.runFileName || "Backup"}</div>
          <div className="bkp-sub">{restore.jobName || "Safety backup"}</div>
        </td>
        <td>
          <div className="bkp-row-title">{restore.targetDatabase}</div>
          <div className="bkp-sub">{restore.targetServerName || "server"}</div>
        </td>
        <td className="muted">{engineLabel(restore.targetEngine)}</td>
        <td className="muted">{formatDateTime(restore.startedAt)}</td>
        <td>
          {restore.verified ? (
            <span className="bkp-badge tone-ok">
              <span className="status-dot" /> Verified
            </span>
          ) : (
            <span className="bkp-badge tone-muted">Not verified</span>
          )}
        </td>
        <td>
          {restore.safetyBackupRunId ? (
            <span className="bkp-badge tone-ok">Taken</span>
          ) : (
            <span className="bkp-badge tone-muted">Off</span>
          )}
        </td>
      </tr>
      {props.open && (
        <tr className="bkp-detail-row">
          <td colSpan={8}>
            <div className="bkp-detail-grid">
              <div className="bkp-detail-kv bkp-detail-wide">
                <span>Result</span>
                <strong>{restore.message || restore.errorMessage || "—"}</strong>
              </div>
              {restore.safetyBackupRunId && (
                <div className="bkp-detail-kv">
                  <span>Safety backup run</span>
                  <strong className="mono">{restore.safetyBackupRunId}</strong>
                </div>
              )}
              <div className="bkp-detail-kv">
                <span>Finished</span>
                <strong>{formatDateTime(restore.finishedAt)}</strong>
              </div>
              {restore.errorDetail && (
                <div className="bkp-detail-kv bkp-detail-wide">
                  <span>Error details</span>
                  <details className="bkp-error-details" open>
                    <summary>Show details</summary>
                    <pre>{restore.errorDetail}</pre>
                  </details>
                </div>
              )}
            </div>
          </td>
        </tr>
      )}
    </>
  );
}

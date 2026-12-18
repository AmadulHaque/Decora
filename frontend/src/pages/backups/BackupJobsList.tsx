import {
  backupProgressText,
  formatBytesHuman,
  formatDateTime,
  formatDurationMs,
  jobSourceLabel,
  retentionLabel,
  runStatusLabel,
  runStatusTone,
  scheduleLabel,
  storageTargetLabel,
} from "../../lib/backups";
import type {
  BackupJob,
  BackupMissedDue,
  BackupProgress,
  BackupsSummary,
} from "../../lib/types";
import { EmptyState, Icon, Spinner } from "../../components/ui";

function dotFor(tone: string): string {
  if (tone === "ok") return "";
  if (tone === "warn") return "warn";
  if (tone === "danger") return "error";
  if (tone === "info") return "warn";
  return "off";
}

export default function BackupJobsList(props: {
  jobs: BackupJob[];
  summary?: BackupsSummary;
  missed: BackupMissedDue[];
  loading: boolean;
  error: string;
  progressByRun: Record<string, BackupProgress>;
  onNew: () => void;
  onOpenHistory: (jobId?: string) => void;
  onRun: (job: BackupJob) => void;
  onCancelRun: (runId: string) => void;
  onEdit: (job: BackupJob) => void;
  onToggle: (job: BackupJob, enabled: boolean) => void;
  onRetention: (job: BackupJob) => void;
  onRunAllDue: () => void;
}) {
  const jobs = props.jobs;
  const summary = props.summary;
  const missed = props.missed;
  const attention = jobs.filter((job) => job.overdue || job.lastFailed);
  const lastSuccess = summary?.lastSuccessAt
    ? `${formatDateTime(summary.lastSuccessAt)}${summary.lastSuccessJob ? ` · ${summary.lastSuccessJob}` : ""}`
    : "No successful backup yet";

  return (
    <div className="scroll-page">
      <div className="page-pad">
        <div className="page-narrow bkp-page">
          <section className="bkp-hero">
            <div className="bkp-hero-main">
              <span className="bkp-hero-mark">
                <Icon name="shield" size={21} />
              </span>
              <div className="bkp-hero-text">
                <div className="bkp-hero-title-row">
                  <h2>Backups</h2>
                  {attention.length > 0 && (
                    <span className="bkp-badge tone-danger">
                      <Icon name="warning" size={11} /> {attention.length} need attention
                    </span>
                  )}
                  {missed.length > 0 && (
                    <span className="bkp-badge tone-warn">
                      <span className="status-dot warn" /> {missed.length} missed
                    </span>
                  )}
                </div>
                <div className="bkp-hero-meta">
                  <span>
                    <Icon name="clock" size={12} /> Last successful backup: {lastSuccess}
                  </span>
                </div>
              </div>
            </div>
            <div className="bkp-hero-stats">
              <div className="bkp-hero-stat">
                <span>Jobs</span>
                <strong>{summary?.totalJobs ?? jobs.length}</strong>
              </div>
              <div className="bkp-hero-stat">
                <span>Running</span>
                <strong className={(summary?.runningJobs ?? 0) > 0 ? "bkp-tone-info" : ""}>
                  {summary?.runningJobs ?? 0}
                </strong>
              </div>
              <div className="bkp-hero-stat">
                <span>Overdue</span>
                <strong className={(summary?.overdueJobs ?? 0) > 0 ? "bkp-tone-warn" : ""}>
                  {summary?.overdueJobs ?? 0}
                </strong>
              </div>
              <div className="bkp-hero-stat">
                <span>Failed</span>
                <strong className={(summary?.failedLastJobs ?? 0) > 0 ? "bkp-tone-danger" : ""}>
                  {summary?.failedLastJobs ?? 0}
                </strong>
              </div>
            </div>
          </section>

          {missed.length > 0 && (
            <section className="bkp-alert-banner missed" aria-label="Missed backups">
              <div className="bkp-alert-main">
                <Icon name="clock" size={15} />
                <div>
                  <strong>
                    {missed.length} {missed.length === 1 ? "backup was" : "backups were"} due while
                    Decora was closed — run now?
                  </strong>
                  <div className="bkp-alert-detail">
                    {missed
                      .slice(0, 4)
                      .map((item) => `${item.jobName} (${formatDateTime(item.scheduledFor)})`)
                      .join(" · ")}
                    {missed.length > 4 ? ` · +${missed.length - 4} more` : ""}
                  </div>
                </div>
              </div>
              <button className="btn primary small" type="button" onClick={props.onRunAllDue}>
                <Icon name="play" size={12} /> Run now
              </button>
            </section>
          )}

          {attention.length > 0 && (
            <section className="bkp-alert-banner danger" aria-label="Backup warnings">
              <div className="bkp-alert-main">
                <Icon name="warning" size={15} />
                <div>
                  <strong>
                    {attention.length} {attention.length === 1 ? "job needs" : "jobs need"} attention
                  </strong>
                  <div className="bkp-alert-list">
                    {attention.map((job) => (
                      <button
                        type="button"
                        className="bkp-alert-row"
                        key={job.id}
                        onClick={() => props.onOpenHistory(job.id)}
                      >
                        <span className={`status-dot ${job.lastFailed ? "error" : "warn"}`} />
                        <span className="bkp-alert-job">{job.name}</span>
                        <span className="bkp-alert-reason">
                          {job.lastFailed
                            ? job.lastRun?.errorMessage || "Last run failed"
                            : job.overdueReason || "Overdue"}
                        </span>
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            </section>
          )}

          <div className="home-section-head bkp-list-head">
            <div className="home-section-title">
              <Icon name="shield" size={15} />
              Backup jobs
              <span className="home-section-count">{jobs.length}</span>
            </div>
            <div className="home-section-actions">
              <button
                type="button"
                className="btn secondary small"
                onClick={() => props.onOpenHistory(undefined)}
              >
                <Icon name="list" size={13} /> History
              </button>
              <button
                type="button"
                className="btn secondary small"
                onClick={props.onRunAllDue}
              >
                <Icon name="play" size={13} /> Run all due
              </button>
              <button type="button" className="btn primary small" onClick={props.onNew}>
                <Icon name="plus" size={13} /> New backup job
              </button>
            </div>
          </div>

          {props.error && <div className="form-error bkp-error">{props.error}</div>}

          {props.loading && !summary ? (
            <div className="service-card bkp-loading">
              <Spinner size={14} /> Loading backups…
            </div>
          ) : jobs.length === 0 ? (
            <div className="service-card bkp-empty-card">
              <EmptyState
                title="Add your first backup job"
                mark={<Icon name="shield" size={20} />}
                action={
                  <button className="btn primary" onClick={props.onNew}>
                    <Icon name="plus" size={13} /> New backup job
                  </button>
                }
              />
            </div>
          ) : (
            <div className="bkp-job-list">
              {jobs.map((job) => (
                <JobCard
                  key={job.id}
                  job={job}
                  progressByRun={props.progressByRun}
                  onRun={props.onRun}
                  onCancelRun={props.onCancelRun}
                  onEdit={props.onEdit}
                  onToggle={props.onToggle}
                  onHistory={props.onOpenHistory}
                  onRetention={props.onRetention}
                />
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function JobCard(props: {
  job: BackupJob;
  progressByRun: Record<string, BackupProgress>;
  onRun: (job: BackupJob) => void;
  onCancelRun: (runId: string) => void;
  onEdit: (job: BackupJob) => void;
  onToggle: (job: BackupJob, enabled: boolean) => void;
  onHistory: (jobId?: string) => void;
  onRetention: (job: BackupJob) => void;
}) {
  const job = props.job;
  const lastRun = job.lastRun;
  const running = lastRun?.status === "running";
  const progress = lastRun ? props.progressByRun[lastRun.id] : undefined;
  const tone = runStatusTone(lastRun?.status);
  const lastText = lastRun
    ? `${runStatusLabel(lastRun.status)} · ${formatDateTime(lastRun.startedAt)}`
    : "Never run";
  const hasRetention = job.keepLastN > 0 || job.keepDays > 0;
  const targets = [
    job.destination === "s3" ? `${job.s3Endpoint || ""} · ${job.s3Bucket || ""}` : "",
    job.destination === "google_drive" ? `Folder: ${job.gdriveFolderId || ""}` : "",
    job.destination === "server" || job.destination === "both"
      ? job.targetRemoteDir
        ? `Server: ${job.targetRemoteDir}`
        : ""
      : "",
    job.destination === "local" || job.destination === "both"
      ? job.targetLocalDir
        ? `This computer: ${job.targetLocalDir}`
        : ""
      : !job.destination
        ? [
            job.targetLocalDir ? `This computer: ${job.targetLocalDir}` : "",
            job.targetRemoteDir ? `Server: ${job.targetRemoteDir}` : "",
          ]
            .filter(Boolean)
            .join(" · ")
        : "",
  ]
    .filter(Boolean)
    .join(" · ");

  return (
    <article className={`bkp-job-card ${job.enabled ? "" : "is-disabled"}`}>
      <div className="bkp-job-head">
        <div className="bkp-job-main">
          <span className="bkp-job-icon">
            <Icon name={job.type === "database" ? "database" : "folder"} size={15} />
          </span>
          <div className="bkp-job-title-wrap">
            <div className="bkp-job-title-row">
              <strong className="bkp-job-name">{job.name}</strong>
              <span className={`bkp-badge tone-${tone}`}>
                <span className={`status-dot ${dotFor(tone)}`} />
                {runStatusLabel(lastRun?.status)}
              </span>
              {job.overdue && (
                <span className="bkp-badge tone-warn">
                  <Icon name="clock" size={11} /> {job.overdueReason || "Overdue"}
                </span>
              )}
              {!job.enabled && <span className="bkp-badge tone-muted">Paused</span>}
            </div>
            <div className="bkp-job-source">{jobSourceLabel(job)}</div>
          </div>
        </div>
        <div className="bkp-job-actions">
          {running && lastRun ? (
            <>
              <span className="bkp-running-pill">
                <Spinner size={12} /> {backupProgressText(progress)}
              </span>
              <button
                type="button"
                className="btn ghost small bkp-cancel"
                onClick={() => props.onCancelRun(lastRun.id)}
              >
                Cancel
              </button>
            </>
          ) : (
            <button
              type="button"
              className="btn secondary small"
              onClick={() => props.onRun(job)}
            >
              <Icon name="play" size={12} /> Run now
            </button>
          )}
          <button
            type="button"
            className="btn secondary small"
            onClick={() => props.onHistory(job.id)}
          >
            <Icon name="list" size={12} /> History
          </button>
          {hasRetention && (
            <button
              type="button"
              className="btn secondary small"
              onClick={() => props.onRetention(job)}
            >
              <Icon name="trash" size={12} /> Clean now
            </button>
          )}
          <button
            type="button"
            className="icon-button small"
            title={`Edit ${job.name}`}
            aria-label={`Edit ${job.name}`}
            onClick={() => props.onEdit(job)}
          >
            <Icon name="edit" size={14} />
          </button>
          <label
            className="switch bkp-job-switch"
            title={job.enabled ? "Pause schedule" : "Enable schedule"}
          >
            <input
              type="checkbox"
              checked={job.enabled}
              aria-label={`Enable ${job.name}`}
              onChange={(e) => props.onToggle(job, e.target.checked)}
            />
            <span />
          </label>
        </div>
      </div>
      <div className="bkp-job-meta-grid">
        <div className="bkp-job-meta">
          <span>Schedule</span>
          <strong>{scheduleLabel(job)}</strong>
          {job.nextDue && <em>Next {formatDateTime(job.nextDue)}</em>}
        </div>
        <div className="bkp-job-meta">
          <span>Last run</span>
          <strong className={`bkp-tone-${tone}`}>{lastText}</strong>
          {lastRun && lastRun.status !== "running" && (
            <em>
              {lastRun.sizeBytes > 0 ? formatBytesHuman(lastRun.sizeBytes) : "No file"}
              {lastRun.durationMs > 0 ? ` · ${formatDurationMs(lastRun.durationMs)}` : ""}
            </em>
          )}
        </div>
        <div className="bkp-job-meta">
          <span>Storage</span>
          <strong>{storageTargetLabel(job)}</strong>
          {targets && <em>{targets}</em>}
        </div>
        <div className="bkp-job-meta">
          <span>Retention</span>
          <strong>{retentionLabel(job)}</strong>
          <em>{job.type === "database" ? "Database dump" : "Files archive"}</em>
        </div>
      </div>
    </article>
  );
}

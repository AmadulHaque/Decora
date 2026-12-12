import { useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import { toast } from "../../lib/toast";
import type { CronJob, CronJobInput, CronStatus } from "../../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";

const PRESETS: { label: string; schedule: string }[] = [
  { label: "Every minute", schedule: "* * * * *" },
  { label: "Every hour", schedule: "0 * * * *" },
  { label: "Every day at 03:00", schedule: "0 3 * * *" },
  { label: "Every week (Sunday 03:00)", schedule: "0 3 * * 0" },
  { label: "Every month (1st at 03:00)", schedule: "0 3 1 * *" },
  { label: "At reboot", schedule: "@reboot" },
  { label: "Custom", schedule: "" },
];

export default function ServerCron(props: { serverId: string; reloadKey?: number }) {
  const [tab, setTab] = useState<"user" | "system">("user");
  const [user, setUser] = useState("root");
  const [status, setStatus] = useState<CronStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const [addOpen, setAddOpen] = useState(false);
  const [variableOpen, setVariableOpen] = useState(false);
  const [rawOpen, setRawOpen] = useState(false);
  const [logsOpen, setLogsOpen] = useState(false);
  const [removeJob, setRemoveJob] = useState<CronJob | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setStatus(await api.cronStatus(props.serverId, user));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [props.serverId, user]);

  useEffect(() => {
    void load();
  }, [load, props.reloadKey]);

  const users = status?.users ?? ["root"];
  const ready = status?.user === user;
  const jobs = ready ? (status?.jobs ?? []) : [];
  const variables = ready ? (status?.variables ?? []) : [];
  const systemFiles = status?.systemFiles ?? [];

  async function deleteJob(job: CronJob) {
    setBusy(`delete:${job.line}`);
    try {
      const result = await api.deleteCronJob(props.serverId, user, job.line, job.commentLine);
      toast(result.message || "Job deleted");
      await load();
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  if (loading && !status) {
    return (
      <div className="svc-page">
        <div className="ws-loading">
          <Spinner size={18} /> Reading cron…
        </div>
      </div>
    );
  }

  return (
    <div className="svc-page">
      <div className="svc-subbar">
        <div className="segmented">
          <button type="button" className={tab === "user" ? "active" : ""} onClick={() => setTab("user")}>
            User crontabs
          </button>
          <button type="button" className={tab === "system" ? "active" : ""} onClick={() => setTab("system")}>
            System cron
          </button>
        </div>
        <div className="ws-grow" />
        <span className={`ws-chip ${status?.active ? "ok" : "off"}`}>
          <span className={`status-dot ${status?.active ? "" : "off"}`} />
          {status?.active ? "cron active" : "cron stopped"}
        </span>
        {status?.timezone && <span className="text-faint text-small">Server time zone: {status.timezone}</span>}
        <button type="button" className="btn ghost small" onClick={() => setLogsOpen(true)}>
          <Icon name="file" size={13} /> Log
        </button>
        <button type="button" className="icon-button" title="Refresh" onClick={() => void load()} disabled={loading}>
          {loading ? <Spinner size={14} /> : <Icon name="refresh" size={15} />}
        </button>
      </div>

      {tab === "user" && (
        <div className="svc-rowbar">
          <label className="svc-inline-field">
            <span>User</span>
            <select className="text-input svc-select" value={user} onChange={(event) => setUser(event.target.value)}>
              {users.map((entry) => (
                <option key={entry} value={entry}>
                  {entry === "root" ? "root (you)" : entry}
                </option>
              ))}
            </select>
          </label>
          <div className="ws-grow" />
          <button type="button" className="btn ghost small" onClick={() => setRawOpen(true)}>
            <Icon name="code" size={13} /> Edit raw
          </button>
          <button type="button" className="btn ghost small" onClick={() => setVariableOpen(true)}>
            <Icon name="plus" size={13} /> Variable
          </button>
          <button type="button" className="btn primary small" onClick={() => setAddOpen(true)}>
            <Icon name="plus" size={13} /> Add job
          </button>
        </div>
      )}

      {error && <div className="form-error">{error}</div>}

      {tab === "user" ? (
        !ready && loading ? (
          <div className="ws-loading">
            <Spinner size={16} /> Reading crontab…
          </div>
        ) : (
        <>
          {variables.length > 0 && (
            <section className="svc-card">
              <div className="svc-card-head">
                <Icon name="code" size={14} />
                <span className="svc-card-title">Variables</span>
                <span className="ws-count">{variables.length}</span>
              </div>
              <div className="svc-list">
                {variables.map((variable) => (
                  <div className="svc-row" key={variable.name}>
                    <div className="svc-row-main">
                      <div className="svc-row-title mono">
                        {variable.name}={variable.value}
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </section>
          )}

          {jobs.length === 0 ? (
            <div className="svc-card svc-empty-large">
              <EmptyState
                title={`No cron jobs for ${user}`}
                hint="Schedule a command to run automatically on this server."
                mark={<Icon name="clock" size={22} />}
                action={
                  <button type="button" className="btn primary" onClick={() => setAddOpen(true)}>
                    <Icon name="plus" size={13} /> Add job
                  </button>
                }
              />
            </div>
          ) : (
            <div className="svc-list">
              {jobs.map((job) => (
                <div className="svc-row" key={job.line}>
                  <div className="svc-row-main">
                    <div className="svc-row-title mono">{job.schedule}</div>
                    <div className="svc-row-meta mono">{job.command}</div>
                    {job.comment && <div className="svc-row-meta">{job.comment}</div>}
                  </div>
                  <div className="svc-row-actions">
                    <button
                      type="button"
                      className="icon-button small danger"
                      title="Delete job"
                      disabled={busy === `delete:${job.line}`}
                      onClick={() => setRemoveJob(job)}
                    >
                      <Icon name="trash" size={14} />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </>
        )
      ) : (
        <>
          {systemFiles.length === 0 ? (
            <div className="svc-card svc-empty-large">
              <EmptyState title="No system cron files found" hint="This server has no /etc/crontab or /etc/cron.d entries." mark={<Icon name="clock" size={22} />} />
            </div>
          ) : (
            systemFiles.map((file) => (
              <section className="ws-section" key={file.path}>
                <div className="ws-section-head">
                  <h3 className="mono">{file.path}</h3>
                </div>
                <pre className="code-block ws-log">{file.content || "(empty)"}</pre>
              </section>
            ))
          )}
        </>
      )}

      {addOpen && (
        <AddJobDialog serverId={props.serverId} user={user} onClose={() => setAddOpen(false)} onSaved={load} />
      )}
      {variableOpen && (
        <VariableDialog serverId={props.serverId} user={user} onClose={() => setVariableOpen(false)} onSaved={load} />
      )}
      {rawOpen && status && (
        <RawDialog serverId={props.serverId} user={user} raw={status.raw} onClose={() => setRawOpen(false)} onSaved={load} />
      )}
      {logsOpen && <LogsDialog serverId={props.serverId} onClose={() => setLogsOpen(false)} />}

      {removeJob && (
        <ConfirmDialog
          title="Delete cron job"
          message={
            <p>
              Remove <span className="mono">{removeJob.schedule} {removeJob.command}</span> from {user}&apos;s
              crontab?
            </p>
          }
          confirmLabel="Delete job"
          danger
          onConfirm={() => deleteJob(removeJob)}
          onClose={() => setRemoveJob(null)}
        />
      )}
    </div>
  );
}

function AddJobDialog(props: { serverId: string; user: string; onClose: () => void; onSaved: () => Promise<void> }) {
  const [preset, setPreset] = useState(PRESETS[2].label);
  const [schedule, setSchedule] = useState(PRESETS[2].schedule);
  const [command, setCommand] = useState("");
  const [comment, setComment] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  function choosePreset(label: string) {
    setPreset(label);
    const found = PRESETS.find((entry) => entry.label === label);
    if (found && found.schedule) setSchedule(found.schedule);
  }

  async function submit() {
    setBusy(true);
    setError("");
    try {
      const input: CronJobInput = { schedule: schedule.trim(), command: command.trim(), comment: comment.trim() };
      const result = await api.addCronJob(props.serverId, props.user, input);
      toast(result.message || "Cron job added");
      await props.onSaved();
      props.onClose();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title={`Add cron job for ${props.user}`}
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button type="button" className="btn primary" onClick={() => void submit()} disabled={busy || command.trim() === ""}>
            {busy && <Spinner size={13} />} Add job
          </button>
        </>
      }
    >
      <label className="field">
        <span>Schedule</span>
        <select value={preset} onChange={(event) => choosePreset(event.target.value)}>
          {PRESETS.map((entry) => (
            <option key={entry.label} value={entry.label}>
              {entry.label}
            </option>
          ))}
        </select>
      </label>
      <label className="field">
        <span>Cron expression</span>
        <input className="text-input mono" value={schedule} onChange={(event) => setSchedule(event.target.value)} />
      </label>
      <label className="field">
        <span>Command</span>
        <textarea
          className="text-input svc-console-input"
          value={command}
          placeholder="/usr/local/bin/backup.sh"
          onChange={(event) => setCommand(event.target.value)}
        />
      </label>
      <label className="field">
        <span>Comment (optional)</span>
        <input className="text-input" value={comment} onChange={(event) => setComment(event.target.value)} />
      </label>
      <div className="form-note">The command runs with the selected user&apos;s environment and working directory.</div>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function VariableDialog(props: { serverId: string; user: string; onClose: () => void; onSaved: () => Promise<void> }) {
  const [name, setName] = useState("");
  const [value, setValue] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit() {
    setBusy(true);
    setError("");
    try {
      const result = await api.addCronVariable(props.serverId, props.user, name.trim(), value.trim());
      toast(result.message || "Variable added");
      await props.onSaved();
      props.onClose();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title="Cron variable"
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button type="button" className="btn primary" onClick={() => void submit()} disabled={busy || name.trim() === ""}>
            {busy && <Spinner size={13} />} Add variable
          </button>
        </>
      }
    >
      <label className="field">
        <span>Name</span>
        <input className="text-input mono" autoFocus value={name} placeholder="MAILTO" onChange={(event) => setName(event.target.value)} />
      </label>
      <label className="field">
        <span>Value</span>
        <input className="text-input mono" value={value} placeholder="admin@example.com" onChange={(event) => setValue(event.target.value)} />
      </label>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function RawDialog(props: {
  serverId: string;
  user: string;
  raw: string;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [raw, setRaw] = useState(props.raw);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit() {
    setBusy(true);
    setError("");
    try {
      const result = await api.saveCronRaw(props.serverId, props.user, raw);
      toast(result.message || "Crontab saved");
      await props.onSaved();
      props.onClose();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title={`Edit crontab for ${props.user}`}
      onClose={props.onClose}
      wide
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button type="button" className="btn primary" onClick={() => void submit()} disabled={busy}>
            {busy && <Spinner size={13} />} Save crontab
          </button>
        </>
      }
    >
      <textarea className="text-input svc-raw-input mono" value={raw} onChange={(event) => setRaw(event.target.value)} />
      <div className="form-note">Saved with crontab -u {props.user} -. Invalid syntax is rejected by cron.</div>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function LogsDialog(props: { serverId: string; onClose: () => void }) {
  const [text, setText] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setText(await api.cronLogs(props.serverId));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [props.serverId]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <Modal
      title="Cron log"
      onClose={props.onClose}
      wide
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose}>
            Close
          </button>
          <button type="button" className="btn secondary" onClick={() => void load()} disabled={loading}>
            {loading ? <Spinner size={13} /> : <Icon name="refresh" size={13} />} Refresh
          </button>
        </>
      }
    >
      {error && <div className="form-error">{error}</div>}
      {loading ? <div className="ws-loading"><Spinner size={16} /> Reading log…</div> : <pre className="code-block ws-log">{text}</pre>}
    </Modal>
  );
}

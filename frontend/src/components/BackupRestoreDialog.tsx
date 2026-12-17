import { useEffect, useRef, useState } from "react";
import { EventsOn } from "../../wailsjs/runtime/runtime";
import { api, errorMessage } from "../lib/api";
import {
  backupProgressText,
  engineLabel,
  formatBytesHuman,
  formatDateTime,
  looksProductionTarget,
  runFileName,
} from "../lib/backups";
import type {
  BackupJob,
  BackupProgress,
  BackupRestore,
  BackupRun,
  DatabaseRecord,
  ServerRecord,
} from "../lib/types";
import { Icon, Modal, Spinner } from "./ui";

export default function BackupRestoreDialog(props: {
  run: BackupRun;
  jobs: BackupJob[];
  servers: ServerRecord[];
  databases: DatabaseRecord[];
  onClose: () => void;
  onRestored: () => void;
}) {
  const sourceJob = props.jobs.find((job) => job.id === props.run.jobId);
  const sourceRef = sourceJob?.databaseRef;
  const supportedDBs = props.databases.filter(
    (db) => db.engine === "postgresql" || db.engine === "mysql",
  );

  const [targetServerId, setTargetServerId] = useState(
    sourceJob?.serverId || props.servers[0]?.id || "",
  );
  const [targetDatabaseId, setTargetDatabaseId] = useState(sourceRef?.databaseId || "");
  const [targetDatabase, setTargetDatabase] = useState(sourceRef?.database || "");
  const [targetEngine, setTargetEngine] = useState(sourceRef?.engine || "postgresql");
  const [safetyBackup, setSafetyBackup] = useState(true);
  const [markProduction, setMarkProduction] = useState(false);
  const [confirmName, setConfirmName] = useState("");
  const [starting, setStarting] = useState(false);
  const [error, setError] = useState("");
  const [restore, setRestore] = useState<BackupRestore | null>(null);
  const [progress, setProgress] = useState<BackupProgress | null>(null);
  const restoreRef = useRef<BackupRestore | null>(null);
  const notifiedRef = useRef(false);
  restoreRef.current = restore;

  const targetServer = props.servers.find((server) => server.id === targetServerId);
  const autoProduction = looksProductionTarget(targetServer?.name, targetDatabase);
  const requiresConfirm = autoProduction || markProduction;
  const selectedDB = supportedDBs.find((db) => db.id === targetDatabaseId);
  const running = restore?.status === "running";
  const finished = restore !== null && restore.status !== "running";

  useEffect(() => {
    const offProgress = EventsOn("backups:progress", (payload: unknown) => {
      const p = payload as BackupProgress;
      if (!p?.restoreId) return;
      const current = restoreRef.current;
      if (!current || p.restoreId !== current.id) return;
      setProgress(p);
    });
    const offRestore = EventsOn("backups:restore", (payload: unknown) => {
      const next = payload as BackupRestore;
      if (!next?.id) return;
      const current = restoreRef.current;
      if (!current || next.id !== current.id) return;
      setRestore(next);
      if (next.status !== "running" && !notifiedRef.current) {
        notifiedRef.current = true;
        props.onRestored();
      }
    });
    return () => {
      if (typeof offProgress === "function") offProgress();
      if (typeof offRestore === "function") offRestore();
    };
    // onRestored is expected to be stable from the parent; listeners only need mounting.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (!restore || restore.status !== "running") return;
    const id = restore.id;
    const timer = window.setInterval(() => {
      api
        .getBackupRestore(id)
        .then((next) => {
          setRestore(next);
          if (next.status !== "running" && !notifiedRef.current) {
            notifiedRef.current = true;
            props.onRestored();
          }
        })
        .catch(() => undefined);
    }, 700);
    return () => window.clearInterval(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [restore?.id, restore?.status]);

  useEffect(() => {
    setConfirmName("");
  }, [targetServerId, targetDatabase, markProduction]);

  function chooseDatabase(id: string) {
    setTargetDatabaseId(id);
    if (!id) return;
    const db = supportedDBs.find((item) => item.id === id);
    if (!db) return;
    setTargetEngine(db.engine);
    setTargetDatabase(db.databaseName);
    if (db.serverId && props.servers.some((server) => server.id === db.serverId)) {
      setTargetServerId(db.serverId);
    }
  }

  async function start() {
    setError("");
    if (!targetServerId) {
      setError("Choose a target server.");
      return;
    }
    if (!targetDatabase.trim()) {
      setError("Enter the target database name.");
      return;
    }
    if (requiresConfirm && confirmName.trim() !== targetDatabase.trim()) {
      setError(`Type ${targetDatabase.trim()} to confirm the restore.`);
      return;
    }
    setStarting(true);
    try {
      const started = await api.startBackupRestore(props.run.id, {
        targetServerId,
        targetDatabaseId: targetDatabaseId || undefined,
        targetDatabase: targetDatabase.trim(),
        targetEngine,
        safetyBackup,
        production: requiresConfirm,
        confirmName: confirmName.trim() || undefined,
      });
      notifiedRef.current = false;
      setRestore(started);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setStarting(false);
    }
  }

  function close() {
    if (running) return;
    props.onClose();
  }

  return (
    <Modal
      title="Restore backup"
      onClose={close}
      wide
      className="bkp-restore-dialog"
      footer={
        running ? (
          <div className="bkp-restore-running-foot">
            <Spinner size={13} />
            {backupProgressText(progress, "Restoring…")}
            <span className="bkp-do-not-close">Do not close Decora while the restore runs.</span>
          </div>
        ) : finished ? (
          <button className="btn primary" type="button" onClick={props.onClose}>
            Close
          </button>
        ) : (
          <>
            <button className="btn secondary" type="button" onClick={props.onClose}>
              Cancel
            </button>
            <button
              className="btn primary"
              type="button"
              disabled={starting || (requiresConfirm && confirmName.trim() !== targetDatabase.trim())}
              onClick={() => void start()}
            >
              {starting && <Spinner size={13} />}
              Restore backup
            </button>
          </>
        )
      }
    >
      <div className="bkp-restore">
        <section className="bkp-restore-section">
          <div className="bkp-restore-section-title">
            <Icon name="save" size={14} /> Source backup
          </div>
          <div className="bkp-restore-source">
            <div className="bkp-restore-file mono">{runFileName(props.run)}</div>
            <div className="bkp-sub">
              {props.run.jobName || "Safety backup"} · {formatDateTime(props.run.startedAt)} ·{" "}
              {formatBytesHuman(props.run.sizeBytes)}
            </div>
          </div>
        </section>

        <section className="bkp-restore-section">
          <div className="bkp-restore-section-title">
            <Icon name="target" size={14} /> Target
          </div>
          <div className="form-row">
            <label className="field">
              <span>Target server</span>
              <select
                value={targetServerId}
                disabled={running || finished}
                onChange={(e) => setTargetServerId(e.target.value)}
              >
                <option value="">Choose a server</option>
                {props.servers.map((server) => (
                  <option key={server.id} value={server.id}>
                    {server.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="field">
              <span>Database connection</span>
              <select
                value={targetDatabaseId}
                disabled={running || finished}
                onChange={(e) => chooseDatabase(e.target.value)}
              >
                <option value="">
                  {sourceJob ? "Use source connection" : "Enter manually"}
                </option>
                {supportedDBs.map((db) => (
                  <option key={db.id} value={db.id}>
                    {db.name} · {engineLabel(db.engine)} · {db.databaseName || "—"}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <div className="form-row">
            <label className="field">
              <span>Target database</span>
              <input
                placeholder="restore_test"
                value={targetDatabase}
                disabled={running || finished}
                onChange={(e) => setTargetDatabase(e.target.value)}
              />
            </label>
            <label className="field">
              <span>Engine</span>
              <select
                value={selectedDB?.engine || targetEngine}
                disabled={running || finished || Boolean(targetDatabaseId) || Boolean(sourceJob)}
                onChange={(e) => setTargetEngine(e.target.value)}
              >
                <option value="postgresql">PostgreSQL</option>
                <option value="mysql">MySQL / MariaDB</option>
                <option value="mongodb">MongoDB</option>
                <option value="redis">Redis</option>
              </select>
            </label>
          </div>
          {targetEngine === "redis" && (
            <div className="bkp-restore-note">
              Redis restore places the RDB file on the server. Decora never restarts Redis
              automatically; restart it yourself when ready.
            </div>
          )}

          <div className="bkp-toggle-row">
            <div className="bkp-toggle-label">Take a backup of the target first</div>
            <label className="switch">
              <input
                type="checkbox"
                checked={safetyBackup}
                disabled={running || finished}
                aria-label="Take a backup of the target first"
                onChange={(e) => setSafetyBackup(e.target.checked)}
              />
              <span />
            </label>
          </div>

          <div className="bkp-toggle-row">
            <div className="bkp-toggle-label">
              Production target
              {autoProduction && <span className="bkp-sub"> · name looks production</span>}
            </div>
            <label className="switch">
              <input
                type="checkbox"
                checked={requiresConfirm}
                disabled={running || finished || autoProduction}
                aria-label="Production target"
                onChange={(e) => setMarkProduction(e.target.checked)}
              />
              <span />
            </label>
          </div>

          {requiresConfirm && (
            <label className="field bkp-confirm-field">
              <span>Type {targetDatabase.trim() || "the database name"} to confirm</span>
              <input
                autoComplete="off"
                value={confirmName}
                disabled={running || finished}
                placeholder={targetDatabase.trim()}
                onChange={(e) => setConfirmName(e.target.value)}
              />
            </label>
          )}
        </section>

        {restore && (
          <section className="bkp-restore-section">
            <div className="bkp-restore-section-title">
              <Icon name="activity" size={14} /> Restore status
            </div>
            {running ? (
              <div className="bkp-restore-status running">
                <Spinner size={14} />
                <div>
                  <strong>{backupProgressText(progress, "Restoring…")}</strong>
                  <div className="bkp-sub">
                    Target {restore.targetServerName || "server"} → {restore.targetDatabase}
                    {progress?.message ? ` · ${progress.message}` : ""}
                  </div>
                </div>
              </div>
            ) : restore.status === "success" ? (
              <div className="bkp-restore-status ok">
                <Icon name="check" size={15} />
                <div>
                  <strong>{restore.message || "Restore complete."}</strong>
                  <div className="bkp-sub">
                    Target {restore.targetServerName || "server"} → {restore.targetDatabase} ·
                    Verified
                    {restore.safetyBackupRunId ? " · Safety backup taken first" : ""}
                  </div>
                </div>
              </div>
            ) : (
              <div className="bkp-restore-status failed">
                <Icon name="warning" size={15} />
                <div>
                  <strong>{restore.errorMessage || "Restore failed."}</strong>
                  {restore.errorDetail && (
                    <details className="bkp-error-details">
                      <summary>Show details</summary>
                      <pre>{restore.errorDetail}</pre>
                    </details>
                  )}
                </div>
              </div>
            )}
          </section>
        )}

        {error && <div className="form-error">{error}</div>}
      </div>
    </Modal>
  );
}

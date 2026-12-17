import { useMemo, useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import {
  engineLabel,
  storageModeFor,
  weekdayLabel,
} from "../lib/backups";
import type {
  BackupJob,
  BackupJobInput,
  BackupJobType,
  BackupScheduleKind,
  DatabaseRecord,
  ServerRecord,
  BackupSourceCheck,
} from "../lib/types";
import { Icon, Modal, Spinner } from "./ui";

const ENGINES = ["postgresql", "mysql", "mongodb", "redis"];
const WEEKDAYS = [0, 1, 2, 3, 4, 5, 6];
const DEFAULT_REMOTE_DIR = "/var/backups/decora";

export default function BackupJobForm(props: {
  editing?: BackupJob;
  servers: ServerRecord[];
  databases: DatabaseRecord[];
  defaultLocalDir: string;
  onClose: () => void;
  onSaved: (job: BackupJob) => void;
}) {
  const editing = props.editing;
  const ref = editing?.databaseRef;
  const savedDBs = useMemo(
    () => props.databases.filter((db) => db.engine === "postgresql" || db.engine === "mysql"),
    [props.databases],
  );
  const [name, setName] = useState(editing?.name ?? "");
  const [type, setType] = useState<BackupJobType>(editing?.type ?? "database");
  const [serverId, setServerId] = useState(editing?.serverId ?? props.servers[0]?.id ?? "");
  const [databaseId, setDatabaseId] = useState(ref?.databaseId ?? "");
  const [engine, setEngine] = useState(ref?.engine ?? "postgresql");
  const [databaseName, setDatabaseName] = useState(ref?.database ?? "");
  const [dbHost, setDbHost] = useState(ref?.host ?? "127.0.0.1");
  const [dbPort, setDbPort] = useState(String(ref?.port || ""));
  const [dbUsername, setDbUsername] = useState(ref?.username ?? "");
  const [sourcePath, setSourcePath] = useState(editing?.sourcePath ?? "");
  const [excludesText, setExcludesText] = useState(
    (editing?.excludePatterns ?? []).join("\n"),
  );
  const [scheduleKind, setScheduleKind] = useState<BackupScheduleKind>(
    editing?.scheduleKind ?? "manual",
  );
  const [scheduleTime, setScheduleTime] = useState(editing?.scheduleTime ?? "02:00");
  const [scheduleWeekday, setScheduleWeekday] = useState(editing?.scheduleWeekday ?? 0);
  const initialMode = editing ? storageModeFor(editing) : "both";
  const [storageMode, setStorageMode] = useState<"local" | "remote" | "both">(initialMode);
  const [localDir, setLocalDir] = useState(
    editing?.targetLocalDir ?? props.defaultLocalDir ?? "",
  );
  const [remoteDir, setRemoteDir] = useState(
    editing?.targetRemoteDir ?? DEFAULT_REMOTE_DIR,
  );
  const [keepLastN, setKeepLastN] = useState(String(editing?.keepLastN ?? 0));
  const [keepDays, setKeepDays] = useState(String(editing?.keepDays ?? 0));
  const [compression, setCompression] = useState(editing?.compression ?? true);
  const [enabled, setEnabled] = useState(editing?.enabled ?? true);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [picking, setPicking] = useState(false);
  const [sourceResult, setSourceResult] = useState<BackupSourceCheck | null>(null);

  function chooseDatabase(id: string) {
    setDatabaseId(id);
    setSourceResult(null);
    if (!id) return;
    const found = savedDBs.find((db) => db.id === id);
    if (!found) return;
    setEngine(found.engine);
    setDatabaseName(found.databaseName);
    setDbHost(found.host || "127.0.0.1");
    setDbPort(found.port ? String(found.port) : "");
    setDbUsername(found.username || "");
    if (found.serverId && props.servers.some((server) => server.id === found.serverId)) {
      setServerId(found.serverId);
    }
  }

  function buildInput(): BackupJobInput | null {
    setError("");
    setSourceResult(null);
    if (!name.trim()) {
      setError("Job name is required.");
      return null;
    }
    if (!serverId) {
      setError("Choose a server.");
      return null;
    }
    if (storageMode !== "remote" && !localDir.trim()) {
      setError("Choose a local backup folder.");
      return null;
    }
    if (storageMode !== "local" && !remoteDir.trim()) {
      setError("Choose an on-server backup folder.");
      return null;
    }
    const input: BackupJobInput = {
      id: editing?.id,
      name: name.trim(),
      type,
      serverId,
      scheduleKind,
      scheduleTime: scheduleKind === "manual" ? undefined : scheduleTime,
      scheduleWeekday: scheduleKind === "weekly" ? scheduleWeekday : 0,
      targetLocalDir: storageMode === "remote" ? "" : localDir.trim(),
      targetRemoteDir: storageMode === "local" ? "" : remoteDir.trim(),
      keepLastN: Math.max(0, Number(keepLastN) || 0),
      keepDays: Math.max(0, Number(keepDays) || 0),
      compression,
      enabled,
    };
    if (type === "database") {
      if (!databaseName.trim()) {
        setError("Enter the database name.");
        return null;
      }
      if (!engine.trim()) {
        setError("Choose the database engine.");
        return null;
      }
      input.databaseRef = {
        databaseId: databaseId || undefined,
        engine: engine.trim(),
        database: databaseName.trim(),
        host: dbHost.trim() || undefined,
        port: Number(dbPort) || undefined,
        username: dbUsername.trim() || undefined,
      };
    } else {
      if (!sourcePath.trim()) {
        setError("Enter the server folder path to back up.");
        return null;
      }
      input.sourcePath = sourcePath.trim();
      input.excludePatterns = excludesText
        .split(/\r?\n/)
        .map((line) => line.trim())
        .filter(Boolean);
    }
    return input;
  }

  async function testSource() {
    const input = buildInput();
    if (!input) return;
    setTesting(true);
    try {
      const result = await api.testBackupSource(input);
      setSourceResult(result);
    } catch (e) {
      setSourceResult({ ok: false, message: errorMessage(e) });
    } finally {
      setTesting(false);
    }
  }

  async function pickFolder() {
    setPicking(true);
    setError("");
    try {
      const folder = await api.pickBackupFolder();
      if (folder) setLocalDir(folder);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setPicking(false);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    const input = buildInput();
    if (!input) return;
    setSaving(true);
    try {
      const saved = await api.saveBackupJob(input);
      props.onSaved(saved);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  const selectedDB = savedDBs.find((db) => db.id === databaseId);

  return (
    <Modal
      title={editing ? "Edit backup job" : "New backup job"}
      onClose={props.onClose}
      wide
      className="bkp-job-form"
      footer={
        <>
          <button className="btn secondary" type="button" onClick={props.onClose}>
            Cancel
          </button>
          <button
            className="btn secondary"
            type="button"
            onClick={() => void testSource()}
            disabled={testing || saving || picking}
          >
            {testing ? <Spinner size={13} /> : <Icon name="link" size={13} />}
            Check source
          </button>
          <button
            className="btn primary"
            type="submit"
            form="backup-job-form"
            disabled={saving || testing || picking}
          >
            {saving && <Spinner size={13} />}
            {editing ? "Save changes" : "Add backup job"}
          </button>
        </>
      }
    >
      <form id="backup-job-form" className="form-grid" onSubmit={submit}>
        <div className="form-row">
          <label className="field">
            <span>Job name</span>
            <input
              autoFocus
              placeholder="PostgreSQL nightly"
              value={name}
              autoComplete="off"
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <label className="field">
            <span>Server</span>
            <select value={serverId} onChange={(e) => setServerId(e.target.value)}>
              <option value="">Choose a server</option>
              {props.servers.map((server) => (
                <option key={server.id} value={server.id}>
                  {server.name}
                </option>
              ))}
            </select>
          </label>
        </div>

        <div className="field">
          <span>What to back up</span>
          <div className="segmented bkp-type-toggle" role="group" aria-label="Backup type">
            {(
              [
                ["database", "Database"],
                ["files", "Files"],
              ] as [BackupJobType, string][]
            ).map(([value, label]) => (
              <button
                key={value}
                type="button"
                className={type === value ? "active" : ""}
                aria-pressed={type === value}
                onClick={() => {
                  setType(value);
                  setSourceResult(null);
                }}
              >
                {label}
              </button>
            ))}
          </div>
        </div>

        {type === "database" ? (
          <div className="bkp-form-section">
            <div className="form-row">
              <label className="field">
                <span>Saved database connection</span>
                <select value={databaseId} onChange={(e) => chooseDatabase(e.target.value)}>
                  <option value="">Other database on the server</option>
                  {savedDBs.map((db) => (
                    <option key={db.id} value={db.id}>
                      {db.name} · {engineLabel(db.engine)} · {db.databaseName || "—"}
                    </option>
                  ))}
                </select>
              </label>
              <label className="field">
                <span>Database name</span>
                <input
                  placeholder="appdb"
                  value={databaseName}
                  onChange={(e) => setDatabaseName(e.target.value)}
                />
              </label>
            </div>
            {databaseId ? (
              <div className="bkp-saved-db-line">
                <span className="bkp-badge">
                  <Icon name="database" size={12} />
                  {selectedDB ? engineLabel(selectedDB.engine) : engineLabel(engine)}
                </span>
              </div>
            ) : (
              <div className="form-row bkp-db-manual">
                <label className="field">
                  <span>Engine</span>
                  <select value={engine} onChange={(e) => setEngine(e.target.value)}>
                    {ENGINES.map((value) => (
                      <option key={value} value={value}>
                        {engineLabel(value)}
                      </option>
                    ))}
                  </select>
                </label>
                <label className="field">
                  <span>Host</span>
                  <input value={dbHost} onChange={(e) => setDbHost(e.target.value)} />
                </label>
                <label className="field bkp-narrow-field">
                  <span>Port</span>
                  <input value={dbPort} onChange={(e) => setDbPort(e.target.value)} />
                </label>
                <label className="field">
                  <span>Username</span>
                  <input value={dbUsername} onChange={(e) => setDbUsername(e.target.value)} />
                </label>
              </div>
            )}
          </div>
        ) : (
          <div className="bkp-form-section">
            <label className="field">
              <span>Server folder</span>
              <input
                placeholder="/var/www/app/storage"
                value={sourcePath}
                onChange={(e) => setSourcePath(e.target.value)}
              />
            </label>
            <label className="field">
              <span>Excludes (one per line)</span>
              <textarea
                rows={2}
                placeholder={"*.log\nnode_modules"}
                value={excludesText}
                onChange={(e) => setExcludesText(e.target.value)}
              />
            </label>
          </div>
        )}

        <div className="form-row">
          <div className="field">
            <span>Schedule</span>
            <div className="segmented bkp-schedule-toggle" role="group" aria-label="Schedule">
              {(
                [
                  ["manual", "Manual"],
                  ["daily", "Daily"],
                  ["weekly", "Weekly"],
                ] as [BackupScheduleKind, string][]
              ).map(([value, label]) => (
                <button
                  key={value}
                  type="button"
                  className={scheduleKind === value ? "active" : ""}
                  aria-pressed={scheduleKind === value}
                  onClick={() => setScheduleKind(value)}
                >
                  {label}
                </button>
              ))}
            </div>
          </div>
          {scheduleKind !== "manual" && (
            <label className="field">
              <span>Time</span>
              <input
                type="time"
                value={scheduleTime}
                onChange={(e) => setScheduleTime(e.target.value)}
              />
            </label>
          )}
          {scheduleKind === "weekly" && (
            <label className="field">
              <span>Day</span>
              <select
                value={scheduleWeekday}
                onChange={(e) => setScheduleWeekday(Number(e.target.value))}
              >
                {WEEKDAYS.map((day) => (
                  <option key={day} value={day}>
                    {weekdayLabel(day)}
                  </option>
                ))}
              </select>
            </label>
          )}
        </div>

        <div className="field">
          <span>Where to keep backups</span>
          <div className="segmented bkp-storage-toggle" role="group" aria-label="Storage">
            {(
              [
                ["local", "This computer"],
                ["remote", "On the server"],
                ["both", "Both"],
              ] as [typeof storageMode, string][]
            ).map(([value, label]) => (
              <button
                key={value}
                type="button"
                className={storageMode === value ? "active" : ""}
                aria-pressed={storageMode === value}
                onClick={() => setStorageMode(value)}
              >
                {label}
              </button>
            ))}
          </div>
        </div>

        {storageMode !== "remote" && (
          <div className="bkp-folder-row">
            <label className="field">
              <span>Folder on this computer</span>
              <input
                placeholder="/Users/you/Decora/backups"
                value={localDir}
                onChange={(e) => setLocalDir(e.target.value)}
              />
            </label>
            <button
              type="button"
              className="btn secondary bkp-folder-pick"
              onClick={() => void pickFolder()}
              disabled={picking}
            >
              {picking ? <Spinner size={13} /> : <Icon name="folder" size={13} />}
              Choose
            </button>
          </div>
        )}
        {storageMode !== "local" && (
          <label className="field">
            <span>Folder on the server</span>
            <input
              placeholder="/var/backups/decora"
              value={remoteDir}
              onChange={(e) => setRemoteDir(e.target.value)}
            />
          </label>
        )}

        <div className="form-row">
          <label className="field">
            <span>Keep last backups</span>
            <input
              type="number"
              min={0}
              value={keepLastN}
              onChange={(e) => setKeepLastN(e.target.value)}
            />
          </label>
          <label className="field">
            <span>Keep last days</span>
            <input
              type="number"
              min={0}
              value={keepDays}
              onChange={(e) => setKeepDays(e.target.value)}
            />
          </label>
        </div>

        <div className="bkp-toggle-row">
          <div className="bkp-toggle-label">Compression</div>
          <label className="switch">
            <input
              type="checkbox"
              checked={compression}
              aria-label="Compression"
              onChange={(e) => setCompression(e.target.checked)}
            />
            <span />
          </label>
        </div>
        <div className="bkp-toggle-row">
          <div className="bkp-toggle-label">Enabled</div>
          <label className="switch">
            <input
              type="checkbox"
              checked={enabled}
              aria-label="Job enabled"
              onChange={(e) => setEnabled(e.target.checked)}
            />
            <span />
          </label>
        </div>

        {sourceResult && (
          <div className={`bkp-source-result ${sourceResult.ok ? "ok" : "error"}`}>
            <div className="bkp-source-result-title">
              <Icon name={sourceResult.ok ? "check" : "warning"} size={14} />
              {sourceResult.message}
            </div>
            {!sourceResult.ok && sourceResult.detail && (
              <details className="bkp-error-details">
                <summary>Show details</summary>
                <pre>{sourceResult.detail}</pre>
              </details>
            )}
          </div>
        )}
        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}

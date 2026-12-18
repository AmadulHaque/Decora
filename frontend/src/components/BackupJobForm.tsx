import { useMemo, useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import {
  destinationFor,
  engineLabel,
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
  lockedServerId?: string;
  onClose: () => void;
  onSaved: (job: BackupJob) => void;
}) {
  const editing = props.editing;
  const ref = editing?.databaseRef;
  const [name, setName] = useState(editing?.name ?? "");
  const [type, setType] = useState<BackupJobType>(editing?.type ?? "database");
  const [serverId, setServerId] = useState(
    editing?.serverId ?? props.lockedServerId ?? props.servers[0]?.id ?? "",
  );
  const savedDBs = useMemo(
    () =>
      props.databases.filter(
        (db) =>
          (db.engine === "postgresql" || db.engine === "mysql") &&
          (!serverId || !db.serverId || db.serverId === serverId),
      ),
    [props.databases, serverId],
  );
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
  const [destination, setDestination] = useState<string>(
    editing ? destinationFor(editing) : "server",
  );
  const [localDir, setLocalDir] = useState(
    editing?.targetLocalDir ?? props.defaultLocalDir ?? "",
  );
  const [remoteDir, setRemoteDir] = useState(
    editing?.targetRemoteDir ?? DEFAULT_REMOTE_DIR,
  );
  const [s3Endpoint, setS3Endpoint] = useState(editing?.s3Endpoint ?? "");
  const [s3Region, setS3Region] = useState(editing?.s3Region ?? "");
  const [s3Bucket, setS3Bucket] = useState(editing?.s3Bucket ?? "");
  const [s3Prefix, setS3Prefix] = useState(editing?.s3Prefix ?? "");
  const [s3AccessKeyId, setS3AccessKeyId] = useState("");
  const [s3SecretAccessKey, setS3SecretAccessKey] = useState("");
  const [gdriveFolderId, setGdriveFolderId] = useState(editing?.gdriveFolderId ?? "");
  const [gdriveJson, setGdriveJson] = useState("");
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
    if (found.serverId && !props.lockedServerId && props.servers.some((server) => server.id === found.serverId)) {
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
    if (destination === "server" && !remoteDir.trim()) {
      setError("Choose an on-server backup folder.");
      return null;
    }
    if (destination === "local" && !localDir.trim()) {
      setError("Choose a local download folder.");
      return null;
    }
    if (destination === "both" && (!localDir.trim() || !remoteDir.trim())) {
      setError("Choose both a local folder and an on-server folder.");
      return null;
    }
    if (destination === "s3") {
      if (!s3Endpoint.trim() || !s3Bucket.trim()) {
        setError("Enter the S3 endpoint and bucket.");
        return null;
      }
      const hasNew = Boolean(s3AccessKeyId.trim() || s3SecretAccessKey.trim());
      if (hasNew && (!s3AccessKeyId.trim() || !s3SecretAccessKey.trim())) {
        setError("Enter both the S3 access key ID and secret access key.");
        return null;
      }
      if (!hasNew && !editing?.s3CredentialsStored) {
        setError("Enter the S3 access key ID and secret access key.");
        return null;
      }
    }
    if (destination === "google_drive") {
      if (!gdriveFolderId.trim()) {
        setError("Enter the Google Drive folder ID.");
        return null;
      }
      if (!gdriveJson.trim() && !editing?.gdriveCredentialsStored) {
        setError("Enter the Google service account JSON.");
        return null;
      }
    }
    const input: BackupJobInput = {
      id: editing?.id,
      name: name.trim(),
      type,
      serverId,
      scheduleKind,
      scheduleTime: scheduleKind === "manual" ? undefined : scheduleTime,
      scheduleWeekday: scheduleKind === "weekly" ? scheduleWeekday : 0,
      destination,
      targetLocalDir: destination === "local" || destination === "both" ? localDir.trim() : "",
      targetRemoteDir:
        destination === "server" || destination === "both" ? remoteDir.trim() : "",
      s3Endpoint: destination === "s3" ? s3Endpoint.trim() : undefined,
      s3Region: destination === "s3" ? s3Region.trim() : undefined,
      s3Bucket: destination === "s3" ? s3Bucket.trim() : undefined,
      s3Prefix: destination === "s3" ? s3Prefix.trim() : undefined,
      s3AccessKeyId: destination === "s3" && s3AccessKeyId.trim() ? s3AccessKeyId.trim() : undefined,
      s3SecretAccessKey:
        destination === "s3" && s3SecretAccessKey.trim() ? s3SecretAccessKey.trim() : undefined,
      gdriveFolderId: destination === "google_drive" ? gdriveFolderId.trim() : undefined,
      gdriveServiceAccountJson:
        destination === "google_drive" && gdriveJson.trim() ? gdriveJson.trim() : undefined,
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
          {props.lockedServerId ? (
            <label className="field">
              <span>Server</span>
              <input
                className="text-input"
                readOnly
                value={props.servers.find((server) => server.id === serverId)?.name || "This server"}
              />
            </label>
          ) : (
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
          )}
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
          <span>Destination</span>
          <div className="segmented bkp-storage-toggle" role="group" aria-label="Destination">
            {(
              [
                ["server", "Same server folder"],
                ["local", "Local download"],
                ["s3", "S3"],
                ["google_drive", "Google Drive"],
                ...(destination === "both"
                  ? ([["both", "Server + local"]] as [string, string][])
                  : []),
              ] as [string, string][]
            ).map(([value, label]) => (
              <button
                key={value}
                type="button"
                className={destination === value ? "active" : ""}
                aria-pressed={destination === value}
                onClick={() => setDestination(value)}
              >
                {label}
              </button>
            ))}
          </div>
        </div>

        {(destination === "local" || destination === "both") && (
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
        {(destination === "server" || destination === "both") && (
          <label className="field">
            <span>Folder on the server</span>
            <input
              placeholder="/var/backups/decora"
              value={remoteDir}
              onChange={(e) => setRemoteDir(e.target.value)}
            />
          </label>
        )}
        {destination === "s3" && (
          <div className="bkp-form-section">
            <div className="form-row">
              <label className="field">
                <span>S3 endpoint URL</span>
                <input
                  placeholder="https://s3.example.com"
                  value={s3Endpoint}
                  onChange={(e) => setS3Endpoint(e.target.value)}
                  spellCheck={false}
                />
              </label>
              <label className="field">
                <span>S3 region</span>
                <input
                  placeholder="us-east-1"
                  value={s3Region}
                  onChange={(e) => setS3Region(e.target.value)}
                  spellCheck={false}
                />
              </label>
            </div>
            <div className="form-row">
              <label className="field">
                <span>S3 bucket</span>
                <input
                  placeholder="my-backups"
                  value={s3Bucket}
                  onChange={(e) => setS3Bucket(e.target.value)}
                  spellCheck={false}
                />
              </label>
              <label className="field">
                <span>S3 prefix (optional)</span>
                <input
                  placeholder="decora/backups"
                  value={s3Prefix}
                  onChange={(e) => setS3Prefix(e.target.value)}
                  spellCheck={false}
                />
              </label>
            </div>
            <div className="form-row">
              <label className="field">
                <span>S3 access key ID</span>
                <input
                  type="password"
                  placeholder={editing?.s3CredentialsStored ? "Saved in the OS keychain" : "Access key ID"}
                  value={s3AccessKeyId}
                  autoComplete="off"
                  onChange={(e) => setS3AccessKeyId(e.target.value)}
                />
              </label>
              <label className="field">
                <span>S3 secret access key</span>
                <input
                  type="password"
                  placeholder={editing?.s3CredentialsStored ? "Saved in the OS keychain" : "Secret access key"}
                  value={s3SecretAccessKey}
                  autoComplete="new-password"
                  onChange={(e) => setS3SecretAccessKey(e.target.value)}
                />
              </label>
            </div>
            <p className="text-faint text-small">
              S3 credentials are stored only in the OS keychain, never in SQLite.
            </p>
          </div>
        )}
        {destination === "google_drive" && (
          <div className="bkp-form-section">
            <label className="field">
              <span>Google Drive folder ID</span>
              <input
                placeholder="Folder ID from the Drive URL"
                value={gdriveFolderId}
                onChange={(e) => setGdriveFolderId(e.target.value)}
                spellCheck={false}
              />
            </label>
            <label className="field">
              <span>Google service account JSON</span>
              <textarea
                rows={4}
                className="mono"
                placeholder={
                  editing?.gdriveCredentialsStored
                    ? "Saved in the OS keychain — paste a new key only to replace it"
                    : '{"type":"service_account","client_email":"...","private_key":"..."}'
                }
                value={gdriveJson}
                spellCheck={false}
                onChange={(e) => setGdriveJson(e.target.value)}
              />
            </label>
            <p className="text-faint text-small">
              The service account JSON is stored only in the OS keychain, never in SQLite.
              Share the Drive folder with the service account email.
            </p>
          </div>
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

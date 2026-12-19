import { useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import type {
  DatabaseEngine,
  DatabaseInput,
  DatabaseRecord,
  ServerRecord,
} from "../lib/types";
import { Icon, Modal } from "./ui";

const ENGINE_LABEL: Record<DatabaseEngine, string> = {
  postgresql: "PostgreSQL",
  mysql: "MySQL / MariaDB",
  sqlite: "SQLite",
};

const DEFAULT_PORT: Record<DatabaseEngine, number> = {
  postgresql: 5432,
  mysql: 3306,
  sqlite: 0,
};

export default function DatabaseForm(props: {
  editing?: DatabaseRecord;
  servers: ServerRecord[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const editing = props.editing;
  const [name, setName] = useState(editing?.name ?? "");
  const [engine, setEngine] = useState<DatabaseEngine>(editing?.engine ?? "postgresql");
  const [serverId, setServerId] = useState(editing?.serverId ?? "");
  const [host, setHost] = useState(editing?.host ?? "127.0.0.1");
  const [port, setPort] = useState(String(editing?.port || DEFAULT_PORT[editing?.engine ?? "postgresql"]));
  const [username, setUsername] = useState(editing?.username ?? "");
  const [password, setPassword] = useState("");
  const [databaseName, setDatabaseName] = useState(editing?.databaseName ?? "");
  const [filePath, setFilePath] = useState(editing?.filePath ?? "");
  const [readOnly, setReadOnly] = useState(editing?.readOnly ?? false);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<{ ok: boolean; message: string } | null>(null);

  function changeEngine(next: DatabaseEngine) {
    setEngine(next);
    setPort(String(DEFAULT_PORT[next]));
  }

  function buildInput(): DatabaseInput {
    return {
      name: name.trim(),
      engine,
      serverId: serverId || undefined,
      host: engine === "sqlite" ? undefined : host.trim(),
      port: engine === "sqlite" ? 0 : Number(port) || DEFAULT_PORT[engine],
      username: engine === "sqlite" ? undefined : username.trim(),
      password: engine === "sqlite" ? undefined : password || undefined,
      databaseName: engine === "sqlite" ? undefined : databaseName.trim(),
      filePath: engine === "sqlite" ? filePath.trim() : undefined,
      readOnly,
    };
  }

  function validateFields(): boolean {
    if (!name.trim()) {
      setError("Connection name is required.");
      return false;
    }
    if (engine === "sqlite") {
      if (!filePath.trim()) {
        setError("Database file path is required for SQLite.");
        return false;
      }
    } else if (!host.trim() || !username.trim() || !databaseName.trim()) {
      setError("Host, username and database name are required.");
      return false;
    }
    return true;
  }

  async function testConnection() {
    setError("");
    setTestResult(null);
    if (!validateFields()) return;
    setTesting(true);
    try {
      const result = await api.testDatabaseDraft(editing?.id ?? "", buildInput());
      setTestResult({ ok: true, message: result.message });
    } catch (err) {
      setTestResult({ ok: false, message: errorMessage(err) });
    } finally {
      setTesting(false);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!validateFields()) return;
    const input: DatabaseInput = buildInput();
    setSaving(true);
    try {
      if (editing) {
        await api.updateDatabase(editing.id, input);
      } else {
        await api.createDatabase(input);
      }
      props.onSaved();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal
      title={editing ? "Edit database" : "Add database"}
      onClose={props.onClose}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={props.onClose}>
            Cancel
          </button>
          <button
            className="btn secondary"
            type="button"
            onClick={() => void testConnection()}
            disabled={testing || saving}
          >
            {testing ? "Testing…" : "Test connection"}
          </button>
          <button className="btn primary" type="submit" form="database-form" disabled={saving}>
            {saving ? "Saving…" : editing ? "Save changes" : "Add database"}
          </button>
        </>
      }
    >
      <form id="database-form" className="form-grid" onSubmit={submit}>
        <div className="form-row">
          <label className="field">
            <span>Name</span>
            <input
              autoFocus
              placeholder="Production PostgreSQL"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <label className="field">
            <span>Engine</span>
            <select value={engine} onChange={(e) => changeEngine(e.target.value as DatabaseEngine)}>
              {(Object.keys(ENGINE_LABEL) as DatabaseEngine[]).map((key) => (
                <option key={key} value={key}>
                  {ENGINE_LABEL[key]}
                </option>
              ))}
            </select>
          </label>
        </div>

        {engine !== "sqlite" && (
          <>
            <label className="field">
              <span>Connect through server (optional)</span>
              <select value={serverId} onChange={(e) => setServerId(e.target.value)}>
                <option value="">Direct connection</option>
                {props.servers.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name} — {s.username}@{s.host}
                  </option>
                ))}
              </select>
            </label>

            <div className="form-row">
              <label className="field">
                <span>Host</span>
                <input value={host} onChange={(e) => setHost(e.target.value)} />
              </label>
              <label className="field">
                <span>Port</span>
                <input
                  inputMode="numeric"
                  value={port}
                  onChange={(e) => setPort(e.target.value)}
                />
              </label>
            </div>

            <div className="form-row">
              <label className="field">
                <span>Username</span>
                <input value={username} onChange={(e) => setUsername(e.target.value)} />
              </label>
              <label className="field">
                <span>Password {editing?.hasSecret ? "(leave blank to keep)" : ""}</span>
                <input
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                />
              </label>
            </div>

            <label className="field">
              <span>Database name</span>
              <input value={databaseName} onChange={(e) => setDatabaseName(e.target.value)} />
            </label>
          </>
        )}

        {engine === "sqlite" && (
          <label className="field">
            <span>Database file path</span>
            <input
              placeholder="~/Projects/app/data.db"
              value={filePath}
              onChange={(e) => setFilePath(e.target.value)}
            />
          </label>
        )}

        <label className="svc-check">
          <input
            type="checkbox"
            checked={readOnly}
            onChange={(e) => setReadOnly(e.target.checked)}
          />
          <span>
            <strong>Read-only connection</strong> — browse and query only; edit and insert are hidden.
          </span>
        </label>

        {testResult && (
          <div className={`db-test-result ${testResult.ok ? "ok" : "error"}`}>
            <Icon name={testResult.ok ? "check" : "warning"} size={14} />
            <span>{testResult.message}</span>
          </div>
        )}
        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}

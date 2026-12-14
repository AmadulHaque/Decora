import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import type {
  DatabaseInfo,
  DatabaseRecord,
  QueryResult,
  TableInfo,
} from "../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../components/ui";
import { readCache, writeCache } from "../lib/cache";

type Mode = "data" | "sql" | "roles";

const ENGINE_LABEL: Record<string, string> = {
  postgresql: "PostgreSQL",
  mysql: "MySQL / MariaDB",
  sqlite: "SQLite",
};

function endpoint(db: DatabaseRecord): string {
  if (db.engine === "sqlite") return db.filePath || "—";
  const base = `${db.username}@${db.host}:${db.port}/${db.databaseName}`;
  return db.serverId ? `${base} · via saved server` : base;
}

export default function DatabaseTab(props: { database: DatabaseRecord }) {
  const db = props.database;
  const infoKey = `database:info:${db.id}`;
  const cachedInfo = readCache<DatabaseInfo>(infoKey);
  const [info, setInfo] = useState<DatabaseInfo | null>(cachedInfo ?? null);
  const [databases, setDatabases] = useState<string[]>(cachedInfo?.databases ?? []);
  const [schemas, setSchemas] = useState<string[]>(cachedInfo?.schemas ?? []);
  const [database, setDatabase] = useState(cachedInfo?.database ?? "");
  const [schema, setSchema] = useState(cachedInfo?.schema ?? "");
  const [tables, setTables] = useState<TableInfo[]>(cachedInfo?.tables ?? []);
  const [filter, setFilter] = useState("");
  const [selectedTable, setSelectedTable] = useState("");
  const [mode, setMode] = useState<Mode>("data");
  const [result, setResult] = useState<QueryResult | null>(null);
  const [query, setQuery] = useState("");
  const [roles, setRoles] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [loading, setLoading] = useState(!cachedInfo);
  const [busy, setBusy] = useState(false);
  const [newTableOpen, setNewTableOpen] = useState(false);
  const importRef = useRef<HTMLInputElement | null>(null);
  const queryRef = useRef<HTMLTextAreaElement | null>(null);

  const connect = useCallback(async () => {
    const cached = readCache<DatabaseInfo>(infoKey);
    if (cached) {
      setInfo(cached);
      setDatabases(cached.databases);
      setSchemas(cached.schemas);
      setDatabase(cached.database);
      setSchema(cached.schema);
      setTables(cached.tables);
    }
    setLoading(!cached);
    setError("");
    try {
      const next = await api.getDatabaseInfo(db.id);
      writeCache(infoKey, next);
      setInfo(next);
      setDatabases(next.databases);
      setSchemas(next.schemas);
      setDatabase(next.database);
      setSchema(next.schema);
      setTables(next.tables);
      setSelectedTable("");
      setResult(null);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [db.id, infoKey]);

  useEffect(() => {
    void connect();
  }, [connect]);

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return tables;
    return tables.filter((table) => table.name.toLowerCase().includes(q));
  }, [tables, filter]);

  async function changeDatabase(next: string) {
    setDatabase(next);
    setSelectedTable("");
    setResult(null);
    setBusy(true);
    setError("");
    try {
      const nextSchemas = await api.getDatabaseSchemas(db.id, next);
      setSchemas(nextSchemas);
      const nextSchema = nextSchemas[0] ?? "";
      setSchema(nextSchema);
      setTables(await api.getDatabaseTables(db.id, next, nextSchema));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  async function changeSchema(next: string) {
    setSchema(next);
    setSelectedTable("");
    setResult(null);
    setBusy(true);
    setError("");
    try {
      setTables(await api.getDatabaseTables(db.id, database, next));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  async function refreshTables(): Promise<TableInfo[]> {
    const list = await api.getDatabaseTables(db.id, database, schema);
    setTables(list);
    return list;
  }

  async function openTable(table: string) {
    setSelectedTable(table);
    setMode("data");
    setResult(null);
    setError("");
    setBusy(true);
    setMessage("");
    try {
      setResult(await api.getDatabaseTableData(db.id, database, schema, table, 200));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  function newSqlQuery() {
    const target = selectedTable
      ? `SELECT * FROM ${schema ? `${schema}.` : ""}${selectedTable} LIMIT 100;`
      : "SELECT 1;";
    setQuery(target);
    setMode("sql");
    setErrorMessage("");
    requestAnimationFrame(() => queryRef.current?.focus());
  }

  function setErrorMessage(value: string) {
    setError(value);
    setMessage("");
  }

  async function runQuery() {
    if (!query.trim()) return;
    setBusy(true);
    setError("");
    setMessage("");
    try {
      const result = await api.runDatabaseQuery(db.id, database, schema, query);
      setResult(result);
      setMessage(result.message);
    } catch (e) {
      setError(errorMessage(e));
      setResult(null);
    } finally {
      setBusy(false);
    }
  }

  async function showRoles() {
    setMode("roles");
    setBusy(true);
    setError("");
    try {
      setRoles(await api.getDatabaseRoles(db.id, database));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  async function exportCsv() {
    if (!selectedTable) return;
    setBusy(true);
    setError("");
    setMessage("");
    try {
      const csv = await api.exportDatabaseCSV(db.id, database, schema, selectedTable);
      const blob = new Blob([csv], { type: "text/csv;charset=utf-8" });
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = `${schema ? `${schema}.` : ""}${selectedTable}.csv`;
      anchor.click();
      URL.revokeObjectURL(url);
      setMessage(`Exported ${selectedTable}.csv`);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  async function importFile(file: File | undefined) {
    if (!file || !selectedTable) return;
    setBusy(true);
    setError("");
    setMessage("");
    try {
      const content = await file.text();
      const count = await api.importDatabaseCSV(
        db.id,
        database,
        schema,
        selectedTable,
        content,
      );
      setMessage(`Imported ${count} rows into ${selectedTable}.`);
      await refreshTables();
      setResult(await api.getDatabaseTableData(db.id, database, schema, selectedTable, 200));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
      if (importRef.current) importRef.current.value = "";
    }
  }

  return (
    <div className="db-layout">
      <aside className="db-sidebar">
        <div className="db-sidebar-controls">
          <label className="field">
            <span>Database</span>
            <select value={database} onChange={(e) => void changeDatabase(e.target.value)}>
              {databases.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>Schema</span>
            <select value={schema} onChange={(e) => void changeSchema(e.target.value)}>
              {schemas.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </select>
          </label>
          <div className="filter-search" style={{ minWidth: 0 }}>
            <Icon name="search" size={13} />
            <input
              placeholder="Filter tables"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            />
          </div>
        </div>
        <div className="db-table-list">
          {filtered.length === 0 ? (
            <div className="home-empty">{tables.length === 0 ? "No tables." : "No matching tables."}</div>
          ) : (
            filtered.map((table) => (
              <button
                key={`${table.schema}.${table.name}`}
                className={`db-table-item ${selectedTable === table.name ? "active" : ""}`}
                onClick={() => void openTable(table.name)}
              >
                <Icon name="table" size={13} />
                <span style={{ overflow: "hidden", textOverflow: "ellipsis" }}>{table.name}</span>
                <span className="db-table-count">{table.rows >= 0 ? table.rows : "?"}</span>
              </button>
            ))
          )}
        </div>
      </aside>

      <div className="db-main">
        <div className="toolbar">
          <span className="toolbar-title">{db.name}</span>
          <span className="mono text-faint text-small">
            {ENGINE_LABEL[db.engine] ?? db.engine} · {endpoint(db)}
          </span>
          <div className="toolbar-spacer" />
          <button className="btn secondary small" onClick={newSqlQuery}>
            <Icon name="terminal" size={13} /> New SQL query
          </button>
          <button className="btn secondary small" onClick={() => setNewTableOpen(true)}>
            <Icon name="plus" size={13} /> New table
          </button>
          <button
            className="btn secondary small"
            disabled={!selectedTable || busy}
            onClick={() => importRef.current?.click()}
          >
            <Icon name="upload" size={13} /> Import
          </button>
          <button
            className="btn secondary small"
            disabled={!selectedTable || busy}
            onClick={() => void exportCsv()}
          >
            <Icon name="download" size={13} /> Export
          </button>
          <button className="btn secondary small" onClick={() => void showRoles()}>
            <Icon name="users" size={13} /> Roles
          </button>
          <button className="icon-button" title="Reconnect" onClick={() => void connect()}>
            <Icon name="refresh" size={15} />
          </button>
          <input
            ref={importRef}
            type="file"
            accept=".csv,text/csv"
            hidden
            onChange={(e) => void importFile(e.target.files?.[0])}
          />
        </div>

        <div className="db-tabbar">
          <div className="segmented">
            <button
              className={mode === "data" ? "active" : ""}
              onClick={() => setMode("data")}
            >
              Data
            </button>
            <button className={mode === "sql" ? "active" : ""} onClick={() => setMode("sql")}>
              SQL
            </button>
            <button className={mode === "roles" ? "active" : ""} onClick={() => void showRoles()}>
              Roles
            </button>
          </div>
          {selectedTable && mode !== "sql" && (
            <span className="mono text-faint text-small">
              {schema ? `${schema}.` : ""}
              {selectedTable}
            </span>
          )}
          <div className="spacer" />
          {busy && <Spinner size={13} />}
          {message && <span className="text-faint text-small">{message}</span>}
        </div>

        {error && (
          <div className="form-error" style={{ margin: 12 }}>
            {error}
          </div>
        )}

        {loading ? (
          <div className="db-empty">Connecting to {db.name}…</div>
        ) : !info ? (
          <div className="db-empty">
            <EmptyState
              title="Could not load this database"
              hint="Check the connection details, credentials or the SSH server route."
              mark={<Icon name="database" size={20} />}
              action={
                <button className="btn secondary" onClick={() => void connect()}>
                  Retry
                </button>
              }
            />
          </div>
        ) : mode === "data" ? (
          <>
            {!selectedTable ? (
              <div className="db-empty">Select a table from the left to preview its rows.</div>
            ) : result ? (
              <ResultView result={result} />
            ) : busy ? (
              <div className="db-empty">Loading rows…</div>
            ) : (
              <div className="db-empty">No rows returned.</div>
            )}
          </>
        ) : mode === "sql" ? (
          <>
            <div className="db-query">
              <textarea
                ref={queryRef}
                value={query}
                spellCheck={false}
                placeholder="SELECT * FROM …"
                onChange={(e) => setQuery(e.target.value)}
                onKeyDown={(e) => {
                  if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
                    e.preventDefault();
                    void runQuery();
                  }
                }}
              />
              <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                <span className="text-faint text-small">
                  ⌘/Ctrl + Enter to run. Statements run against {database}.
                </span>
                <div className="spacer" />
                <button className="btn primary" onClick={() => void runQuery()} disabled={busy}>
                  {busy ? <Spinner size={13} /> : <Icon name="play" size={13} />} Run query
                </button>
              </div>
            </div>
            {result ? (
              <ResultView result={result} />
            ) : (
              <div className="db-empty">Run a query to see results.</div>
            )}
          </>
        ) : (
          <div className="content-scroll">
            <div className="panel-title">Roles</div>
            {roles.length === 0 ? (
              <p className="text-muted text-small">
                {db.engine === "sqlite"
                  ? "SQLite does not have database roles."
                  : "No roles returned, or this account cannot read the role catalog."}
              </p>
            ) : (
              <div className="task-list">
                {roles.map((role) => (
                  <div className="task-row" key={role}>
                    <Icon name="users" size={14} />
                    <span className="task-title mono">{role}</span>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </div>

      {newTableOpen && (
        <NewTableModal
          engine={db.engine}
          onClose={() => setNewTableOpen(false)}
          onCreate={async (name, columns) => {
            await api.createDatabaseTable(db.id, database, schema, name, columns);
            await refreshTables();
            setNewTableOpen(false);
            setSelectedTable(name);
            setMode("data");
            void openTable(name);
          }}
        />
      )}
    </div>
  );
}

function ResultView(props: { result: QueryResult }) {
  const { result } = props;
  if (result.columns.length === 0) {
    return (
      <div className="db-empty">
        {result.message || "Query OK."} · {result.durationMs} ms
      </div>
    );
  }
  return (
    <div className="db-result">
      <table>
        <thead>
          <tr>
            {result.columns.map((column) => (
              <th key={column}>{column}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {result.rows.map((row, rowIndex) => (
            <tr key={rowIndex}>
              {row.map((value, cellIndex) => (
                <td key={cellIndex} title={value ?? "NULL"}>
                  {value === null ? <span className="db-null">NULL</span> : value}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      <div className="db-result-foot">
        {result.message} · {result.durationMs} ms
      </div>
    </div>
  );
}

function NewTableModal(props: {
  engine: string;
  onClose: () => void;
  onCreate: (name: string, columns: { name: string; type: string }[]) => Promise<void>;
}) {
  const pk =
    props.engine === "postgresql"
      ? "BIGSERIAL PRIMARY KEY"
      : props.engine === "mysql"
        ? "BIGINT AUTO_INCREMENT PRIMARY KEY"
        : "INTEGER PRIMARY KEY";
  const [name, setName] = useState("");
  const [columns, setColumns] = useState([
    { name: "id", type: pk },
    { name: "name", type: "TEXT" },
  ]);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  function updateColumn(index: number, patch: Partial<{ name: string; type: string }>) {
    setColumns((prev) => prev.map((col, i) => (i === index ? { ...col, ...patch } : col)));
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!name.trim()) {
      setError("Table name is required.");
      return;
    }
    if (columns.some((col) => !col.name.trim() || !col.type.trim())) {
      setError("Every column needs a name and a type.");
      return;
    }
    setSaving(true);
    try {
      await props.onCreate(
        name.trim(),
        columns.map((col) => ({ name: col.name.trim(), type: col.type.trim() })),
      );
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal
      title="New table"
      onClose={props.onClose}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={props.onClose}>
            Cancel
          </button>
          <button className="btn primary" type="submit" form="new-table-form" disabled={saving}>
            {saving ? "Creating…" : "Create table"}
          </button>
        </>
      }
    >
      <form id="new-table-form" className="form-grid" onSubmit={submit}>
        <label className="field">
          <span>Table name</span>
          <input autoFocus value={name} onChange={(e) => setName(e.target.value)} placeholder="events" />
        </label>

        <div className="field">
          <span>Columns</span>
          <div className="form-grid">
            {columns.map((column, index) => (
              <div className="form-row" key={index} style={{ gridTemplateColumns: "1fr 1.4fr auto" }}>
                <input
                  placeholder="name"
                  value={column.name}
                  onChange={(e) => updateColumn(index, { name: e.target.value })}
                />
                <input
                  placeholder="TEXT"
                  value={column.type}
                  onChange={(e) => updateColumn(index, { type: e.target.value })}
                />
                <button
                  type="button"
                  className="icon-button"
                  title="Remove column"
                  onClick={() => setColumns((prev) => prev.filter((_, i) => i !== index))}
                  disabled={columns.length === 1}
                >
                  <Icon name="trash" size={14} />
                </button>
              </div>
            ))}
          </div>
          <button
            type="button"
            className="btn secondary small"
            style={{ justifySelf: "start", marginTop: 6 }}
            onClick={() => setColumns((prev) => [...prev, { name: "", type: "TEXT" }])}
          >
            <Icon name="plus" size={12} /> Add column
          </button>
        </div>

        <p className="form-note">
          Types are passed to the database as written. The statement is built server-side with
          quoted identifiers.
        </p>

        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../lib/api";
import type {
  DatabaseInfo,
  DatabaseRecord,
  DatabaseRowInsertInput,
  DatabaseTableSchema,
  QueryResult,
  TableInfo,
} from "../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../components/ui";
import { readCache, writeCache } from "../lib/cache";

type Mode = "data" | "sql" | "roles";
type ColumnMeta = DatabaseTableSchema["columns"][number];

const PAGE_SIZE = 100;
const ENGINE_LABEL: Record<string, string> = {
  postgresql: "PostgreSQL",
  mysql: "MySQL / MariaDB",
  sqlite: "SQLite",
};

type PendingRow = {
  rowKey: string;
  rowIndex: number;
  identity: Record<string, string>;
  original: Record<string, string | null>;
  edits: Record<string, string | null>;
};

function endpoint(db: DatabaseRecord): string {
  if (db.engine === "sqlite") return db.filePath || "—";
  const base = `${db.username}@${db.host}:${db.port}/${db.databaseName}`;
  return db.serverId ? `${base} · via saved server` : base;
}

function displayValue(value: string | null | undefined): string {
  return value === null || value === undefined ? "NULL" : String(value);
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
  const [tableSchema, setTableSchema] = useState<DatabaseTableSchema | null>(null);
  const [pageOffset, setPageOffset] = useState(0);
  const [rowFilter, setRowFilter] = useState("");
  const [query, setQuery] = useState("");
  const [roles, setRoles] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [loading, setLoading] = useState(!cachedInfo);
  const [busy, setBusy] = useState(false);
  const [newTableOpen, setNewTableOpen] = useState(false);
  const [pending, setPending] = useState<PendingRow | null>(null);
  const [editCell, setEditCell] = useState<{ rowIndex: number; colIndex: number } | null>(null);
  const [editDraft, setEditDraft] = useState("");
  const [confirmEdit, setConfirmEdit] = useState(false);
  const [saveError, setSaveError] = useState("");
  const [insertOpen, setInsertOpen] = useState(false);
  const [confirmInsert, setConfirmInsert] = useState<DatabaseRowInsertInput | null>(null);
  const [insertError, setInsertError] = useState("");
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
    setBusy(true);
    setError("");
    setMessage("");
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
      setTableSchema(null);
      setResult(null);
      setPending(null);
      setEditCell(null);
      setSaveError("");
      setMessage("Connected");
    } catch (e) {
      setError(errorMessage(e));
      setInfo(null);
    } finally {
      setLoading(false);
      setBusy(false);
    }
  }, [db.id, infoKey]);

  useEffect(() => {
    void connect();
  }, [connect]);

  useEffect(() => {
    setPending(null);
    setEditCell(null);
    setSaveError("");
  }, [db.id]);

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return tables;
    return tables.filter((table) => table.name.toLowerCase().includes(q));
  }, [tables, filter]);

  async function changeDatabase(next: string) {
    setDatabase(next);
    setSelectedTable("");
    setResult(null);
    setTableSchema(null);
    setPending(null);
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
    setTableSchema(null);
    setPending(null);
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

  async function loadPage(offset: number) {
    if (!selectedTable) return;
    setBusy(true);
    setError("");
    setEditCell(null);
    try {
      const next = await api.getDatabaseTablePage(
        db.id,
        database,
        schema,
        selectedTable,
        PAGE_SIZE,
        offset,
      );
      setResult(next);
      setPageOffset(offset);
      setRowFilter("");
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  async function openTable(table: string) {
    setSelectedTable(table);
    setMode("data");
    setResult(null);
    setTableSchema(null);
    setPending(null);
    setEditCell(null);
    setSaveError("");
    setError("");
    setMessage("");
    setRowFilter("");
    setBusy(true);
    try {
      const [ts, page] = await Promise.all([
        api.getDatabaseTableSchema(db.id, database, schema, table),
        api.getDatabaseTablePage(db.id, database, schema, table, PAGE_SIZE, 0),
      ]);
      setTableSchema(ts);
      setResult(page);
      setPageOffset(0);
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
    setError("");
    setMessage("");
    requestAnimationFrame(() => queryRef.current?.focus());
  }

  async function runQuery() {
    if (!query.trim()) return;
    setBusy(true);
    setError("");
    setMessage("");
    try {
      const next = await api.runDatabaseQuery(db.id, database, schema, query);
      setResult(next);
      setMessage(next.message);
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
      const count = await api.importDatabaseCSV(db.id, database, schema, selectedTable, content);
      setMessage(`Imported ${count} rows into ${selectedTable}.`);
      await refreshTables();
      await openTable(selectedTable);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
      if (importRef.current) importRef.current.value = "";
    }
  }

  const canEditTable = Boolean(!db.readOnly && tableSchema?.editable && selectedTable);
  const columnMeta = useMemo(() => {
    const map = new Map<string, ColumnMeta>();
    tableSchema?.columns.forEach((col) => map.set(col.name, col));
    return map;
  }, [tableSchema]);
  const pkColumns = useMemo(() => tableSchema?.primaryKey ?? [], [tableSchema]);

  function rowKeyFor(row: (string | null)[]): { key: string; identity: Record<string, string> } | null {
    if (!result || pkColumns.length === 0) return null;
    const identity: Record<string, string> = {};
    for (const pk of pkColumns) {
      const idx = result.columns.indexOf(pk);
      const value = idx >= 0 ? row[idx] : null;
      if (value === null || value === undefined) return null;
      identity[pk] = String(value);
    }
    return { key: pkColumns.map((pk) => `${pk}=${identity[pk]}`).join("|"), identity };
  }

  function startEdit(row: (string | null)[], rowIndex: number, colIndex: number) {
    if (!canEditTable || !result) return;
    const infoKeyRow = rowKeyFor(row);
    if (!infoKeyRow) {
      setSaveError("This row has no stable primary-key value, so editing is blocked to keep the update safe.");
      return;
    }
    if (pending && pending.rowKey !== infoKeyRow.key) {
      setSaveError("Save or discard your pending change on the other row before editing this one.");
      return;
    }
    if (!pending) {
      const original: Record<string, string | null> = {};
      result.columns.forEach((col, idx) => {
        original[col] = row[idx] ?? null;
      });
      setPending({
        rowKey: infoKeyRow.key,
        rowIndex,
        identity: infoKeyRow.identity,
        original,
        edits: {},
      });
    }
    const value = row[colIndex];
    setEditCell({ rowIndex, colIndex });
    setEditDraft(value === null || value === undefined ? "" : String(value));
    setSaveError("");
  }

  function commitEdit() {
    if (!editCell || !pending || !result) {
      setEditCell(null);
      return;
    }
    const col = result.columns[editCell.colIndex];
    const original = pending.original[col] ?? null;
    const originalText = original === null ? "" : String(original);
    const nextEdits = { ...pending.edits };
    if (editDraft === originalText) delete nextEdits[col];
    else nextEdits[col] = editDraft;
    setPending(Object.keys(nextEdits).length ? { ...pending, edits: nextEdits } : null);
    setEditCell(null);
    setEditDraft("");
  }

  function commitNull() {
    if (!editCell || !pending || !result) return;
    const col = result.columns[editCell.colIndex];
    const nextEdits = { ...pending.edits };
    if (pending.original[col] === null) delete nextEdits[col];
    else nextEdits[col] = null;
    setPending(Object.keys(nextEdits).length ? { ...pending, edits: nextEdits } : null);
    setEditCell(null);
    setEditDraft("");
  }

  function discardPending() {
    setPending(null);
    setEditCell(null);
    setSaveError("");
  }

  async function confirmSaveRow() {
    if (!pending || !result || !selectedTable) return;
    const changes = Object.entries(pending.edits).map(([column, value]) => ({ column, value }));
    const identity = Object.entries(pending.identity).map(([column, value]) => ({ column, value }));
    setBusy(true);
    setSaveError("");
    try {
      const res = await api.updateDatabaseRow(db.id, database, {
        schema,
        table: selectedTable,
        identity,
        changes,
      });
      setConfirmEdit(false);
      setPending(null);
      setMessage(res.message);
      await loadPage(pageOffset);
    } catch (e) {
      setSaveError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  async function confirmInsertRow() {
    if (!confirmInsert) return;
    setBusy(true);
    setInsertError("");
    try {
      const res = await api.insertDatabaseRow(db.id, database, confirmInsert);
      setConfirmInsert(null);
      setInsertOpen(false);
      setMessage(res.message);
      await loadPage(0);
    } catch (e) {
      setInsertError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  const visibleRows = useMemo(() => {
    if (!result) return [];
    const q = rowFilter.trim().toLowerCase();
    return result.rows
      .map((row, index) => ({ row, index }))
      .filter(({ row }) => !q || row.some((cell) => displayValue(cell).toLowerCase().includes(q)));
  }, [result, rowFilter]);

  const pendingCount = pending ? Object.keys(pending.edits).length : 0;
  const statusLabel = loading ? "Connecting…" : error ? (info ? "Reconnect failed" : "Connection error") : info ? "Connected" : "Disconnected";

  return (
    <div className="db-layout db-refresh">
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
        <div className="db-header">
          <div className="db-title-block">
            <div className="db-title-row">
              <span className="db-conn-name">{db.name}</span>
              <span className={`db-status-chip ${statusLabel === "Connected" ? "ok" : error ? "err" : ""}`}>
                <span className="db-status-dot" /> {statusLabel}
              </span>
              {db.readOnly && (
                <span className="db-badge">
                  <Icon name="lock" size={11} /> Read-only
                </span>
              )}
            </div>
            <span className="mono text-faint text-small">
              {ENGINE_LABEL[db.engine] ?? db.engine} · {endpoint(db)}
            </span>
          </div>
          <div className="db-header-actions">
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
        </div>

        <div className="db-tabbar">
          <div className="segmented">
            <button className={mode === "data" ? "active" : ""} onClick={() => setMode("data")}>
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
          <div className="db-connection-error">
            <Icon name="warning" size={14} />
            <span>{error}</span>
            <button className="btn secondary small" onClick={() => void connect()}>
              Try again
            </button>
          </div>
        )}

        {loading ? (
          <div className="db-empty">Connecting to {db.name}…</div>
        ) : !info ? (
          <div className="db-empty">
            <EmptyState
              title="Could not load this database"
              hint={error || "Check the connection details and try again."}
              mark={<Icon name="database" size={20} />}
              action={
                <button className="btn secondary" onClick={() => void connect()}>
                  Retry connection
                </button>
              }
            />
          </div>
        ) : mode === "data" ? (
          <>
            {!selectedTable ? (
              <div className="db-empty">
                <EmptyState
                  title="Select a table to browse its rows"
                  hint="Click a table in the sidebar. Rows load in pages so large tables stay fast."
                  mark={<Icon name="table" size={20} />}
                />
              </div>
            ) : db.readOnly ? (
              <div className="db-note">
                <Icon name="lock" size={13} />
                Read-only connection — browsing is available; editing and inserting are disabled.
              </div>
            ) : tableSchema && !tableSchema.editable ? (
              <div className="db-note warning">
                <Icon name="warning" size={13} />
                {tableSchema.reason || "Editing is blocked because this table has no primary key."}
              </div>
            ) : null}

            {selectedTable && result ? (
              <div className="db-grid-pane">
                <div className="db-grid-toolbar">
                  <div className="filter-search db-row-filter">
                    <Icon name="search" size={12} />
                    <input
                      placeholder="Filter rows on this page"
                      value={rowFilter}
                      onChange={(e) => setRowFilter(e.target.value)}
                    />
                  </div>
                  {result.columns.length > 0 && (
                    <span className="text-faint text-small">
                      {visibleRows.length} of {result.rows.length} rows · {result.message}
                    </span>
                  )}
                  <div className="spacer" />
                  {canEditTable && (
                    <button
                      className="btn primary small"
                      onClick={() => {
                        setInsertError("");
                        setInsertOpen(true);
                      }}
                      disabled={Boolean(pending) || busy}
                    >
                      <Icon name="plus" size={13} /> Insert row
                    </button>
                  )}
                </div>

                {saveError && !confirmEdit && (
                  <div className="form-error" style={{ margin: "8px 12px" }}>
                    {saveError}
                  </div>
                )}

                {result.columns.length === 0 ? (
                  <div className="db-empty">
                    {result.message || "Query OK."} · {result.durationMs} ms
                  </div>
                ) : (
                  <div className="db-grid-wrap">
                    <table className="db-grid">
                      <thead>
                        <tr>
                          {result.columns.map((column) => {
                            const meta = columnMeta.get(column);
                            return (
                              <th key={column} title={meta ? `${column} · ${meta.type}` : column}>
                                <span className="db-col-name">
                                  {meta?.primaryKey && <Icon name="key" size={11} />}
                                  {column}
                                </span>
                                {meta && <span className="db-col-type">{meta.type}</span>}
                              </th>
                            );
                          })}
                        </tr>
                      </thead>
                      <tbody>
                        {visibleRows.map(({ row, index: rowIndex }) => {
                          const rowKeyInfo = rowKeyFor(row);
                          const isPendingRow = Boolean(pending && pending.rowKey === rowKeyInfo?.key);
                          return (
                            <tr key={rowKeyInfo?.key ?? rowIndex} className={isPendingRow ? "pending-row" : ""}>
                              {row.map((cell, colIndex) => {
                                const column = result.columns[colIndex];
                                const meta = columnMeta.get(column);
                                const isEditing = Boolean(
                                  editCell && editCell.rowIndex === rowIndex && editCell.colIndex === colIndex,
                                );
                                const hasPending = Boolean(
                                  isPendingRow && pending && Object.prototype.hasOwnProperty.call(pending.edits, column),
                                );
                                const value = hasPending && pending ? pending.edits[column] : cell;
                                const nullable = meta?.nullable ?? true;
                                const cellClass = [
                                  "db-cell",
                                  canEditTable && !meta?.primaryKey ? "editable" : "",
                                  hasPending ? "changed" : "",
                                  isEditing ? "editing" : "",
                                ]
                                  .filter(Boolean)
                                  .join(" ");
                                return (
                                  <td
                                    key={colIndex}
                                    className={cellClass}
                                    title={isEditing ? undefined : displayValue(value)}
                                    onClick={() => {
                                      if (!isEditing && canEditTable && !meta?.primaryKey) startEdit(row, rowIndex, colIndex);
                                    }}
                                  >
                                    {isEditing ? (
                                      <div className="db-cell-editor">
                                        <input
                                          autoFocus
                                          className="db-cell-input"
                                          value={editDraft}
                                          placeholder={nullable ? "NULL" : ""}
                                          onChange={(e) => setEditDraft(e.target.value)}
                                          onKeyDown={(e) => {
                                            if (e.key === "Enter") {
                                              e.preventDefault();
                                              commitEdit();
                                            } else if (e.key === "Escape") {
                                              e.preventDefault();
                                              setEditCell(null);
                                            }
                                          }}
                                          onBlur={commitEdit}
                                        />
                                        {nullable && (
                                          <button
                                            type="button"
                                            className="db-null-btn"
                                            title="Set this cell to NULL"
                                            onMouseDown={(e) => {
                                              e.preventDefault();
                                              commitNull();
                                            }}
                                          >
                                            NULL
                                          </button>
                                        )}
                                      </div>
                                    ) : value === null ? (
                                      <span className="db-null">NULL</span>
                                    ) : (
                                      String(value)
                                    )}
                                  </td>
                                );
                              })}
                            </tr>
                          );
                        })}
                      </tbody>
                    </table>
                  </div>
                )}

                <div className="db-pagination">
                  <button
                    className="btn secondary small"
                    disabled={pageOffset === 0 || busy || Boolean(pending)}
                    onClick={() => void loadPage(Math.max(0, pageOffset - PAGE_SIZE))}
                  >
                    Previous
                  </button>
                  <span className="text-faint text-small">
                    {result.rows.length === 0
                      ? "No rows"
                      : `Rows ${pageOffset + 1}–${pageOffset + result.rows.length}`}
                  </span>
                  <button
                    className="btn secondary small"
                    disabled={result.rows.length < PAGE_SIZE || busy || Boolean(pending)}
                    onClick={() => void loadPage(pageOffset + PAGE_SIZE)}
                  >
                    Next
                  </button>
                </div>

                {pending && pendingCount > 0 && (
                  <div className="db-pending-bar">
                    <Icon name="edit" size={13} />
                    <span>
                      {pendingCount} pending {pendingCount === 1 ? "change" : "changes"} on this row
                      {pendingCount > 0 && pkColumns.length > 0 ? ` (${pkColumns.map((pk) => `${pk}=${pending.identity[pk]}`).join(", ")})` : ""}
                    </span>
                    <div className="spacer" />
                    <button className="btn secondary small" onClick={discardPending} disabled={busy}>
                      Discard
                    </button>
                    <button
                      className="btn primary small"
                      onClick={() => {
                        setSaveError("");
                        setConfirmEdit(true);
                      }}
                      disabled={busy}
                    >
                      Review &amp; save
                    </button>
                  </div>
                )}
              </div>
            ) : busy ? (
              <div className="db-empty">Loading rows…</div>
            ) : selectedTable ? (
              <div className="db-empty">No rows returned.</div>
            ) : null}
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
                {db.readOnly && (
                  <span className="text-faint text-small">
                    Read-only connection — only SELECT-style queries are allowed.
                  </span>
                )}
                <div className="spacer" />
                <button className="btn primary" onClick={() => void runQuery()} disabled={busy}>
                  {busy ? <Spinner size={13} /> : <Icon name="play" size={13} />} Run query
                </button>
              </div>
            </div>
            {result ? <ReadOnlyResult result={result} /> : <div className="db-empty">No results yet</div>}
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

      {insertOpen && tableSchema && selectedTable && (
        <InsertRowModal
          schema={tableSchema}
          table={selectedTable}
          onClose={() => setInsertOpen(false)}
          onReview={(values) => {
            setInsertError("");
            setInsertOpen(false);
            setConfirmInsert({ schema, table: selectedTable, values });
          }}
        />
      )}

      {confirmEdit && pending && result && selectedTable && (
        <Modal
          title="Confirm row update"
          onClose={() => {
            if (!busy) setConfirmEdit(false);
          }}
          footer={
            <>
              <button
                className="btn secondary"
                type="button"
                onClick={() => setConfirmEdit(false)}
                disabled={busy}
              >
                Back
              </button>
              <button
                className="btn primary"
                type="button"
                onClick={() => void confirmSaveRow()}
                disabled={busy}
              >
                {busy ? <Spinner size={13} /> : "Save changes"}
              </button>
            </>
          }
        >
          <div className="db-confirm">
            <p className="db-confirm-target">
              <strong>Table:</strong> <span className="mono">{schema ? `${schema}.` : ""}{selectedTable}</span>
            </p>
            <p className="db-confirm-target">
              <strong>Row identity:</strong>{" "}
              <span className="mono">
                {pkColumns.map((pk) => `${pk} = ${pending.identity[pk]}`).join(", ")}
              </span>
            </p>
            <table className="db-confirm-table">
              <thead>
                <tr>
                  <th>Column</th>
                  <th>Old value</th>
                  <th>New value</th>
                </tr>
              </thead>
              <tbody>
                {Object.entries(pending.edits).map(([column, value]) => (
                  <tr key={column}>
                    <td className="mono">{column}</td>
                    <td>{pending.original[column] === null ? <span className="db-null">NULL</span> : String(pending.original[column])}</td>
                    <td className="db-confirm-new">{value === null ? <span className="db-null">NULL</span> : String(value)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <p className="text-faint text-small">
              Only this row, matched by its primary key, will be updated with parameterised SQL. Nothing else changes.
            </p>
            {saveError && <div className="form-error">{saveError}</div>}
          </div>
        </Modal>
      )}

      {confirmInsert && tableSchema && selectedTable && (
        <Modal
          title="Confirm new row"
          onClose={() => {
            if (!busy) setConfirmInsert(null);
          }}
          footer={
            <>
              <button
                className="btn secondary"
                type="button"
                onClick={() => setConfirmInsert(null)}
                disabled={busy}
              >
                Back
              </button>
              <button
                className="btn primary"
                type="button"
                onClick={() => void confirmInsertRow()}
                disabled={busy}
              >
                {busy ? <Spinner size={13} /> : "Insert row"}
              </button>
            </>
          }
        >
          <div className="db-confirm">
            <p className="db-confirm-target">
              <strong>Table:</strong> <span className="mono">{schema ? `${schema}.` : ""}{selectedTable}</span>
            </p>
            <table className="db-confirm-table">
              <thead>
                <tr>
                  <th>Column</th>
                  <th>Value to insert</th>
                </tr>
              </thead>
              <tbody>
                {tableSchema.columns.map((col) => {
                  const supplied = confirmInsert.values.find((v) => v.column === col.name);
                  return (
                    <tr key={col.name}>
                      <td className="mono">{col.name}</td>
                      <td>
                        {supplied
                          ? supplied.value === null
                            ? <span className="db-null">NULL</span>
                            : String(supplied.value)
                          : col.autoIncrement
                            ? "Auto-generated"
                            : <span className="text-faint">{col.hasDefault ? col.default || "Default" : "NULL"}</span>}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
            <p className="text-faint text-small">
              One new row will be inserted with parameterised SQL. Existing rows are not changed.
            </p>
            {insertError && <div className="form-error">{insertError}</div>}
          </div>
        </Modal>
      )}
    </div>
  );
}

function ReadOnlyResult(props: { result: QueryResult }) {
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

function InsertRowModal(props: {
  schema: DatabaseTableSchema;
  table: string;
  onClose: () => void;
  onReview: (values: DatabaseRowInsertInput["values"]) => void;
}) {
  const [values, setValues] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const usable = props.schema.columns.filter((col) => !col.autoIncrement);

  function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    const payload: DatabaseRowInsertInput["values"] = [];
    for (const col of usable) {
      const raw = values[col.name] ?? "";
      const required = !col.nullable && !col.hasDefault && !col.autoIncrement;
      if (required && raw.trim() === "") {
        setError(`Column “${col.name}” is required. Enter a value before inserting.`);
        return;
      }
      if (raw !== "") payload.push({ column: col.name, value: raw });
    }
    props.onReview(payload);
  }

  return (
    <Modal
      title={`Insert row · ${props.table}`}
      onClose={props.onClose}
      footer={
        <>
          <button className="btn secondary" type="button" onClick={props.onClose}>
            Cancel
          </button>
          <button className="btn primary" type="submit" form="insert-row-form">
            Review row
          </button>
        </>
      }
    >
      <form id="insert-row-form" className="form-grid db-insert-form" onSubmit={submit}>
        {usable.map((col) => {
          const required = !col.nullable && !col.hasDefault && !col.autoIncrement;
          return (
            <label className="field" key={col.name}>
              <span>
                <span className="mono">{col.name}</span>
                {required && <strong className="db-required"> *</strong>}
                <span className="db-insert-type">{col.type}{col.primaryKey ? " · primary key" : ""}</span>
              </span>
              <input
                placeholder={
                  required
                    ? "Required"
                    : col.hasDefault
                      ? `Default: ${col.default || "set"}`
                      : col.nullable
                        ? "Leave blank for NULL"
                        : ""
                }
                value={values[col.name] ?? ""}
                onChange={(e) => setValues((prev) => ({ ...prev, [col.name]: e.target.value }))}
              />
            </label>
          );
        })}
        {props.schema.columns.some((col) => col.autoIncrement) && (
          <p className="text-faint text-small">
            Auto-generated columns are filled by the database automatically.
          </p>
        )}
        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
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

        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}

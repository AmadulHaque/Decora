import { useMemo, useRef, useState } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import { formatDate } from "../lib/money";
import type {
  Dashboard as DashboardData,
  DatabaseRecord,
  DomainListResult,
  DomainSummary,
  BackupJob,
  BackupsSummary,
  FinanceRoute,
  NoteMeta,
  ServerInput,
  ServerRecord,
} from "../lib/types";
import { expiryDaysText, expiryTone } from "../lib/domains";
import { formatRelativeTime, jobSourceLabel, runStatusLabel, runStatusTone } from "../lib/backups";
import { Icon, Money } from "../components/ui";
import ConfirmDialog from "../components/ConfirmDialog";
import { useCachedQuery } from "../lib/cache";
import { SERVICE_META, type ServiceId } from "../lib/services";
import { toast } from "../lib/toast";
import ServerForm from "../components/ServerForm";
import DatabaseForm from "../components/DatabaseForm";

const ENGINE_LABEL: Record<string, string> = {
  postgresql: "PostgreSQL",
  mysql: "MySQL / MariaDB",
  sqlite: "SQLite",
};

function serverInput(server: ServerRecord, groupName?: string): ServerInput {
  return {
    name: server.name,
    host: server.host,
    port: server.port,
    username: server.username,
    authType: server.authType,
    keyPath: server.keyPath || undefined,
    useAgent: server.useAgent || undefined,
    groupName: groupName === undefined ? server.groupName : groupName,
  };
}

export default function Home(props: {
  i18n: I18n;
  brandName: string;
  brandIcon?: string;
  refreshKey: number;
  servers: ServerRecord[];
  databases: DatabaseRecord[];
  notes: NoteMeta[];
  onOpenFinance: (route: FinanceRoute) => void;
  onNewTransaction: () => void;
  onOpenServer: (server: ServerRecord) => void;
  onOpenLocal: () => void;
  onOpenDatabase: (database: DatabaseRecord) => void;
  onOpenNotes: (noteId?: string) => void;
  onOpenDomains: (domainId?: string) => void;
  onOpenBackups: () => void;
  onDataChanged: () => void;
  enabledServices: ServiceId[];
  onOpenSettings: () => void;
}) {
  const { t, bengaliNumerals } = props.i18n;
  const domainsEnabled = props.enabledServices.includes("domains");
  const backupsEnabled = props.enabledServices.includes("backups");
  const dashboard = useCachedQuery<DashboardData>(
    "home:dashboard",
    () => api.getDashboard(),
    props.refreshKey,
  );
  const domainsSummary = useCachedQuery<DomainSummary>(
    "home:domains:summary",
    () => api.getDomainsSummary(),
    props.refreshKey,
    domainsEnabled,
  );
  const domainsList = useCachedQuery<DomainListResult>(
    "home:domains:upcoming",
    () => api.getDomains({ sort: "expiry", limit: 4 }),
    props.refreshKey,
    domainsEnabled,
  );
  const backupsSummary = useCachedQuery<BackupsSummary>(
    "home:backups:summary",
    () => api.getBackupsSummary(),
    props.refreshKey,
    backupsEnabled,
  );
  const backupJobs = useCachedQuery<BackupJob[]>(
    "home:backups:jobs",
    () => api.getBackupJobs(),
    props.refreshKey,
    backupsEnabled,
  );
  const backupSummary = backupsSummary.data;
  const backupAttention =
    (backupSummary?.failedLastJobs ?? 0) + (backupSummary?.overdueJobs ?? 0);
  const backupMissed = backupSummary?.missedDue ?? 0;
  const domainSummary = domainsSummary.data;
  const domainSoon = (domainSummary?.expiringSoon ?? 0) + (domainSummary?.sslExpiringSoon ?? 0);
  const domainExpired = (domainSummary?.expired ?? 0) + (domainSummary?.sslExpired ?? 0);
  const data = dashboard.data ?? null;
  const [actionError, setActionError] = useState("");
  const error = actionError || dashboard.error;
  const [serverFilter, setServerFilter] = useState("");
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({});

  const [serverFormOpen, setServerFormOpen] = useState(false);
  const [editingServer, setEditingServer] = useState<ServerRecord | undefined>();
  const [databaseFormOpen, setDatabaseFormOpen] = useState(false);
  const [editingDatabase, setEditingDatabase] = useState<DatabaseRecord | undefined>();
  const [pendingServerDelete, setPendingServerDelete] = useState<ServerRecord | null>(null);
  const [pendingDatabaseDelete, setPendingDatabaseDelete] = useState<DatabaseRecord | null>(null);
  const [hiddenServerIds, setHiddenServerIds] = useState<Set<string>>(new Set());
  const [hiddenDatabaseIds, setHiddenDatabaseIds] = useState<Set<string>>(new Set());

  const visibleServers = useMemo(
    () => props.servers.filter((server) => !hiddenServerIds.has(server.id)),
    [props.servers, hiddenServerIds],
  );
  const visibleDatabases = useMemo(
    () => props.databases.filter((database) => !hiddenDatabaseIds.has(database.id)),
    [props.databases, hiddenDatabaseIds],
  );

  const [draggingId, setDraggingId] = useState<string | null>(null);
  const [dropRow, setDropRow] = useState<string | null>(null);
  const [dropGroup, setDropGroup] = useState<string | null>(null);
  const importRef = useRef<HTMLInputElement | null>(null);
  const enabledSet = useMemo(() => new Set(props.enabledServices), [props.enabledServices]);
  const disabledServices = SERVICE_META.filter(
    (service) => !enabledSet.has(service.id),
  );

  function toggleSection(id: string) {
    setCollapsed((prev) => ({ ...prev, [id]: !prev[id] }));
  }

  function scrollToSection(id: string) {
    document.getElementById(`home-${id}`)?.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  function openService(id: ServiceId) {
    switch (id) {
      case "finance":
        props.onOpenFinance("dashboard");
        break;
      case "notes":
        props.onOpenNotes();
        break;
      case "servers":
        scrollToSection("servers");
        break;
      case "databases":
        scrollToSection("databases");
        break;
      case "domains":
        props.onOpenDomains();
        break;
      case "backups":
        props.onOpenBackups();
        break;
    }
  }

  function serviceMeta(id: ServiceId) {
    switch (id) {
      case "finance":
        return (
          <>
            {data ? <Money amount={data.totalBalance} bengali={bengaliNumerals} /> : "—"}
            {" · "}
            {data?.accounts.length ?? 0} accounts
          </>
        );
      case "servers":
        return `${visibleServers.length} saved · Local terminal`;
      case "databases":
        return `${visibleDatabases.length} connections`;
      case "domains": {
        const total = domainSummary?.total ?? 0;
        const warning =
          domainSoon > 0
            ? `${domainSoon} expiring soon`
            : domainExpired > 0
              ? `${domainExpired} expired`
              : "";
        return (
          <>
            {warning ? `${total} · ` : `${total} domains`}
            {warning && <span className="dom-home-warn">{warning}</span>}
          </>
        );
      }
      case "backups": {
        const last = backupSummary?.lastSuccessAt
          ? formatRelativeTime(backupSummary.lastSuccessAt)
          : "No backups";
        const warning =
          backupMissed > 0
            ? `${backupMissed} missed`
            : (backupSummary?.overdueJobs ?? 0) > 0
              ? `${backupSummary?.overdueJobs} overdue`
              : (backupSummary?.failedLastJobs ?? 0) > 0
                ? `${backupSummary?.failedLastJobs} failed`
                : "";
        return (
          <>
            {last}
            {warning && <span className="bkp-home-warn"> · {warning}</span>}
          </>
        );
      }
      case "notes":
        return `${props.notes.length} pages`;
    }
  }

  function serviceCtaLabel(id: ServiceId): string {
    switch (id) {
      case "finance":
        return "Open dashboard";
      case "servers":
        return "View servers";
      case "databases":
        return "View databases";
      case "domains":
        return "Open domains";
      case "backups":
        return "Open backups";
      case "notes":
        return "Open notes";
    }
  }

  const groups = useMemo(() => {
    const q = serverFilter.trim().toLowerCase();
    const filtered = visibleServers.filter((s) =>
      !q
        ? true
        : s.name.toLowerCase().includes(q) ||
          s.host.toLowerCase().includes(q) ||
          s.username.toLowerCase().includes(q) ||
          (s.groupName ?? "").toLowerCase().includes(q),
    );
    const map = new Map<string, ServerRecord[]>();
    for (const s of filtered) {
      const key = s.groupName || "";
      const list = map.get(key) ?? [];
      list.push(s);
      map.set(key, list);
    }
    const entries = [...map.entries()];
    entries.sort(([a], [b]) => {
      if (a === "") return 1;
      if (b === "") return -1;
      return a.localeCompare(b);
    });
    return entries;
  }, [visibleServers, serverFilter]);

  const groupNames = useMemo(
    () => [...new Set(visibleServers.map((s) => s.groupName).filter(Boolean))] as string[],
    [visibleServers],
  );

  const serversById = useMemo(() => {
    const map: Record<string, ServerRecord> = {};
    for (const s of visibleServers) map[s.id] = s;
    return map;
  }, [visibleServers]);

  async function dropOnRow(target: ServerRecord) {
    const dragged = draggingId ? serversById[draggingId] : undefined;
    setDraggingId(null);
    setDropRow(null);
    setDropGroup(null);
    if (!dragged || dragged.id === target.id) return;
    try {
      if ((dragged.groupName ?? "") !== (target.groupName ?? "")) {
        await api.updateServer(dragged.id, serverInput(dragged, target.groupName ?? ""));
      }
      const order = visibleServers.filter((s) => s.id !== dragged.id);
      const index = order.findIndex((s) => s.id === target.id);
      order.splice(Math.max(0, index), 0, dragged);
      await api.reorderServers(order.map((s) => s.id));
      props.onDataChanged();
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }

  async function dropOnGroup(group: string) {
    const dragged = draggingId ? serversById[draggingId] : undefined;
    setDraggingId(null);
    setDropGroup(null);
    setDropRow(null);
    if (!dragged || (dragged.groupName ?? "") === group) return;
    try {
      await api.updateServer(dragged.id, serverInput(dragged, group));
      props.onDataChanged();
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }

  async function deleteServer(server: ServerRecord) {
    await api.deleteServer(server.id);
    setHiddenServerIds((prev) => new Set(prev).add(server.id));
    toast(`Deleted “${server.name}” — saved connection removed`);
    props.onDataChanged();
  }

  async function deleteDatabase(db: DatabaseRecord) {
    await api.deleteDatabase(db.id);
    setHiddenDatabaseIds((prev) => new Set(prev).add(db.id));
    toast(`Deleted “${db.name}” — saved connection removed`);
    props.onDataChanged();
  }

  async function newPage() {
    try {
      const note = await api.createNote("Untitled", "", "notes");
      props.onDataChanged();
      props.onOpenNotes(note.id);
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }

  async function importServers(file: File) {
    try {
      const text = await file.text();
      const parsed = JSON.parse(text) as unknown;
      const list = Array.isArray(parsed)
        ? parsed
        : Array.isArray((parsed as { servers?: unknown[] }).servers)
          ? (parsed as { servers: unknown[] }).servers
          : null;
      if (!list) throw new Error("Expected a JSON array of servers or { servers: [] }.");
      let added = 0;
      for (const raw of list) {
        const item = raw as Record<string, unknown>;
        const authType = item.authType === "password" ? "password" : "key";
        await api.createServer({
          name: String(item.name ?? item.host ?? "Imported server"),
          host: String(item.host ?? ""),
          port: Number(item.port ?? 22),
          username: String(item.username ?? "root"),
          authType,
          groupName: item.group ? String(item.group) : undefined,
          keyPath: item.keyPath ? String(item.keyPath) : authType === "key" ? "~/.ssh/id_ed25519" : undefined,
          password: item.password ? String(item.password) : undefined,
          keyPassphrase: item.keyPassphrase ? String(item.keyPassphrase) : undefined,
        });
        added++;
      }
      props.onDataChanged();
      if (added === 0) setActionError("No servers found in that file.");
    } catch (e) {
      setActionError(errorMessage(e));
    } finally {
      if (importRef.current) importRef.current.value = "";
    }
  }

  return (
    <div className="scroll-page">
      <div className="home">
        <div className="home-inner">
          <div className="home-hero">
            <div>
              <div className="home-title">{props.brandName || "Decora"}</div>
            </div>
            {props.brandIcon && (
              <span className="brand-preview" style={{ width: 48, height: 48 }}>
                <img src={props.brandIcon} alt="" />
              </span>
            )}
          </div>

          {error && (
            <div className="form-error" style={{ marginBottom: 16 }}>
              {error === "backend_unavailable" ? t("common.backendUnavailable") : error}
            </div>
          )}

          <section className="your-services">
            <div className="home-section-head">
              <div>
                <div className="home-section-title">
                  <Icon name="layers" size={15} />
                  Your services
                  <span className="home-section-count">{props.enabledServices.length}</span>
                </div>
              </div>
              <div className="home-section-actions">
                {disabledServices.length > 0 && (
                  <button className="btn secondary small" onClick={props.onOpenSettings}>
                    <Icon name="plus" size={13} /> Add services
                  </button>
                )}
              </div>
            </div>

            {props.enabledServices.length === 0 ? (
              <div className="service-hub-empty">
                <span className="service-hub-empty-icon">
                  <Icon name="layers" size={22} />
                </span>
                <div className="service-hub-empty-title">Choose your services</div>
                <p className="text-muted text-small">
                  Pick what you want on Home. You can add or remove services at any time.
                </p>
                <button className="btn primary" onClick={props.onOpenSettings}>
                  Choose services
                </button>
              </div>
            ) : (
              <div className="service-hub-grid">
                {SERVICE_META.filter((service) => enabledSet.has(service.id)).map((service) => (
                  <button
                    type="button"
                    className={`service-hub-card service-${service.id}`}
                    key={service.id}
                    aria-label={`${service.label} service`}
                    onClick={() => openService(service.id)}
                  >
                    <span className="service-hub-icon">
                      <Icon name={service.icon} size={20} />
                    </span>
                    <span className="service-hub-main">
                      <span className="service-hub-title">{service.label}</span>
                      <span className="service-hub-meta">{serviceMeta(service.id)}</span>
                    </span>
                    <span
                      className="service-hub-cta"
                      title={serviceCtaLabel(service.id)}
                    >
                      <Icon name="chevronRight" size={13} />
                    </span>
                  </button>
                ))}
              </div>
            )}
          </section>

          {/* Servers */}
          <section
            id="home-servers"
            className={`home-section ${enabledSet.has("servers") ? "" : "service-off"} ${
              collapsed.servers ? "collapsed" : ""
            }`}
          >
            <div className="home-section-head">
              <div className="home-section-title">
                <button
                  type="button"
                  className="home-section-toggle"
                  aria-expanded={!collapsed.servers}
                  aria-label="Toggle Servers"
                  onClick={() => toggleSection("servers")}
                >
                  <Icon name={collapsed.servers ? "chevronRight" : "chevronDown"} size={13} />
                </button>
                <Icon name="server" size={15} />
                Servers
                <span className="home-section-count">{visibleServers.length}</span>
              </div>
              <div className="home-section-actions">
                <div className="filter-search">
                  <Icon name="search" size={13} />
                  <input
                    placeholder="Filter servers"
                    value={serverFilter}
                    onChange={(e) => setServerFilter(e.target.value)}
                  />
                </div>
                <button className="btn secondary small" onClick={props.onOpenLocal}>
                  <Icon name="terminal" size={13} /> Local terminal
                </button>
                <button className="btn secondary small" onClick={() => importRef.current?.click()}>
                  <Icon name="upload" size={13} /> Import
                </button>
                <input
                  ref={importRef}
                  type="file"
                  accept="application/json,.json"
                  hidden
                  onChange={(e) => {
                    const file = e.target.files?.[0];
                    if (file) void importServers(file);
                  }}
                />
                <button
                  className="btn primary small"
                  onClick={() => {
                    setEditingServer(undefined);
                    setServerFormOpen(true);
                  }}
                >
                  <Icon name="plus" size={13} /> Add server
                </button>
              </div>
            </div>

            <div className="service-card">
              {visibleServers.length === 0 ? (
                <div className="home-empty">
                  No servers yet. Add one to open SSH terminals, files and service status.
                </div>
              ) : groups.length === 0 ? (
                <div className="home-empty">No servers match “{serverFilter}”.</div>
              ) : (
                groups.map(([group, list]) => (
                  <div key={group || "ungrouped"}>
                    <div
                      className="group-head"
                      onDragOver={(e) => {
                        if (!draggingId) return;
                        e.preventDefault();
                        setDropGroup(group);
                      }}
                      onDragLeave={() => setDropGroup((g) => (g === group ? null : g))}
                      onDrop={(e) => {
                        e.preventDefault();
                        void dropOnGroup(group);
                      }}
                      style={
                        dropGroup === group && draggingId
                          ? { background: "var(--accent-soft)", color: "var(--accent-text)" }
                          : undefined
                      }
                    >
                      <Icon name="folder" size={12} />
                      {group || "Ungrouped"}
                      <span className="home-section-count">{list.length}</span>
                    </div>
                    {list.map((server) => (
                      <div
                        key={server.id}
                        className={`service-row ${draggingId === server.id ? "dragging" : ""} ${
                          dropRow === server.id ? "drop-before" : ""
                        }`}
                        draggable={!serverFilter}
                        onDragStart={(e) => {
                          setDraggingId(server.id);
                          e.dataTransfer.effectAllowed = "move";
                          e.dataTransfer.setData("text/plain", server.id);
                        }}
                        onDragEnd={() => {
                          setDraggingId(null);
                          setDropRow(null);
                          setDropGroup(null);
                        }}
                        onDragOver={(e) => {
                          if (!draggingId || draggingId === server.id) return;
                          e.preventDefault();
                          setDropRow(server.id);
                        }}
                        onDragLeave={() => setDropRow((r) => (r === server.id ? null : r))}
                        onDrop={(e) => {
                          e.preventDefault();
                          void dropOnRow(server);
                        }}
                        onDoubleClick={() => props.onOpenServer(server)}
                      >
                        <span className="row-avatar">
                          <Icon name="server" size={14} />
                        </span>
                        <div className="row-main">
                          <div className="row-title">{server.name}</div>
                          <div className="row-meta mono">
                            {server.username}@{server.host}
                            {server.port !== 22 ? `:${server.port}` : ""}
                          </div>
                        </div>
                        <div className="row-actions">
                          <button
                            className="btn small"
                            title={`Connect to ${server.name}`}
                            onClick={() => props.onOpenServer(server)}
                          >
                            Connect
                          </button>
                          <button
                            className="icon-button small"
                            title="Edit server"
                            aria-label={`Edit ${server.name}`}
                            onClick={() => {
                              setEditingServer(server);
                              setServerFormOpen(true);
                            }}
                          >
                            <Icon name="edit" size={14} />
                          </button>
                          <button
                            className="icon-button small danger"
                            title="Delete server"
                            aria-label={`Delete ${server.name}`}
                            onClick={() => setPendingServerDelete(server)}
                          >
                            <Icon name="trash" size={14} />
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                ))
              )}
            </div>
          </section>

          {/* Databases */}
          <section
            id="home-databases"
            className={`home-section ${enabledSet.has("databases") ? "" : "service-off"} ${
              collapsed.databases ? "collapsed" : ""
            }`}
          >
            <div className="home-section-head">
              <div className="home-section-title">
                <button
                  type="button"
                  className="home-section-toggle"
                  aria-expanded={!collapsed.databases}
                  aria-label="Toggle Databases"
                  onClick={() => toggleSection("databases")}
                >
                  <Icon name={collapsed.databases ? "chevronRight" : "chevronDown"} size={13} />
                </button>
                <Icon name="database" size={15} />
                Databases
                <span className="home-section-count">{visibleDatabases.length}</span>
              </div>
              <div className="home-section-actions">
                <button
                  className="btn primary small"
                  onClick={() => {
                    setEditingDatabase(undefined);
                    setDatabaseFormOpen(true);
                  }}
                >
                  <Icon name="plus" size={13} /> Add database
                </button>
              </div>
            </div>

            <div className="service-card">
              {visibleDatabases.length === 0 ? (
                <div className="home-empty">
                  No database connections yet. PostgreSQL, MySQL/MariaDB and SQLite are
                  supported, direct or through a saved server.
                </div>
              ) : (
                visibleDatabases.map((db) => {
                  const via = db.serverId ? serversById[db.serverId] : undefined;
                  const meta =
                    db.engine === "sqlite"
                      ? `${ENGINE_LABEL[db.engine]} · ${db.filePath || "—"}`
                      : `${ENGINE_LABEL[db.engine]} · ${db.username}@${db.host}:${db.port}/${db.databaseName}`;
                  return (
                    <div className="service-row" key={db.id} onDoubleClick={() => props.onOpenDatabase(db)}>
                      <span className="row-avatar">
                        <Icon name="database" size={14} />
                      </span>
                      <div className="row-main">
                        <div className="row-title">{db.name}</div>
                        <div className="row-meta">
                          {meta}
                          {via ? ` · via ${via.name}` : ""}
                        </div>
                      </div>
                      <div className="row-actions">
                        <button
                          className="btn small"
                          title={`Connect to ${db.name}`}
                          onClick={() => props.onOpenDatabase(db)}
                        >
                          Connect
                        </button>
                        <button
                          className="icon-button small"
                          title="Edit database"
                          aria-label={`Edit ${db.name}`}
                          onClick={() => {
                            setEditingDatabase(db);
                            setDatabaseFormOpen(true);
                          }}
                        >
                          <Icon name="edit" size={14} />
                        </button>
                        <button
                          className="icon-button small danger"
                          title="Delete database"
                          aria-label={`Delete ${db.name}`}
                          onClick={() => setPendingDatabaseDelete(db)}
                        >
                          <Icon name="trash" size={14} />
                        </button>
                      </div>
                    </div>
                  );
                })
              )}
            </div>
          </section>

          {/* Domains */}
          <section
            id="home-domains"
            className={`home-section ${enabledSet.has("domains") ? "" : "service-off"} ${
              collapsed.domains ? "collapsed" : ""
            }`}
          >
            <div className="home-section-head">
              <div className="home-section-title">
                <button
                  type="button"
                  className="home-section-toggle"
                  aria-expanded={!collapsed.domains}
                  aria-label="Toggle Domains"
                  onClick={() => toggleSection("domains")}
                >
                  <Icon name={collapsed.domains ? "chevronRight" : "chevronDown"} size={13} />
                </button>
                <Icon name="globe" size={15} />
                Domains
                <span className="home-section-count">{domainSummary?.total ?? 0}</span>
              </div>
              <div className="home-section-actions">
                {(domainSoon > 0 || domainExpired > 0) && (
                  <span className="dom-home-alert">
                    <span className={`status-dot ${domainExpired > 0 ? "error" : "warn"}`} />
                    {domainExpired > 0
                      ? `${domainExpired} expired`
                      : `${domainSoon} expiring soon`}
                  </span>
                )}
                <button
                  className="btn secondary small"
                  onClick={() => props.onOpenDomains()}
                >
                  <Icon name="globe" size={13} /> Open domains
                </button>
              </div>
            </div>

            <div className="service-card">
              {!domainsList.data || domainsList.data.domains.length === 0 ? (
                <div className="home-empty">No domains yet.</div>
              ) : (
                domainsList.data.domains.map((domain) => (
                  <div className="service-row" key={domain.id}>
                    <span className="row-avatar">
                      <Icon name="globe" size={14} />
                    </span>
                    <div className="row-main">
                      <div className="row-title">{domain.name}</div>
                      <div className="row-meta">
                        <span className={`dom-tone-${expiryTone(domain.expiryStatus)}`}>
                          {expiryDaysText(domain.daysLeft)}
                        </span>
                        {domain.registrar ? ` · ${domain.registrar}` : ""}
                      </div>
                    </div>
                    <div className="row-actions">
                      <button
                        className="btn small"
                        onClick={() => props.onOpenDomains(domain.id)}
                      >
                        Open
                      </button>
                    </div>
                  </div>
                ))
              )}
            </div>
          </section>

          {/* Backups */}
          <section
            id="home-backups"
            className={`home-section ${enabledSet.has("backups") ? "" : "service-off"} ${
              collapsed.backups ? "collapsed" : ""
            }`}
          >
            <div className="home-section-head">
              <div className="home-section-title">
                <button
                  type="button"
                  className="home-section-toggle"
                  aria-expanded={!collapsed.backups}
                  aria-label="Toggle Backups"
                  onClick={() => toggleSection("backups")}
                >
                  <Icon name={collapsed.backups ? "chevronRight" : "chevronDown"} size={13} />
                </button>
                <Icon name="shield" size={15} />
                Backups
                <span className="home-section-count">{backupSummary?.totalJobs ?? 0}</span>
              </div>
              <div className="home-section-actions">
                {(backupMissed > 0 || backupAttention > 0) && (
                  <span className="bkp-home-alert">
                    <span className={`status-dot ${backupMissed > 0 || backupAttention > 0 ? "error" : "warn"}`} />
                    {backupMissed > 0
                      ? `${backupMissed} missed`
                      : `${backupAttention} need attention`}
                  </span>
                )}
                <button className="btn secondary small" onClick={props.onOpenBackups}>
                  <Icon name="shield" size={13} /> Open backups
                </button>
              </div>
            </div>

            <div className="service-card">
              {!backupJobs.data || backupJobs.data.length === 0 ? (
                <div className="home-empty">No backup jobs yet.</div>
              ) : (
                backupJobs.data.slice(0, 4).map((job) => (
                  <div className="service-row" key={job.id}>
                    <span className="row-avatar">
                      <Icon name="shield" size={14} />
                    </span>
                    <div className="row-main">
                      <div className="row-title">{job.name}</div>
                      <div className="row-meta">
                        {jobSourceLabel(job)} ·{" "}
                        <span className={`bkp-tone-${runStatusTone(job.lastRun?.status)}`}>
                          {runStatusLabel(job.lastRun?.status)}
                        </span>
                      </div>
                    </div>
                    <div className="row-actions">
                      <button className="btn small" onClick={props.onOpenBackups}>
                        Open
                      </button>
                    </div>
                  </div>
                ))
              )}
            </div>
          </section>

          {/* Finance */}
          <section
            id="home-finance"
            className={`home-section ${enabledSet.has("finance") ? "" : "service-off"} ${
              collapsed.finance ? "collapsed" : ""
            }`}
          >
            <div className="home-section-head">
              <div className="home-section-title">
                <button
                  type="button"
                  className="home-section-toggle"
                  aria-expanded={!collapsed.finance}
                  aria-label="Toggle Finance"
                  onClick={() => toggleSection("finance")}
                >
                  <Icon name={collapsed.finance ? "chevronRight" : "chevronDown"} size={13} />
                </button>
                <Icon name="wallet" size={15} />
                Finance
              </div>
              <div className="home-section-actions">
                <button className="btn primary small" onClick={props.onNewTransaction}>
                  <Icon name="plus" size={13} /> Add transaction
                </button>
              </div>
            </div>

            <div className="service-card">
              <div className="finance-mini">
                <div className="finance-mini-cell">
                  <div className="finance-mini-label">Balance</div>
                  <div className="finance-mini-value">
                    {data ? <Money amount={data.totalBalance} bengali={bengaliNumerals} /> : "—"}
                  </div>
                </div>
                <div className="finance-mini-cell">
                  <div className="finance-mini-label">Income this month</div>
                  <div className="finance-mini-value">
                    {data ? <Money amount={data.monthIncome} bengali={bengaliNumerals} /> : "—"}
                  </div>
                </div>
                <div className="finance-mini-cell">
                  <div className="finance-mini-label">Expenses this month</div>
                  <div className="finance-mini-value">
                    {data ? <Money amount={data.monthExpense} bengali={bengaliNumerals} /> : "—"}
                  </div>
                </div>
              </div>

              {(
                [
                  ["dashboard", "dashboard"],
                  ["transactions", "list"],
                  ["accounts", "wallet"],
                  ["categories", "layers"],
                ] as [FinanceRoute, string][]
              ).map(([route, icon]) => (
                <div className="service-row" key={route}>
                  <span className="row-avatar">
                    <Icon name={icon} size={14} />
                  </span>
                  <div className="row-main">
                    <div className="row-title">{t(`nav.${route}`)}</div>
                  </div>
                  <div className="row-actions">
                    <button className="btn small" onClick={() => props.onOpenFinance(route)}>
                      Open
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </section>

          {/* Notes */}
          <section
            id="home-notes"
            className={`home-section ${enabledSet.has("notes") ? "" : "service-off"} ${
              collapsed.notes ? "collapsed" : ""
            }`}
          >
            <div className="home-section-head">
              <div className="home-section-title">
                <button
                  type="button"
                  className="home-section-toggle"
                  aria-expanded={!collapsed.notes}
                  aria-label="Toggle Notes"
                  onClick={() => toggleSection("notes")}
                >
                  <Icon name={collapsed.notes ? "chevronRight" : "chevronDown"} size={13} />
                </button>
                <Icon name="notes" size={15} />
                Notes
                <span className="home-section-count">{props.notes.length}</span>
              </div>
              <div className="home-section-actions">
                <button className="btn primary small" onClick={() => void newPage()}>
                  <Icon name="plus" size={13} /> New page
                </button>
              </div>
            </div>

            <div className="service-card">
              {props.notes.length === 0 ? (
                <div className="home-empty">
                  No pages yet
                </div>
              ) : (
                props.notes.map((note) => (
                  <div className="service-row" key={note.id}>
                    <span className="row-avatar">
                      <Icon name="file" size={14} />
                    </span>
                    <div className="row-main">
                      <div className="row-title">{note.title || "Untitled"}</div>
                      <div className="row-meta">
                        {note.preview || "Empty page"} ·{" "}
                        {note.updatedAt
                          ? formatDate(note.updatedAt.slice(0, 10), bengaliNumerals)
                          : "—"}
                      </div>
                    </div>
                    <div className="row-actions">
                      <button className="note-row-open" onClick={() => props.onOpenNotes(note.id)}>
                        Open
                      </button>
                    </div>
                  </div>
                ))
              )}
            </div>
          </section>
        </div>
      </div>

      {serverFormOpen && (
        <ServerForm
          editing={editingServer}
          groups={groupNames}
          onClose={() => setServerFormOpen(false)}
          onSaved={() => {
            setServerFormOpen(false);
            props.onDataChanged();
          }}
        />
      )}

      {databaseFormOpen && (
        <DatabaseForm
          editing={editingDatabase}
          servers={visibleServers}
          onClose={() => setDatabaseFormOpen(false)}
          onSaved={() => {
            setDatabaseFormOpen(false);
            props.onDataChanged();
          }}
        />
      )}
      {pendingServerDelete && (
        <ConfirmDialog
          title="Delete server?"
          message={`Delete “${pendingServerDelete.name}”? This removes the saved SSH connection. Nothing on the server itself is changed.`}
          warning="This cannot be undone."
          confirmLabel="Delete server"
          danger
          onConfirm={() => deleteServer(pendingServerDelete)}
          onClose={() => setPendingServerDelete(null)}
        />
      )}

      {pendingDatabaseDelete && (
        <ConfirmDialog
          title="Delete database connection?"
          message={`Delete “${pendingDatabaseDelete.name}”? This removes the saved connection only; the database itself is not touched.`}
          warning="This cannot be undone."
          confirmLabel="Delete database"
          danger
          onConfirm={() => deleteDatabase(pendingDatabaseDelete)}
          onClose={() => setPendingDatabaseDelete(null)}
        />
      )}
    </div>
  );
}

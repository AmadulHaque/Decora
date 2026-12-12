import { useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import { toast } from "../../lib/toast";
import type {
  CreateDatabaseAndUserInput,
  CreateDatabaseInput,
  CreateDatabaseUserInput,
  DatabaseEntry,
  DatabaseUser,
  DatabasesStatus,
  GrantDatabaseInput,
} from "../../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";

const ENGINE_TABS = [
  { engine: "mysql", label: "MySQL / MariaDB" },
  { engine: "postgresql", label: "PostgreSQL" },
  { engine: "mongodb", label: "MongoDB" },
  { engine: "redis", label: "Redis" },
];

function engineLabel(engine: string): string {
  return ENGINE_TABS.find((tab) => tab.engine === engine)?.label ?? engine;
}

function writable(engine: string): boolean {
  return engine === "postgresql" || engine === "mysql" || engine === "mongodb";
}

function rowMeta(parts: (string | undefined)[]): string {
  return parts.filter((part) => part && part.trim() !== "").join(", ");
}

export default function ServerDatabases(props: { serverId: string; reloadKey?: number }) {
  const [engine, setEngine] = useState("postgresql");
  const [status, setStatus] = useState<DatabasesStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const [showSystem, setShowSystem] = useState(false);
  const [createDb, setCreateDb] = useState(false);
  const [createUser, setCreateUser] = useState(false);
  const [combined, setCombined] = useState(false);
  const [grant, setGrant] = useState<DatabaseUser | null>(null);
  const [password, setPassword] = useState<DatabaseUser | null>(null);
  const [rename, setRename] = useState<DatabaseUser | null>(null);
  const [grants, setGrants] = useState<DatabaseUser | null>(null);
  const [consoleDb, setConsoleDb] = useState<{ database: string } | null>(null);
  const [logsOpen, setLogsOpen] = useState(false);
  const [configOpen, setConfigOpen] = useState(false);
  const [removeDb, setRemoveDb] = useState<DatabaseEntry | null>(null);
  const [removeUser, setRemoveUser] = useState<DatabaseUser | null>(null);
  const [uninstall, setUninstall] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setStatus(await api.databasesStatus(props.serverId, engine));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [props.serverId, engine]);

  useEffect(() => {
    void load();
  }, [load, props.reloadKey]);

  const engines = status?.engines ?? [];
  const current = engines.find((entry) => entry.engine === engine);
  const listsReady = status?.engine === engine;
  const databases = listsReady ? (status?.databases ?? []).filter((entry) => showSystem || !entry.system) : [];
  const users = listsReady ? (status?.users ?? []).filter((entry) => showSystem || !entry.system) : [];
  const canWrite = writable(engine);
  const combinedSupported = engine === "postgresql" || engine === "mysql";

  const act = useCallback(
    async (action: string) => {
      setBusy(action);
      try {
        const result = await api.databaseAction(props.serverId, engine, action);
        toast(result.message || "Done");
        await load();
      } catch (e) {
        toast(errorMessage(e), { tone: "error" });
      } finally {
        setBusy("");
      }
    },
    [props.serverId, engine, load],
  );

  function renderAction(action: string, label: string, icon?: string) {
    const key = `${engine}:${action}`;
    const isBusy = busy === action;
    return (
      <button
        key={key}
        type="button"
        className="btn secondary small"
        disabled={isBusy}
        onClick={() => void act(action)}
      >
        {isBusy ? <Spinner size={12} /> : icon ? <Icon name={icon} size={13} /> : null}
        {label}
      </button>
    );
  }

  async function copyConnect(user: DatabaseUser) {
    const db = databases[0]?.name ?? "";
    let command = "";
    switch (engine) {
      case "postgresql":
        command = `psql -h 127.0.0.1 -U ${user.name} -d ${db || "postgres"}`;
        break;
      case "mysql":
        command = `mysql -h 127.0.0.1 -u ${user.name.split("@")[0]} -p${db ? ` ${db}` : ""}`;
        break;
      case "mongodb":
        command = `mongosh -u ${user.name} --authenticationDatabase admin`;
        break;
      default:
        command = "redis-cli";
    }
    try {
      await navigator.clipboard.writeText(command);
      toast("Connect command copied");
    } catch {
      toast(command, { tone: "info", duration: 8000 });
    }
  }

  if (loading && !status) {
    return (
      <div className="svc-page">
        <div className="ws-loading">
          <Spinner size={18} /> Reading database engines…
        </div>
      </div>
    );
  }

  return (
    <div className="svc-page">
      <div className="svc-subbar">
        <div className="segmented">
          {ENGINE_TABS.map((tab) => {
            const info = engines.find((entry) => entry.engine === tab.engine);
            return (
              <button
                key={tab.engine}
                type="button"
                className={engine === tab.engine ? "active" : ""}
                onClick={() => setEngine(tab.engine)}
              >
                {tab.label}
                {info?.installed && <span className={`status-dot ${info.active ? "" : "off"}`} />}
              </button>
            );
          })}
        </div>
        <div className="ws-grow" />
        {loading && <Spinner size={14} />}
      </div>

      {error && <div className="form-error">{error}</div>}

      {current?.installed ? (
        <div className="ws-server">
          <div className="ws-server-head">
            <span className="ws-logo">
              <Icon name="database" size={17} />
            </span>
            <div className="ws-server-titles">
              <div className="ws-server-title">
                <span className="ws-server-name">{current.label}</span>
                {current.version && <span className="ws-version">v{current.version}</span>}
                <div className="ws-chips">
                  <span className={`ws-chip ${current.active ? "ok" : "off"}`}>
                    <span className={`status-dot ${current.active ? "" : "off"}`} />
                    {current.active ? "active" : "stopped"}
                  </span>
                  <span className={`ws-chip ${current.bootEnabled ? "ok" : "off"}`}>
                    boot: {current.bootState || (current.bootEnabled ? "enabled" : "disabled")}
                  </span>
                </div>
              </div>
              <div className="ws-server-sub">
                Service {current.service}
                {status?.serverIp ? ` on ${status.serverIp}` : ""}
              </div>
            </div>
          </div>
          <div className="ws-actions">
            {renderAction("restart", "Restart", "refresh")}
            <button
              type="button"
              className="btn secondary small"
              disabled={busy === "start" || busy === "stop"}
              onClick={() => void act(current.active ? "stop" : "start")}
            >
              {current.active ? "Stop" : "Start"}
            </button>
            <button
              type="button"
              className="btn secondary small"
              disabled={busy === "enable" || busy === "disable"}
              onClick={() => void act(current.bootEnabled ? "disable" : "enable")}
            >
              {current.bootEnabled ? "Disable on boot" : "Enable on boot"}
            </button>
            <button
              type="button"
              className="btn secondary small"
              onClick={() => setConsoleDb({ database: databases[0]?.name ?? "" })}
            >
              <Icon name="external" size={13} /> Open in client
            </button>
            <button type="button" className="btn secondary small" onClick={() => setConsoleDb({ database: "" })}>
              Console
            </button>
            <button type="button" className="btn secondary small" onClick={() => setLogsOpen(true)}>
              Logs
            </button>
            <button type="button" className="btn secondary small" onClick={() => setConfigOpen(true)}>
              <Icon name="file" size={13} /> Config
            </button>
            <div className="ws-grow" />
            <button type="button" className="btn danger small" onClick={() => setUninstall(true)}>
              <Icon name="trash" size={13} /> Uninstall
            </button>
          </div>
        </div>
      ) : (
        <div className="svc-card">
          <EmptyState
            title={`${current?.label ?? engineLabel(engine)} is not installed`}
            hint={status?.message || "Install the service to manage its databases and users."}
            mark={<Icon name="database" size={20} />}
            action={
              <button
                type="button"
                className="btn primary"
                disabled={busy === "install"}
                onClick={() => void act("install")}
              >
                {busy === "install" ? <Spinner size={13} /> : <Icon name="download" size={14} />} Install{" "}
                {current?.label ?? engineLabel(engine)}
              </button>
            }
          />
        </div>
      )}

      {current?.installed && (
        <div className="svc-check-row">
          <label className="svc-check">
            <input
              type="checkbox"
              checked={showSystem}
              onChange={(event) => setShowSystem(event.target.checked)}
            />
            Show system databases &amp; users
          </label>
          <div className="ws-grow" />
          <button
            type="button"
            className="btn primary small"
            disabled={!combinedSupported}
            title={combinedSupported ? undefined : "Not supported for this engine"}
            onClick={() => setCombined(true)}
          >
            <Icon name="plus" size={13} /> Database + user
          </button>
        </div>
      )}

      {current?.installed && listsReady && (
        <div className="svc-two-col">
          <section className="svc-card">
            <div className="svc-card-head">
              <Icon name="database" size={14} />
              <span className="svc-card-title">Databases</span>
              <span className="ws-count">{databases.length}</span>
              <div className="ws-grow" />
              <button
                type="button"
                className="btn secondary small"
                disabled={!canWrite}
                onClick={() => setCreateDb(true)}
              >
                <Icon name="plus" size={12} /> Create
              </button>
            </div>
            {databases.length === 0 ? (
              <div className="svc-empty">No databases.</div>
            ) : (
              <div className="svc-list">
                {databases.map((database) => (
                  <div className="svc-row" key={database.name}>
                    <div className="svc-row-main">
                      <div className="svc-row-title">{database.name}</div>
                      <div className="svc-row-meta">
                        {rowMeta([
                          database.size,
                          database.owner ? `owner ${database.owner}` : "",
                          database.encoding,
                        ])}
                      </div>
                    </div>
                    <div className="svc-row-actions">
                      <button
                        type="button"
                        className="btn ghost small"
                        onClick={() => setConsoleDb({ database: database.name })}
                      >
                        <Icon name="external" size={13} /> Open
                      </button>
                      <button
                        type="button"
                        className="icon-button small danger"
                        title={`Delete ${database.name}`}
                        disabled={!canWrite}
                        onClick={() => setRemoveDb(database)}
                      >
                        <Icon name="trash" size={14} />
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>

          <section className="svc-card">
            <div className="svc-card-head">
              <Icon name="users" size={14} />
              <span className="svc-card-title">Users</span>
              <span className="ws-count">{users.length}</span>
              <div className="ws-grow" />
              <button
                type="button"
                className="btn secondary small"
                disabled={!canWrite}
                onClick={() => setCreateUser(true)}
              >
                <Icon name="plus" size={12} /> Create
              </button>
            </div>
            {users.length === 0 ? (
              <div className="svc-empty">No users.</div>
            ) : (
              <div className="svc-list">
                {users.map((user) => (
                  <div className="svc-row" key={user.name}>
                    <div className="svc-row-main">
                      <div className="svc-row-title">{user.name}</div>
                      <div className="svc-row-meta">{user.role}</div>
                    </div>
                    <div className="svc-row-actions">
                      <button
                        type="button"
                        className="icon-button small"
                        title={`Copy connect command for ${user.name}`}
                        onClick={() => void copyConnect(user)}
                      >
                        <Icon name="external" size={14} />
                      </button>
                      <button
                        type="button"
                        className="icon-button small"
                        title="Change password"
                        disabled={!canWrite}
                        onClick={() => setPassword(user)}
                      >
                        <Icon name="key" size={14} />
                      </button>
                      <button
                        type="button"
                        className="btn ghost small"
                        disabled={!canWrite}
                        onClick={() => setGrant(user)}
                      >
                        Grant
                      </button>
                      <button
                        type="button"
                        className="icon-button small"
                        title="View grants"
                        onClick={() => setGrants(user)}
                      >
                        <Icon name="link" size={14} />
                      </button>
                      <button
                        type="button"
                        className="icon-button small"
                        title="Rename user"
                        disabled={!canWrite || engine === "mongodb"}
                        onClick={() => setRename(user)}
                      >
                        <Icon name="edit" size={14} />
                      </button>
                      <button
                        type="button"
                        className="icon-button small danger"
                        title={`Delete ${user.name}`}
                        disabled={!canWrite}
                        onClick={() => setRemoveUser(user)}
                      >
                        <Icon name="trash" size={14} />
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>
        </div>
      )}

      {current?.installed && !listsReady && loading && (
        <div className="ws-loading">
          <Spinner size={16} /> Reading databases…
        </div>
      )}

      {current?.installed && canWrite && (
        <p className="svc-hint">
          System databases and users are hidden by default. Changes are applied immediately on the server.
        </p>
      )}

      {createDb && current && (
        <CreateDatabaseDialog serverId={props.serverId} engine={engine} users={users} onClose={() => setCreateDb(false)} onSaved={load} />
      )}
      {createUser && current && (
        <CreateUserDialog serverId={props.serverId} engine={engine} onClose={() => setCreateUser(false)} onSaved={load} />
      )}
      {combined && current && (
        <DatabaseAndUserDialog serverId={props.serverId} engine={engine} onClose={() => setCombined(false)} onSaved={load} />
      )}
      {grant && current && (
        <GrantDialog
          serverId={props.serverId}
          engine={engine}
          user={grant}
          databases={databases}
          onClose={() => setGrant(null)}
          onSaved={load}
        />
      )}
      {password && current && (
        <PasswordDialog serverId={props.serverId} engine={engine} user={password} onClose={() => setPassword(null)} onSaved={load} />
      )}
      {rename && current && (
        <RenameUserDialog serverId={props.serverId} engine={engine} user={rename} onClose={() => setRename(null)} onSaved={load} />
      )}
      {grants && current && (
        <UserGrantsDialog serverId={props.serverId} engine={engine} user={grants} onClose={() => setGrants(null)} />
      )}
      {consoleDb && current && (
        <ConsoleDialog
          serverId={props.serverId}
          engine={engine}
          databases={databases}
          initialDatabase={consoleDb.database}
          onClose={() => setConsoleDb(null)}
        />
      )}
      {logsOpen && current && (
        <LogsDialog serverId={props.serverId} engine={engine} label={current.label} onClose={() => setLogsOpen(false)} />
      )}
      {configOpen && current && (
        <SystemFileDialog
          serverId={props.serverId}
          title={`${current.label} configuration`}
          files={status?.configFiles ?? []}
          onClose={() => setConfigOpen(false)}
        />
      )}

      {removeDb && current && (
        <ConfirmDialog
          title={`Delete ${removeDb.name}`}
          message={<p>This permanently drops the database and all of its data.</p>}
          confirmLabel="Delete database"
          danger
          onConfirm={async () => {
            const result = await api.deleteSystemDatabase(props.serverId, engine, removeDb.name);
            toast(result.message || "Database deleted");
            await load();
          }}
          onClose={() => setRemoveDb(null)}
        />
      )}
      {removeUser && current && (
        <ConfirmDialog
          title={`Delete ${removeUser.name}`}
          message={<p>This removes the user and revokes its access. Database data is not touched.</p>}
          confirmLabel="Delete user"
          danger
          onConfirm={async () => {
            const result = await api.deleteDatabaseUser(props.serverId, engine, removeUser.name);
            toast(result.message || "User deleted");
            await load();
          }}
          onClose={() => setRemoveUser(null)}
        />
      )}
      {uninstall && current && (
        <ConfirmDialog
          title={`Uninstall ${current.label}`}
          message={<p>This removes the package and stops the service. Database files are left on disk.</p>}
          confirmLabel="Uninstall"
          danger
          onConfirm={async () => {
            const result = await api.databaseAction(props.serverId, engine, "uninstall");
            toast(result.message || "Removed");
            await load();
          }}
          onClose={() => setUninstall(false)}
        />
      )}
    </div>
  );
}

function DialogActions(props: {
  onClose: () => void;
  busy: boolean;
  action: string;
  onAction: () => void;
  disabled?: boolean;
  danger?: boolean;
}) {
  return (
    <>
      <button type="button" className="btn secondary" onClick={props.onClose} disabled={props.busy}>
        Cancel
      </button>
      <button
        type="button"
        className={`btn ${props.danger ? "danger-solid" : "primary"}`}
        onClick={props.onAction}
        disabled={props.busy || props.disabled}
      >
        {props.busy && <Spinner size={13} />}
        {props.action}
      </button>
    </>
  );
}

function useSubmit(onSaved: () => Promise<void>) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function submit<T extends { message: string }>(run: () => Promise<T>, close: () => void) {
    setBusy(true);
    setError("");
    try {
      const result = await run();
      toast(result.message || "Done");
      await onSaved();
      close();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }
  return { busy, error, submit };
}

function CreateDatabaseDialog(props: {
  serverId: string;
  engine: string;
  users: DatabaseUser[];
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [name, setName] = useState("");
  const [owner, setOwner] = useState(props.engine === "postgresql" ? "postgres" : "");
  const [encoding, setEncoding] = useState(props.engine === "postgresql" ? "UTF8" : "utf8mb4");
  const { busy, error, submit } = useSubmit(props.onSaved);
  const input: CreateDatabaseInput = { engine: props.engine, name: name.trim(), owner, encoding };
  return (
    <Modal
      title={`Create ${engineLabel(props.engine)} database`}
      onClose={props.onClose}
      footer={
        <DialogActions
          onClose={props.onClose}
          busy={busy}
          action="Create database"
          disabled={name.trim() === ""}
          onAction={() => void submit(() => api.createSystemDatabase(props.serverId, input), props.onClose)}
        />
      }
    >
      <label className="field">
        <span>Name</span>
        <input className="text-input" autoFocus value={name} placeholder="app_db" onChange={(event) => setName(event.target.value)} />
      </label>
      {props.engine === "postgresql" && (
        <label className="field">
          <span>Owner</span>
          <select value={owner} onChange={(event) => setOwner(event.target.value)}>
            <option value="postgres">postgres</option>
            {props.users
              .filter((user) => user.name !== "postgres")
              .map((user) => (
                <option key={user.name} value={user.name}>
                  {user.name}
                </option>
              ))}
          </select>
        </label>
      )}
      <label className="field">
        <span>{props.engine === "postgresql" ? "Encoding" : "Character set"}</span>
        <select value={encoding} onChange={(event) => setEncoding(event.target.value)}>
          {(props.engine === "postgresql" ? ["UTF8", "LATIN1", "SQL_ASCII"] : ["utf8mb4", "utf8", "latin1"]).map((value) => (
            <option key={value} value={value}>
              {value}
            </option>
          ))}
        </select>
      </label>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function CreateUserDialog(props: {
  serverId: string;
  engine: string;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState("login");
  const { busy, error, submit } = useSubmit(props.onSaved);
  const input: CreateDatabaseUserInput = { engine: props.engine, name: name.trim(), password, role };
  return (
    <Modal
      title={`Create ${engineLabel(props.engine)} user`}
      onClose={props.onClose}
      footer={
        <DialogActions
          onClose={props.onClose}
          busy={busy}
          action="Create user"
          disabled={name.trim() === ""}
          onAction={() => void submit(() => api.createDatabaseUser(props.serverId, input), props.onClose)}
        />
      }
    >
      <label className="field">
        <span>User name</span>
        <input className="text-input" autoFocus value={name} placeholder="app" onChange={(event) => setName(event.target.value)} />
      </label>
      <label className="field">
        <span>Password</span>
        <input className="text-input" type="password" value={password} onChange={(event) => setPassword(event.target.value)} />
      </label>
      <label className="field">
        <span>Role</span>
        <select value={role} onChange={(event) => setRole(event.target.value)}>
          <option value="login">Login</option>
          <option value="superuser">Superuser</option>
        </select>
      </label>
      <div className="form-note">MySQL users are created for host % (any host).</div>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function DatabaseAndUserDialog(props: {
  serverId: string;
  engine: string;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [database, setDatabase] = useState("");
  const [user, setUser] = useState("");
  const [password, setPassword] = useState("");
  const [owner, setOwner] = useState("");
  const [encoding, setEncoding] = useState(props.engine === "postgresql" ? "UTF8" : "utf8mb4");
  const { busy, error, submit } = useSubmit(props.onSaved);
  const input: CreateDatabaseAndUserInput = { engine: props.engine, database: database.trim(), user: user.trim(), password, owner: owner.trim(), encoding };
  return (
    <Modal
      title="Database + user"
      onClose={props.onClose}
      footer={
        <DialogActions
          onClose={props.onClose}
          busy={busy}
          action="Create"
          disabled={database.trim() === "" || user.trim() === ""}
          onAction={() => void submit(() => api.createDatabaseAndUser(props.serverId, input), props.onClose)}
        />
      }
    >
      <label className="field">
        <span>Database</span>
        <input className="text-input" autoFocus value={database} placeholder="app_db" onChange={(event) => setDatabase(event.target.value)} />
      </label>
      <label className="field">
        <span>User</span>
        <input className="text-input" value={user} placeholder="app" onChange={(event) => setUser(event.target.value)} />
      </label>
      <label className="field">
        <span>Password</span>
        <input className="text-input" type="password" value={password} onChange={(event) => setPassword(event.target.value)} />
      </label>
      {props.engine === "postgresql" && (
        <>
          <label className="field">
            <span>Owner</span>
            <input className="text-input" value={owner} placeholder="defaults to the new user" onChange={(event) => setOwner(event.target.value)} />
          </label>
          <label className="field">
            <span>Encoding</span>
            <select value={encoding} onChange={(event) => setEncoding(event.target.value)}>
              {["UTF8", "LATIN1", "SQL_ASCII"].map((value) => (
                <option key={value} value={value}>
                  {value}
                </option>
              ))}
            </select>
          </label>
        </>
      )}
      {props.engine === "mysql" && (
        <label className="field">
          <span>Character set</span>
          <select value={encoding} onChange={(event) => setEncoding(event.target.value)}>
            {["utf8mb4", "utf8", "latin1"].map((value) => (
              <option key={value} value={value}>
                {value}
              </option>
            ))}
          </select>
        </label>
      )}
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function GrantDialog(props: {
  serverId: string;
  engine: string;
  user: DatabaseUser;
  databases: DatabaseEntry[];
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [database, setDatabase] = useState(props.databases[0]?.name ?? "");
  const [privileges, setPrivileges] = useState("ALL PRIVILEGES");
  const { busy, error, submit } = useSubmit(props.onSaved);
  const input: GrantDatabaseInput = { engine: props.engine, database, user: props.user.name, privileges };
  return (
    <Modal
      title={`Grant access to ${props.user.name}`}
      onClose={props.onClose}
      footer={
        <DialogActions
          onClose={props.onClose}
          busy={busy}
          action="Grant"
          disabled={!database}
          onAction={() => void submit(() => api.grantDatabaseUser(props.serverId, input), props.onClose)}
        />
      }
    >
      <label className="field">
        <span>Database</span>
        <select value={database} onChange={(event) => setDatabase(event.target.value)}>
          {props.databases.map((entry) => (
            <option key={entry.name} value={entry.name}>
              {entry.name}
            </option>
          ))}
        </select>
      </label>
      <label className="field">
        <span>Privileges</span>
        <select value={privileges} onChange={(event) => setPrivileges(event.target.value)}>
          <option value="ALL PRIVILEGES">All privileges</option>
          <option value="SELECT">Read only</option>
          <option value="INSERT, UPDATE, DELETE">Write</option>
          <option value="SELECT, INSERT, UPDATE, DELETE">Read and write</option>
        </select>
      </label>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function PasswordDialog(props: {
  serverId: string;
  engine: string;
  user: DatabaseUser;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [password, setPassword] = useState("");
  const { busy, error, submit } = useSubmit(props.onSaved);
  return (
    <Modal
      title={`Password for ${props.user.name}`}
      onClose={props.onClose}
      footer={
        <DialogActions
          onClose={props.onClose}
          busy={busy}
          action="Update password"
          disabled={password === ""}
          onAction={() => void submit(() => api.setDatabaseUserPassword(props.serverId, props.engine, props.user.name, password), props.onClose)}
        />
      }
    >
      <label className="field">
        <span>New password</span>
        <input className="text-input" type="password" autoFocus value={password} onChange={(event) => setPassword(event.target.value)} />
      </label>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function RenameUserDialog(props: {
  serverId: string;
  engine: string;
  user: DatabaseUser;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [name, setName] = useState(props.user.name);
  const { busy, error, submit } = useSubmit(props.onSaved);
  return (
    <Modal
      title={`Rename ${props.user.name}`}
      onClose={props.onClose}
      footer={
        <DialogActions
          onClose={props.onClose}
          busy={busy}
          action="Rename"
          disabled={name.trim() === ""}
          onAction={() => void submit(() => api.renameDatabaseUser(props.serverId, props.engine, props.user.name, name.trim()), props.onClose)}
        />
      }
    >
      <label className="field">
        <span>New name</span>
        <input className="text-input" autoFocus value={name} onChange={(event) => setName(event.target.value)} />
      </label>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function UserGrantsDialog(props: {
  serverId: string;
  engine: string;
  user: DatabaseUser;
  onClose: () => void;
}) {
  const [text, setText] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  useEffect(() => {
    let active = true;
    setLoading(true);
    api
      .databaseUserGrants(props.serverId, props.engine, props.user.name)
      .then((value) => {
        if (active) setText(value);
      })
      .catch((e) => {
        if (active) setError(errorMessage(e));
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [props.serverId, props.engine, props.user.name]);
  return (
    <Modal
      title={`Grants for ${props.user.name}`}
      onClose={props.onClose}
      wide
      footer={
        <button type="button" className="btn secondary" onClick={props.onClose}>
          Close
        </button>
      }
    >
      {error ? <div className="form-error">{error}</div> : loading ? <div className="ws-loading"><Spinner size={16} /> Reading grants…</div> : <pre className="code-block">{text}</pre>}
    </Modal>
  );
}

function ConsoleDialog(props: {
  serverId: string;
  engine: string;
  databases: DatabaseEntry[];
  initialDatabase: string;
  onClose: () => void;
}) {
  const [database, setDatabase] = useState(props.initialDatabase);
  const [statement, setStatement] = useState("");
  const [output, setOutput] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function run() {
    setBusy(true);
    setError("");
    try {
      const result = await api.databaseConsole(props.serverId, props.engine, database, statement);
      setOutput(result.output || "(no output)");
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title={`${engineLabel(props.engine)} console`}
      onClose={props.onClose}
      wide
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose}>
            Close
          </button>
          <button type="button" className="btn primary" disabled={busy || statement.trim() === ""} onClick={() => void run()}>
            {busy ? <Spinner size={13} /> : <Icon name="play" size={13} />} Run
          </button>
        </>
      }
    >
      {props.databases.length > 0 && (
        <label className="field">
          <span>Database</span>
          <select value={database} onChange={(event) => setDatabase(event.target.value)}>
            <option value="">(default)</option>
            {props.databases.map((entry) => (
              <option key={entry.name} value={entry.name}>
                {entry.name}
              </option>
            ))}
          </select>
        </label>
      )}
      <label className="field">
        <span>Statement</span>
        <textarea
          className="text-input svc-console-input"
          value={statement}
          placeholder="SELECT version();"
          onChange={(event) => setStatement(event.target.value)}
        />
      </label>
      {error && <div className="form-error">{error}</div>}
      {output && <pre className="code-block ws-log">{output}</pre>}
    </Modal>
  );
}

function LogsDialog(props: { serverId: string; engine: string; label: string; onClose: () => void }) {
  const [text, setText] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setText(await api.databaseLogs(props.serverId, props.engine));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [props.serverId, props.engine]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <Modal
      title={`${props.label} logs`}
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

function SystemFileDialog(props: { serverId: string; title: string; files: string[]; onClose: () => void }) {
  const [selected, setSelected] = useState<string | null>(props.files[0] ?? null);
  const [content, setContent] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!selected) return;
    let active = true;
    setLoading(true);
    setError("");
    api
      .readSystemFile(props.serverId, selected)
      .then((value) => {
        if (active) setContent(value);
      })
      .catch((e) => {
        if (active) {
          setContent("");
          setError(errorMessage(e));
        }
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [props.serverId, selected]);

  return (
    <Modal
      title={props.title}
      onClose={props.onClose}
      wide
      footer={
        <button type="button" className="btn secondary" onClick={props.onClose}>
          Close
        </button>
      }
    >
      {props.files.length === 0 ? (
        <p className="text-faint text-small">No configuration files were found for this engine.</p>
      ) : (
        <div className="ws-config">
          <div className="ws-config-list">
            {props.files.map((file) => (
              <button
                key={file}
                type="button"
                className={`ws-config-item ${selected === file ? "active" : ""}`}
                onClick={() => setSelected(file)}
              >
                <Icon name="file" size={13} />
                <span className="mono">{file}</span>
              </button>
            ))}
          </div>
          <div className="ws-config-body">
            {loading ? (
              <div className="ws-loading">
                <Spinner size={16} /> Reading…
              </div>
            ) : error ? (
              <div className="form-error">{error}</div>
            ) : (
              <pre className="code-block ws-config-code">{content}</pre>
            )}
          </div>
        </div>
      )}
    </Modal>
  );
}

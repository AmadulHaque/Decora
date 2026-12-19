import { useEffect, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import { toast } from "../../lib/toast";
import type {
  CreateGroupInput,
  CreateUserInput,
  SessionInfo,
  SystemGroup,
  SystemUser,
  UpdateUserInput,
  UsersStatus,
  UserFolderPermissions,
} from "../../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";
import { useCachedQuery } from "../../lib/cache";

const SHELLS = ["/bin/bash", "/bin/sh", "/bin/zsh", "/bin/fish", "/usr/sbin/nologin", "/sbin/nologin"];

const EMPTY_SESSIONS: SessionInfo[] = [];

type Tab = "users" | "groups" | "sessions";

function avatarColor(user: SystemUser): string {
  if (user.root) return "#cf5b5b";
  if (user.admin) return "#c9a24a";
  const palette = ["#008767", "#6ea98a", "#a57bcf", "#cf8a5b", "#4cc3a5", "#b06a9a"];
  let hash = 0;
  for (const char of user.name) hash = (hash * 31 + char.charCodeAt(0)) % 997;
  return palette[hash % palette.length];
}

function randomPassword(): string {
  const alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789!@#$%^&*";
  const bytes = new Uint32Array(20);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (value) => alphabet[value % alphabet.length]).join("");
}

function useUserSubmit(onSaved: () => Promise<void>) {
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

export default function ServerUsers(props: { serverId: string; reloadKey?: number }) {
  const [tab, setTab] = useState<Tab>("users");
  const [filter, setFilter] = useState("");
  const [showSystem, setShowSystem] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [editUser, setEditUser] = useState<SystemUser | null>(null);
  const [passwordUser, setPasswordUser] = useState<SystemUser | null>(null);
  const [deleteUser, setDeleteUser] = useState<SystemUser | null>(null);
  const [manageUser, setManageUser] = useState<SystemUser | null>(null);
  const [confirmLock, setConfirmLock] = useState<SystemUser | null>(null);
  const [createGroupOpen, setCreateGroupOpen] = useState(false);
  const [deleteGroup, setDeleteGroup] = useState<SystemGroup | null>(null);
  const [sudoOpen, setSudoOpen] = useState(false);
  const [permissionUser, setPermissionUser] = useState<SystemUser | null>(null);

  const query = useCachedQuery(
    `server:${props.serverId}:users`,
    async () => {
      const [users, who] = await Promise.all([
        api.usersStatus(props.serverId),
        api.userSessions(props.serverId),
      ]);
      return { status: users, sessions: who };
    },
    props.reloadKey ?? 0,
  );
  const status: UsersStatus | null = query.data?.status ?? null;
  const sessions = query.data?.sessions ?? EMPTY_SESSIONS;
  const loading = query.loading;
  const error = query.error;
  const load = query.revalidate;

  const users = status?.users ?? [];
  const groups = status?.groups ?? [];
  const adminGroup = status?.adminGroup ?? "";
  const needle = filter.trim().toLowerCase();

  const visibleUsers = users.filter((user) => {
    if (!showSystem && user.system) return false;
    if (!needle) return true;
    return [user.name, String(user.uid), user.gecos, user.home, ...user.groups].join(" ").toLowerCase().includes(needle);
  });
  const visibleGroups = groups.filter((group) => {
    if (!showSystem && group.system) return false;
    if (!needle) return true;
    return [group.name, String(group.gid), ...group.members].join(" ").toLowerCase().includes(needle);
  });
  const visibleSessions = sessions.filter(
    (session) =>
      !needle || [session.user, session.tty, session.host, session.login].join(" ").toLowerCase().includes(needle),
  );

  if (loading && !status) {
    return (
      <div className="svc-page">
        <div className="ws-loading">
          <Spinner size={18} /> Reading users and groups…
        </div>
      </div>
    );
  }

  if (error && !status) {
    return (
      <div className="svc-page">
        <div className="svc-card svc-empty-large">
          <EmptyState
            title="Could not read users"
            hint={error}
            mark={<Icon name="users" size={22} />}
            action={
              <button type="button" className="btn secondary" onClick={() => void load()}>
                Try again
              </button>
            }
          />
        </div>
      </div>
    );
  }

  return (
    <div className="svc-page">
      <div className="svc-subbar">
        <div className="segmented">
          <button type="button" className={tab === "users" ? "active" : ""} onClick={() => setTab("users")}>
            <Icon name="users" size={14} /> Users
            <span className="svc-tab-count">{visibleUsers.length}</span>
          </button>
          <button type="button" className={tab === "groups" ? "active" : ""} onClick={() => setTab("groups")}>
            <Icon name="users" size={14} /> Groups
            <span className="svc-tab-count">{visibleGroups.length}</span>
          </button>
          <button type="button" className={tab === "sessions" ? "active" : ""} onClick={() => setTab("sessions")}>
            <Icon name="terminal" size={14} /> Sessions
            <span className="svc-tab-count">{visibleSessions.length}</span>
          </button>
        </div>
        <div className="ws-grow" />
        {loading && <Spinner size={14} />}
        <button type="button" className="btn ghost small" onClick={() => setSudoOpen(true)}>
          <Icon name="shield" size={13} /> sudo rules
        </button>
      </div>

      <div className="svc-rowbar">
        <div className="filter-search user-filter">
          <Icon name="search" size={13} />
          <input
            value={filter}
            placeholder={tab === "sessions" ? "Filter sessions" : "Filter by name, UID, group, home"}
            onChange={(event) => setFilter(event.target.value)}
          />
        </div>
        {tab !== "sessions" && (
          <label className="svc-check">
            <input type="checkbox" checked={showSystem} onChange={(event) => setShowSystem(event.target.checked)} />
            Show system accounts
          </label>
        )}
        <div className="ws-grow" />
        {tab === "users" && (
          <button type="button" className="btn primary small" onClick={() => setCreateOpen(true)}>
            <Icon name="users" size={13} /> Create user
          </button>
        )}
        {tab === "groups" && (
          <button type="button" className="btn primary small" onClick={() => setCreateGroupOpen(true)}>
            <Icon name="plus" size={13} /> Create group
          </button>
        )}
      </div>

      {error && <div className="form-error">{error}</div>}

      {tab === "users" && (
        <div className="svc-card proc-table-wrap">
          <table className="data-table users-table">
            <thead>
              <tr>
                <th>User</th>
                <th>UID</th>
                <th>Groups</th>
                <th>Home and shell</th>
                <th>Last login</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {visibleUsers.map((user) => (
                <tr key={user.name}>
                  <td>
                    <div className="user-cell">
                      <span className="user-avatar" style={{ background: avatarColor(user) }}>
                        {user.name.charAt(0).toUpperCase()}
                      </span>
                      <div className="user-cell-main">
                        <div className="user-name-row">
                          <span className="user-name">{user.name}</span>
                          {user.current && <span className="user-badge you">you</span>}
                          {user.root && (
                            <span className="user-badge lock">
                              <Icon name="lock" size={10} /> root
                            </span>
                          )}
                          {user.admin && !user.root && (
                            <span className="user-badge admin">
                              <Icon name="shield" size={10} /> admin
                            </span>
                          )}
                          {user.locked && !user.root && (
                            <span className="user-badge locked">
                              <Icon name="lock" size={10} /> locked
                            </span>
                          )}
                        </div>
                        <div className="user-sub">{user.gecos || user.name}</div>
                      </div>
                    </div>
                  </td>
                  <td className="proc-mono">{user.uid}</td>
                  <td>
                    <div className="user-groups-inline">
                      {user.groups.map((group) => (
                        <span key={group} className={`user-group-badge ${group === user.primaryGroup ? "primary" : ""}`}>
                          {group}
                        </span>
                      ))}
                    </div>
                  </td>
                  <td>
                    <div className="user-home">
                      <span className="proc-mono">{user.home}</span>
                      <span className="proc-mono text-faint">{user.shell}</span>
                    </div>
                  </td>
                  <td className={user.lastLogin === "Never" ? "text-faint" : ""}>{user.lastLogin}</td>
                  <td>
                    <div className="proc-actions">
                      <button
                        type="button"
                        className="icon-button small"
                        title="Edit user"
                        onClick={() => setEditUser(user)}
                      >
                        <Icon name="edit" size={14} />
                      </button>
                      <button
                        type="button"
                        className="icon-button small"
                        title="Folder permissions"
                        aria-label={`Folder permissions for ${user.name}`}
                        onClick={() => setPermissionUser(user)}
                      >
                        <Icon name="folder" size={14} />
                      </button>
                      <button
                        type="button"
                        className="icon-button small"
                        title="Change password"
                        onClick={() => setPasswordUser(user)}
                      >
                        <Icon name="key" size={14} />
                      </button>
                      <button
                        type="button"
                        className="icon-button small"
                        title="More actions"
                        onClick={() => setManageUser(user)}
                      >
                        <Icon name="more" size={14} />
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
              {visibleUsers.length === 0 && (
                <tr>
                  <td colSpan={6} className="table-empty">
                    No matching users.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}

      {tab === "groups" && (
        <div className="svc-card proc-table-wrap">
          <table className="data-table groups-table">
            <thead>
              <tr>
                <th>Group</th>
                <th>GID</th>
                <th>Members</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {visibleGroups.map((group) => (
                <tr key={group.name}>
                  <td className="proc-mono">{group.name}</td>
                  <td className="proc-mono">{group.gid}</td>
                  <td>
                    <div className="user-groups-inline">
                      {group.members.length === 0 ? (
                        <span className="text-faint">—</span>
                      ) : (
                        group.members.map((member) => (
                          <span key={member} className="user-group-badge">
                            {member}
                          </span>
                        ))
                      )}
                    </div>
                  </td>
                  <td>
                    <div className="proc-actions">
                      <button
                        type="button"
                        className="icon-button small danger"
                        title={
                          group.primary
                            ? "This is a user's primary group"
                            : group.system
                              ? "System groups cannot be deleted here"
                              : `Delete ${group.name}`
                        }
                        disabled={group.primary || group.system}
                        onClick={() => setDeleteGroup(group)}
                      >
                        <Icon name="trash" size={14} />
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
              {visibleGroups.length === 0 && (
                <tr>
                  <td colSpan={4} className="table-empty">
                    No matching groups.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}

      {tab === "sessions" && (
        <div className="svc-card proc-table-wrap">
          <table className="data-table sessions-table">
            <thead>
              <tr>
                <th>User</th>
                <th>TTY</th>
                <th>Login</th>
                <th>Idle</th>
                <th>From</th>
                <th>PID</th>
              </tr>
            </thead>
            <tbody>
              {visibleSessions.map((session) => (
                <tr key={`${session.user}:${session.tty}:${session.login}`}>
                  <td>{session.user}</td>
                  <td className="proc-mono">{session.tty}</td>
                  <td>{session.login}</td>
                  <td className="proc-mono">{session.idle || "—"}</td>
                  <td className="proc-mono">{session.host || "—"}</td>
                  <td className="proc-mono">{session.pid || "—"}</td>
                </tr>
              ))}
              {visibleSessions.length === 0 && (
                <tr>
                  <td colSpan={6} className="table-empty">
                    No active sessions.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}

      {createOpen && (
        <CreateUserDialog
          serverId={props.serverId}
          groups={groups}
          adminGroup={adminGroup}
          onClose={() => setCreateOpen(false)}
          onSaved={load}
        />
      )}
      {editUser && (
        <EditUserDialog
          serverId={props.serverId}
          user={editUser}
          groups={groups}
          adminGroup={adminGroup}
          onClose={() => setEditUser(null)}
          onSaved={load}
        />
      )}
      {passwordUser && (
        <UserPasswordDialog
          serverId={props.serverId}
          user={passwordUser}
          onClose={() => setPasswordUser(null)}
          onSaved={load}
        />
      )}
      {deleteUser && (
        <DeleteUserDialog
          serverId={props.serverId}
          user={deleteUser}
          onClose={() => setDeleteUser(null)}
          onSaved={load}
        />
      )}
      {manageUser && (
        <Modal
          title={`Manage ${manageUser.name}`}
          onClose={() => setManageUser(null)}
          footer={
            <button type="button" className="btn secondary" onClick={() => setManageUser(null)}>
              Close
            </button>
          }
        >
          <div className="user-manage-actions">
            {!manageUser.root && (
              <button
                type="button"
                className="btn secondary"
                onClick={() => {
                  const user = manageUser;
                  setManageUser(null);
                  setConfirmLock(user);
                }}
              >
                <Icon name={manageUser.locked ? "key" : "lock"} size={14} />{" "}
                {manageUser.locked ? "Unlock account" : "Lock account"}
              </button>
            )}
            {!manageUser.root && !manageUser.current && (
              <button
                type="button"
                className="btn danger"
                onClick={() => {
                  const user = manageUser;
                  setManageUser(null);
                  setDeleteUser(user);
                }}
              >
                <Icon name="trash" size={14} /> Delete user
              </button>
            )}
            {manageUser.root && <p className="text-faint text-small">The root account cannot be locked or deleted here.</p>}
          </div>
        </Modal>
      )}
      {createGroupOpen && (
        <CreateGroupDialog serverId={props.serverId} onClose={() => setCreateGroupOpen(false)} onSaved={load} />
      )}
      {confirmLock && (
        <ConfirmDialog
          title={`${confirmLock.locked ? "Unlock" : "Lock"} ${confirmLock.name}'s account?`}
          message={
            <p>
              {confirmLock.locked ? (
                <>
                  Unlock <strong>{confirmLock.name}</strong>? They can sign in with their password
                  again.
                </>
              ) : (
                <>
                  Lock <strong>{confirmLock.name}</strong>? They cannot sign in with their password
                  until unlocked.
                </>
              )}
            </p>
          }
          confirmLabel={confirmLock.locked ? "Unlock account" : "Lock account"}
          danger={!confirmLock.locked}
          onConfirm={async () => {
            const result = await api.setUserLocked(
              props.serverId,
              confirmLock.name,
              !confirmLock.locked,
            );
            toast(result.message || "Done");
            await load();
          }}
          onClose={() => setConfirmLock(null)}
        />
      )}

      {deleteGroup && (
        <ConfirmDialog
          title={`Delete group ${deleteGroup.name}`}
          message={<p>This permanently removes the group. Users keep their accounts and primary groups.</p>}
          confirmLabel="Delete group"
          danger
          onConfirm={async () => {
            const result = await api.deleteGroup(props.serverId, deleteGroup.name);
            toast(result.message || "Deleted");
            await load();
          }}
          onClose={() => setDeleteGroup(null)}
        />
      )}
      {permissionUser && (
        <UserFolderPermissionsDialog
          serverId={props.serverId}
          user={permissionUser.name}
          onClose={() => setPermissionUser(null)}
        />
      )}

      {sudoOpen && <SudoRulesDialog serverId={props.serverId} onClose={() => setSudoOpen(false)} />}
    </div>
  );
}

function GroupPicker(props: {
  groups: SystemGroup[];
  selected: Set<string>;
  onToggle: (name: string) => void;
  adminGroup: string;
  onToggleAdmin: (checked: boolean) => void;
}) {
  const [filter, setFilter] = useState("");
  const needle = filter.trim().toLowerCase();
  const list = props.groups.filter((group) => !needle || group.name.toLowerCase().includes(needle));
  const adminChecked = props.adminGroup !== "" && props.selected.has(props.adminGroup);
  return (
    <div className="field">
      <div className="user-groups-head">
        <span>Groups</span>
        <div className="ws-grow" />
        <label className="svc-check">
          <input type="checkbox" checked={adminChecked} onChange={(event) => props.onToggleAdmin(event.target.checked)} />
          <Icon name="shield" size={13} /> Administrator ({props.adminGroup || "sudo"} group)
        </label>
      </div>
      <div className="user-groups-box">
        <div className="filter-search user-group-search">
          <Icon name="search" size={13} />
          <input value={filter} placeholder="Filter groups" onChange={(event) => setFilter(event.target.value)} />
        </div>
        <div className="user-group-chips">
          {list.map((group) => (
            <button
              key={group.name}
              type="button"
              className={`user-group-chip ${props.selected.has(group.name) ? "active" : ""}`}
              onClick={() => props.onToggle(group.name)}
            >
              {group.name}
            </button>
          ))}
          {list.length === 0 && <span className="text-faint text-small">No matching groups.</span>}
        </div>
      </div>
    </div>
  );
}

function CreateUserDialog(props: {
  serverId: string;
  groups: SystemGroup[];
  adminGroup: string;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [name, setName] = useState("");
  const [fullName, setFullName] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [shell, setShell] = useState("/bin/bash");
  const [primaryGroup, setPrimaryGroup] = useState("__new__");
  const [home, setHome] = useState("");
  const [createHome, setCreateHome] = useState(true);
  const [selected, setSelected] = useState<Set<string>>(() => new Set());
  const [expires, setExpires] = useState("");
  const [forceChange, setForceChange] = useState(false);
  const [systemAccount, setSystemAccount] = useState(false);
  const [sshKey, setSshKey] = useState("");
  const { busy, error, submit } = useUserSubmit(props.onSaved);
  const admin = props.adminGroup !== "" && selected.has(props.adminGroup);

  function toggleGroup(group: string) {
    setSelected((previous) => {
      const next = new Set(previous);
      if (next.has(group)) next.delete(group);
      else next.add(group);
      return next;
    });
  }

  function toggleAdmin(checked: boolean) {
    if (!props.adminGroup) return;
    setSelected((previous) => {
      const next = new Set(previous);
      if (checked) next.add(props.adminGroup);
      else next.delete(props.adminGroup);
      return next;
    });
  }

  function generatePassword() {
    setPassword(randomPassword());
    setShowPassword(true);
  }

  const input: CreateUserInput = {
    name: name.trim(),
    fullName: fullName.trim(),
    password,
    shell,
    primaryGroup,
    home: home.trim(),
    createHome,
    groups: [...selected].filter((group) => group !== props.adminGroup),
    admin,
    expires,
    forcePasswordChange: forceChange,
    systemAccount,
    sshKey: sshKey.trim(),
  };

  return (
    <Modal
      title="Create user"
      onClose={props.onClose}
      wide
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button
            type="button"
            className="btn primary"
            disabled={busy || name.trim() === ""}
            onClick={() => void submit(() => api.createUser(props.serverId, input), props.onClose)}
          >
            {busy && <Spinner size={13} />} Create user
          </button>
        </>
      }
    >
      <div className="user-form-row">
        <label className="field">
          <span>User name</span>
          <input className="text-input" autoFocus value={name} placeholder="deploy" onChange={(event) => setName(event.target.value)} />
        </label>
        <label className="field">
          <span>Full name (optional)</span>
          <input className="text-input" value={fullName} placeholder="Deploy Bot" onChange={(event) => setFullName(event.target.value)} />
        </label>
      </div>

      <div className="field">
        <span>Password (optional)</span>
        <div className="user-password-row">
          <input
            className="text-input"
            type={showPassword ? "text" : "password"}
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
          <button
            type="button"
            className="icon-button"
            title={showPassword ? "Hide password" : "Show password"}
            onClick={() => setShowPassword((value) => !value)}
          >
            <Icon name="eye" size={15} />
          </button>
          <button type="button" className="btn secondary" onClick={generatePassword}>
            <Icon name="bolt" size={13} /> Generate
          </button>
        </div>
      </div>

      <div className="user-form-row">
        <label className="field">
          <span>Login shell</span>
          <select value={shell} onChange={(event) => setShell(event.target.value)}>
            {SHELLS.map((value) => (
              <option key={value} value={value}>
                {value}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Primary group</span>
          <select value={primaryGroup} onChange={(event) => setPrimaryGroup(event.target.value)}>
            <option value="__new__">New group "{name.trim() || "username"}"</option>
            {props.groups.map((group) => (
              <option key={group.name} value={group.name}>
                {group.name}
              </option>
            ))}
          </select>
        </label>
      </div>

      <label className="field">
        <span>Home directory</span>
        <input
          className="text-input proc-mono"
          value={home}
          placeholder={`/home/${name.trim() || "username"}`}
          onChange={(event) => setHome(event.target.value)}
        />
      </label>
      <label className="svc-check">
        <input type="checkbox" checked={createHome} onChange={(event) => setCreateHome(event.target.checked)} /> Create home
        directory
      </label>

      <GroupPicker groups={props.groups} selected={selected} onToggle={toggleGroup} adminGroup={props.adminGroup} onToggleAdmin={toggleAdmin} />

      <div className="user-form-row">
        <label className="field">
          <span>Account expires (optional)</span>
          <input type="date" className="text-input" value={expires} onChange={(event) => setExpires(event.target.value)} />
        </label>
        <div className="user-checkbox-col">
          <label className="svc-check">
            <input type="checkbox" checked={forceChange} onChange={(event) => setForceChange(event.target.checked)} />
            Require password change at next login
          </label>
          <label className="svc-check">
            <input type="checkbox" checked={systemAccount} onChange={(event) => setSystemAccount(event.target.checked)} />
            System account (low UID, for services)
          </label>
        </div>
      </div>

      <label className="field">
        <span>SSH public key (optional)</span>
        <textarea
          className="text-input svc-console-input"
          value={sshKey}
          placeholder="ssh-ed25519 AAAA... user@laptop"
          onChange={(event) => setSshKey(event.target.value)}
        />
      </label>

      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function EditUserDialog(props: {
  serverId: string;
  user: SystemUser;
  groups: SystemGroup[];
  adminGroup: string;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [fullName, setFullName] = useState(props.user.gecos);
  const [shell, setShell] = useState(props.user.shell);
  const [selected, setSelected] = useState<Set<string>>(() => new Set(props.user.groups));
  const [expires, setExpires] = useState(props.user.expires);
  const [forceChange, setForceChange] = useState(false);
  const { busy, error, submit } = useUserSubmit(props.onSaved);
  const admin = props.adminGroup !== "" && selected.has(props.adminGroup);

  function toggleGroup(group: string) {
    setSelected((previous) => {
      const next = new Set(previous);
      if (next.has(group)) next.delete(group);
      else next.add(group);
      return next;
    });
  }

  function toggleAdmin(checked: boolean) {
    if (!props.adminGroup) return;
    setSelected((previous) => {
      const next = new Set(previous);
      if (checked) next.add(props.adminGroup);
      else next.delete(props.adminGroup);
      return next;
    });
  }

  const input: UpdateUserInput = {
    name: props.user.name,
    fullName: fullName.trim(),
    shell,
    groups: [...selected].filter((group) => group !== props.adminGroup),
    admin,
    expires,
    forcePasswordChange: forceChange,
  };

  return (
    <Modal
      title={`Edit ${props.user.name}`}
      onClose={props.onClose}
      wide
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button
            type="button"
            className="btn primary"
            disabled={busy}
            onClick={() => void submit(() => api.updateUser(props.serverId, input), props.onClose)}
          >
            {busy && <Spinner size={13} />} Save changes
          </button>
        </>
      }
    >
      <div className="user-form-row">
        <label className="field">
          <span>Full name</span>
          <input className="text-input" value={fullName} onChange={(event) => setFullName(event.target.value)} />
        </label>
        <label className="field">
          <span>Login shell</span>
          <select value={shell} onChange={(event) => setShell(event.target.value)}>
            {SHELLS.map((value) => (
              <option key={value} value={value}>
                {value}
              </option>
            ))}
            {!SHELLS.includes(shell) && <option value={shell}>{shell}</option>}
          </select>
        </label>
      </div>

      <GroupPicker groups={props.groups} selected={selected} onToggle={toggleGroup} adminGroup={props.adminGroup} onToggleAdmin={toggleAdmin} />

      <div className="user-form-row">
        <label className="field">
          <span>Account expires</span>
          <input type="date" className="text-input" value={expires} onChange={(event) => setExpires(event.target.value)} />
        </label>
        <div className="user-checkbox-col">
          <label className="svc-check">
            <input type="checkbox" checked={forceChange} onChange={(event) => setForceChange(event.target.checked)} />
            Require password change at next login
          </label>
        </div>
      </div>

      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function UserPasswordDialog(props: {
  serverId: string;
  user: SystemUser;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [password, setPassword] = useState("");
  const [show, setShow] = useState(false);
  const { busy, error, submit } = useUserSubmit(props.onSaved);
  return (
    <Modal
      title={`Password for ${props.user.name}`}
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button
            type="button"
            className="btn primary"
            disabled={busy || password === ""}
            onClick={() => void submit(() => api.setUserPassword(props.serverId, props.user.name, password), props.onClose)}
          >
            {busy && <Spinner size={13} />} Update password
          </button>
        </>
      }
    >
      <div className="user-password-row">
        <input
          className="text-input"
          type={show ? "text" : "password"}
          autoFocus
          value={password}
          onChange={(event) => setPassword(event.target.value)}
        />
        <button type="button" className="icon-button" title={show ? "Hide password" : "Show password"} onClick={() => setShow((value) => !value)}>
          <Icon name="eye" size={15} />
        </button>
        <button
          type="button"
          className="btn secondary"
          onClick={() => {
            setPassword(randomPassword());
            setShow(true);
          }}
        >
          <Icon name="bolt" size={13} /> Generate
        </button>
      </div>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function DeleteUserDialog(props: {
  serverId: string;
  user: SystemUser;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [removeHome, setRemoveHome] = useState(false);
  const { busy, error, submit } = useUserSubmit(props.onSaved);
  return (
    <Modal
      title={`Delete ${props.user.name}`}
      onClose={props.onClose}
      danger
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button
            type="button"
            className="btn danger-solid"
            disabled={busy}
            onClick={() => void submit(() => api.deleteUser(props.serverId, props.user.name, removeHome), props.onClose)}
          >
            {busy && <Spinner size={13} />} Delete user
          </button>
        </>
      }
    >
      <p>
        Delete <strong>{props.user.name}</strong>&apos;s account? This permanently removes the
        account. It cannot be undone.
      </p>
      <label className="svc-check">
        <input type="checkbox" checked={removeHome} onChange={(event) => setRemoveHome(event.target.checked)} /> Also delete
        the home directory ({props.user.home})
      </label>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function CreateGroupDialog(props: { serverId: string; onClose: () => void; onSaved: () => Promise<void> }) {
  const [name, setName] = useState("");
  const [gid, setGid] = useState("");
  const { busy, error, submit } = useUserSubmit(props.onSaved);
  const input: CreateGroupInput = { name: name.trim(), gid: gid.trim() ? Number(gid) : 0 };
  return (
    <Modal
      title="Create group"
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button
            type="button"
            className="btn primary"
            disabled={busy || name.trim() === ""}
            onClick={() => void submit(() => api.createGroup(props.serverId, input), props.onClose)}
          >
            {busy && <Spinner size={13} />} Create group
          </button>
        </>
      }
    >
      <label className="field">
        <span>Group name</span>
        <input className="text-input" autoFocus value={name} placeholder="deployers" onChange={(event) => setName(event.target.value)} />
      </label>
      <label className="field">
        <span>Group ID (optional)</span>
        <input className="text-input" type="number" min={1000} max={65534} value={gid} placeholder="auto" onChange={(event) => setGid(event.target.value)} />
      </label>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function SudoRulesDialog(props: { serverId: string; onClose: () => void }) {
  const [text, setText] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  useEffect(() => {
    let active = true;
    api
      .sudoRules(props.serverId)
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
  }, [props.serverId]);
  return (
    <Modal
      title="Sudo rules"
      onClose={props.onClose}
      wide
      footer={
        <button type="button" className="btn secondary" onClick={props.onClose}>
          Close
        </button>
      }
    >
      {error ? (
        <div className="form-error">{error}</div>
      ) : loading ? (
        <div className="ws-loading">
          <Spinner size={16} /> Reading sudoers…
        </div>
      ) : (
        <pre className="code-block ws-log">{text}</pre>
      )}
    </Modal>
  );
}

function UserFolderPermissionsDialog(props: { serverId: string; user: string; onClose: () => void }) {
  const [data, setData] = useState<UserFolderPermissions | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [folder, setFolder] = useState("/var/www");
  const [access, setAccess] = useState<"read" | "write" | "owner">("write");
  const [revoke, setRevoke] = useState(false);
  const [plan, setPlan] = useState<{ commands: string[]; script: string; applied?: boolean } | null>(null);
  const [busy, setBusy] = useState(false);

  const load = async () => {
    setLoading(true);
    setError("");
    try {
      setData(await api.userFolderPermissions(props.serverId, props.user));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  };
  useEffect(() => {
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.serverId, props.user]);

  async function preview() {
    setBusy(true);
    setError("");
    try {
      const result = await api.applyUserFolderPermission(
        props.serverId, props.user, folder.trim(), access, revoke, false,
      );
      setPlan({ commands: result.commands, script: result.script, applied: false });
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  async function apply() {
    if (!plan) return;
    setBusy(true);
    setError("");
    try {
      const result = await api.applyUserFolderPermission(
        props.serverId, props.user, folder.trim(), access, revoke, true,
      );
      if (!result.applied) {
        setError(result.error || "The permission change was not applied.");
        return;
      }
      toast(revoke ? "Folder permission revoked" : "Folder permission granted");
      setPlan(null);
      await load();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title={`Folder permissions — ${props.user}`}
      onClose={props.onClose}
      wide
      className="folder-perm-modal"
      footer={
        <button type="button" className="btn secondary" onClick={props.onClose}>
          Close
        </button>
      }
    >
      <div className="folder-perm-dialog">
        {loading && (
          <div className="ws-loading">
            <Spinner size={14} /> Reading folder ownership and groups…
          </div>
        )}
        {error && <div className="form-error">{error}</div>}
        {data && (
          <>
            <section className="folder-perm-summary">
              <div>
                <span>Groups</span>
                <div className="folder-perm-chips">
                  {data.groups.length === 0 ? <span className="text-faint text-small">No groups</span> : data.groups.map((g) => <span key={g}>{g}</span>)}
                </div>
              </div>
              <div>
                <span>Sudo</span>
                <strong>{data.sudo ? "Yes — administrator" : "No sudo access"}</strong>
              </div>
              <div>
                <span>Home / shell</span>
                <strong className="mono">{data.home || "—"} · {data.shell || "—"}</strong>
              </div>
            </section>

            <section className="folder-perm-section">
              <div className="folder-perm-title">Folders this user owns or can access</div>
              {data.folders.length === 0 ? (
                <div className="svc-empty">No owned or accessible folders found under /var/www, /srv, /opt, /home or /var/lib.</div>
              ) : (
                <div className="folder-perm-list">
                  {data.folders.map((item) => (
                    <button
                      type="button"
                      className="folder-perm-row"
                      key={item.path}
                      onClick={() => { setFolder(item.path); setPlan(null); }}
                      title="Use this folder"
                    >
                      <span className="folder-perm-path mono">{item.path}</span>
                      <span className={`folder-perm-access ${item.access}`}>{item.access}</span>
                      <span className="folder-perm-mode mono">{item.owner}:{item.group} {item.mode}</span>
                      <span className="text-faint text-small">{item.reason}</span>
                    </button>
                  ))}
                </div>
              )}
            </section>

            <section className="folder-perm-section">
              <div className="folder-perm-title">Grant or revoke folder permission</div>
              <div className="folder-perm-form">
                <label className="field">
                  <span>Folder path</span>
                  <input className="mono" value={folder} onChange={(event) => { setFolder(event.target.value); setPlan(null); }} placeholder="/var/www/app/shared" aria-label="Folder path" />
                </label>
                <label className="field">
                  <span>Access</span>
                  <select value={access} onChange={(event) => { setAccess(event.target.value as "read" | "write" | "owner"); setPlan(null); }} aria-label="Folder access">
                    <option value="read">Read</option>
                    <option value="write">Write</option>
                    <option value="owner">Owner</option>
                  </select>
                </label>
                <label className="folder-perm-revoke">
                  <input type="checkbox" checked={revoke} onChange={(event) => { setRevoke(event.target.checked); setPlan(null); }} />
                  Revoke instead of grant
                </label>
                <button type="button" className="btn primary small" onClick={() => void preview()} disabled={busy || !folder.trim()}>
                  {busy ? <Spinner size={11} /> : <Icon name="shield" size={12} />} Show exact commands
                </button>
              </div>
              {plan && (
                <div className="folder-perm-confirm">
                  <strong>Confirm {revoke ? "revoke" : "grant"} {access} on {folder}</strong>
                  <pre className="folder-perm-commands">{plan.commands.join("\n")}</pre>
                  <span className="text-faint text-small">These exact commands run on the server with sudo/root when available. Nothing runs until you confirm.</span>
                  <div className="folder-perm-confirm-actions">
                    <button type="button" className="btn secondary small" onClick={() => setPlan(null)} disabled={busy}>Cancel</button>
                    <button type="button" className="btn primary small" onClick={() => void apply()} disabled={busy}>
                      {busy ? <Spinner size={11} /> : <Icon name="check" size={12} />} Apply exact commands
                    </button>
                  </div>
                </div>
              )}
            </section>
          </>
        )}
      </div>
    </Modal>
  );
}

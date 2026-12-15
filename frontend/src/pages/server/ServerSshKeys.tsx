import { useEffect, useMemo, useState } from "react";
import {
  ClipboardGetText,
  ClipboardSetText,
  EventsOn,
} from "../../../wailsjs/runtime/runtime";
import { api, errorMessage } from "../../lib/api";
import { useCachedQuery } from "../../lib/cache";
import { toast } from "../../lib/toast";
import type {
  LocalSshKey,
  ServerRecord,
  ServerSshKey,
  SshKeyInfo,
  SshKeyInstall,
  SshKeyInstallResult,
  SshKeySource,
  SshKeyTarget,
} from "../../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";

function shortFingerprint(value: string): string {
  if (!value) return "—";
  if (value.length <= 32) return value;
  return `${value.slice(0, 22)}…${value.slice(-6)}`;
}

function prettyDate(value?: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
}

async function writeClipboard(text: string): Promise<boolean> {
  try {
    const copied = await ClipboardSetText(text);
    if (copied !== false) return true;
  } catch {
    // fall through to the browser clipboard
  }
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

async function clearClipboardIfMatches(text: string): Promise<void> {
  try {
    const current = await ClipboardGetText();
    if (current === text) await ClipboardSetText("");
  } catch {
    // Clipboard access can be denied; nothing else to do.
  }
}

function defaultFolderForUser(username: string): string {
  const user = username.trim();
  if (!user) return "";
  return user === "root" ? "/root/.ssh" : `/home/${user}/.ssh`;
}

export default function ServerSshKeys(props: { serverId?: string; server?: ServerRecord }) {
  const query = useCachedQuery("sshkeys:list", () => api.getSshKeys());
  const keys = query.data ?? [];
  const [search, setSearch] = useState("");
  const [createOpen, setCreateOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [detailId, setDetailId] = useState<string | null>(null);
  const [installId, setInstallId] = useState<string | null>(null);
  const [deleteId, setDeleteId] = useState<string | null>(null);
  const [sources, setSources] = useState<SshKeySource[]>([]);
  const [sourceUser, setSourceUser] = useState(props.server?.username ?? "");
  const [sourceFolder, setSourceFolder] = useState(
    defaultFolderForUser(props.server?.username ?? ""),
  );
  const [serverKeys, setServerKeys] = useState<ServerSshKey[]>([]);
  const [serverKeysLoading, setServerKeysLoading] = useState(false);
  const [serverKeysError, setServerKeysError] = useState("");
  const [sourceBusy, setSourceBusy] = useState(false);
  const [remoteReadId, setRemoteReadId] = useState("");
  const [remoteImport, setRemoteImport] = useState<{
    name: string;
    value: string;
    mode: "private" | "public";
    comment?: string;
  } | null>(null);

  useEffect(() => {
    if (!props.serverId || !props.server) {
      setSources([]);
      setServerKeys([]);
      setServerKeysError("");
      return;
    }
    const serverId = props.serverId;
    const loginUser = props.server.username || "root";
    let active = true;
    async function loadServerKeys() {
      setServerKeysLoading(true);
      setServerKeysError("");
      try {
        const saved = await api.getSshKeySources(serverId);
        if (!active) return;
        setSources(saved);
        const match = saved.find((source) => source.username === loginUser) ?? saved[0];
        const user = match?.username || loginUser;
        const folder = match?.folder || defaultFolderForUser(user);
        setSourceUser(user);
        setSourceFolder(folder);
        const found = await api.listServerSshKeys(serverId, user, folder);
        if (!active) return;
        setServerKeys(found);
      } catch (e) {
        if (!active) return;
        setServerKeysError(errorMessage(e));
        setServerKeys([]);
      } finally {
        if (active) setServerKeysLoading(false);
      }
    }
    void loadServerKeys();
    return () => {
      active = false;
    };
  }, [props.serverId, props.server?.username]);

  async function scanServer(user = sourceUser, folder = sourceFolder) {
    if (!props.serverId) return;
    const username = user.trim();
    const targetFolder = folder.trim() || defaultFolderForUser(username);
    setServerKeysLoading(true);
    setServerKeysError("");
    try {
      const found = await api.listServerSshKeys(props.serverId, username, targetFolder);
      setServerKeys(found);
      if (!folder.trim() && targetFolder) setSourceFolder(targetFolder);
    } catch (e) {
      setServerKeysError(errorMessage(e));
      setServerKeys([]);
    } finally {
      setServerKeysLoading(false);
    }
  }

  async function saveSourceAndScan() {
    if (!props.serverId) return;
    const username = sourceUser.trim();
    const folder = sourceFolder.trim() || defaultFolderForUser(username);
    if (!username) {
      setServerKeysError("Enter a server username.");
      return;
    }
    setSourceBusy(true);
    setServerKeysError("");
    try {
      const saved = await api.saveSshKeySource(props.serverId, username, folder);
      const next = await api.getSshKeySources(props.serverId);
      setSources(next);
      setSourceUser(saved.username);
      setSourceFolder(saved.folder);
      toast("SSH key source saved");
      await scanServer(saved.username, saved.folder);
    } catch (e) {
      setServerKeysError(errorMessage(e));
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setSourceBusy(false);
    }
  }

  function selectSource(source: SshKeySource) {
    setSourceUser(source.username);
    setSourceFolder(source.folder);
    void scanServer(source.username, source.folder);
  }

  async function importServerKey(key: ServerSshKey) {
    if (!props.serverId) return;
    setRemoteReadId(key.path);
    setServerKeysError("");
    try {
      const value = await api.readServerSshKey(props.serverId, key.path);
      setRemoteImport({
        name: key.name,
        value,
        mode: key.kind === "private" ? "private" : "public",
        comment: key.comment || undefined,
      });
    } catch (e) {
      setServerKeysError(errorMessage(e));
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setRemoteReadId("");
    }
  }

  async function copyServerPublic(key: ServerSshKey) {
    if (await writeClipboard(key.publicKey)) toast("Public key copied");
    else toast("Could not access the clipboard", { tone: "error" });
  }

  const needle = search.trim().toLowerCase();
  const visible = useMemo(
    () =>
      keys.filter(
        (key) =>
          !needle ||
          [key.name, key.type, key.fingerprint, key.comment ?? ""]
            .join(" ")
            .toLowerCase()
            .includes(needle),
      ),
    [keys, needle],
  );
  const detail = keys.find((key) => key.id === detailId) ?? null;
  const installKey = keys.find((key) => key.id === installId) ?? null;
  const deleteKey = keys.find((key) => key.id === deleteId) ?? null;

  async function refresh() {
    await query.revalidate();
  }

  async function copyPublic(key: SshKeyInfo) {
    if (await writeClipboard(key.publicKey)) toast("Public key copied");
    else toast("Could not access the clipboard", { tone: "error" });
  }

  return (
    <div className="svc-page">
      <div className="svc-subbar">
        <div className="svc-card-title">
          SSH Keys <span className="svc-tab-count">{keys.length}</span>
        </div>
        <div className="ws-grow" />
        {query.loading && <Spinner size={14} />}
        <button type="button" className="btn secondary small" onClick={() => setImportOpen(true)}>
          <Icon name="download" size={13} /> Import
        </button>
        <button type="button" className="btn primary small" onClick={() => setCreateOpen(true)}>
          <Icon name="plus" size={13} /> New key
        </button>
      </div>

      <div className="svc-rowbar">
        <div className="filter-search user-filter">
          <Icon name="search" size={13} />
          <input
            value={search}
            placeholder="Search by name, type or fingerprint"
            onChange={(event) => setSearch(event.target.value)}
          />
        </div>
        <div className="ws-grow" />
        <span className="text-faint text-small">
          {visible.length} of {keys.length}
        </span>
      </div>

      {query.error && <div className="form-error">{query.error}</div>}

      {props.serverId && props.server && (
        <section className="svc-card key-server-panel">
          <div className="key-server-head">
            <div>
              <div className="svc-card-title">Keys on {props.server.name}</div>
              <div className="key-server-sub">
                SSH keys already on this server. Set the source folder per user.
              </div>
            </div>
            <div className="ws-grow" />
            {serverKeysLoading && <Spinner size={14} />}
            <button
              type="button"
              className="icon-button"
              title="Scan server folder"
              disabled={serverKeysLoading || sourceBusy}
              onClick={() => void scanServer()}
            >
              <Icon name="refresh" size={15} />
            </button>
          </div>

          <div className="key-source-form">
            <label className="field">
              <span>Server user</span>
              <input
                className="text-input"
                list="key-source-users"
                value={sourceUser}
                placeholder={props.server.username}
                onChange={(event) => {
                  const nextUser = event.target.value;
                  setSourceUser(nextUser);
                  setSourceFolder((previous) =>
                    !previous || previous === defaultFolderForUser(sourceUser)
                      ? defaultFolderForUser(nextUser)
                      : previous,
                  );
                }}
              />
              <datalist id="key-source-users">
                {[...new Set([props.server.username, ...sources.map((source) => source.username)])].map(
                  (user) => (
                    <option key={user} value={user} />
                  ),
                )}
              </datalist>
            </label>
            <label className="field key-source-folder">
              <span>SSH folder on server</span>
              <input
                className="text-input mono"
                value={sourceFolder}
                placeholder={defaultFolderForUser(sourceUser) || "/home/deploy/.ssh"}
                onChange={(event) => setSourceFolder(event.target.value)}
              />
            </label>
            <div className="key-source-actions">
              <button
                type="button"
                className="btn secondary small"
                disabled={serverKeysLoading || sourceBusy}
                onClick={() => void scanServer()}
              >
                <Icon name="refresh" size={13} /> Scan
              </button>
              <button
                type="button"
                className="btn primary small"
                disabled={sourceBusy || !sourceUser.trim()}
                onClick={() => void saveSourceAndScan()}
              >
                {sourceBusy ? <Spinner size={13} /> : <Icon name="save" size={13} />} Save folder
              </button>
            </div>
          </div>

          {sources.length > 0 && (
            <div className="key-source-chips">
              <span className="key-source-chips-label">Saved folders</span>
              {sources.map((source) => (
                <button
                  key={source.username}
                  type="button"
                  className={`key-source-chip ${
                    source.username === sourceUser.trim() && source.folder === sourceFolder.trim()
                      ? "active"
                      : ""
                  }`}
                  title={`${source.username} · ${source.folder}`}
                  onClick={() => selectSource(source)}
                >
                  <Icon name="key" size={11} />
                  {source.username}
                  <span className="mono">{source.folder}</span>
                </button>
              ))}
            </div>
          )}

          {serverKeysError && <div className="form-error key-source-error">{serverKeysError}</div>}

          {serverKeysLoading && serverKeys.length === 0 ? (
            <div className="key-local-empty">
              <Spinner size={14} /> Reading keys from{" "}
              <span className="mono">{sourceFolder || defaultFolderForUser(sourceUser) || "~/.ssh"}</span>…
            </div>
          ) : serverKeys.length === 0 ? (
            <div className="key-local-empty text-faint text-small">
              No SSH keys found in{" "}
              <span className="mono">
                {sourceFolder || defaultFolderForUser(sourceUser) || "~/.ssh"}
              </span>{" "}
              on this server.
            </div>
          ) : (
            <div className="key-server-list">
              {serverKeys.map((key) => {
                const locked = key.kind === "private" && key.passphraseProtected;
                return (
                  <div className="key-server-row" key={key.path}>
                    <span className="key-server-icon">
                      <Icon name={key.kind === "private" ? "key" : "file"} size={15} />
                    </span>
                    <div className="key-server-main">
                      <div className="user-name-row">
                        <span className="key-server-name mono">{key.name}</span>
                        <span
                          className={`key-badge ${
                            key.kind === "private" ? (locked ? "locked" : "private") : "public"
                          }`}
                        >
                          {locked ? "locked" : key.kind === "private" ? "private" : "public"}
                        </span>
                        <span className="ws-chip">{key.type}</span>
                        {key.comment && <span className="key-server-comment">{key.comment}</span>}
                      </div>
                      <div className="key-server-meta">
                        {key.fingerprint ? (
                          <span className="key-fingerprint mono" title={key.fingerprint}>
                            {shortFingerprint(key.fingerprint)}
                          </span>
                        ) : (
                          <span className="text-faint">no fingerprint</span>
                        )}
                        <span className="mono key-server-path" title={key.path}>
                          {key.path}
                        </span>
                      </div>
                    </div>
                    <div className="proc-actions">
                      {key.publicKey && (
                        <button
                          type="button"
                          className="icon-button small"
                          title="Copy public key"
                          onClick={() => void copyServerPublic(key)}
                        >
                          <Icon name="copy" size={14} />
                        </button>
                      )}
                      <button
                        type="button"
                        className="btn secondary small"
                        aria-label={`Import ${key.name}`}
                        disabled={remoteReadId === key.path}
                        onClick={() => void importServerKey(key)}
                      >
                        {remoteReadId === key.path ? (
                          <Spinner size={13} />
                        ) : (
                          <Icon name="download" size={13} />
                        )}{" "}
                        Import
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </section>
      )}

      {!query.loading && keys.length === 0 ? (
        <EmptyState
          title="No SSH keys yet"
          hint="Create a key or import one you already use. Private keys live in your OS keychain, never in the database."
          action={
            <button type="button" className="btn primary" onClick={() => setCreateOpen(true)}>
              Create your first SSH key
            </button>
          }
        />
      ) : (
        <div className="svc-card proc-table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>Name</th>
                <th>Type</th>
                <th>Fingerprint</th>
                <th>Installed on</th>
                <th>Created</th>
                <th>Last used</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {visible.map((key) => (
                <tr key={key.id}>
                  <td>
                    <div className="svc-row-main">
                      <div className="user-name-row">
                        <button
                          type="button"
                          className="key-name-button"
                          onClick={() => setDetailId(key.id)}
                        >
                          {key.name}
                        </button>
                        <span className={`key-badge ${key.hasPrivate ? "private" : "public"}`}>
                          {key.hasPrivate
                            ? key.passphraseProtected
                              ? "locked"
                              : "private"
                            : "public"}
                        </span>
                      </div>
                      <div className="user-sub">{key.comment || key.type}</div>
                    </div>
                  </td>
                  <td className="proc-mono">{key.type}</td>
                  <td className="key-fingerprint" title={key.fingerprint}>
                    {shortFingerprint(key.fingerprint)}
                  </td>
                  <td>
                    {key.installs.length === 0 ? (
                      <span className="text-faint">—</span>
                    ) : (
                      key.installs.map((install) => install.serverName || install.serverId).join(", ")
                    )}
                  </td>
                  <td>{prettyDate(key.createdAt)}</td>
                  <td>{prettyDate(key.lastUsedAt)}</td>
                  <td>
                    <div className="proc-actions">
                      <button
                        type="button"
                        className="icon-button small"
                        title="Copy public key"
                        onClick={() => void copyPublic(key)}
                      >
                        <Icon name="copy" size={14} />
                      </button>
                      <button
                        type="button"
                        className="icon-button small"
                        title="Install on servers"
                        onClick={() => setInstallId(key.id)}
                      >
                        <Icon name="server" size={14} />
                      </button>
                      <button
                        type="button"
                        className="icon-button small"
                        title="View key"
                        onClick={() => setDetailId(key.id)}
                      >
                        <Icon name="eye" size={14} />
                      </button>
                      <button
                        type="button"
                        className="icon-button small danger"
                        title="Delete key"
                        onClick={() => setDeleteId(key.id)}
                      >
                        <Icon name="trash" size={14} />
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
              {visible.length === 0 && (
                <tr>
                  <td colSpan={7} className="table-empty">
                    No matching keys.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}

      {createOpen && (
        <CreateKeyDialog
          onClose={() => setCreateOpen(false)}
          onCreated={async (key) => {
            setCreateOpen(false);
            await refresh();
            setDetailId(key.id);
          }}
        />
      )}

      {importOpen && (
        <ImportKeyDialog
          onClose={() => setImportOpen(false)}
          onCreated={async (key) => {
            setImportOpen(false);
            await refresh();
            setDetailId(key.id);
          }}
        />
      )}

      {detail && (
        <KeyDetailDialog
          keyInfo={detail}
          onClose={() => setDetailId(null)}
          onChanged={refresh}
          onDelete={() => {
            setDetailId(null);
            setDeleteId(detail.id);
          }}
        />
      )}

      {installKey && (
        <InstallKeyDialog
          keyInfo={installKey}
          currentServerId={props.serverId}
          onClose={() => setInstallId(null)}
          onChanged={refresh}
        />
      )}

      {deleteKey && (
        <DeleteKeyDialog
          keyInfo={deleteKey}
          onClose={() => setDeleteId(null)}
          onDeleted={refresh}
        />
      )}

      {remoteImport && (
        <ImportKeyDialog
          initial={remoteImport}
          onClose={() => setRemoteImport(null)}
          onCreated={async (key) => {
            setRemoteImport(null);
            await refresh();
            setDetailId(key.id);
          }}
        />
      )}
    </div>
  );
}

function CreateKeyDialog(props: {
  onClose: () => void;
  onCreated: (key: SshKeyInfo) => Promise<void>;
}) {
  const [name, setName] = useState("");
  const [type, setType] = useState("ed25519");
  const [comment, setComment] = useState("");
  const [passphrase, setPassphrase] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit() {
    if (!name.trim()) return;
    setBusy(true);
    setError("");
    try {
      const key = await api.createSshKey({
        name: name.trim(),
        type,
        comment: comment.trim() || undefined,
        passphrase: passphrase || undefined,
      });
      toast(`Generated ${key.name} (${key.type})`);
      await props.onCreated(key);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title="Create SSH key"
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button
            type="button"
            className="btn primary"
            onClick={() => void submit()}
            disabled={busy || !name.trim()}
          >
            {busy && <Spinner size={13} />} Generate key
          </button>
        </>
      }
    >
      <div className="form-row">
        <label className="field">
          <span>Name</span>
          <input
            autoFocus
            className="text-input"
            value={name}
            placeholder="Laptop deploy key"
            onChange={(event) => setName(event.target.value)}
          />
        </label>
        <label className="field">
          <span>Key type</span>
          <select value={type} onChange={(event) => setType(event.target.value)}>
            <option value="ed25519">Ed25519 (recommended)</option>
            <option value="rsa">RSA 4096</option>
            <option value="ecdsa">ECDSA P-256</option>
          </select>
        </label>
      </div>
      <label className="field">
        <span>Comment (optional)</span>
        <input
          className="text-input"
          value={comment}
          placeholder="owner@laptop"
          onChange={(event) => setComment(event.target.value)}
        />
      </label>
      <label className="field">
        <span>Passphrase (optional)</span>
        <input
          className="text-input"
          type="password"
          value={passphrase}
          onChange={(event) => setPassphrase(event.target.value)}
        />
      </label>
      <p className="form-note">
        The private key is saved to your operating system keychain. Daystack never writes it to
        the database or logs, and it is only read when a connection needs it.
      </p>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function ImportKeyDialog(props: {
  onClose: () => void;
  onCreated: (key: SshKeyInfo) => Promise<void>;
  initial?: {
    name?: string;
    value?: string;
    mode?: "private" | "public";
    comment?: string;
  };
}) {
  const prefilled = Boolean(props.initial?.value);
  const [mode, setMode] = useState<"private" | "public">(props.initial?.mode ?? "private");
  const [name, setName] = useState(props.initial?.name ?? "");
  const [comment, setComment] = useState(props.initial?.comment ?? "");
  const [passphrase, setPassphrase] = useState("");
  const [value, setValue] = useState(props.initial?.value ?? "");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [localFolder, setLocalFolder] = useState("");
  const [localKeys, setLocalKeys] = useState<LocalSshKey[]>([]);
  const [localLoading, setLocalLoading] = useState(false);
  const [localError, setLocalError] = useState("");
  const [selectedPath, setSelectedPath] = useState("");

  async function scanLocal(folder = localFolder) {
    setLocalLoading(true);
    setLocalError("");
    try {
      const found = await api.listLocalSshKeys(folder);
      setLocalFolder(folder);
      setLocalKeys(found);
    } catch (e) {
      setLocalError(errorMessage(e));
      setLocalKeys([]);
    } finally {
      setLocalLoading(false);
    }
  }

  useEffect(() => {
    if (!prefilled) void scanLocal("");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function pickFile() {
    try {
      const text = await api.pickSshKeyFile();
      if (text) {
        setValue(text);
        setSelectedPath("");
      }
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  async function chooseFolder() {
    try {
      const folder = await api.pickSshKeyFolder();
      if (folder) await scanLocal(folder);
    } catch (e) {
      setLocalError(errorMessage(e));
    }
  }

  async function useLocalKey(key: LocalSshKey) {
    setLocalError("");
    try {
      const text = await api.readLocalSshKey(key.path);
      setValue(text);
      setSelectedPath(key.path);
      if (!name.trim()) setName(key.name);
    } catch (e) {
      setLocalError(errorMessage(e));
    }
  }

  const visibleLocal = useMemo(
    () => localKeys.filter((key) => key.kind === (mode === "private" ? "private" : "public")),
    [localKeys, mode],
  );

  async function submit() {
    if (!name.trim() || !value.trim()) return;
    setBusy(true);
    setError("");
    try {
      const key =
        mode === "private"
          ? await api.importSshKey({
              name: name.trim(),
              privateKey: value,
              passphrase: passphrase || undefined,
              comment: comment.trim() || undefined,
            })
          : await api.importSshPublicKey({
              name: name.trim(),
              publicKey: value,
              comment: comment.trim() || undefined,
            });
      toast(`Imported ${key.name}`);
      await props.onCreated(key);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title="Import SSH key"
      wide
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button
            type="button"
            className="btn primary"
            onClick={() => void submit()}
            disabled={busy || !name.trim() || !value.trim()}
          >
            {busy && <Spinner size={13} />} Import key
          </button>
        </>
      }
    >
      <div className="segmented">
        <button
          type="button"
          className={mode === "private" ? "active" : ""}
          onClick={() => setMode("private")}
        >
          Private key
        </button>
        <button
          type="button"
          className={mode === "public" ? "active" : ""}
          onClick={() => setMode("public")}
        >
          Public key only
        </button>
      </div>

      <div className="field">
        <span>{prefilled ? "Server key loaded" : "Existing keys on this computer"}</span>
        {prefilled ? (
          <div className="form-note">
            Loaded from the server SSH folder. Add a passphrase below if the key is encrypted.
          </div>
        ) : (
          <div className="key-local">
            <div className="key-local-head">
            <span className="key-local-dir mono" title={localFolder || "~/.ssh"}>
              {localFolder || "~/.ssh"}
            </span>
            <div className="ws-grow" />
            <button
              type="button"
              className="btn ghost small"
              disabled={localLoading}
              onClick={() => void scanLocal()}
            >
              {localLoading ? <Spinner size={12} /> : <Icon name="refresh" size={12} />} Scan
            </button>
            <button
              type="button"
              className="btn secondary small"
              onClick={() => void chooseFolder()}
            >
              <Icon name="folder" size={12} /> Choose folder
            </button>
          </div>
          {localError && <div className="form-error">{localError}</div>}
          {visibleLocal.length === 0 ? (
            <div className="key-local-empty text-faint text-small">
              {localLoading
                ? "Looking for keys…"
                : mode === "private"
                  ? "No private keys found in this folder."
                  : "No .pub files found in this folder."}
            </div>
          ) : (
            <div className="key-local-list">
              {visibleLocal.map((key) => (
                <button
                  key={key.path}
                  type="button"
                  className={`key-local-item ${selectedPath === key.path ? "active" : ""}`}
                  onClick={() => void useLocalKey(key)}
                  title={key.path}
                >
                  <Icon name={key.kind === "private" ? "key" : "file"} size={14} />
                  <span className="key-local-name mono">{key.name}</span>
                  <span className="key-local-type">{key.type}</span>
                </button>
              ))}
            </div>
          )}
          </div>
        )}
      </div>

      <div className="form-row">
        <label className="field">
          <span>Name</span>
          <input
            autoFocus
            className="text-input"
            value={name}
            onChange={(event) => setName(event.target.value)}
          />
        </label>
        <label className="field">
          <span>Comment (optional)</span>
          <input
            className="text-input"
            value={comment}
            onChange={(event) => setComment(event.target.value)}
          />
        </label>
      </div>

      {mode === "private" && (
        <label className="field">
          <span>Passphrase (only if the key is encrypted)</span>
          <input
            className="text-input"
            type="password"
            value={passphrase}
            onChange={(event) => setPassphrase(event.target.value)}
          />
        </label>
      )}

      <label className="field">
        <span>{mode === "private" ? "Private key" : "Public key line"}</span>
        <textarea
          className="text-input svc-console-input"
          rows={6}
          value={value}
          placeholder={
            mode === "private"
              ? "-----BEGIN OPENSSH PRIVATE KEY-----"
              : "ssh-ed25519 AAAA... user@laptop"
          }
          onChange={(event) => {
            setValue(event.target.value);
            setSelectedPath("");
          }}
        />
      </label>

      {mode === "private" && (
        <button type="button" className="btn secondary small" onClick={() => void pickFile()}>
          <Icon name="folder" size={13} /> Choose a file
        </button>
      )}

      <p className="form-note">
        {mode === "private"
          ? "The private key is stored in your OS keychain. Duplicate fingerprints are rejected."
          : "A public-only entry can be installed on servers but cannot be used to log in."}
      </p>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function KeyDetailDialog(props: {
  keyInfo: SshKeyInfo;
  onClose: () => void;
  onChanged: () => Promise<void>;
  onDelete: () => void;
}) {
  const key = props.keyInfo;
  const [name, setName] = useState(key.name);
  const [comment, setComment] = useState(key.comment ?? "");
  const [revealed, setRevealed] = useState("");
  const [revealWarning, setRevealWarning] = useState(false);
  const [unlockOpen, setUnlockOpen] = useState(false);
  const [unlocked, setUnlocked] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [removeInstall, setRemoveInstall] = useState<SshKeyInstall | null>(null);

  const changed = name.trim() !== key.name || comment !== (key.comment ?? "");

  useEffect(() => {
    if (!revealed) return;
    const timer = setTimeout(() => setRevealed(""), 30_000);
    return () => clearTimeout(timer);
  }, [revealed]);

  async function save() {
    setSaving(true);
    setError("");
    try {
      await api.renameSshKey(key.id, name.trim(), comment);
      toast("Key updated");
      await props.onChanged();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setSaving(false);
    }
  }

  async function copyPublic() {
    if (await writeClipboard(key.publicKey)) toast("Public key copied");
    else toast("Could not access the clipboard", { tone: "error" });
  }

  async function copyPrivate() {
    if (!(await writeClipboard(revealed))) {
      toast("Could not access the clipboard", { tone: "error" });
      return;
    }
    toast("Private key copied. The clipboard will be cleared in 60 seconds.");
    const value = revealed;
    setTimeout(() => {
      void clearClipboardIfMatches(value);
    }, 60_000);
  }

  async function exportPublic() {
    try {
      const path = await api.exportSshPublicKey(key.id);
      if (path) toast("Public key saved");
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    }
  }

  return (
    <Modal
      title={key.name}
      wide
      onClose={props.onClose}
      footer={
        <button type="button" className="btn secondary" onClick={props.onClose}>
          Close
        </button>
      }
    >
      <div className="key-meta">
        <div className="key-meta-item">
          <span>Type</span>
          <div className="proc-mono">{key.type}</div>
        </div>
        <div className="key-meta-item">
          <span>Fingerprint</span>
          <div className="key-fingerprint" title={key.fingerprint}>
            {key.fingerprint}
          </div>
        </div>
        <div className="key-meta-item">
          <span>Created</span>
          <div>{prettyDate(key.createdAt)}</div>
        </div>
        <div className="key-meta-item">
          <span>Last used</span>
          <div>{prettyDate(key.lastUsedAt)}</div>
        </div>
      </div>

      <div className="form-row">
        <label className="field">
          <span>Name</span>
          <input className="text-input" value={name} onChange={(event) => setName(event.target.value)} />
        </label>
        <label className="field">
          <span>Comment</span>
          <input
            className="text-input"
            value={comment}
            onChange={(event) => setComment(event.target.value)}
          />
        </label>
      </div>
      {changed && (
        <div className="key-inline-actions">
          <button type="button" className="btn primary small" disabled={saving || !name.trim()} onClick={() => void save()}>
            {saving && <Spinner size={12} />} Save changes
          </button>
          <button
            type="button"
            className="btn ghost small"
            onClick={() => {
              setName(key.name);
              setComment(key.comment ?? "");
            }}
          >
            Reset
          </button>
        </div>
      )}

      <div className="svc-card">
        <div className="svc-card-head">
          <span className="svc-card-title">Public key</span>
          <div className="ws-grow" />
          <button type="button" className="btn ghost small" onClick={() => void copyPublic()}>
            <Icon name="copy" size={13} /> Copy
          </button>
          <button type="button" className="btn ghost small" onClick={() => void exportPublic()}>
            <Icon name="download" size={13} /> Export .pub
          </button>
        </div>
        <pre className="code-block key-code">{key.publicKey}</pre>
      </div>

      <div className="svc-card">
        <div className="svc-card-head">
          <span className="svc-card-title">Private key</span>
          {key.hasPrivate && key.passphraseProtected && (
            <span className={`key-badge ${unlocked ? "private" : ""}`}>{unlocked ? "unlocked" : "locked"}</span>
          )}
          <div className="ws-grow" />
          {key.hasPrivate && key.passphraseProtected && !unlocked && (
            <button type="button" className="btn secondary small" onClick={() => setUnlockOpen(true)}>
              <Icon name="lock" size={13} /> Unlock
            </button>
          )}
          {key.hasPrivate && !revealed && (
            <button type="button" className="btn secondary small" onClick={() => setRevealWarning(true)}>
              <Icon name="eye" size={13} /> Reveal private key
            </button>
          )}
        </div>
        {!key.hasPrivate ? (
          <div className="svc-card-pad text-faint">
            This entry only has a public key. It can be installed on servers, but it cannot be
            used to log in.
          </div>
        ) : revealed ? (
          <div className="svc-card-pad key-value">
            <div className="key-warning">
              Private key visible for 30 seconds. Do not paste it into chats, logs or screenshots.
            </div>
            <pre className="code-block key-code">{revealed}</pre>
            <div className="key-inline-actions">
              <button type="button" className="btn secondary small" onClick={() => void copyPrivate()}>
                <Icon name="copy" size={13} /> Copy private key
              </button>
              <button type="button" className="btn ghost small" onClick={() => setRevealed("")}>
                Hide now
              </button>
            </div>
          </div>
        ) : (
          <div className="svc-card-pad text-faint">
            The value is stored in your OS keychain and is hidden by default.
          </div>
        )}
      </div>

      <div className="svc-card">
        <div className="svc-card-head">
          <span className="svc-card-title">
            Installed on <span className="svc-tab-count">{key.installs.length}</span>
          </span>
        </div>
        {key.installs.length === 0 ? (
          <div className="svc-empty">Not installed on any server yet.</div>
        ) : (
          <div className="svc-card-pad key-value">
            {key.installs.map((install) => (
              <div className="key-install-row" key={install.id}>
                <Icon name="server" size={14} />
                <div className="svc-row-main">
                  <div className="svc-row-title">{install.serverName || install.serverId}</div>
                  <div className="svc-row-meta">
                    {install.remoteUser} · installed {prettyDate(install.installedAt)}
                    {install.lastVerifiedAt ? ` · verified ${prettyDate(install.lastVerifiedAt)}` : " · not verified"}
                  </div>
                </div>
                <button
                  type="button"
                  className="btn ghost small"
                  onClick={() => setRemoveInstall(install)}
                >
                  Remove
                </button>
              </div>
            ))}
          </div>
        )}
      </div>

      {error && <div className="form-error">{error}</div>}

      <div className="key-inline-actions">
        <button type="button" className="btn danger small" onClick={props.onDelete}>
          <Icon name="trash" size={13} /> Delete key
        </button>
      </div>

      {revealWarning && (
        <ConfirmDialog
          title="Reveal private key?"
          message={
            <p>
              Anyone looking at your screen or clipboard can read this key. Daystack hides it
              again after 30 seconds.
            </p>
          }
          warning="Never share a private key. Prefer copying the public key when you only need to authorize a server."
          confirmLabel="Reveal"
          danger
          onConfirm={async () => {
            const value = await api.revealSshKey(key.id);
            setRevealed(value);
          }}
          onClose={() => setRevealWarning(false)}
        />
      )}

      {unlockOpen && (
        <UnlockKeyDialog
          keyInfo={key}
          onClose={() => setUnlockOpen(false)}
          onUnlocked={() => {
            setUnlocked(true);
            setUnlockOpen(false);
          }}
        />
      )}

      {removeInstall && (
        <ConfirmDialog
          title={`Remove from ${removeInstall.serverName || removeInstall.serverId}?`}
          message={
            <p>
              This removes the key line from <span className="proc-mono">{removeInstall.remoteUser}</span>’s
              authorized_keys on that server. Other keys are left untouched.
            </p>
          }
          confirmLabel="Remove from server"
          danger
          onConfirm={async () => {
            const result = await api.removeSshKeyInstall(
              key.id,
              removeInstall.serverId,
              removeInstall.remoteUser,
            );
            if (result.error) throw new Error(result.error);
            toast("Key removed from the server");
            await props.onChanged();
          }}
          onClose={() => setRemoveInstall(null)}
        />
      )}
    </Modal>
  );
}

function UnlockKeyDialog(props: {
  keyInfo: SshKeyInfo;
  onClose: () => void;
  onUnlocked: () => void;
}) {
  const [passphrase, setPassphrase] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit() {
    setBusy(true);
    setError("");
    try {
      await api.unlockSshKey(props.keyInfo.id, passphrase);
      toast("Key unlocked for this app session");
      props.onUnlocked();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title={`Unlock ${props.keyInfo.name}`}
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button
            type="button"
            className="btn primary"
            disabled={busy || !passphrase}
            onClick={() => void submit()}
          >
            {busy && <Spinner size={13} />} Unlock
          </button>
        </>
      }
    >
      <label className="field">
        <span>Passphrase</span>
        <input
          autoFocus
          className="text-input"
          type="password"
          value={passphrase}
          onChange={(event) => setPassphrase(event.target.value)}
        />
      </label>
      <p className="form-note">
        The passphrase is kept in memory only, for this app session. It is never saved.
      </p>
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function DeleteKeyDialog(props: {
  keyInfo: SshKeyInfo;
  onClose: () => void;
  onDeleted: () => Promise<void>;
}) {
  const key = props.keyInfo;
  const [removeRemote, setRemoveRemote] = useState(key.installs.length > 0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [failures, setFailures] = useState<string[]>([]);
  const [deleted, setDeleted] = useState(false);

  const serverNames = key.installs.map((install) => install.serverName || install.serverId);

  async function submit() {
    setBusy(true);
    setError("");
    const failed: string[] = [];
    if (removeRemote) {
      for (const install of key.installs) {
        try {
          const result = await api.removeSshKeyInstall(key.id, install.serverId, install.remoteUser);
          if (result.error) failed.push(`${install.serverName || install.serverId}: ${result.error}`);
        } catch (e) {
          failed.push(`${install.serverName || install.serverId}: ${errorMessage(e)}`);
        }
      }
    }
    try {
      await api.deleteSshKey(key.id);
      await props.onDeleted();
      if (failed.length > 0) {
        setFailures(failed);
        setDeleted(true);
        toast("Key deleted. Some servers could not be updated.", { tone: "error" });
      } else {
        toast("Key deleted");
        props.onClose();
      }
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title={`Delete ${key.name}?`}
      danger
      onClose={props.onClose}
      footer={
        deleted ? (
          <button type="button" className="btn secondary" onClick={props.onClose}>
            Close
          </button>
        ) : (
          <>
            <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
              Cancel
            </button>
            <button type="button" className="btn danger-solid" onClick={() => void submit()} disabled={busy}>
              {busy && <Spinner size={13} />} Delete key
            </button>
          </>
        )
      }
    >
      <p>
        <strong>{key.name}</strong> will be removed from Daystack and from your OS keychain. This
        cannot be undone.
      </p>
      {serverNames.length > 0 ? (
        <p>
          Servers using this key will have no key configured until you choose another one:{" "}
          <strong>{serverNames.join(", ")}</strong>.
        </p>
      ) : (
        <p className="text-faint">No server is currently using this key.</p>
      )}
      {key.installs.length > 0 && (
        <label className="svc-check">
          <input
            type="checkbox"
            checked={removeRemote}
            onChange={(event) => setRemoveRemote(event.target.checked)}
          />
          Also remove this key from authorized_keys on the servers where Daystack installed it
        </label>
      )}
      {failures.length > 0 && (
        <div className="key-warning">
          <div>Could not remove the key from:</div>
          <ul>
            {failures.map((failure) => (
              <li key={failure}>{failure}</li>
            ))}
          </ul>
        </div>
      )}
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function InstallKeyDialog(props: {
  keyInfo: SshKeyInfo;
  currentServerId?: string;
  onClose: () => void;
  onChanged: () => Promise<void>;
}) {
  const key = props.keyInfo;
  const [servers, setServers] = useState<ServerRecord[]>([]);
  const [selected, setSelected] = useState<Set<string>>(
    () => new Set(props.currentServerId ? [props.currentServerId] : []),
  );
  const [remoteUser, setRemoteUser] = useState("");
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState<{ index: number; total: number } | null>(null);
  const [results, setResults] = useState<SshKeyInstallResult[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    api
      .getServers()
      .then(setServers)
      .catch((e) => setError(errorMessage(e)));
  }, []);

  useEffect(() => {
    const off = EventsOn("sshkeys:install", (payload: unknown) => {
      const data = payload as { index?: number; total?: number; result?: SshKeyInstallResult };
      if (!data?.result) return;
      setProgress({ index: data.index ?? 0, total: data.total ?? 0 });
      setResults((previous) => [
        ...previous.filter((result) => result.serverId !== data.result?.serverId),
        data.result as SshKeyInstallResult,
      ]);
    });
    return () => {
      if (typeof off === "function") off();
    };
  }, []);

  function toggle(id: string) {
    setSelected((previous) => {
      const next = new Set(previous);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  async function install() {
    if (selected.size === 0) return;
    setBusy(true);
    setError("");
    setResults([]);
    setProgress({ index: 0, total: selected.size });
    try {
      const targets: SshKeyTarget[] = [...selected].map((serverId) => ({
        serverId,
        remoteUser: remoteUser.trim(),
      }));
      const final = await api.installSshKeyBulk(key.id, targets);
      setResults(final);
      await props.onChanged();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
      setProgress(null);
    }
  }

  const serverName = (id: string) => servers.find((server) => server.id === id)?.name || id;

  return (
    <Modal
      title={`Install ${key.name}`}
      wide
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            {results.length > 0 && !busy ? "Close" : "Cancel"}
          </button>
          <button
            type="button"
            className="btn primary"
            onClick={() => void install()}
            disabled={busy || selected.size === 0}
          >
            {busy && <Spinner size={13} />}
            {busy ? "Installing…" : `Install on ${selected.size || ""} server${selected.size === 1 ? "" : "s"}`}
          </button>
        </>
      }
    >
      <div className="svc-card key-value svc-card-pad">
        <div className="key-fingerprint" title={key.fingerprint}>
          {shortFingerprint(key.fingerprint)}
        </div>
        <pre className="code-block key-code">{key.publicKey}</pre>
      </div>

      <label className="field">
        <span>Remote user (leave empty to use each server’s login user)</span>
        <input
          className="text-input"
          value={remoteUser}
          placeholder="deploy"
          onChange={(event) => setRemoteUser(event.target.value)}
        />
      </label>

      <div className="field">
        <span>Servers</span>
        <div className="key-server-list">
          {servers.length === 0 && <div className="text-faint text-small">No saved servers yet.</div>}
          {servers.map((server) => (
            <label className="svc-check" key={server.id}>
              <input
                type="checkbox"
                checked={selected.has(server.id)}
                onChange={() => toggle(server.id)}
              />
              <strong>{server.name}</strong>
              <span className="text-faint text-small">
                {server.username}@{server.host}:{server.port}
              </span>
            </label>
          ))}
        </div>
      </div>

      {progress && (
        <div className="key-progress">
          Installing {progress.index} of {progress.total}…
        </div>
      )}

      {results.length > 0 && (
        <div className="svc-card">
          <div className="svc-card-head">
            <span className="svc-card-title">Results</span>
          </div>
          <div className="svc-card-pad key-value">
            {results.map((result) => (
              <div className="key-install-row" key={result.serverId}>
                <span className={result.error ? "key-install-fail" : "key-install-ok"}>
                  {result.error ? "✕" : result.verified ? "✓" : "•"}
                </span>
                <div className="svc-row-main">
                  <div className="svc-row-title">{result.serverName || serverName(result.serverId)}</div>
                  <div className="svc-row-meta">
                    {result.remoteUser || "login user"}
                    {result.error
                      ? ` · ${result.error}`
                      : result.verified
                        ? " · installed and login verified"
                        : " · installed (login not verified)"}
                  </div>
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

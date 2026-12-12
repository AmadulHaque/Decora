import { useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import { formatDate } from "../../lib/money";
import type { FileEntry } from "../../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";
import { toast } from "../../lib/toast";

function formatBytes(size: number): string {
  if (size <= 0) return "—";
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  if (size < 1024 * 1024 * 1024) return `${(size / (1024 * 1024)).toFixed(1)} MB`;
  return `${(size / (1024 * 1024 * 1024)).toFixed(1)} GB`;
}

function siblingPath(filePath: string, name: string): string {
  const base = filePath.slice(0, filePath.lastIndexOf("/"));
  return `${base}/${name}`;
}

type DialogKind = "folder" | "file" | "rename" | "chmod";

interface FileDialog {
  kind: DialogKind;
  entry?: FileEntry;
  value: string;
  error: string;
  busy: boolean;
}

interface EditorState {
  path: string;
  content: string;
  loading: boolean;
  saving: boolean;
  error: string;
  saved: boolean;
}

const DIALOG_TITLES: Record<DialogKind, string> = {
  folder: "New folder",
  file: "New file",
  rename: "Rename",
  chmod: "Permissions",
};

const DIALOG_ACTIONS: Record<DialogKind, string> = {
  folder: "Create folder",
  file: "Create file",
  rename: "Rename",
  chmod: "Save permissions",
};

export default function ServerFiles(props: { serverId: string }) {
  const [path, setPath] = useState("");
  const [pathInput, setPathInput] = useState("~");
  const [entries, setEntries] = useState<FileEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [showHidden, setShowHidden] = useState(false);
  const [error, setError] = useState("");
  const [editor, setEditor] = useState<EditorState | null>(null);
  const [dialog, setDialog] = useState<FileDialog | null>(null);
  const [pendingDelete, setPendingDelete] = useState<FileEntry | null>(null);

  const load = useCallback(
    (dir: string) => {
      setLoading(true);
      setError("");
      api
        .serverFiles(props.serverId, dir)
        .then((list) => {
          setEntries(list);
          setPath(dir);
          setPathInput(dir || "~");
        })
        .catch((e) => setError(errorMessage(e)))
        .finally(() => setLoading(false));
    },
    [props.serverId],
  );

  useEffect(() => load(""), [load]);

  const visibleEntries = entries.filter((entry) => showHidden || !entry.name.startsWith("."));
  const hasRootOwned = entries.some((entry) => entry.owner === "root");

  function goUp() {
    if (!path || path === "~" || path === "/") return;
    const parent = path.replace(/\/+$/, "").split("/").slice(0, -1).join("/") || "/";
    load(parent);
  }

  async function openFile(entry: FileEntry) {
    setEditor({
      path: entry.path,
      content: "",
      loading: true,
      saving: false,
      error: "",
      saved: false,
    });
    try {
      const content = await api.serverReadFile(props.serverId, entry.path);
      setEditor((current) => (current ? { ...current, content, loading: false } : current));
    } catch (e) {
      setEditor((current) =>
        current ? { ...current, loading: false, error: errorMessage(e) } : current,
      );
    }
  }

  async function saveFile() {
    if (!editor) return;
    setEditor({ ...editor, saving: true, error: "", saved: false });
    try {
      await api.serverWriteFile(props.serverId, editor.path, editor.content);
      setEditor((current) => (current ? { ...current, saving: false, saved: true } : current));
    } catch (e) {
      setEditor((current) =>
        current ? { ...current, saving: false, error: errorMessage(e) } : current,
      );
    }
  }

  function openDialog(kind: DialogKind, entry?: FileEntry) {
    setDialog({
      kind,
      entry,
      value: kind === "rename" ? entry?.name ?? "" : kind === "chmod" ? entry?.modeOctal ?? "" : "",
      error: "",
      busy: false,
    });
  }

  async function submitDialog() {
    if (!dialog || dialog.busy) return;
    const value = dialog.value.trim();
    if (!value) {
      setDialog({ ...dialog, error: "Enter a value first." });
      return;
    }
    setDialog({ ...dialog, busy: true, error: "" });
    try {
      if (dialog.kind === "folder") {
        await api.createServerFolder(props.serverId, path, value);
        toast(`Created folder “${value}”`);
      } else if (dialog.kind === "file") {
        await api.createServerFile(props.serverId, path, value);
        toast(`Created file “${value}”`);
      } else if (dialog.kind === "rename" && dialog.entry) {
        await api.renameServerFile(
          props.serverId,
          dialog.entry.path,
          siblingPath(dialog.entry.path, value),
        );
        toast(`Renamed to “${value}”`);
      } else if (dialog.kind === "chmod" && dialog.entry) {
        await api.chmodServerFile(props.serverId, dialog.entry.path, value);
        toast(`Permissions updated for “${dialog.entry.name}”`);
      }
      setDialog(null);
      load(path);
    } catch (e) {
      setDialog((current) =>
        current ? { ...current, busy: false, error: errorMessage(e) } : current,
      );
    }
  }

  async function upload() {
    setBusy(true);
    setError("");
    try {
      const target = await api.uploadServerFile(props.serverId, path);
      if (target) {
        toast(`Uploaded to ${target}`);
        load(path);
      }
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  async function download(entry: FileEntry) {
    setBusy(true);
    setError("");
    try {
      const target = await api.downloadServerFile(props.serverId, entry.path);
      if (target) toast(`Saved to ${target}`);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  async function deleteEntry(entry: FileEntry) {
    await api.deleteServerFile(props.serverId, entry.path);
    toast(`Deleted “${entry.name}”`);
    load(path);
  }

  return (
    <div>
      <div className="file-toolbar">
        <div className="file-pathbar">
          <button className="btn secondary" onClick={goUp} disabled={!path || path === "~" || path === "/"}>
            <Icon name="chevronLeft" size={13} /> Up
          </button>
          <button className="btn secondary" onClick={() => load("")} disabled={loading}>
            <Icon name="home" size={13} /> Home
          </button>
          <form
            className="file-path-form"
            onSubmit={(e) => {
              e.preventDefault();
              void load(pathInput);
            }}
          >
            <input
              className="file-path-input mono"
              value={pathInput}
              onChange={(e) => setPathInput(e.target.value)}
              spellCheck={false}
              aria-label="Remote path"
            />
          </form>
          {hasRootOwned && (
            <span className="badge warning" title="Some entries are owned by root">
              sudo
            </span>
          )}
          <button className="btn secondary" onClick={() => load(path)} disabled={loading}>
            <Icon name="refresh" size={14} /> Refresh
          </button>
        </div>
        <div className="file-actions">
          <button className="btn secondary" onClick={() => openDialog("folder")} disabled={loading}>
            <Icon name="plus" size={13} /> New folder
          </button>
          <button className="btn secondary" onClick={() => openDialog("file")} disabled={loading}>
            <Icon name="file" size={13} /> New file
          </button>
          <button className="btn secondary" onClick={() => void upload()} disabled={loading || busy}>
            {busy ? <Spinner size={13} /> : <Icon name="upload" size={13} />} Upload
          </button>
          <button
            className="btn secondary"
            aria-pressed={showHidden}
            onClick={() => setShowHidden((value) => !value)}
          >
            <Icon name="eye" size={13} /> Hidden {showHidden ? "on" : "off"}
          </button>
        </div>
      </div>

      {error && <div className="form-error" style={{ marginBottom: 12 }}>{error}</div>}

      {loading ? (
        <p className="loading-line">Reading directory…</p>
      ) : visibleEntries.length === 0 ? (
        <EmptyState
          title={entries.length > 0 ? "Only hidden entries here" : "This folder is empty"}
          hint={
            entries.length > 0
              ? "Turn on Hidden to show dotfiles in this folder."
              : "Nothing to show here. Use Up to browse another directory."
          }
          mark={<Icon name="folder" size={20} />}
        />
      ) : (
        <div className="card flush">
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Owner</th>
                  <th className="num">Size</th>
                  <th>Mode</th>
                  <th>Modified</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {visibleEntries.map((entry) => (
                  <tr
                    key={entry.path}
                    className="clickable"
                    onClick={() => (entry.isDir ? load(entry.path) : void openFile(entry))}
                  >
                    <td>
                      <span style={{ display: "inline-flex", alignItems: "center", gap: 7 }}>
                        <Icon name={entry.isDir ? "folder" : "file"} size={14} />
                        {entry.name}
                      </span>
                    </td>
                    <td>
                      <span className="mono text-small">
                        {entry.owner || "—"}
                        {entry.group ? `:${entry.group}` : ""}
                      </span>
                      {entry.owner === "root" && (
                        <span className="badge warning" style={{ marginLeft: 6 }}>
                          sudo
                        </span>
                      )}
                    </td>
                    <td className="num muted">{entry.isDir ? "—" : formatBytes(entry.size)}</td>
                    <td className="mono muted">{entry.mode}</td>
                    <td className="muted">
                      {entry.modTime ? formatDate(entry.modTime.slice(0, 10), false) : "—"}
                    </td>
                    <td>
                      <div className="file-row-actions" onClick={(e) => e.stopPropagation()}>
                        {!entry.isDir && (
                          <button
                            className="icon-button small"
                            title={`Download ${entry.name}`}
                            aria-label={`Download ${entry.name}`}
                            onClick={() => void download(entry)}
                            disabled={busy}
                          >
                            <Icon name="download" size={13} />
                          </button>
                        )}
                        <button
                          className="icon-button small"
                          title={`Rename ${entry.name}`}
                          aria-label={`Rename ${entry.name}`}
                          onClick={() => openDialog("rename", entry)}
                        >
                          <Icon name="edit" size={13} />
                        </button>
                        <button
                          className="icon-button small"
                          title={`Permissions for ${entry.name}`}
                          aria-label={`Permissions for ${entry.name}`}
                          onClick={() => openDialog("chmod", entry)}
                        >
                          <Icon name="lock" size={13} />
                        </button>
                        <button
                          className="icon-button small danger"
                          title={`Delete ${entry.name}`}
                          aria-label={`Delete ${entry.name}`}
                          onClick={() => setPendingDelete(entry)}
                        >
                          <Icon name="trash" size={13} />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {editor && (
        <Modal
          title={editor.path}
          onClose={() => setEditor(null)}
          wide
          footer={
            <>
              {editor.saved && <span className="text-small amount-positive">Saved</span>}
              <div className="spacer" />
              <button className="btn secondary" onClick={() => setEditor(null)}>
                Close
              </button>
              <button
                className="btn primary"
                onClick={() => void saveFile()}
                disabled={editor.saving || editor.loading}
              >
                {editor.saving ? <Spinner size={13} /> : <Icon name="save" size={13} />} Save file
              </button>
            </>
          }
        >
          {editor.loading ? (
            <p className="loading-line">Opening file…</p>
          ) : (
            <>
              {editor.error && <div className="form-error" style={{ marginBottom: 10 }}>{editor.error}</div>}
              <textarea
                className="file-editor"
                value={editor.content}
                spellCheck={false}
                onChange={(e) =>
                  setEditor((current) =>
                    current ? { ...current, content: e.target.value, saved: false } : current,
                  )
                }
              />
            </>
          )}
        </Modal>
      )}

      {dialog && (
        <Modal
          title={`${DIALOG_TITLES[dialog.kind]}${dialog.entry ? ` — ${dialog.entry.name}` : ""}`}
          onClose={() => setDialog(null)}
          footer={
            <>
              <button className="btn secondary" onClick={() => setDialog(null)} disabled={dialog.busy}>
                Cancel
              </button>
              <button className="btn primary" onClick={() => void submitDialog()} disabled={dialog.busy}>
                {dialog.busy && <Spinner size={13} />}
                {DIALOG_ACTIONS[dialog.kind]}
              </button>
            </>
          }
        >
          <label className="field">
            <span>{dialog.kind === "chmod" ? "Mode (octal)" : "Name"}</span>
            <input
              autoFocus
              value={dialog.value}
              onChange={(e) => setDialog({ ...dialog, value: e.target.value })}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  void submitDialog();
                }
              }}
              placeholder={dialog.kind === "chmod" ? "0644" : "name"}
              spellCheck={false}
            />
          </label>
          {dialog.kind === "chmod" && (
            <p className="form-note">Use three or four octal digits, for example 0644 or 755.</p>
          )}
          {dialog.error && <div className="form-error">{dialog.error}</div>}
        </Modal>
      )}

      {pendingDelete && (
        <ConfirmDialog
          title={pendingDelete.isDir ? "Delete folder?" : "Delete file?"}
          message={
            <>
              <p>
                Delete <span className="mono">{pendingDelete.path}</span>?
              </p>
              {pendingDelete.isDir && <p className="text-muted text-small">The folder must be empty.</p>}
            </>
          }
          warning="This cannot be undone."
          confirmLabel="Delete"
          danger
          onConfirm={() => deleteEntry(pendingDelete)}
          onClose={() => setPendingDelete(null)}
        />
      )}
    </div>
  );
}

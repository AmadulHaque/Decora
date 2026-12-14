import { Fragment, useCallback, useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import type { FileEntry } from "../../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";
import { toast } from "../../lib/toast";
import { readCache, writeCache } from "../../lib/cache";

function formatBytes(size: number): string {
  if (size <= 0) return "—";
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  if (size < 1024 * 1024 * 1024) return `${(size / (1024 * 1024)).toFixed(1)} MB`;
  return `${(size / (1024 * 1024 * 1024)).toFixed(1)} GB`;
}

function formatStamp(value: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value.slice(0, 16).replace("T", " ");
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(
    date.getHours(),
  )}:${pad(date.getMinutes())}`;
}

function siblingPath(filePath: string, name: string): string {
  const base = filePath.slice(0, filePath.lastIndexOf("/"));
  return `${base}/${name}`;
}

type DialogKind = "folder" | "file" | "rename" | "chmod";
type SortKey = "name" | "size" | "modified";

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
  const filesKey = useCallback(
    (dir: string) => `server:${props.serverId}:files:${dir}`,
    [props.serverId],
  );
  const initialEntries = readCache<FileEntry[]>(filesKey(""));
  const [path, setPath] = useState("");
  const [pathInput, setPathInput] = useState("~");
  const [entries, setEntries] = useState<FileEntry[]>(initialEntries ?? []);
  const [loading, setLoading] = useState(initialEntries === undefined);
  const [busy, setBusy] = useState(false);
  const [showHidden, setShowHidden] = useState(false);
  const [filter, setFilter] = useState("");
  const [sort, setSort] = useState<{ key: SortKey; dir: 1 | -1 }>({ key: "name", dir: 1 });
  const [error, setError] = useState("");
  const [selectedPath, setSelectedPath] = useState<string | null>(null);
  const [editingPath, setEditingPath] = useState(false);
  const [history, setHistory] = useState<{ stack: string[]; index: number }>({
    stack: [""],
    index: 0,
  });
  const [editor, setEditor] = useState<EditorState | null>(null);
  const [dialog, setDialog] = useState<FileDialog | null>(null);
  const [pendingDelete, setPendingDelete] = useState<FileEntry | null>(null);

  const load = useCallback(
    (dir: string) => {
      const cached = readCache<FileEntry[]>(filesKey(dir));
      if (cached) {
        setEntries(cached);
        setPath(dir);
        setPathInput(dir || "~");
      }
      setLoading(cached === undefined);
      setError("");
      api
        .serverFiles(props.serverId, dir)
        .then((list) => {
          writeCache(filesKey(dir), list);
          setEntries(list);
          setPath(dir);
          setPathInput(dir || "~");
        })
        .catch((e) => setError(errorMessage(e)))
        .finally(() => setLoading(false));
    },
    [props.serverId, filesKey],
  );

  useEffect(() => load(""), [load]);

  const navigate = useCallback(
    (dir: string) => {
      setHistory((current) => {
        const stack = current.stack.slice(0, current.index + 1);
        if (stack[stack.length - 1] === dir) return current;
        stack.push(dir);
        return { stack, index: stack.length - 1 };
      });
      load(dir);
    },
    [load],
  );

  function goBack() {
    if (history.index === 0) return;
    setHistory({ ...history, index: history.index - 1 });
    load(history.stack[history.index - 1]);
  }

  function goForward() {
    if (history.index >= history.stack.length - 1) return;
    setHistory({ ...history, index: history.index + 1 });
    load(history.stack[history.index + 1]);
  }

  function goUp() {
    if (!path || path === "~" || path === "/") return;
    const parent = path.replace(/\/+$/, "").split("/").slice(0, -1).join("/") || "/";
    navigate(parent);
  }

  const crumbs = useMemo(() => {
    if (!path || path === "~") return [{ label: "~", path: "" }];
    const out: { label: string; path: string }[] = [];
    if (path.startsWith("/")) {
      out.push({ label: "/", path: "/" });
      const parts = path.split("/").filter(Boolean);
      parts.forEach((part, index) => {
        out.push({ label: part, path: `/${parts.slice(0, index + 1).join("/")}` });
      });
      return out;
    }
    out.push({ label: "~", path: "" });
    const rest = path.startsWith("~/") ? path.slice(2) : path;
    const parts = rest.split("/").filter(Boolean);
    parts.forEach((part, index) => {
      out.push({ label: part, path: parts.slice(0, index + 1).join("/") });
    });
    return out;
  }, [path]);

  const visibleEntries = useMemo(() => {
    const needle = filter.trim().toLowerCase();
    const list = entries.filter(
      (entry) =>
        (showHidden || !entry.name.startsWith(".")) &&
        (!needle || entry.name.toLowerCase().includes(needle)),
    );
    const direction = sort.dir;
    return list.sort((a, b) => {
      if (a.isDir !== b.isDir) return a.isDir ? -1 : 1;
      if (sort.key === "size" && a.size !== b.size) return (a.size - b.size) * direction;
      if (sort.key === "modified") {
        const byTime = (a.modTime || "").localeCompare(b.modTime || "");
        if (byTime !== 0) return byTime * direction;
      }
      const byName = a.name.toLowerCase().localeCompare(b.name.toLowerCase());
      return byName !== 0 ? byName * direction : 0;
    });
  }, [entries, showHidden, filter, sort]);

  const selected = selectedPath
    ? entries.find((entry) => entry.path === selectedPath) ?? null
    : null;
  const hasRootOwned = entries.some((entry) => entry.owner === "root");
  const folderCount = visibleEntries.filter((entry) => entry.isDir).length;
  const fileCount = visibleEntries.length - folderCount;

  function toggleSort(key: SortKey) {
    setSort((current) =>
      current.key === key
        ? { key, dir: current.dir === 1 ? -1 : 1 }
        : { key, dir: key === "name" ? 1 : -1 },
    );
  }

  function openEntry(entry: FileEntry) {
    if (entry.isDir) {
      setSelectedPath(null);
      navigate(entry.path);
    } else {
      void openFile(entry);
    }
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
      setSelectedPath(null);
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
    setSelectedPath(null);
    load(path);
  }

  const canDownload = Boolean(selected && !selected.isDir);

  return (
    <div className="file-manager">
      <div className="fm-pathbar">
        <div className="fm-nav">
          <button
            className="fm-nav-btn"
            title="Back"
            aria-label="Back"
            onClick={goBack}
            disabled={history.index === 0}
          >
            <Icon name="chevronLeft" size={15} />
          </button>
          <button
            className="fm-nav-btn"
            title="Forward"
            aria-label="Forward"
            onClick={goForward}
            disabled={history.index >= history.stack.length - 1}
          >
            <Icon name="chevronRight" size={15} />
          </button>
          <button
            className="fm-nav-btn"
            title="Up one level"
            aria-label="Up one level"
            onClick={goUp}
            disabled={!path || path === "~" || path === "/"}
          >
            <Icon name="arrowUp" size={15} />
          </button>
          <button
            className="fm-nav-btn"
            title="Home directory"
            aria-label="Home directory"
            onClick={() => navigate("")}
          >
            <Icon name="home" size={15} />
          </button>
        </div>

        {editingPath ? (
          <form
            className="fm-crumb-form"
            onSubmit={(e) => {
              e.preventDefault();
              setEditingPath(false);
              navigate(pathInput);
            }}
          >
            <input
              autoFocus
              className="fm-crumb-input mono"
              value={pathInput}
              onChange={(e) => setPathInput(e.target.value)}
              onBlur={() => setEditingPath(false)}
              spellCheck={false}
              aria-label="Remote path"
            />
          </form>
        ) : (
          <div
            className="fm-crumbs"
            title="Double-click to edit the path"
            onDoubleClick={() => {
              setPathInput(path || "~");
              setEditingPath(true);
            }}
          >
            {crumbs.map((crumb, index) => (
              <Fragment key={`${crumb.path}-${index}`}>
                {index > 0 && <Icon name="chevronRight" size={12} />}
                <button
                  type="button"
                  className="fm-crumb"
                  onClick={() => navigate(crumb.path)}
                  title={crumb.path || "~"}
                >
                  {crumb.label}
                </button>
              </Fragment>
            ))}
          </div>
        )}

        <div className="fm-path-actions">
          {hasRootOwned && (
            <span
              className="fm-sudo"
              title="Some entries are owned by root; changing them may require sudo"
            >
              <Icon name="shield" size={12} /> sudo
            </span>
          )}
          <button
            className="fm-nav-btn"
            title="Refresh"
            aria-label="Refresh"
            onClick={() => load(path)}
            disabled={loading}
          >
            {loading ? <Spinner size={14} /> : <Icon name="refresh" size={15} />}
          </button>
          <label className="fm-search">
            <Icon name="search" size={13} />
            <input
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder="Filter"
              spellCheck={false}
              aria-label="Filter entries"
            />
          </label>
        </div>
      </div>

      <div className="fm-toolbar">
        <div className="fm-tools">
          <button
            className="fm-tool"
            onClick={() => void upload()}
            disabled={loading || busy}
            title="Upload a file to this folder"
          >
            {busy ? <Spinner size={14} /> : <Icon name="upload" size={14} />}
            <span>Upload</span>
          </button>
          <span className="fm-divider" />
          <button
            className="fm-tool"
            onClick={() => openDialog("folder")}
            disabled={loading}
            title="Create a folder"
          >
            <Icon name="folderPlus" size={14} /> <span>New folder</span>
          </button>
          <button
            className="fm-tool"
            onClick={() => openDialog("file")}
            disabled={loading}
            title="Create a file"
          >
            <Icon name="filePlus" size={14} /> <span>New file</span>
          </button>
          <span className="fm-divider" />
          <button
            className="fm-tool"
            onClick={() => selected && void download(selected)}
            disabled={!canDownload || busy}
            title="Download the selected file"
          >
            <Icon name="download" size={14} /> <span>Download</span>
          </button>
          <button
            className="fm-tool"
            onClick={() => selected && openDialog("rename", selected)}
            disabled={!selected}
            title="Rename the selected entry"
          >
            <Icon name="edit" size={14} /> <span>Rename</span>
          </button>
          <span className="fm-divider" />
          <button
            className="fm-tool"
            onClick={() => selected && openDialog("chmod", selected)}
            disabled={!selected}
            title="Change permissions"
          >
            <Icon name="key" size={14} /> <span>Permissions</span>
          </button>
          <span className="fm-divider" />
          <button
            className="fm-tool danger"
            onClick={() => selected && setPendingDelete(selected)}
            disabled={!selected}
            title="Delete the selected entry"
          >
            <Icon name="trash" size={14} /> <span>Delete</span>
          </button>
        </div>
        <div className="spacer" />
        <button
          className="fm-tool"
          aria-pressed={showHidden}
          title={showHidden ? "Hide dotfiles" : "Show dotfiles"}
          onClick={() => setShowHidden((value) => !value)}
        >
          <Icon name="eye" size={14} /> <span>Hidden</span>
        </button>
      </div>

      {error && (
        <div className="form-error" style={{ marginBottom: 4 }}>
          {error}
        </div>
      )}

      {loading ? (
        <div className="fm-loading">
          <Spinner size={16} /> Reading directory…
        </div>
      ) : visibleEntries.length === 0 ? (
        <div className="fm-table-card">
          <EmptyState
            title={
              filter.trim()
                ? "No matching entries"
                : entries.length > 0
                  ? "Only hidden entries here"
                  : "This folder is empty"
            }
            hint={
              filter.trim()
                ? "Try a different filter or clear the search."
                : entries.length > 0
                  ? "Turn on Hidden to show dotfiles in this folder."
                  : "Nothing to show here. Use Up to browse another directory."
            }
            mark={<Icon name="folder" size={20} />}
          />
        </div>
      ) : (
        <div className="fm-table-card">
          <div className="fm-table-scroll">
            <table className="data-table fm-table">
              <thead>
                <tr>
                  <th>
                    <button className={`fm-sort ${sort.key === "name" ? "active" : ""}`} onClick={() => toggleSort("name")}>
                      Name
                      {sort.key === "name" && <Icon name={sort.dir === 1 ? "arrowUp" : "arrowDown"} size={11} />}
                    </button>
                  </th>
                  <th className="fm-col-size">
                    <button className={`fm-sort ${sort.key === "size" ? "active" : ""}`} onClick={() => toggleSort("size")}>
                      Size
                      {sort.key === "size" && <Icon name={sort.dir === 1 ? "arrowUp" : "arrowDown"} size={11} />}
                    </button>
                  </th>
                  <th className="fm-col-time">
                    <button className={`fm-sort ${sort.key === "modified" ? "active" : ""}`} onClick={() => toggleSort("modified")}>
                      Modified
                      {sort.key === "modified" && <Icon name={sort.dir === 1 ? "arrowUp" : "arrowDown"} size={11} />}
                    </button>
                  </th>
                  <th className="fm-col-perm">Permissions</th>
                  <th className="fm-col-owner">Owner</th>
                </tr>
              </thead>
              <tbody>
                {visibleEntries.map((entry) => (
                  <tr
                    key={entry.path}
                    className={`fm-row clickable ${selectedPath === entry.path ? "selected" : ""}`}
                    tabIndex={0}
                    onClick={() => setSelectedPath(entry.path)}
                    onDoubleClick={() => openEntry(entry)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") openEntry(entry);
                      if (e.key === " ") {
                        e.preventDefault();
                        setSelectedPath(entry.path);
                      }
                    }}
                  >
                    <td>
                      <span className="fm-name">
                        <span className={`fm-file-icon ${entry.isDir ? "dir" : "file"}`}>
                          <Icon name={entry.isDir ? "folder" : "file"} size={15} />
                        </span>
                        <span className="fm-name-text">{entry.name}</span>
                        {entry.owner === "root" && (
                          <span className="fm-root-dot" title="Owned by root" />
                        )}
                      </span>
                    </td>
                    <td className="fm-col-size muted">{entry.isDir ? "—" : formatBytes(entry.size)}</td>
                    <td className="fm-col-time muted">{formatStamp(entry.modTime)}</td>
                    <td className="fm-col-perm mono text-small">{entry.mode}</td>
                    <td className="fm-col-owner mono text-small">
                      {entry.owner || "—"}
                      {entry.group ? `:${entry.group}` : ""}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="fm-footer">
            <span>
              {visibleEntries.length} {visibleEntries.length === 1 ? "item" : "items"}
            </span>
            <span className="fm-footer-dot" />
            <span>
              {folderCount} {folderCount === 1 ? "folder" : "folders"} · {fileCount}{" "}
              {fileCount === 1 ? "file" : "files"}
            </span>
            {selected && (
              <>
                <span className="fm-footer-dot" />
                <span>
                  Selected <span className="mono">{selected.name}</span>
                </span>
              </>
            )}
            <span className="fm-hint">Double-click to open</span>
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

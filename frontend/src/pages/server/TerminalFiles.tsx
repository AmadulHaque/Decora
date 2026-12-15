import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { KeyboardEvent as ReactKeyboardEvent } from "react";
import { api, errorMessage } from "../../lib/api";
import type { FileEntry } from "../../lib/types";
import { fileKind } from "../../lib/fileIcons";
import { toast } from "../../lib/toast";
import { Icon, Modal, Spinner } from "../../components/ui";
import PermissionsDialog from "../../components/PermissionsDialog";

interface TerminalFilesProps {
  serverId: string;
  initialDir?: string;
  onCd?: (path: string) => void;
  onClose: () => void;
}

interface EditorState {
  entry: FileEntry;
  content: string;
  savedContent: string;
  loading: boolean;
  saving: boolean;
  error: string;
}

function parentDir(value: string): string {
  if (!value || value === "~") return "";
  if (value === "/") return "/";
  const trimmed = value.replace(/\/+$/, "") || "/";
  if (trimmed === "/") return "/";
  const index = trimmed.lastIndexOf("/");
  if (index < 0) return "";
  if (index === 0) return "/";
  return trimmed.slice(0, index);
}

function baseName(value: string): string {
  if (!value || value === "~") return "Home";
  if (value === "/") return "/";
  const trimmed = value.replace(/\/+$/, "");
  const index = trimmed.lastIndexOf("/");
  return trimmed.slice(index + 1) || "/";
}

function formatBytes(size: number): string {
  if (size <= 0) return "";
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  if (size < 1024 * 1024 * 1024) return `${(size / (1024 * 1024)).toFixed(1)} MB`;
  return `${(size / (1024 * 1024 * 1024)).toFixed(1)} GB`;
}

export default function TerminalFiles(props: TerminalFilesProps) {
  const [path, setPath] = useState(props.initialDir || "~");
  const [pathInput, setPathInput] = useState(props.initialDir || "~");
  const [entries, setEntries] = useState<FileEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [selected, setSelected] = useState<FileEntry | null>(null);
  const [permissionEntry, setPermissionEntry] = useState<FileEntry | null>(null);
  const [editor, setEditor] = useState<EditorState | null>(null);
  const [discardPrompt, setDiscardPrompt] = useState(false);
  const requestRef = useRef(0);
  const editorAreaRef = useRef<HTMLTextAreaElement | null>(null);

  const load = useCallback(
    async (target: string) => {
      const request = requestRef.current + 1;
      requestRef.current = request;
      const trimmed = target.trim();
      const input = trimmed === "" ? "~" : trimmed;
      setLoading(true);
      setError("");
      setSelected(null);
      setPathInput(input);
      if (!props.serverId) {
        setEntries([]);
        setPath(input);
        setLoading(false);
        setError("Open a saved server terminal to browse folders and edit its files.");
        return;
      }
      try {
        const list = await api.serverFiles(props.serverId, input === "~" ? "" : input);
        if (request !== requestRef.current) return;
        setEntries(list);
        const resolved = list.length > 0 ? parentDir(list[0].path) : input;
        setPath(resolved || input);
        setPathInput(resolved || input);
      } catch (e) {
        if (request !== requestRef.current) return;
        setEntries([]);
        setPath(input);
        setError(errorMessage(e));
      } finally {
        if (request === requestRef.current) setLoading(false);
      }
    },
    [props.serverId],
  );

  useEffect(() => {
    void load(props.initialDir || "~");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [load]);

  const sorted = useMemo(() => {
    return [...entries].sort((a, b) => {
      if (a.isDir !== b.isDir) return a.isDir ? -1 : 1;
      return a.name.toLowerCase().localeCompare(b.name.toLowerCase());
    });
  }, [entries]);

  async function openEditor(entry: FileEntry) {
    setDiscardPrompt(false);
    setEditor({
      entry,
      content: "",
      savedContent: "",
      loading: true,
      saving: false,
      error: "",
    });
    try {
      const content = await api.serverReadFile(props.serverId, entry.path);
      setEditor((current) =>
        current && current.entry.path === entry.path
          ? { ...current, content, savedContent: content, loading: false }
          : current,
      );
    } catch (e) {
      setEditor((current) =>
        current && current.entry.path === entry.path
          ? { ...current, loading: false, error: errorMessage(e) }
          : current,
      );
    }
  }

  const editorDirty = Boolean(
    editor && !editor.loading && !editor.error && editor.content !== editor.savedContent,
  );

  function requestCloseEditor() {
    if (!editor) return;
    if (editorDirty) {
      setDiscardPrompt(true);
      return;
    }
    setEditor(null);
    setDiscardPrompt(false);
  }

  async function saveEditor() {
    if (!editor || editor.loading || editor.saving || editor.error) return;
    const currentEditor = editor;
    setEditor((current) => (current ? { ...current, saving: true, error: "" } : current));
    try {
      await api.serverWriteFile(props.serverId, currentEditor.entry.path, currentEditor.content);
      setEditor((current) =>
        current && current.entry.path === currentEditor.entry.path
          ? { ...current, saving: false, savedContent: current.content, error: "" }
          : current,
      );
      setDiscardPrompt(false);
      toast(`Saved ${currentEditor.entry.name}`);
      void load(path);
    } catch (e) {
      setEditor((current) =>
        current
          ? { ...current, saving: false, error: errorMessage(e) }
          : current,
      );
    }
  }

  function handleEditorKeyDown(event: ReactKeyboardEvent<HTMLTextAreaElement>) {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "s") {
      event.preventDefault();
      void saveEditor();
      return;
    }
    if (
      event.key === "Tab" &&
      !event.shiftKey &&
      !event.altKey &&
      !event.ctrlKey &&
      !event.metaKey &&
      editor
    ) {
      event.preventDefault();
      const target = event.currentTarget;
      const start = target.selectionStart;
      const end = target.selectionEnd;
      const next = `${editor.content.slice(0, start)}  ${editor.content.slice(end)}`;
      setEditor({ ...editor, content: next });
      setDiscardPrompt(false);
      window.requestAnimationFrame(() => {
        const area = editorAreaRef.current;
        if (!area) return;
        area.selectionStart = start + 2;
        area.selectionEnd = start + 2;
      });
    }
  }

  function goUp() {
    if (path === "/" || !path || loading) return;
    const up = parentDir(path);
    void load(up || "/");
  }

  function cdHere() {
    if (!props.onCd) return;
    props.onCd(path || "~");
  }

  const headerPath = baseName(path);
  const selectedKind = selected ? fileKind(selected.name, selected.isDir) : null;
  const editorKind = editor ? fileKind(editor.entry.name, editor.entry.isDir) : null;

  return (
    <>
      <div className="terminal-library-backdrop" onClick={props.onClose} />
      <div className="terminal-library terminal-files" role="dialog" aria-label="Terminal files">
        <div className="terminal-library-head">
          <span className="terminal-library-title tf-title">
            <span className="tf-title-icon">
              <Icon name="folder" size={14} />
            </span>
            Files
            <span className="tf-header-folder">{headerPath}</span>
          </span>
          {props.onCd && (
            <button
              className="terminal-library-new tf-cd-btn"
              type="button"
              onClick={cdHere}
              title="Switch the terminal to this folder"
            >
              <Icon name="terminal" size={12} /> cd here
            </button>
          )}
          <button
            className="terminal-library-close"
            type="button"
            onClick={props.onClose}
            aria-label="Close terminal files"
          >
            <Icon name="close" size={12} />
          </button>
        </div>

        <form
          className="tf-pathbar"
          onSubmit={(event) => {
            event.preventDefault();
            void load(pathInput);
          }}
        >
          <button
            type="button"
            className="tf-icon-btn"
            title="Up one folder"
            aria-label="Up one folder"
            onClick={goUp}
            disabled={path === "/" || path === "~" || !path || loading}
          >
            <Icon name="arrowUp" size={13} />
          </button>
          <div className="tf-path-input">
            <Icon name="folder" size={13} />
            <input
              value={pathInput}
              onChange={(event) => setPathInput(event.target.value)}
              aria-label="Folder path"
              placeholder="~ or /var/www/html"
              spellCheck={false}
            />
          </div>
          <button className="tf-go-btn" type="submit" aria-label="Go to folder" disabled={loading}>
            Go
          </button>
        </form>

        <div className="tf-selection">
          {selected && selectedKind ? (
            <>
              <span className="tf-selected-name" title={selected.path}>
                <span className={`tf-kind-icon ft-${selectedKind.tone}`}>
                  <Icon name={selectedKind.icon} size={14} />
                </span>
                {selected.path}
              </span>
              <button
                type="button"
                className="tf-action-btn"
                onClick={() => setPermissionEntry(selected)}
                title="Change permissions"
              >
                <Icon name="lock" size={12} /> Permissions
              </button>
              {!selected.isDir && (
                <button
                  type="button"
                  className="tf-action-btn primary"
                  aria-label="Edit file"
                  title="Edit this file"
                  onClick={() => void openEditor(selected)}
                >
                  <Icon name="edit" size={12} /> Edit
                </button>
              )}
            </>
          ) : (
            <span className="tf-selected-hint">
              {selected && selectedKind
                ? selected.name
                : "Select a file to edit, or use the lock icon for permissions"}
            </span>
          )}
        </div>

        <div className="terminal-library-list tf-list">
          {loading && entries.length === 0 ? (
            <div className="tf-state">
              <Spinner size={15} /> Opening folder…
            </div>
          ) : error ? (
            <div className="tf-error">
              <Icon name="warning" size={16} />
              <span>{error}</span>
            </div>
          ) : sorted.length === 0 ? (
            <div className="terminal-library-empty">This folder is empty.</div>
          ) : (
            sorted.map((entry) => {
              const kind = fileKind(entry.name, entry.isDir);
              const isSelected = selected?.path === entry.path;
              return (
                <div
                  key={entry.path}
                  className={`tf-entry ${isSelected ? "selected" : ""} ${
                    entry.isDir ? "is-dir" : ""
                  }`}
                >
                  <button
                    type="button"
                    className="tf-row"
                    title={entry.path}
                    onClick={() => {
                      if (entry.isDir) void load(entry.path);
                      else setSelected(entry);
                    }}
                    onDoubleClick={() => {
                      if (!entry.isDir) void openEditor(entry);
                    }}
                  >
                    <span className={`tf-kind-icon ft-${kind.tone}`}>
                      <Icon name={kind.icon} size={15} />
                    </span>
                    <span className="tf-row-text">
                      <span className="tf-row-name">{entry.name}</span>
                      <span className="tf-row-meta">
                        {entry.isDir ? "Folder" : `${kind.label}${entry.size > 0 ? ` · ${formatBytes(entry.size)}` : ""}`}
                      </span>
                    </span>
                    {entry.isDir && (
                      <span className="tf-row-enter" aria-hidden="true">
                        <Icon name="chevronRight" size={13} />
                      </span>
                    )}
                  </button>
                  <button
                    type="button"
                    className="tf-row-tool"
                    aria-label={`Permissions for ${entry.name}`}
                    title="Permissions"
                    onClick={() => setPermissionEntry(entry)}
                  >
                    <Icon name="lock" size={13} />
                  </button>
                </div>
              );
            })
          )}
        </div>

        <div className="terminal-library-foot tf-foot">
          <span>
            <Icon name="folder" size={11} /> Click a folder to open it
          </span>
          <span>
            <Icon name="edit" size={11} /> Select a file, then Edit
          </span>
        </div>
      </div>

      {editor && editorKind && (
        <Modal
          title={`Edit — ${editor.entry.name}`}
          onClose={requestCloseEditor}
          wide
          className="tf-editor-modal"
          footer={
            <>
              <button
                type="button"
                className="btn secondary"
                onClick={requestCloseEditor}
                disabled={editor.saving}
              >
                {editorDirty ? "Cancel" : "Close"}
              </button>
              <button
                type="button"
                className="btn primary"
                onClick={() => void saveEditor()}
                disabled={editor.loading || editor.saving || Boolean(editor.error) || !editorDirty}
              >
                {editor.saving ? <Spinner size={13} /> : <Icon name="save" size={13} />} Save changes
              </button>
            </>
          }
        >
          <div className="tf-editor">
            <div className="tf-editor-meta">
              <span className={`tf-editor-kind ft-${editorKind.tone}`}>
                <Icon name={editorKind.icon} size={15} />
              </span>
              <span className="tf-editor-path mono" title={editor.entry.path}>
                {editor.entry.path}
              </span>
              <span className="tf-editor-kind-label">{editorKind.label}</span>
              <span
                className={`tf-editor-state ${
                  editor.loading
                    ? ""
                    : editor.error
                      ? "error"
                      : editor.saving
                        ? ""
                        : editorDirty
                          ? "dirty"
                          : "saved"
                }`}
              >
                {editor.loading
                  ? "Opening…"
                  : editor.saving
                    ? "Saving…"
                    : editor.error
                      ? "Read error"
                      : editorDirty
                        ? "Unsaved changes"
                        : "Saved"}
              </span>
            </div>

            {discardPrompt && (
              <div className="tf-discard-bar">
                <span>Discard your unsaved changes?</span>
                <div className="tf-discard-actions">
                  <button
                    type="button"
                    className="btn secondary small"
                    onClick={() => setDiscardPrompt(false)}
                  >
                    Keep editing
                  </button>
                  <button
                    type="button"
                    className="btn danger small"
                    onClick={() => {
                      setDiscardPrompt(false);
                      setEditor(null);
                    }}
                  >
                    Discard
                  </button>
                </div>
              </div>
            )}

            {editor.loading ? (
              <div className="tf-editor-loading">
                <Spinner size={16} /> Opening file…
              </div>
            ) : editor.error ? (
              <div className="form-error tf-editor-error">
                <Icon name="warning" size={15} /> {editor.error}
              </div>
            ) : (
              <textarea
                ref={editorAreaRef}
                className="tf-editor-area"
                value={editor.content}
                aria-label="File content"
                spellCheck={false}
                autoFocus
                onChange={(event) => {
                  const value = event.target.value;
                  setEditor((current) => (current ? { ...current, content: value } : current));
                  setDiscardPrompt(false);
                }}
                onKeyDown={handleEditorKeyDown}
              />
            )}

            {editor.saving && (
              <div className="tf-editor-saving">
                <Spinner size={13} /> Saving back to the server…
              </div>
            )}
          </div>
        </Modal>
      )}

      {permissionEntry && (
        <PermissionsDialog
          serverId={props.serverId}
          entry={permissionEntry}
          onClose={() => setPermissionEntry(null)}
          onApplied={() => {
            setPermissionEntry(null);
            if (selected?.path === permissionEntry.path) {
              setSelected({ ...selected, modeOctal: permissionEntry.modeOctal });
            }
            void load(path);
          }}
        />
      )}
    </>
  );
}

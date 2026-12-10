import { useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import { formatDate } from "../../lib/money";
import type { FileEntry } from "../../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../../components/ui";

function formatBytes(size: number): string {
  if (size <= 0) return "—";
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / (1024 * 1024)).toFixed(1)} MB`;
}

interface EditorState {
  path: string;
  content: string;
  loading: boolean;
  saving: boolean;
  error: string;
  saved: boolean;
}

export default function ServerFiles(props: { serverId: string }) {
  const [path, setPath] = useState("");
  const [entries, setEntries] = useState<FileEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [editor, setEditor] = useState<EditorState | null>(null);

  const load = useCallback(
    (dir: string) => {
      setLoading(true);
      setError("");
      api
        .serverFiles(props.serverId, dir)
        .then((list) => {
          setEntries(list);
          setPath(dir);
        })
        .catch((e) => setError(errorMessage(e)))
        .finally(() => setLoading(false));
    },
    [props.serverId],
  );

  useEffect(() => load(""), [load]);

  function goUp() {
    if (!path) return;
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

  return (
    <div>
      <div className="server-section-toolbar">
        <button className="btn secondary" onClick={goUp} disabled={!path || loading}>
          <Icon name="chevronLeft" size={13} /> Up
        </button>
        <button className="btn secondary" onClick={() => load("")} disabled={loading}>
          <Icon name="home" size={13} /> Home
        </button>
        <span className="mono text-muted" style={{ flex: 1, minWidth: 0, overflowWrap: "anywhere" }}>
          {path || "~"}
        </span>
        <button className="btn secondary" onClick={() => load(path)} disabled={loading}>
          <Icon name="refresh" size={14} /> Refresh
        </button>
      </div>

      {error && <div className="form-error" style={{ marginBottom: 12 }}>{error}</div>}

      {loading ? (
        <p className="loading-line">Reading directory…</p>
      ) : entries.length === 0 ? (
        <EmptyState
          title="This folder is empty"
          hint="Nothing to show here. Use Up to browse another directory."
          mark={<Icon name="folder" size={20} />}
        />
      ) : (
        <div className="card flush">
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>Name</th>
                  <th className="num">Size</th>
                  <th>Mode</th>
                  <th>Modified</th>
                </tr>
              </thead>
              <tbody>
                {entries.map((entry) => (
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
                    <td className="num muted">{entry.isDir ? "—" : formatBytes(entry.size)}</td>
                    <td className="mono muted">{entry.mode}</td>
                    <td className="muted">
                      {entry.modTime ? formatDate(entry.modTime.slice(0, 10), false) : "—"}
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
    </div>
  );
}

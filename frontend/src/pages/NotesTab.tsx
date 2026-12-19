import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import { renderMarkdown } from "../lib/markdown";
import type { Note, NoteFolder, NoteMeta, NoteSearchResult } from "../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../components/ui";
import ConfirmDialog from "../components/ConfirmDialog";
import { toast } from "../lib/toast";
import { clearCache, readCache, useCachedQuery, writeCache } from "../lib/cache";

type SaveState = "idle" | "saving" | "saved" | "error";

const EXPANDED_KEY = "notes_expanded_folders";

function sortFolders(list: NoteFolder[]): NoteFolder[] {
  return [...list].sort(
    (a, b) => a.sortOrder - b.sortOrder || a.name.localeCompare(b.name),
  );
}

function subtreeIDs(root: string, folders: NoteFolder[]): Set<string> {
  const ids = new Set<string>([root]);
  let added = true;
  while (added) {
    added = false;
    for (const folder of folders) {
      if (
        folder.parentId &&
        ids.has(folder.parentId) &&
        !ids.has(folder.id)
      ) {
        ids.add(folder.id);
        added = true;
      }
    }
  }
  return ids;
}

function folderOptions(folders: NoteFolder[], exclude?: Set<string>) {
  const out: { id: string; name: string; depth: number }[] = [];
  const walk = (parent: string, depth: number) => {
    for (const folder of sortFolders(folders.filter((f) => (f.parentId ?? "") === parent))) {
      if (exclude?.has(folder.id)) continue;
      out.push({ id: folder.id, name: folder.name, depth });
      walk(folder.id, depth + 1);
    }
  };
  walk("", 0);
  return out;
}

export default function NotesTab(props: {
  i18n: I18n;
  refreshKey: number;
  notes: NoteMeta[];
  selectedId?: string;
  onSelect: (id: string) => void;
  onDataChanged: () => void;
}) {
  const [note, setNote] = useState<Note | null>(null);
  const [dirty, setDirty] = useState(false);
  const [saveState, setSaveState] = useState<SaveState>("idle");
  const [lastSavedAt, setLastSavedAt] = useState("");
  const [preview, setPreview] = useState(false);
  const [actionError, setActionError] = useState("");
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [treeDelete, setTreeDelete] = useState<NoteMeta | null>(null);
  const bodyRef = useRef<HTMLTextAreaElement | null>(null);
  const loadedIdRef = useRef("");
  const noteRef = useRef<Note | null>(null);
  const dirtyRef = useRef(false);
  const editVersionRef = useRef(0);
  const saveInFlightRef = useRef(false);

  const [folders, setFolders] = useState<NoteFolder[]>([]);
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const [search, setSearch] = useState("");
  const [searchResults, setSearchResults] = useState<NoteSearchResult[]>([]);
  const [searching, setSearching] = useState(false);
  const [createRootNonce, setCreateRootNonce] = useState(0);
  const [moveTarget, setMoveTarget] = useState<
    { kind: "note" | "folder"; id: string; name: string } | null
  >(null);
  const [movePick, setMovePick] = useState("");
  const [deleteFolder, setDeleteFolder] = useState<NoteFolder | null>(null);
  const [deleteMode, setDeleteMode] = useState<"move" | "delete">("move");
  const [folderBusy, setFolderBusy] = useState(false);
  const expandedFor = useRef("");

  const noteKey = props.selectedId ? `notes:note:${props.selectedId}` : "";
  const loadedNote = useCachedQuery<Note>(
    noteKey,
    () => api.getNote(props.selectedId as string),
    0,
    Boolean(props.selectedId),
  );
  const error = actionError || loadedNote.error;

  const loadFolders = useCallback(async () => {
    try {
      const list = await api.getNoteFolders();
      setFolders(list);
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }, []);

  useEffect(() => {
    void loadFolders();
  }, [loadFolders, props.refreshKey]);

  useEffect(() => {
    api
      .getSettings()
      .then((settings) => {
        try {
          const value = JSON.parse(settings[EXPANDED_KEY] || "[]") as string[];
          if (Array.isArray(value)) setExpanded(new Set(value));
        } catch {
          // Ignore malformed expanded-state values.
        }
      })
      .catch(() => undefined);
  }, []);

  function persistExpanded(next: Set<string>) {
    setExpanded(next);
    void api
      .setSetting(EXPANDED_KEY, JSON.stringify([...next]))
      .catch(() => undefined);
  }

  function toggleFolder(id: string) {
    const next = new Set(expanded);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    persistExpanded(next);
  }

  function expandFor(folderId?: string) {
    if (!folderId) return;
    const byID = new Map(folders.map((folder) => [folder.id, folder]));
    const next = new Set(expanded);
    let current: string | undefined = folderId;
    while (current) {
      next.add(current);
      current = byID.get(current)?.parentId;
    }
    persistExpanded(next);
  }

  useEffect(() => {
    if (!props.selectedId) return;
    if (expandedFor.current === props.selectedId) return;
    const target = props.notes.find((item) => item.id === props.selectedId);
    if (!target) return;
    if (!target.folderId) {
      expandedFor.current = props.selectedId;
      return;
    }
    const byID = new Map(folders.map((folder) => [folder.id, folder]));
    if (!byID.has(target.folderId)) return;
    expandFor(target.folderId);
    expandedFor.current = props.selectedId;
  }, [props.selectedId, props.notes, folders]);

  useEffect(() => {
    noteRef.current = note;
  }, [note]);

  useEffect(() => {
    dirtyRef.current = dirty;
  }, [dirty]);

  useEffect(() => {
    if (!props.selectedId) {
      loadedIdRef.current = "";
      noteRef.current = null;
      dirtyRef.current = false;
      editVersionRef.current = 0;
      setNote(null);
      setDirty(false);
      setSaveState("idle");
      setActionError("");
      return;
    }
    if (loadedIdRef.current === props.selectedId) return;
    loadedIdRef.current = props.selectedId;
    setNote(readCache<Note>(noteKey) ?? null);
    setDirty(false);
    setSaveState("idle");
    setActionError("");
  }, [props.selectedId, noteKey]);

  useEffect(() => {
    const next = loadedNote.data;
    if (!next || dirty) return;
    const current = noteRef.current;
    if (current && current.id === next.id && current.updatedAt > next.updatedAt) {
      return;
    }
    if (current && current.id === next.id && editVersionRef.current > 0) {
      return;
    }
    setNote(next);
  }, [loadedNote.data, dirty]);

  useEffect(() => {
    const query = search.trim();
    if (!query) {
      setSearchResults([]);
      setSearching(false);
      return;
    }
    setSearching(true);
    const timer = window.setTimeout(() => {
      api
        .searchNotes(query)
        .then(setSearchResults)
        .catch((e) => setActionError(errorMessage(e)))
        .finally(() => setSearching(false));
    }, 220);
    return () => window.clearTimeout(timer);
  }, [search]);

  const saveNow = useCallback(async () => {
    const current = noteRef.current;
    if (!current || !dirtyRef.current || saveInFlightRef.current) return;
    saveInFlightRef.current = true;
    const version = editVersionRef.current;
    const snapshotTitle = current.title;
    const snapshotContent = current.content;
    const snapshotIcon = current.icon ?? "";
    setSaveState("saving");
    setActionError("");
    try {
      const updated = await api.updateNote(current.id, snapshotTitle, snapshotContent, snapshotIcon);
      const latest = noteRef.current;
      if (latest && latest.id === current.id) {
        setNote((prev) =>
          prev && prev.id === current.id
            ? { ...prev, updatedAt: updated.updatedAt }
            : prev,
        );
        writeCache(`notes:note:${current.id}`, {
          ...updated,
          title: latest.title,
          content: latest.content,
          icon: latest.icon,
        });
      }
      if (editVersionRef.current === version) {
        dirtyRef.current = false;
        setDirty(false);
        setSaveState("saved");
      setLastSavedAt(new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }));
      } else {
        setSaveState("idle");
      }
      props.onDataChanged();
    } catch (e) {
      setSaveState("error");
      setActionError(errorMessage(e));
    } finally {
      saveInFlightRef.current = false;
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.onDataChanged]);

  useEffect(() => {
    if (!dirty || !note) return;
    const timer = window.setTimeout(() => {
      void saveNow();
    }, 700);
    return () => window.clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [note?.title, note?.content, dirty]);  useEffect(() => {
    if (!dirty || !note) return;
    const timer = window.setTimeout(() => {
      void saveNow();
    }, 700);
    return () => window.clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [note?.title, note?.content, dirty]);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        void saveNow();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [saveNow]);

  const wordCount = useMemo(() => {
    const text = note?.content.trim();
    return text ? text.split(/\s+/).length : 0;
  }, [note?.content]);

  const breadcrumb = useMemo(() => {
    const parts: string[] = [];
    const byID = new Map(folders.map((folder) => [folder.id, folder]));
    let current = props.notes.find((item) => item.id === props.selectedId)?.folderId;
    const seen = new Set<string>();
    while (current && !seen.has(current)) {
      seen.add(current);
      const folder = byID.get(current);
      if (!folder) break;
      parts.unshift(folder.name);
      current = folder.parentId;
    }
    return parts;
  }, [folders, props.notes, props.selectedId]);

  async function newPage(folderId: string) {
    try {
      const created = await api.createNoteIn(folderId, "Untitled", "", "notes");
      if (folderId) expandFor(folderId);
      props.onDataChanged();
      props.onSelect(created.id);
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }

  async function createFolder(name: string, parentId: string) {
    try {
      await api.createNoteFolder(name, parentId);
      await loadFolders();
      if (parentId) expandFor(parentId);
      toast(`Folder “${name}” created`);
    } catch (e) {
      const message = errorMessage(e);
      setActionError(message);
      toast(message, { tone: "error" });
      throw e;
    }
  }

  async function renameFolder(id: string, name: string) {
    try {
      await api.renameNoteFolder(id, name);
      await loadFolders();
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    }
  }

  async function moveNoteTo(noteId: string, folderId: string) {
    try {
      await api.moveNote(noteId, folderId);
      if (folderId) expandFor(folderId);
      props.onDataChanged();
      await loadFolders();
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    }
  }

  async function moveFolderTo(folderId: string, parentId: string) {
    try {
      await api.moveNoteFolder(folderId, parentId);
      if (parentId) expandFor(parentId);
      await loadFolders();
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    }
  }

  function requestDeleteFolder(folder: NoteFolder) {
    setDeleteFolder(folder);
    setDeleteMode("move");
  }

  function requestMove(kind: "note" | "folder", id: string, name: string) {
    setMoveTarget({ kind, id, name });
    setMovePick("");
  }

  async function confirmMove() {
    if (!moveTarget) return;
    setFolderBusy(true);
    try {
      if (moveTarget.kind === "folder") {
        await moveFolderTo(moveTarget.id, movePick);
      } else {
        await moveNoteTo(moveTarget.id, movePick);
      }
      setMoveTarget(null);
      toast("Moved");
    } finally {
      setFolderBusy(false);
    }
  }

  const deleteStats = useMemo(() => {
    if (!deleteFolder) return { pages: 0, folders: 0 };
    const ids = subtreeIDs(deleteFolder.id, folders);
    return {
      pages: props.notes.filter((item) => item.folderId && ids.has(item.folderId)).length,
      folders: ids.size - 1,
    };
  }, [deleteFolder, folders, props.notes]);

  async function confirmDeleteFolder() {
    if (!deleteFolder) return;
    const ids = subtreeIDs(deleteFolder.id, folders);
    setFolderBusy(true);
    try {
      await api.deleteNoteFolder(deleteFolder.id, deleteMode);
      toast(`Folder “${deleteFolder.name}” deleted`);
      if (
        deleteMode === "delete" &&
        props.selectedId &&
        props.notes.some(
          (item) =>
            item.id === props.selectedId && item.folderId && ids.has(item.folderId),
        )
      ) {
        props.onSelect("");
      }
      expandedFor.current = "";
      const nextExpanded = new Set(expanded);
      nextExpanded.delete(deleteFolder.id);
      persistExpanded(nextExpanded);
      await loadFolders();
      props.onDataChanged();
      setDeleteFolder(null);
    } catch (e) {
      setActionError(errorMessage(e));
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setFolderBusy(false);
    }
  }

  async function deleteNote() {
    if (!note) return;
    await api.deleteNote(note.id);
    clearCache(`notes:note:${note.id}`);
    toast(`Deleted “${note.title || "Untitled"}”`);
    props.onDataChanged();
    props.onSelect("");
    setDeleteOpen(false);
  }

  async function deleteTreeNote() {
    if (!treeDelete) return;
    try {
      await api.deleteNote(treeDelete.id);
      clearCache(`notes:note:${treeDelete.id}`);
      toast(`Deleted “${treeDelete.title || "Untitled"}”`);
      if (props.selectedId === treeDelete.id) props.onSelect("");
      props.onDataChanged();
      setTreeDelete(null);
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    }
  }

  function update(patch: Partial<Pick<Note, "title" | "content">>) {
    editVersionRef.current += 1;
    setNote((current) => {
      const next = current ? { ...current, ...patch } : current;
      noteRef.current = next;
      return next;
    });
    dirtyRef.current = true;
    setDirty(true);
    setSaveState("idle");
  }

  function wrap(before: string, after = "", lineStart = false) {
    const el = bodyRef.current;
    if (!el || !note) return;
    const start = el.selectionStart;
    const end = el.selectionEnd;
    const value = note.content;
    let insertAt = start;
    if (lineStart) {
      insertAt = value.lastIndexOf("\n", start - 1) + 1;
    }
    const selected = value.slice(insertAt, end);
    const next = value.slice(0, insertAt) + before + selected + after + value.slice(end);
    update({ content: next });
    requestAnimationFrame(() => {
      el.focus();
      const cursor = insertAt + before.length + selected.length;
      el.setSelectionRange(cursor, cursor);
    });
  }

  const saveLabel =
    saveState === "saving"
      ? "Saving…"
      : saveState === "saved"
        ? `Saved${lastSavedAt ? " · " + lastSavedAt : ""}`
        : saveState === "error"
          ? "Save failed"
          : dirty
            ? "Unsaved"
            : "";
  const moveExclude =
    moveTarget?.kind === "folder"
      ? subtreeIDs(moveTarget.id, folders)
      : undefined;
  const searchActive = search.trim().length > 0;

  return (
    <div className="notes-shell">
      <aside className="notes-list-pane">
        <div className="notes-list-head">
          <div className="filter-search" style={{ minWidth: 0 }}>
            <Icon name="search" size={13} />
            <input
              placeholder="Search all pages"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </div>
          <button
            className="btn primary block"
            onClick={() => {
              setSearch("");
              setCreateRootNonce((value) => value + 1);
            }}
          >
            <Icon name="folderPlus" size={13} /> New folder
          </button>
          <button className="notes-root-new" onClick={() => void newPage("")}>
            <Icon name="plus" size={12} /> New page at root
          </button>
        </div>

        <div className="notes-list">
          {searchActive ? (
            searching && searchResults.length === 0 ? (
              <div className="notes-tree-empty">
                <Spinner size={13} /> Searching…
              </div>
            ) : searchResults.length === 0 ? (
              <div className="home-empty">No matching pages.</div>
            ) : (
              searchResults.map((result) => (
                <button
                  key={result.id}
                  className="notes-search-result"
                  onClick={() => {
                    expandFor(result.folderId);
                    props.onSelect(result.id);
                    setSearch("");
                  }}
                >
                  <div className="note-list-title">{result.title || "Untitled"}</div>
                  <div className="notes-search-path">{result.folderPath}</div>
                  <div className="note-list-meta">{result.preview || "Empty page"}</div>
                </button>
              ))
            )
          ) : (
            <NotesTree
              folders={folders}
              notes={props.notes}
              selectedId={props.selectedId}
              expanded={expanded}
              onToggle={toggleFolder}
              onSelect={props.onSelect}
              onNewPage={(folderId) => void newPage(folderId)}
              onNewFolderRoot={() => setCreateRootNonce((value) => value + 1)}
              onRequestDeleteFolder={requestDeleteFolder}
              onRequestMoveFolder={(folder) => requestMove("folder", folder.id, folder.name)}
              onRequestMoveNote={(item) => requestMove("note", item.id, item.title || "Untitled")}
              onRequestDeleteNote={(item) => setTreeDelete(item)}
              createFolder={createFolder}
              renameFolder={renameFolder}
              moveNoteTo={moveNoteTo}
              moveFolderTo={moveFolderTo}
              createRootNonce={createRootNonce}
            />
          )}
        </div>
      </aside>

      <div className="note-editor">
        {error && (
          <div className="form-error" style={{ margin: 12 }}>
            {error}
          </div>
        )}
        {!note ? (
          <div className="note-empty">
            <EmptyState
              title="Select a page or create a new one"
              mark={<Icon name="notes" size={20} />}
              action={
                <button className="btn primary" onClick={() => void newPage("")}>
                  <Icon name="plus" size={13} /> New page
                </button>
              }
            />
          </div>
        ) : (
          <>
            <div className="note-breadcrumb" aria-label="Folder path">
              <span className="note-breadcrumb-root">Notes</span>
              {breadcrumb.map((name) => (
                <span key={name} className="note-breadcrumb-part">
                  <span className="note-breadcrumb-sep">/</span>
                  <span>{name}</span>
                </span>
              ))}
            </div>

            <div className="note-editor-head">
              <input
                className="note-title-input"
                placeholder="Untitled"
                value={note.title}
                onChange={(e) => update({ title: e.target.value })}
                onBlur={() => void saveNow()}
              />
              <span className="note-save-state">
                {saveState === "saving" && <Spinner size={12} />} {saveLabel}
              </span>
              <span className="note-save-state">{wordCount} words</span>
              <button
                className="icon-button"
                title="Move page"
                onClick={() => requestMove("note", note.id, note.title || "Untitled")}
              >
                <Icon name="folder" size={15} />
              </button>
              <button
                className="icon-button"
                title="Save now"
                onClick={() => void saveNow()}
                disabled={!dirty || saveState === "saving"}
              >
                <Icon name="save" size={15} />
              </button>
              <div className="segmented">
                <button className={!preview ? "active" : ""} onClick={() => setPreview(false)}>
                  Write
                </button>
                <button className={preview ? "active" : ""} onClick={() => setPreview(true)}>
                  Preview
                </button>
              </div>
              <button
                className="icon-button"
                title="Delete page"
                aria-label={`Delete ${note.title || "Untitled"}`}
                onClick={() => setDeleteOpen(true)}
              >
                <Icon name="trash" size={15} />
              </button>
            </div>

            <div className="note-toolbar">
              <button className="note-tool" title="Heading 1" onClick={() => wrap("# ", "", true)}>
                H1
              </button>
              <button className="note-tool" title="Heading 2" onClick={() => wrap("## ", "", true)}>
                H2
              </button>
              <button className="note-tool" title="Heading 3" onClick={() => wrap("### ", "", true)}>
                H3
              </button>
              <button className="note-tool" title="Bold" onClick={() => wrap("**", "**")}>
                <strong>B</strong>
              </button>
              <button className="note-tool" title="Italic" onClick={() => wrap("*", "*")}>
                <em>I</em>
              </button>
              <button className="note-tool" title="Bulleted list" onClick={() => wrap("- ", "", true)}>
                • List
              </button>
              <button className="note-tool" title="Checklist" onClick={() => wrap("- [ ] ", "", true)}>
                ☐
              </button>
              <button className="note-tool" title="Numbered list" onClick={() => wrap("1. ", "", true)}>
                1. List
              </button>
              <button className="note-tool" title="Inline code" onClick={() => wrap("`", "`")}>
                {"</>"}
              </button>
              <button className="note-tool" title="Quote" onClick={() => wrap("> ", "", true)}>
                ❝
              </button>
              <button className="note-tool" title="Divider" onClick={() => wrap("\n---\n")}>
                —
              </button>
            </div>

            <div className="note-body">
              {preview ? (
                <div
                  className="note-preview"
                  dangerouslySetInnerHTML={{ __html: renderMarkdown(note.content) }}
                />
              ) : (
                <textarea
                  ref={bodyRef}
                  className="note-textarea"
                  placeholder={
                    "Start writing…\n\nMarkdown is supported: # headings, **bold**, - lists, - [ ] tasks, ``` code ```"
                  }
                  value={note.content}
                  onChange={(e) => update({ content: e.target.value })}
                  onBlur={() => void saveNow()}
                  spellCheck={false}
                />
              )}
            </div>
          </>
        )}
      </div>

      {deleteOpen && note && (
        <ConfirmDialog
          title="Delete this page?"
          message={`Delete “${note.title || "Untitled"}”? The page is removed from this device.`}
          warning="This cannot be undone."
          confirmLabel="Delete page"
          danger
          onConfirm={deleteNote}
          onClose={() => setDeleteOpen(false)}
        />
      )}

      {treeDelete && (
        <ConfirmDialog
          title="Delete this page?"
          message={`Delete “${treeDelete.title || "Untitled"}”? The page is removed from this device.`}
          warning="This cannot be undone."
          confirmLabel="Delete page"
          danger
          onConfirm={deleteTreeNote}
          onClose={() => setTreeDelete(null)}
        />
      )}

      {deleteFolder && (
        <Modal
          title={`Delete “${deleteFolder.name}”?`}
          danger
          onClose={() => setDeleteFolder(null)}
          footer={
            <>
              <button
                type="button"
                className="btn secondary"
                onClick={() => setDeleteFolder(null)}
                disabled={folderBusy}
              >
                Cancel
              </button>
              <button
                type="button"
                className="btn danger-solid"
                onClick={() => void confirmDeleteFolder()}
                disabled={folderBusy}
              >
                {folderBusy && <Spinner size={13} />} Delete folder
              </button>
            </>
          }
        >
          <p>
            This folder contains <strong>{deleteStats.pages}</strong>{" "}
            {deleteStats.pages === 1 ? "page" : "pages"} and{" "}
            <strong>{deleteStats.folders}</strong>{" "}
            {deleteStats.folders === 1 ? "subfolder" : "subfolders"}.
          </p>
          <label className="svc-check">
            <input
              type="radio"
              name="delete-mode"
              checked={deleteMode === "move"}
              onChange={() => setDeleteMode("move")}
            />
            Move pages and subfolders up one level (recommended)
          </label>
          <label className="svc-check">
            <input
              type="radio"
              name="delete-mode"
              checked={deleteMode === "delete"}
              onChange={() => setDeleteMode("delete")}
            />
            Delete this folder and everything inside
          </label>
          {deleteMode === "delete" && (
            <div className="key-warning">
              Every page inside this folder and its subfolders will be removed. This cannot be
              undone from the app.
            </div>
          )}
        </Modal>
      )}

      {moveTarget && (
        <Modal
          title={`Move “${moveTarget.name}”`}
          onClose={() => setMoveTarget(null)}
          footer={
            <>
              <button
                type="button"
                className="btn secondary"
                onClick={() => setMoveTarget(null)}
                disabled={folderBusy}
              >
                Cancel
              </button>
              <button
                type="button"
                className="btn primary"
                onClick={() => void confirmMove()}
                disabled={folderBusy}
              >
                {folderBusy && <Spinner size={13} />} Move here
              </button>
            </>
          }
        >
          <div className="notes-folder-options">
            <button
              type="button"
              className={`notes-folder-option ${movePick === "" ? "active" : ""}`}
              onClick={() => setMovePick("")}
            >
              <Icon name="notes" size={14} /> Notes (root)
            </button>
            {folderOptions(folders, moveExclude).map((option) => (
              <button
                type="button"
                key={option.id}
                className={`notes-folder-option ${movePick === option.id ? "active" : ""}`}
                style={{ paddingLeft: 12 + Math.min(option.depth, 6) * 16 }}
                onClick={() => setMovePick(option.id)}
              >
                <Icon name="folder" size={14} /> {option.name}
              </button>
            ))}
          </div>
        </Modal>
      )}
    </div>
  );
}

function NotesTree(props: {
  folders: NoteFolder[];
  notes: NoteMeta[];
  selectedId?: string;
  expanded: Set<string>;
  onToggle: (id: string) => void;
  onSelect: (id: string) => void;
  onNewPage: (folderId: string) => void;
  onNewFolderRoot: () => void;
  onRequestDeleteFolder: (folder: NoteFolder) => void;
  onRequestMoveFolder: (folder: NoteFolder) => void;
  onRequestMoveNote: (note: NoteMeta) => void;
  onRequestDeleteNote: (note: NoteMeta) => void;
  createFolder: (name: string, parentId: string) => Promise<void>;
  renameFolder: (id: string, name: string) => Promise<void>;
  moveNoteTo: (noteId: string, folderId: string) => Promise<void>;
  moveFolderTo: (folderId: string, parentId: string) => Promise<void>;
  createRootNonce: number;
}) {
  const [creatingParent, setCreatingParent] = useState<string | null>(null);
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [menu, setMenu] = useState<{ kind: "folder" | "note"; id: string } | null>(null);
  const [drag, setDrag] = useState<{ kind: "folder" | "note"; id: string } | null>(null);
  const [dropTarget, setDropTarget] = useState<string | null>(null);

  useEffect(() => {
    if (props.createRootNonce > 0) {
      setCreatingParent("");
      setMenu(null);
    }
  }, [props.createRootNonce]);

  useEffect(() => {
    function onDown(event: MouseEvent) {
      const target = event.target as HTMLElement | null;
      if (target?.closest(".notes-tree-menu")) return;
      setMenu(null);
    }
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, []);

  const rootFolders = sortFolders(props.folders.filter((folder) => !folder.parentId));

  const descendants = useMemo(() => {
    if (!drag || drag.kind !== "folder") return new Set<string>();
    return subtreeIDs(drag.id, props.folders);
  }, [drag, props.folders]);

  function canDrop(folderId: string) {
    if (!drag) return false;
    if (drag.kind === "folder") {
      return drag.id !== folderId && !descendants.has(folderId);
    }
    return true;
  }

  async function handleDrop(folderId: string) {
    if (!drag) return;
    const payload = drag;
    setDrag(null);
    setDropTarget(null);
    if (payload.kind === "folder") {
      if (!canDrop(folderId)) return;
      await props.moveFolderTo(payload.id, folderId);
    } else {
      await props.moveNoteTo(payload.id, folderId);
    }
  }

  function startCreate(parentId: string) {
    if (parentId && !props.expanded.has(parentId)) props.onToggle(parentId);
    setCreatingParent(parentId);
    setMenu(null);
  }

  function renderPages(folderId: string, depth: number) {
    return props.notes
      .filter((note) => (note.folderId ?? "") === folderId)
      .map((note) => (
        <div
          key={note.id}
          className={`notes-tree-row page ${note.id === props.selectedId ? "active" : ""}`}
          style={{ paddingLeft: 10 + Math.min(depth, 6) * 14 }}
          draggable
          onDragStart={(event) => {
            event.dataTransfer.effectAllowed = "move";
            event.dataTransfer.setData("text/plain", `note:${note.id}`);
            setDrag({ kind: "note", id: note.id });
          }}
          onDragEnd={() => {
            setDrag(null);
            setDropTarget(null);
          }}
          onClick={() => props.onSelect(note.id)}
        >
          <Icon name="file" size={13} />
          <span className="notes-tree-name">{note.title || "Untitled"}</span>
          <button
            type="button"
            className="notes-tree-more"
            title="Page actions"
            aria-label={`Actions for ${note.title || "Untitled"}`}
            onMouseDown={(event) => event.stopPropagation()}
            onClick={(event) => {
              event.stopPropagation();
              setMenu({ kind: "note", id: note.id });
            }}
          >
            <Icon name="more" size={13} />
          </button>
          {menu?.kind === "note" && menu.id === note.id && (
            <div className="notes-tree-menu" onClick={(event) => event.stopPropagation()}>
              <button
                type="button"
                onClick={() => {
                  setMenu(null);
                  props.onRequestMoveNote(note);
                }}
              >
                <Icon name="folder" size={13} /> Move to…
              </button>
              <button
                type="button"
                className="danger"
                onClick={() => {
                  setMenu(null);
                  props.onRequestDeleteNote(note);
                }}
              >
                <Icon name="trash" size={13} /> Delete page
              </button>
            </div>
          )}
        </div>
      ));
  }

  function renderFolder(folder: NoteFolder, depth: number) {
    const children = sortFolders(props.folders.filter((item) => item.parentId === folder.id));
    const pages = props.notes.filter((note) => note.folderId === folder.id);
    const open = props.expanded.has(folder.id);
    const isDropTarget = dropTarget === folder.id;
    return (
      <div key={folder.id} className="notes-tree-group">
        <div
          className={`notes-tree-row folder ${isDropTarget ? "drop-target" : ""}`}
          style={{ paddingLeft: 8 + Math.min(depth, 6) * 14 }}
          draggable
          onDragStart={(event) => {
            event.dataTransfer.effectAllowed = "move";
            event.dataTransfer.setData("text/plain", `folder:${folder.id}`);
            setDrag({ kind: "folder", id: folder.id });
          }}
          onDragEnd={() => {
            setDrag(null);
            setDropTarget(null);
          }}
          onDragOver={(event) => {
            if (!drag) return;
            if (!canDrop(folder.id)) {
              event.dataTransfer.dropEffect = "none";
              return;
            }
            event.preventDefault();
            event.stopPropagation();
            setDropTarget(folder.id);
          }}
          onDragLeave={() => setDropTarget((current) => (current === folder.id ? null : current))}
          onDrop={(event) => {
            event.preventDefault();
            event.stopPropagation();
            void handleDrop(folder.id);
          }}
          onDoubleClick={() => {
            setRenamingId(folder.id);
            setMenu(null);
          }}
        >
          <button
            type="button"
            className="notes-tree-chevron"
            aria-label={open ? "Collapse folder" : "Expand folder"}
            onClick={() => props.onToggle(folder.id)}
          >
            <Icon name={open ? "chevronDown" : "chevronRight"} size={12} />
          </button>
          <Icon name="folder" size={13} />
          {renamingId === folder.id ? (
            <input
              autoFocus
              className="notes-tree-input"
              defaultValue={folder.name}
              onKeyDown={(event) => {
                if (event.key === "Enter") {
                  const value = (event.target as HTMLInputElement).value.trim();
                  if (value) void props.renameFolder(folder.id, value);
                  setRenamingId(null);
                }
                if (event.key === "Escape") setRenamingId(null);
              }}
              onBlur={() => setRenamingId(null)}
            />
          ) : (
            <button
              type="button"
              className="notes-tree-name"
              onClick={() => props.onToggle(folder.id)}
            >
              {folder.name}
            </button>
          )}
          {folder.pageCount > 0 && (
            <span className="notes-tree-count">{folder.pageCount}</span>
          )}
          <div className="notes-tree-actions">
            <button
              type="button"
              title="New page here"
              aria-label={`New page in ${folder.name}`}
              onClick={(event) => {
                event.stopPropagation();
                props.onNewPage(folder.id);
              }}
            >
              <Icon name="plus" size={13} />
            </button>
            <button
              type="button"
              title="Folder actions"
              aria-label={`Actions for ${folder.name}`}
              onMouseDown={(event) => event.stopPropagation()}
              onClick={(event) => {
                event.stopPropagation();
                setMenu((current) =>
                  current?.kind === "folder" && current.id === folder.id
                    ? null
                    : { kind: "folder", id: folder.id },
                );
              }}
            >
              <Icon name="more" size={13} />
            </button>
          </div>
          {menu?.kind === "folder" && menu.id === folder.id && (
            <div className="notes-tree-menu" onClick={(event) => event.stopPropagation()}>
              <button
                type="button"
                onClick={() => {
                  setMenu(null);
                  props.onNewPage(folder.id);
                }}
              >
                <Icon name="filePlus" size={13} /> New page
              </button>
              <button type="button" onClick={() => startCreate(folder.id)}>
                <Icon name="folderPlus" size={13} /> New subfolder
              </button>
              <button
                type="button"
                onClick={() => {
                  setMenu(null);
                  setRenamingId(folder.id);
                }}
              >
                <Icon name="edit" size={13} /> Rename
              </button>
              <button
                type="button"
                onClick={() => {
                  setMenu(null);
                  props.onRequestMoveFolder(folder);
                }}
              >
                <Icon name="folder" size={13} /> Move to…
              </button>
              <button
                type="button"
                className="danger"
                onClick={() => {
                  setMenu(null);
                  props.onRequestDeleteFolder(folder);
                }}
              >
                <Icon name="trash" size={13} /> Delete folder
              </button>
            </div>
          )}
        </div>

        {open && (
          <div className="notes-tree-children">
            {creatingParent === folder.id && (
              <InlineFolder
                depth={depth + 1}
                onCancel={() => setCreatingParent(null)}
                onCreate={async (name) => {
                  await props.createFolder(name, folder.id);
                  setCreatingParent(null);
                }}
              />
            )}
            {children.map((child) => renderFolder(child, depth + 1))}
            {renderPages(folder.id, depth + 1)}
            {children.length === 0 && pages.length === 0 && creatingParent !== folder.id && (
              <div
                className="notes-tree-empty"
                style={{ paddingLeft: 28 + Math.min(depth + 1, 6) * 14 }}
              >
                No pages yet
              </div>
            )}
          </div>
        )}
      </div>
    );
  }

  return (
    <div
      className={`notes-tree ${dropTarget === "root" ? "root-drop" : ""}`}
      onDragOver={(event) => {
        if (!drag) return;
        event.preventDefault();
        setDropTarget("root");
      }}
      onDragLeave={() => setDropTarget((current) => (current === "root" ? null : current))}
      onDrop={(event) => {
        event.preventDefault();
        void handleDrop("");
      }}
    >
      {creatingParent === "" && (
        <InlineFolder
          key={`root-${props.createRootNonce}`}
          depth={0}
          onCancel={() => setCreatingParent(null)}
          onCreate={async (name) => {
            await props.createFolder(name, "");
            setCreatingParent(null);
          }}
        />
      )}
      {rootFolders.map((folder) => renderFolder(folder, 0))}
      {renderPages("", 0)}
      {rootFolders.length === 0 && props.notes.length === 0 && creatingParent === null && (
        <div className="notes-empty-tree">
          <EmptyState
            title="No folders or pages yet"
            hint="Create a folder or start a page — everything saves automatically."
            mark={<Icon name="folder" size={20} />}
            action={
              <button className="btn primary" onClick={() => props.onNewFolderRoot()}>
                <Icon name="folderPlus" size={13} /> Create folder
              </button>
            }
          />
        </div>
      )}
    </div>
  );
}

function InlineFolder(props: {
  depth: number;
  onCreate: (name: string) => Promise<void>;
  onCancel: () => void;
}) {
  const [value, setValue] = useState("");
  const [busy, setBusy] = useState(false);
  const done = useRef(false);

  async function submit() {
    const name = value.trim();
    if (!name || busy || done.current) return;
    done.current = true;
    setBusy(true);
    try {
      await props.onCreate(name);
    } catch {
      done.current = false;
    } finally {
      setBusy(false);
    }
  }

  return (
    <div
      className="notes-tree-row creating"
      style={{ paddingLeft: 10 + Math.min(props.depth, 6) * 14 }}
    >
      <Icon name="folderPlus" size={13} />
      <input
        autoFocus
        className="notes-tree-input"
        placeholder="Folder name"
        value={value}
        onChange={(event) => setValue(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === "Enter") void submit();
          if (event.key === "Escape") props.onCancel();
        }}
        onBlur={() => {
          if (value.trim()) void submit();
          else props.onCancel();
        }}
      />
      {busy && <Spinner size={12} />}
    </div>
  );
}

import { useEffect, useMemo, useRef, useState } from "react";
import type { I18n } from "../i18n";
import { api, errorMessage } from "../lib/api";
import { renderMarkdown } from "../lib/markdown";
import { formatDate } from "../lib/money";
import type { Note, NoteMeta } from "../lib/types";
import { EmptyState, Icon, Spinner } from "../components/ui";

type SaveState = "idle" | "saving" | "saved" | "error";

export default function NotesTab(props: {
  i18n: I18n;
  notes: NoteMeta[];
  selectedId?: string;
  onSelect: (id: string) => void;
  onDataChanged: () => void;
}) {
  const { i18n } = props;
  const [search, setSearch] = useState("");
  const [note, setNote] = useState<Note | null>(null);
  const [dirty, setDirty] = useState(false);
  const [saveState, setSaveState] = useState<SaveState>("idle");
  const [preview, setPreview] = useState(false);
  const [error, setError] = useState("");
  const bodyRef = useRef<HTMLTextAreaElement | null>(null);

  useEffect(() => {
    if (!props.selectedId) {
      setNote(null);
      return;
    }
    let cancelled = false;
    api
      .getNote(props.selectedId)
      .then((n) => {
        if (cancelled) return;
        setNote(n);
        setDirty(false);
        setSaveState("idle");
        setError("");
      })
      .catch((e) => {
        if (!cancelled) setError(errorMessage(e));
      });
    return () => {
      cancelled = true;
    };
  }, [props.selectedId]);

  useEffect(() => {
    if (!dirty || !note) return;
    const timer = window.setTimeout(async () => {
      setSaveState("saving");
      try {
        const updated = await api.updateNote(note.id, note.title, note.content, note.icon ?? "");
        setNote((current) => (current ? { ...current, ...updated } : updated));
        setDirty(false);
        setSaveState("saved");
        props.onDataChanged();
      } catch (e) {
        setSaveState("error");
        setError(errorMessage(e));
      }
    }, 700);
    return () => window.clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [note?.title, note?.content, dirty]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return props.notes;
    return props.notes.filter(
      (n) => n.title.toLowerCase().includes(q) || n.preview.toLowerCase().includes(q),
    );
  }, [props.notes, search]);

  async function newPage() {
    try {
      const created = await api.createNote("Untitled", "", "notes");
      props.onDataChanged();
      props.onSelect(created.id);
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  async function removeNote() {
    if (!note) return;
    if (!window.confirm(`Delete “${note.title || "Untitled"}”?`)) return;
    try {
      await api.deleteNote(note.id);
      props.onDataChanged();
      props.onSelect("");
    } catch (e) {
      setError(errorMessage(e));
    }
  }

  function update(patch: Partial<Pick<Note, "title" | "content">>) {
    setNote((current) => {
      if (!current) return current;
      return { ...current, ...patch };
    });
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
    let prefix = before;
    if (lineStart) {
      const lineStartIndex = value.lastIndexOf("\n", start - 1) + 1;
      insertAt = lineStartIndex;
      prefix = before;
    }
    const selected = value.slice(insertAt, end);
    const next =
      value.slice(0, insertAt) +
      prefix +
      selected +
      after +
      value.slice(end);
    update({ content: next });
    requestAnimationFrame(() => {
      el.focus();
      const cursor = insertAt + prefix.length + selected.length;
      el.setSelectionRange(cursor, cursor);
    });
  }

  const saveLabel =
    saveState === "saving"
      ? "Saving…"
      : saveState === "saved"
        ? "Saved"
        : saveState === "error"
          ? "Save failed"
          : dirty
            ? "Unsaved"
            : "";

  return (
    <div className="notes-shell">
      <aside className="notes-list-pane">
        <div className="notes-list-head">
          <div className="filter-search" style={{ minWidth: 0 }}>
            <Icon name="search" size={13} />
            <input
              placeholder="Search pages"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </div>
          <button className="btn primary block" onClick={newPage}>
            <Icon name="plus" size={13} /> New page
          </button>
        </div>
        <div className="notes-list">
          {filtered.length === 0 ? (
            <div className="home-empty">
              {props.notes.length === 0 ? "No pages yet." : "No matching pages."}
            </div>
          ) : (
            filtered.map((n) => (
              <button
                key={n.id}
                className={`note-list-item ${n.id === props.selectedId ? "active" : ""}`}
                onClick={() => props.onSelect(n.id)}
              >
                <div className="note-list-title">{n.title || "Untitled"}</div>
                <div className="note-list-meta">
                  {n.preview || "Empty page"} · {formatDate(n.updatedAt.slice(0, 10), i18n.bengaliNumerals)}
                </div>
              </button>
            ))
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
              hint="Pages are stored locally with your notes, links and runbooks."
              mark={<Icon name="notes" size={20} />}
              action={
                <button className="btn primary" onClick={newPage}>
                  <Icon name="plus" size={13} /> New page
                </button>
              }
            />
          </div>
        ) : (
          <>
            <div className="note-editor-head">
              <input
                className="note-title-input"
                placeholder="Untitled"
                value={note.title}
                onChange={(e) => update({ title: e.target.value })}
              />
              <span className="note-save-state">
                {saveState === "saving" && <Spinner size={12} />} {saveLabel}
              </span>
              <div className="segmented">
                <button className={!preview ? "active" : ""} onClick={() => setPreview(false)}>
                  Write
                </button>
                <button className={preview ? "active" : ""} onClick={() => setPreview(true)}>
                  Preview
                </button>
              </div>
              <button className="icon-button" title="Delete page" onClick={removeNote}>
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
              <button className="note-tool" title="Bold" onClick={() => wrap("**", "**")}>
                <strong>B</strong>
              </button>
              <button className="note-tool" title="Italic" onClick={() => wrap("*", "*")}>
                <em>I</em>
              </button>
              <button className="note-tool" title="Bulleted list" onClick={() => wrap("- ", "", true)}>
                • List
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
                  placeholder={"Start writing…\n\nMarkdown is supported: # headings, **bold**, - lists, ``` code ```"}
                  value={note.content}
                  onChange={(e) => update({ content: e.target.value })}
                  spellCheck={false}
                />
              )}
            </div>
          </>
        )}
      </div>
    </div>
  );
}

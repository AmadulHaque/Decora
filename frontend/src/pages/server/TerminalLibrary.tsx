import { useEffect, useMemo, useRef, useState } from "react";
import { Icon } from "../../components/ui";
import {
  DEFAULT_SNIPPETS,
  loadCustomSnippets,
  newSnippetId,
  saveCustomSnippets,
  type CommandSnippet,
} from "../../lib/commandSnippets";

interface FormState {
  id?: string;
  name: string;
  command: string;
  description: string;
  category: string;
}

interface TerminalLibraryProps {
  onInsert: (command: string) => void;
  onClose: () => void;
}

export default function TerminalLibrary(props: TerminalLibraryProps) {
  const [query, setQuery] = useState("");
  const [custom, setCustom] = useState<CommandSnippet[]>(() => loadCustomSnippets());
  const [form, setForm] = useState<FormState | null>(null);
  const [deleteId, setDeleteId] = useState<string | null>(null);
  const searchRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    searchRef.current?.focus();
  }, []);

  useEffect(() => {
    if (!deleteId) return;
    const timer = window.setTimeout(() => setDeleteId(null), 3000);
    return () => window.clearTimeout(timer);
  }, [deleteId]);

  const all = useMemo(() => [...DEFAULT_SNIPPETS, ...custom], [custom]);
  const filtered = useMemo(() => {
    const needle = query.trim().toLowerCase();
    if (!needle) return all;
    return all.filter((snippet) =>
      [snippet.name, snippet.command, snippet.description, snippet.category].some((value) =>
        value.toLowerCase().includes(needle),
      ),
    );
  }, [all, query]);

  const groups = useMemo(() => {
    const map = new Map<string, CommandSnippet[]>();
    for (const snippet of filtered) {
      const list = map.get(snippet.category);
      if (list) list.push(snippet);
      else map.set(snippet.category, [snippet]);
    }
    return [...map.entries()];
  }, [filtered]);

  function saveForm() {
    if (!form) return;
    const command = form.command.trim();
    if (!command) return;
    const name = form.name.trim() || command.split(/\s+/)[0];
    const description = form.description.trim();
    const category = form.category.trim() || "My commands";

    let next: CommandSnippet[];
    if (form.id) {
      next = custom.map((snippet) =>
        snippet.id === form.id
          ? { ...snippet, name, command, description, category }
          : snippet,
      );
    } else {
      next = [
        ...custom,
        {
          id: newSnippetId(),
          name,
          command,
          description,
          category,
          custom: true,
        },
      ];
    }
    setCustom(next);
    saveCustomSnippets(next);
    setForm(null);
  }

  function remove(id: string) {
    const next = custom.filter((snippet) => snippet.id !== id);
    setCustom(next);
    saveCustomSnippets(next);
    setDeleteId(null);
  }

  return (
    <>
      <div className="terminal-library-backdrop" onClick={props.onClose} />
      <div className="terminal-library" role="dialog" aria-label="Command library">
        <div className="terminal-library-head">
          <span className="terminal-library-title">Command library</span>
          <button
            className="terminal-library-new"
            type="button"
            onClick={() =>
              setForm({ name: "", command: "", description: "", category: "My commands" })
            }
          >
            <Icon name="plus" size={11} /> New command
          </button>
          <button
            className="terminal-library-close"
            type="button"
            onClick={props.onClose}
            aria-label="Close command library"
          >
            <Icon name="close" size={12} />
          </button>
        </div>

        <input
          ref={searchRef}
          className="terminal-library-search"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Escape") {
              event.preventDefault();
              props.onClose();
            } else if (event.key === "Enter" && filtered[0]) {
              event.preventDefault();
              props.onInsert(filtered[0].command);
            }
          }}
          placeholder="Search commands — disk, docker, logs, users…"
          aria-label="Search commands"
          spellCheck={false}
        />

        {form && (
          <form
            className="terminal-library-form"
            onSubmit={(event) => {
              event.preventDefault();
              saveForm();
            }}
          >
            <input
              autoFocus
              value={form.name}
              onChange={(event) => setForm({ ...form, name: event.target.value })}
              placeholder="Name"
              aria-label="Command name"
            />
            <input
              className="mono"
              value={form.command}
              onChange={(event) => setForm({ ...form, command: event.target.value })}
              placeholder="Command, e.g. systemctl status <service>"
              aria-label="Command"
              spellCheck={false}
            />
            <input
              value={form.description}
              onChange={(event) => setForm({ ...form, description: event.target.value })}
              placeholder="Short description"
              aria-label="Description"
            />
            <input
              value={form.category}
              onChange={(event) => setForm({ ...form, category: event.target.value })}
              placeholder="Category (default: My commands)"
              aria-label="Category"
            />
            <div className="terminal-library-form-actions">
              <button className="btn primary" type="submit" disabled={!form.command.trim()}>
                {form.id ? "Save" : "Add command"}
              </button>
              <button className="btn secondary" type="button" onClick={() => setForm(null)}>
                Cancel
              </button>
            </div>
          </form>
        )}

        <div className="terminal-library-list">
          {groups.length === 0 && (
            <div className="terminal-library-empty">No commands match “{query}”.</div>
          )}
          {groups.map(([category, snippets]) => (
            <section className="terminal-library-group" key={category}>
              <div className="terminal-library-group-title">{category}</div>
              {snippets.map((snippet) => (
                <div className="terminal-snippet" key={snippet.id}>
                  <button
                    className="terminal-snippet-main"
                    type="button"
                    onClick={() => props.onInsert(snippet.command)}
                    title={`Insert ${snippet.command}`}
                  >
                    <span className="terminal-snippet-head">
                      <span className="terminal-snippet-name">{snippet.name}</span>
                      {snippet.custom && <span className="terminal-snippet-tag">saved</span>}
                    </span>
                    <code className="terminal-snippet-command">{snippet.command}</code>
                    <span className="terminal-snippet-desc">{snippet.description}</span>
                  </button>
                  {snippet.custom && (
                    <div className="terminal-snippet-tools">
                      <button
                        type="button"
                        title="Edit command"
                        aria-label={`Edit ${snippet.name}`}
                        onClick={() =>
                          setForm({
                            id: snippet.id,
                            name: snippet.name,
                            command: snippet.command,
                            description: snippet.description,
                            category: snippet.category,
                          })
                        }
                      >
                        <Icon name="edit" size={12} />
                      </button>
                      <button
                        type="button"
                        className={deleteId === snippet.id ? "confirm" : ""}
                        title={deleteId === snippet.id ? "Click again to delete" : "Delete command"}
                        aria-label={`Delete ${snippet.name}`}
                        onClick={() =>
                          deleteId === snippet.id ? remove(snippet.id) : setDeleteId(snippet.id)
                        }
                      >
                        {deleteId === snippet.id ? "Delete" : <Icon name="trash" size={12} />}
                      </button>
                    </div>
                  )}
                </div>
              ))}
            </section>
          ))}
        </div>

        <div className="terminal-library-foot">
          Click a command to insert it · it only runs when you press Enter
        </div>
      </div>
    </>
  );
}

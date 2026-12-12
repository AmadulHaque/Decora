import { useEffect, useRef, useState } from "react";
import type { FormEvent, KeyboardEvent } from "react";
import { api, errorMessage } from "../../lib/api";
import type { ServerRecord } from "../../lib/types";
import { Icon } from "../../components/ui";

type LineKind = "command" | "output" | "meta" | "error";

interface Line {
  id: string;
  kind: LineKind;
  text: string;
}

interface Term {
  id: string;
  name: string;
  cwd: string;
  lines: Line[];
  input: string;
  history: string[];
  historyIndex: number;
}

let counter = 0;
function uid(): string {
  counter += 1;
  return `term-${Date.now().toString(36)}-${counter}`;
}

function makeLine(kind: LineKind, text: string): Line {
  return { id: uid(), kind, text };
}

function newTerm(name: string): Term {
  return { id: uid(), name, cwd: "~", lines: [], input: "", history: [], historyIndex: -1 };
}

export default function ServerTerminal(props: {
  server?: ServerRecord;
  hostname?: string;
}) {
  const [terms, setTerms] = useState<Term[]>([newTerm("Terminal 1")]);
  const [activeId, setActiveId] = useState<string>(() => terms[0].id);
  const outputRef = useRef<HTMLDivElement | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);
  const generated = useRef(1);

  const active = terms.find((term) => term.id === activeId) ?? terms[0];

  useEffect(() => {
    const el = outputRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [active?.lines.length, activeId]);

  useEffect(() => {
    inputRef.current?.focus();
  }, [activeId]);

  function updateTerm(id: string, updater: (term: Term) => Term) {
    setTerms((prev) => prev.map((term) => (term.id === id ? updater(term) : term)));
  }

  function addTerm() {
    generated.current += 1;
    const term = newTerm(`Terminal ${generated.current}`);
    setTerms((prev) => [...prev, term]);
    setActiveId(term.id);
  }

  function closeTerm(id: string) {
    setTerms((prev) => {
      const next = prev.filter((term) => term.id !== id);
      if (id === activeId) {
        setActiveId(next.length > 0 ? next[next.length - 1].id : "");
      }
      return next;
    });
  }

  function promptFor(term: Term): string {
    if (!props.server) {
      return `local:${term.cwd}$`;
    }
    const host = props.hostname || props.server.host;
    const path = term.cwd === "~" ? "/" : term.cwd;
    const sigil = props.server.username === "root" ? "#" : "$";
    return `${props.server.username}@${host}:${path}${sigil}`;
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    const term = active;
    if (!term) return;
    const command = term.input.trim();
    if (!command) return;

    if (command === "clear") {
      updateTerm(term.id, (t) => ({ ...t, lines: [], input: "" }));
      return;
    }

    const prompt = promptFor(term);
    updateTerm(term.id, (t) => ({
      ...t,
      lines: [...t.lines, makeLine("command", `${prompt} ${command}`)],
      input: "",
      history: [...t.history, command],
      historyIndex: -1,
    }));

    try {
      const result = props.server
        ? await api.terminalRun(props.server.id, term.id, command)
        : await api.localExec(term.id, command);
      updateTerm(term.id, (t) => {
        const lines = [...t.lines];
        const output = result.output.replace(/\n+$/, "");
        if (output) {
          for (const line of output.split("\n")) {
            lines.push(makeLine("output", line));
          }
        }
        if (result.exitCode !== 0) {
          lines.push(makeLine("meta", `[exit ${result.exitCode}]`));
        }
        return { ...t, lines, cwd: result.cwd || t.cwd };
      });
    } catch (err) {
      updateTerm(term.id, (t) => ({
        ...t,
        lines: [...t.lines, makeLine("error", errorMessage(err))],
      }));
    }
  }

  function onInputKey(e: KeyboardEvent<HTMLInputElement>) {
    const term = active;
    if (!term) return;
    if (e.ctrlKey && e.key.toLowerCase() === "l") {
      e.preventDefault();
      updateTerm(term.id, (t) => ({ ...t, lines: [] }));
      return;
    }
    if (e.key === "ArrowUp") {
      e.preventDefault();
      if (!term.history.length) return;
      const nextIndex =
        term.historyIndex < 0 ? term.history.length - 1 : Math.max(0, term.historyIndex - 1);
      updateTerm(term.id, (t) => ({
        ...t,
        historyIndex: nextIndex,
        input: t.history[nextIndex] ?? "",
      }));
    }
    if (e.key === "ArrowDown") {
      e.preventDefault();
      if (term.historyIndex < 0) return;
      const nextIndex = term.historyIndex + 1;
      updateTerm(term.id, (t) => ({
        ...t,
        historyIndex: nextIndex >= t.history.length ? -1 : nextIndex,
        input: nextIndex >= t.history.length ? "" : t.history[nextIndex],
      }));
    }
  }

  if (!active) {
    return (
      <div className="terminal">
        <div className="terminal-tabs">
          <button
            className="term-tab term-tab-add"
            type="button"
            onClick={addTerm}
            title="New terminal"
            aria-label="New terminal"
          >
            <Icon name="plus" size={12} />
          </button>
        </div>
        <div className="terminal-empty">No terminal open. Press + to start one.</div>
      </div>
    );
  }

  return (
    <div className="terminal">
      <div className="terminal-tabs">
        {terms.map((term) => (
          <div
            key={term.id}
            className={`term-tab ${term.id === activeId ? "active" : ""}`}
          >
            <button
              className="term-tab-select"
              onClick={() => setActiveId(term.id)}
              type="button"
              title={term.name}
              aria-label={term.name}
            >
              <Icon name="terminal" size={13} />
            </button>
            <button
              className="tab-close"
              type="button"
              aria-label={`Close ${term.name}`}
              onClick={() => closeTerm(term.id)}
            >
              <Icon name="close" size={10} />
            </button>
          </div>
        ))}
        <button
          className="term-tab term-tab-add"
          type="button"
          onClick={addTerm}
          title="New terminal"
          aria-label="New terminal"
        >
          <Icon name="plus" size={12} />
        </button>
      </div>

      <div
        className="terminal-output"
        ref={outputRef}
        onClick={() => inputRef.current?.focus()}
      >
        {active.lines.map((line) => (
          <div key={line.id} className={`term-line-${line.kind}`}>
            {line.text}
          </div>
        ))}
        <form className="terminal-input" onSubmit={submit}>
          <span className="terminal-prompt">{promptFor(active)}</span>
          <input
            ref={inputRef}
            value={active.input}
            onChange={(e) => updateTerm(active.id, (t) => ({ ...t, input: e.target.value }))}
            onKeyDown={onInputKey}
            spellCheck={false}
            autoComplete="off"
            autoCapitalize="off"
            aria-label="Terminal command"
          />
        </form>
      </div>
    </div>
  );
}

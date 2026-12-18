import { useEffect, useRef, useState } from "react";
import { Icon } from "../../components/ui";
import type { ServerRecord } from "../../lib/types";
import { toast } from "../../lib/toast";
import TerminalPane, {
  type TerminalMeta,
  type TerminalPaneHandle,
  type TerminalStatus,
} from "./TerminalPane";
import TerminalLibrary from "./TerminalLibrary";
import TerminalFiles from "./TerminalFiles";

interface Tab {
  id: string;
  label: string;
  generation: number;
  status: TerminalStatus;
  error?: string;
  meta?: TerminalMeta;
}

let tabCounter = 0;

function makeTab(): Tab {
  tabCounter += 1;
  return {
    id: `tab-${Date.now().toString(36)}-${tabCounter}`,
    label: "~",
    generation: 0,
    status: "connecting",
  };
}

function cdCommand(path: string): string {
  if (!path || path === "~") return "cd ~";
  if (path.startsWith("~/")) {
    const rest = path.slice(2).replace(/'/g, `'\\''`);
    return `cd "$HOME"/'${rest}'`;
  }
  return `cd -- '${path.replace(/'/g, `'\\''`)}'`;
}

export default function ServerTerminal(props: { server?: ServerRecord; active?: boolean }) {
  const [tabs, setTabs] = useState<Tab[]>(() => [makeTab()]);
  const [activeId, setActiveId] = useState<string>(() => tabs[0].id);
  const [libraryOpen, setLibraryOpen] = useState(false);
  const [filesOpen, setFilesOpen] = useState(false);
  const [highlighting, setHighlighting] = useState(false);
  const [copied, setCopied] = useState(false);
  const panes = useRef(new Map<string, TerminalPaneHandle>());
  const copyTimer = useRef<number | null>(null);

  const serverId = props.server?.id ?? "";
  const activeTab = tabs.find((tab) => tab.id === activeId) ?? null;

  useEffect(
    () => () => {
      if (copyTimer.current !== null) window.clearTimeout(copyTimer.current);
    },
    [],
  );

  function addTab() {
    const tab = makeTab();
    setTabs((prev) => [...prev, tab]);
    setActiveId(tab.id);
    setHighlighting(false);
  }

  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      if (event.altKey || event.shiftKey) return;
      const isMac = /Mac|iPhone|iPad/.test(navigator.userAgent);
      const combo = isMac
        ? event.metaKey && !event.ctrlKey
        : event.ctrlKey && !event.metaKey;
      if (!combo || event.key.toLowerCase() !== "t") return;
      if (!(document.activeElement as HTMLElement | null)?.closest(".terminal")) return;
      event.preventDefault();
      event.stopPropagation();
      addTab();
    }
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, []);

  function closeTab(id: string) {
    setTabs((prev) => {
      const next = prev.filter((tab) => tab.id !== id);
      if (id === activeId) {
        setActiveId(next.length > 0 ? next[next.length - 1].id : "");
      }
      return next;
    });
    panes.current.delete(id);
  }

  function reconnectTab(id: string) {
    setTabs((prev) =>
      prev.map((tab) =>
        tab.id === id
          ? { ...tab, generation: tab.generation + 1, status: "connecting", error: undefined, label: "~" }
          : tab,
      ),
    );
  }

  function updateStatus(id: string, status: TerminalStatus, message?: string) {
    setTabs((prev) =>
      prev.map((tab) => {
        if (tab.id !== id) return tab;
        if (tab.status === status && tab.error === message) return tab;
        return { ...tab, status, error: message };
      }),
    );
  }

  function toggleHighlight() {
    const pane = panes.current.get(activeId);
    if (!pane) return;
    if (highlighting) {
      pane.clearSelection();
      setHighlighting(false);
    } else {
      pane.selectAll();
      setHighlighting(true);
    }
  }

  function updateTitle(id: string, label: string, meta: TerminalMeta) {
    setTabs((prev) =>
      prev.map((tab) => {
        if (tab.id !== id) return tab;
        if (
          tab.label === label &&
          tab.meta?.user === meta.user &&
          tab.meta?.host === meta.host &&
          tab.meta?.cwd === meta.cwd
        ) {
          return tab;
        }
        return { ...tab, label, meta };
      }),
    );
  }

  function insertCommand(command: string) {
    panes.current.get(activeId)?.insert(command);
    setLibraryOpen(false);
  }

  async function copyOutput() {
    const pane = panes.current.get(activeId);
    if (!pane) return;
    const ok = await pane.copyOutput();
    if (!ok) {
      toast("Nothing to copy yet");
      return;
    }
    setCopied(true);
    toast("Copied terminal output");
    if (copyTimer.current !== null) window.clearTimeout(copyTimer.current);
    copyTimer.current = window.setTimeout(() => {
      setCopied(false);
      copyTimer.current = null;
    }, 1600);
  }

  function cdTerminal(path: string) {
    const pane = panes.current.get(activeId);
    if (pane) pane.runCommand(cdCommand(path));
    setFilesOpen(false);
  }

  return (
    <div className="terminal">
      <div className="terminal-tabs">
        <div className="terminal-tab-list">
          {tabs.map((tab) => (
            <div
              key={tab.id}
              className={`term-tab ${tab.id === activeId ? "active" : ""} ${
                tab.status === "error" ? "has-error" : ""
              }`}
            >
              <button
                className="term-tab-select"
                type="button"
                onClick={() => setActiveId(tab.id)}
                title={
                  tab.meta
                    ? `${tab.meta.user}@${tab.meta.host}:${tab.meta.cwd}`
                    : tab.status === "error"
                      ? tab.error || "Terminal error"
                      : "Terminal"
                }
                aria-label={tab.meta ? `${tab.meta.user} at ${tab.meta.cwd}` : "Terminal"}
              >
                <span className="term-tab-label">{tab.label}</span>
                {tab.status === "connecting" && <span className="term-tab-spinner" />}
              </button>
              <button
                className="tab-close"
                type="button"
                aria-label="Close terminal"
                onClick={() => closeTab(tab.id)}
              >
                <Icon name="close" size={10} />
              </button>
            </div>
          ))}
          <button
            className="term-tab term-tab-add"
            type="button"
            onClick={addTab}
            title="New terminal"
            aria-label="New terminal"
          >
            <Icon name="plus" size={12} />
          </button>
        </div>

        <div className="terminal-actions">
          <button
            className={`term-action ${libraryOpen ? "active" : ""}`}
            type="button"
            onClick={() => {
              setFilesOpen(false);
              setLibraryOpen((open) => !open);
            }}
            aria-expanded={libraryOpen}
            title="Search the command library"
          >
            <Icon name="search" size={13} />
            <span>Commands</span>
          </button>
          <button
            className={`term-action ${filesOpen ? "active" : ""}`}
            type="button"
            onClick={() => {
              setLibraryOpen(false);
              setFilesOpen((open) => !open);
            }}
            aria-expanded={filesOpen}
            title="Browse folders and edit files"
          >
            <Icon name="folder" size={13} />
            <span>Files</span>
          </button>
          <button
            className={`term-action ${highlighting ? "active" : ""}`}
            type="button"
            aria-pressed={highlighting}
            onClick={toggleHighlight}
            title="Select all terminal output"
          >
            <Icon name="highlight" size={13} />
            <span>Highlight output</span>
          </button>
          <button
            className={`term-action ${copied ? "active copied" : ""}`}
            type="button"
            aria-label="Copy terminal output"
            title="Copy selected text, or all terminal output"
            onClick={() => void copyOutput()}
          >
            <Icon name="copy" size={13} />
            <span>{copied ? "Copied" : "Copy"}</span>
          </button>
        </div>
      </div>

      <div className="terminal-body">
        {tabs.length === 0 ? (
          <div className="terminal-empty">No terminal open. Press + to start one.</div>
        ) : (
          tabs.map((tab) => (
            <TerminalPane
              key={`${tab.id}:${tab.generation}`}
              ref={(handle) => {
                if (handle) panes.current.set(tab.id, handle);
                else panes.current.delete(tab.id);
              }}
              serverId={serverId}
              active={tab.id === activeId && (props.active ?? true)}
              onTitle={(label, meta) => updateTitle(tab.id, label, meta)}
              onStatus={(status, message) => updateStatus(tab.id, status, message)}
              onSelectionChange={(selected) => {
                if (tab.id === activeId) setHighlighting(selected);
              }}
              onReconnect={() => reconnectTab(tab.id)}
            />
          ))
        )}

        {libraryOpen && (
          <TerminalLibrary onInsert={insertCommand} onClose={() => setLibraryOpen(false)} />
        )}

        {filesOpen && (
          <TerminalFiles
            key={`files:${activeId}`}
            serverId={serverId}
            initialDir={activeTab?.meta?.cwd || "~"}
            onCd={cdTerminal}
            onClose={() => setFilesOpen(false)}
          />
        )}
      </div>
    </div>
  );
}

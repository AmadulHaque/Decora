import { forwardRef, useEffect, useImperativeHandle, useRef, useState } from "react";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";
import {
  ClipboardGetText,
  ClipboardSetText,
  EventsOn,
} from "../../../wailsjs/runtime/runtime";
import { api, errorMessage } from "../../lib/api";
import type { TerminalDataEvent, TerminalExitEvent } from "../../lib/types";
import { Icon } from "../../components/ui";

const TERMINAL_THEME = {
  background: "#0b0d10",
  foreground: "#d8dde4",
  cursor: "#e6e8ec",
  cursorAccent: "#0b0d10",
  selectionBackground: "#16493f",
  black: "#1c2026",
  red: "#e06c75",
  green: "#98c379",
  yellow: "#e5c07b",
  blue: "#52c9ad",
  magenta: "#c678dd",
  cyan: "#56b6c2",
  white: "#c8ccd2",
  brightBlack: "#5c6370",
  brightRed: "#ef7b85",
  brightGreen: "#a9d48a",
  brightYellow: "#f0d197",
  brightBlue: "#7fe0c5",
  brightMagenta: "#d79ae8",
  brightCyan: "#6fcbd6",
  brightWhite: "#f2f4f7",
};

const MONO_FONT =
  '"SFMono-Regular", "JetBrains Mono", Menlo, Monaco, Consolas, "Liberation Mono", monospace';

const ANSI =
  /\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[()][A-Z0-9]/g;

export type TerminalStatus = "connecting" | "ready" | "ended" | "error";

export interface TerminalMeta {
  user: string;
  host: string;
  cwd: string;
}

export interface TerminalPaneHandle {
  focus: () => void;
  selectAll: () => void;
  clearSelection: () => void;
  copyOutput: () => Promise<boolean>;
  insert: (text: string) => void;
  runCommand: (command: string) => void;
}

interface TerminalPaneProps {
  serverId: string;
  active: boolean;
  onTitle: (label: string, meta: TerminalMeta) => void;
  onStatus: (status: TerminalStatus, message?: string) => void;
  onSelectionChange?: (selected: boolean) => void;
  onReconnect: () => void;
}

function decodeBase64(data: string): Uint8Array {
  const binary = atob(data);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) {
    bytes[i] = binary.charCodeAt(i);
  }
  return bytes;
}

async function readClipboard(): Promise<string> {
  try {
    const text = await ClipboardGetText();
    if (typeof text === "string") return text;
  } catch {
    // The native clipboard is not available.
  }
  try {
    return await navigator.clipboard.readText();
  } catch {
    return "";
  }
}

async function writeClipboard(text: string): Promise<void> {
  try {
    const copied = await ClipboardSetText(text);
    if (copied !== false) return;
  } catch {
    // The native clipboard is not available.
  }
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    // Clipboard access can be denied.
  }
}

const PROMPT = /([A-Za-z0-9._-]+)@([A-Za-z0-9._-]+):([^\s#$%]+)\s*[#$%]\s?$/;

const TerminalPane = forwardRef<TerminalPaneHandle, TerminalPaneProps>(
  function TerminalPane(props, ref) {
    const hostRef = useRef<HTMLDivElement | null>(null);
    const termRef = useRef<Terminal | null>(null);
    const fitRef = useRef<FitAddon | null>(null);
    const sessionRef = useRef("");
    const activeRef = useRef(props.active);
    const callbacks = useRef({
      onTitle: props.onTitle,
      onStatus: props.onStatus,
      onSelectionChange: props.onSelectionChange,
    });
    const [status, setStatus] = useState<TerminalStatus>("connecting");
    const [error, setError] = useState("");

    useEffect(() => {
      callbacks.current = {
        onTitle: props.onTitle,
        onStatus: props.onStatus,
        onSelectionChange: props.onSelectionChange,
      };
    });

    useImperativeHandle(
      ref,
      () => ({
        focus: () => termRef.current?.focus(),
        selectAll: () => {
          const term = termRef.current;
          if (!term) return;
          term.selectAll();
          term.focus();
        },
        clearSelection: () => {
          termRef.current?.clearSelection();
        },
        copyOutput: async () => {
          const term = termRef.current;
          if (!term) return false;
          let text = term.hasSelection() ? term.getSelection() : "";
          if (!text) {
            const buffer = term.buffer.active;
            const lines: string[] = [];
            for (let i = 0; i < buffer.length; i += 1) {
              const line = buffer.getLine(i);
              if (!line) continue;
              const value = line.translateToString(true);
              if (line.isWrapped && lines.length > 0) {
                lines[lines.length - 1] += value;
              } else {
                lines.push(value);
              }
            }
            while (lines.length > 0 && !lines[lines.length - 1].trim()) lines.pop();
            while (lines.length > 0 && !lines[0].trim()) lines.shift();
            text = lines.join("\n");
          }
          if (!text.trim()) return false;
          await writeClipboard(text);
          term.clearSelection();
          return true;
        },
        insert: (text: string) => {
          const term = termRef.current;
          if (!term) return;
          term.paste(text);
          term.focus();
        },
        runCommand: (command: string) => {
          if (!sessionRef.current) return;
          void api.terminalWrite(sessionRef.current, `${command}\r`).catch(() => {});
          termRef.current?.focus();
        },
      }),
      [],
    );

    useEffect(() => {
      const host = hostRef.current;
      if (!host) return;
      let disposed = false;
      const sessionId = `term-${Date.now().toString(36)}-${Math.random()
        .toString(36)
        .slice(2, 9)}`;
      sessionRef.current = sessionId;

      const term = new Terminal({
        allowTransparency: false,
        cursorBlink: true,
        cursorStyle: "block",
        fontFamily: MONO_FONT,
        fontSize: 13,
        lineHeight: 1.32,
        scrollback: 10000,
        macOptionIsMeta: true,
        rightClickSelectsWord: true,
        theme: TERMINAL_THEME,
      });
      const fit = new FitAddon();
      term.loadAddon(fit);
      term.open(host);
      termRef.current = term;
      fitRef.current = fit;
      try {
        fit.fit();
      } catch {
        // The pane may still be hidden.
      }
      const decoder = new TextDecoder();
      let promptTail = "";

      const handleData = (payload: TerminalDataEvent) => {
        if (disposed || !payload || payload.sessionId !== sessionId) return;
        const bytes = decodeBase64(payload.data);
        term.write(bytes);
        promptTail = (
          promptTail +
          decoder.decode(bytes, { stream: true }).replace(ANSI, "").replace(/\r/g, "")
        ).slice(-4096);
        const match = PROMPT.exec(promptTail);
        if (match) {
          callbacks.current.onTitle(match[3], {
            user: match[1],
            host: match[2],
            cwd: match[3],
          });
        }
      };

      const handleExit = (payload: TerminalExitEvent) => {
        if (disposed || !payload || payload.sessionId !== sessionId) return;
        const detail = payload.error ? `: ${payload.error}` : "";
        term.write(`\r\n\x1b[38;5;245m[session ended${detail}]\x1b[0m\r\n`);
        setStatus("ended");
        callbacks.current.onStatus("ended", payload.error);
      };

      const offData = EventsOn("terminal:data", handleData);
      const offExit = EventsOn("terminal:exit", handleExit);
      const offSelection = term.onSelectionChange(() => {
        callbacks.current.onSelectionChange?.(term.hasSelection());
      });

      const input = term.onData((data) => {
        void api.terminalWrite(sessionId, data).catch(() => {});
      });

      term.attachCustomKeyEventHandler((event) => {
        if (event.type !== "keydown") return true;
        const key = event.key.toLowerCase();
        const isMac = /Mac|iPhone|iPad/.test(navigator.userAgent);
        const copyKey = isMac
          ? event.metaKey && !event.ctrlKey && key === "c"
          : event.ctrlKey && event.shiftKey && key === "c";
        const pasteKey = isMac
          ? event.metaKey && !event.ctrlKey && key === "v"
          : event.ctrlKey && event.shiftKey && key === "v";
        if (copyKey) {
          event.preventDefault();
          const text = term.getSelection();
          if (text) void writeClipboard(text);
          return false;
        }
        if (pasteKey) {
          event.preventDefault();
          void readClipboard().then((text) => {
            if (text && !disposed) term.paste(text);
          });
          return false;
        }
        return true;
      });

      const resize = new ResizeObserver(() => {
        if (disposed || !activeRef.current) return;
        if (host.clientWidth === 0 || host.clientHeight === 0) return;
        try {
          fit.fit();
        } catch {
          return;
        }
        if (term.cols > 0 && term.rows > 0) {
          void api.terminalResize(sessionId, term.cols, term.rows).catch(() => {});
        }
      });
      resize.observe(host);

      void api
        .openTerminal(sessionId, props.serverId, term.cols || 100, term.rows || 30)
        .then(() => {
          if (disposed) return;
          setStatus("ready");
          callbacks.current.onStatus("ready");
          term.focus();
        })
        .catch((err) => {
          if (disposed) return;
          const message = errorMessage(err);
          setStatus("error");
          setError(message);
          callbacks.current.onStatus("error", message);
        });

      return () => {
        disposed = true;
        resize.disconnect();
        offData();
        offExit();
        offSelection.dispose();
        input.dispose();
        void api.terminalClose(sessionId).catch(() => {});
        term.dispose();
        if (termRef.current === term) termRef.current = null;
        if (fitRef.current === fit) fitRef.current = null;
        if (sessionRef.current === sessionId) sessionRef.current = "";
      };
    }, [props.serverId]);

    useEffect(() => {
      activeRef.current = props.active;
      if (!props.active) return;
      const frame = requestAnimationFrame(() => {
        const host = hostRef.current;
        if (!host || host.clientWidth === 0 || host.clientHeight === 0) return;
        try {
          fitRef.current?.fit();
        } catch {
          // Ignore a fit before layout settles.
        }
        const term = termRef.current;
        if (!term) return;
        if (sessionRef.current && term.cols > 0 && term.rows > 0) {
          void api.terminalResize(sessionRef.current, term.cols, term.rows).catch(() => {});
        }
        term.focus();
      });
      return () => cancelAnimationFrame(frame);
    }, [props.active]);

    return (
      <div className={`terminal-pane ${props.active ? "active" : ""}`}>
        <div className="terminal-xterm" ref={hostRef} />
        {status === "error" && (
          <div className="terminal-overlay">
            <div className="terminal-overlay-title">Could not open terminal</div>
            <div className="terminal-overlay-message">{error || "Connection failed."}</div>
            <button className="btn secondary" type="button" onClick={props.onReconnect}>
              <Icon name="refresh" size={13} /> Reconnect
            </button>
          </div>
        )}
        {status === "ended" && (
          <button className="terminal-reconnect" type="button" onClick={props.onReconnect}>
            <Icon name="refresh" size={13} /> Session ended — reconnect
          </button>
        )}
      </div>
    );
  },
);

export default TerminalPane;

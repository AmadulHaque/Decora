import { useCallback, useEffect, useMemo, useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../../lib/api";
import { useCachedQuery } from "../../lib/cache";
import { toast } from "../../lib/toast";
import type { Pm2ActionInput, Pm2Process, Pm2Status } from "../../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";

const EMPTY_PROCESSES: Pm2Process[] = [];
const SAFE_NAME = /^[A-Za-z0-9_.@/:][A-Za-z0-9_.@/:_-]{0,79}$/;
const SAFE_SCRIPT = /^[A-Za-z0-9_.:@-]{1,80}$/;
const SAFE_ARG = /^[A-Za-z0-9_./:@%+=,-]+$/;
const SAFE_CWD = /^\/[A-Za-z0-9._/-]*$/;

type Pm2Runner = "node" | "bun" | "npm" | "bun-script";

const RUNNER_OPTIONS: { id: Pm2Runner; label: string; hint: string; icon: string }[] = [
  { id: "node", label: "Node.js", hint: "Run a JS entry file with Node", icon: "code" },
  { id: "bun", label: "Bun file", hint: "Run a JS/TS entry file with Bun", icon: "bolt" },
  { id: "npm", label: "npm script", hint: "Run a package.json script with npm", icon: "package" },
  { id: "bun-script", label: "Bun script", hint: "Run a package.json script with Bun", icon: "package" },
];

function stateTone(status: string): string {
  switch (status) {
    case "online":
      return "";
    case "launching":
    case "stopping":
      return "warn";
    case "errored":
      return "error";
    default:
      return "off";
  }
}

export default function ServerPm2(props: {
  serverId: string;
  reloadKey?: number;
  embedded?: boolean;
}) {
  const embedded = Boolean(props.embedded);
  const query = useCachedQuery<Pm2Status>(
    `server:${props.serverId}:pm2`,
    () => api.pm2Status(props.serverId),
    props.reloadKey ?? 0,
  );
  const status = query.data ?? null;
  const loading = query.loading;
  const [busy, setBusy] = useState("");
  const [filter, setFilter] = useState("");
  const [autoRefresh, setAutoRefresh] = useState(false);
  const [viewer, setViewer] = useState<{ title: string; text: string } | null>(null);
  const [startOpen, setStartOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Pm2Process | null>(null);
  const [uninstallOpen, setUninstallOpen] = useState(false);

  const processes = status?.processes ?? EMPTY_PROCESSES;
  const refresh = query.revalidate;

  useEffect(() => {
    if (!autoRefresh || !status?.installed) return;
    const timer = window.setInterval(() => {
      void refresh();
    }, 4000);
    return () => window.clearInterval(timer);
  }, [autoRefresh, status?.installed, refresh]);

  const visible = useMemo(() => {
    const needle = filter.trim().toLowerCase();
    if (!needle) return processes;
    return processes.filter((process) =>
      [
        process.name,
        process.status,
        process.script,
        process.cwd,
        process.args,
        process.interpreter,
        String(process.id),
        String(process.pid),
      ]
        .join(" ")
        .toLowerCase()
        .includes(needle),
    );
  }, [processes, filter]);

  const act = useCallback(
    async (key: string, input: Pm2ActionInput) => {
      setBusy(key);
      try {
        const result = await api.pm2Action(props.serverId, input);
        if (result.message) toast(result.message);
        await query.revalidate();
        return result;
      } catch (e) {
        toast(errorMessage(e), { tone: "error" });
        return null;
      } finally {
        setBusy("");
      }
    },
    [props.serverId, query.revalidate],
  );

  async function openLogs(process: Pm2Process) {
    const target = process.name || String(process.id);
    const key = `logs:${target}`;
    setBusy(key);
    try {
      const result = await api.pm2Action(props.serverId, { action: "logs", name: target });
      setViewer({
        title: `PM2 logs · ${target}`,
        text: result.output || "No log output yet.",
      });
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  const installChoices = (
    <div className="pm2-install-choices">
      <button
        type="button"
        className="btn primary"
        disabled={busy === "install:bun"}
        onClick={() => void act("install:bun", { action: "install", runner: "bun" })}
      >
        {busy === "install:bun" ? <Spinner size={13} /> : <Icon name="bolt" size={14} />} Install
        with Bun
      </button>
      <button
        type="button"
        className="btn secondary"
        disabled={busy === "install:node"}
        onClick={() => void act("install:node", { action: "install", runner: "node" })}
      >
        {busy === "install:node" ? <Spinner size={13} /> : <Icon name="package" size={14} />}{" "}
        Install with Node.js
      </button>
    </div>
  );

  if (loading && !status) {
    if (embedded) {
      return (
        <section className="ws-pm2-panel">
          <div className="ws-pm2-head">
            <div className="ws-pm2-heading">
              <span className="ws-pm2-icon">
                <Icon name="bolt" size={15} />
              </span>
              <div>
                <div className="ws-pm2-title">PM2</div>
                <div className="ws-pm2-sub">Node.js process manager</div>
              </div>
            </div>
          </div>
          <div className="ws-pm2-loading">
            <Spinner size={16} /> Reading PM2…
          </div>
        </section>
      );
    }
    return (
      <div className="svc-page">
        <div className="ws-loading">
          <Spinner size={18} /> Reading PM2…
        </div>
      </div>
    );
  }

  if (!status?.installed) {
    const empty = (
      <EmptyState
        mark={<Icon name="bolt" size={20} />}
        title="PM2 is not installed"
        hint="PM2 keeps Node.js and Bun apps running in the background with automatic restarts and logs. Choose Bun (no Node.js required) or Node.js (installs with npm)."
        action={installChoices}
      />
    );
    if (embedded) {
      return (
        <section className="ws-pm2-panel">
          <div className="ws-pm2-head">
            <div className="ws-pm2-heading">
              <span className="ws-pm2-icon">
                <Icon name="bolt" size={15} />
              </span>
              <div>
                <div className="ws-pm2-title">PM2</div>
                <div className="ws-pm2-sub">Node.js process manager</div>
              </div>
            </div>
          </div>
          {query.error && <div className="form-error ws-pm2-error">{query.error}</div>}
          <div className="ws-pm2-empty">{empty}</div>
        </section>
      );
    }
    return (
      <div className="svc-page">
        {query.error && <div className="form-error">{query.error}</div>}
        <div className="svc-card svc-empty-large">{empty}</div>
      </div>
    );
  }

  const onlineCount = processes.filter((process) => process.status === "online").length;
  const erroredCount = processes.filter((process) => process.status === "errored").length;
  const summary = `${onlineCount} online${
    erroredCount > 0 ? ` · ${erroredCount} errored` : ""
  } of ${processes.length}`;

  const saveButton = (
    <button
      type="button"
      className="btn secondary small"
      disabled={busy === "save"}
      onClick={() => void act("save", { action: "save" })}
    >
      {busy === "save" ? <Spinner size={13} /> : <Icon name="save" size={13} />} Save list
    </button>
  );

  const startButton = (
    <button type="button" className="btn primary small" onClick={() => setStartOpen(true)}>
      <Icon name="plus" size={13} /> Start process
    </button>
  );

  const runtimeLabel = status.runtime === "bun" ? "Bun" : "Node.js";
  const runningCount = processes.filter(
    (process) => process.status === "online" || process.status === "launching",
  ).length;
  const uninstallButton = (
    <button
      type="button"
      className="btn danger small"
      aria-label="Uninstall PM2"
      disabled={busy === "uninstall"}
      onClick={() => setUninstallOpen(true)}
    >
      {busy === "uninstall" ? <Spinner size={13} /> : <Icon name="trash" size={13} />} Uninstall
    </button>
  );
  const uninstallDialog = uninstallOpen && (
    <ConfirmDialog
      title="Uninstall PM2?"
      message={
        <div>
          <p>
            This stops and removes PM2 processes, kills the PM2 daemon, and uninstalls PM2 from
            this server. Your app files on disk are not deleted.
          </p>
          <div className="pm2-uninstall-summary">
            <div>
              <span>Installed with</span>
              <strong>{runtimeLabel}</strong>
            </div>
            <div>
              <span>Processes</span>
              <strong>
                {processes.length} ({onlineCount} running)
              </strong>
            </div>
            <div>
              <span>Removes</span>
              <strong>PM2 package, daemon, logs and saved list</strong>
            </div>
          </div>
        </div>
      }
      warning={
        processes.length > 0
          ? runningCount > 0
            ? `${runningCount} running PM2 process${
                runningCount === 1 ? "" : "es"
              } will be stopped and removed first.`
            : `${processes.length} PM2 process${
                processes.length === 1 ? "" : "es"
              } will be removed first. Unsaved definitions will be lost.`
          : undefined
      }
      confirmLabel="Uninstall PM2"
      danger
      onConfirm={async () => {
        await act("uninstall", { action: "uninstall" });
        setUninstallOpen(false);
      }}
      onClose={() => setUninstallOpen(false)}
    />
  );

  const filterInput = (
    <div className="filter-search proc-filter">
      <Icon name="search" size={13} />
      <input
        value={filter}
        placeholder="Filter by name, script or status"
        onChange={(event) => setFilter(event.target.value)}
      />
    </div>
  );

  const autoRefreshCheck = (
    <label className="svc-check">
      <input
        type="checkbox"
        checked={autoRefresh}
        onChange={(event) => setAutoRefresh(event.target.checked)}
      />
      Auto refresh
    </label>
  );

  const refreshButton = (
    <button
      type="button"
      className="icon-button"
      title="Refresh"
      disabled={loading}
      onClick={() => void query.revalidate()}
    >
      {loading ? <Spinner size={14} /> : <Icon name="refresh" size={15} />}
    </button>
  );

  const table = (
    <table className="data-table proc-table pm2-table">
      <thead>
        <tr>
          <th>Process</th>
          <th>Status</th>
          <th className="proc-num">CPU</th>
          <th className="proc-num">Memory</th>
          <th className="proc-num">Restarts</th>
          <th>Uptime</th>
          <th>Script</th>
          <th />
        </tr>
      </thead>
      <tbody>
        {visible.map((process) => {
          const target = process.name || String(process.id);
          const online = process.status === "online";
          const toggle = online ? "stop" : "start";
          const toggleKey = `${toggle}:${target}`;
          return (
            <tr key={`${process.name}:${process.id}`}>
              <td>
                <div className="pm2-name">{process.name || `process ${process.id}`}</div>
                <div className="pm2-meta">
                  #{process.id}
                  {process.mode ? ` · ${process.mode}` : ""}
                  {process.interpreter ? ` · ${process.interpreter}` : ""}
                  {process.pid ? ` · pid ${process.pid}` : ""}
                </div>
              </td>
              <td>
                <span className="proc-state">
                  <span className={`status-dot ${stateTone(process.status)}`} />
                  {process.status}
                </span>
              </td>
              <td className="proc-num">{online ? `${process.cpu.toFixed(1)}%` : "—"}</td>
              <td className="proc-num">{online ? process.memory : "—"}</td>
              <td className="proc-num">
                <span className={process.unstableRestarts > 0 ? "pm2-restarts warn" : ""}>
                  {process.restarts}
                </span>
              </td>
              <td className="proc-mono text-faint">{process.uptime}</td>
              <td className="pm2-script-cell">
                <div className="pm2-script" title={process.script}>
                  {process.script || "—"}
                </div>
                {(process.args || process.cwd) && (
                  <div className="pm2-script-meta" title={process.args || process.cwd}>
                    {process.args ? process.args : process.cwd}
                  </div>
                )}
              </td>
              <td>
                <div className="proc-actions">
                  <button
                    type="button"
                    className="icon-button small"
                    title="Restart process"
                    disabled={busy === `restart:${target}`}
                    onClick={() =>
                      void act(`restart:${target}`, { action: "restart", name: target })
                    }
                  >
                    {busy === `restart:${target}` ? (
                      <Spinner size={13} />
                    ) : (
                      <Icon name="refresh" size={14} />
                    )}
                  </button>
                  <button
                    type="button"
                    className="icon-button small"
                    title={online ? "Stop process" : "Start process"}
                    disabled={busy === toggleKey}
                    onClick={() => void act(toggleKey, { action: toggle, name: target })}
                  >
                    {busy === toggleKey ? (
                      <Spinner size={13} />
                    ) : (
                      <Icon name={online ? "power" : "play"} size={14} />
                    )}
                  </button>
                  <button
                    type="button"
                    className="icon-button small"
                    title="View logs"
                    disabled={busy === `logs:${target}`}
                    onClick={() => void openLogs(process)}
                  >
                    {busy === `logs:${target}` ? (
                      <Spinner size={13} />
                    ) : (
                      <Icon name="file" size={14} />
                    )}
                  </button>
                  <button
                    type="button"
                    className="icon-button small danger"
                    title="Delete process"
                    onClick={() => setDeleteTarget(process)}
                  >
                    <Icon name="trash" size={14} />
                  </button>
                </div>
              </td>
            </tr>
          );
        })}
        {visible.length === 0 && (
          <tr>
            <td colSpan={8} className="table-empty">
              No matching PM2 processes.
            </td>
          </tr>
        )}
      </tbody>
    </table>
  );

  const emptyState = (
    <EmptyState
      mark={<Icon name="bolt" size={20} />}
      title="No PM2 processes yet"
      hint="Start a Node.js script or command with PM2 to keep it running and restart it automatically."
      action={
        <button type="button" className="btn primary" onClick={() => setStartOpen(true)}>
          <Icon name="plus" size={13} /> Start a process
        </button>
      }
    />
  );

  const overlays = (
    <>
      {startOpen && (
        <StartProcessModal
          busy={busy === "start-new"}
          onClose={() => setStartOpen(false)}
          onSubmit={async (input) => {
            const result = await act("start-new", input);
            if (!result) return false;
            setStartOpen(false);
            return true;
          }}
        />
      )}

      {viewer && (
        <Modal
          title={viewer.title}
          onClose={() => setViewer(null)}
          wide
          footer={
            <button type="button" className="btn secondary" onClick={() => setViewer(null)}>
              Close
            </button>
          }
        >
          <pre className="code-block ws-log">{viewer.text}</pre>
        </Modal>
      )}

      {uninstallDialog}
      {deleteTarget && (
        <ConfirmDialog
          title={`Delete ${deleteTarget.name || `process ${deleteTarget.id}`}?`}
          message={
            <p>PM2 will stop and remove this process from its list. Files on disk are not touched.</p>
          }
          confirmLabel="Delete process"
          danger
          onConfirm={async () => {
            const target = deleteTarget.name || String(deleteTarget.id);
            await act(`delete:${target}`, { action: "delete", name: target });
            setDeleteTarget(null);
          }}
          onClose={() => setDeleteTarget(null)}
        />
      )}
    </>
  );

  if (embedded) {
    return (
      <section className="ws-pm2-panel">
        <div className="ws-pm2-head">
          <div className="ws-pm2-heading">
            <span className="ws-pm2-icon">
              <Icon name="bolt" size={15} />
            </span>
            <div>
              <div className="ws-pm2-title">
                PM2 <span className="ws-count">{processes.length}</span>
                {status.version && <span className="ws-chip">v{status.version}</span>}
                {status.runtime && <span className="ws-chip">via {runtimeLabel}</span>}
                {status.saved && (
                  <span className="ws-chip ok" title="Process list saved for startup">
                    saved
                  </span>
                )}
              </div>
              <div className="ws-pm2-sub">{summary} · Node.js process manager</div>
            </div>
          </div>
          <div className="ws-grow" />
          {loading && <Spinner size={14} />}
          {saveButton}
          {startButton}
          {uninstallButton}
        </div>
        <div className="ws-pm2-bar">
          {filterInput}
          <div className="ws-grow" />
          {autoRefreshCheck}
          {refreshButton}
        </div>
        {query.error && <div className="form-error ws-pm2-error">{query.error}</div>}
        {processes.length === 0 ? (
          <div className="ws-pm2-empty">{emptyState}</div>
        ) : (
          <div className="proc-table-wrap ws-pm2-table-wrap">{table}</div>
        )}
        {overlays}
      </section>
    );
  }

  return (
    <div className="svc-page">
      <div className="svc-subbar">
        <div className="svc-card-title">
          PM2 <span className="svc-tab-count">{processes.length}</span>
          {status.version && <span className="ws-chip">v{status.version}</span>}
          {status.runtime && <span className="ws-chip">via {runtimeLabel}</span>}
          {status.saved && (
            <span className="ws-chip ok" title="Process list saved for startup">
              saved
            </span>
          )}
        </div>
        <div className="ws-grow" />
        {loading && <Spinner size={14} />}
        {saveButton}
        {startButton}
        {uninstallButton}
      </div>

      <div className="svc-rowbar">
        {filterInput}
        <div className="ws-grow" />
        <span className="proc-summary">{summary}</span>
        {autoRefreshCheck}
        {refreshButton}
      </div>

      {query.error && <div className="form-error">{query.error}</div>}

      {processes.length === 0 ? (
        <div className="svc-card svc-empty-large">{emptyState}</div>
      ) : (
        <div className="svc-card proc-table-wrap">{table}</div>
      )}

      {overlays}
    </div>
  );
}

function StartProcessModal(props: {
  busy: boolean;
  onClose: () => void;
  onSubmit: (input: Pm2ActionInput) => Promise<boolean>;
}) {
  const [runner, setRunner] = useState<Pm2Runner>("node");
  const [name, setName] = useState("");
  const [script, setScript] = useState("");
  const [args, setArgs] = useState("");
  const [cwd, setCwd] = useState("");
  const [error, setError] = useState("");

  const packageScript = runner === "npm" || runner === "bun-script";
  const scriptPlaceholder = packageScript
    ? "start"
    : runner === "bun"
      ? "/var/www/app/index.ts"
      : "/var/www/app/server.js";
  const scriptHint = packageScript
    ? "Script name from package.json, for example start, dev or serve."
    : runner === "bun"
      ? "JS or TS entry file. Bun runs TypeScript directly."
      : "Path to the JavaScript entry file.";

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError("");
    const trimmedName = name.trim();
    const trimmedScript = script.trim();
    const trimmedCwd = cwd.trim();
    if (!trimmedScript) {
      setError(
        packageScript
          ? "Enter the package.json script name."
          : "Enter the script file to start.",
      );
      return;
    }
    if (packageScript) {
      if (!SAFE_SCRIPT.test(trimmedScript)) {
        setError("Enter a valid script name, for example start or dev.");
        return;
      }
    } else if (trimmedScript.startsWith("-") || /[\r\n]/.test(trimmedScript)) {
      setError("Enter a valid script path.");
      return;
    }
    if (trimmedName && !SAFE_NAME.test(trimmedName)) {
      setError("Name may only use letters, numbers, dots, dashes, underscores, @ and /.");
      return;
    }
    if (packageScript && !trimmedCwd) {
      setError("Enter the folder that contains package.json.");
      return;
    }
    if (trimmedCwd && (!SAFE_CWD.test(trimmedCwd) || trimmedCwd.includes(".."))) {
      setError("Working directory must be an absolute path without ..");
      return;
    }
    for (const token of args.trim().split(/\s+/).filter(Boolean)) {
      if (!SAFE_ARG.test(token)) {
        setError("Arguments are space-separated; quotes and shell operators are not supported.");
        return;
      }
    }
    await props.onSubmit({
      action: "start-new",
      runner,
      name: trimmedName,
      script: trimmedScript,
      args: args.trim(),
      cwd: trimmedCwd,
    });
  }

  return (
    <Modal
      title="Start PM2 process"
      wide
      onClose={props.onClose}
      footer={
        <>
          <button
            type="button"
            className="btn secondary"
            onClick={props.onClose}
            disabled={props.busy}
          >
            Cancel
          </button>
          <button
            type="submit"
            form="pm2-start-form"
            className="btn primary"
            disabled={
              props.busy ||
              !script.trim() ||
              (packageScript && !cwd.trim())
            }
          >
            {props.busy && <Spinner size={13} />} Start process
          </button>
        </>
      }
    >
      <form id="pm2-start-form" className="form-grid" onSubmit={(event) => void submit(event)}>
        <div className="field">
          <span>How to run it</span>
          <div className="ws-kind-grid ws-runner-grid">
            {RUNNER_OPTIONS.map((option) => (
              <button
                key={option.id}
                type="button"
                className={`ws-kind-option ${runner === option.id ? "active" : ""}`}
                onClick={() => setRunner(option.id)}
              >
                <Icon name={option.icon} size={16} />
                <strong>{option.label}</strong>
                <span>{option.hint}</span>
              </button>
            ))}
          </div>
        </div>
        <label className="field">
          <span>{packageScript ? "Package script" : "Script file"}</span>
          <input
            autoFocus
            className="text-input mono"
            value={script}
            placeholder={scriptPlaceholder}
            spellCheck={false}
            onChange={(event) => setScript(event.target.value)}
          />
          <small className="form-note">{scriptHint}</small>
        </label>
        <div className="form-row">
          <label className="field">
            <span>Process name (optional)</span>
            <input
              className="text-input"
              value={name}
              placeholder="my-api"
              spellCheck={false}
              onChange={(event) => setName(event.target.value)}
            />
          </label>
          <label className="field">
            <span>{packageScript ? "Project folder" : "Working directory (optional)"}</span>
            <input
              className="text-input mono"
              value={cwd}
              placeholder="/var/www/app"
              spellCheck={false}
              onChange={(event) => setCwd(event.target.value)}
            />
          </label>
        </div>
        <label className="field">
          <span>Arguments (optional)</span>
          <input
            className="text-input mono"
            value={args}
            placeholder="--port 3000"
            spellCheck={false}
            onChange={(event) => setArgs(event.target.value)}
          />
          <small className="form-note">
            {packageScript
              ? "Space-separated arguments forwarded to the script after --. Quotes and shell operators are not supported."
              : "Space-separated arguments passed to the script. Quotes and shell operators are not supported."}
          </small>
        </label>
        {(runner === "bun" || runner === "bun-script") && (
          <div className="form-note">
            Bun must be installed on the server, for example in <span className="mono">~/.bun/bin/bun</span>.
          </div>
        )}
        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}

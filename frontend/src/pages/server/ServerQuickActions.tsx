import { useState } from "react";
import { api, errorMessage } from "../../lib/api";
import type { ServerRecord } from "../../lib/types";
import { Icon, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";

interface Action {
  label: string;
  hint: string;
  icon: string;
  command: string;
  confirm?: boolean;
}

const ACTIONS: Action[] = [
  { label: "Disk usage", hint: "df -h", icon: "disk", command: "df -h" },
  { label: "Memory", hint: "free -h", icon: "cpu", command: "free -h 2>/dev/null || vm_stat" },
  { label: "Uptime", hint: "uptime", icon: "clock", command: "uptime" },
  {
    label: "Failed services",
    hint: "systemctl --failed",
    icon: "warning",
    command: "systemctl --failed --no-pager",
  },
  {
    label: "SSH auth log",
    hint: "last 40 lines",
    icon: "key",
    command:
      "journalctl -u ssh --no-pager -n 40 2>/dev/null || journalctl -u sshd --no-pager -n 40 2>/dev/null || tail -n 40 /var/log/auth.log 2>/dev/null",
  },
  {
    label: "Restart nginx",
    hint: "nginx -t && restart",
    icon: "refresh",
    command: "nginx -t && systemctl restart nginx",
    confirm: true,
  },
  {
    label: "Listening ports",
    hint: "ss -tulpn",
    icon: "network",
    command: "ss -tulpn 2>/dev/null || netstat -tulpn 2>/dev/null",
  },
];

interface LogEntry {
  id: string;
  label: string;
  command: string;
  output: string;
  exitCode: number;
}

export default function ServerQuickActions(props: { server?: ServerRecord }) {
  const [running, setRunning] = useState<string | null>(null);
  const [log, setLog] = useState<LogEntry[]>([]);
  const [error, setError] = useState("");
  const [pendingAction, setPendingAction] = useState<Action | null>(null);

  async function execute(action: Action) {
    setRunning(action.label);
    setError("");
    try {
      const result = props.server
        ? await api.serverExec(props.server.id, action.command)
        : await api.localExec("quick-actions", action.command);
      setLog((prev) =>
        [
          {
            id: `${Date.now()}-${Math.random().toString(36).slice(2)}`,
            label: action.label,
            command: action.command,
            output: result.output,
            exitCode: result.exitCode,
          },
          ...prev,
        ].slice(0, 6),
      );
    } catch (e) {
      setError(errorMessage(e));
      throw e;
    } finally {
      setRunning(null);
    }
  }

  function run(action: Action) {
    if (action.confirm) {
      setPendingAction(action);
      return;
    }
    execute(action).catch(() => undefined);
  }

  return (
    <>
      <p className="text-faint text-small" style={{ marginBottom: 12 }}>
        These run real commands {props.server ? "over SSH on this server" : "on this computer"}.
        Restart actions ask for confirmation first.
      </p>
      {error && <div className="form-error">{error}</div>}
      <div className="action-grid">
        {ACTIONS.map((action) => (
          <button
            key={action.label}
            className="action-card"
            onClick={() => run(action)}
            disabled={running !== null}
          >
            {running === action.label ? (
              <Spinner size={14} />
            ) : (
              <Icon name={action.icon} size={15} />
            )}
            <span>
              <span className="row-title">{action.label}</span>
              <span className="row-meta mono">{action.hint}</span>
            </span>
          </button>
        ))}
      </div>

      {log.length > 0 && (
        <div className="section-gap">
          <div className="panel-title">Results</div>
          {log.map((entry) => (
            <div className="card" key={entry.id} style={{ marginBottom: 10 }}>
              <div className="card-head">
                <div className="mono text-small">
                  $ {entry.command}
                  {entry.exitCode !== 0 && (
                    <span className="amount-negative"> · exit {entry.exitCode}</span>
                  )}
                </div>
                <span className="badge">{entry.label}</span>
              </div>
              <pre className="code-block">{entry.output.trim() || "No output."}</pre>
            </div>
          ))}
        </div>
      )}

      {pendingAction && (
        <ConfirmDialog
          title="Run this command?"
          message={
            <>
              <p>
                Run <span className="mono">{pendingAction.command}</span>?
              </p>
              <p className="text-muted text-small">
                This runs a real command on {props.server ? "the server" : "this computer"}.
              </p>
            </>
          }
          confirmLabel="Run command"
          danger
          onConfirm={() => execute(pendingAction)}
          onClose={() => setPendingAction(null)}
        />
      )}
    </>
  );
}

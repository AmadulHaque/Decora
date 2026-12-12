import { useState } from "react";
import { api, errorMessage } from "../../lib/api";
import type { ServerRecord } from "../../lib/types";
import { Icon, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";

interface Action {
  label: string;
  hint: string;
  icon: string;
  group: string;
  command: string;
  confirm?: boolean;
  danger?: boolean;
}

const GROUPS = ["Updates & restarts", "Security", "Performance", "Disk space", "General"];

const ACTIONS: Action[] = [
  {
    label: "Check updates",
    hint: "Pending package updates",
    icon: "refresh",
    group: "Updates & restarts",
    command:
      "apt list --upgradable 2>/dev/null || dnf check-update 2>/dev/null || yum check-update 2>/dev/null || apk version -l '<' 2>/dev/null || echo 'Package manager not detected'",
  },
  {
    label: "Failed services",
    hint: "systemctl --failed",
    icon: "warning",
    group: "Updates & restarts",
    command: "systemctl --failed --no-pager",
  },
  {
    label: "Kernel and uptime",
    hint: "uname -r; uptime",
    icon: "activity",
    group: "Updates & restarts",
    command: "uname -r; uptime",
  },
  {
    label: "Restart nginx",
    hint: "nginx -t && restart",
    icon: "refresh",
    group: "Updates & restarts",
    command: "nginx -t && systemctl restart nginx",
    confirm: true,
    danger: true,
  },
  {
    label: "Firewall status",
    hint: "ufw / firewalld / nft",
    icon: "shield",
    group: "Security",
    command:
      "ufw status verbose 2>/dev/null || firewall-cmd --state 2>/dev/null || nft list ruleset 2>/dev/null | head -120 || iptables -S 2>/dev/null | head -120",
  },
  {
    label: "SSH auth log",
    hint: "Recent login attempts",
    icon: "key",
    group: "Security",
    command:
      "journalctl -u ssh --no-pager -n 40 2>/dev/null || journalctl -u sshd --no-pager -n 40 2>/dev/null || tail -n 40 /var/log/auth.log 2>/dev/null",
  },
  {
    label: "Fail2ban",
    hint: "Jail and ban status",
    icon: "lock",
    group: "Security",
    command: "fail2ban-client status 2>/dev/null || echo 'fail2ban is not installed'",
  },
  {
    label: "Listening ports",
    hint: "ss -tulpn",
    icon: "network",
    group: "Security",
    command: "ss -tulpn 2>/dev/null || netstat -tulpn 2>/dev/null",
  },
  {
    label: "Ping Cloudflare",
    hint: "3 packets to 1.1.1.1",
    icon: "globe",
    group: "Security",
    command: "ping -c 3 -W 2 1.1.1.1 2>/dev/null || ping -c 3 1.1.1.1",
  },
  {
    label: "ClamAV status",
    hint: "Installation and version",
    icon: "shield",
    group: "Security",
    command: "command -v clamscan >/dev/null 2>&1 && clamscan --version || echo 'ClamAV is not installed'",
  },
  {
    label: "Swap",
    hint: "Devices and usage",
    icon: "cpu",
    group: "Performance",
    command: "swapon --show 2>/dev/null; free -h 2>/dev/null",
  },
  {
    label: "OOM guard",
    hint: "Overcommit and recent kills",
    icon: "activity",
    group: "Performance",
    command: "sysctl vm.overcommit_memory 2>/dev/null; dmesg 2>/dev/null | grep -i 'killed process' | tail -20",
  },
  {
    label: "TCP BBR",
    hint: "Congestion control",
    icon: "network",
    group: "Performance",
    command: "sysctl net.ipv4.tcp_congestion_control net.core.default_qdisc 2>/dev/null",
  },
  {
    label: "Open files",
    hint: "Limits and global file count",
    icon: "file",
    group: "Performance",
    command: "ulimit -n; cat /proc/sys/fs/file-nr 2>/dev/null",
  },
  {
    label: "File watch",
    hint: "inotify limits",
    icon: "eye",
    group: "Performance",
    command: "sysctl fs.inotify.max_user_watches fs.inotify.max_user_instances 2>/dev/null",
  },
  {
    label: "Disk usage",
    hint: "df -h",
    icon: "disk",
    group: "Disk space",
    command: "df -h",
  },
  {
    label: "Largest directories",
    hint: "Top-level usage on /",
    icon: "folder",
    group: "Disk space",
    command: "du -xhd1 / 2>/dev/null | sort -h | tail -12",
  },
  {
    label: "Journal size",
    hint: "journalctl --disk-usage",
    icon: "file",
    group: "Disk space",
    command: "journalctl --disk-usage 2>/dev/null || echo 'journalctl not available'",
  },
  {
    label: "Inode usage",
    hint: "df -i",
    icon: "layers",
    group: "Disk space",
    command: "df -i -h 2>/dev/null",
  },
  {
    label: "System info",
    hint: "hostnamectl / uname",
    icon: "info",
    group: "General",
    command: "hostnamectl 2>/dev/null || uname -a",
  },
  {
    label: "Hostname",
    hint: "Static hostname",
    icon: "server",
    group: "General",
    command: "hostname; hostnamectl --static 2>/dev/null",
  },
  {
    label: "Time zone",
    hint: "timedatectl / date",
    icon: "clock",
    group: "General",
    command: "timedatectl 2>/dev/null || date",
  },
  {
    label: "Login message",
    hint: "/etc/motd",
    icon: "file",
    group: "General",
    command: "cat /etc/motd 2>/dev/null | head -40",
  },
  {
    label: "Memory",
    hint: "free -h",
    icon: "cpu",
    group: "General",
    command: "free -h 2>/dev/null || vm_stat",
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
  const [pending, setPending] = useState<Action | null>(null);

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
      setPending(action);
      return;
    }
    void execute(action).catch(() => undefined);
  }

  return (
    <>
      <p className="text-faint text-small" style={{ marginBottom: 12 }}>
        These run real commands {props.server ? "over SSH on this server" : "on this computer"}.
        Diagnostic actions are read-only; restart actions ask for confirmation first.
      </p>
      {error && <div className="form-error">{error}</div>}
      {GROUPS.map((group) => {
        const actions = ACTIONS.filter((action) => action.group === group);
        if (actions.length === 0) return null;
        return (
          <section className="quick-group" key={group}>
            <div className="quick-group-title">{group}</div>
            <div className="action-grid">
              {actions.map((action) => (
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
          </section>
        );
      })}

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

      {pending && (
        <ConfirmDialog
          title="Run quick action?"
          message={
            <>
              <p>{pending.label}</p>
              <pre className="code-block">{pending.command}</pre>
            </>
          }
          warning={
            pending.danger
              ? "This changes the running server. Make sure you are not working on production without a backup."
              : undefined
          }
          confirmLabel="Run action"
          danger={pending.danger}
          onConfirm={() => execute(pending)}
          onClose={() => setPending(null)}
        />
      )}
    </>
  );
}

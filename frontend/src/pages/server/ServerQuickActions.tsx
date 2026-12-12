import { useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import { toast } from "../../lib/toast";
import type {
  QuickActionResult,
  QuickActionsStatus,
  ServerRecord,
} from "../../lib/types";
import { Icon } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";
import { QuickActionDialog } from "./QuickActionDialogs";
import type { QuickDialogKind, QuickRun } from "./QuickActionDialogs";

interface ToggleSpec {
  action: string;
  title: string;
  message: (nextEnabled: boolean) => string;
  warning?: string;
  dangerWhenDisabling?: boolean;
}

interface RowSpec {
  id: string;
  label: string;
  icon: string;
  button?: string;
  dialog?: QuickDialogKind;
  toggle?: ToggleSpec;
}

interface GroupSpec {
  title: string;
  rows: RowSpec[];
}

const GROUPS: GroupSpec[] = [
  {
    title: "Updates & restarts",
    rows: [
      { id: "updates", label: "Package updates", icon: "package", button: "Review", dialog: "updates" },
      {
        id: "auto_updates",
        label: "Automatic updates",
        icon: "shield",
        toggle: {
          action: "auto_updates",
          title: "Automatic updates",
          message: (nextEnabled) =>
            nextEnabled
              ? "Security updates will install daily in the background."
              : "Security updates will have to be installed manually.",
        },
      },
      { id: "services", label: "Service restarts", icon: "refresh", button: "Restart…", dialog: "services" },
      { id: "power", label: "Power", icon: "power", button: "Reboot…", dialog: "power" },
    ],
  },
  {
    title: "Security",
    rows: [
      {
        id: "firewall",
        label: "Firewall",
        icon: "shield",
        toggle: {
          action: "firewall",
          title: "Firewall",
          message: (nextEnabled) =>
            nextEnabled
              ? "Turn the firewall back on? Only allowed ports will be reachable."
              : "Turn the firewall off? Every port will be reachable from the network.",
          warning: "Turning the firewall off exposes every listening service to the internet.",
          dangerWhenDisabling: true,
        },
      },
      { id: "ssh_login", label: "SSH login", icon: "key", button: "Change", dialog: "ssh_login" },
      { id: "ssh_port", label: "SSH port", icon: "network", button: "Change", dialog: "ssh_port" },
      { id: "fail2ban", label: "Fail2ban", icon: "lock", button: "Manage", dialog: "fail2ban" },
      { id: "malware", label: "Malware scan", icon: "activity", button: "Scan now", dialog: "malware" },
      {
        id: "ping",
        label: "Ping replies",
        icon: "globe",
        toggle: {
          action: "ping",
          title: "Ping replies",
          message: (nextEnabled) =>
            nextEnabled
              ? "The server will answer ICMP echo requests again."
              : "The server will ignore ICMP echo requests and look offline to ping and network scans.",
        },
      },
    ],
  },
  {
    title: "Performance",
    rows: [
      { id: "swap", label: "Swap", icon: "cpu", button: "Configure", dialog: "swap" },
      {
        id: "oom",
        label: "Out-of-memory guard",
        icon: "activity",
        toggle: {
          action: "oom",
          title: "Out-of-memory guard",
          message: (nextEnabled) =>
            nextEnabled
              ? "systemd-oomd will kill the worst memory cgroup before the server freezes."
              : "Without the guard the server can freeze when memory runs out.",
        },
      },
      {
        id: "network",
        label: "Network speed",
        icon: "network",
        toggle: {
          action: "network",
          title: "Network speed",
          message: (nextEnabled) =>
            nextEnabled
              ? "Enable BBR and the fq queue discipline for faster long-distance transfers?"
              : "Restore the standard cubic congestion control?",
        },
      },
      { id: "open_files", label: "Open files limit", icon: "file", button: "Change", dialog: "open_files" },
      { id: "file_watch", label: "File watch limit", icon: "eye", button: "Change", dialog: "file_watch" },
    ],
  },
  {
    title: "Disk space",
    rows: [
      { id: "cleanup", label: "Disk cleanup", icon: "trash", button: "Scan…", dialog: "cleanup" },
      { id: "log_size", label: "Log size limit", icon: "file", button: "Change", dialog: "log_size" },
    ],
  },
  {
    title: "General",
    rows: [
      { id: "hostname", label: "Hostname", icon: "server", button: "Change", dialog: "hostname" },
      { id: "timezone", label: "Time zone", icon: "clock", button: "Change", dialog: "timezone" },
      {
        id: "ntp",
        label: "Clock sync",
        icon: "refresh",
        toggle: {
          action: "ntp",
          title: "Clock sync",
          message: (nextEnabled) =>
            nextEnabled
              ? "Enable automatic NTP synchronization?"
              : "Disable automatic NTP synchronization?",
        },
      },
    ],
  },
];

export default function ServerQuickActions(props: { server?: ServerRecord }) {
  const [status, setStatus] = useState<QuickActionsStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [dialog, setDialog] = useState<QuickDialogKind | null>(null);
  const [confirm, setConfirm] = useState<RowSpec | null>(null);
  const serverId = props.server?.id ?? "";

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setStatus(await api.quickActionsStatus(serverId));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [serverId]);

  useEffect(() => {
    void load();
  }, [load]);

  const run: QuickRun = useCallback(
    async (action: string, params: Record<string, string> = {}): Promise<QuickActionResult> => {
      const result = await api.quickAction(serverId, action, params);
      toast(result.message || "Done");
      await load();
      return result;
    },
    [serverId, load],
  );

  const confirmState = confirm ? status?.actions[confirm.id] : undefined;
  const confirmNext = !confirmState?.enabled;

  return (
    <>
      {error && (
        <div className="form-error" style={{ marginBottom: 12 }}>
          {error}
        </div>
      )}

      <div className="qa-groups">
        {GROUPS.map((group) => (
          <section className="qa-group" key={group.title}>
            <div className="qa-group-head">{group.title}</div>
            <div className="qa-group-body">
              {group.rows.map((row) => {
                const state = status?.actions[row.id];
                const value = state?.value ?? (loading ? "Checking…" : "Unavailable");
                const button = row.button ?? (state?.enabled ? "Turn off" : "Turn on");
                return (
                  <div className="qa-row" key={row.id}>
                    <span className="qa-icon">
                      <Icon name={row.icon} size={16} />
                    </span>
                    <div className="qa-label">{row.label}</div>
                    <div className="qa-readout">
                      <span className="qa-value">{value}</span>
                      <span className="qa-detail">{state?.detail ?? ""}</span>
                    </div>
                    <button
                      type="button"
                      className="btn secondary small qa-button"
                      disabled={loading || !state?.available}
                      onClick={() => {
                        if (row.toggle) setConfirm(row);
                        else if (row.dialog) setDialog(row.dialog);
                      }}
                    >
                      {button}
                    </button>
                  </div>
                );
              })}
            </div>
          </section>
        ))}
      </div>

      {dialog && status && (
        <QuickActionDialog
          kind={dialog}
          status={status}
          run={run}
          onClose={() => setDialog(null)}
        />
      )}

      {confirm?.toggle && (
        <ConfirmDialog
          title={confirm.toggle.title}
          message={
            <p>{confirm.toggle.message(confirmNext)}</p>
          }
          warning={confirmNext ? undefined : confirm.toggle.warning}
          confirmLabel={confirmNext ? "Turn on" : "Turn off"}
          danger={Boolean(confirm.toggle.dangerWhenDisabling && !confirmNext)}
          onConfirm={async () => {
            await run(confirm.toggle!.action, { enabled: confirmNext ? "1" : "0" });
          }}
          onClose={() => setConfirm(null)}
        />
      )}
    </>
  );
}

import { useCallback, useState } from "react";
import { api } from "../../lib/api";
import { toast } from "../../lib/toast";
import { useCachedQuery } from "../../lib/cache";
import type {
  QuickActionResult,
  QuickActionsStatus,
  ServerRecord,
} from "../../lib/types";
import { Icon } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";
import { QuickActionDialog } from "./QuickActionDialogs";
import type { QuickDialogKind, QuickRun } from "./QuickActionDialogs";
import StorageDetailDialog from "../../components/StorageDetailDialog";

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
  storage?: boolean;
  description?: string;
}

interface GroupSpec {
  title: string;
  description: string;
  icon: string;
  tone: string;
  rows: RowSpec[];
}

const GROUPS: GroupSpec[] = [
  {
    title: "Updates & restarts",
    description: "Package updates, service restarts and power controls.",
    icon: "package",
    tone: "updates",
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
    description: "Firewall, SSH access, intrusion protection and malware scanning.",
    icon: "shield",
    tone: "security",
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
    description: "Memory, network tuning and open-file limits.",
    icon: "activity",
    tone: "performance",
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
    description: "Clean caches and control how large logs can grow.",
    icon: "disk",
    tone: "disk",
    rows: [
      {
        id: "storage_map",
        label: "Storage detail",
        icon: "disk",
        button: "Open",
        storage: true,
        description: "Folder-wise root map with sizes, reasons and guarded delete",
      },
      { id: "cleanup", label: "Disk cleanup", icon: "trash", button: "Scan…", dialog: "cleanup" },
      { id: "log_size", label: "Log size limit", icon: "file", button: "Change", dialog: "log_size" },
    ],
  },
  {
    title: "General",
    description: "Hostname, time zone and automatic clock sync.",
    icon: "gear",
    tone: "general",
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
  const [dialog, setDialog] = useState<QuickDialogKind | null>(null);
  const [confirm, setConfirm] = useState<RowSpec | null>(null);
  const [storageOpen, setStorageOpen] = useState(false);
  const serverId = props.server?.id ?? "";
  const query = useCachedQuery<QuickActionsStatus>(
    `server:${serverId || "local"}:quick-actions`,
    () => api.quickActionsStatus(serverId),
  );
  const status = query.data ?? null;
  const loading = query.loading;
  const error = query.error;
  const load = query.revalidate;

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
  const allRows = GROUPS.flatMap((group) => group.rows);
  const actionStates = allRows
    .map((row) => status?.actions[row.id])
    .filter((state): state is NonNullable<typeof state> => Boolean(state));
  const availableCount = actionStates.filter((state) => state.available).length;
  const attentionCount = actionStates.filter(
    (state) => state.tone === "warn" || state.tone === "danger",
  ).length;

  return (
    <>
      {error && (
        <div className="form-error" style={{ marginBottom: 12 }}>
          {error}
        </div>
      )}

      <section className="qa-hero">
        <div className="qa-hero-main">
          <span className="qa-hero-mark" aria-hidden="true">
            <Icon name="bolt" size={21} />
          </span>
          <div className="qa-hero-text">
            <div className="qa-hero-title-row">
              <h2>Quick actions</h2>
              <span className="ws-chip accent">{GROUPS.length} groups</span>
              {props.server && <span className="ws-chip">{props.server.name}</span>}
            </div>
          </div>
        </div>
        <div className="qa-hero-stats">
          <div className="qa-stat">
            <span>Actions</span>
            <strong>{allRows.length}</strong>
          </div>
          <div className="qa-stat">
            <span>Available</span>
            <strong>{loading && !status ? "—" : availableCount}</strong>
          </div>
          <div className={`qa-stat ${attentionCount > 0 ? "warn" : ""}`}>
            <span>Attention</span>
            <strong>{loading && !status ? "—" : attentionCount}</strong>
          </div>
        </div>
      </section>

      <div className="qa-groups">
        {GROUPS.map((group) => (
          <section className={`qa-group qa-tone-${group.tone}`} key={group.title}>
            <div className="qa-group-head">
              <span className={`qa-group-icon qa-tone-${group.tone}`}>
                <Icon name={group.icon} size={15} />
              </span>
              <div className="qa-group-heading">
                <h3>{group.title}</h3>
              </div>
              <span className="qa-group-count">{group.rows.length}</span>
            </div>
            <div className="qa-group-body">
              {group.rows.map((row) => {
                const state = status?.actions[row.id];
                const value = row.storage ? "Root map" : state?.value ?? (loading ? "Checking…" : "Unavailable");
                const tone =
                  state?.tone === "warn" || state?.tone === "danger" || state?.tone === "ok"
                    ? state.tone
                    : "";
                const button = row.button ?? (state?.enabled ? "Turn off" : "Turn on");
                return (
                  <div className="qa-row" key={row.id}>
                    <span className={`qa-icon qa-tone-${group.tone}`}>
                      <Icon name={row.icon} size={15} />
                    </span>
                    <div className="qa-main">
                      <div className="qa-label">{row.label}</div>
                      <div className="qa-detail">{state?.detail || row.description || "—"}</div>
                    </div>
                    <div className="qa-readout">
                      <span className={`qa-value ${tone}`}>{value}</span>
                    </div>
                    <button
                      type="button"
                      className="btn secondary small qa-button"
                      disabled={row.storage ? loading : loading || !state?.available}
                      onClick={() => {
                        if (row.storage) setStorageOpen(true);
                        else if (row.toggle) setConfirm(row);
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

      {storageOpen && (
        <StorageDetailDialog
          serverId={props.server?.id}
          mount="/"
          onClose={() => setStorageOpen(false)}
          onChanged={() => void load()}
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

import { useState } from "react";
import { ClipboardSetText } from "../../../wailsjs/runtime/runtime";
import { api } from "../../lib/api";
import { useCachedQuery } from "../../lib/cache";
import { toast } from "../../lib/toast";
import type {
  ProcessesStatus,
  ServerOverview,
  WebServerStatus,
} from "../../lib/types";
import { Icon, Spinner } from "../../components/ui";
import HealthDetailDialog from "../../components/HealthDetailDialog";
import type { HealthKind } from "../../components/HealthDetailDialog";
import StorageDetailDialog from "../../components/StorageDetailDialog";

type Tone = "ok" | "warn" | "danger";

function clampPercent(value: number): number {
  if (!Number.isFinite(value)) return 0;
  return Math.max(0, Math.min(100, value));
}

function parsePercent(value: string): number {
  const parsed = Number.parseFloat(String(value).replace("%", ""));
  return Number.isFinite(parsed) ? clampPercent(parsed) : 0;
}

function parseLoad(load: string): number[] {
  return load
    .split(/[\s,]+/)
    .map((part) => Number.parseFloat(part))
    .filter((value) => Number.isFinite(value))
    .slice(0, 3);
}

function toneFor(value: number): Tone {
  if (value >= 90) return "danger";
  if (value >= 75) return "warn";
  return "ok";
}

function Gauge(props: { value: number; tone: Tone; label: string; display: string }) {
  const value = clampPercent(props.value);
  const radius = 26;
  const circumference = 2 * Math.PI * radius;
  const offset = circumference * (1 - value / 100);
  return (
    <div className={`srv-gauge ${props.tone}`} role="img" aria-label={`${props.label} ${value.toFixed(0)}%`}>
      <svg viewBox="0 0 64 64" aria-hidden="true">
        <circle className="srv-gauge-track" cx="32" cy="32" r={radius} />
        <circle
          className="srv-gauge-fill"
          cx="32"
          cy="32"
          r={radius}
          strokeDasharray={circumference.toFixed(2)}
          strokeDashoffset={offset.toFixed(2)}
        />
      </svg>
      <div className="srv-gauge-center">
        <strong>{props.display}</strong>
        <span>{props.label}</span>
      </div>
    </div>
  );
}

function Fact(props: { label: string; value: string; title?: string; mono?: boolean }) {
  return (
    <div className="srv-fact">
      <span className="srv-fact-label">{props.label}</span>
      <span className={`srv-fact-value ${props.mono ? "mono" : ""}`} title={props.title ?? props.value}>
        {props.value || "—"}
      </span>
    </div>
  );
}

async function copyText(text: string, label: string) {
  try {
    const copied = await ClipboardSetText(text);
    if (copied !== false) {
      toast(`${label} copied`);
      return;
    }
  } catch {
    // fall through to the browser clipboard
  }
  try {
    await navigator.clipboard.writeText(text);
    toast(`${label} copied`);
  } catch {
    toast(`Could not copy the ${label.toLowerCase()}`, { tone: "error" });
  }
}

export default function ServerOverviewPanel(props: {
  serverId?: string;
  onOpenSection?: (section: string) => void;
}) {
  const [refreshTick, setRefreshTick] = useState(0);
  const [storageMount, setStorageMount] = useState<string | null>(null);
  const [healthKind, setHealthKind] = useState<HealthKind | null>(null);
  const query = useCachedQuery<ServerOverview>(
    `server:${props.serverId ?? "local"}:overview`,
    () => (props.serverId ? api.serverOverview(props.serverId) : api.localOverview()),
    refreshTick,
  );
  const webQuery = useCachedQuery<WebServerStatus>(
    `server:${props.serverId ?? "local"}:overview:web`,
    () => {
      if (!props.serverId) throw new Error("Web server summary needs a saved server");
      return api.webServerStatus(props.serverId);
    },
    refreshTick,
    Boolean(props.serverId),
  );
  const procQuery = useCachedQuery<ProcessesStatus>(
    `server:${props.serverId ?? "local"}:overview:processes`,
    () => {
      if (!props.serverId) throw new Error("Process list needs a saved server");
      return api.processesStatus(props.serverId);
    },
    refreshTick,
    Boolean(props.serverId),
  );
  const overview = query.data ?? null;
  const load = () => setRefreshTick((value) => value + 1);

  if (query.error && !overview) {
    return (
      <div className="srv-empty">
        <span className="srv-empty-icon">
          <Icon name="warning" size={20} />
        </span>
        <div className="form-error">{query.error}</div>
        <button className="btn secondary" onClick={load}>
          <Icon name="refresh" size={14} /> Retry
        </button>
      </div>
    );
  }

  if (!overview) {
    return (
      <div className="srv-empty">
        <Spinner size={18} />
        <span>Connecting and reading system status…</span>
      </div>
    );
  }

  const cpuValue = clampPercent(overview.cpuPercent);
  const memoryValue = clampPercent(overview.memoryPercent);
  const swapValue = clampPercent(overview.swapPercent);
  const cores = Number.parseInt(overview.cores, 10) || 0;
  const loadValues = parseLoad(overview.load);
  const maxLoadPercent =
    cores > 0 && loadValues.length > 0
      ? clampPercent((Math.max(...loadValues) / cores) * 100)
      : 0;
  const loadTone = toneFor(maxLoadPercent);
  const disks = overview.disks;
  const maxDiskPercent = disks.reduce((max, disk) => Math.max(max, parsePercent(disk.percent)), 0);

  const issues: string[] = [];
  if (toneFor(cpuValue) !== "ok") issues.push(`CPU ${cpuValue.toFixed(0)}%`);
  if (toneFor(memoryValue) !== "ok") issues.push(`Memory ${memoryValue.toFixed(0)}%`);
  if (toneFor(maxDiskPercent) !== "ok") issues.push(`Disk ${maxDiskPercent.toFixed(0)}%`);
  const healthTone: Tone =
    toneFor(Math.max(cpuValue, memoryValue, maxDiskPercent)) === "danger"
      ? "danger"
      : issues.length > 0
        ? "warn"
        : "ok";
  const healthLabel = healthTone === "danger" ? "Critical" : healthTone === "warn" ? "Attention" : "Healthy";
  const healthDetail =
    issues.length > 0 ? issues.join(" · ") : "All resources within normal range";

  const resolveGroup = (group: { label: string; names: readonly string[]; icon: string; section?: string }) => {
    const found = overview.services.filter((service) => group.names.includes(service.name));
    const active = found.filter((service) => service.active);
    return {
      ...group,
      found,
      active: active.length > 0,
      detail:
        found.length === 0
          ? "Not detected on this server"
          : active.length > 0
            ? active.map((service) => service.name).join(", ")
            : found.map((service) => service.name).join(", "),
    };
  };

  const primaryGroups = [
    { label: "Web server", names: ["nginx", "apache2", "httpd", "caddy"], icon: "globe" },
    { label: "Database", names: ["postgresql", "mysql", "mariadb", "mongod", "redis-server"], icon: "database" },
    { label: "Docker", names: ["docker"], icon: "docker" },
    { label: "Firewall", names: ["ufw", "firewalld", "nftables"], icon: "shield" },
  ].map(resolveGroup);
  const daemonGroups = [
    { label: "SSH", names: ["ssh", "sshd"], icon: "key", section: "sshkeys" },
    { label: "Cron", names: ["cron"], icon: "clock", section: "cron" },
  ].map(resolveGroup);
  const primarySection: Record<string, string> = {
    "Web server": "web",
    Database: "databases",
    Docker: "docker",
    Firewall: "firewall",
  };
  const overviewModules = [
    { id: "quick", label: "Quick actions", icon: "bolt" },
    { id: "terminal", label: "Terminal", icon: "terminal" },
    { id: "sshkeys", label: "SSH keys", icon: "key" },
    { id: "files", label: "Files", icon: "folder" },
    { id: "docker", label: "Docker", icon: "docker" },
    { id: "web", label: "Web server", icon: "globe" },
    { id: "deploy", label: "Deploy", icon: "upload" },
    { id: "backups", label: "Backups", icon: "shield" },
    { id: "databases", label: "Databases", icon: "database" },
    { id: "runtimes", label: "Runtimes", icon: "code" },
    { id: "pm2", label: "PM2", icon: "bolt" },
    { id: "cron", label: "Cron jobs", icon: "clock" },
    { id: "processes", label: "Processes", icon: "activity" },
    { id: "users", label: "Users", icon: "users" },
    { id: "firewall", label: "Firewall", icon: "shield" },
  ];
  const installedPrimary = primaryGroups.filter((group) => group.found.length > 0);
  const runningPrimary = primaryGroups.filter((group) => group.active).length;

  const webData = webQuery.data;
  const nginxWeb = webData?.installed?.find((item) => item.name === "nginx");
  const nginxPorts = (webData?.ports ?? []).filter((item) =>
    item.process.toLowerCase().includes("nginx"),
  );
  const nginxPortLabels = Array.from(
    new Set(
      nginxPorts.map((item) => {
        const matched = item.local.match(/:(\d+)$/);
        return matched ? matched[1] : item.local;
      }),
    ),
  ).sort((a, b) => Number(a) - Number(b));
  const nginxProcesses = (procQuery.data?.processes ?? []).filter(
    (proc) => /nginx/i.test(proc.name) || /nginx/i.test(proc.command),
  );
  const nginxProcessLabel =
    nginxProcesses.length > 0
      ? `${nginxProcesses.length} process${nginxProcesses.length === 1 ? "" : "s"} · PID ${nginxProcesses
          .slice(0, 5)
          .map((proc) => proc.pid)
          .join(", ")}`
      : "Not listed";

  const specs = [
    { label: "Hostname", value: overview.hostname },
    { label: "Operating system", value: overview.os },
    { label: "Kernel", value: overview.kernel, mono: true },
    { label: "Architecture", value: overview.arch, mono: true },
    { label: "Processor", value: overview.cpuModel, wide: true },
    { label: "CPU cores", value: overview.cores },
    { label: "Total memory", value: overview.memoryTotal },
  ];

  return (
    <>
    <div className="srv-dash">
      <section className="srv-hero">
        <div className="srv-hero-main">
          <span className="srv-hero-mark" aria-hidden="true">
            <Icon name="server" size={21} />
          </span>
          <div className="srv-hero-text">
            <div className="srv-hero-title-row">
              <h2>{overview.hostname || "Server"}</h2>
              <span className={`srv-health-pill ${healthTone}`} title={healthDetail}>
                <span className={`status-dot ${healthTone === "ok" ? "" : healthTone === "warn" ? "warn" : "error"}`} />
                {healthLabel}
              </span>
            </div>
            <div className="srv-hero-os">{overview.os || "Unknown operating system"}</div>
            <div className="srv-hero-meta">
              <span>
                <Icon name="clock" size={13} /> {overview.uptime || "—"}
              </span>
              <span>
                <Icon name="cpu" size={13} /> {overview.cores || "—"} cores
              </span>
              <span>
                <Icon name="code" size={13} /> {overview.kernel || "—"} · {overview.arch || "—"}
              </span>
            </div>
          </div>
        </div>
        <div className="srv-hero-side">
          <div className="srv-hero-stat">
            <span>Services</span>
            <strong>
              {runningPrimary}
              {installedPrimary.length > 0 ? ` / ${installedPrimary.length}` : ""}
            </strong>
          </div>
          <button className="btn secondary small" onClick={load} disabled={query.loading}>
            <Icon name="refresh" size={13} /> Refresh
          </button>
        </div>
      </section>

      <div className="srv-metrics">
        <article
          className="metric srv-metric srv-metric-button"
          role="button"
          tabIndex={0}
          aria-label="Open live CPU health detail"
          title="Open live CPU health detail"
          onClick={() => setHealthKind("cpu")}
          onKeyDown={(event) => {
            if (event.key === "Enter" || event.key === " ") {
              event.preventDefault();
              setHealthKind("cpu");
            }
          }}
        >
          <div className="srv-metric-head">
            <span className="srv-metric-icon">
              <Icon name="cpu" size={15} />
            </span>
            <div className="srv-metric-heading">
              <span className="srv-metric-title">CPU usage</span>
              <span className="srv-metric-sub">{overview.cores ? `${overview.cores} cores` : "Processor load"}</span>
            </div>
            <span className="srv-metric-open">Live detail <Icon name="chevronRight" size={11} /></span>
          </div>
          <div className="srv-metric-body">
            <Gauge value={cpuValue} tone={toneFor(cpuValue)} label="CPU" display={`${cpuValue.toFixed(1)}%`} />
            <div className="srv-facts">
              <Fact label="Processor" value={overview.cpuModel || "—"} />
              <Fact label="Load average" value={overview.load || "—"} mono />
            </div>
          </div>
        </article>

        <article
          className="metric srv-metric srv-metric-button"
          role="button"
          tabIndex={0}
          aria-label="Open live memory health detail"
          title="Open live memory health detail"
          onClick={() => setHealthKind("memory")}
          onKeyDown={(event) => {
            if (event.key === "Enter" || event.key === " ") {
              event.preventDefault();
              setHealthKind("memory");
            }
          }}
        >
          <div className="srv-metric-head">
            <span className="srv-metric-icon">
              <Icon name="layers" size={15} />
            </span>
            <div className="srv-metric-heading">
              <span className="srv-metric-title">Memory</span>
              <span className="srv-metric-sub">
                {overview.memoryUsed || "—"} of {overview.memoryTotal || "—"}
              </span>
            </div>
            <span className="srv-metric-open">Live detail <Icon name="chevronRight" size={11} /></span>
          </div>
          <div className="srv-metric-body">
            <Gauge value={memoryValue} tone={toneFor(memoryValue)} label="RAM" display={`${memoryValue.toFixed(0)}%`} />
            <div className="srv-facts">
              <Fact label="Used" value={overview.memoryUsed || "—"} />
              <Fact label="Total" value={overview.memoryTotal || "—"} />
            </div>
          </div>
        </article>

        <article
          className="metric srv-metric srv-metric-button"
          role="button"
          tabIndex={0}
          aria-label="Open live swap health detail"
          title="Open live swap health detail"
          onClick={() => setHealthKind("swap")}
          onKeyDown={(event) => {
            if (event.key === "Enter" || event.key === " ") {
              event.preventDefault();
              setHealthKind("swap");
            }
          }}
        >
          <div className="srv-metric-head">
            <span className="srv-metric-icon">
              <Icon name="disk" size={15} />
            </span>
            <div className="srv-metric-heading">
              <span className="srv-metric-title">Swap</span>
              <span className="srv-metric-sub">
                {overview.swapTotal === "—" ? "Not configured" : `${overview.swapUsed || "—"} of ${overview.swapTotal}`}
              </span>
            </div>
            <span className="srv-metric-open">Live detail <Icon name="chevronRight" size={11} /></span>
          </div>
          <div className="srv-metric-body">
            <Gauge
              value={swapValue}
              tone={toneFor(swapValue)}
              label="Swap"
              display={overview.swapTotal === "—" ? "Off" : `${swapValue.toFixed(0)}%`}
            />
            <div className="srv-facts">
              <Fact label="Used" value={overview.swapUsed || "—"} />
              <Fact label="Total" value={overview.swapTotal || "—"} />
            </div>
          </div>
        </article>

        <article className="metric srv-metric">
          <div className="srv-metric-head">
            <span className="srv-metric-icon">
              <Icon name="activity" size={15} />
            </span>
            <div className="srv-metric-heading">
              <span className="srv-metric-title">Load average</span>
              <span className="srv-metric-sub">
                {cores > 0 ? `Per core · ${cores} cores` : "System load"}
              </span>
            </div>
          </div>
          <div className="srv-load-bars">
            {loadValues.length === 0 ? (
              <span className="srv-fact-value">Load average unavailable</span>
            ) : (
              loadValues.map((value, index) => {
                const percent =
                  cores > 0 ? clampPercent((value / cores) * 100) : clampPercent(value * 100);
                const tone = toneFor(percent);
                return (
                  <div className={`srv-load-row ${tone}`} key={index}>
                    <span className="srv-load-label">{["1 min", "5 min", "15 min"][index]}</span>
                    <span className="srv-load-track">
                      <span style={{ width: `${percent}%` }} />
                    </span>
                    <span className="srv-load-value mono">{value.toFixed(2)}</span>
                  </div>
                );
              })
            )}
          </div>
          <div className={`srv-load-status ${loadTone}`}>
            <span className={`status-dot ${loadTone === "ok" ? "" : loadTone === "warn" ? "warn" : "error"}`} />
            {loadTone === "ok" ? "Comfortable" : loadTone === "warn" ? "Elevated load" : "High load"}
          </div>
        </article>
      </div>

      <div className="srv-columns">
        <div className="srv-column">
          <section className="srv-panel">
            <div className="srv-panel-head">
              <div>
                <div className="srv-panel-title">
                  <Icon name="grid" size={15} /> Services
                </div>
                <div className="srv-panel-sub">
                  {runningPrimary} running
                  {installedPrimary.length > 0 ? ` · ${installedPrimary.length} detected` : ""}
                </div>
              </div>
              <span className="srv-panel-count">{primaryGroups.length} groups</span>
            </div>
            <div className="service-grid srv-service-grid">
              {primaryGroups.map((group) => {
                const isWeb = group.label === "Web server";
                const targetSection = primarySection[group.label] || "overview";
                const hasNginx = isWeb && (Boolean(nginxWeb) || group.found.some((svc) => svc.name === "nginx"));
                const cardBody = (
                  <>
                    <div className="srv-service-top">
                      <span className={`srv-service-icon ${group.active ? "active" : group.found.length ? "idle" : "off"}`}>
                        <Icon name={group.icon} size={16} />
                      </span>
                      <span
                        className={`srv-service-state ${
                          group.active ? "ok" : group.found.length > 0 ? "warn" : "off"
                        }`}
                      >
                        <span
                          className={`status-dot ${
                            group.active ? "" : group.found.length > 0 ? "warn" : "off"
                          }`}
                        />
                        {group.active ? "Running" : group.found.length > 0 ? "Stopped" : "Not installed"}
                      </span>
                    </div>
                    <div className="srv-service-name">{group.label}</div>
                    <div className="service-card-detail srv-service-detail">{group.detail}</div>
                    {hasNginx && (
                      <div className="srv-nginx-block">
                        <div className="srv-nginx-row">
                          <span>Ports</span>
                          <strong title={nginxPortLabels.join(", ")}>
                            {nginxPortLabels.length > 0 ? nginxPortLabels.join(", ") : "—"}
                          </strong>
                        </div>
                        <div className="srv-nginx-row">
                          <span>Processes</span>
                          <strong title={nginxProcesses.map((proc) => proc.command).join("\n")}>
                            {nginxProcessLabel}
                          </strong>
                        </div>
                      </div>
                    )}
                    <span className="srv-card-arrow" aria-hidden="true">
                      <Icon name="chevronRight" size={12} />
                    </span>
                  </>
                );
                return (
                  <button
                    type="button"
                    className={`service-card srv-service-card srv-service-button ${group.active ? "active" : ""}`}
                    key={group.label}
                    title={`Open ${group.label}`}
                    aria-label={`Open ${group.label}`}
                    onClick={() => props.onOpenSection?.(targetSection)}
                  >
                    {cardBody}
                  </button>
                );
              })}
            </div>
            {daemonGroups.some((group) => group.found.length > 0) && (
              <div className="srv-daemons">
                {daemonGroups.map((group) => (
                  <button
                    type="button"
                    className="srv-daemon srv-daemon-button"
                    key={group.label}
                    title={`Open ${group.label === "SSH" ? "SSH keys" : "Cron jobs"} — ${group.detail}`}
                    aria-label={`Open ${group.label}${group.label === "SSH" ? " keys" : " jobs"}`}
                    onClick={() => props.onOpenSection?.(group.section || "overview")}
                  >
                    <Icon name={group.icon} size={12} />
                    {group.label}
                    <span
                      className={`status-dot ${
                        group.active ? "" : group.found.length > 0 ? "warn" : "off"
                      }`}
                    />
                    <span className="srv-daemon-state">
                      {group.active ? "running" : group.found.length > 0 ? "stopped" : "missing"}
                    </span>
                    <Icon name="chevronRight" size={10} className="srv-daemon-chevron" />
                  </button>
                ))}
              </div>
            )}
          </section>

          <section className="srv-panel">
            <div className="srv-panel-head">
              <div>
                <div className="srv-panel-title">
                  <Icon name="disk" size={15} /> Storage
                </div>
                <div className="srv-panel-sub">
                  {disks.length === 0
                    ? "No mounted volumes reported"
                    : `${disks.length} mounted volume${disks.length === 1 ? "" : "s"} · ${maxDiskPercent.toFixed(0)}% peak usage`}
                </div>
              </div>
              <div className="srv-panel-actions">
                <span className={`srv-panel-count ${toneFor(maxDiskPercent)}`}>
                  {disks.length > 0 ? `${maxDiskPercent.toFixed(0)}% max` : "0"}
                </span>
                <button
                  type="button"
                  className="btn secondary small"
                  onClick={() => setStorageMount(disks[0]?.mount || "/")}
                >
                  <Icon name="disk" size={12} /> Root map
                </button>
              </div>
            </div>
            {disks.length === 0 ? (
              <p className="srv-empty-text">No disk information available.</p>
            ) : (
              <div className="srv-disk-grid">
                {disks.map((disk) => {
                  const percent = parsePercent(disk.percent);
                  const tone = toneFor(percent);
                  return (
                    <article
                      className="srv-disk-card srv-disk-button"
                      key={`${disk.filesystem}-${disk.mount}`}
                      role="button"
                      tabIndex={0}
                      aria-label={`Open storage root map for ${disk.mount}`}
                      title={`Open storage root map for ${disk.mount}`}
                      onClick={() => setStorageMount(disk.mount)}
                      onKeyDown={(event) => {
                        if (event.key === "Enter" || event.key === " ") {
                          event.preventDefault();
                          setStorageMount(disk.mount);
                        }
                      }}
                    >
                      <div className="srv-disk-head">
                        <span className="srv-disk-icon">
                          <Icon name="disk" size={15} />
                        </span>
                        <div className="srv-disk-name">
                          <span className="srv-disk-mount" title={disk.mount}>
                            {disk.mount}
                          </span>
                          <span className="srv-disk-fs mono" title={disk.filesystem}>
                            {disk.filesystem}
                          </span>
                        </div>
                        <span className={`srv-disk-pct ${tone}`}>{disk.percent || "—"}</span>
                      </div>
                      <div className={`srv-meter ${tone}`}>
                        <span style={{ width: `${percent}%` }} />
                      </div>
                      <div className="srv-disk-meta">
                        <span>
                          <strong>{disk.used || "—"}</strong> used
                        </span>
                        <span>
                          <strong>{disk.available || "—"}</strong> free
                        </span>
                        <span>{disk.size || "—"} total</span>
                        <span className="srv-disk-open">
                          Map <Icon name="chevronRight" size={11} />
                        </span>
                      </div>
                    </article>
                  );
                })}
              </div>
            )}
          </section>
        </div>

        <aside className="srv-column">
          <section className="srv-panel">
            <div className="srv-panel-head">
              <div>
                <div className="srv-panel-title">
                  <Icon name="info" size={15} /> System
                </div>
              </div>
            </div>
            <div className="srv-spec-grid">
              {specs.map((spec) => (
                <div className={`srv-spec ${spec.wide ? "wide" : ""}`} key={spec.label}>
                  <div className="srv-spec-label">{spec.label}</div>
                  <div className={`srv-spec-value ${spec.mono ? "mono" : ""}`}>{spec.value || "—"}</div>
                </div>
              ))}
            </div>
          </section>

          <section className="srv-panel">
            <div className="srv-panel-head">
              <div>
                <div className="srv-panel-title">
                  <Icon name="network" size={15} /> Network
                </div>
                <div className="srv-panel-sub">
                  {overview.network.length === 0
                    ? "No IPv4 addresses reported"
                    : `${overview.network.length} IPv4 interface${overview.network.length === 1 ? "" : "s"}`}
                </div>
              </div>
              <span className="srv-panel-count">{overview.network.length}</span>
            </div>
            {overview.network.length === 0 ? (
              <p className="srv-empty-text">No IPv4 addresses reported.</p>
            ) : (
              <div className="srv-net-list">
                {overview.network.map((network, index) => {
                  const loopback = network.address.startsWith("127.");
                  return (
                    <div className="srv-net-row" key={`${network.name}-${index}`}>
                      <span className="srv-net-icon">
                        <Icon name="network" size={14} />
                      </span>
                      <span className="srv-net-name">{network.name}</span>
                      {loopback && <span className="srv-net-tag">loopback</span>}
                      <span className="srv-net-addr" title={network.address}>
                        {network.address}
                      </span>
                      <button
                        type="button"
                        className="srv-copy"
                        title="Copy address"
                        aria-label={`Copy ${network.name} address`}
                        onClick={() => void copyText(network.address, "Address")}
                      >
                        <Icon name="copy" size={12} />
                      </button>
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        </aside>
      </div>

      <section className="srv-panel srv-modules-panel">
        <div className="srv-panel-head">
          <div>
            <div className="srv-panel-title">
              <Icon name="grid" size={15} /> Modules
            </div>
            <div className="srv-panel-sub">Jump straight to any server module</div>
          </div>
          <span className="srv-panel-count">{overviewModules.length}</span>
        </div>
        <div className="srv-module-grid">
          {overviewModules.map((module) => (
            <button
              type="button"
              className="srv-module-card"
              key={module.id}
              title={`Open ${module.label}`}
              aria-label={`Open ${module.label} module`}
              onClick={() => props.onOpenSection?.(module.id)}
            >
              <span className="srv-module-icon">
                <Icon name={module.icon} size={15} />
              </span>
              <span className="srv-module-name">{module.label}</span>
              <Icon name="chevronRight" size={12} className="srv-module-chevron" />
            </button>
          ))}
        </div>
      </section>
    </div>
    {healthKind && (
      <HealthDetailDialog
        serverId={props.serverId}
        kind={healthKind}
        onClose={() => setHealthKind(null)}
      />
    )}
    {storageMount !== null && (
      <StorageDetailDialog
        serverId={props.serverId}
        mount={storageMount}
        onClose={() => setStorageMount(null)}
        onChanged={() => setRefreshTick((value) => value + 1)}
        onOpenFiles={
          props.onOpenSection
            ? () => {
                setStorageMount(null);
                props.onOpenSection?.("files");
              }
            : undefined
        }
      />
    )}
    </>
  );
}

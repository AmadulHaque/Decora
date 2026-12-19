import { useEffect, useRef, useState } from "react";
import { api, errorMessage } from "../lib/api";
import type { DatabaseRecord, ServerProbe, ServerRecord, SettingsMap } from "../lib/types";
import { Icon, Spinner } from "../components/ui";
import ServerOverviewPanel from "./server/ServerOverviewPanel";
import ServerTerminal from "./server/ServerTerminal";
import ServerFiles from "./server/ServerFiles";
import ServerSectionPanel from "./server/ServerSectionPanel";
import ServerQuickActions from "./server/ServerQuickActions";
import ServerWebServer from "./server/ServerWebServer";
import ServerDeploy from "./server/ServerDeploy";
import BackupsTab from "./BackupsTab";
import ServerDatabases from "./server/ServerDatabases";
import ServerRuntimes from "./server/ServerRuntimes";
import ServerPm2 from "./server/ServerPm2";
import ServerCron from "./server/ServerCron";
import ServerProcesses from "./server/ServerProcesses";
import ServerUsers from "./server/ServerUsers";
import ServerSshKeys from "./server/ServerSshKeys";
import ServerFirewall from "./server/ServerFirewall";
import ServerDocker from "./server/ServerDocker";
import ServerAgent from "./server/ServerAgent";

type Section =
  | "overview"
  | "agent"
  | "quick"
  | "terminal"
  | "files"
  | "docker"
  | "web"
  | "deploy"
  | "backups"
  | "databases"
  | "runtimes"
  | "pm2"
  | "cron"
  | "processes"
  | "users"
  | "sshkeys"
  | "firewall";

interface NavItem {
  id: Section;
  label: string;
  icon: string;
  serverOnly?: boolean;
}

const NAV: NavItem[] = [
  { id: "overview", label: "Overview", icon: "dashboard" },
  { id: "agent", label: "Decora Chat", icon: "agent", serverOnly: true },
  { id: "quick", label: "Quick actions", icon: "bolt" },
  { id: "terminal", label: "Terminal", icon: "terminal" },
  { id: "sshkeys", label: "SSH keys", icon: "key" },
  { id: "files", label: "Files", icon: "folder", serverOnly: true },
  { id: "docker", label: "Docker", icon: "docker", serverOnly: true },
  { id: "web", label: "Web server", icon: "globe", serverOnly: true },
  { id: "deploy", label: "Deploy", icon: "upload", serverOnly: true },
  { id: "backups", label: "Backups", icon: "shield", serverOnly: true },
  { id: "databases", label: "Databases", icon: "database", serverOnly: true },
  { id: "runtimes", label: "Runtimes", icon: "code", serverOnly: true },
  { id: "pm2", label: "PM2", icon: "bolt", serverOnly: true },
  { id: "cron", label: "Cron jobs", icon: "clock", serverOnly: true },
  { id: "processes", label: "Processes", icon: "activity", serverOnly: true },
  { id: "users", label: "Users", icon: "users", serverOnly: true },
  { id: "firewall", label: "Firewall", icon: "shield", serverOnly: true },
];

const SECTION_META: Record<string, { title: string }> = {
  docker: {
    title: "Docker",
  },
  web: {
    title: "Web server",
  },
  deploy: {
    title: "Deploy",
  },
  backups: {
    title: "Backups",
  },
  databases: {
    title: "Databases",
  },
  runtimes: {
    title: "Runtimes",
  },
  pm2: {
    title: "PM2",
  },
  cron: {
    title: "Cron jobs",
  },
  processes: {
    title: "Processes and services",
  },
  users: {
    title: "Users and groups",
  },
  firewall: {
    title: "Firewall",
  },
};

export default function ServerTab(props: {
  server?: ServerRecord;
  sidebarCollapsed?: boolean;
  onCollapseSidebar?: () => void;
  servers: ServerRecord[];
  databases: DatabaseRecord[];
  settings: SettingsMap;
  onDataChanged: () => void;
}) {
  const server = props.server;
  const [section, setSection] = useState<Section>("overview");
  const [terminalMounted, setTerminalMounted] = useState(false);
  const [connection, setConnection] = useState<"idle" | "checking" | "ok" | "error">("idle");
  const [probe, setProbe] = useState<ServerProbe | null>(null);
  const [connectionError, setConnectionError] = useState("");
  const [notice, setNotice] = useState("");
  const [sectionReload, setSectionReload] = useState(0);
  const [firewallBackend, setFirewallBackend] = useState<"ufw" | "iptables">("ufw");
  const probeSeq = useRef(0);

  const nav = NAV.filter((item) => !(!server && item.serverOnly));

  useEffect(() => {
    if (!nav.some((item) => item.id === section)) setSection("overview");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [server?.id]);

  useEffect(() => {
    if (section === "terminal") setTerminalMounted(true);
  }, [section]);

  useEffect(() => {
    probeSeq.current++;
    setProbe(null);
    setConnectionError("");
    setNotice("");
    if (!server) {
      setConnection("idle");
      return;
    }
    void checkConnection();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [server?.id]);

  async function checkConnection() {
    if (!server) return;
    const seq = ++probeSeq.current;
    setConnection("checking");
    setConnectionError("");
    setNotice("");
    try {
      const result = await api.serverProbe(server.id);
      if (seq !== probeSeq.current) return;
      setProbe(result);
      setConnection("ok");
    } catch (e) {
      if (seq !== probeSeq.current) return;
      setProbe(null);
      setConnection("error");
      setConnectionError(errorMessage(e));
    }
  }

  function refreshSection() {
    setSectionReload((value) => value + 1);
    void checkConnection();
  }

  async function resetHostKey() {
    if (!server) return;
    try {
      await api.resetHostKey(server.id);
      probeSeq.current++;
      setProbe(null);
      setConnection("idle");
      setConnectionError("");
      setNotice("Host key forgotten — test again to trust the current key.");
    } catch (e) {
      setConnection("error");
      setConnectionError(errorMessage(e));
    }
  }

  const title = server ? server.name : "Local terminal";
  const subtitle = server ? `${server.username}@${server.host}` : "This computer";
  const meta = SECTION_META[section];

  return (
    <div className={`service-shell ${props.sidebarCollapsed ? "is-sidebar-collapsed" : ""}`}>
      <aside className="service-sidebar">
        <nav className="sidebar-nav" aria-label="Server workspace">
          {nav.map((item) => (
            <button
              key={item.id}
              type="button"
              className={`nav-item ${section === item.id ? "active" : ""}`}
              aria-label={item.label}
              title={item.label}
              onClick={() => {
                if (item.id === "agent") props.onCollapseSidebar?.();
                setSection(item.id);
              }}
            >
              <Icon name={item.icon} size={15} />
              <span>{item.label}</span>
            </button>
          ))}
        </nav>
        <div className="service-sidebar-id">
          <div className="service-sidebar-title">{title}</div>
          <div className="service-sidebar-sub">{subtitle}</div>
          {server && probe?.os && <div className="service-sidebar-os">{probe.os}</div>}
        </div>
      </aside>

      <div className="service-main">
        {section !== "terminal" && section !== "docker" && (
          <div className="toolbar">
            <span className="toolbar-title">
              {section === "overview" && "Overview"}
              {section === "agent" && "Decora Chat"}
              {section === "quick" && "Quick actions"}
              {section === "files" && "Files"}
              {meta?.title}
            </span>
            {section === "firewall" && (
              <div className="segmented" role="group" aria-label="Firewall engine">
                <button
                  type="button"
                  className={firewallBackend === "ufw" ? "active" : ""}
                  onClick={() => setFirewallBackend("ufw")}
                >
                  ufw
                </button>
                <button
                  type="button"
                  className={firewallBackend === "iptables" ? "active" : ""}
                  onClick={() => setFirewallBackend("iptables")}
                >
                  iptables
                </button>
              </div>
            )}
            {server && (
              <span className="mono text-faint text-small">
                {server.username}@{server.host}:{server.port}
              </span>
            )}
            <div className="toolbar-spacer" />
            {server && (
              <button
                className="icon-button"
                title="Refresh and test connection"
                aria-label="Refresh and test connection"
                disabled={connection === "checking"}
                onClick={refreshSection}
              >
                {connection === "checking" ? (
                  <Spinner size={14} />
                ) : (
                  <Icon name="refresh" size={15} />
                )}
              </button>
            )}
            {server && (
              <span
                className={`connection-pill ${connection}`}
                title={
                  connection === "error"
                    ? connectionError
                    : probe
                      ? `${probe.hostname} · ${probe.os} · ${probe.kernel}`
                      : "Connection not checked yet"
                }
              >
                <span
                  className={`status-dot ${
                    connection === "ok" ? "" : connection === "error" ? "error" : "off"
                  }`}
                />
                {connection === "checking"
                  ? "Checking…"
                  : connection === "ok"
                    ? `Connected · ${probe?.latencyMs ?? 0} ms`
                    : connection === "error"
                      ? "Offline"
                      : "Not checked"}
              </span>
            )}
            {connectionError && (
              <span className="connection-error text-small" title={connectionError}>
                {connectionError}
              </span>
            )}
            {notice && <span className="text-small amount-positive">{notice}</span>}
            {server && connection === "error" && connectionError.includes("host key changed") && (
              <button className="btn danger" onClick={resetHostKey}>
                Forget host key
              </button>
            )}
          </div>
        )}

        {terminalMounted && (
          <div className={`terminal-host ${section === "terminal" ? "" : "is-hidden"}`}>
            <ServerTerminal server={server} active={section === "terminal"} />
          </div>
        )}

        {section === "docker" && server && (
          <ServerDocker key={server.id} serverId={server.id} reloadKey={sectionReload} />
        )}

        {section !== "terminal" && section !== "docker" && (
          <div className="content-scroll">
            {section === "overview" && (
              <ServerOverviewPanel
                serverId={server?.id}
                onOpenSection={(next) => setSection(next as Section)}
              />
            )}
            {section === "agent" && server && <ServerAgent key={server.id} serverId={server.id} />}
            {section === "quick" && <ServerQuickActions server={server} />}
            {section === "files" && server && <ServerFiles key={server.id} serverId={server.id} />}
            {section === "web" && server && (
              <ServerWebServer key={server.id} serverId={server.id} reloadKey={sectionReload} />
            )}
            {section === "deploy" && server && (
              <ServerDeploy key={server.id} server={server} reloadKey={sectionReload} />
            )}
            {section === "backups" && server && (
              <BackupsTab
                key={server.id}
                embedded
                serverId={server.id}
                refreshKey={sectionReload}
                settings={props.settings}
                servers={props.servers}
                databases={props.databases}
                onDataChanged={props.onDataChanged}
              />
            )}
            {section === "databases" && server && (
              <ServerDatabases key={server.id} serverId={server.id} reloadKey={sectionReload} />
            )}
            {section === "runtimes" && server && (
              <ServerRuntimes key={server.id} serverId={server.id} reloadKey={sectionReload} />
            )}
            {section === "pm2" && server && (
              <ServerPm2 key={server.id} serverId={server.id} reloadKey={sectionReload} />
            )}
            {section === "cron" && server && (
              <ServerCron key={server.id} serverId={server.id} reloadKey={sectionReload} />
            )}
            {section === "processes" && server && (
              <ServerProcesses key={server.id} serverId={server.id} reloadKey={sectionReload} />
            )}
            {section === "users" && server && (
              <ServerUsers key={server.id} serverId={server.id} reloadKey={sectionReload} />
            )}
            {section === "sshkeys" && <ServerSshKeys serverId={server?.id} server={server} />}
            {section === "firewall" && server && (
              <ServerFirewall
                key={server.id}
                serverId={server.id}
                backend={firewallBackend}
                reloadKey={sectionReload}
              />
            )}
            {section !== "overview" &&
              section !== "agent" &&
              section !== "quick" &&
              section !== "files" &&
              section !== "web" &&
              section !== "deploy" &&
              section !== "backups" &&
              section !== "databases" &&
              section !== "runtimes" &&
              section !== "pm2" &&
              section !== "cron" &&
              section !== "processes" &&
              section !== "users" &&
              section !== "sshkeys" &&
              section !== "firewall" &&
              meta &&
              server && (
                <ServerSectionPanel
                  serverId={server.id}
                  section={section}
                  title={meta.title}
                />
              )}
          </div>
        )}
      </div>
    </div>
  );
}

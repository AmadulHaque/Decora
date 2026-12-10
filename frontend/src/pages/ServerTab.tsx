import { useEffect, useState } from "react";
import { api, errorMessage } from "../lib/api";
import type { ServerRecord } from "../lib/types";
import { Icon, Spinner } from "../components/ui";
import ServerOverviewPanel from "./server/ServerOverviewPanel";
import ServerTerminal from "./server/ServerTerminal";
import ServerFiles from "./server/ServerFiles";
import ServerSectionPanel from "./server/ServerSectionPanel";
import ServerQuickActions from "./server/ServerQuickActions";

type Section =
  | "overview"
  | "quick"
  | "terminal"
  | "files"
  | "docker"
  | "web"
  | "databases"
  | "runtimes"
  | "cron"
  | "processes"
  | "users"
  | "firewall";

interface NavItem {
  id: Section;
  label: string;
  icon: string;
  serverOnly?: boolean;
}

const NAV: NavItem[] = [
  { id: "overview", label: "Overview", icon: "dashboard" },
  { id: "quick", label: "Quick actions", icon: "bolt" },
  { id: "terminal", label: "Terminal", icon: "terminal" },
  { id: "files", label: "Files", icon: "folder", serverOnly: true },
  { id: "docker", label: "Docker", icon: "docker", serverOnly: true },
  { id: "web", label: "Web server", icon: "globe", serverOnly: true },
  { id: "databases", label: "Databases", icon: "database", serverOnly: true },
  { id: "runtimes", label: "Runtimes", icon: "code", serverOnly: true },
  { id: "cron", label: "Cron jobs", icon: "clock", serverOnly: true },
  { id: "processes", label: "Processes", icon: "activity", serverOnly: true },
  { id: "users", label: "Users", icon: "users", serverOnly: true },
  { id: "firewall", label: "Firewall", icon: "shield", serverOnly: true },
];

const SECTION_META: Record<string, { title: string; description: string }> = {
  docker: {
    title: "Docker",
    description: "Containers, images and their status, read straight from the Docker CLI.",
  },
  web: {
    title: "Web server",
    description: "nginx or Apache status, virtual hosts and listen directives.",
  },
  databases: {
    title: "Databases",
    description: "Installed database services and client versions.",
  },
  runtimes: {
    title: "Runtimes",
    description: "Installed language runtimes and container tooling.",
  },
  cron: {
    title: "Cron jobs",
    description: "User crontab and system timers.",
  },
  processes: {
    title: "Processes",
    description: "Top processes by CPU usage.",
  },
  users: {
    title: "Users",
    description: "Local accounts with UID and login shell.",
  },
  firewall: {
    title: "Firewall",
    description: "Active firewall rules (ufw, firewalld, nft or iptables).",
  },
};

export default function ServerTab(props: { server?: ServerRecord }) {
  const server = props.server;
  const [section, setSection] = useState<Section>("overview");
  const [testState, setTestState] = useState<"idle" | "running" | "ok" | "error">("idle");
  const [testText, setTestText] = useState("");

  const nav = NAV.filter((item) => !(!server && item.serverOnly));

  useEffect(() => {
    if (!nav.some((item) => item.id === section)) setSection("overview");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [server?.id]);

  async function testConnection() {
    if (!server) return;
    setTestState("running");
    setTestText("");
    try {
      const output = await api.serverTest(server.id);
      setTestState("ok");
      setTestText(output.split("\n")[0] || "Connected");
    } catch (e) {
      setTestState("error");
      setTestText(errorMessage(e));
    }
  }

  async function resetHostKey() {
    if (!server) return;
    try {
      await api.resetHostKey(server.id);
      setTestText("Host key forgotten — connecting again will trust the current key.");
      setTestState("idle");
    } catch (e) {
      setTestState("error");
      setTestText(errorMessage(e));
    }
  }

  const title = server ? server.name : "Local terminal";
  const subtitle = server ? `${server.username}@${server.host}` : "This computer";
  const meta = SECTION_META[section];

  return (
    <div className="service-shell">
      <aside className="service-sidebar">
        <div className="service-sidebar-title">{title}</div>
        <div className="service-sidebar-sub">{subtitle}</div>
        <nav className="sidebar-nav" aria-label="Server workspace">
          {nav.map((item) => (
            <button
              key={item.id}
              type="button"
              className={`nav-item ${section === item.id ? "active" : ""}`}
              onClick={() => setSection(item.id)}
            >
              <Icon name={item.icon} size={15} />
              <span>{item.label}</span>
            </button>
          ))}
        </nav>
      </aside>

      <div className="service-main">
        <div className="toolbar">
          <span className="toolbar-title">
            {section === "overview" && "Overview"}
            {section === "quick" && "Quick actions"}
            {section === "terminal" && "Terminal"}
            {section === "files" && "Files"}
            {meta?.title}
          </span>
          {server && (
            <span className="mono text-faint text-small">
              {server.username}@{server.host}:{server.port}
            </span>
          )}
          <div className="toolbar-spacer" />
          {testText && (
            <span
              className={`text-small ${testState === "error" ? "amount-negative" : "amount-positive"}`}
              style={{
                maxWidth: 360,
                overflow: "hidden",
                textOverflow: "ellipsis",
                whiteSpace: "nowrap",
              }}
              title={testText}
            >
              {testText}
            </span>
          )}
          {server && (
            <button
              className="btn secondary"
              onClick={testConnection}
              disabled={testState === "running"}
            >
              {testState === "running" ? <Spinner size={13} /> : <Icon name="bolt" size={13} />} Test
              connection
            </button>
          )}
          {server && testState === "error" && testText.includes("host key changed") && (
            <button className="btn danger" onClick={resetHostKey}>
              Forget host key
            </button>
          )}
        </div>

        {section === "terminal" ? (
          <ServerTerminal server={server} />
        ) : (
          <div className="content-scroll">
            {section === "overview" && <ServerOverviewPanel serverId={server?.id} />}
            {section === "quick" && <ServerQuickActions server={server} />}
            {section === "files" && server && <ServerFiles serverId={server.id} />}
            {section !== "overview" && section !== "quick" && section !== "files" && meta && server && (
              <ServerSectionPanel
                serverId={server.id}
                section={section}
                title={meta.title}
                description={meta.description}
              />
            )}
          </div>
        )}
      </div>
    </div>
  );
}

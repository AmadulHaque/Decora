import { useEffect, useMemo, useRef, useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../../lib/api";
import { toast } from "../../lib/toast";
import type {
  DockerActionInput,
  DockerApp,
  DockerContainer,
  DockerDiskUsage,
  DockerImage,
  DockerInstalledApp,
  DockerNetwork,
  DockerStatus,
  DockerVolume,
} from "../../lib/types";
import { Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";
import { useCachedQuery } from "../../lib/cache";

type Tab = "containers" | "apps" | "images" | "volumes" | "networks" | "system";
type RemoveKind = "container" | "image" | "volume" | "network";

interface RemoveTarget {
  kind: RemoveKind;
  id: string;
  label: string;
}

interface PruneCard {
  id: string;
  title: string;
  description: string;
  command: string;
  danger?: boolean;
}

const EMPTY_CONTAINERS: DockerContainer[] = [];
const EMPTY_IMAGES: DockerImage[] = [];
const EMPTY_VOLUMES: DockerVolume[] = [];
const EMPTY_NETWORKS: DockerNetwork[] = [];
const EMPTY_DISK: DockerDiskUsage[] = [];
const EMPTY_INSTALLED: DockerInstalledApp[] = [];
const EMPTY_APPS: DockerApp[] = [];

const TABS: { id: Tab; label: string; icon: string }[] = [
  { id: "containers", label: "Containers", icon: "docker" },
  { id: "apps", label: "Apps", icon: "grid" },
  { id: "images", label: "Images", icon: "layers" },
  { id: "volumes", label: "Volumes", icon: "database" },
  { id: "networks", label: "Networks", icon: "network" },
  { id: "system", label: "System & Prune", icon: "gear" },
];

const CATEGORY_ORDER = [
  "Automation",
  "Monitoring",
  "Security",
  "Files & office",
  "Business",
  "AI",
  "Teamwork",
  "Developer tools",
  "Websites",
  "Analytics",
  "Marketing",
  "Databases",
];

const PRUNE_CARDS: PruneCard[] = [
  {
    id: "containers",
    title: "Stopped containers",
    description: "Remove all stopped containers",
    command: "docker container prune -f",
  },
  {
    id: "images",
    title: "Dangling images",
    description: "Remove untagged images",
    command: "docker image prune -f",
  },
  {
    id: "images-all",
    title: "All unused images",
    description: "Remove images not used by any container",
    command: "docker image prune -a -f",
  },
  {
    id: "volumes",
    title: "Unused volumes",
    description: "Remove anonymous volumes not used by any container",
    command: "docker volume prune -f",
  },
  {
    id: "networks",
    title: "Unused networks",
    description: "Remove networks not used by any container",
    command: "docker network prune -f",
  },
  {
    id: "builder",
    title: "Build cache",
    description: "Remove dangling build cache",
    command: "docker builder prune -f",
  },
  {
    id: "system",
    title: "System (safe)",
    description: "Stopped containers, unused networks, dangling images and build cache",
    command: "docker system prune -f",
  },
  {
    id: "system-all",
    title: "System (everything)",
    description: "Everything unused, including all unused images and anonymous volumes",
    command: "docker system prune -a --volumes -f",
    danger: true,
  },
];

const PORTS_RE = /^\d{1,5}:\d{1,5}(\/(tcp|udp))?(,\d{1,5}:\d{1,5}(\/(tcp|udp))?)*$/;
const ENV_RE = /^[A-Za-z_][A-Za-z0-9_]*=.+$/;
const NETWORK_RE = /^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$/;

function shortId(id: string): string {
  return id.replace(/^sha256:/, "").slice(0, 12);
}

function stateTone(state: string): string {
  switch (state) {
    case "running":
      return "";
    case "restarting":
    case "paused":
    case "created":
      return "warn";
    case "dead":
      return "error";
    default:
      return "off";
  }
}

function imageLabel(image: DockerImage): string {
  if (!image.repository || image.repository === "<none>") return "<none>";
  if (!image.tag || image.tag === "<none>") return image.repository;
  return `${image.repository}:${image.tag}`;
}

function versionBadge(version: string): string {
  const match = version.match(/\d+\.\d+(?:\.\d+)?/);
  return match ? `v${match[0]}` : version;
}

function matchesFilter(value: string, filter: string): boolean {
  return value.toLowerCase().includes(filter.trim().toLowerCase());
}

export default function ServerDocker(props: { serverId: string; reloadKey?: number }) {
  const query = useCachedQuery<DockerStatus>(
    `server:${props.serverId}:docker`,
    () => api.dockerStatus(props.serverId),
    props.reloadKey ?? 0,
  );
  const appsQuery = useCachedQuery<DockerApp[]>("docker:apps", () => api.dockerApps(), 0);
  const status = query.data;
  const catalog = appsQuery.data ?? EMPTY_APPS;
  const loading = query.loading;
  const error = query.error;

  const [tab, setTab] = useState<Tab>("containers");
  const [filter, setFilter] = useState("");
  const [appSearch, setAppSearch] = useState("");
  const [appCategory, setAppCategory] = useState("All");
  const [busy, setBusy] = useState("");
  const [runOpen, setRunOpen] = useState(false);
  const [pullOpen, setPullOpen] = useState(false);
  const [viewer, setViewer] = useState<{ title: string; text: string } | null>(null);
  const [removeTarget, setRemoveTarget] = useState<RemoveTarget | null>(null);
  const [confirmStop, setConfirmStop] = useState(false);
  const [confirmUninstall, setConfirmUninstall] = useState(false);
  const [pruneTarget, setPruneTarget] = useState<PruneCard | null>(null);
  const [installApp, setInstallApp] = useState<DockerApp | null>(null);
  const [appDetail, setAppDetail] = useState<DockerApp | null>(null);
  const [uninstallApp, setUninstallApp] = useState<DockerApp | null>(null);
  const [networkOpen, setNetworkOpen] = useState(false);
  const [inspectNetwork, setInspectNetwork] = useState<{
    network: DockerNetwork;
    text: string;
  } | null>(null);
  const [daemonMenu, setDaemonMenu] = useState(false);
  const daemonRef = useRef<HTMLDivElement | null>(null);

  const containers = status?.containers ?? EMPTY_CONTAINERS;
  const images = status?.images ?? EMPTY_IMAGES;
  const volumes = status?.volumes ?? EMPTY_VOLUMES;
  const networks = status?.networks ?? EMPTY_NETWORKS;
  const diskUsage = status?.diskUsage ?? EMPTY_DISK;
  const installedApps = status?.apps ?? EMPTY_INSTALLED;
  const installedMap = useMemo(
    () => new Map(installedApps.map((app) => [app.id, app])),
    [installedApps],
  );

  useEffect(() => {
    if (!daemonMenu) return;
    function onDown(event: MouseEvent) {
      if (!daemonRef.current?.contains(event.target as Node)) setDaemonMenu(false);
    }
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [daemonMenu]);

  const filteredContainers = containers.filter((container) =>
    matchesFilter(
      `${container.name} ${container.image} ${container.state} ${container.ports}`,
      filter,
    ),
  );
  const filteredImages = images.filter((image) =>
    matchesFilter(`${image.repository} ${image.tag} ${image.id} ${image.size}`, filter),
  );
  const filteredVolumes = volumes.filter((volume) =>
    matchesFilter(`${volume.name} ${volume.driver} ${volume.mountpoint}`, filter),
  );
  const filteredNetworks = networks.filter((network) =>
    matchesFilter(`${network.name} ${network.driver} ${network.scope} ${network.id}`, filter),
  );
  const runningCount = containers.filter((container) => container.state === "running").length;
  const stoppedCount = containers.filter((container) => container.state !== "running").length;

  const categories = useMemo(() => {
    const present = Array.from(new Set(catalog.map((app) => app.category)));
    return [
      "All",
      ...CATEGORY_ORDER.filter((category) => present.includes(category)),
      ...present.filter((category) => !CATEGORY_ORDER.includes(category)),
    ];
  }, [catalog]);

  const filteredApps = catalog.filter((app) => {
    const categoryMatch = appCategory === "All" || app.category === appCategory;
    const searchMatch =
      !appSearch.trim() ||
      `${app.name} ${app.category} ${app.description}`
        .toLowerCase()
        .includes(appSearch.trim().toLowerCase());
    return categoryMatch && searchMatch;
  });

  async function refresh() {
    await Promise.all([query.revalidate(), appsQuery.revalidate()]);
  }

  async function dockerAction(key: string, input: DockerActionInput, fallback: string) {
    setBusy(key);
    try {
      const result = await api.dockerAction(props.serverId, input);
      toast(result.message || fallback);
      await query.revalidate();
      return result;
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
      return null;
    } finally {
      setBusy("");
    }
  }

  async function installDocker() {
    await dockerAction("install", { action: "install" }, "Docker installed");
  }

  async function uninstallDocker() {
    await dockerAction("uninstall", { action: "uninstall" }, "Docker removed");
  }

  async function daemon(action: "daemon-start" | "daemon-restart" | "daemon-stop") {
    const labels = {
      "daemon-start": "Docker started",
      "daemon-restart": "Docker restarted",
      "daemon-stop": "Docker stopped",
    };
    await dockerAction(action, { action }, labels[action]);
  }

  async function containerAction(
    container: DockerContainer,
    action: "start" | "stop" | "restart",
  ) {
    await dockerAction(`${action}:${container.id}`, { action, id: container.id }, "Done");
  }

  async function openLogs(container: DockerContainer) {
    setBusy(`logs:${container.id}`);
    try {
      const result = await api.dockerAction(props.serverId, {
        action: "logs",
        id: container.id,
      });
      setViewer({
        title: `Logs · ${container.name}`,
        text: result.output || "No log output yet.",
      });
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function removeItem(target: RemoveTarget) {
    const action =
      target.kind === "container"
        ? "remove"
        : target.kind === "image"
          ? "image-remove"
          : target.kind === "volume"
            ? "volume-remove"
            : "network-remove";
    await dockerAction("remove", { action, id: target.id }, "Removed");
  }

  async function runContainer(input: DockerActionInput): Promise<boolean> {
    setBusy("run");
    try {
      const result = await api.dockerAction(props.serverId, input);
      toast(result.message || "Container started");
      await query.revalidate();
      return true;
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
      return false;
    } finally {
      setBusy("");
    }
  }

  async function pullImage(input: DockerActionInput): Promise<boolean> {
    setBusy("pull");
    try {
      const result = await api.dockerAction(props.serverId, input);
      toast(result.message || "Image pulled");
      await query.revalidate();
      return true;
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
      return false;
    } finally {
      setBusy("");
    }
  }

  async function createNetwork(input: { name: string; driver: string }): Promise<boolean> {
    const result = await dockerAction(
      "network-create",
      { action: "network-create", name: input.name, driver: input.driver },
      "Network created",
    );
    if (!result) return false;
    setNetworkOpen(false);
    return true;
  }

  async function inspect(network: DockerNetwork) {
    setBusy(`inspect:${network.name}`);
    try {
      const result = await api.dockerAction(props.serverId, {
        action: "inspect",
        id: network.name,
      });
      setInspectNetwork({ network, text: result.output || "No details returned." });
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function prune(card: PruneCard) {
    const result = await dockerAction("prune", { action: "prune", prune: card.id }, "Prune complete");
    if (result?.output) {
      setViewer({ title: `Prune · ${card.title}`, text: result.output });
    }
  }

  async function installSelectedApp(app: DockerApp, port: number): Promise<boolean> {
    const result = await dockerAction(
      `install-app:${app.id}`,
      { action: "apps-install", app: app.id, port },
      `${app.name} installed`,
    );
    if (!result) return false;
    setInstallApp(null);
    setTab("apps");
    return true;
  }

  async function appAction(
    app: DockerApp,
    action: "apps-start" | "apps-stop" | "apps-update",
  ) {
    const labels = {
      "apps-start": `${app.name} started`,
      "apps-stop": `${app.name} stopped`,
      "apps-update": `${app.name} updated`,
    };
    await dockerAction(`${action}:${app.id}`, { action, app: app.id }, labels[action]);
  }

  async function appLogs(app: DockerApp) {
    setBusy(`app-logs:${app.id}`);
    try {
      const result = await api.dockerAction(props.serverId, {
        action: "apps-logs",
        app: app.id,
      });
      setViewer({ title: `Logs · ${app.name}`, text: result.output || "No log output yet." });
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  if (loading && !status) {
    return (
      <div className="docker-page">
        <div className="ws-loading">
          <Spinner size={18} /> Reading Docker…
        </div>
      </div>
    );
  }

  if (error && !status) {
    return (
      <div className="docker-page">
        <div className="form-error">
          {error === "backend_unavailable" ? "Backend unavailable." : error}
        </div>
        <div>
          <button className="btn secondary" onClick={() => void query.revalidate()}>
            <Icon name="refresh" size={14} /> Retry
          </button>
        </div>
      </div>
    );
  }

  if (!status?.installed) {
    return (
      <div className="docker-page">
        <div className="docker-head">
          <div className="docker-head-title">
            <h2>Docker</h2>
          </div>
        </div>
        {error && <div className="form-error">{error}</div>}
        <div className="docker-empty">
          <span className="docker-empty-mark">
            <Icon name="docker" size={30} />
          </span>
          <p className="docker-empty-title">Docker is not installed</p>
          <p className="docker-empty-hint">
            Install Docker Engine using the official installation script.
          </p>
          <button
            className="btn primary"
            disabled={busy === "install"}
            onClick={() => void installDocker()}
          >
            {busy === "install" ? <Spinner size={13} /> : <Icon name="download" size={14} />}
            Install Docker
          </button>
        </div>
      </div>
    );
  }

  const active = status.active;
  const version = status.version ? versionBadge(status.version) : "";
  const detailRecord = appDetail ? installedMap.get(appDetail.id) : undefined;

  return (
    <div className="docker-page">
      {error && <div className="form-error">{error}</div>}

      <div className="docker-head">
        <div className="docker-head-title">
          <h2>Docker</h2>
          {version && (
            <div className="docker-daemon-wrap" ref={daemonRef}>
              <button
                type="button"
                className="docker-version"
                title="Docker daemon actions"
                aria-haspopup="menu"
                aria-expanded={daemonMenu}
                onClick={() => setDaemonMenu((value) => !value)}
              >
                {version}
              </button>
              {daemonMenu && (
                <div className="popover docker-daemon-menu" role="menu">
                  <button
                    type="button"
                    className="popover-item"
                    role="menuitem"
                    onClick={() => {
                      setDaemonMenu(false);
                      void daemon("daemon-restart");
                    }}
                  >
                    <Icon name="refresh" size={14} /> Restart Docker
                  </button>
                  <button
                    type="button"
                    className="popover-item"
                    role="menuitem"
                    onClick={() => {
                      setDaemonMenu(false);
                      setConfirmStop(true);
                    }}
                  >
                    <Icon name="power" size={14} /> Stop Docker
                  </button>
                  <div className="popover-sep" />
                  <button
                    type="button"
                    className="popover-item danger"
                    role="menuitem"
                    onClick={() => {
                      setDaemonMenu(false);
                      setConfirmUninstall(true);
                    }}
                  >
                    <Icon name="trash" size={14} /> Remove Docker
                  </button>
                </div>
              )}
            </div>
          )}
        </div>
        <div className="docker-head-actions">
          {active ? (
            <>
              <button className="btn secondary small" onClick={() => setPullOpen(true)}>
                <Icon name="download" size={13} /> Pull
              </button>
              <button className="btn primary small" onClick={() => setRunOpen(true)}>
                <Icon name="plus" size={13} /> Run container
              </button>
            </>
          ) : (
            <button
              className="btn primary small"
              disabled={busy === "daemon-start"}
              onClick={() => void daemon("daemon-start")}
            >
              {busy === "daemon-start" ? <Spinner size={12} /> : <Icon name="play" size={13} />}
              Start Docker
            </button>
          )}
        </div>
      </div>

      {!active ? (
        <div className="docker-daemon-banner">
          <span className="status-dot off" />
          <div>
            <div className="docker-daemon-title">Docker is not running</div>
            <div className="docker-daemon-text">
              Start the daemon to manage containers, images, networks and apps.
            </div>
          </div>
        </div>
      ) : (
        <>
          <div className="docker-tabs" role="tablist" aria-label="Docker resources">
            {TABS.map((item) => (
              <button
                key={item.id}
                type="button"
                role="tab"
                aria-selected={tab === item.id}
                className={`docker-tab ${tab === item.id ? "active" : ""}`}
                onClick={() => {
                  setTab(item.id);
                  setFilter("");
                }}
              >
                <Icon name={item.icon} size={14} />
                {item.label}
              </button>
            ))}
          </div>

          <div className="docker-body">
            {tab === "containers" && (
              <>
                <div className="docker-toolbar">
                  <label className="filter-search docker-filter">
                    <Icon name="search" size={14} />
                    <input
                      value={filter}
                      onChange={(event) => setFilter(event.target.value)}
                      placeholder="Filter"
                    />
                  </label>
                  <span className="docker-running-count">
                    {runningCount} of {containers.length} running
                  </span>
                  <div className="ws-grow" />
                  <button
                    type="button"
                    className="btn secondary small"
                    disabled={stoppedCount === 0 || busy === "prune"}
                    onClick={() =>
                      setPruneTarget(PRUNE_CARDS.find((card) => card.id === "containers") ?? null)
                    }
                  >
                    <Icon name="trash" size={13} /> Remove stopped
                  </button>
                  <button
                    type="button"
                    className="icon-button"
                    title="Refresh"
                    onClick={() => void refresh()}
                  >
                    <Icon name="refresh" size={15} />
                  </button>
                </div>

                <div className="docker-panel">
                  <table className="data-table docker-table">
                    <thead>
                      <tr>
                        <th>Name</th>
                        <th>Image</th>
                        <th>State</th>
                        <th>Ports</th>
                        <th>CPU / Mem</th>
                        <th />
                      </tr>
                    </thead>
                    <tbody>
                      {filteredContainers.map((container) => {
                        const runningish =
                          container.state === "running" ||
                          container.state === "paused" ||
                          container.state === "restarting";
                        const toggle = runningish ? "stop" : "start";
                        const toggleKey = `${toggle}:${container.id}`;
                        return (
                          <tr key={container.id}>
                            <td>
                              <div className="docker-name">{container.name}</div>
                              <div className="docker-id mono">{shortId(container.id)}</div>
                            </td>
                            <td className="docker-image mono" title={container.image}>
                              {container.image}
                            </td>
                            <td>
                              <span className="proc-state">
                                <span className={`status-dot ${stateTone(container.state)}`} />
                                {container.state}
                              </span>
                              <div className="docker-state-text">{container.status}</div>
                            </td>
                            <td className="docker-ports mono" title={container.ports}>
                              {container.ports || "—"}
                            </td>
                            <td className="docker-cpu-mem">
                              <div>{container.cpu || "—"}</div>
                              <div className="docker-mem">{container.mem || ""}</div>
                            </td>
                            <td>
                              <div className="proc-actions">
                                <button
                                  type="button"
                                  className="icon-button small"
                                  title={runningish ? "Stop container" : "Start container"}
                                  disabled={busy === toggleKey}
                                  onClick={() => void containerAction(container, toggle)}
                                >
                                  {busy === toggleKey ? (
                                    <Spinner size={13} />
                                  ) : (
                                    <Icon name={runningish ? "power" : "play"} size={14} />
                                  )}
                                </button>
                                <button
                                  type="button"
                                  className="icon-button small"
                                  title="Restart container"
                                  disabled={busy === `restart:${container.id}`}
                                  onClick={() => void containerAction(container, "restart")}
                                >
                                  {busy === `restart:${container.id}` ? (
                                    <Spinner size={13} />
                                  ) : (
                                    <Icon name="refresh" size={14} />
                                  )}
                                </button>
                                <button
                                  type="button"
                                  className="icon-button small"
                                  title="Container logs"
                                  disabled={busy === `logs:${container.id}`}
                                  onClick={() => void openLogs(container)}
                                >
                                  {busy === `logs:${container.id}` ? (
                                    <Spinner size={13} />
                                  ) : (
                                    <Icon name="file" size={14} />
                                  )}
                                </button>
                                <button
                                  type="button"
                                  className="icon-button small danger"
                                  title="Remove container"
                                  onClick={() =>
                                    setRemoveTarget({
                                      kind: "container",
                                      id: container.id,
                                      label: container.name,
                                    })
                                  }
                                >
                                  <Icon name="trash" size={14} />
                                </button>
                              </div>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                  {filteredContainers.length === 0 && (
                    <div className="docker-panel-empty">
                      <Icon name="box" size={26} />
                      <span>{containers.length === 0 ? "No containers" : "No matching containers"}</span>
                    </div>
                  )}
                </div>
              </>
            )}

            {tab === "apps" && (
              <>
                <div className="docker-apps-head">
                  <div>
                    <h3>Install an app in one click</h3>
                    <p>
                      Ready-made apps run with Docker Compose in /opt/daystack-apps. They listen on
                      127.0.0.1 only, so they open through your SSH connection, or on a domain with
                      HTTPS. Start, stop, update and remove them from here.
                    </p>
                  </div>
                  <button
                    type="button"
                    className="icon-button"
                    title="Refresh"
                    onClick={() => void refresh()}
                  >
                    <Icon name="refresh" size={15} />
                  </button>
                </div>

                {appsQuery.error && <div className="form-error">{appsQuery.error}</div>}

                <div className="docker-apps-toolbar">
                  <label className="filter-search docker-filter">
                    <Icon name="search" size={14} />
                    <input
                      value={appSearch}
                      onChange={(event) => setAppSearch(event.target.value)}
                      placeholder="Search apps"
                    />
                  </label>
                </div>

                <div className="docker-app-categories">
                  {categories.map((category) => (
                    <button
                      key={category}
                      type="button"
                      className={`docker-app-category ${
                        appCategory === category ? "active" : ""
                      }`}
                      onClick={() => setAppCategory(category)}
                    >
                      {category}
                    </button>
                  ))}
                </div>

                {filteredApps.length === 0 ? (
                  <div className="docker-apps-empty">No apps match your search.</div>
                ) : (
                  <div className="docker-app-grid">
                    {filteredApps.map((app) => {
                      const installed = installedMap.get(app.id);
                      return (
                        <button
                          key={app.id}
                          type="button"
                          className={`docker-app-card ${installed ? "installed" : ""}`}
                          onClick={() => (installed ? setAppDetail(app) : setInstallApp(app))}
                        >
                          <span
                            className="docker-app-icon"
                            style={{ background: app.color }}
                            aria-hidden="true"
                          >
                            <Icon name={app.icon} size={18} />
                          </span>
                          <span className="docker-app-body">
                            <span className="docker-app-name">
                              {app.name}
                              <span className="docker-app-cat">{app.category}</span>
                              {installed && (
                                <span className={`docker-app-badge ${installed.state}`}>
                                  {installed.state === "running" ? "Running" : "Stopped"}
                                </span>
                              )}
                            </span>
                            <span className="docker-app-desc">{app.description}</span>
                          </span>
                        </button>
                      );
                    })}
                  </div>
                )}
              </>
            )}

            {tab === "images" && (
              <>
                <div className="docker-toolbar">
                  <label className="filter-search docker-filter">
                    <Icon name="search" size={14} />
                    <input
                      value={filter}
                      onChange={(event) => setFilter(event.target.value)}
                      placeholder="Filter"
                    />
                  </label>
                  <div className="ws-grow" />
                  <button
                    type="button"
                    className="icon-button"
                    title="Refresh"
                    onClick={() => void refresh()}
                  >
                    <Icon name="refresh" size={15} />
                  </button>
                </div>
                <div className="docker-panel">
                  <table className="data-table docker-table">
                    <thead>
                      <tr>
                        <th>Repository</th>
                        <th>Tag</th>
                        <th>ID</th>
                        <th>Size</th>
                        <th>Created</th>
                        <th />
                      </tr>
                    </thead>
                    <tbody>
                      {filteredImages.map((image) => (
                        <tr key={image.id}>
                          <td className="docker-image mono">{image.repository}</td>
                          <td className="mono">{image.tag}</td>
                          <td className="docker-id mono">{shortId(image.id)}</td>
                          <td className="muted">{image.size}</td>
                          <td className="docker-created">{image.created}</td>
                          <td>
                            <div className="proc-actions">
                              <button
                                type="button"
                                className="icon-button small danger"
                                title="Remove image"
                                onClick={() =>
                                  setRemoveTarget({
                                    kind: "image",
                                    id: image.id,
                                    label: imageLabel(image),
                                  })
                                }
                              >
                                <Icon name="trash" size={14} />
                              </button>
                            </div>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  {filteredImages.length === 0 && (
                    <div className="docker-panel-empty">
                      <Icon name="layers" size={26} />
                      <span>{images.length === 0 ? "No images" : "No matching images"}</span>
                    </div>
                  )}
                </div>
              </>
            )}

            {tab === "volumes" && (
              <>
                <div className="docker-toolbar">
                  <label className="filter-search docker-filter">
                    <Icon name="search" size={14} />
                    <input
                      value={filter}
                      onChange={(event) => setFilter(event.target.value)}
                      placeholder="Filter"
                    />
                  </label>
                  <div className="ws-grow" />
                  <button
                    type="button"
                    className="icon-button"
                    title="Refresh"
                    onClick={() => void refresh()}
                  >
                    <Icon name="refresh" size={15} />
                  </button>
                </div>
                <div className="docker-panel">
                  <table className="data-table docker-table">
                    <thead>
                      <tr>
                        <th>Name</th>
                        <th>Driver</th>
                        <th>Mountpoint</th>
                        <th />
                      </tr>
                    </thead>
                    <tbody>
                      {filteredVolumes.map((volume) => (
                        <tr key={volume.name}>
                          <td className="docker-name mono">{volume.name}</td>
                          <td className="muted">{volume.driver}</td>
                          <td className="docker-mount mono" title={volume.mountpoint}>
                            {volume.mountpoint || "—"}
                          </td>
                          <td>
                            <div className="proc-actions">
                              <button
                                type="button"
                                className="icon-button small danger"
                                title="Remove volume"
                                onClick={() =>
                                  setRemoveTarget({
                                    kind: "volume",
                                    id: volume.name,
                                    label: volume.name,
                                  })
                                }
                              >
                                <Icon name="trash" size={14} />
                              </button>
                            </div>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  {filteredVolumes.length === 0 && (
                    <div className="docker-panel-empty">
                      <Icon name="database" size={26} />
                      <span>{volumes.length === 0 ? "No volumes" : "No matching volumes"}</span>
                    </div>
                  )}
                </div>
              </>
            )}

            {tab === "networks" && (
              <>
                <div className="docker-toolbar">
                  <label className="filter-search docker-filter">
                    <Icon name="search" size={14} />
                    <input
                      value={filter}
                      onChange={(event) => setFilter(event.target.value)}
                      placeholder="Filter"
                    />
                  </label>
                  <div className="ws-grow" />
                  <button
                    type="button"
                    className="btn secondary small"
                    onClick={() => setNetworkOpen(true)}
                  >
                    <Icon name="plus" size={13} /> Create network
                  </button>
                  <button
                    type="button"
                    className="icon-button"
                    title="Refresh"
                    onClick={() => void refresh()}
                  >
                    <Icon name="refresh" size={15} />
                  </button>
                </div>
                <div className="docker-panel">
                  <table className="data-table docker-table">
                    <thead>
                      <tr>
                        <th>Name</th>
                        <th>Driver</th>
                        <th>Scope</th>
                        <th>ID</th>
                        <th />
                      </tr>
                    </thead>
                    <tbody>
                      {filteredNetworks.map((network) => (
                        <tr key={network.id}>
                          <td className="docker-name mono">{network.name}</td>
                          <td className="muted">{network.driver}</td>
                          <td className="muted">{network.scope}</td>
                          <td className="docker-id mono">{shortId(network.id)}</td>
                          <td className="docker-row-action">
                            <button
                              type="button"
                              className="docker-inspect-link"
                              disabled={busy === `inspect:${network.name}`}
                              onClick={() => void inspect(network)}
                            >
                              {busy === `inspect:${network.name}` ? <Spinner size={12} /> : "Inspect"}
                            </button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  {filteredNetworks.length === 0 && (
                    <div className="docker-panel-empty">
                      <Icon name="network" size={26} />
                      <span>{networks.length === 0 ? "No networks" : "No matching networks"}</span>
                    </div>
                  )}
                </div>
              </>
            )}

            {tab === "system" && (
              <>
                <div className="docker-panel">
                  <div className="docker-panel-head">
                    <h3>Disk usage</h3>
                    <button
                      type="button"
                      className="icon-button"
                      title="Refresh"
                      onClick={() => void refresh()}
                    >
                      <Icon name="refresh" size={15} />
                    </button>
                  </div>
                  <table className="data-table docker-table">
                    <thead>
                      <tr>
                        <th>Type</th>
                        <th>Total</th>
                        <th>Active</th>
                        <th>Size</th>
                        <th>Reclaimable</th>
                      </tr>
                    </thead>
                    <tbody>
                      {diskUsage.map((row) => (
                        <tr key={row.type}>
                          <td>{row.type}</td>
                          <td className="muted">{row.total}</td>
                          <td className="muted">{row.active}</td>
                          <td className="muted">{row.size}</td>
                          <td className="muted">{row.reclaimable}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  {diskUsage.length === 0 && (
                    <div className="docker-panel-empty">
                      <Icon name="disk" size={26} />
                      <span>No disk usage reported</span>
                    </div>
                  )}
                </div>

                <h3 className="docker-section-title">Prune</h3>
                <div className="docker-prune-grid">
                  {PRUNE_CARDS.map((card) => (
                    <div
                      key={card.id}
                      className={`docker-prune-card ${card.danger ? "danger" : ""}`}
                    >
                      <div className="docker-prune-main">
                        <div className="docker-prune-title">{card.title}</div>
                        <p className="docker-prune-desc">{card.description}</p>
                        <code className="docker-prune-command">{card.command}</code>
                      </div>
                      <button
                        type="button"
                        className={`btn ${card.danger ? "danger" : "secondary"} small`}
                        disabled={busy === "prune"}
                        onClick={() => setPruneTarget(card)}
                      >
                        <Icon name="trash" size={13} /> Prune
                      </button>
                    </div>
                  ))}
                </div>

                <h3 className="docker-section-title">Uninstall</h3>
                <div className="docker-prune-card danger">
                  <div className="docker-prune-main">
                    <div className="docker-prune-title">Remove Docker</div>
                    <p className="docker-prune-desc">
                      Uninstall Docker Engine and delete local containers, images, volumes and
                      networks.
                    </p>
                  </div>
                  <button
                    type="button"
                    className="btn danger small"
                    disabled={busy === "uninstall"}
                    onClick={() => setConfirmUninstall(true)}
                  >
                    {busy === "uninstall" ? <Spinner size={13} /> : <Icon name="trash" size={13} />}
                    Remove Docker
                  </button>
                </div>
              </>
            )}
          </div>
        </>
      )}

      {runOpen && (
        <RunContainerForm
          busy={busy === "run"}
          onClose={() => setRunOpen(false)}
          onSubmit={async (input) => {
            const ok = await runContainer(input);
            if (ok) setRunOpen(false);
            return ok;
          }}
        />
      )}

      {pullOpen && (
        <PullImageForm
          busy={busy === "pull"}
          onClose={() => setPullOpen(false)}
          onSubmit={async (input) => {
            const ok = await pullImage(input);
            if (ok) setPullOpen(false);
            return ok;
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

      {installApp && (
        <InstallAppModal
          app={installApp}
          busy={busy === `install-app:${installApp.id}`}
          onClose={() => setInstallApp(null)}
          onSubmit={(port) => installSelectedApp(installApp, port)}
        />
      )}

      {appDetail && (
        <Modal
          title={appDetail.name}
          onClose={() => setAppDetail(null)}
          wide
          footer={
            <>
              <button
                type="button"
                className="btn secondary"
                onClick={() => setAppDetail(null)}
              >
                Close
              </button>
              <div className="ws-grow" />
              <button
                type="button"
                className="btn secondary"
                disabled={busy === `app-logs:${appDetail.id}`}
                onClick={() => void appLogs(appDetail)}
              >
                {busy === `app-logs:${appDetail.id}` ? <Spinner size={13} /> : <Icon name="file" size={13} />}
                Logs
              </button>
              <button
                type="button"
                className="btn secondary"
                disabled={busy === `apps-update:${appDetail.id}`}
                onClick={() => void appAction(appDetail, "apps-update")}
              >
                {busy === `apps-update:${appDetail.id}` ? <Spinner size={13} /> : <Icon name="refresh" size={13} />}
                Update
              </button>
              {detailRecord?.state === "running" ? (
                <button
                  type="button"
                  className="btn secondary"
                  disabled={busy === `apps-stop:${appDetail.id}`}
                  onClick={() => void appAction(appDetail, "apps-stop")}
                >
                  {busy === `apps-stop:${appDetail.id}` ? <Spinner size={13} /> : <Icon name="power" size={13} />}
                  Stop
                </button>
              ) : (
                <button
                  type="button"
                  className="btn primary"
                  disabled={busy === `apps-start:${appDetail.id}`}
                  onClick={() => void appAction(appDetail, "apps-start")}
                >
                  {busy === `apps-start:${appDetail.id}` ? <Spinner size={13} /> : <Icon name="play" size={13} />}
                  Start
                </button>
              )}
              <button
                type="button"
                className="btn danger"
                onClick={() => setUninstallApp(appDetail)}
              >
                <Icon name="trash" size={13} /> Uninstall
              </button>
            </>
          }
        >
          <div className="docker-app-detail">
            <div className="docker-app-detail-head">
              <span
                className="docker-app-icon large"
                style={{ background: appDetail.color }}
                aria-hidden="true"
              >
                <Icon name={appDetail.icon} size={24} />
              </span>
              <div>
                <div className="docker-app-detail-name">
                  {appDetail.name}
                  <span className="docker-app-cat">{appDetail.category}</span>
                </div>
                <p className="docker-app-desc">{appDetail.description}</p>
              </div>
            </div>
            <div className="docker-app-meta">
              <div>
                <span className="text-faint">Status</span>
                <span className="docker-app-state">
                  <span
                    className={`status-dot ${
                      detailRecord?.state === "running"
                        ? ""
                        : detailRecord
                          ? "off"
                          : "warn"
                    }`}
                  />
                  {detailRecord?.state === "running"
                    ? "Running"
                    : detailRecord
                      ? "Stopped"
                      : "Not installed"}
                </span>
              </div>
              <div>
                <span className="text-faint">Address</span>
                <span className="docker-app-url mono">
                  http://127.0.0.1:{detailRecord?.port ?? appDetail.port}
                  <button
                    type="button"
                    className="icon-button small"
                    title="Copy address"
                    onClick={() => {
                      const url = `http://127.0.0.1:${detailRecord?.port ?? appDetail.port}`;
                      void navigator.clipboard
                        ?.writeText(url)
                        .then(() => toast("Address copied"))
                        .catch(() => toast("Could not copy the address", { tone: "error" }));
                    }}
                  >
                    <Icon name="copy" size={13} />
                  </button>
                </span>
              </div>
            </div>
          </div>
        </Modal>
      )}

      {inspectNetwork && (
        <Modal
          title={`Network · ${inspectNetwork.network.name}`}
          onClose={() => setInspectNetwork(null)}
          wide
          footer={
            <>
              <button
                type="button"
                className="btn secondary"
                onClick={() => setInspectNetwork(null)}
              >
                Close
              </button>
              {!["bridge", "host", "none"].includes(inspectNetwork.network.name) && (
                <button
                  type="button"
                  className="btn danger"
                  onClick={() => {
                    const network = inspectNetwork.network;
                    setInspectNetwork(null);
                    setRemoveTarget({ kind: "network", id: network.name, label: network.name });
                  }}
                >
                  <Icon name="trash" size={13} /> Remove network
                </button>
              )}
            </>
          }
        >
          <pre className="code-block ws-log">{inspectNetwork.text}</pre>
        </Modal>
      )}

      {networkOpen && (
        <CreateNetworkModal
          busy={busy === "network-create"}
          onClose={() => setNetworkOpen(false)}
          onSubmit={createNetwork}
        />
      )}

      {pruneTarget && (
        <ConfirmDialog
          title={`${pruneTarget.title}?`}
          message={pruneTarget.description}
          warning={
            pruneTarget.danger
              ? "This permanently removes all unused images, containers, networks and volumes."
              : undefined
          }
          confirmLabel="Prune"
          danger={pruneTarget.danger}
          onConfirm={async () => {
            await prune(pruneTarget);
            setPruneTarget(null);
          }}
          onClose={() => setPruneTarget(null)}
        />
      )}

      {uninstallApp && (
        <ConfirmDialog
          title={`Uninstall ${uninstallApp.name}?`}
          message={`Stop ${uninstallApp.name} and delete its containers.`}
          warning="App data in Docker volumes is also deleted. Back up anything you need first."
          confirmLabel="Uninstall"
          danger
          onConfirm={async () => {
            await dockerAction(
              `apps-uninstall:${uninstallApp.id}`,
              { action: "apps-uninstall", app: uninstallApp.id },
              `${uninstallApp.name} removed`,
            );
            setAppDetail(null);
            setUninstallApp(null);
          }}
          onClose={() => setUninstallApp(null)}
        />
      )}

      {confirmStop && (
        <ConfirmDialog
          title="Stop Docker?"
          message="Every running container stops until Docker is started again."
          confirmLabel="Stop Docker"
          danger
          onConfirm={async () => {
            await daemon("daemon-stop");
            setConfirmStop(false);
          }}
          onClose={() => setConfirmStop(false)}
        />
      )}

      {confirmUninstall && (
        <ConfirmDialog
          title="Remove Docker?"
          message="Uninstall Docker Engine from this server."
          warning="Containers, images, volumes, networks and /var/lib/docker data are permanently deleted."
          confirmLabel="Remove Docker"
          danger
          onConfirm={async () => {
            await uninstallDocker();
            setConfirmUninstall(false);
          }}
          onClose={() => setConfirmUninstall(false)}
        />
      )}

      {removeTarget && (
        <ConfirmDialog
          title={`Remove ${removeTarget.kind}?`}
          message={`Remove “${removeTarget.label}”?`}
          warning={
            removeTarget.kind === "container"
              ? "The container is stopped and deleted. Named volumes are kept."
              : removeTarget.kind === "volume"
                ? "Data stored in this volume is deleted permanently."
                : undefined
          }
          confirmLabel={`Remove ${removeTarget.kind}`}
          danger
          onConfirm={async () => {
            await removeItem(removeTarget);
            setRemoveTarget(null);
          }}
          onClose={() => setRemoveTarget(null)}
        />
      )}
    </div>
  );
}

function InstallAppModal(props: {
  app: DockerApp;
  busy: boolean;
  onClose: () => void;
  onSubmit: (port: number) => Promise<boolean>;
}) {
  const [port, setPort] = useState(String(props.app.port));
  const [error, setError] = useState("");

  async function submit(event: FormEvent) {
    event.preventDefault();
    const value = Number(port);
    setError("");
    if (!Number.isInteger(value) || value < 1 || value > 65535) {
      setError("Enter a port between 1 and 65535.");
      return;
    }
    await props.onSubmit(value);
  }

  return (
    <Modal
      title={`Install ${props.app.name}`}
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={props.busy}>
            Cancel
          </button>
          <button type="submit" form="docker-app-install" className="btn primary" disabled={props.busy}>
            {props.busy && <Spinner size={13} />}
            Install {props.app.name}
          </button>
        </>
      }
    >
      <form id="docker-app-install" className="form-grid" onSubmit={(event) => void submit(event)}>
        <div className="docker-app-install-head">
          <span
            className="docker-app-icon large"
            style={{ background: props.app.color }}
            aria-hidden="true"
          >
            <Icon name={props.app.icon} size={24} />
          </span>
          <div>
            <div className="docker-app-detail-name">
              {props.app.name}
              <span className="docker-app-cat">{props.app.category}</span>
            </div>
            <p className="docker-app-desc">{props.app.description}</p>
          </div>
        </div>
        <label className="field">
          <span>Local port</span>
          <input
            autoFocus
            inputMode="numeric"
            value={port}
            onChange={(event) => setPort(event.target.value)}
            placeholder={String(props.app.port)}
          />
          <small className="form-note">
            Listens on 127.0.0.1:{port || "…"} only. Open it through SSH or a domain with HTTPS.
          </small>
        </label>
        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}

function CreateNetworkModal(props: {
  busy: boolean;
  onClose: () => void;
  onSubmit: (input: { name: string; driver: string }) => Promise<boolean>;
}) {
  const [name, setName] = useState("");
  const [driver, setDriver] = useState("bridge");
  const [error, setError] = useState("");

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError("");
    const trimmed = name.trim();
    if (!NETWORK_RE.test(trimmed)) {
      setError("Use letters, numbers, dots, dashes or underscores.");
      return;
    }
    await props.onSubmit({ name: trimmed, driver });
  }

  return (
    <Modal
      title="Create network"
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={props.busy}>
            Cancel
          </button>
          <button type="submit" form="docker-network-form" className="btn primary" disabled={props.busy}>
            {props.busy && <Spinner size={13} />}
            Create network
          </button>
        </>
      }
    >
      <form id="docker-network-form" className="form-grid" onSubmit={(event) => void submit(event)}>
        <label className="field">
          <span>Name</span>
          <input
            autoFocus
            value={name}
            onChange={(event) => setName(event.target.value)}
            placeholder="apps"
            spellCheck={false}
          />
        </label>
        <label className="field">
          <span>Driver</span>
          <select value={driver} onChange={(event) => setDriver(event.target.value)}>
            <option value="bridge">bridge</option>
            <option value="overlay">overlay</option>
            <option value="macvlan">macvlan</option>
            <option value="ipvlan">ipvlan</option>
          </select>
        </label>
        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}

function RunContainerForm(props: {
  busy: boolean;
  onClose: () => void;
  onSubmit: (input: DockerActionInput) => Promise<boolean>;
}) {
  const [image, setImage] = useState("nginx:latest");
  const [name, setName] = useState("");
  const [ports, setPorts] = useState("");
  const [env, setEnv] = useState("");
  const [command, setCommand] = useState("");
  const [restart, setRestart] = useState("unless-stopped");
  const [error, setError] = useState("");

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    const trimmedImage = image.trim();
    if (!trimmedImage) {
      setError("Image is required, for example nginx:latest.");
      return;
    }
    const trimmedPorts = ports.replace(/\s+/g, "");
    if (trimmedPorts && !PORTS_RE.test(trimmedPorts)) {
      setError("Ports use host:container pairs, for example 8080:80.");
      return;
    }
    const envLines = env
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter(Boolean);
    for (const line of envLines) {
      if (!ENV_RE.test(line)) {
        setError("Environment variables use KEY=value, one per line.");
        return;
      }
    }
    await props.onSubmit({
      action: "run",
      image: trimmedImage,
      name: name.trim(),
      ports: trimmedPorts,
      env: envLines.join("\n"),
      command: command.trim(),
      restart,
    });
  }

  return (
    <Modal
      title="Run container"
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={props.busy}>
            Cancel
          </button>
          <button type="submit" form="docker-run-form" className="btn primary" disabled={props.busy}>
            {props.busy && <Spinner size={13} />}
            Run container
          </button>
        </>
      }
    >
      <form id="docker-run-form" className="form-grid" onSubmit={(e) => void submit(e)}>
        <label className="field">
          <span>Image</span>
          <input
            autoFocus
            value={image}
            onChange={(e) => setImage(e.target.value)}
            placeholder="nginx:latest"
            spellCheck={false}
          />
        </label>

        <div className="form-row">
          <label className="field">
            <span>Container name</span>
            <input value={name} onChange={(e) => setName(e.target.value)} placeholder="optional" />
          </label>
          <label className="field">
            <span>Ports</span>
            <input
              value={ports}
              onChange={(e) => setPorts(e.target.value)}
              placeholder="8080:80, 8443:443"
              spellCheck={false}
            />
          </label>
        </div>

        <label className="field">
          <span>Environment</span>
          <textarea
            className="docker-env-input"
            value={env}
            onChange={(e) => setEnv(e.target.value)}
            placeholder={"KEY=value\nANOTHER=value"}
            spellCheck={false}
          />
        </label>

        <div className="form-row">
          <label className="field">
            <span>Command</span>
            <input
              value={command}
              onChange={(e) => setCommand(e.target.value)}
              placeholder="optional"
              spellCheck={false}
            />
          </label>
          <label className="field">
            <span>Restart policy</span>
            <select value={restart} onChange={(e) => setRestart(e.target.value)}>
              <option value="no">No</option>
              <option value="unless-stopped">Unless stopped</option>
              <option value="always">Always</option>
              <option value="on-failure">On failure</option>
            </select>
          </label>
        </div>

        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}

function PullImageForm(props: {
  busy: boolean;
  onClose: () => void;
  onSubmit: (input: DockerActionInput) => Promise<boolean>;
}) {
  const [image, setImage] = useState("");
  const [error, setError] = useState("");

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    const trimmed = image.trim();
    if (!trimmed) {
      setError("Enter an image reference, for example nginx:latest.");
      return;
    }
    await props.onSubmit({ action: "pull", image: trimmed });
  }

  return (
    <Modal
      title="Pull image"
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={props.busy}>
            Cancel
          </button>
          <button type="submit" form="docker-pull-form" className="btn primary" disabled={props.busy}>
            {props.busy && <Spinner size={13} />}
            Pull image
          </button>
        </>
      }
    >
      <form id="docker-pull-form" className="form-grid" onSubmit={(e) => void submit(e)}>
        <label className="field">
          <span>Image</span>
          <input
            autoFocus
            value={image}
            onChange={(e) => setImage(e.target.value)}
            placeholder="nginx:latest"
            spellCheck={false}
          />
          <small className="form-note">Use registry/repository:tag, for example ghcr.io/acme/web:2.</small>
        </label>
        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}

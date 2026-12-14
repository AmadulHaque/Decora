import { useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../../lib/api";
import { toast } from "../../lib/toast";
import type {
  DockerActionInput,
  DockerContainer,
  DockerImage,
  DockerNetwork,
  DockerStatus,
  DockerVolume,
} from "../../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";
import { useCachedQuery } from "../../lib/cache";

type Tab = "containers" | "images" | "volumes" | "networks";
type RemoveKind = "container" | "image" | "volume" | "network";

interface RemoveTarget {
  kind: RemoveKind;
  id: string;
  label: string;
}

const EMPTY_CONTAINERS: DockerContainer[] = [];
const EMPTY_IMAGES: DockerImage[] = [];
const EMPTY_VOLUMES: DockerVolume[] = [];
const EMPTY_NETWORKS: DockerNetwork[] = [];

const PORTS_RE = /^\d{1,5}:\d{1,5}(\/(tcp|udp))?(,\d{1,5}:\d{1,5}(\/(tcp|udp))?)*$/;
const ENV_RE = /^[A-Za-z_][A-Za-z0-9_]*=.+$/;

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

function shortCreated(value: string): string {
  if (!value) return "—";
  return value.replace(" +0000 UTC", "").slice(0, 16);
}

export default function ServerDocker(props: { serverId: string; reloadKey?: number }) {
  const query = useCachedQuery<DockerStatus>(
    `server:${props.serverId}:docker`,
    () => api.dockerStatus(props.serverId),
    props.reloadKey ?? 0,
  );
  const status = query.data;
  const loading = query.loading;
  const error = query.error;
  const [tab, setTab] = useState<Tab>("containers");
  const [busy, setBusy] = useState("");
  const [runOpen, setRunOpen] = useState(false);
  const [pullOpen, setPullOpen] = useState(false);
  const [viewer, setViewer] = useState<{ title: string; text: string } | null>(null);
  const [removeTarget, setRemoveTarget] = useState<RemoveTarget | null>(null);
  const [confirmStop, setConfirmStop] = useState(false);

  const containers = status?.containers ?? EMPTY_CONTAINERS;
  const images = status?.images ?? EMPTY_IMAGES;
  const volumes = status?.volumes ?? EMPTY_VOLUMES;
  const networks = status?.networks ?? EMPTY_NETWORKS;

  async function installDocker() {
    setBusy("install");
    try {
      const result = await api.dockerAction(props.serverId, { action: "install" });
      toast(result.message || "Docker installed");
      await query.revalidate();
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function daemon(action: "daemon-start" | "daemon-restart" | "daemon-stop") {
    setBusy(action);
    try {
      const result = await api.dockerAction(props.serverId, { action });
      toast(result.message || "Done");
      await query.revalidate();
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function containerAction(
    container: DockerContainer,
    action: "start" | "stop" | "restart",
  ) {
    const key = `${action}:${container.id}`;
    setBusy(key);
    try {
      const result = await api.dockerAction(props.serverId, {
        action,
        id: container.id,
      });
      toast(result.message || "Done");
      await query.revalidate();
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function openLogs(container: DockerContainer) {
    const key = `logs:${container.id}`;
    setBusy(key);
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
    const result = await api.dockerAction(props.serverId, { action, id: target.id });
    toast(result.message || "Removed");
    await query.revalidate();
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
        <div className="form-error">{error === "backend_unavailable" ? "Backend unavailable." : error}</div>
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

  return (
    <div className="docker-page">
      {error && <div className="form-error">{error}</div>}

      <section className="docker-status">
        <span className={`docker-status-icon ${active ? "on" : "off"}`}>
          <Icon name="docker" size={20} />
        </span>
        <div className="docker-status-main">
          <div className="docker-status-title">
            {active ? "Docker is running" : "Docker is not running"}
          </div>
          <div className="docker-status-sub">
            {status.version || "Docker Engine"}
            {active
              ? ` · ${containers.length} ${containers.length === 1 ? "container" : "containers"} · ${images.length} ${images.length === 1 ? "image" : "images"}`
              : ""}
          </div>
          {!active && (
            <div className="docker-status-sub">
              Start the daemon to manage containers, images, volumes and networks.
            </div>
          )}
        </div>
        <div className="docker-status-actions">
          {active ? (
            <>
              <button
                className="btn secondary small"
                disabled={busy === "daemon-restart"}
                onClick={() => void daemon("daemon-restart")}
              >
                {busy === "daemon-restart" ? <Spinner size={12} /> : <Icon name="refresh" size={13} />}
                Restart Docker
              </button>
              <button
                className="btn danger small"
                disabled={busy === "daemon-stop"}
                onClick={() => setConfirmStop(true)}
              >
                <Icon name="power" size={13} /> Stop Docker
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
      </section>

      {!active ? (
        <EmptyState
          title="Docker daemon is not running"
          hint="Start Docker to list and manage containers and images."
          mark={<Icon name="docker" size={20} />}
          action={
            <button
              className="btn primary"
              disabled={busy === "daemon-start"}
              onClick={() => void daemon("daemon-start")}
            >
              <Icon name="play" size={13} /> Start Docker
            </button>
          }
        />
      ) : (
        <>
          <div className="docker-tabs">
            <div className="segmented" role="group" aria-label="Docker resources">
              <button
                type="button"
                className={tab === "containers" ? "active" : ""}
                onClick={() => setTab("containers")}
              >
                <Icon name="docker" size={13} /> Containers
                <span className="svc-tab-count">{containers.length}</span>
              </button>
              <button
                type="button"
                className={tab === "images" ? "active" : ""}
                onClick={() => setTab("images")}
              >
                <Icon name="layers" size={13} /> Images
                <span className="svc-tab-count">{images.length}</span>
              </button>
              <button
                type="button"
                className={tab === "volumes" ? "active" : ""}
                onClick={() => setTab("volumes")}
              >
                <Icon name="database" size={13} /> Volumes
                <span className="svc-tab-count">{volumes.length}</span>
              </button>
              <button
                type="button"
                className={tab === "networks" ? "active" : ""}
                onClick={() => setTab("networks")}
              >
                <Icon name="network" size={13} /> Networks
                <span className="svc-tab-count">{networks.length}</span>
              </button>
            </div>
            <div className="ws-grow" />
            {tab === "containers" && (
              <button className="btn primary small" onClick={() => setRunOpen(true)}>
                <Icon name="plus" size={13} /> Run container
              </button>
            )}
            {tab === "images" && (
              <button className="btn primary small" onClick={() => setPullOpen(true)}>
                <Icon name="download" size={13} /> Pull image
              </button>
            )}
          </div>

          {tab === "containers" &&
            (containers.length === 0 ? (
              <EmptyState
                title="No containers"
                hint="Run a container from an image. It keeps running in the background."
                mark={<Icon name="docker" size={20} />}
                action={
                  <button className="btn primary" onClick={() => setRunOpen(true)}>
                    <Icon name="plus" size={13} /> Run container
                  </button>
                }
              />
            ) : (
              <div className="card flush docker-table-card">
                <table className="data-table docker-table">
                  <thead>
                    <tr>
                      <th>Name</th>
                      <th>Image</th>
                      <th>State</th>
                      <th>Ports</th>
                      <th>Created</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {containers.map((container) => {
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
                          <div className="docker-id mono">{container.id.slice(0, 12)}</div>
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
                        <td className="docker-created" title={container.createdAt}>
                          {shortCreated(container.createdAt)}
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
              </div>
            ))}

          {tab === "images" &&
            (images.length === 0 ? (
              <EmptyState
                title="No images"
                hint="Pull an image from a registry to run containers from it."
                mark={<Icon name="layers" size={20} />}
                action={
                  <button className="btn primary" onClick={() => setPullOpen(true)}>
                    <Icon name="download" size={13} /> Pull image
                  </button>
                }
              />
            ) : (
              <div className="card flush docker-table-card">
                <table className="data-table docker-table">
                  <thead>
                    <tr>
                      <th>Repository</th>
                      <th>Image ID</th>
                      <th>Size</th>
                      <th>Created</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {images.map((image) => (
                      <tr key={image.id}>
                        <td className="docker-image mono">{imageLabel(image)}</td>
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
              </div>
            ))}

          {tab === "volumes" &&
            (volumes.length === 0 ? (
              <EmptyState
                title="No volumes"
                hint="Named volumes appear here when containers create or mount them."
                mark={<Icon name="database" size={20} />}
              />
            ) : (
              <div className="card flush docker-table-card">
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
                    {volumes.map((volume) => (
                      <tr key={volume.name}>
                        <td className="docker-name mono">{volume.name}</td>
                        <td>
                          <span className="proc-boot">{volume.driver}</span>
                        </td>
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
              </div>
            ))}

          {tab === "networks" &&
            (networks.length === 0 ? (
              <EmptyState
                title="No networks"
                hint="Docker creates the default bridge, host and none networks automatically."
                mark={<Icon name="network" size={20} />}
              />
            ) : (
              <div className="card flush docker-table-card">
                <table className="data-table docker-table">
                  <thead>
                    <tr>
                      <th>Name</th>
                      <th>Driver</th>
                      <th>Scope</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {networks.map((network) => {
                      const builtIn = ["bridge", "host", "none"].includes(network.name);
                      return (
                        <tr key={network.id}>
                          <td className="docker-name mono">{network.name}</td>
                          <td>
                            <span className="proc-boot">{network.driver}</span>
                          </td>
                          <td className="muted">{network.scope}</td>
                          <td>
                            <div className="proc-actions">
                              <button
                                type="button"
                                className="icon-button small danger"
                                title={builtIn ? "Default networks cannot be removed" : "Remove network"}
                                disabled={builtIn}
                                onClick={() =>
                                  setRemoveTarget({
                                    kind: "network",
                                    id: network.name,
                                    label: network.name,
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
              </div>
            ))}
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

      {confirmStop && (
        <ConfirmDialog
          title="Stop Docker?"
          message="Every running container stops until Docker is started again."
          confirmLabel="Stop Docker"
          danger
          onConfirm={async () => {
            const result = await api.dockerAction(props.serverId, { action: "daemon-stop" });
            toast(result.message || "Docker stopped");
            await query.revalidate();
          }}
          onClose={() => setConfirmStop(false)}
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
          onConfirm={() => removeItem(removeTarget)}
          onClose={() => setRemoveTarget(null)}
        />
      )}
    </div>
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

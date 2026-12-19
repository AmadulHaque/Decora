import { useCallback, useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import { toast } from "../../lib/toast";
import type {
  WebServerAddSiteInput,
  WebServerInfo,
  WebServerSite,
  WebServerStatus,
} from "../../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";
import { useCachedQuery } from "../../lib/cache";
import { BrandIcon } from "./deploy/brandIcons";

function isPythonServer(server: WebServerInfo): boolean {
  return server.kind === "python" || server.name === "uvicorn" || server.name === "gunicorn";
}

function ServerMark({ server, size = 20 }: { server: WebServerInfo; size?: number }) {
  if (isPythonServer(server)) {
    return <BrandIcon id="python" size={size} />;
  }
  return <Icon name="globe" size={size} />;
}

type SiteKind = "static" | "php" | "proxy";

const KIND_OPTIONS: { id: SiteKind; label: string; hint: string; icon: string }[] = [
  { id: "static", label: "Static files", hint: "HTML, CSS and JS from a folder", icon: "file" },
  { id: "php", label: "PHP", hint: "WordPress, Laravel, any PHP app", icon: "code" },
  { id: "proxy", label: "Reverse proxy", hint: "Node, Python, Docker or any app on a port", icon: "network" },
];

function siteTitle(site: WebServerSite): string {
  if (site.default) return site.domains[0] || "Default site";
  if (site.domains.length > 0) return site.domains[0];
  return site.name;
}

function kindLabel(kind: string): string {
  if (kind === "proxy") return "Proxy";
  if (kind === "php") return "PHP";
  return "Static";
}

function kindIcon(kind: string): string {
  if (kind === "proxy") return "network";
  if (kind === "php") return "code";
  return "file";
}

function normalizeKind(kind: string): SiteKind {
  if (kind === "proxy" || kind === "php") return kind;
  return "static";
}

async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text);
    toast("Copied to clipboard");
  } catch {
    toast("Could not copy", { tone: "error" });
  }
}

export default function ServerWebServer(props: { serverId: string; reloadKey?: number }) {
  const [tab, setTab] = useState<"servers" | "sites" | "ports">("servers");
  const [busy, setBusy] = useState("");
  const [siteEditor, setSiteEditor] = useState<{ site: WebServerSite | null } | null>(null);
  const [logs, setLogs] = useState<{
    name: string;
    kind: "access" | "error";
    label: string;
  } | null>(null);
  const [configOpen, setConfigOpen] = useState(false);
  const [removeSite, setRemoveSite] = useState<WebServerSite | null>(null);
  const [uninstall, setUninstall] = useState<WebServerInfo | null>(null);
  const [configure, setConfigure] = useState<WebServerInfo | null>(null);

  const query = useCachedQuery<WebServerStatus>(
    `server:${props.serverId}:web`,
    () => api.webServerStatus(props.serverId),
    props.reloadKey ?? 0,
  );
  const status = query.data ?? null;
  const loading = query.loading;
  const error = query.error;
  const load = query.revalidate;

  const act = useCallback(
    async (name: string, action: string) => {
      const key = `${name}:${action}`;
      setBusy(key);
      try {
        const result = await api.webServerAction(props.serverId, action, name);
        toast(result.message || "Done");
        await load();
      } catch (e) {
        toast(errorMessage(e), { tone: "error" });
      } finally {
        setBusy("");
      }
    },
    [props.serverId, load],
  );

  const nginx = status?.installed.find((server) => server.name === "nginx");
  const installed = status?.installed ?? [];
  const sites = status?.sites ?? [];
  const ports = status?.ports ?? [];
  const available = status?.available ?? [];
  const configFiles = status?.configFiles ?? [];
  const activeInstalled = installed.filter((server) => server.active).length;
  const httpsSites = sites.filter((site) => site.https).length;
  const WEB_SERVER_ORDER = ["nginx", "apache2", "httpd", "caddy", "openlitespeed", "lighttpd"];
  const orderOf = (name: string) => {
    const index = WEB_SERVER_ORDER.indexOf(name);
    return index === -1 ? 999 : index;
  };
  const installedServers = [...installed].sort((a, b) => orderOf(a.name) - orderOf(b.name));
  const installedNames = new Set(installed.map((server) => server.name));
  const availableServers = available
    .filter((server) => !installedNames.has(server.name))
    .sort((a, b) => orderOf(a.name) - orderOf(b.name));
  const availableCount = availableServers.length;
  const prerequisites = status?.prerequisites ?? [];
  const blockingPrereqs = prerequisites.filter(
    (prerequisite) =>
      prerequisite.status === "missing" &&
      prerequisite.key !== "php_fpm" &&
      prerequisite.key !== "python" &&
      prerequisite.key !== "pip",
  );
  const phpFpmMissing = prerequisites.some(
    (prerequisite) => prerequisite.key === "php_fpm" && prerequisite.status === "missing",
  );
  const pythonMissing = prerequisites.filter(
    (prerequisite) =>
      (prerequisite.key === "python" || prerequisite.key === "pip") && prerequisite.status === "missing",
  );
  const actionsBlocked = blockingPrereqs.length > 0;
  const blockedReason = actionsBlocked
    ? blockingPrereqs.map((prerequisite) => prerequisite.detail || `${prerequisite.label} is missing.`).join(" ")
    : "";
  const pythonBlockedReason = pythonMissing
    .map((prerequisite) => prerequisite.detail || `${prerequisite.label} is missing.`)
    .join(" ");
  const serverBlockedReason = (server: WebServerInfo) =>
    actionsBlocked ? blockedReason : isPythonServer(server) && pythonMissing.length > 0 ? pythonBlockedReason : ""
  const primaryServer = installedServers.find((server) => server.active) ?? installedServers[0];
  const prerequisiteStatusLabel = (value: string) =>
    value === "missing" ? "Missing" : value === "warning" ? "Fallback" : "Ready";
  const prerequisiteDot = (value: string) =>
    value === "missing" ? "error" : value === "warning" ? "warn" : "";
  const installBlockedReason = (server: WebServerInfo) => {
    if (actionsBlocked) return blockedReason;
    if (isPythonServer(server) && pythonMissing.length > 0) return pythonBlockedReason;
    if (server.packageStatus === "missing") {
      return (
        server.packageDetail ||
        `${server.package || server.label} is not available in the configured package sources.`
      );
    }
    return "";
  };

  if (loading && !status) {
    return (
      <div className="ws-page">
        <div className="ws-loading">
          <Spinner size={18} /> Reading web servers…
        </div>
      </div>
    );
  }

  if (error && !status) {
    return (
      <div className="ws-page">
        <div className="ws-panel">
          <div className="form-error">{error === "backend_unavailable" ? "Backend unavailable." : error}</div>
          <button className="btn secondary" style={{ marginTop: 12 }} onClick={() => void load()}>
            <Icon name="refresh" size={14} /> Retry
          </button>
        </div>
      </div>
    );
  }

  function renderAction(
    server: WebServerInfo,
    action: string,
    label: string,
    options: { icon?: string; danger?: boolean; key?: string; ghost?: boolean } = {},
  ) {
    const key = options.key ?? `${server.name}:${action}`;
    const isBusy = busy === key;
    const serverBlocked = serverBlockedReason(server);
    return (
      <button
        key={key}
        type="button"
        className={`btn ${options.danger ? "danger" : options.ghost ? "ghost" : "secondary"} small`}
        disabled={isBusy || Boolean(serverBlocked)}
        title={serverBlocked ? `Unavailable: ${serverBlocked}` : undefined}
        onClick={() => void act(server.name, action)}
      >
        {isBusy ? <Spinner size={12} /> : options.icon ? <Icon name={options.icon} size={13} /> : null}
        {label}
      </button>
    );
  }

  return (
    <div className="ws-page wsp-page">
      {error && status && <div className="form-error">{error}</div>}

      <section className="wsp-hero">
        <div className="wsp-hero-top">
          <div className="wsp-hero-id">
            <span className="wsp-hero-mark" aria-hidden="true">
              <Icon name="globe" size={23} />
            </span>
            <div className="wsp-hero-text">
              <div className="wsp-hero-title-row">
                <h2>Web server</h2>
                {primaryServer ? (
                  <span className="wsp-chip">
                    <span className={`status-dot ${primaryServer.active ? "" : "off"}`} />
                    {primaryServer.label} {primaryServer.active ? "running" : "stopped"}
                  </span>
                ) : (
                  <span className="wsp-chip">
                    <span className="status-dot off" />
                    No server enabled
                  </span>
                )}
                {status?.serverIp && (
                  <span className="wsp-chip">
                    <Icon name="network" size={11} />
                    <span className="mono">{status.serverIp}</span>
                  </span>
                )}
              </div>
            </div>
          </div>
          <div className="wsp-hero-stats">
            <div className="wsp-stat">
              <span>Enabled</span>
              <strong>{installedServers.length}</strong>
            </div>
            <div className="wsp-stat">
              <span>Running</span>
              <strong>{activeInstalled}</strong>
            </div>
            <div className="wsp-stat">
              <span>Available</span>
              <strong>{availableCount}</strong>
            </div>
            <div className="wsp-stat">
              <span>Sites</span>
              <strong>{sites.length}</strong>
            </div>
            <div className="wsp-stat">
              <span>HTTPS</span>
              <strong>{httpsSites}</strong>
            </div>
          </div>
        </div>

        <div className="wsp-prereq-strip">
          <div className="wsp-prereq-title">
            <Icon name="shield" size={14} />
            <span>Server prerequisites</span>
          </div>
          <div className="wsp-prereq-chips">
            {prerequisites.length === 0 ? (
              <span className="wsp-prereq-none">No prerequisite checks were reported by this server.</span>
            ) : (
              prerequisites.map((prerequisite) => (
                <span key={prerequisite.key} className="wsp-prereq-chip" title={prerequisite.detail}>
                  <span className={`status-dot ${prerequisiteDot(prerequisite.status)}`} />
                  <span>{prerequisite.label}</span>
                  <em>{prerequisiteStatusLabel(prerequisite.status)}</em>
                </span>
              ))
            )}
          </div>
        </div>

        {actionsBlocked && (
          <div className="wsp-alert danger" role="alert">
            <Icon name="warning" size={17} />
            <div>
              <strong>Actions are blocked until a missing prerequisite is fixed</strong>
              <p>
                {blockedReason} Install, start, restart, config and boot changes stay disabled
                until this is resolved.
              </p>
            </div>
          </div>
        )}
        {!actionsBlocked && pythonMissing.length > 0 && (
          <div className="wsp-alert danger" role="alert">
            <Icon name="warning" size={17} />
            <div>
              <strong>Uvicorn and Gunicorn need Python 3 and pip</strong>
              <p>{pythonBlockedReason} Other web servers stay available.</p>
            </div>
          </div>
        )}
      </section>

      <div className="wsp-tabs" role="tablist" aria-label="Web server sections">
        <button
          type="button"
          role="tab"
          id="wsp-tab-servers"
          aria-controls="wsp-panel-servers"
          aria-selected={tab === "servers"}
          className={`wsp-tab ${tab === "servers" ? "active" : ""}`}
          onClick={() => setTab("servers")}
        >
          <Icon name="server" size={14} />
          <span>Servers</span>
          <span className="ws-count">{installedServers.length + availableServers.length}</span>
        </button>
        <button
          type="button"
          role="tab"
          id="wsp-tab-sites"
          aria-controls="wsp-panel-sites"
          aria-selected={tab === "sites"}
          className={`wsp-tab ${tab === "sites" ? "active" : ""}`}
          onClick={() => setTab("sites")}
        >
          <Icon name="globe" size={14} />
          <span>Sites</span>
          <span className="ws-count">{sites.length}</span>
        </button>
        <button
          type="button"
          role="tab"
          id="wsp-tab-ports"
          aria-controls="wsp-panel-ports"
          aria-selected={tab === "ports"}
          className={`wsp-tab ${tab === "ports" ? "active" : ""}`}
          onClick={() => setTab("ports")}
        >
          <Icon name="network" size={14} />
          <span>Ports</span>
          <span className="ws-count">{ports.length}</span>
        </button>
      </div>

      {tab === "servers" && (
        <div
          className="wsp-tabpanel"
          id="wsp-panel-servers"
          role="tabpanel"
          aria-labelledby="wsp-tab-servers"
        >
          <section className="ws-section">
            <div className="wsp-section-head">
              <span className="wsp-section-ico">
                <Icon name="server" size={16} />
              </span>
              <div className="wsp-section-title">
                <h3>
                  Enabled on this server <span className="ws-count">{installedServers.length}</span>
                </h3>
              </div>
              <div className="wsp-section-tools">
                {loading && <Spinner size={14} />}
                <button
                  className="icon-button wsp-refresh"
                  title="Refresh web servers"
                  aria-label="Refresh web servers"
                  onClick={() => void load()}
                >
                  <Icon name="refresh" size={15} />
                </button>
              </div>
            </div>

            {installedServers.length === 0 ? (
              <div className="ws-panel ws-panel-empty">
                <EmptyState
                  mark={<Icon name="globe" size={20} />}
                  title="No web server enabled yet"
                />
              </div>
            ) : (
              <div className="wsp-enabled-list">
                {installedServers.map((server) => (
                  <article className="wsp-server-card" key={server.name}>
                    <div className="wsp-server-top">
                      <div className="wsp-server-id">
                        <span className={`wsp-server-logo ${isPythonServer(server) ? "python" : ""}`}>
                          <ServerMark server={server} size={20} />
                        </span>
                        <div className="wsp-server-heading">
                          <div className="wsp-server-name-row">
                            <h4>{server.label}</h4>
                            {server.version && <span className="wsp-version">{server.version}</span>}
                            <span className="wsp-chip">
                              <span className={`status-dot ${server.active ? "" : "off"}`} />
                              {server.active ? "Running" : "Stopped"}
                            </span>
                            {isPythonServer(server) ? (
                              <span className="wsp-chip">
                                <Icon name="power" size={11} />
                                {server.configured ? "Configured" : "Not configured"}
                              </span>
                            ) : (
                              <span className="wsp-chip">
                                <Icon name="power" size={11} />
                                {server.bootEnabled ? "Starts on boot" : "Manual start"}
                              </span>
                            )}
                          </div>
                        </div>
                      </div>
                      {isPythonServer(server) ? (
                        <dl className="wsp-facts">
                          <div>
                            <dt>Unit</dt>
                            <dd className="mono" title={server.unit || server.name}>
                              {server.unit ? server.unit.split("/").pop() : server.name}
                            </dd>
                          </div>
                          <div>
                            <dt>Version</dt>
                            <dd>{server.version || "—"}</dd>
                          </div>
                          <div>
                            <dt>App</dt>
                            <dd title={server.app || ""}>{server.configured ? server.app || "—" : "Not configured"}</dd>
                          </div>
                          <div>
                            <dt>Listen</dt>
                            <dd className="mono">
                              {server.configured && server.port
                                ? `127.0.0.1:${server.port} · ${server.workers || 1}w`
                                : "—"}
                            </dd>
                          </div>
                        </dl>
                      ) : (
                        <dl className="wsp-facts">
                          <div>
                            <dt>Service</dt>
                            <dd className="mono">{server.name}</dd>
                          </div>
                          <div>
                            <dt>Version</dt>
                            <dd>{server.version || "—"}</dd>
                          </div>
                          <div>
                            <dt>Config</dt>
                            <dd className="mono" title={server.configDir}>
                              {server.configDir || "—"}
                            </dd>
                          </div>
                          <div>
                            <dt>Boot</dt>
                            <dd>{server.bootState || (server.bootEnabled ? "enabled" : "disabled")}</dd>
                          </div>
                        </dl>
                      )}
                    </div>

                    <div className="wsp-server-actions">
                      <div className="wsp-action-group">
                        <span className="wsp-action-label">Service</span>
                        <div className="wsp-action-buttons">
                          {server.active ? (
                            <button
                              type="button"
                              className="btn secondary small"
                              disabled={
                                busy === `${server.name}:stop` ||
                                busy === `${server.name}:start` ||
                                Boolean(serverBlockedReason(server))
                              }
                              title={
                                serverBlockedReason(server)
                                  ? `Unavailable: ${serverBlockedReason(server)}`
                                  : "Stop service"
                              }
                              onClick={() => void act(server.name, "stop")}
                            >
                              {busy === `${server.name}:stop` ? (
                                <Spinner size={12} />
                              ) : (
                                <Icon name="power" size={13} />
                              )}{" "}
                              Stop
                            </button>
                          ) : (
                            <button
                              type="button"
                              className="btn primary small"
                              disabled={
                                busy === `${server.name}:stop` ||
                                busy === `${server.name}:start` ||
                                Boolean(serverBlockedReason(server)) ||
                                (isPythonServer(server) && !server.configured)
                              }
                              title={
                                serverBlockedReason(server)
                                  ? `Unavailable: ${serverBlockedReason(server)}`
                                  : isPythonServer(server) && !server.configured
                                    ? `Configure ${server.label} first`
                                    : "Start service"
                              }
                              onClick={() => void act(server.name, "start")}
                            >
                              {busy === `${server.name}:start` ? (
                                <Spinner size={12} />
                              ) : (
                                <Icon name="power" size={13} />
                              )}{" "}
                              Start
                            </button>
                          )}
                          {renderAction(server, "restart", "Restart", { icon: "refresh" })}
                          {isPythonServer(server) ? (
                            <button
                              type="button"
                              className="btn primary small"
                              disabled={Boolean(serverBlockedReason(server))}
                              title={
                                serverBlockedReason(server)
                                  ? `Unavailable: ${serverBlockedReason(server)}`
                                  : `Configure ${server.label}`
                              }
                              onClick={() => setConfigure(server)}
                            >
                              <Icon name="gear" size={13} /> Configure
                            </button>
                          ) : (
                            <>
                              {renderAction(server, "reload", "Reload", { icon: "refresh" })}
                              {renderAction(server, "test", "Test config", { icon: "shield", ghost: true })}
                            </>
                          )}
                        </div>
                      </div>

                      {!isPythonServer(server) && (
                        <div className="wsp-action-group">
                          <span className="wsp-action-label">Boot</span>
                          <div className="wsp-action-buttons">
                            <button
                              type="button"
                              className="btn secondary small"
                              disabled={
                                busy === `${server.name}:enable` ||
                                busy === `${server.name}:disable` ||
                                Boolean(serverBlockedReason(server))
                              }
                              title={
                                serverBlockedReason(server)
                                  ? `Unavailable: ${serverBlockedReason(server)}`
                                  : server.bootEnabled
                                    ? "Do not start on boot"
                                    : "Start automatically on boot"
                              }
                              onClick={() =>
                                void act(server.name, server.bootEnabled ? "disable" : "enable")
                              }
                            >
                              {busy === `${server.name}:enable` ||
                              busy === `${server.name}:disable` ? (
                                <Spinner size={12} />
                              ) : (
                                <Icon name="power" size={13} />
                              )}{" "}
                              {server.bootEnabled ? "Disable at boot" : "Enable at boot"}
                            </button>
                          </div>
                        </div>
                      )}

                      <div className="wsp-action-group">
                        <span className="wsp-action-label">{isPythonServer(server) ? "Logs" : "Logs & config"}</span>
                        <div className="wsp-action-buttons">
                          {isPythonServer(server) ? (
                            <button
                              type="button"
                              className="btn ghost small"
                              onClick={() =>
                                setLogs({ name: server.name, kind: "error", label: server.label })
                              }
                            >
                              <Icon name="file" size={13} /> Service log
                            </button>
                          ) : (
                            <>
                              {server.logError && (
                                <button
                                  type="button"
                                  className="btn ghost small"
                                  onClick={() =>
                                    setLogs({ name: server.name, kind: "error", label: server.label })
                                  }
                                >
                                  <Icon name="file" size={13} /> Error log
                                </button>
                              )}
                              {server.logAccess && (
                                <button
                                  type="button"
                                  className="btn ghost small"
                                  onClick={() =>
                                    setLogs({ name: server.name, kind: "access", label: server.label })
                                  }
                                >
                                  <Icon name="file" size={13} /> Access log
                                </button>
                              )}
                              <button
                                type="button"
                                className="btn ghost small"
                                onClick={() => setConfigOpen(true)}
                              >
                                <Icon name="file" size={13} /> Config files
                              </button>
                            </>
                          )}
                        </div>
                      </div>

                      <div className="wsp-action-end">
                        <button
                          type="button"
                          className="btn danger small"
                          disabled={Boolean(serverBlockedReason(server))}
                          title={
                            serverBlockedReason(server)
                              ? `Unavailable: ${serverBlockedReason(server)}`
                              : `Uninstall ${server.label}`
                          }
                          onClick={() => setUninstall(server)}
                        >
                          <Icon name="trash" size={13} /> Uninstall
                        </button>
                      </div>
                    </div>
                  </article>
                ))}
              </div>
            )}
          </section>

          <section className="ws-section">
            <div className="wsp-section-head">
              <span className="wsp-section-ico">
                <Icon name="download" size={16} />
              </span>
              <div className="wsp-section-title">
                <h3>
                  Available to enable <span className="ws-count">{availableServers.length}</span>
                </h3>
              </div>
            </div>

            {availableServers.length === 0 ? (
              <div className="ws-panel ws-panel-empty wsp-available-empty">
                <p className="ws-empty-text">All web servers and Python app servers are installed.</p>
              </div>
            ) : (
              <div className="wsp-available-grid">
                {availableServers.map((server) => {
                  const blocked = installBlockedReason(server);
                  const pkgStatus = server.packageStatus || "unknown";
                  const installBusy = busy === `${server.name}:install`;
                  return (
                    <article key={server.name} className="wsp-available-card">
                      <div className="wsp-available-head">
                        <span className={`wsp-available-icon ${isPythonServer(server) ? "python" : ""}`}>
                          <ServerMark server={server} size={18} />
                        </span>
                        <div className="wsp-available-text">
                          <div className="wsp-available-title-row">
                            <h4>{server.label}</h4>
                            <span className="wsp-chip">
                              <span className={`status-dot ${blocked ? "warn" : ""}`} />
                              {blocked ? "Prerequisite missing" : "Available"}
                            </span>
                          </div>
                        </div>
                      </div>

                      <div className="wsp-available-meta">
                        <span>
                          Package <code className="mono">{server.package || server.name}</code>
                        </span>
                        <span>
                          Config <code className="mono" title={server.configDir}>{server.configDir || "—"}</code>
                        </span>
                      </div>

                      <div className={`wsp-pkg-status ${pkgStatus}`}>
                        <Icon
                          name={
                            pkgStatus === "missing"
                              ? "warning"
                              : pkgStatus === "available"
                                ? "check"
                                : "info"
                          }
                          size={13}
                        />
                        <span>
                          {server.packageDetail || "Package availability is checked during install."}
                        </span>
                      </div>
                      {blocked && pkgStatus === "missing" && actionsBlocked && (
                        <div className="wsp-pkg-note">
                          Also blocked by: {blockingPrereqs.map((item) => item.label).join(", ")}.
                        </div>
                      )}

                      <div className="wsp-available-foot">
                        <button
                          type="button"
                          className="btn primary small"
                          disabled={Boolean(blocked) || installBusy}
                          title={blocked || `Install ${server.label}`}
                          onClick={() => void act(server.name, "install")}
                        >
                          {installBusy ? (
                            <Spinner size={12} />
                          ) : (
                            <Icon name="download" size={13} />
                          )}{" "}
                          Install
                        </button>
                      </div>
                    </article>
                  );
                })}
              </div>
            )}
          </section>
        </div>
      )}

      {tab === "sites" && (
        <div
          className="wsp-tabpanel"
          id="wsp-panel-sites"
          role="tabpanel"
          aria-labelledby="wsp-tab-sites"
        >
          {nginx ? (
            <section className="ws-section">
              <div className="wsp-section-head">
                <span className="wsp-section-ico">
                  <Icon name="globe" size={16} />
                </span>
                <div className="wsp-section-title">
                  <h3>
                    Nginx sites <span className="ws-count">{sites.length}</span>
                  </h3>
                </div>
                <div className="wsp-section-tools">
                  <button
                    className="icon-button"
                    title="Refresh sites"
                    onClick={() => void load()}
                  >
                    <Icon name="refresh" size={15} />
                  </button>
                  <button
                    type="button"
                    className="btn primary small"
                    disabled={actionsBlocked}
                    title={actionsBlocked ? `Unavailable: ${blockedReason}` : "Add a new Nginx site"}
                    onClick={() => setSiteEditor({ site: null })}
                  >
                    <Icon name="plus" size={13} /> Add site
                  </button>
                </div>
              </div>

              {sites.length === 0 ? (
                <div className="ws-panel ws-panel-empty">
                  <EmptyState
                    mark={<Icon name="globe" size={20} />}
                    title="No sites yet"
                    action={
                      <button
                        type="button"
                        className="btn primary"
                        disabled={actionsBlocked}
                        title={actionsBlocked ? `Unavailable: ${blockedReason}` : undefined}
                        onClick={() => setSiteEditor({ site: null })}
                      >
                        <Icon name="plus" size={14} /> Add a site
                      </button>
                    }
                  />
                </div>
              ) : (
                <div className="ws-site-list">
                  {sites.map((site) => {
                    const canEdit = site.domains.length > 0;
                    const certDays = site.certificate?.days ?? 0;
                    const certExpiring = certDays > 0 && certDays <= 30;
                    const targetValue =
                      site.kind === "proxy" && site.proxyTarget ? site.proxyTarget : site.folder;
                    const targetLabel = site.kind === "proxy" ? "Forwards to" : "Folder";
                    return (
                      <article className="ws-site-list-item" key={site.configPath + site.name}>
                        <div className="ws-site-row-top">
                          <div className="ws-site-row-main">
                            <span className="ws-site-icon">
                              <Icon name={kindIcon(site.kind)} size={17} />
                            </span>
                            <div className="ws-site-row-title">
                              <div className="ws-site-domain-row">
                                <span className="ws-site-domain" title={siteTitle(site)}>
                                  {siteTitle(site)}
                                </span>
                                {site.default && <span className="wsp-chip">Default</span>}
                                {site.enabled ? (
                                  <span className="wsp-chip">
                                    <span className="status-dot" />
                                    Enabled
                                  </span>
                                ) : (
                                  <span className="wsp-chip">
                                    <span className="status-dot off" />
                                    Disabled
                                  </span>
                                )}
                                <span className="wsp-chip ws-kind-chip">
                                  <Icon name={kindIcon(site.kind)} size={11} /> {kindLabel(site.kind)}
                                </span>
                                {site.https && (
                                  <span className="wsp-chip">
                                    <Icon name="lock" size={11} /> HTTPS
                                  </span>
                                )}
                              </div>
                              <div className="ws-site-row-facts">
                                {targetValue && (
                                  <div className="ws-site-row-fact">
                                    <span>{targetLabel}</span>
                                    <strong title={targetValue}>{targetValue}</strong>
                                  </div>
                                )}
                                {site.domains.length > 1 && (
                                  <div className="ws-site-row-fact">
                                    <span>Domains</span>
                                    <strong title={site.domains.join(", ")}>
                                      {site.domains.join(", ")}
                                    </strong>
                                  </div>
                                )}
                                {site.certificate && (
                                  <div className="ws-site-row-fact cert">
                                    <span>Certificate</span>
                                    <strong
                                      title={site.certificate.subject || site.certificate.path}
                                    >
                                      {site.certificate.subject || site.certificate.path}
                                    </strong>
                                    {site.certificate.expires && (
                                      <em className={certExpiring ? "ws-cert-warn" : "ws-cert-ok"}>
                                        {site.certificate.expires}
                                        {site.certificate.days ? ` · ${site.certificate.days}d` : ""}
                                      </em>
                                    )}
                                  </div>
                                )}
                              </div>
                            </div>
                          </div>
                          <div className="ws-site-actions">
                            <button
                              type="button"
                              className="btn secondary small"
                              disabled={!canEdit || actionsBlocked}
                              title={
                                actionsBlocked
                                  ? `Unavailable: ${blockedReason}`
                                  : canEdit
                                    ? "Edit site"
                                    : "Default catch-all sites have no domain to edit"
                              }
                              onClick={() => setSiteEditor({ site })}
                            >
                              <Icon name="edit" size={13} /> Edit
                            </button>
                            <button
                              type="button"
                              className="icon-button small"
                              title="Copy config path"
                              onClick={() => void copyText(site.configPath)}
                            >
                              <Icon name="copy" size={14} />
                            </button>
                            <button
                              type="button"
                              className="icon-button small danger"
                              title={actionsBlocked ? `Unavailable: ${blockedReason}` : "Delete site"}
                              disabled={actionsBlocked}
                              onClick={() => setRemoveSite(site)}
                            >
                              <Icon name="trash" size={14} />
                            </button>
                          </div>
                        </div>

                        <div className="ws-site-row-foot">
                          <div className="ws-site-config-row">
                            <Icon name="file" size={12} />
                            <span className="ws-site-config mono" title={site.configPath}>
                              {site.configPath}
                            </span>
                            {site.lines && <span className="ws-site-lines">· lines {site.lines}</span>}
                          </div>
                          <div className="ws-site-foot-links">
                            <button
                              type="button"
                              className="ws-link-button"
                              onClick={() => setLogs({ name: "nginx", kind: "access", label: "Nginx" })}
                            >
                              <Icon name="file" size={12} /> Access log
                            </button>
                            <button
                              type="button"
                              className="ws-link-button"
                              onClick={() => setLogs({ name: "nginx", kind: "error", label: "Nginx" })}
                            >
                              <Icon name="file" size={12} /> Error log
                            </button>
                          </div>
                        </div>
                      </article>
                    );
                  })}
                </div>
              )}
            </section>
          ) : (
            <section className="ws-section">
              <div className="wsp-section-head">
                <span className="wsp-section-ico">
                  <Icon name="globe" size={16} />
                </span>
                <div className="wsp-section-title">
                  <h3>Sites</h3>
                </div>
              </div>
              <div className="wsp-prereq-panel">
                <span className="wsp-prereq-panel-icon">
                  <Icon name="info" size={18} />
                </span>
                <div>
                  <strong>Nginx is required to manage sites</strong>
                  <p>
                Install and enable Nginx from the Servers tab to add static, PHP or
                    reverse-proxy sites.
                  </p>
                </div>
              </div>
            </section>
          )}
        </div>
      )}

      {tab === "ports" && (
        <div
          className="wsp-tabpanel"
          id="wsp-panel-ports"
          role="tabpanel"
          aria-labelledby="wsp-tab-ports"
        >
          <section className="wsp-panel">
            <div className="wsp-panel-head">
              <span className="wsp-panel-icon">
                <Icon name="network" size={16} />
              </span>
              <div className="wsp-section-title">
                <h3>
                  Listening ports <span className="ws-count">{ports.length}</span>
                </h3>
              </div>
            </div>
            {ports.length === 0 ? (
              <p className="ws-empty-text">No web server listener detected.</p>
            ) : (
              <div className="wsp-port-list">
                {ports.map((port, index) => {
                  const local = port.local || port.raw || "";
                  const portLabel = local.includes(":443")
                    ? "HTTPS"
                    : local.includes(":80")
                      ? "HTTP"
                      : "";
                  return (
                    <div
                      className="wsp-port-row"
                      key={`${port.proto}:${port.local}:${port.process}:${index}`}
                      title={port.raw}
                    >
                      <span className="ws-port-proto">{port.proto || "tcp"}</span>
                      <span className="wsp-port-local mono">{local}</span>
                      <span className="wsp-port-service">{port.process || "—"}</span>
                      {portLabel ? (
                        <span className="wsp-chip">{portLabel}</span>
                      ) : (
                        <span />
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </section>
        </div>
      )}

      {siteEditor && (
        <SiteDialog
          serverId={props.serverId}
          site={siteEditor.site}
          phpFpmMissing={phpFpmMissing}
          onClose={() => setSiteEditor(null)}
          onSaved={load}
        />
      )}

      {logs && (
        <LogsDialog
          serverId={props.serverId}
          name={logs.name}
          kind={logs.kind}
          label={logs.label}
          onClose={() => setLogs(null)}
        />
      )}

      {configOpen && (
        <ConfigFilesDialog
          serverId={props.serverId}
          files={configFiles}
          onClose={() => setConfigOpen(false)}
        />
      )}

      {configure && (
        <ConfigurePythonDialog
          serverId={props.serverId}
          server={configure}
          onClose={() => setConfigure(null)}
          onConfigured={async () => {
            await load();
            setConfigure(null);
          }}
        />
      )}

      {uninstall && (
        <ConfirmDialog
          title={`Uninstall ${uninstall.label}`}
          message={
            <p>
              {isPythonServer(uninstall)
                ? `This stops and removes the ${uninstall.label} service, its configuration and pip package. Python and app folders stay on disk.`
                : `This stops and disables the ${uninstall.label} service and removes its package. Site files and configuration are left on disk.`}
            </p>
          }
          confirmLabel="Uninstall"
          danger
          onConfirm={async () => {
            await api.webServerAction(props.serverId, "uninstall", uninstall.name);
            toast(`${uninstall.label} removed`);
            await load();
          }}
          onClose={() => setUninstall(null)}
        />
      )}

      {removeSite && (
        <ConfirmDialog
          title={`Delete ${siteTitle(removeSite)}`}
          message={
            <p>
              This removes the Nginx site configuration for{" "}
              <span className="mono">{removeSite.domains[0] || removeSite.name}</span>. Files in
              the site folder are left untouched.
            </p>
          }
          confirmLabel="Delete site"
          danger
          onConfirm={async () => {
            await api.deleteWebServerSite(props.serverId, removeSite.name);
            toast("Site removed");
            await load();
          }}
          onClose={() => setRemoveSite(null)}
        />
      )}
    </div>
  );
}

function SiteDialog(props: {
  serverId: string;
  site: WebServerSite | null;
  phpFpmMissing?: boolean;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const editing = Boolean(props.site);
  const [domain, setDomain] = useState(props.site?.domains[0] ?? "");
  const [kind, setKind] = useState<SiteKind>(normalizeKind(props.site?.kind ?? "static"));
  const [folder, setFolder] = useState(props.site?.folder ?? "");
  const [target, setTarget] = useState(props.site?.proxyTarget ?? "");
  const [showConfig, setShowConfig] = useState(false);
  const [preview, setPreview] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const input = useMemo<WebServerAddSiteInput>(() => {
    const trimmed = domain.trim();
    const fallbackFolder = trimmed
      ? `/var/www/${trimmed.replace(/^\*\./, "wildcard-")}`
      : "";
    return {
      domain: trimmed,
      kind,
      folder: kind === "proxy" ? "" : folder.trim() || fallbackFolder,
      target: target.trim(),
    };
  }, [domain, kind, folder, target]);

  useEffect(() => {
    if (!showConfig) return;
    let active = true;
    api
      .webServerSitePreview(input)
      .then((text) => {
        if (active) setPreview(text);
      })
      .catch(() => {
        if (active) setPreview("");
      });
    return () => {
      active = false;
    };
  }, [input, showConfig]);

  const canSubmit =
    domain.trim() !== "" && (kind === "proxy" ? target.trim() !== "" : true);

  async function submit() {
    setBusy(true);
    setError("");
    try {
      const result =
        editing && props.site
          ? await api.updateWebServerSite(props.serverId, props.site.name, input)
          : await api.addWebServerSite(props.serverId, input);
      toast(result.message || (editing ? "Site updated" : "Site added"));
      await props.onSaved();
      props.onClose();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title={editing ? "Edit Nginx site" : "Add Nginx site"}
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button
            type="button"
            className="btn primary"
            onClick={() => void submit()}
            disabled={busy || !canSubmit}
          >
            {busy && <Spinner size={13} />} {editing ? "Save changes" : "Add site"}
          </button>
        </>
      }
    >
      <label className="field">
        <span>Domain</span>
        <input
          className="text-input"
          value={domain}
          placeholder="example.com"
          autoFocus
          onChange={(event) => setDomain(event.target.value)}
        />
      </label>

      <div className="field">
        <span>What it serves</span>
        <div className="ws-kind-grid">
          {KIND_OPTIONS.map((option) => {
            const unavailable = option.id === "php" && Boolean(props.phpFpmMissing);
            return (
              <button
                key={option.id}
                type="button"
                className={`ws-kind-option ${kind === option.id ? "active" : ""} ${
                  unavailable ? "unavailable" : ""
                }`}
                disabled={unavailable}
                title={
                  unavailable
                    ? "PHP-FPM is required before serving PHP sites on this server."
                    : undefined
                }
                onClick={() => setKind(option.id)}
              >
                <Icon name={option.icon} size={16} />
                <strong>{option.label}</strong>
                {unavailable && <span>PHP-FPM prerequisite missing</span>}
              </button>
            );
          })}
        </div>
        {props.phpFpmMissing && (
          <div className="wsp-kind-warning">
            <Icon name="warning" size={14} />
            PHP-FPM is not installed on this server. Static and reverse-proxy sites are
            unaffected.
          </div>
        )}
      </div>

      {kind === "proxy" ? (
        <label className="field">
          <span>Forward to</span>
          <input
            className="text-input"
            value={target}
            placeholder="http://127.0.0.1:3000"
            onChange={(event) => setTarget(event.target.value)}
          />
        </label>
      ) : (
        <label className="field">
          <span>Folder</span>
          <input
            className="text-input"
            value={folder}
            placeholder={input.folder || "/var/www/example.com"}
            onChange={(event) => setFolder(event.target.value)}
          />
        </label>
      )}

      <button type="button" className="link-button" onClick={() => setShowConfig((value) => !value)}>
        {showConfig ? "Hide the configuration" : "Show the configuration"}
      </button>
      {showConfig && <pre className="code-block ws-preview">{preview || "…"}</pre>}
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function ConfigurePythonDialog(props: {
  serverId: string;
  server: WebServerInfo;
  onClose: () => void;
  onConfigured: () => Promise<void>;
}) {
  const [port, setPort] = useState(String(props.server.port || 8000));
  const [workers, setWorkers] = useState(String(props.server.workers || 2));
  const [app, setApp] = useState(props.server.app || "main:app");
  const [workDir, setWorkDir] = useState(props.server.workDir || "/var/www");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const portNumber = Number(port);
  const workerNumber = Number(workers);
  const validation =
    !Number.isInteger(portNumber) || portNumber < 1 || portNumber > 65535
      ? "Enter a port between 1 and 65535."
      : !Number.isInteger(workerNumber) || workerNumber < 1 || workerNumber > 32
        ? "Enter between 1 and 32 workers."
        : !app.trim()
          ? "Enter the app module, for example main:app."
          : !workDir.trim().startsWith("/")
            ? "Enter an absolute working folder."
            : "";

  async function submit() {
    if (validation) return;
    setBusy(true);
    setError("");
    try {
      await api.webServerConfigure(props.serverId, {
        name: props.server.name,
        port: portNumber,
        workers: workerNumber,
        app: app.trim(),
        workDir: workDir.trim(),
      });
      toast(`${props.server.label} configured and started`);
      await props.onConfigured();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title={`Configure ${props.server.label}`}
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button
            type="button"
            className="btn primary"
            onClick={() => void submit()}
            disabled={busy || Boolean(validation)}
          >
            {busy && <Spinner size={13} />} Save &amp; start
          </button>
        </>
      }
    >
      <div className="wsp-config-grid">
        <label className="field">
          <span>App path or module</span>
          <input
            className="text-input mono"
            value={app}
            placeholder="main:app"
            onChange={(event) => setApp(event.target.value)}
            spellCheck={false}
          />
        </label>
        <label className="field">
          <span>Working folder</span>
          <input
            className="text-input mono"
            value={workDir}
            placeholder="/var/www/app"
            onChange={(event) => setWorkDir(event.target.value)}
            spellCheck={false}
          />
        </label>
        <div className="wsp-config-row">
          <label className="field">
            <span>Port</span>
            <input
              className="text-input mono"
              type="number"
              min={1}
              max={65535}
              value={port}
              onChange={(event) => setPort(event.target.value)}
            />
          </label>
          <label className="field">
            <span>Workers</span>
            <input
              className="text-input mono"
              type="number"
              min={1}
              max={32}
              value={workers}
              onChange={(event) => setWorkers(event.target.value)}
            />
          </label>
        </div>
      </div>
      {validation && <p className="dep-inline-error">{validation}</p>}
      {error && <div className="form-error">{error}</div>}
    </Modal>
  );
}

function LogsDialog(props: {
  serverId: string;
  name: string;
  kind: "access" | "error";
  label: string;
  onClose: () => void;
}) {
  const [text, setText] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setText(await api.webServerLogs(props.serverId, props.name, props.kind));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [props.serverId, props.name, props.kind]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <Modal
      title={`${props.label} ${props.kind === "access" ? "access" : "error"} log`}
      onClose={props.onClose}
      wide
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose}>
            Close
          </button>
          <button type="button" className="btn secondary" onClick={() => void load()} disabled={loading}>
            {loading ? <Spinner size={13} /> : <Icon name="refresh" size={13} />} Refresh
          </button>
        </>
      }
    >
      {error && <div className="form-error">{error}</div>}
      {loading ? (
        <div className="ws-loading">
          <Spinner size={16} /> Reading log…
        </div>
      ) : (
        <pre className="code-block ws-log">{text}</pre>
      )}
    </Modal>
  );
}

function ConfigFilesDialog(props: { serverId: string; files: string[]; onClose: () => void }) {
  const [selected, setSelected] = useState<string | null>(props.files[0] ?? null);
  const [content, setContent] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!selected) return;
    let active = true;
    setLoading(true);
    setError("");
    api
      .serverReadFile(props.serverId, selected)
      .then((text) => {
        if (active) setContent(text);
      })
      .catch((e) => {
        if (active) {
          setContent("");
          setError(errorMessage(e));
        }
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [props.serverId, selected]);

  return (
    <Modal
      title="Nginx configuration files"
      onClose={props.onClose}
      wide
      footer={
        <button type="button" className="btn secondary" onClick={props.onClose}>
          Close
        </button>
      }
    >
      {props.files.length === 0 ? (
        <p className="text-faint text-small">No configuration files</p>
      ) : (
        <div className="ws-config">
          <div className="ws-config-list">
            {props.files.map((file) => (
              <button
                key={file}
                type="button"
                className={`ws-config-item ${selected === file ? "active" : ""}`}
                onClick={() => setSelected(file)}
              >
                <Icon name="file" size={13} />
                <span className="mono">{file}</span>
              </button>
            ))}
          </div>
          <div className="ws-config-body">
            {loading ? (
              <div className="ws-loading">
                <Spinner size={16} /> Reading…
              </div>
            ) : error ? (
              <div className="form-error">{error}</div>
            ) : (
              <pre className="code-block ws-config-code">{content}</pre>
            )}
          </div>
        </div>
      )}
    </Modal>
  );
}

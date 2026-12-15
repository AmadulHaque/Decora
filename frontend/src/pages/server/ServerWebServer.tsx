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
  const enabledSites = sites.filter((site) => site.enabled).length;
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
    return (
      <button
        key={key}
        type="button"
        className={`btn ${options.danger ? "danger" : options.ghost ? "ghost" : "secondary"} small`}
        disabled={isBusy}
        onClick={() => void act(server.name, action)}
      >
        {isBusy ? <Spinner size={12} /> : options.icon ? <Icon name={options.icon} size={13} /> : null}
        {label}
      </button>
    );
  }

  return (
    <div className="ws-page">
      {error && status && <div className="form-error">{error}</div>}

      <section className="ws-hero">
        <div className="ws-hero-main">
          <span className="ws-hero-mark" aria-hidden="true">
            <Icon name="globe" size={22} />
          </span>
          <div className="ws-hero-text">
            <div className="ws-hero-title-row">
              <h2>Web server</h2>
              {nginx ? (
                <span className={`ws-chip ${nginx.active ? "ok" : "off"}`}>
                  <span className={`status-dot ${nginx.active ? "" : "off"}`} />
                  {nginx.active ? "Nginx active" : "Nginx stopped"}
                </span>
              ) : installed.length > 0 ? (
                <span className="ws-chip accent">
                  {installed.length} server{installed.length === 1 ? "" : "s"}
                </span>
              ) : (
                <span className="ws-chip off">Not installed</span>
              )}
              {status?.serverIp && (
                <span className="ws-chip">
                  <Icon name="network" size={11} /> <span className="mono">{status.serverIp}</span>
                </span>
              )}
            </div>
            <div className="ws-hero-sub">
              {nginx
                ? `${nginx.label}${nginx.version ? ` ${nginx.version}` : ""}${
                    nginx.configDir ? ` · ${nginx.configDir}` : ""
                  }`
                : installed.length > 0
                  ? installed
                      .map((server) => `${server.label}${server.version ? ` ${server.version}` : ""}`)
                      .join(" · ")
                  : "Install a web server to host sites and reverse proxies from this machine."}
            </div>
            {nginx && (
              <div className="ws-hero-meta">
                <span>
                  <Icon name="folder" size={13} /> {nginx.configDir || "—"}
                </span>
                <span>
                  <Icon name="activity" size={13} />{" "}
                  {nginx.bootEnabled ? "Starts on boot" : "Manual start"}
                </span>
                <span>
                  <Icon name="globe" size={13} /> {enabledSites} enabled site
                  {enabledSites === 1 ? "" : "s"}
                </span>
              </div>
            )}
          </div>
        </div>
        <div className="ws-hero-stats">
          <div className="ws-stat">
            <span>Servers</span>
            <strong>{installed.length}</strong>
          </div>
          <div className="ws-stat">
            <span>Active</span>
            <strong>{activeInstalled}</strong>
          </div>
          <div className="ws-stat">
            <span>Available</span>
            <strong>{availableCount}</strong>
          </div>
          <div className="ws-stat">
            <span>Sites</span>
            <strong>{sites.length}</strong>
          </div>
          <div className="ws-stat">
            <span>HTTPS</span>
            <strong>{httpsSites}</strong>
          </div>
        </div>
      </section>

      <section className="ws-section">
        <div className="ws-head">
          <div>
            <h3>
              <Icon name="check" size={15} /> Enabled on this server
              <span className="ws-count">{installedServers.length}</span>
            </h3>
            <p>Installed web servers and whether they are running and enabled at boot.</p>
          </div>
          <div className="ws-grow" />
          {loading && <Spinner size={14} />}
          <button className="icon-button" title="Refresh" onClick={() => void load()}>
            <Icon name="refresh" size={15} />
          </button>
        </div>

        {installedServers.length === 0 ? (
          <div className="ws-panel ws-panel-empty">
            <EmptyState
              mark={<Icon name="globe" size={20} />}
              title="No web server enabled yet"
              hint="Choose one from Available to enable below."
            />
          </div>
        ) : (
          <div className="ws-enabled-grid">
            {installedServers.map((server) => (
              <article
                className={`ws-server-card ws-enabled-card ${
                  server.active ? "is-running" : "is-stopped"
                }`}
                key={server.name}
              >
                <div className="ws-server-head">
                  <span className="ws-logo">
                    <Icon name="globe" size={17} />
                  </span>
                  <div className="ws-server-titles">
                    <div className="ws-server-title">
                      <span className="ws-server-name">{server.label}</span>
                      {server.version && <span className="ws-version">{server.version}</span>}
                      <span className={`ws-chip ${server.active ? "ok" : "off"}`}>
                        <span className={`status-dot ${server.active ? "" : "off"}`} />
                        {server.active ? "running" : "stopped"}
                      </span>
                      <span className={`ws-chip ${server.bootEnabled ? "ok" : "off"}`}>
                        boot: {server.bootState || (server.bootEnabled ? "enabled" : "disabled")}
                      </span>
                    </div>
                    <div className="ws-server-sub">
                      {server.description || `Service ${server.name}`}
                    </div>
                  </div>
                </div>
                <div className="ws-server-meta">
                  <div>
                    <span>Service</span>
                    <strong className="mono">{server.name}</strong>
                  </div>
                  <div>
                    <span>Boot</span>
                    <strong>{server.bootEnabled ? "Enabled" : "Disabled"}</strong>
                  </div>
                  <div>
                    <span>Config</span>
                    <strong className="mono" title={server.configDir}>
                      {server.configDir || "—"}
                    </strong>
                  </div>
                </div>
                <div className="ws-actions">
                  {renderAction(server, "reload", "Reload", { icon: "refresh" })}
                  {renderAction(server, "restart", "Restart")}
                  <button
                    type="button"
                    className="btn secondary small"
                    disabled={busy === `${server.name}:stop` || busy === `${server.name}:start`}
                    onClick={() => void act(server.name, server.active ? "stop" : "start")}
                  >
                    {server.active ? "Stop" : "Start"}
                  </button>
                  {renderAction(server, "test", "Test config", { ghost: true })}
                  <button
                    type="button"
                    className="btn ghost small"
                    disabled={busy === `${server.name}:enable` || busy === `${server.name}:disable`}
                    onClick={() => void act(server.name, server.bootEnabled ? "disable" : "enable")}
                  >
                    {server.bootEnabled ? "Disable boot" : "Enable boot"}
                  </button>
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
                  <div className="ws-grow" />
                  <button
                    type="button"
                    className="btn danger small"
                    onClick={() => setUninstall(server)}
                  >
                    <Icon name="trash" size={13} /> Uninstall
                  </button>
                </div>
              </article>
            ))}
          </div>
        )}
      </section>

      <section className="ws-section">
        <div className="ws-head">
          <div>
            <h3>
              <Icon name="download" size={15} /> Available to enable
              <span className="ws-count">{availableServers.length}</span>
            </h3>
            <p>
              {availableServers.length === 0
                ? "All supported web servers are already installed."
                : "Install a web server below to enable it on this server."}
            </p>
          </div>
        </div>
        {availableServers.length === 0 ? (
          <div className="ws-panel ws-panel-empty ws-available-empty">
            <p className="ws-empty-text">
              Nginx, Apache HTTP Server, Caddy, OpenLiteSpeed and Lighttpd are already installed.
            </p>
          </div>
        ) : (
          <div className="ws-available-grid">
            {availableServers.map((server) => (
              <article className="ws-available-card" key={server.name}>
                <span className="ws-available-icon">
                  <Icon name="globe" size={16} />
                </span>
                <div className="ws-available-main">
                  <div className="ws-available-title-row">
                    <span className="ws-available-name">{server.label}</span>
                    <span className="ws-chip accent">Available</span>
                  </div>
                  <div className="ws-available-desc">
                    {server.description || `Install ${server.label} on this server.`}
                  </div>
                </div>
                <button
                  type="button"
                  className="btn secondary small"
                  disabled={busy === `${server.name}:install`}
                  onClick={() => void act(server.name, "install")}
                >
                  {busy === `${server.name}:install` ? (
                    <Spinner size={12} />
                  ) : (
                    <Icon name="download" size={13} />
                  )}
                  Install
                </button>
              </article>
            ))}
          </div>
        )}
      </section>

      {nginx && (
        <section className="ws-section">
          <div className="ws-head">
            <div>
              <h3>
                <Icon name="globe" size={15} /> Sites
                <span className="ws-count">{sites.length}</span>
              </h3>
              <p>
                {sites.length === 0
                  ? "Add a static site, a PHP app or a reverse proxy."
                  : `${enabledSites} enabled site${enabledSites === 1 ? "" : "s"}${
                      httpsSites > 0 ? ` · ${httpsSites} with HTTPS` : ""
                    }`}
              </p>
            </div>
            <div className="ws-grow" />
            <button className="icon-button" title="Refresh sites" onClick={() => void load()}>
              <Icon name="refresh" size={15} />
            </button>
            <button className="btn primary small" onClick={() => setSiteEditor({ site: null })}>
              <Icon name="plus" size={13} /> Add site
            </button>
          </div>

          {sites.length === 0 ? (
            <div className="ws-panel ws-panel-empty">
              <EmptyState
                mark={<Icon name="globe" size={20} />}
                title="No sites yet"
                hint="Add a static site, a PHP app or a reverse proxy."
                action={
                  <button
                    type="button"
                    className="btn primary"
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
                        <span className={`ws-site-icon ${site.kind}`}>
                          <Icon name={kindIcon(site.kind)} size={17} />
                        </span>
                        <div className="ws-site-row-title">
                          <div className="ws-site-domain-row">
                            <span className="ws-site-domain" title={siteTitle(site)}>
                              {siteTitle(site)}
                            </span>
                            {site.default && <span className="ws-chip accent">Default</span>}
                            {site.enabled ? (
                              <span className="ws-chip ok">Enabled</span>
                            ) : (
                              <span className="ws-chip off">Disabled</span>
                            )}
                            <span className={`ws-chip ws-kind-chip ${site.kind}`}>
                              <Icon name={kindIcon(site.kind)} size={11} /> {kindLabel(site.kind)}
                            </span>
                            {site.https && (
                              <span className="ws-chip ok">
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
                          disabled={!canEdit}
                          title={
                            canEdit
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
                          title="Delete site"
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
      )}

      <section className="ws-panel">
        <div className="ws-panel-head">
          <div>
            <div className="ws-panel-title">
              <Icon name="network" size={15} /> Listening ports
              <span className="ws-count">{ports.length}</span>
            </div>
            <div className="ws-panel-sub">
              Ports 80, 443 and every port a web server here listens on.
            </div>
          </div>
        </div>
        {ports.length === 0 ? (
          <p className="ws-empty-text">No web server listener detected.</p>
        ) : (
          <div className="ws-port-list">
            {ports.map((port, index) => (
              <div
                className="ws-port-row"
                key={`${port.proto}:${port.local}:${port.process}:${index}`}
                title={port.raw}
              >
                <span className="ws-port-proto">{port.proto || "tcp"}</span>
                <span className="ws-port-local mono">{port.local || port.raw}</span>
                <span className="ws-port-process">{port.process || "—"}</span>
              </div>
            ))}
          </div>
        )}
      </section>

      {siteEditor && (
        <SiteDialog
          serverId={props.serverId}
          site={siteEditor.site}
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

      {uninstall && (
        <ConfirmDialog
          title={`Uninstall ${uninstall.label}`}
          message={
            <p>
              This removes the {uninstall.label} package and stops the service. Site files and
              configuration are left on disk.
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
          {KIND_OPTIONS.map((option) => (
            <button
              key={option.id}
              type="button"
              className={`ws-kind-option ${kind === option.id ? "active" : ""}`}
              onClick={() => setKind(option.id)}
            >
              <Icon name={option.icon} size={16} />
              <strong>{option.label}</strong>
              <span>{option.hint}</span>
            </button>
          ))}
        </div>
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

      {kind !== "proxy" && (
        <div className="form-note">
          Created with a welcome page if it doesn&apos;t exist yet. An existing folder is left as it
          is.
        </div>
      )}
      <div className="form-note">
        {editing && props.site ? (
          <>
            Saved to <span className="mono">{props.site.configPath}</span>. The site keeps its
            enabled state, and Nginx&apos;s configuration is tested before it reloads.
          </>
        ) : (
          <>
            Saved to <span className="mono">/etc/nginx/sites-available/{input.domain || "example.com"}</span>.
            Nginx&apos;s configuration is tested before it reloads, and nothing changes if the test
            fails.
          </>
        )}
      </div>

      <button type="button" className="link-button" onClick={() => setShowConfig((value) => !value)}>
        {showConfig ? "Hide the configuration" : "Show the configuration"}
      </button>
      {showConfig && <pre className="code-block ws-preview">{preview || "…"}</pre>}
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
        <p className="text-faint text-small">
          No configuration files were reported. Run a config test to refresh.
        </p>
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

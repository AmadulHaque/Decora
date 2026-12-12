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

type SiteKind = "static" | "php" | "proxy";

const KIND_OPTIONS: { id: SiteKind; label: string; hint: string; icon: string }[] = [
  { id: "static", label: "Static files", hint: "HTML, CSS and JS from a folder", icon: "file" },
  { id: "php", label: "PHP", hint: "WordPress, Laravel, any PHP app", icon: "code" },
  { id: "proxy", label: "Reverse proxy", hint: "Node, Python, Docker or any app on a port", icon: "network" },
];

function siteTitle(site: WebServerSite): string {
  if (site.default) return "Default site";
  if (site.domains.length > 0) return site.domains[0];
  return site.name;
}

function kindLabel(kind: string): string {
  if (kind === "proxy") return "Proxy";
  if (kind === "php") return "PHP";
  return "Static";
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
  const [status, setStatus] = useState<WebServerStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const [addOpen, setAddOpen] = useState(false);
  const [logs, setLogs] = useState<{ name: string; kind: "access" | "error"; label: string } | null>(null);
  const [configOpen, setConfigOpen] = useState(false);
  const [removeSite, setRemoveSite] = useState<WebServerSite | null>(null);
  const [uninstall, setUninstall] = useState<WebServerInfo | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setStatus(await api.webServerStatus(props.serverId));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [props.serverId]);

  useEffect(() => {
    void load();
  }, [load, props.reloadKey]);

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
        <div className="form-error">{error === "backend_unavailable" ? "Backend unavailable." : error}</div>
        <div>
          <button className="btn secondary" onClick={() => void load()}>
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
    options: { icon?: string; danger?: boolean; key?: string } = {},
  ) {
    const key = options.key ?? `${server.name}:${action}`;
    const isBusy = busy === key;
    return (
      <button
        key={key}
        type="button"
        className={`btn ${options.danger ? "danger" : "secondary"} small`}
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

      <section className="ws-section">
        <div className="ws-section-head">
          <h3>Installed</h3>
          <div className="ws-grow" />
          {loading && <Spinner size={14} />}
        </div>

        {installed.length === 0 ? (
          <EmptyState title="No web server installed" hint="Pick one from Available to install below." />
        ) : (
          installed.map((server) => (
            <div className="ws-server" key={server.name}>
              <div className="ws-server-head">
                <span className="ws-logo">
                  <Icon name="globe" size={17} />
                </span>
                <div className="ws-server-titles">
                  <div className="ws-server-title">
                    <span className="ws-server-name">{server.label}</span>
                    {server.version && <span className="ws-version">{server.version}</span>}
                    <div className="ws-chips">
                      <span className={`ws-chip ${server.active ? "ok" : "off"}`}>
                        <span className={`status-dot ${server.active ? "" : "off"}`} />
                        {server.active ? "active" : "stopped"}
                      </span>
                      <span className={`ws-chip ${server.bootEnabled ? "ok" : "off"}`}>
                        boot: {server.bootState || (server.bootEnabled ? "enabled" : "disabled")}
                      </span>
                    </div>
                  </div>
                  <div className="ws-server-sub">
                    Service {server.name}
                    {server.configDir ? `, configuration in ${server.configDir}` : ""}
                  </div>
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
                <button
                  type="button"
                  className="btn secondary small"
                  disabled={busy === `${server.name}:enable` || busy === `${server.name}:disable`}
                  onClick={() => void act(server.name, server.bootEnabled ? "disable" : "enable")}
                >
                  {server.bootEnabled ? "Disable on boot" : "Enable on boot"}
                </button>
                {renderAction(server, "test", "Test config")}
                {server.logError && (
                  <button
                    type="button"
                    className="btn secondary small"
                    onClick={() => setLogs({ name: server.name, kind: "error", label: server.label })}
                  >
                    error.log
                  </button>
                )}
                {server.logAccess && (
                  <button
                    type="button"
                    className="btn secondary small"
                    onClick={() => setLogs({ name: server.name, kind: "access", label: server.label })}
                  >
                    access.log
                  </button>
                )}
                <button type="button" className="btn secondary small" onClick={() => setConfigOpen(true)}>
                  <Icon name="file" size={13} /> Config files
                </button>
                <div className="ws-grow" />
                <button type="button" className="btn danger small" onClick={() => setUninstall(server)}>
                  <Icon name="trash" size={13} /> Uninstall
                </button>
              </div>
            </div>
          ))
        )}
      </section>

      {nginx && (
        <section className="ws-section">
          <div className="ws-section-head">
            <h3>Sites</h3>
            <span className="ws-count">{sites.length}</span>
            <div className="ws-grow" />
            <button className="icon-button" title="Refresh sites" onClick={() => void load()}>
              <Icon name="refresh" size={15} />
            </button>
            <button className="btn primary small" onClick={() => setAddOpen(true)}>
              <Icon name="plus" size={13} /> Add site
            </button>
          </div>

          {sites.length === 0 ? (
            <EmptyState title="No sites yet" hint="Add a static site, a PHP app or a reverse proxy." />
          ) : (
            <div className="ws-sites">
              {sites.map((site) => (
                <div className="ws-site" key={site.configPath + site.name}>
                  <div className="ws-site-head">
                    <span className="ws-logo small">
                      <Icon name="globe" size={14} />
                    </span>
                    <div className="ws-site-titles">
                      <div className="ws-site-domain-row">
                        <span className="ws-site-domain">{siteTitle(site)}</span>
                        <div className="ws-chips">
                          <span className="ws-chip">{kindLabel(site.kind)}</span>
                          {site.default && <span className="ws-chip accent">Default</span>}
                          {site.https && (
                            <span className="ws-chip ok">
                              <Icon name="lock" size={11} /> HTTPS
                            </span>
                          )}
                          {site.kind === "proxy" && <span className="ws-chip accent">Proxy</span>}
                          {!site.enabled && <span className="ws-chip off">disabled</span>}
                        </div>
                      </div>
                      <div className="ws-site-sub">
                        {site.domains.length > 0 && <span>{site.domains.join(", ")}</span>}
                        {site.serverIp && <span className="mono">{site.serverIp}</span>}
                      </div>
                    </div>
                    <div className="ws-site-actions">
                      <button
                        className="icon-button"
                        title="Copy config path"
                        onClick={() => void copyText(site.configPath)}
                      >
                        <Icon name="copy" size={14} />
                      </button>
                      <button className="icon-button" title="Delete site" onClick={() => setRemoveSite(site)}>
                        <Icon name="trash" size={14} />
                      </button>
                    </div>
                  </div>

                  <div className="ws-site-rows">
                    {site.kind === "proxy" && site.proxyTarget && (
                      <div className="ws-site-row">
                        <span className="ws-site-label">Forwards to</span>
                        <span className="ws-site-value mono">{site.proxyTarget}</span>
                      </div>
                    )}
                    {site.folder && (
                      <div className="ws-site-row">
                        <span className="ws-site-label">Folder</span>
                        <span className="ws-site-value mono">{site.folder}</span>
                      </div>
                    )}
                    <div className="ws-site-row">
                      <span className="ws-site-label">Config</span>
                      <span className="ws-site-value">
                        <span className="mono">{site.configPath}</span>
                        {site.lines && <span className="text-faint"> — lines {site.lines}</span>}
                      </span>
                    </div>
                    <div className="ws-site-row">
                      <span className="ws-site-label">Logs</span>
                      <span className="ws-site-value">
                        <button
                          className="link-button"
                          onClick={() => setLogs({ name: "nginx", kind: "access", label: "Nginx" })}
                        >
                          Access log
                        </button>
                        <span className="text-faint"> · </span>
                        <button
                          className="link-button"
                          onClick={() => setLogs({ name: "nginx", kind: "error", label: "Nginx" })}
                        >
                          Error log
                        </button>
                        {site.sharedLogs && <span className="text-faint"> — shared with other sites</span>}
                      </span>
                    </div>
                    {site.certificate && (
                      <div className="ws-site-row">
                        <span className="ws-site-label">Certificate</span>
                        <span className="ws-site-value">
                          <span className="mono">{site.certificate.subject || site.certificate.path}</span>
                          {site.certificate.expires && (
                            <span className="text-faint">
                              {" "}
                              — expires {site.certificate.expires}
                              {site.certificate.days ? ` (in ${site.certificate.days} days)` : ""}
                            </span>
                          )}
                        </span>
                      </div>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      )}

      <section className="ws-section">
        <div className="ws-section-head">
          <h3>Listening ports</h3>
        </div>
        <p className="ws-hint">Ports 80 and 443, and every port a web server here listens on.</p>
        {ports.length === 0 ? (
          <p className="text-faint text-small">No web server listener detected.</p>
        ) : (
          <pre className="code-block ws-ports">{ports.map((port) => port.raw).join("\n")}</pre>
        )}
      </section>

      <section className="ws-section">
        <div className="ws-section-head">
          <h3>Available to install</h3>
        </div>
        <div className="ws-install-grid">
          {available.map((server) => (
            <div className="ws-install-card" key={server.name}>
              <h4>{server.label}</h4>
              <p>{server.description}</p>
              <div className="ws-install-foot">
                <button
                  type="button"
                  className="btn secondary small"
                  disabled={busy === `${server.name}:install`}
                  onClick={() => void act(server.name, "install")}
                >
                  {busy === `${server.name}:install` ? <Spinner size={12} /> : <Icon name="download" size={13} />}
                  Install
                </button>
              </div>
            </div>
          ))}
        </div>
      </section>

      {addOpen && (
        <AddSiteDialog serverId={props.serverId} onClose={() => setAddOpen(false)} onAdded={load} />
      )}

      {logs && (
        <LogsDialog serverId={props.serverId} name={logs.name} kind={logs.kind} label={logs.label} onClose={() => setLogs(null)} />
      )}

      {configOpen && (
        <ConfigFilesDialog serverId={props.serverId} files={configFiles} onClose={() => setConfigOpen(false)} />
      )}

      {uninstall && (
        <ConfirmDialog
          title={`Uninstall ${uninstall.label}`}
          message={
            <p>
              This removes the {uninstall.label} package and stops the service. Site files and configuration are
              left on disk.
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
              <span className="mono">{removeSite.domains[0] || removeSite.name}</span>. Files in the site folder are
              left untouched.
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

function AddSiteDialog(props: { serverId: string; onClose: () => void; onAdded: () => Promise<void> }) {
  const [domain, setDomain] = useState("");
  const [kind, setKind] = useState<SiteKind>("static");
  const [folder, setFolder] = useState("");
  const [target, setTarget] = useState("");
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

  const canSubmit = domain.trim() !== "" && (kind === "proxy" ? target.trim() !== "" : true);

  async function submit() {
    setBusy(true);
    setError("");
    try {
      const result = await api.addWebServerSite(props.serverId, input);
      toast(result.message || "Site added");
      await props.onAdded();
      props.onClose();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title="Add Nginx site"
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={busy}>
            Cancel
          </button>
          <button type="button" className="btn primary" onClick={() => void submit()} disabled={busy || !canSubmit}>
            {busy && <Spinner size={13} />} Add site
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
          Created with a welcome page if it doesn't exist yet. An existing folder is left as it is.
        </div>
      )}
      <div className="form-note">
        Saved to <span className="mono">/etc/nginx/sites-available/{input.domain || "example.com"}</span>. Nginx's
        configuration is tested before it reloads, and nothing changes if the test fails.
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

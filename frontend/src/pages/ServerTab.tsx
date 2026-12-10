import type { ServerRecord } from "../lib/types";
import { Icon } from "../components/ui";

export default function ServerTab(props: { server?: ServerRecord }) {
  const server = props.server;
  const title = server ? server.name : "Local terminal";

  return (
    <div className="service-shell">
      <aside className="service-sidebar">
        <div className="service-sidebar-title">{title}</div>
        <div className="service-sidebar-sub">
          {server ? `${server.username}@${server.host}` : "This machine"}
        </div>
        <nav className="sidebar-nav">
          <button className="nav-item active">
            <Icon name="dashboard" size={15} />
            <span>Overview</span>
          </button>
        </nav>
      </aside>
      <div className="service-main">
        <div className="content-scroll">
          <div className="page-header">
            <div>
              <h1 className="page-title">{title}</h1>
              <p className="page-subtitle">
                {server
                  ? `${server.username}@${server.host}:${server.port}`
                  : "Workspace on this computer"}
              </p>
            </div>
          </div>

          <div className="card">
            <div className="panel-title">Saved connection</div>
            {server ? (
              <dl className="kv-list">
                <dt>Host</dt>
                <dd className="mono">{server.host}</dd>
                <dt>Port</dt>
                <dd className="mono">{server.port}</dd>
                <dt>User</dt>
                <dd className="mono">{server.username}</dd>
                <dt>Authentication</dt>
                <dd>{server.authType === "key" ? "Private key" : "Password"}</dd>
                <dt>Group</dt>
                <dd>{server.groupName || "Ungrouped"}</dd>
              </dl>
            ) : (
              <p className="text-muted">
                A local command workspace will open here. It runs commands on this computer.
              </p>
            )}
          </div>

          <div className="card section-gap">
            <div className="panel-title">Server workspace</div>
            <p className="text-muted text-small">
              Overview, terminal, files, Docker, web server, databases, runtimes, cron,
              processes, users and firewall tools are being wired to the backend in the next
              phase. This tab already carries the real saved connection details above.
            </p>
          </div>
        </div>
      </div>
    </div>
  );
}

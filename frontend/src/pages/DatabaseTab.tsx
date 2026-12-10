import type { DatabaseRecord } from "../lib/types";
import { Icon } from "../components/ui";

export default function DatabaseTab(props: { database: DatabaseRecord }) {
  const db = props.database;
  const endpoint =
    db.engine === "sqlite"
      ? db.filePath || "—"
      : `${db.username}@${db.host}:${db.port}/${db.databaseName}`;

  return (
    <div className="service-shell">
      <aside className="service-sidebar">
        <div className="service-sidebar-title">{db.name}</div>
        <div className="service-sidebar-sub">{db.engine}</div>
        <nav className="sidebar-nav">
          <button className="nav-item active">
            <Icon name="database" size={15} />
            <span>Browse</span>
          </button>
        </nav>
      </aside>
      <div className="service-main">
        <div className="content-scroll">
          <div className="page-header">
            <div>
              <h1 className="page-title">{db.name}</h1>
              <p className="page-subtitle mono">{endpoint}</p>
            </div>
          </div>

          <div className="card">
            <div className="panel-title">Connection</div>
            <dl className="kv-list">
              <dt>Engine</dt>
              <dd>{db.engine}</dd>
              {db.engine === "sqlite" ? (
                <>
                  <dt>File</dt>
                  <dd className="mono">{db.filePath || "—"}</dd>
                </>
              ) : (
                <>
                  <dt>Host</dt>
                  <dd className="mono">
                    {db.host}:{db.port}
                  </dd>
                  <dt>User</dt>
                  <dd className="mono">{db.username}</dd>
                  <dt>Database</dt>
                  <dd className="mono">{db.databaseName}</dd>
                  <dt>Route</dt>
                  <dd>{db.serverId ? "Through saved server (SSH tunnel)" : "Direct"}</dd>
                </>
              )}
            </dl>
          </div>

          <div className="card section-gap">
            <div className="panel-title">Database workspace</div>
            <p className="text-muted text-small">
              Schema and table browsing, SQL queries, CSV export, roles, new tables and import
              are being wired to the database drivers in the next phase. The saved connection
              details above are real.
            </p>
          </div>
        </div>
      </div>
    </div>
  );
}

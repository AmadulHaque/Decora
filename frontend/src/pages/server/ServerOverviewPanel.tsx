import { useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import type { ServerOverview } from "../../lib/types";
import { Icon, Progress } from "../../components/ui";

export default function ServerOverviewPanel(props: { serverId?: string }) {
  const [overview, setOverview] = useState<ServerOverview | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);

  const load = useCallback(() => {
    setLoading(true);
    const request = props.serverId
      ? api.serverOverview(props.serverId)
      : api.localOverview();
    request
      .then((data) => {
        setOverview(data);
        setError("");
      })
      .catch((e) => setError(errorMessage(e)))
      .finally(() => setLoading(false));
  }, [props.serverId]);

  useEffect(load, [load]);

  if (error) {
    return (
      <div>
        <div className="form-error">{error}</div>
        <button className="btn secondary" style={{ marginTop: 12 }} onClick={load}>
          <Icon name="refresh" size={14} /> Retry
        </button>
      </div>
    );
  }

  if (!overview || loading) {
    return <p className="loading-line">Connecting and reading system status…</p>;
  }

  const serviceGroups = [
    { label: "Web server", names: ["nginx", "apache2", "httpd", "caddy"] },
    { label: "Database", names: ["postgresql", "mysql", "mariadb", "mongod", "redis-server"] },
    { label: "Docker", names: ["docker"] },
    { label: "Firewall", names: ["ufw", "firewalld", "nftables"] },
  ].map((group) => {
    const found = overview.services.filter((service) => group.names.includes(service.name));
    const active = found.filter((service) => service.active);
    return {
      ...group,
      found,
      active: active.length > 0,
      detail:
        found.length === 0
          ? "Not installed"
          : active.length > 0
            ? active.map((service) => service.name).join(", ")
            : found.map((service) => service.name).join(", "),
    };
  });

  return (
    <>
      <div className="metric-grid">
        <div className="metric">
          <div className="metric-label">CPU</div>
          <div className="metric-value">{overview.cpuPercent.toFixed(1)}%</div>
          <div className="metric-bar">
            <Progress value={overview.cpuPercent} />
          </div>
          <div className="metric-bar text-faint text-small">
            {overview.cores || "—"} cores · load {overview.load || "—"}
          </div>
        </div>
        <div className="metric">
          <div className="metric-label">Memory</div>
          <div className="metric-value">
            {overview.memoryUsed} <span className="text-faint">/ {overview.memoryTotal}</span>
          </div>
          <div className="metric-bar">
            <Progress value={overview.memoryPercent} />
          </div>
        </div>
        <div className="metric">
          <div className="metric-label">Swap</div>
          <div className="metric-value">
            {overview.swapUsed} <span className="text-faint">/ {overview.swapTotal}</span>
          </div>
          <div className="metric-bar">
            <Progress value={overview.swapPercent} tone="warning" />
          </div>
        </div>
        <div className="metric">
          <div className="metric-label">Uptime</div>
          <div className="metric-value" style={{ fontSize: "var(--fs-base)" }}>
            {overview.uptime || "—"}
          </div>
          <div className="metric-bar text-faint text-small">
            {overview.hostname} · {overview.arch}
          </div>
        </div>
      </div>

      <div className="card" style={{ marginBottom: 12 }}>
        <div className="card-head">
          <div className="panel-title" style={{ margin: 0 }}>
            Service status
          </div>
          <button className="btn ghost small" onClick={load}>
            <Icon name="refresh" size={12} /> Refresh
          </button>
        </div>
        <div className="service-grid">
          {serviceGroups.map((group) => (
            <div className={`service-card ${group.active ? "active" : ""}`} key={group.label}>
              <div className="service-card-head">
                <span className={`status-dot ${group.active ? "" : "off"}`} />
                <span>{group.label}</span>
              </div>
              <div className="service-card-detail">{group.detail}</div>
            </div>
          ))}
        </div>
      </div>

      <div className="two-col-even">
        <div className="card">
          <div className="panel-title">Disks</div>
          {overview.disks.length === 0 ? (
            <p className="text-muted text-small">No disk information available.</p>
          ) : (
            <div className="table-wrap">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Mount</th>
                    <th className="num">Size</th>
                    <th className="num">Used</th>
                    <th className="num">Free</th>
                    <th className="num">Use</th>
                  </tr>
                </thead>
                <tbody>
                  {overview.disks.map((disk) => (
                    <tr key={`${disk.filesystem}-${disk.mount}`}>
                      <td>
                        <div className="mono">{disk.mount}</div>
                        <div className="row-meta mono">{disk.filesystem}</div>
                      </td>
                      <td className="num">{disk.size}</td>
                      <td className="num">{disk.used}</td>
                      <td className="num">{disk.available}</td>
                      <td className="num">{disk.percent}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>

        <div className="card">
          <div className="panel-title">System</div>
          <dl className="kv-list">
            <dt>Hostname</dt>
            <dd>{overview.hostname}</dd>
            <dt>OS</dt>
            <dd>{overview.os || "—"}</dd>
            <dt>Kernel</dt>
            <dd className="mono">{overview.kernel}</dd>
            <dt>Arch</dt>
            <dd className="mono">{overview.arch}</dd>
            <dt>CPU</dt>
            <dd>{overview.cpuModel || "—"}</dd>
          </dl>
        </div>
      </div>

      <div className="card section-gap">
        <div className="panel-title">Network</div>
        {overview.network.length === 0 ? (
          <p className="text-muted text-small">No IPv4 addresses reported.</p>
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>Interface</th>
                  <th>Address</th>
                </tr>
              </thead>
              <tbody>
                {overview.network.map((network, index) => (
                  <tr key={`${network.name}-${index}`}>
                    <td className="mono">{network.name}</td>
                    <td className="mono">{network.address}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </>
  );
}

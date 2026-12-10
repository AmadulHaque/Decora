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

  return (
    <>
      <div className="metric-grid">
        <div className="metric">
          <div className="metric-label">CPU load</div>
          <div className="metric-value">{overview.load || "—"}</div>
          <div className="metric-bar text-faint text-small">{overview.cores || "—"} cores</div>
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

      {overview.services.length > 0 && (
        <div className="card" style={{ marginBottom: 12 }}>
          <div className="card-head">
            <div className="panel-title" style={{ margin: 0 }}>
              Service status
            </div>
            <button className="btn ghost small" onClick={load}>
              <Icon name="refresh" size={12} /> Refresh
            </button>
          </div>
          <div className="service-status-row">
            {overview.services.map((service) => (
              <span className="status-chip" key={service.name}>
                <span className={`status-dot ${service.active ? "" : "off"}`} />
                {service.name}
                <span className="text-faint">{service.active ? "active" : "inactive"}</span>
              </span>
            ))}
          </div>
        </div>
      )}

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

import { api } from "../../lib/api";
import { Icon } from "../../components/ui";
import { useCachedQuery } from "../../lib/cache";

export default function ServerSectionPanel(props: {
  serverId: string;
  section: string;
  title: string;
  description: string;
}) {
  const query = useCachedQuery<string>(
    `server:${props.serverId}:section:${props.section}`,
    () => api.serverSection(props.serverId, props.section),
  );
  const output = query.data ?? "";
  const load = query.refresh;

  return (
    <div>
      <div className="server-section-toolbar">
        <p className="text-faint text-small" style={{ margin: 0 }}>
          {props.description}
        </p>
        <div className="spacer" />
        <button className="btn secondary" onClick={load} disabled={query.refreshing}>
          <Icon name="refresh" size={14} /> Refresh
        </button>
      </div>

      {query.error && <div className="form-error">{query.error}</div>}
      {query.loading && !output ? (
        <p className="loading-line">Running {props.title.toLowerCase()} checks…</p>
      ) : (
        <pre className="code-block">{output.trim() || "No output returned."}</pre>
      )}
    </div>
  );
}

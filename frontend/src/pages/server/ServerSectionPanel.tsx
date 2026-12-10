import { useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import { Icon } from "../../components/ui";

export default function ServerSectionPanel(props: {
  serverId: string;
  section: string;
  title: string;
  description: string;
}) {
  const [output, setOutput] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);

  const load = useCallback(() => {
    setLoading(true);
    api
      .serverSection(props.serverId, props.section)
      .then((text) => {
        setOutput(text);
        setError("");
      })
      .catch((e) => setError(errorMessage(e)))
      .finally(() => setLoading(false));
  }, [props.serverId, props.section]);

  useEffect(load, [load]);

  return (
    <div>
      <div className="server-section-toolbar">
        <p className="text-faint text-small" style={{ margin: 0 }}>
          {props.description}
        </p>
        <div className="spacer" />
        <button className="btn secondary" onClick={load} disabled={loading}>
          <Icon name="refresh" size={14} /> Refresh
        </button>
      </div>

      {error && <div className="form-error">{error}</div>}
      {loading && !output ? (
        <p className="loading-line">Running {props.title.toLowerCase()} checks…</p>
      ) : (
        <pre className="code-block">{output.trim() || "No output returned."}</pre>
      )}
    </div>
  );
}

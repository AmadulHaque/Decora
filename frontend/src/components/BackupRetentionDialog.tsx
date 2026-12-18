import { useEffect, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { formatBytesHuman, formatDateTime, retentionLabel } from "../lib/backups";
import { toast } from "../lib/toast";
import type {
  BackupJob,
  BackupRetentionItem,
  BackupRetentionResult,
} from "../lib/types";
import { Icon, Modal, Spinner } from "./ui";

export default function BackupRetentionDialog(props: {
  job: BackupJob;
  onClose: () => void;
  onCleaned: () => void;
}) {
  const [items, setItems] = useState<BackupRetentionItem[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [cleaning, setCleaning] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<BackupRetentionResult | null>(null);

  useEffect(() => {
    let active = true;
    api
      .previewBackupRetention(props.job.id)
      .then((list) => {
        if (active) setItems(list);
      })
      .catch((e) => {
        if (active) setError(errorMessage(e));
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [props.job.id]);

  async function clean() {
    if (!items || items.length === 0) return;
    setCleaning(true);
    setError("");
    try {
      const outcome = await api.cleanBackupRetention(
        props.job.id,
        items.map((item) => item.runId),
      );
      setResult(outcome);
      setItems((prev) => (prev ?? []).filter((item) => !outcome.removed.some((r) => r.runId === item.runId)));
      props.onCleaned();
      if (outcome.removed.length > 0 && outcome.failed.length === 0) {
        toast(
          `Removed ${outcome.removed.length} old backup${outcome.removed.length === 1 ? "" : "s"}`,
        );
      }
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setCleaning(false);
    }
  }

  const failed = result?.failed ?? [];
  const hasItems = (items?.length ?? 0) > 0;
  const allDone = result !== null && failed.length === 0;

  return (
    <Modal
      title={`Clean old backups — ${props.job.name}`}
      onClose={props.onClose}
      wide
      className="bkp-retention-dialog"
      footer={
        result ? (
          <button className="btn primary" type="button" onClick={props.onClose}>
            Close
          </button>
        ) : (
          <>
            <button className="btn secondary" type="button" onClick={props.onClose} disabled={cleaning}>
              Cancel
            </button>
            <button
              className="btn danger-solid"
              type="button"
              disabled={loading || cleaning || !hasItems || allDone}
              onClick={() => void clean()}
            >
              {cleaning ? <Spinner size={13} /> : <Icon name="trash" size={13} />}
              Clean {items?.length ?? 0} backup{(items?.length ?? 0) === 1 ? "" : "s"}
            </button>
          </>
        )
      }
    >
      <div className="bkp-retention">
        <div className="bkp-retention-rule">
          <span className="bkp-badge">
            <Icon name="clock" size={12} /> {retentionLabel(props.job)}
          </span>
        </div>
        {error && <div className="form-error">{error}</div>}
        {loading ? (
          <div className="bkp-loading">
            <Spinner size={14} /> Checking which backups are beyond this rule…
          </div>
        ) : (
          <>
            {failed.length > 0 && (
              <div className="bkp-retention-failed">
                <div className="bkp-source-result-title">
                  <Icon name="warning" size={14} /> {failed.length} could not be removed
                </div>
                {failed.map((item) => (
                  <div className="bkp-retention-fail-row" key={item.runId}>
                    <span className="mono">{item.fileName}</span>
                    <span className="dom-tone-danger">{item.error}</span>
                  </div>
                ))}
              </div>
            )}
            {result && result.removed.length > 0 && (
              <div className="bkp-retention-removed">
                <Icon name="check" size={14} /> Removed {result.removed.length} old backup
                {result.removed.length === 1 ? "" : "s"}.
              </div>
            )}
            {!hasItems && failed.length === 0 ? (
              <div className="bkp-empty-inline">Nothing to delete under this retention rule.</div>
            ) : hasItems ? (
              <>
                <div className="bkp-retention-warning">
                  These Daystack-created backups will be removed from this computer and the server.
                  Files Decora did not create are never touched.
                </div>
                <div className="bkp-retention-list">
                  {items?.map((item) => (
                    <div className="bkp-retention-row" key={item.runId}>
                      <span className="bkp-retention-icon">
                        <Icon name="file" size={14} />
                      </span>
                      <div className="bkp-retention-main">
                        <div className="mono bkp-retention-name">{item.fileName}</div>
                        <div className="bkp-sub">
                          {formatDateTime(item.startedAt)} · {formatBytesHuman(item.sizeBytes)}
                        </div>
                        <div className="bkp-retention-paths mono">
                          {item.localPath && <span>Local: {item.localPath}</span>}
                          {item.remotePath && <span>Server: {item.remotePath}</span>}
                          {item.destinationDetail && <span>Destination: {item.destinationDetail}</span>}
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              </>
            ) : null}
          </>
        )}
      </div>
    </Modal>
  );
}

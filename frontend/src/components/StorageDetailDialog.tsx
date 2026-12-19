import { useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { toast } from "../lib/toast";
import type { StorageDetail, StorageEntry } from "../lib/types";
import { Icon, Modal, Spinner } from "./ui";

function formatTime(value?: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit", second: "2-digit" });
}

export default function StorageDetailDialog(props: {
  serverId?: string;
  mount?: string;
  onClose: () => void;
  onChanged?: () => void;
  onOpenFiles?: () => void;
}) {
  const initialMount = props.mount || "/";
  const [mount, setMount] = useState(initialMount);
  const [currentPath, setCurrentPath] = useState(initialMount);
  const [detail, setDetail] = useState<StorageDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [refresh, setRefresh] = useState(0);
  const [selected, setSelected] = useState<string[]>([]);
  const [confirming, setConfirming] = useState(false);
  const [deleting, setDeleting] = useState(false);

  useEffect(() => {
    setMount(initialMount);
    setCurrentPath(initialMount);
    setSelected([]);
    setConfirming(false);
  }, [initialMount]);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    setError("");
    api
      .serverStorageDetail(props.serverId, mount, currentPath)
      .then((next) => {
        if (!alive) return;
        setDetail(next);
      })
      .catch((e) => {
        if (!alive) return;
        setError(errorMessage(e));
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [props.serverId, mount, currentPath, refresh]);

  const openFolder = useCallback((target: string) => {
    setCurrentPath(target);
    setSelected([]);
    setConfirming(false);
  }, []);

  const toggleSelect = (entry: StorageEntry) => {
    if (!entry.deletable) return;
    setConfirming(false);
    setSelected((prev) =>
      prev.includes(entry.path) ? prev.filter((item) => item !== entry.path) : [...prev, entry.path],
    );
  };

  const manageable = (detail?.entries ?? []).filter((entry) => entry.deletable);
  const allSelected = manageable.length > 0 && manageable.every((entry) => selected.includes(entry.path));

  function toggleAll() {
    setConfirming(false);
    if (allSelected) {
      setSelected([]);
      return;
    }
    setSelected(manageable.map((entry) => entry.path));
  }

  async function deleteSelected() {
    if (!detail || selected.length === 0) return;
    setDeleting(true);
    try {
      const result = await api.serverStorageDelete(props.serverId, mount, selected);
      toast(result.message || "Entries deleted");
      setSelected([]);
      setConfirming(false);
      setRefresh((value) => value + 1);
      props.onChanged?.();
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setDeleting(false);
    }
  }

  const crumbs = detail?.crumbs ?? [];
  const topEntries = (detail?.entries ?? []).slice(0, 9);

  return (
    <Modal
      title="Storage root map"
      onClose={props.onClose}
      wide
      className="storage-modal"
      footer={
        <>
          {props.onOpenFiles && (
            <button type="button" className="btn secondary" onClick={props.onOpenFiles}>
              <Icon name="folder" size={13} /> Open Files
            </button>
          )}
          <button type="button" className="btn secondary" onClick={props.onClose}>
            Close
          </button>
        </>
      }
    >
      <div className="storage-dialog">
        <div className="storage-top">
          <div className="storage-crumbs" aria-label="Storage path">
            <button
              type="button"
              className="storage-up"
              disabled={!detail?.parent}
              title="Up one folder"
              aria-label="Up one folder"
              onClick={() => detail?.parent && openFolder(detail.parent)}
            >
              <Icon name="chevronLeft" size={14} />
            </button>
            {crumbs.map((crumb, index) => (
              <span className="storage-crumb-wrap" key={crumb.path}>
                {index > 0 && <span className="storage-crumb-sep">/</span>}
                <button
                  type="button"
                  className={`storage-crumb ${index === crumbs.length - 1 ? "current" : ""}`}
                  onClick={() => openFolder(crumb.path)}
                >
                  {crumb.name}
                </button>
              </span>
            ))}
          </div>
          <div className="ws-grow" />
          <div className="storage-mount-pill" title={detail?.filesystem || ""}>
            <Icon name="disk" size={13} />
            <span className="mono">{detail?.filesystem || "—"}</span>
            <strong>{detail?.mountPercent || "—"}</strong>
          </div>
          <button
            type="button"
            className="btn secondary small"
            onClick={() => setRefresh((value) => value + 1)}
            disabled={loading}
          >
            {loading ? <Spinner size={11} /> : <Icon name="refresh" size={12} />}
            Refresh
          </button>
        </div>

        {detail && (
          <div className="storage-summary">
            <div>
              <span>Current folder</span>
              <strong className="mono">{detail.path}</strong>
            </div>
            <div>
              <span>Mapped size</span>
              <strong>{detail.totalHuman}</strong>
            </div>
            <div>
              <span>Mount used</span>
              <strong>
                {detail.mountUsed} / {detail.mountSize}
              </strong>
            </div>
            <div>
              <span>Free</span>
              <strong>{detail.mountAvailable}</strong>
            </div>
          </div>
        )}

        {error && (
          <div className="form-error">
            {error}
            <button
              type="button"
              className="btn secondary small"
              onClick={() => setRefresh((value) => value + 1)}
            >
              Retry
            </button>
          </div>
        )}

        {detail?.warning && <div className="agent-hint">{detail.warning}</div>}

        {loading && !detail ? (
          <div className="ws-loading">
            <Spinner size={16} /> Mapping folders and sizes…
          </div>
        ) : detail ? (
          <>
            <div className="storage-map-block">
              <div className="storage-map-head">
                <span>Root map · largest items in this folder</span>
                <span className="text-faint text-small">Scanned {formatTime(detail.scannedAt)}</span>
              </div>
              {topEntries.length === 0 ? (
                <div className="storage-map-empty">This folder has no files or subfolders.</div>
              ) : (
                <>
                  <div className="storage-map" role="img" aria-label={`Storage root map for ${detail.path}`}>
                    {topEntries.map((entry, index) => (
                      <button
                        key={entry.path}
                        type="button"
                        className={`storage-map-seg seg-${index % 5}`}
                        style={{ width: `${Math.max(entry.percent, 1.2)}%` }}
                        title={`${entry.name} · ${entry.human} · ${entry.reason}`}
                        aria-label={`${entry.name}, ${entry.human}, ${entry.percent.toFixed(1)} percent`}
                        onClick={() => (entry.kind === "folder" ? openFolder(entry.path) : toggleSelect(entry))}
                      />
                    ))}
                  </div>
                  <div className="storage-map-legend">
                    {topEntries.slice(0, 5).map((entry, index) => (
                      <span key={entry.path} className="storage-map-legend-item">
                        <span className={`storage-dot seg-${index % 5}`} />
                        {entry.name} <em>{entry.percent.toFixed(0)}%</em>
                      </span>
                    ))}
                  </div>
                </>
              )}
            </div>

            <div className="storage-list-head">
              <label className="storage-select-all">
                <input
                  type="checkbox"
                  checked={allSelected}
                  disabled={manageable.length === 0}
                  onChange={toggleAll}
                />
                <span>Select manageable</span>
              </label>
              <span className="text-faint text-small">
                {detail.entries.length} item{detail.entries.length === 1 ? "" : "s"} · {manageable.length} manageable
              </span>
              <div className="ws-grow" />
              {selected.length > 0 && (
                <>
                  <span className="storage-selected-count">{selected.length} selected</span>
                  <button
                    type="button"
                    className="btn secondary small"
                    onClick={() => {
                      setSelected([]);
                      setConfirming(false);
                    }}
                  >
                    Clear
                  </button>
                  <button
                    type="button"
                    className="btn danger small"
                    onClick={() => setConfirming(true)}
                  >
                    <Icon name="trash" size={12} /> Delete selected
                  </button>
                </>
              )}
            </div>

            {detail.entries.length === 0 ? (
              <div className="svc-empty">This folder is empty.</div>
            ) : (
              <div className="storage-list">
                {detail.entries.map((entry) => {
                  const isSelected = selected.includes(entry.path);
                  return (
                    <div
                      className={`storage-row ${isSelected ? "selected" : ""} ${entry.protected ? "protected" : ""}`}
                      key={entry.path}
                    >
                      <input
                        type="checkbox"
                        checked={isSelected}
                        disabled={!entry.deletable}
                        aria-label={`Select ${entry.path}`}
                        title={entry.protected ? "Protected system path" : undefined}
                        onChange={() => toggleSelect(entry)}
                      />
                      <span className={`storage-row-icon ${entry.kind}`}>
                        <Icon name={entry.kind === "folder" ? "folder" : entry.kind === "link" ? "external" : "file"} size={15} />
                      </span>
                      <div className="storage-row-main">
                        {entry.kind === "folder" ? (
                          <button
                            type="button"
                            className="storage-row-name folder"
                            onClick={() => openFolder(entry.path)}
                          >
                            {entry.name}
                            <Icon name="chevronRight" size={11} />
                          </button>
                        ) : (
                          <span className="storage-row-name">{entry.name}</span>
                        )}
                        <span className="storage-row-reason">
                          {entry.reason}
                          {entry.protected && <span className="storage-protected-tag">Protected</span>}
                        </span>
                      </div>
                      <div className="storage-row-size">
                        <strong>{entry.human}</strong>
                        <span>{entry.percent.toFixed(1)}%</span>
                      </div>
                      <span className="storage-row-bar" aria-hidden="true">
                        <span style={{ width: `${Math.min(100, entry.percent)}%` }} />
                      </span>
                      {entry.deletable ? (
                        <button
                          type="button"
                          className="storage-row-delete"
                          title="Delete this entry"
                          aria-label={`Delete ${entry.name}`}
                          onClick={() => {
                            setSelected([entry.path]);
                            setConfirming(true);
                          }}
                        >
                          <Icon name="trash" size={12} />
                        </button>
                      ) : (
                        <span className="storage-row-lock" title="Protected — manage from its module">
                          <Icon name="lock" size={12} />
                        </span>
                      )}
                    </div>
                  );
                })}
              </div>
            )}

            {confirming && selected.length > 0 && (
              <div className="storage-confirm" role="alertdialog" aria-label="Confirm storage deletion">
                <div className="storage-confirm-head">
                  <span className="storage-confirm-icon">
                    <Icon name="warning" size={15} />
                  </span>
                  <div>
                    <strong>
                      Permanently delete {selected.length} selected item{selected.length === 1 ? "" : "s"}?
                    </strong>
                    <span>
                      This removes the files from the server immediately. It cannot be undone from
                      Decora.
                    </span>
                  </div>
                </div>
                <div className="storage-confirm-paths">
                  {selected.map((item) => (
                    <code key={item}>{item}</code>
                  ))}
                </div>
                <div className="storage-confirm-actions">
                  <button
                    type="button"
                    className="btn secondary small"
                    onClick={() => setConfirming(false)}
                    disabled={deleting}
                  >
                    Cancel
                  </button>
                  <button
                    type="button"
                    className="btn danger-solid small"
                    onClick={() => void deleteSelected()}
                    disabled={deleting}
                  >
                    {deleting ? <Spinner size={12} /> : <Icon name="trash" size={12} />}
                    Delete permanently
                  </button>
                </div>
              </div>
            )}
          </>
        ) : null}
      </div>
    </Modal>
  );
}

import { useEffect, useMemo, useRef, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { progressPercent } from "../lib/domains";
import type {
  DomainImportPreview,
  DomainJobStatus,
} from "../lib/types";
import { Icon, Modal, Spinner } from "./ui";

export default function DomainImportDialog(props: {
  job: DomainJobStatus | null;
  onClose: () => void;
  onImport: (text: string) => Promise<void>;
  onCancel: (jobId: string) => Promise<void>;
}) {
  const [text, setText] = useState("");
  const [preview, setPreview] = useState<DomainImportPreview | null>(null);
  const [previewing, setPreviewing] = useState(false);
  const [previewError, setPreviewError] = useState("");
  const [error, setError] = useState("");
  const [starting, setStarting] = useState(false);
  const fileRef = useRef<HTMLInputElement | null>(null);

  const job = props.job;
  const running = job?.status === "running";
  const finished = job !== null && job?.status !== "running";

  useEffect(() => {
    setPreviewError("");
    if (!text.trim()) {
      setPreview(null);
      setPreviewing(false);
      return;
    }
    let active = true;
    setPreviewing(true);
    const timer = window.setTimeout(() => {
      api
        .previewDomainImport(text)
        .then((next) => {
          if (!active) return;
          setPreview(next);
          setPreviewError("");
        })
        .catch((err) => {
          if (!active) return;
          setPreview(null);
          setPreviewError(errorMessage(err));
        })
        .finally(() => {
          if (active) setPreviewing(false);
        });
    }, 220);
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, [text]);

  const invalidRows = useMemo(() => {
    if (finished && job?.invalidRows) return job.invalidRows;
    return preview?.invalidRows ?? [];
  }, [finished, job, preview]);

  async function loadFile(file: File | undefined) {
    setError("");
    if (!file) return;
    try {
      const content = await file.text();
      setText(content);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      if (fileRef.current) fileRef.current.value = "";
    }
  }

  async function start() {
    setError("");
    if (!text.trim()) {
      setError("Paste at least one domain.");
      return;
    }
    if (preview && preview.new === 0) {
      setError("Nothing new to import.");
      return;
    }
    setStarting(true);
    try {
      await props.onImport(text);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setStarting(false);
    }
  }

  async function cancel() {
    if (!job) return;
    setError("");
    try {
      await props.onCancel(job.id);
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  function close() {
    if (running) return;
    props.onClose();
  }

  const canStart =
    !running &&
    !starting &&
    text.trim().length > 0 &&
    (preview === null || preview.new > 0);

  return (
    <Modal
      title="Import domains"
      onClose={close}
      wide
      className="dom-import-dialog"
      footer={
        running ? (
          <>
            <span className="dom-job-inline">
              <Spinner size={13} /> Importing {job?.done ?? 0} / {job?.total ?? 0}
            </span>
            <button className="btn secondary" type="button" onClick={() => void cancel()}>
              Cancel import
            </button>
          </>
        ) : finished ? (
          <button className="btn primary" type="button" onClick={close}>
            Close
          </button>
        ) : (
          <>
            <button className="btn secondary" type="button" onClick={props.onClose}>
              Cancel
            </button>
            <button
              className="btn primary"
              type="button"
              disabled={!canStart}
              onClick={() => void start()}
            >
              {starting && <Spinner size={13} />}
              {preview ? `Import ${preview.new} domain${preview.new === 1 ? "" : "s"}` : "Import"}
            </button>
          </>
        )
      }
    >
      <div className="dom-import">
        <label className="field">
          <span>Domains or CSV</span>
          <textarea
            rows={9}
            className="mono dom-import-text"
            disabled={running}
            placeholder={"example.com\nshop.example.org\nor: domain, registrar, expiry, auto-renew"}
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
        </label>

        <div className="dom-import-row">
          <label className="btn secondary small" style={{ cursor: running ? "default" : "pointer" }}>
            <Icon name="upload" size={13} /> Choose CSV file
            <input
              ref={fileRef}
              type="file"
              accept=".csv,text/csv,text/plain"
              hidden
              disabled={running}
              onChange={(e) => void loadFile(e.target.files?.[0])}
            />
          </label>
          {running && (
            <span className="dom-progress-pill">
              <Spinner size={12} /> {progressPercent(job?.done ?? 0, job?.total ?? 0)}%
            </span>
          )}
        </div>

        {previewing && (
          <div className="dom-import-preview">
            <Spinner size={13} /> Checking rows…
          </div>
        )}
        {previewError && <div className="form-error">{previewError}</div>}

        {!running && !finished && preview && (
          <div className="dom-import-summary" aria-live="polite">
            <span><strong>{preview.total}</strong> rows</span>
            <span><strong>{preview.new}</strong> new</span>
            <span><strong>{preview.duplicates}</strong> duplicates skipped</span>
            <span className={preview.invalid > 0 ? "dom-tone-danger" : ""}>
              <strong>{preview.invalid}</strong> invalid
            </span>
          </div>
        )}

        {finished && job && (
          <div className={`dom-import-result ${job.status}`} aria-live="polite">
            <div className="dom-import-result-title">
              <Icon
                name={job.status === "done" ? "check" : "warning"}
                size={14}
              />
              {job.message || (job.status === "cancelled" ? "Import cancelled" : job.status === "done" ? "Import complete" : job.status)}
            </div>
            <div className="dom-import-summary">
              <span><strong>{job.added ?? 0}</strong> added</span>
              <span><strong>{job.skipped ?? 0}</strong> duplicates skipped</span>
              <span className={(job.invalid ?? 0) > 0 ? "dom-tone-danger" : ""}>
                <strong>{job.invalid ?? 0}</strong> invalid
              </span>
            </div>
          </div>
        )}

        {invalidRows.length > 0 && (!running) && (
          <div className="dom-invalid-list">
            <div className="dom-mini-title">Rows that need attention</div>
            <div className="dom-invalid-scroll">
              {invalidRows.map((row) => (
                <div className="dom-invalid-row" key={`${row.row}-${row.value}`}>
                  <span className="dom-invalid-line">Line {row.row}</span>
                  <span className="mono dom-invalid-value">{row.value}</span>
                  <span className="dom-invalid-message">{row.message}</span>
                </div>
              ))}
            </div>
          </div>
        )}

        {error && <div className="form-error">{error}</div>}
      </div>
    </Modal>
  );
}

import { useState } from "react";
import { errorMessage } from "../../lib/api";
import {
  autoRenewLabel,
  expiryDaysText,
  expiryStatusLabel,
  expiryTone,
  formatCheckedAt,
  formatDateOnly,
} from "../../lib/domains";
import type { DomainDetail } from "../../lib/types";
import { Icon, Spinner } from "../../components/ui";

const DNS_TYPES = ["A", "AAAA", "CNAME", "MX", "TXT", "NS"];

function dotClass(tone: string): string {
  switch (tone) {
    case "ok":
      return "";
    case "warn":
      return "warn";
    case "danger":
      return "error";
    default:
      return "off";
  }
}

export default function DomainDetailView(props: {
  detail?: DomainDetail;
  loading: boolean;
  error: string;
  onBack: () => void;
  onEdit: () => void;
  onDelete: () => void;
  onCheckAll: () => Promise<void>;
  onCheckSSL: () => Promise<void>;
  onLookupRDAP: () => Promise<void>;
  onLookupDNS: () => Promise<void>;
  onUseExpiryDate: (date: string) => Promise<void>;
  onDismissAlerts: () => Promise<void>;
}) {
  const [busy, setBusy] = useState<
    "all" | "ssl" | "rdap" | "dns" | "expiry" | "dismiss" | null
  >(null);
  const [actionError, setActionError] = useState("");

  async function run(
    key: "all" | "ssl" | "rdap" | "dns" | "expiry" | "dismiss",
    action: () => Promise<void>,
  ) {
    setBusy(key);
    setActionError("");
    try {
      await action();
    } catch (e) {
      setActionError(errorMessage(e));
    } finally {
      setBusy(null);
    }
  }

  const detail = props.detail;
  const domain = detail?.domain;

  return (
    <div className="scroll-page">
      <div className="page-pad">
        <div className="page-narrow dom-page dom-detail">
          <div className="dom-detail-head">
            <div className="dom-detail-title">
              <button
                type="button"
                className="btn ghost small"
                onClick={props.onBack}
              >
                <Icon name="chevronLeft" size={13} /> Domains
              </button>
              <span className="dom-hero-mark">
                <Icon name="globe" size={18} />
              </span>
              <div className="dom-detail-title-text">
                <div className="dom-detail-name-row">
                  <h2>{domain?.name ?? "Domain"}</h2>
                  {domain && (
                    <span className={`dom-status-chip dom-tone-${expiryTone(domain.expiryStatus)}`}>
                      <span className={`status-dot ${dotClass(expiryTone(domain.expiryStatus))}`} />
                      {domain.expiryStatus === "unknown"
                        ? "No expiry date"
                        : expiryStatusLabel(domain.expiryStatus)}
                    </span>
                  )}
                </div>
                {domain && (
                  <div className="dom-hero-meta">
                    <span>
                      <Icon name="receipt" size={12} /> {domain.registrar || "No registrar"}
                    </span>
                    <span>
                      <Icon name="clock" size={12} /> {expiryDaysText(domain.daysLeft)}
                    </span>
                  </div>
                )}
              </div>
            </div>
            {domain && (
              <div className="dom-detail-actions">
                <button
                  type="button"
                  className="btn secondary small"
                  disabled={busy !== null}
                  onClick={() => void run("all", props.onCheckAll)}
                >
                  {busy === "all" ? <Spinner size={12} /> : <Icon name="refresh" size={13} />}
                  Check now
                </button>
                <button type="button" className="btn secondary small" onClick={props.onEdit}>
                  <Icon name="edit" size={13} /> Edit
                </button>
                <button
                  type="button"
                  className="icon-button danger"
                  aria-label={`Delete ${domain.name}`}
                  title="Delete domain"
                  onClick={props.onDelete}
                >
                  <Icon name="trash" size={14} />
                </button>
              </div>
            )}
          </div>

          {(props.error || actionError) && (
            <div className="form-error dom-error">{props.error || actionError}</div>
          )}

          {props.loading && !detail ? (
            <div className="service-card dom-loading">
              <Spinner size={14} /> Loading domain…
            </div>
          ) : !detail || !domain ? (
            <div className="service-card dom-empty-card">
              <div className="dom-card-empty">Domain not found.</div>
            </div>
          ) : (
            <div className="dom-detail-grid">
              <section className="card dom-card">
                <div className="dom-card-head">
                  <div className="panel-title">
                    <Icon name="info" size={14} /> Overview
                  </div>
                </div>
                <div className="dom-kv-grid">
                  <div className="dom-kv">
                    <span>Registrar</span>
                    <strong>{domain.registrar || "—"}</strong>
                  </div>
                  <div className="dom-kv">
                    <span>Expiry date</span>
                    <strong className={`dom-tone-${expiryTone(domain.expiryStatus)}`}>
                      {formatDateOnly(domain.expiryDate)}
                    </strong>
                    <em>{expiryDaysText(domain.daysLeft)}</em>
                  </div>
                  <div className="dom-kv">
                    <span>Auto-renew</span>
                    <strong>{autoRenewLabel(domain.autoRenew)}</strong>
                  </div>
                  <div className="dom-kv">
                    <span>Linked server</span>
                    <strong>{domain.serverName || "Not linked"}</strong>
                  </div>
                  <div className="dom-kv">
                    <span>Site or project</span>
                    <strong>{domain.siteName || "—"}</strong>
                  </div>
                  <div className="dom-kv dom-kv-wide">
                    <span>Notes</span>
                    <strong>{domain.notes || "—"}</strong>
                  </div>
                </div>
              </section>

              <section className="card dom-card">
                <div className="dom-card-head">
                  <div className="panel-title">
                    <Icon name="shield" size={14} /> SSL certificate
                  </div>
                  <button
                    type="button"
                    className="btn secondary small"
                    disabled={busy !== null}
                    onClick={() => void run("ssl", props.onCheckSSL)}
                  >
                    {busy === "ssl" ? <Spinner size={12} /> : <Icon name="refresh" size={13} />}
                    Check now
                  </button>
                </div>
                {!detail.ssl ? (
                  <div className="dom-card-empty">Not checked yet.</div>
                ) : (
                  <>
                    <div className="dom-card-status-row">
                      <span className={`dom-status-chip dom-tone-${expiryTone(detail.ssl.status)}`}>
                        <span className={`status-dot ${dotClass(expiryTone(detail.ssl.status))}`} />
                        {detail.ssl.status === "problem"
                          ? "Certificate problem"
                          : expiryStatusLabel(detail.ssl.status)}
                      </span>
                      <span className="dom-days dom-tone-${expiryTone(detail.ssl.status)}">
                        {detail.ssl.status === "problem"
                          ? detail.ssl.notAfter
                            ? `Certificate ends ${formatDateOnly(detail.ssl.notAfter)}`
                            : "Could not read certificate"
                          : expiryDaysText(detail.ssl.daysLeft, "SSL expires")}
                      </span>
                    </div>
                    {detail.ssl.errorMessage && (
                      <DomainErrorDetails
                        title="Certificate verification failed"
                        message={detail.ssl.errorMessage}
                      />
                    )}
                    <dl className="kv-list dom-kv-list">
                      <dt>Issuer</dt>
                      <dd>{detail.ssl.issuer || "—"}</dd>
                      <dt>Valid from</dt>
                      <dd>{formatDateOnly(detail.ssl.notBefore)}</dd>
                      <dt>Valid until</dt>
                      <dd>
                        {formatDateOnly(detail.ssl.notAfter)}
                        {detail.ssl.daysLeft !== undefined && (
                          <span className={`dom-inline-days dom-tone-${expiryTone(detail.ssl.status)}`}>
                            {expiryDaysText(detail.ssl.daysLeft)}
                          </span>
                        )}
                      </dd>
                      <dt>Alternate names</dt>
                      <dd>
                        {detail.ssl.sans.length > 0 ? (
                          <div className="dom-san-list">
                            {detail.ssl.sans.map((san) => (
                              <span className="dom-san mono" key={san}>
                                {san}
                              </span>
                            ))}
                          </div>
                        ) : (
                          "—"
                        )}
                      </dd>
                    </dl>
                    <div className="dom-checked-line">
                      <Icon name="clock" size={12} /> Checked {formatCheckedAt(detail.ssl.checkedAt)}
                    </div>
                  </>
                )}
              </section>

              <section className="card dom-card">
                <div className="dom-card-head">
                  <div className="panel-title">
                    <Icon name="network" size={14} /> DNS records
                  </div>
                  <button
                    type="button"
                    className="btn secondary small"
                    disabled={busy !== null}
                    onClick={() => void run("dns", props.onLookupDNS)}
                  >
                    {busy === "dns" ? <Spinner size={12} /> : <Icon name="refresh" size={13} />}
                    Refresh
                  </button>
                </div>
                {!detail.dns ? (
                  <div className="dom-card-empty">No DNS lookup yet.</div>
                ) : (
                  <>
                    {detail.dns.errorMessage && (
                      <DomainErrorDetails
                        title="DNS lookup failed"
                        message={detail.dns.errorMessage}
                      />
                    )}
                    <div className="dom-dns-groups">
                      {DNS_TYPES.map((type) => {
                        const values = detail.dns?.records?.[type] ?? [];
                        if (values.length === 0) return null;
                        return (
                          <div className="dom-dns-group" key={type}>
                            <span className="dom-dns-type mono">{type}</span>
                            <div className="dom-dns-values">
                              {values.map((value, index) => (
                                <span className="dom-dns-value mono" key={`${type}-${index}`}>
                                  {value}
                                </span>
                              ))}
                            </div>
                          </div>
                        );
                      })}
                      {DNS_TYPES.every(
                        (type) => (detail.dns?.records?.[type] ?? []).length === 0,
                      ) && <div className="dom-card-empty">No records found.</div>}
                    </div>
                    <div className="dom-checked-line">
                      <Icon name="clock" size={12} />
                      {detail.dns.cached ? "Last cached result · " : "Checked "}
                      {formatCheckedAt(detail.dns.checkedAt)}
                    </div>
                  </>
                )}
              </section>

              <section className="card dom-card">
                <div className="dom-card-head">
                  <div className="panel-title">
                    <Icon name="link" size={14} /> Registration lookup
                  </div>
                  <button
                    type="button"
                    className="btn secondary small"
                    disabled={busy !== null}
                    onClick={() => void run("rdap", props.onLookupRDAP)}
                  >
                    {busy === "rdap" ? <Spinner size={12} /> : <Icon name="refresh" size={13} />}
                    Refresh
                  </button>
                </div>
                {!detail.rdap ? (
                  <div className="dom-card-empty">No registration lookup yet.</div>
                ) : (
                  <>
                    <div className="dom-card-status-row">
                      <span className="dom-status-chip dom-tone-muted">
                        {(detail.rdap.source || "rdap").toUpperCase()}
                      </span>
                      {detail.rdap.cached && (
                        <span className="dom-sub">Showing last cached result</span>
                      )}
                    </div>
                    {detail.rdap.errorMessage && (
                      <DomainErrorDetails
                        title="Registration lookup failed"
                        message={detail.rdap.errorMessage}
                      />
                    )}
                    <dl className="kv-list dom-kv-list">
                      <dt>Registrar</dt>
                      <dd>{detail.rdap.registrar || "—"}</dd>
                      <dt>Created</dt>
                      <dd>{formatDateOnly(detail.rdap.createdDate)}</dd>
                      <dt>Expiry</dt>
                      <dd>
                        {formatDateOnly(detail.rdap.expiryDate)}
                        {detail.rdap.expiryDate && (
                          <button
                            type="button"
                            className="btn secondary small dom-use-expiry"
                            disabled={busy !== null}
                            onClick={() =>
                              void run("expiry", () =>
                                props.onUseExpiryDate(
                                  (detail.rdap?.expiryDate ?? "").slice(0, 10),
                                ),
                              )
                            }
                          >
                            {busy === "expiry" ? <Spinner size={11} /> : <Icon name="check" size={12} />}
                            Use this expiry date
                          </button>
                        )}
                      </dd>
                      <dt>Status</dt>
                      <dd>
                        {detail.rdap.status.length > 0 ? (
                          <div className="dom-tag-list">
                            {detail.rdap.status.map((item) => (
                              <span className="dom-tag" key={item}>
                                {item}
                              </span>
                            ))}
                          </div>
                        ) : (
                          "—"
                        )}
                      </dd>
                      <dt>Name servers</dt>
                      <dd>
                        {detail.rdap.nameServers.length > 0 ? (
                          <div className="dom-dns-values">
                            {detail.rdap.nameServers.map((item) => (
                              <span className="dom-dns-value mono" key={item}>
                                {item}
                              </span>
                            ))}
                          </div>
                        ) : (
                          "—"
                        )}
                      </dd>
                    </dl>
                    <div className="dom-checked-line">
                      <Icon name="clock" size={12} /> Checked {formatCheckedAt(detail.rdap.checkedAt)}
                    </div>
                  </>
                )}
              </section>

              <section className="card dom-card dom-alerts-card">
                <div className="dom-card-head">
                  <div className="panel-title">
                    <Icon name="warning" size={14} /> Alert history
                    <span className="home-section-count">{detail.alerts.length}</span>
                  </div>
                  {detail.alerts.some((alert) => !alert.dismissedAt) && (
                    <button
                      type="button"
                      className="btn secondary small"
                      disabled={busy !== null}
                      onClick={() => void run("dismiss", props.onDismissAlerts)}
                    >
                      {busy === "dismiss" ? <Spinner size={12} /> : null}
                      Dismiss alerts
                    </button>
                  )}
                </div>
                {detail.alerts.length === 0 ? (
                  <div className="dom-card-empty">No alerts yet.</div>
                ) : (
                  <div className="dom-alert-history">
                    {detail.alerts.map((alert) => (
                      <div className="dom-alert-history-row" key={alert.id}>
                        <span
                          className={`status-dot ${
                            alert.dismissedAt
                              ? "off"
                              : alert.kind === "ssl"
                                ? "warn"
                                : "error"
                          }`}
                        />
                        <div className="dom-alert-history-main">
                          <div className="dom-alert-history-title">
                            {alert.kind === "ssl" ? "SSL certificate" : "Domain expiry"}
                            <span className="text-faint">
                              {" "}
                              · {alert.thresholdDays}-day alert · expires{" "}
                              {formatDateOnly(alert.expiryDate)}
                            </span>
                          </div>
                          <div className="dom-sub">
                            Fired {formatCheckedAt(alert.firedAt)}
                          </div>
                        </div>
                        <span
                          className={`dom-badge ${alert.dismissedAt ? "dom-badge-muted" : "dom-badge-alert"}`}
                        >
                          {alert.dismissedAt ? "Dismissed" : "Active"}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </section>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function DomainErrorDetails(props: { title: string; message: string }) {
  return (
    <div className="dom-problem">
      <Icon name="warning" size={14} />
      <div className="dom-problem-main">
        <div className="dom-problem-title">{props.title}</div>
        <details className="dom-error-details">
          <summary>Show details</summary>
          <pre>{props.message}</pre>
        </details>
      </div>
    </div>
  );
}

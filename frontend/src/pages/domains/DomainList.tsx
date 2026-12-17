import {
  autoRenewShort,
  expiryDaysText,
  expiryStatusLabel,
  expiryTone,
  formatCheckedDate,
  formatDateOnly,
} from "../../lib/domains";
import type {
  DomainAlert,
  DomainJobStatus,
  DomainListResult,
  DomainRecord,
  DomainSummary,
} from "../../lib/types";
import { EmptyState, Icon, Spinner } from "../../components/ui";

export const DOMAIN_FILTERS: { id: string; label: string }[] = [
  { id: "all", label: "All" },
  { id: "expiring_soon", label: "Expiring soon" },
  { id: "expired", label: "Expired" },
  { id: "auto_renew_off", label: "Auto-renew off" },
  { id: "linked_server", label: "Linked server" },
];

export const DOMAIN_SORTS: { id: string; label: string }[] = [
  { id: "expiry", label: "Expiry" },
  { id: "name", label: "Name" },
  { id: "registrar", label: "Registrar" },
];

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

export default function DomainList(props: {
  summary?: DomainSummary;
  alerts: DomainAlert[];
  list?: DomainListResult;
  loading: boolean;
  error: string;
  filter: string;
  sort: string;
  search: string;
  checkAllJob: DomainJobStatus | null;
  importJob: DomainJobStatus | null;
  onSearch: (value: string) => void;
  onFilter: (value: string) => void;
  onSort: (value: string) => void;
  onOpen: (id: string) => void;
  onAdd: () => void;
  onImport: () => void;
  onCheckAll: () => void;
  onCancelCheckAll: () => void;
  onDismissAlerts: (domainId: string) => void;
  onExport: () => void;
  onLoadMore: () => void;
  onClearFilters: () => void;
}) {
  const summary = props.summary;
  const activeAlerts = props.alerts.filter((alert) => !alert.dismissedAt);
  const list = props.list;
  const domains = list?.domains ?? [];
  const total = list?.total ?? 0;
  const filtered = props.search.trim() !== "" || props.filter !== "all";
  const checkRunning = props.checkAllJob?.status === "running";
  const importRunning = props.importJob?.status === "running";

  return (
    <div className="scroll-page">
      <div className="page-pad">
        <div className="page-narrow dom-page">
          <section className="dom-hero">
            <div className="dom-hero-main">
              <span className="dom-hero-mark">
                <Icon name="globe" size={21} />
              </span>
              <div className="dom-hero-text">
                <div className="dom-hero-title-row">
                  <h2>Domains</h2>
                  {activeAlerts.length > 0 && (
                    <span className="dom-badge dom-badge-alert">
                      <Icon name="warning" size={11} /> {activeAlerts.length}{" "}
                      {activeAlerts.length === 1 ? "alert" : "alerts"}
                    </span>
                  )}
                </div>
                <div className="dom-hero-meta">
                  {(summary?.autoRenewOff ?? 0) > 0 && (
                    <span>
                      <Icon name="clock" size={12} /> {summary?.autoRenewOff} auto-renew off
                    </span>
                  )}
                </div>
              </div>
            </div>
            <div className="dom-hero-stats">
              <div className="dom-hero-stat">
                <span>Total</span>
                <strong>{summary?.total ?? 0}</strong>
              </div>
              <div className="dom-hero-stat">
                <span>Expiring soon</span>
                <strong className={(summary?.expiringSoon ?? 0) > 0 ? "dom-tone-warn" : ""}>
                  {summary?.expiringSoon ?? 0}
                </strong>
              </div>
              <div className="dom-hero-stat">
                <span>Expired</span>
                <strong className={(summary?.expired ?? 0) > 0 ? "dom-tone-danger" : ""}>
                  {summary?.expired ?? 0}
                </strong>
              </div>
              <div className="dom-hero-stat">
                <span>SSL soon</span>
                <strong
                  className={
                    (summary?.sslExpired ?? 0) > 0
                      ? "dom-tone-danger"
                      : (summary?.sslExpiringSoon ?? 0) > 0
                        ? "dom-tone-warn"
                        : ""
                  }
                >
                  {(summary?.sslExpiringSoon ?? 0) + (summary?.sslExpired ?? 0)}
                </strong>
              </div>
            </div>
          </section>

          {activeAlerts.length > 0 && (
            <section className="dom-alert-banner" aria-label="Domain alerts">
              <div className="dom-alert-head">
                <Icon name="warning" size={15} />
                <strong>
                  {activeAlerts.length} active {activeAlerts.length === 1 ? "alert" : "alerts"}
                </strong>
              </div>
              <div className="dom-alert-list">
                {activeAlerts.map((alert) => (
                  <div className="dom-alert-row" key={alert.id}>
                    <button
                      type="button"
                      className="dom-alert-main"
                      onClick={() => props.onOpen(alert.domainId)}
                    >
                      <span className={`status-dot ${alert.kind === "ssl" ? "warn" : "error"}`} />
                      <span className="dom-alert-domain">{alert.domainName}</span>
                      <span className="dom-alert-copy">
                        {alert.kind === "ssl" ? "SSL certificate" : "Domain"} expires{" "}
                        {formatDateOnly(alert.expiryDate)}
                      </span>
                    </button>
                    <button
                      type="button"
                      className="btn ghost small"
                      aria-label={`Dismiss alerts for ${alert.domainName}`}
                      onClick={() => props.onDismissAlerts(alert.domainId)}
                    >
                      Dismiss
                    </button>
                  </div>
                ))}
              </div>
            </section>
          )}

          <div className="dom-toolbar">
            <div className="filter-search dom-search">
              <Icon name="search" size={13} />
              <input
                aria-label="Search domains"
                placeholder="Search domains"
                value={props.search}
                onChange={(e) => props.onSearch(e.target.value)}
              />
            </div>
            <div className="dom-filter-chips" role="group" aria-label="Filter domains">
              {DOMAIN_FILTERS.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  className={`chip ${props.filter === item.id ? "active" : ""}`}
                  aria-pressed={props.filter === item.id}
                  onClick={() => props.onFilter(item.id)}
                >
                  {item.label}
                </button>
              ))}
            </div>
            <select
              className="dom-sort-select"
              aria-label="Sort domains"
              value={props.sort}
              onChange={(e) => props.onSort(e.target.value)}
            >
              {DOMAIN_SORTS.map((item) => (
                <option key={item.id} value={item.id}>
                  Sort: {item.label}
                </option>
              ))}
            </select>
          </div>

          <div className="home-section-head dom-list-head">
            <div className="home-section-title">
              <Icon name="list" size={15} />
              Domains
              <span className="home-section-count">{total}</span>
            </div>
            <div className="home-section-actions">
              {checkRunning && (
                <button
                  type="button"
                  className="btn ghost small dom-cancel-btn"
                  onClick={props.onCancelCheckAll}
                >
                  Cancel
                </button>
              )}
              <button
                type="button"
                className="btn secondary small"
                onClick={props.onExport}
              >
                <Icon name="download" size={13} /> Export
              </button>
              <button
                type="button"
                className="btn secondary small"
                onClick={props.onImport}
                disabled={importRunning}
              >
                {importRunning ? (
                  <Spinner size={12} />
                ) : (
                  <Icon name="upload" size={13} />
                )}
                {importRunning
                  ? `Import ${props.importJob?.done ?? 0}/${props.importJob?.total ?? 0}`
                  : "Import"}
              </button>
              <button
                type="button"
                className="btn secondary small"
                onClick={props.onCheckAll}
                disabled={checkRunning || total === 0}
              >
                {checkRunning ? (
                  <Spinner size={12} />
                ) : (
                  <Icon name="refresh" size={13} />
                )}
                {checkRunning
                  ? `Checking ${props.checkAllJob?.done ?? 0}/${props.checkAllJob?.total ?? 0}`
                  : "Check all"}
              </button>
              <button
                type="button"
                className="btn primary small"
                onClick={props.onAdd}
              >
                <Icon name="plus" size={13} /> Add domain
              </button>
            </div>
          </div>

          {props.error && <div className="form-error dom-error">{props.error}</div>}

          {props.loading && !list ? (
            <div className="service-card dom-loading">
              <Spinner size={14} /> Loading domains…
            </div>
          ) : domains.length === 0 ? (
            <div className="service-card dom-empty-card">
              {filtered || total > 0 ? (
                <EmptyState
                  title="No domains match these filters."
                  mark={<Icon name="filter" size={20} />}
                  action={
                    <button className="btn secondary" onClick={props.onClearFilters}>
                      Clear filters
                    </button>
                  }
                />
              ) : (
                <EmptyState
                  title="Add your first domain"
                  mark={<Icon name="globe" size={20} />}
                  action={
                    <button className="btn primary" onClick={props.onAdd}>
                      <Icon name="plus" size={13} /> Add domain
                    </button>
                  }
                />
              )}
            </div>
          ) : (
            <>
              <div className="service-card dom-table-card">
                <div className="dom-table-wrap">
                  <table className="data-table dom-table">
                    <thead>
                      <tr>
                        <th>Domain</th>
                        <th>Registrar</th>
                        <th>Expiry</th>
                        <th>Auto-renew</th>
                        <th>SSL</th>
                        <th>Server</th>
                        <th>Last checked</th>
                      </tr>
                    </thead>
                    <tbody>
                      {domains.map((domain) => (
                        <DomainRow
                          key={domain.id}
                          domain={domain}
                          onOpen={props.onOpen}
                        />
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
              <div className="dom-list-foot">
                <span className="text-faint text-small">
                  Showing {domains.length} of {total}
                </span>
                {domains.length < total && (
                  <button className="btn secondary small" onClick={props.onLoadMore}>
                    Load more
                  </button>
                )}
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  );
}

function DomainRow(props: { domain: DomainRecord; onOpen: (id: string) => void }) {
  const domain = props.domain;
  const tone = expiryTone(domain.expiryStatus);
  const ssl = domain.ssl;
  const sslTone = ssl ? expiryTone(ssl.status) : "muted";
  const autoDot =
    domain.autoRenew === "on" ? "" : domain.autoRenew === "off" ? "warn" : "off";

  return (
    <tr
      className="clickable dom-row"
      role="button"
      tabIndex={0}
      onClick={() => props.onOpen(domain.id)}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          props.onOpen(domain.id);
        }
      }}
    >
      <td>
        <div className="dom-name-cell">
          <span className="dom-row-avatar">
            <Icon name="globe" size={13} />
          </span>
          <div>
            <div className="row-title dom-name">{domain.name}</div>
            {domain.siteName && <div className="dom-sub">{domain.siteName}</div>}
          </div>
        </div>
      </td>
      <td className="muted">{domain.registrar || "—"}</td>
      <td>
        <div className={`dom-days dom-tone-${tone}`}>
          {expiryDaysText(domain.daysLeft)}
        </div>
        <div className="dom-sub">{formatDateOnly(domain.expiryDate)}</div>
      </td>
      <td>
        <span className={`dom-badge autorenew-${domain.autoRenew}`}>
          <span className={`status-dot ${autoDot}`} />
          {autoRenewShort(domain.autoRenew)}
        </span>
      </td>
      <td>
        {ssl ? (
          <>
            <div className={`dom-days dom-tone-${sslTone}`}>
              {ssl.status === "problem"
                ? "Certificate problem"
                : expiryDaysText(ssl.daysLeft, "SSL expires")}
            </div>
            <div className="dom-sub">
              {ssl.notAfter ? formatDateOnly(ssl.notAfter) : expiryStatusLabel(ssl.status)}
            </div>
          </>
        ) : (
          <span className="dom-sub">Not checked</span>
        )}
      </td>
      <td className="muted">{domain.serverName || "—"}</td>
      <td className="muted">
        {ssl?.checkedAt ? formatCheckedDate(ssl.checkedAt) : "—"}
      </td>
    </tr>
  );
}

export { dotClass };

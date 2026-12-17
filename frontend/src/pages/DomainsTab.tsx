import { useCallback, useEffect, useRef, useState } from "react";
import { EventsOn } from "../../wailsjs/runtime/runtime";
import { api, errorMessage } from "../lib/api";
import { useCachedQuery } from "../lib/cache";
import { formatDateOnly } from "../lib/domains";
import { toast } from "../lib/toast";
import type {
  DomainAlert,
  DomainDetail,
  DomainJobStatus,
  DomainListResult,
  DomainRecord,
  DomainSummary,
  ServerRecord,
} from "../lib/types";
import DomainForm from "../components/DomainForm";
import DomainImportDialog from "../components/DomainImportDialog";
import ConfirmDialog from "../components/ConfirmDialog";
import DomainList from "./domains/DomainList";
import DomainDetailView from "./domains/DomainDetail";

export default function DomainsTab(props: {
  refreshKey: number;
  servers: ServerRecord[];
  selectedId?: string;
  onSelect: (id?: string) => void;
  onDataChanged: () => void;
}) {
  const [searchInput, setSearchInput] = useState("");
  const [search, setSearch] = useState("");
  const [filter, setFilter] = useState("all");
  const [sort, setSort] = useState("expiry");
  const [limit, setLimit] = useState(200);
  const [refreshTick, setRefreshTick] = useState(0);
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<DomainRecord | undefined>();
  const [importOpen, setImportOpen] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<DomainRecord | null>(null);
  const [importJob, setImportJob] = useState<DomainJobStatus | null>(null);
  const [checkAllJob, setCheckAllJob] = useState<DomainJobStatus | null>(null);
  const [actionError, setActionError] = useState("");
  const finishedJobs = useRef<Set<string>>(new Set());

  const refreshKey = props.refreshKey + refreshTick;

  useEffect(() => {
    const timer = window.setTimeout(() => setSearch(searchInput.trim()), 220);
    return () => window.clearTimeout(timer);
  }, [searchInput]);

  const summaryQuery = useCachedQuery<DomainSummary>(
    "domains:summary",
    () => api.getDomainsSummary(),
    refreshKey,
  );
  const alertsQuery = useCachedQuery<DomainAlert[]>(
    "domains:alerts",
    () => api.getDomainAlerts(),
    refreshKey,
  );
  const filterKey = `${search}|${filter}|${sort}|${limit}`;
  const listQuery = useCachedQuery<DomainListResult>(
    `domains:list:${filterKey}`,
    () =>
      api.getDomains({
        search: search || undefined,
        filter,
        sort,
        limit,
        offset: 0,
      }),
    refreshKey,
  );
  const detailKey = props.selectedId ? `domains:detail:${props.selectedId}` : "";
  const detailQuery = useCachedQuery<DomainDetail>(
    detailKey,
    () => api.getDomainDetail(props.selectedId as string),
    refreshKey,
    Boolean(props.selectedId),
  );

  const bump = useCallback(() => {
    setRefreshTick((tick) => tick + 1);
    props.onDataChanged();
  }, [props.onDataChanged]);

  useEffect(() => {
    const offJob = EventsOn("domains:job", (payload: unknown) => {
      const job = payload as DomainJobStatus;
      if (!job || !job.id) return;
      if (job.kind === "import") setImportJob(job);
      else if (job.kind === "check-all") setCheckAllJob(job);
      if (job.status === "running" || finishedJobs.current.has(job.id)) return;
      finishedJobs.current.add(job.id);
      if (job.kind === "import") {
        if (job.status === "done") {
          const skipped = job.skipped ? ` · ${job.skipped} duplicate${job.skipped === 1 ? "" : "s"} skipped` : "";
          const invalid = job.invalid ? ` · ${job.invalid} invalid` : "";
          toast(`Imported ${job.added ?? 0} domain${(job.added ?? 0) === 1 ? "" : "s"}${skipped}${invalid}`, {
            tone: job.invalid ? "info" : "success",
          });
        } else if (job.status === "cancelled") {
          toast("Import cancelled", { tone: "info" });
        } else {
          toast(job.message || "Import failed", { tone: "error" });
        }
      } else if (job.kind === "check-all") {
        if (job.status === "done") {
          toast(
            job.failed > 0
              ? `Checked ${job.total} domain${job.total === 1 ? "" : "s"} · ${job.failed} need attention`
              : `Checked ${job.total} domain${job.total === 1 ? "" : "s"}`,
            { tone: job.failed > 0 ? "info" : "success" },
          );
        } else if (job.status === "cancelled") {
          toast("Check cancelled", { tone: "info" });
        } else {
          toast(job.message || "Check failed", { tone: "error" });
        }
      }
      bump();
    });
    const offAlert = EventsOn("domains:alert", (payload: unknown) => {
      const alert = payload as DomainAlert;
      if (alert?.domainName) {
        toast(
          `${alert.domainName}: ${alert.kind === "ssl" ? "SSL certificate" : "domain"} expires ${formatDateOnly(alert.expiryDate)}`,
          { tone: "info" },
        );
      }
      bump();
    });
    return () => {
      if (typeof offJob === "function") offJob();
      if (typeof offAlert === "function") offAlert();
    };
  }, [bump]);

  async function startCheckAll() {
    setActionError("");
    try {
      const job = await api.checkAllDomains();
      finishedJobs.current.delete(job.id);
      setCheckAllJob(job);
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }

  async function cancelCheckAll() {
    if (!checkAllJob) return;
    setActionError("");
    try {
      await api.cancelDomainJob(checkAllJob.id);
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }

  async function startImport(text: string) {
    const job = await api.importDomains(text);
    finishedJobs.current.delete(job.id);
    setImportJob(job);
  }

  async function cancelImport(jobId: string) {
    await api.cancelDomainJob(jobId);
  }

  async function dismissAlerts(domainId: string) {
    setActionError("");
    try {
      await api.dismissDomainAlerts(domainId);
      toast("Alerts dismissed");
      bump();
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }

  async function exportCSV() {
    setActionError("");
    try {
      const path = await api.saveDomainsCSV();
      toast(`Exported domains to ${path}`);
    } catch (e) {
      setActionError(errorMessage(e));
    }
  }

  async function saveDomain(domain: DomainRecord) {
    setFormOpen(false);
    setEditing(undefined);
    toast(`Saved “${domain.name}”`);
    if (props.selectedId) await detailQuery.revalidate();
    bump();
  }

  async function deleteDomain(domain: DomainRecord) {
    await api.deleteDomain(domain.id);
    toast(`Deleted “${domain.name}”`);
    setPendingDelete(null);
    if (props.selectedId === domain.id) props.onSelect(undefined);
    bump();
  }

  async function checkAllOnDetail() {
    if (!props.selectedId) return;
    await api.checkDomain(props.selectedId);
    toast("Checks updated");
    await detailQuery.revalidate();
    bump();
  }

  async function checkSSL() {
    if (!props.selectedId) return;
    await api.checkDomainSSL(props.selectedId);
    toast("SSL certificate checked");
    await detailQuery.revalidate();
    bump();
  }

  async function lookupRDAP() {
    if (!props.selectedId) return;
    await api.lookupDomainRDAP(props.selectedId);
    toast("Registration lookup updated");
    await detailQuery.revalidate();
    bump();
  }

  async function lookupDNS() {
    if (!props.selectedId) return;
    await api.lookupDomainDNS(props.selectedId);
    toast("DNS records updated");
    await detailQuery.revalidate();
    bump();
  }

  async function useExpiryDate(date: string) {
    const domain = detailQuery.data?.domain;
    if (!domain) return;
    await api.updateDomain(domain.id, {
      name: domain.name,
      registrar: domain.registrar || undefined,
      expiryDate: date,
      autoRenew: domain.autoRenew,
      serverId: domain.serverId || undefined,
      siteName: domain.siteName || undefined,
      notes: domain.notes || undefined,
    });
    toast(`Expiry date set to ${formatDateOnly(date)}`);
    await detailQuery.revalidate();
    bump();
  }

  async function dismissDetailAlerts() {
    if (!props.selectedId) return;
    await api.dismissDomainAlerts(props.selectedId);
    toast("Alerts dismissed");
    await detailQuery.revalidate();
    bump();
  }

  const listError =
    actionError || listQuery.error || (!props.selectedId ? "" : detailQuery.error);

  return (
    <>
      {props.selectedId ? (
        <DomainDetailView
          detail={detailQuery.data}
          loading={detailQuery.loading}
          error={listError}
          onBack={() => props.onSelect(undefined)}
          onEdit={() => {
            if (detailQuery.data?.domain) {
              setEditing(detailQuery.data.domain);
              setFormOpen(true);
            }
          }}
          onDelete={() => {
            if (detailQuery.data?.domain) setPendingDelete(detailQuery.data.domain);
          }}
          onCheckAll={checkAllOnDetail}
          onCheckSSL={checkSSL}
          onLookupRDAP={lookupRDAP}
          onLookupDNS={lookupDNS}
          onUseExpiryDate={useExpiryDate}
          onDismissAlerts={dismissDetailAlerts}
        />
      ) : (
        <DomainList
          summary={summaryQuery.data}
          alerts={alertsQuery.data ?? []}
          list={listQuery.data}
          loading={listQuery.loading}
          error={listError}
          filter={filter}
          sort={sort}
          search={searchInput}
          checkAllJob={checkAllJob}
          importJob={importJob}
          onSearch={setSearchInput}
          onFilter={setFilter}
          onSort={setSort}
          onOpen={(id) => props.onSelect(id)}
          onAdd={() => {
            setEditing(undefined);
            setFormOpen(true);
          }}
          onImport={() => setImportOpen(true)}
          onCheckAll={() => void startCheckAll()}
          onCancelCheckAll={() => void cancelCheckAll()}
          onDismissAlerts={(domainId) => void dismissAlerts(domainId)}
          onExport={() => void exportCSV()}
          onLoadMore={() => setLimit((value) => value + 200)}
          onClearFilters={() => {
            setSearchInput("");
            setSearch("");
            setFilter("all");
          }}
        />
      )}

      {formOpen && (
        <DomainForm
          editing={editing}
          servers={props.servers}
          onClose={() => {
            setFormOpen(false);
            setEditing(undefined);
          }}
          onSaved={(domain) => void saveDomain(domain)}
          onOpenExisting={(id) => {
            setFormOpen(false);
            setEditing(undefined);
            if (id) props.onSelect(id);
          }}
        />
      )}

      {importOpen && (
        <DomainImportDialog
          job={importJob}
          onClose={() => {
            setImportOpen(false);
            if (importJob && importJob.status !== "running") setImportJob(null);
          }}
          onImport={startImport}
          onCancel={cancelImport}
        />
      )}

      {pendingDelete && (
        <ConfirmDialog
          title="Delete domain?"
          message={
            <p>
              Delete <strong>{pendingDelete.name}</strong>? This removes the domain, its SSL
              checks, lookups and alerts from Decora. Registrar and DNS are not changed.
            </p>
          }
          warning="This cannot be undone."
          confirmLabel="Delete domain"
          danger
          onConfirm={() => deleteDomain(pendingDelete)}
          onClose={() => setPendingDelete(null)}
        />
      )}
    </>
  );
}

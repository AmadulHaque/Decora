import { useCallback, useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import { toast } from "../../lib/toast";
import type {
  ListeningPortInfo,
  ProcessInfo,
  ProcessesStatus,
  ServicesStatus,
  SystemService,
} from "../../lib/types";
import { Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";

type Tab = "processes" | "services" | "ports";

const STATE_OPTIONS = [
  { value: "all", label: "All" },
  { value: "failed", label: "Failed" },
  { value: "running", label: "Running" },
  { value: "inactive", label: "Inactive" },
];

function processArgs(process: ProcessInfo): string {
  if (process.name && process.command.startsWith(process.name + " ")) {
    return process.command.slice(process.name.length + 1);
  }
  return process.command === process.name ? "" : process.command;
}

export default function ServerProcesses(props: { serverId: string; reloadKey?: number }) {
  const [tab, setTab] = useState<Tab>("processes");
  const [processes, setProcesses] = useState<ProcessesStatus | null>(null);
  const [services, setServices] = useState<ServicesStatus | null>(null);
  const [ports, setPorts] = useState<ListeningPortInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const [processFilter, setProcessFilter] = useState("");
  const [serviceFilter, setServiceFilter] = useState("");
  const [portFilter, setPortFilter] = useState("");
  const [serviceState, setServiceState] = useState("all");
  const [hideKernel, setHideKernel] = useState(true);
  const [autoRefresh, setAutoRefresh] = useState(false);
  const [suspended, setSuspended] = useState<Set<number>>(() => new Set());
  const [viewer, setViewer] = useState<{ title: string; text: string } | null>(null);
  const [confirmProcess, setConfirmProcess] = useState<{
    process: ProcessInfo;
    action: "term" | "kill";
    label: string;
    message: string;
  } | null>(null);
  const [confirmService, setConfirmService] = useState<SystemService | null>(null);

  const loadProcesses = useCallback(
    async (silent = false) => {
      if (!silent) setLoading(true);
      setError("");
      try {
        setProcesses(await api.processesStatus(props.serverId));
      } catch (e) {
        setError(errorMessage(e));
      } finally {
        if (!silent) setLoading(false);
      }
    },
    [props.serverId],
  );

  const loadServices = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setServices(await api.servicesStatus(props.serverId));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [props.serverId]);

  const loadPorts = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setPorts(await api.listeningPorts(props.serverId));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [props.serverId]);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const [processList, serviceList, portList] = await Promise.all([
        api.processesStatus(props.serverId),
        api.servicesStatus(props.serverId),
        api.listeningPorts(props.serverId),
      ]);
      setProcesses(processList);
      setServices(serviceList);
      setPorts(portList);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [props.serverId]);

  useEffect(() => {
    void loadAll();
  }, [loadAll, props.reloadKey]);

  useEffect(() => {
    if (!autoRefresh || tab !== "processes") return;
    const id = window.setInterval(() => {
      void loadProcesses(true);
    }, 3000);
    return () => window.clearInterval(id);
  }, [autoRefresh, tab, loadProcesses]);

  const filteredProcesses = useMemo(() => {
    const list = processes?.processes ?? [];
    const needle = processFilter.trim().toLowerCase();
    return list.filter((process) => {
      if (hideKernel && process.kernel) return false;
      if (!needle) return true;
      return (
        String(process.pid).includes(needle) ||
        process.user.toLowerCase().includes(needle) ||
        process.name.toLowerCase().includes(needle) ||
        process.command.toLowerCase().includes(needle)
      );
    });
  }, [processes, processFilter, hideKernel]);

  const filteredServices = useMemo(() => {
    const list = services?.services ?? [];
    const needle = serviceFilter.trim().toLowerCase();
    return list.filter((service) => {
      if (serviceState === "failed" && !service.failed) return false;
      if (serviceState === "running" && !service.active) return false;
      if (serviceState === "inactive" && service.active) return false;
      if (!needle) return true;
      return service.name.toLowerCase().includes(needle) || service.description.toLowerCase().includes(needle);
    });
  }, [services, serviceFilter, serviceState]);

  const filteredPorts = useMemo(() => {
    const needle = portFilter.trim().toLowerCase();
    return (ports ?? []).filter(
      (port) =>
        !needle ||
        String(port.port).includes(needle) ||
        port.proto.toLowerCase().includes(needle) ||
        port.process.toLowerCase().includes(needle) ||
        port.address.toLowerCase().includes(needle),
    );
  }, [ports, portFilter]);

  const processAct = useCallback(
    async (process: ProcessInfo, action: string): Promise<boolean> => {
      const key = `p:${process.pid}:${action}`;
      setBusy(key);
      try {
        const result = await api.processAction(props.serverId, process.pid, action);
        toast(result.message || "Done");
        await loadProcesses();
        return true;
      } catch (e) {
        toast(errorMessage(e), { tone: "error" });
        return false;
      } finally {
        setBusy("");
      }
    },
    [props.serverId, loadProcesses],
  );

  const serviceAct = useCallback(
    async (service: SystemService, action: string) => {
      const key = `s:${service.unit}:${action}`;
      setBusy(key);
      try {
        const result = await api.serviceAction(props.serverId, service.unit, action);
        toast(result.message || "Done");
        await loadServices();
      } catch (e) {
        toast(errorMessage(e), { tone: "error" });
      } finally {
        setBusy("");
      }
    },
    [props.serverId, loadServices],
  );

  const openServiceViewer = useCallback(
    async (service: SystemService, action: "status" | "logs" | "unit") => {
      const key = `v:${service.unit}:${action}`;
      setBusy(key);
      try {
        const result = await api.serviceAction(props.serverId, service.unit, action);
        const suffix = action === "status" ? "status" : action === "logs" ? "log" : "unit file";
        setViewer({ title: `${service.name} ${suffix}`, text: result.output });
      } catch (e) {
        toast(errorMessage(e), { tone: "error" });
      } finally {
        setBusy("");
      }
    },
    [props.serverId],
  );

  async function openDetails(process: ProcessInfo) {
    const key = `d:${process.pid}`;
    setBusy(key);
    try {
      setViewer({ title: `Process ${process.pid}`, text: await api.processDetails(props.serverId, process.pid) });
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function toggleSuspend(process: ProcessInfo) {
    const isSuspended = suspended.has(process.pid);
    const ok = await processAct(process, isSuspended ? "cont" : "stop");
    if (!ok) return;
    setSuspended((previous) => {
      const next = new Set(previous);
      if (isSuspended) next.delete(process.pid);
      else next.add(process.pid);
      return next;
    });
  }

  function refresh() {
    if (tab === "processes") void loadProcesses();
    else if (tab === "services") void loadServices();
    else void loadPorts();
  }

  const summary =
    tab === "processes" && processes
      ? `${processes.total} processes${processes.load ? `, load ${processes.load}` : ""}`
      : "";

  return (
    <div className="svc-page">
      <div className="svc-subbar">
        <div className="segmented">
          <button type="button" className={tab === "processes" ? "active" : ""} onClick={() => setTab("processes")}>
            <Icon name="activity" size={14} /> Processes
          </button>
          <button type="button" className={tab === "services" ? "active" : ""} onClick={() => setTab("services")}>
            <Icon name="gear" size={14} /> Services
            {services && services.failed > 0 && <span className="svc-fail-badge">{services.failed} failed</span>}
          </button>
          <button type="button" className={tab === "ports" ? "active" : ""} onClick={() => setTab("ports")}>
            <Icon name="network" size={14} /> Listening ports
          </button>
        </div>
        <div className="ws-grow" />
        {summary && <span className="proc-summary">{summary}</span>}
        {loading && <Spinner size={14} />}
      </div>

      {tab === "processes" && (
        <div className="svc-rowbar">
          <div className="filter-search proc-filter">
            <Icon name="search" size={13} />
            <input
              value={processFilter}
              placeholder="Filter by command, user or PID"
              onChange={(event) => setProcessFilter(event.target.value)}
            />
          </div>
          <div className="ws-grow" />
          <label className="svc-check">
            <input type="checkbox" checked={hideKernel} onChange={(event) => setHideKernel(event.target.checked)} />
            Hide kernel threads
          </label>
          <label className="svc-check">
            <input type="checkbox" checked={autoRefresh} onChange={(event) => setAutoRefresh(event.target.checked)} />
            Auto refresh
          </label>
          <button type="button" className="icon-button" title="Refresh" onClick={refresh} disabled={loading}>
            {loading ? <Spinner size={14} /> : <Icon name="refresh" size={15} />}
          </button>
        </div>
      )}

      {tab === "services" && (
        <div className="svc-rowbar">
          <div className="filter-search proc-filter">
            <Icon name="search" size={13} />
            <input
              value={serviceFilter}
              placeholder="Filter services"
              onChange={(event) => setServiceFilter(event.target.value)}
            />
          </div>
          <select
            className="text-input svc-select proc-state-select"
            value={serviceState}
            onChange={(event) => setServiceState(event.target.value)}
          >
            {STATE_OPTIONS.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
          <div className="ws-grow" />
          <button type="button" className="icon-button" title="Refresh" onClick={refresh} disabled={loading}>
            {loading ? <Spinner size={14} /> : <Icon name="refresh" size={15} />}
          </button>
        </div>
      )}

      {tab === "ports" && (
        <div className="svc-rowbar">
          <div className="filter-search proc-filter">
            <Icon name="search" size={13} />
            <input
              value={portFilter}
              placeholder="Filter ports, process or address"
              onChange={(event) => setPortFilter(event.target.value)}
            />
          </div>
          <div className="ws-grow" />
          <button type="button" className="icon-button" title="Refresh" onClick={refresh} disabled={loading}>
            {loading ? <Spinner size={14} /> : <Icon name="refresh" size={15} />}
          </button>
        </div>
      )}

      {error && <div className="form-error">{error}</div>}

      {tab === "processes" && (
        <div className="svc-card proc-table-wrap">
          <table className="data-table proc-table processes-table">
            <thead>
              <tr>
                <th>PID</th>
                <th>User</th>
                <th className="proc-num">CPU% ↓</th>
                <th className="proc-num">MEM%</th>
                <th>RSS</th>
                <th>Uptime</th>
                <th>Command</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {filteredProcesses.map((process) => (
                <tr key={process.pid}>
                  <td className="proc-pid">{process.pid}</td>
                  <td>{process.user}</td>
                  <td className="proc-num">{process.cpu.toFixed(1)}</td>
                  <td className="proc-num">{process.mem.toFixed(1)}</td>
                  <td className="proc-mono">{process.rss}</td>
                  <td className="proc-mono text-faint">{process.uptime}</td>
                  <td className="proc-command-cell">
                    <div className="proc-command">
                      <span className="proc-name">{process.name || process.command.split(" ")[0]}</span>
                      {processArgs(process) && <span className="proc-args mono">{processArgs(process)}</span>}
                    </div>
                  </td>
                  <td>
                    <div className="proc-actions">
                      <button
                        type="button"
                        className="icon-button small"
                        title="Process details"
                        disabled={busy === `d:${process.pid}`}
                        onClick={() => void openDetails(process)}
                      >
                        <Icon name="info" size={14} />
                      </button>
                      <button
                        type="button"
                        className="icon-button small"
                        title={suspended.has(process.pid) ? "Resume process" : "Suspend process"}
                        disabled={busy.startsWith(`p:${process.pid}:`)}
                        onClick={() => void toggleSuspend(process)}
                      >
                        <Icon name={suspended.has(process.pid) ? "play" : "pause"} size={14} />
                      </button>
                      <button
                        type="button"
                        className="icon-button small danger"
                        title="Stop process (SIGTERM)"
                        onClick={() =>
                          setConfirmProcess({
                            process,
                            action: "term",
                            label: "Stop process",
                            message: `Send SIGTERM to ${process.name || process.pid}? The process can clean up before exiting.`,
                          })
                        }
                      >
                        <Icon name="stop" size={14} />
                      </button>
                      <button
                        type="button"
                        className="icon-button small danger"
                        title="Kill process (SIGKILL)"
                        onClick={() =>
                          setConfirmProcess({
                            process,
                            action: "kill",
                            label: "Kill process",
                            message: `Send SIGKILL to ${process.name || process.pid}? The process cannot clean up.`,
                          })
                        }
                      >
                        <Icon name="target" size={14} />
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
              {filteredProcesses.length === 0 && (
                <tr>
                  <td colSpan={8} className="table-empty">
                    No matching processes.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}

      {tab === "services" && (
        <div className="svc-card proc-table-wrap">
          <table className="data-table proc-table services-table">
            <thead>
              <tr>
                <th>Service</th>
                <th>State</th>
                <th>Boot</th>
                <th>Description</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {filteredServices.map((service) => (
                <tr key={service.unit}>
                  <td className="mono">{service.name}</td>
                  <td>
                    <span className="proc-state">
                      <span className={`status-dot ${service.failed ? "error" : service.active ? "" : "off"}`} />
                      {service.state}
                    </span>
                  </td>
                  <td>
                    <span className={`proc-boot ${service.boot === "enabled" ? "on" : ""}`}>{service.boot}</span>
                  </td>
                  <td className="text-muted proc-desc">{service.description}</td>
                  <td>
                    <div className="proc-actions">
                      <button
                        type="button"
                        className="icon-button small"
                        title={service.active ? "Stop service" : "Start service"}
                        disabled={busy.startsWith(`s:${service.unit}:`)}
                        onClick={() => {
                          if (service.active) setConfirmService(service);
                          else void serviceAct(service, "start");
                        }}
                      >
                        <Icon name={service.active ? "power" : "play"} size={14} />
                      </button>
                      {service.boot === "enabled" && (
                        <button
                          type="button"
                          className="btn ghost small"
                          disabled={busy.startsWith(`s:${service.unit}:`)}
                          onClick={() => void serviceAct(service, "disable")}
                        >
                          Disable
                        </button>
                      )}
                      {service.boot === "disabled" && (
                        <button
                          type="button"
                          className="btn ghost small"
                          disabled={busy.startsWith(`s:${service.unit}:`)}
                          onClick={() => void serviceAct(service, "enable")}
                        >
                          Enable
                        </button>
                      )}
                      <button
                        type="button"
                        className="btn ghost small"
                        disabled={busy.startsWith(`v:${service.unit}:`)}
                        onClick={() => void openServiceViewer(service, "status")}
                      >
                        <Icon name="info" size={13} /> Status
                      </button>
                      <button
                        type="button"
                        className="btn ghost small"
                        disabled={busy.startsWith(`v:${service.unit}:`)}
                        onClick={() => void openServiceViewer(service, "logs")}
                      >
                        <Icon name="file" size={13} /> tail
                      </button>
                      <button
                        type="button"
                        className="btn ghost small"
                        disabled={busy.startsWith(`v:${service.unit}:`)}
                        onClick={() => void openServiceViewer(service, "unit")}
                      >
                        <Icon name="file" size={13} /> Unit
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
              {filteredServices.length === 0 && (
                <tr>
                  <td colSpan={5} className="table-empty">
                    No matching services.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}

      {tab === "ports" && (
        <div className="svc-card proc-table-wrap">
          <table className="data-table proc-table ports-table">
            <thead>
              <tr>
                <th>Proto</th>
                <th>Port</th>
                <th>Address</th>
                <th>Process</th>
                <th>PID</th>
              </tr>
            </thead>
            <tbody>
              {filteredPorts.map((port) => (
                <tr key={`${port.proto}:${port.address}:${port.port}:${port.pid}`}>
                  <td>
                    <span className="proc-proto">{port.proto}</span>
                  </td>
                  <td className="proc-mono proc-port">{port.port}</td>
                  <td className="proc-mono">{port.address}</td>
                  <td>{port.process || "—"}</td>
                  <td className="proc-mono proc-pid">{port.pid || "—"}</td>
                </tr>
              ))}
              {filteredPorts.length === 0 && (
                <tr>
                  <td colSpan={5} className="table-empty">
                    No matching listening ports.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}

      {viewer && (
        <Modal
          title={viewer.title}
          onClose={() => setViewer(null)}
          wide
          footer={
            <button type="button" className="btn secondary" onClick={() => setViewer(null)}>
              Close
            </button>
          }
        >
          <pre className="code-block ws-log">{viewer.text}</pre>
        </Modal>
      )}

      {confirmProcess && (
        <ConfirmDialog
          title={confirmProcess.label}
          message={<p>{confirmProcess.message}</p>}
          confirmLabel={confirmProcess.label}
          danger
          onConfirm={async () => {
            const result = await api.processAction(props.serverId, confirmProcess.process.pid, confirmProcess.action);
            toast(result.message || "Done");
            await loadProcesses();
          }}
          onClose={() => setConfirmProcess(null)}
        />
      )}

      {confirmService && (
        <ConfirmDialog
          title={`Stop ${confirmService.name}`}
          message={<p>Stop this service? It stays stopped until it is started again.</p>}
          confirmLabel="Stop service"
          danger
          onConfirm={async () => {
            const result = await api.serviceAction(props.serverId, confirmService.unit, "stop");
            toast(result.message || "Done");
            await loadServices();
          }}
          onClose={() => setConfirmService(null)}
        />
      )}
    </div>
  );
}

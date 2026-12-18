import { useState } from "react";
import type { FormEvent } from "react";
import { api, errorMessage } from "../../lib/api";
import { toast } from "../../lib/toast";
import type {
  FirewallActionInput,
  FirewallBackend,
  FirewallRule,
  FirewallStatus,
} from "../../lib/types";
import { EmptyState, Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";
import { useCachedQuery } from "../../lib/cache";

const PORT_RE = /^\d{1,5}(:\d{1,5})?(,\d{1,5}(:\d{1,5})?)*$/;
const FROM_RE = /^[0-9A-Za-z:._/-]{1,64}$/;

const ACTIONS = ["allow", "deny", "reject", "limit"];
const POLICIES = ["allow", "deny", "reject"];
const QUICK_PORTS: { port: number; label: string }[] = [
  { port: 22, label: "SSH" },
  { port: 80, label: "HTTP" },
  { port: 443, label: "HTTPS" },
];

function actionTone(action: string): string {
  const upper = action.toUpperCase();
  if (upper.includes("DENY") || upper.includes("REJECT")) return "deny";
  if (upper.includes("LIMIT")) return "limit";
  return "allow";
}

function defaultSummary(backend: FirewallBackend): string {
  const parts: string[] = [];
  if (backend.defaultIncoming) parts.push(`${backend.defaultIncoming} (incoming)`);
  if (backend.defaultOutgoing) parts.push(`${backend.defaultOutgoing} (outgoing)`);
  if (backend.defaultRouted) parts.push(`${backend.defaultRouted} (routed)`);
  return parts.join(", ") || "—";
}

function policyValue(value: string, fallback: string): string {
  const lower = value.toLowerCase();
  return POLICIES.includes(lower) ? lower : fallback;
}

export default function ServerFirewall(props: {
  serverId: string;
  backend: "ufw" | "iptables";
  reloadKey?: number;
}) {
  const query = useCachedQuery<FirewallStatus>(
    `server:${props.serverId}:firewall`,
    () => api.firewallStatus(props.serverId),
    props.reloadKey ?? 0,
  );
  const status = query.data;
  const loading = query.loading;
  const error = query.error;
  const isUfw = props.backend === "ufw";
  const backend: FirewallBackend | undefined = isUfw ? status?.ufw : status?.iptables;

  const [busy, setBusy] = useState("");
  const [addOpen, setAddOpen] = useState(false);
  const [defaultsOpen, setDefaultsOpen] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<FirewallRule | null>(null);
  const [confirmToggle, setConfirmToggle] = useState(false);
  const [confirmQuick, setConfirmQuick] = useState<number | null>(null);

  if (loading && !status) {
    return (
      <div className="fw-page">
        <div className="ws-loading">
          <Spinner size={18} /> Reading firewall rules…
        </div>
      </div>
    );
  }

  if (error && !status) {
    return (
      <div className="fw-page">
        <div className="fw-status">
          <span className="fw-status-icon off">
            <Icon name="shield" size={20} />
          </span>
          <div className="fw-status-main">
            <div className="fw-status-title">Could not read firewall rules</div>
            <div className="fw-status-sub">
              {error === "backend_unavailable" ? "Backend unavailable." : error}
            </div>
          </div>
          <div className="fw-status-actions">
            <button type="button" className="btn secondary small" onClick={() => void query.revalidate()}>
              Try again
            </button>
          </div>
        </div>
      </div>
    );
  }

  const installed = Boolean(backend?.installed);
  const active = Boolean(backend?.active);
  const rules = backend?.rules ?? [];
  const label = backend?.label ?? (isUfw ? "UFW" : "iptables");
  const canManage = isUfw && installed;

  async function runAction(input: FirewallActionInput, message: string): Promise<boolean> {
    try {
      const result = await api.firewallAction(props.serverId, input);
      toast(result.message || message);
      await query.revalidate();
      return true;
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
      return false;
    }
  }

  async function quickAdd(port: number) {
    const key = `quick:${port}`;
    if (busy) return;
    setBusy(key);
    await runAction(
      {
        action: "add",
        rule: "allow",
        direction: "in",
        port: String(port),
        protocol: "tcp",
      },
      `Port ${port} allowed`,
    );
    setBusy("");
  }

  async function deleteRule(rule: FirewallRule) {
    const result = await api.firewallAction(props.serverId, {
      action: "delete",
      index: rule.index,
    });
    toast(result.message || "Rule deleted");
    await query.revalidate();
  }

  async function saveDefaults(input: FirewallActionInput) {
    setBusy("defaults");
    try {
      const result = await api.firewallAction(props.serverId, input);
      toast(result.message || "Default policies updated");
      setDefaultsOpen(false);
      await query.revalidate();
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  return (
    <div className="fw-page">
      {error && status && <div className="form-error">{error}</div>}

      <section className={`fw-status ${active && installed ? "is-active" : ""}`}>
        <span className={`fw-status-icon ${active && installed ? "on" : "off"}`}>
          <Icon name="shield" size={20} />
        </span>
        <div className="fw-status-main">
          <div className={`fw-status-title ${active && installed ? "on" : "off"}`}>
            {!installed ? `${label} is not installed` : active ? `${label} is active` : `${label} is inactive`}
          </div>
          {installed ? (
            <>
              <div className="fw-status-sub">Default: {defaultSummary(backend!)}</div>
              {isUfw && backend?.logging && (
                <div className="fw-status-sub">Logging: {backend.logging}</div>
              )}
            </>
          ) : (
            <div className="fw-status-sub">
              Install {isUfw ? "ufw" : "iptables"} on the server to see and manage rules here.
            </div>
          )}
        </div>
        {canManage && (
          <div className="fw-status-actions">
            <button
              type="button"
              className="btn secondary small"
              onClick={() => setDefaultsOpen(true)}
            >
              Default policies
            </button>
            <button
              type="button"
              className={`btn small ${active ? "danger" : "primary"}`}
              disabled={Boolean(busy)}
              onClick={() => setConfirmToggle(true)}
            >
              <Icon name="power" size={13} />
              {active ? "Disable" : "Enable"}
            </button>
          </div>
        )}
      </section>

      <section className="fw-rules">
        <div className="fw-rules-head">
          <h3>Rules</h3>
          <div className="fw-rules-actions">
            {canManage ? (
              <>
                {QUICK_PORTS.map(({ port, label }) => (
                  <button
                    key={port}
                    type="button"
                    className="btn ghost small"
                    disabled={Boolean(busy)}
                    onClick={() => setConfirmQuick(port)}
                  >
                    {busy === `quick:${port}` ? <Spinner size={11} /> : <Icon name="plus" size={12} />} {label}
                  </button>
                ))}
                <button
                  type="button"
                  className="btn primary small"
                  onClick={() => setAddOpen(true)}
                >
                  <Icon name="plus" size={13} /> Add rule
                </button>
              </>
            ) : (
              <span className="text-faint text-small">
                {installed ? "Read-only view" : "Not available"}
              </span>
            )}
          </div>
        </div>

        {rules.length === 0 ? (
          <EmptyState
            title={installed ? "No rules yet" : "No rules to show"}
            mark={<Icon name="shield" size={20} />}
          />
        ) : (
          <div className="card flush fw-table-card">
            <table className="data-table fw-table">
              <thead>
                <tr>
                  <th className="fw-index">#</th>
                  <th>To</th>
                  <th>Action</th>
                  <th>From</th>
                  <th>Comment</th>
                  <th className="fw-row-actions" aria-label="Actions" />
                </tr>
              </thead>
              <tbody>
                {rules.map((rule) => (
                  <tr key={`${rule.index}-${rule.to}-${rule.from}`}>
                    <td className="fw-index">{rule.index}</td>
                    <td>{rule.to}</td>
                    <td>
                      <span className={`fw-action ${actionTone(rule.action)}`}>{rule.action}</span>
                    </td>
                    <td className="muted">
                      {rule.from}
                      {rule.direction === "out" ? " (out)" : ""}
                    </td>
                    <td className="muted">{rule.comment}</td>
                    <td className="fw-row-actions">
                      {canManage && (
                        <button
                          type="button"
                          className="icon-button small danger"
                          title={`Delete rule ${rule.index}`}
                          aria-label={`Delete rule ${rule.index}`}
                          onClick={() => setPendingDelete(rule)}
                        >
                          <Icon name="trash" size={14} />
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {addOpen && (
        <AddRuleForm
          busy={busy === "add"}
          onClose={() => setAddOpen(false)}
          onSubmit={async (input) => {
            setBusy("add");
            const ok = await runAction(input, "Rule added");
            setBusy("");
            if (ok) {
              setAddOpen(false);
              return true;
            }
            return false;
          }}
        />
      )}

      {defaultsOpen && backend && (
        <DefaultPoliciesForm
          backend={backend}
          busy={busy === "defaults"}
          onClose={() => setDefaultsOpen(false)}
          onSubmit={saveDefaults}
        />
      )}

      {confirmToggle && backend && (
        <ConfirmDialog
          title={active ? "Disable the firewall?" : "Enable the firewall?"}
          message={
            active
              ? "Every port will be reachable from the network until the firewall is enabled again."
              : "Only ports with allow rules will stay reachable. Make sure SSH is allowed before enabling."
          }
          warning={active ? undefined : "If SSH is not allowed, this connection can drop."}
          confirmLabel={active ? "Disable firewall" : "Enable firewall"}
          danger={active}
          onConfirm={async () => {
            const result = await api.firewallAction(props.serverId, {
              action: active ? "disable" : "enable",
            });
            toast(result.message || (active ? "Firewall disabled" : "Firewall enabled"));
            await query.revalidate();
          }}
          onClose={() => setConfirmToggle(false)}
        />
      )}

      {confirmQuick !== null && (
        <ConfirmDialog
          title={`Allow ${QUICK_PORTS.find((entry) => entry.port === confirmQuick)?.label ?? `port ${confirmQuick}`}?`}
          message={
            <p>
              Add an incoming allow rule for TCP port {confirmQuick} from anywhere to UFW?
            </p>
          }
          confirmLabel="Add rule"
          onConfirm={async () => {
            await quickAdd(confirmQuick);
          }}
          onClose={() => setConfirmQuick(null)}
        />
      )}

      {pendingDelete && (
        <ConfirmDialog
          title="Delete this rule?"
          message={`Delete rule ${pendingDelete.index}: ${pendingDelete.action} ${pendingDelete.to} from ${pendingDelete.from}?`}
          warning="The rule is removed from UFW immediately."
          confirmLabel="Delete rule"
          danger
          onConfirm={async () => {
            await deleteRule(pendingDelete);
          }}
          onClose={() => setPendingDelete(null)}
        />
      )}
    </div>
  );
}

function AddRuleForm(props: {
  busy: boolean;
  onClose: () => void;
  onSubmit: (input: FirewallActionInput) => Promise<boolean>;
}) {
  const [rule, setRule] = useState("allow");
  const [direction, setDirection] = useState("in");
  const [port, setPort] = useState("");
  const [protocol, setProtocol] = useState("tcp");
  const [from, setFrom] = useState("any");
  const [comment, setComment] = useState("");
  const [error, setError] = useState("");

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    const trimmedPort = port.trim();
    if (trimmedPort && !PORT_RE.test(trimmedPort)) {
      setError("Use a single port, a range like 8000:8100, or a comma-separated list.");
      return;
    }
    if (trimmedPort.includes(":") && !protocol) {
      setError("Port ranges need a protocol.");
      return;
    }
    const source = from.trim() || "any";
    if (source.toLowerCase() !== "any" && !FROM_RE.test(source)) {
      setError("Enter a valid IP address, range or CIDR block.");
      return;
    }
    await props.onSubmit({
      action: "add",
      rule,
      direction,
      port: trimmedPort,
      protocol,
      from: source,
      comment: comment.trim(),
    });
  }

  return (
    <Modal
      title="Add rule"
      className="fw-rule-modal"
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={props.busy}>
            Cancel
          </button>
          <button type="submit" form="fw-add-rule" className="btn primary" disabled={props.busy}>
            {props.busy && <Spinner size={13} />}
            Add rule
          </button>
        </>
      }
    >
      <form id="fw-add-rule" className="form-grid" onSubmit={(e) => void submit(e)}>
        <label className="field">
          <span>Action</span>
          <select value={rule} onChange={(e) => setRule(e.target.value)}>
            {ACTIONS.map((value) => (
              <option key={value} value={value}>
                {value}
              </option>
            ))}
          </select>
        </label>

        <label className="field">
          <span>Direction</span>
          <select value={direction} onChange={(e) => setDirection(e.target.value)}>
            <option value="in">Incoming</option>
            <option value="out">Outgoing</option>
          </select>
        </label>

        <label className="field">
          <span>Port</span>
          <input
            value={port}
            onChange={(e) => setPort(e.target.value)}
            placeholder="80, 8000:8100 or empty for all"
            spellCheck={false}
          />
        </label>

        <label className="field">
          <span>Protocol</span>
          <select value={protocol} onChange={(e) => setProtocol(e.target.value)}>
            <option value="tcp">TCP</option>
            <option value="udp">UDP</option>
            <option value="">Any</option>
          </select>
        </label>

        <label className="field">
          <span>From</span>
          <input
            value={from}
            onChange={(e) => setFrom(e.target.value)}
            placeholder="any"
            spellCheck={false}
          />
        </label>

        <label className="field">
          <span>Comment</span>
          <input
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            placeholder="optional"
          />
        </label>

        {error && <div className="form-error">{error}</div>}
      </form>
    </Modal>
  );
}

function DefaultPoliciesForm(props: {
  backend: FirewallBackend;
  busy: boolean;
  onClose: () => void;
  onSubmit: (input: FirewallActionInput) => Promise<void>;
}) {
  const [incoming, setIncoming] = useState(policyValue(props.backend.defaultIncoming, "deny"));
  const [outgoing, setOutgoing] = useState(policyValue(props.backend.defaultOutgoing, "allow"));
  const [routed, setRouted] = useState(policyValue(props.backend.defaultRouted, "deny"));

  async function submit(e: FormEvent) {
    e.preventDefault();
    await props.onSubmit({ action: "defaults", incoming, outgoing, routed });
  }

  return (
    <Modal
      title="Default policies"
      className="fw-rule-modal"
      onClose={props.onClose}
      footer={
        <>
          <button type="button" className="btn secondary" onClick={props.onClose} disabled={props.busy}>
            Cancel
          </button>
          <button type="submit" form="fw-default-policies" className="btn primary" disabled={props.busy}>
            {props.busy && <Spinner size={13} />}
            Save policies
          </button>
        </>
      }
    >
      <form id="fw-default-policies" className="form-grid" onSubmit={(e) => void submit(e)}>
        <label className="field">
          <span>Incoming</span>
          <select value={incoming} onChange={(e) => setIncoming(e.target.value)}>
            {POLICIES.map((value) => (
              <option key={value} value={value}>
                {value}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Outgoing</span>
          <select value={outgoing} onChange={(e) => setOutgoing(e.target.value)}>
            {POLICIES.map((value) => (
              <option key={value} value={value}>
                {value}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Routed</span>
          <select value={routed} onChange={(e) => setRouted(e.target.value)}>
            {POLICIES.map((value) => (
              <option key={value} value={value}>
                {value}
              </option>
            ))}
          </select>
        </label>
        {incoming === "allow" && (
          <div className="confirm-warning">
            Allow incoming by default lets every port through unless a specific rule blocks it.
          </div>
        )}
      </form>
    </Modal>
  );
}

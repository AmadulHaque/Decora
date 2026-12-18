import { useCallback, useEffect, useMemo, useState } from "react";
import { api, errorMessage } from "../../lib/api";
import { toast } from "../../lib/toast";
import type {
  AgentActionView,
  AgentAuditEvent,
  AgentConversationDetail,
  AgentModelsResult,
  AgentPermission,
  AgentPermissions,
  AgentServerSettingsInput,
  AgentState,
} from "../../lib/types";
import { Icon, Spinner } from "../../components/ui";

type AgentTab = "chat" | "permissions" | "providers" | "audit";

const EFFORTS: { value: string; label: string }[] = [
  { value: "low", label: "Low" },
  { value: "medium", label: "Medium" },
  { value: "high", label: "High" },
];

const ACCESS_KEYS: (keyof AgentPermission)[] = ["read", "write", "deploy", "delete"];
const ACCESS_LABELS: Record<string, string> = {
  read: "Read",
  write: "Write",
  deploy: "Deploy",
  delete: "Delete",
};

function emptyPermission(): AgentPermission {
  return { read: false, write: false, deploy: false, delete: false };
}

function clonePermissions(source?: AgentPermissions): AgentPermissions {
  const out: AgentPermissions = {};
  for (const [module, perm] of Object.entries(source ?? {})) {
    out[module] = { ...emptyPermission(), ...perm };
  }
  return out;
}

function formatTime(value?: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString(undefined, {
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function riskTone(risk?: string): string {
  switch ((risk || "").toLowerCase()) {
    case "critical":
    case "high":
      return "danger";
    case "medium":
      return "warn";
    default:
      return "muted";
  }
}

function statusTone(status?: string): string {
  switch (status) {
    case "succeeded":
    case "accepted":
    case "completed":
      return "ok";
    case "failed":
    case "denied":
    case "blocked":
      return "danger";
    case "pending":
      return "warn";
    case "rolled_back":
      return "accent";
    default:
      return "muted";
  }
}

export default function ServerAgent(props: { serverId: string }) {
  const [tab, setTab] = useState<AgentTab>("chat");
  const [state, setState] = useState<AgentState | null>(null);
  const [active, setActive] = useState<AgentConversationDetail | null>(null);
  const [conversationId, setConversationId] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [draft, setDraft] = useState("");
  const [sending, setSending] = useState(false);
  const [actionBusy, setActionBusy] = useState("");
  const [confirmTexts, setConfirmTexts] = useState<Record<string, string>>({});

  const [providerId, setProviderId] = useState("anthropic");
  const [selectedProvider, setSelectedProvider] = useState("anthropic");
  const [modelSelection, setModelSelection] = useState("");
  const [effort, setEffort] = useState("medium");
  const [models, setModels] = useState<AgentModelsResult | null>(null);
  const [modelsLoading, setModelsLoading] = useState(false);
  const [providerKey, setProviderKey] = useState("");
  const [providerBaseUrl, setProviderBaseUrl] = useState("");
  const [savingProvider, setSavingProvider] = useState(false);

  const [permDraft, setPermDraft] = useState<AgentPermissions>({});
  const [allowDraft, setAllowDraft] = useState<string[]>([]);
  const [tokenCap, setTokenCap] = useState("200000");
  const [costCap, setCostCap] = useState("5");
  const [savingSettings, setSavingSettings] = useState(false);

  const [audit, setAudit] = useState<AgentAuditEvent[]>([]);
  const [auditLoading, setAuditLoading] = useState(false);

  const syncFromState = useCallback(
    (next: AgentState, options?: { preserveActive?: boolean; preserveDrafts?: boolean }) => {
      setState(next);
      setProviderId(next.settings.provider);
      setModelSelection((prev) => next.settings.model || prev);
      setEffort(next.settings.effort || "medium");
      setSelectedProvider((prev) => (prev && next.providers.some((p) => p.id === prev) ? prev : next.settings.provider));
      if (!options?.preserveDrafts) {
        setPermDraft(clonePermissions(next.settings.permissions));
        setAllowDraft([...next.settings.databaseAllowlist]);
        setTokenCap(String(next.settings.tokenCap));
        setCostCap(String(next.settings.costCapUsd));
      }
      if (!options?.preserveActive) {
        if (next.active) {
          setActive(next.active);
          setConversationId(next.active.conversation.id);
        } else {
          setActive(null);
          setConversationId("");
        }
      }
    },
    [],
  );

  const loadModels = useCallback(async (id: string): Promise<AgentModelsResult | null> => {
    setModelsLoading(true);
    try {
      const result = await api.agentListModels(id);
      setModels(result);
      return result;
    } catch (e) {
      const failed: AgentModelsResult = { provider: id, models: [], warning: errorMessage(e) };
      setModels(failed);
      return failed;
    } finally {
      setModelsLoading(false);
    }
  }, []);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    setError("");
    api
      .agentState(props.serverId)
      .then((next) => {
        if (!alive) return;
        syncFromState(next);
        setSelectedProvider(next.settings.provider);
        setProviderBaseUrl(next.providers.find((p) => p.id === next.settings.provider)?.baseUrl || "");
        void loadModels(next.settings.provider);
      })
      .catch((e) => {
        if (alive) setError(errorMessage(e));
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [props.serverId, syncFromState, loadModels]);

  const reloadState = useCallback(
    async (options?: { preserveActive?: boolean; preserveDrafts?: boolean }) => {
      const next = await api.agentState(props.serverId);
      syncFromState(next, options);
      return next;
    },
    [props.serverId, syncFromState],
  );

  const loadAudit = useCallback(async () => {
    setAuditLoading(true);
    try {
      setAudit(await api.agentAudit(props.serverId, 100));
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setAuditLoading(false);
    }
  }, [props.serverId]);

  useEffect(() => {
    if (tab === "audit") void loadAudit();
  }, [tab, loadAudit]);

  const provider = useMemo(
    () => state?.providers.find((item) => item.id === providerId) ?? null,
    [state, providerId],
  );
  const editProvider = useMemo(
    () => state?.providers.find((item) => item.id === selectedProvider) ?? null,
    [state, selectedProvider],
  );
  const providerConfigured = Boolean(provider?.configured);
  const moduleLabel = useCallback(
    (moduleId: string) => state?.modules.find((m) => m.id === moduleId)?.label ?? moduleId,
    [state],
  );

  const saveSelection = useCallback(
    async (nextProvider: string, nextModel: string, nextEffort: string) => {
      if (!state) return;
      const input: AgentServerSettingsInput = {
        provider: nextProvider,
        model: nextModel.trim(),
        effort: nextEffort,
        tokenCap: state.settings.tokenCap,
        costCapUsd: state.settings.costCapUsd,
        permissions: state.settings.permissions,
        databaseAllowlist: state.settings.databaseAllowlist,
      };
      try {
        await api.agentSaveSettings(props.serverId, input);
        const next = await api.agentState(props.serverId);
        syncFromState(next, { preserveActive: true, preserveDrafts: true });
      } catch (e) {
        toast(errorMessage(e), { tone: "error" });
      }
    },
    [state, props.serverId, syncFromState],
  );

  async function changeProvider(id: string) {
    setProviderId(id);
    setSelectedProvider(id);
    setModelSelection("");
    setProviderBaseUrl(state?.providers.find((p) => p.id === id)?.baseUrl || "");
    const loaded = await loadModels(id);
    const firstModel = loaded?.models?.[0]?.id ?? "";
    setModelSelection(firstModel);
    await saveSelection(id, firstModel, effort);
  }

  async function changeModel(value: string) {
    setModelSelection(value);
    await saveSelection(providerId, value, effort);
  }

  async function changeEffort(value: string) {
    setEffort(value);
    await saveSelection(providerId, modelSelection, value);
  }

  async function saveProvider() {
    if (!editProvider) return;
    setSavingProvider(true);
    try {
      await api.agentSaveProvider(
        editProvider.id,
        providerKey,
        editProvider.custom ? providerBaseUrl : "",
      );
      setProviderKey("");
      await reloadState({ preserveActive: true, preserveDrafts: true });
      await loadModels(editProvider.id);
      toast(`${editProvider.label} saved`);
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setSavingProvider(false);
    }
  }

  async function removeProviderKey() {
    if (!editProvider) return;
    setSavingProvider(true);
    try {
      await api.agentDeleteProviderKey(editProvider.id);
      setProviderKey("");
      await reloadState({ preserveActive: true, preserveDrafts: true });
      setModels(null);
      toast(`${editProvider.label} key removed`);
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setSavingProvider(false);
    }
  }

  async function savePermissions() {
    if (!state) return;
    setSavingSettings(true);
    try {
      const permissions: AgentPermissions = {};
      for (const module of state.modules) {
        const perm = permDraft[module.id] ?? emptyPermission();
        if (perm.read || perm.write || perm.deploy || perm.delete) {
          permissions[module.id] = perm;
        }
      }
      const next = await api.agentSaveSettings(props.serverId, {
        provider: providerId,
        model: modelSelection,
        effort,
        tokenCap: Math.max(0, Number(tokenCap) || 0),
        costCapUsd: Math.max(0, Number(costCap) || 0),
        permissions,
        databaseAllowlist: allowDraft,
      });
      syncFromState(await api.agentState(props.serverId), { preserveActive: true });
      setState((prev) => (prev ? { ...prev, settings: next } : prev));
      toast("Agent permissions saved");
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setSavingSettings(false);
    }
  }

  function togglePermission(moduleId: string, access: keyof AgentPermission) {
    setPermDraft((prev) => {
      const current = { ...emptyPermission(), ...(prev[moduleId] ?? {}) };
      current[access] = !current[access];
      return { ...prev, [moduleId]: current };
    });
  }

  function setAllRead() {
    if (!state) return;
    const next: AgentPermissions = {};
    for (const module of state.modules) {
      next[module.id] = { ...emptyPermission(), ...(permDraft[module.id] ?? {}), read: true };
    }
    setPermDraft(next);
  }

  function clearPermissions() {
    setPermDraft({});
  }

  function toggleAllow(id: string) {
    setAllowDraft((prev) => (prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]));
  }

  async function newChat() {
    setConversationId("");
    setActive(null);
    setTab("chat");
  }

  async function selectConversation(id: string) {
    if (!id) {
      await newChat();
      return;
    }
    try {
      const detail = await api.agentGetConversation(props.serverId, id);
      setConversationId(detail.conversation.id);
      setActive(detail);
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    }
  }

  async function sendMessage() {
    const text = draft.trim();
    if (!text || sending || !state) return;
    setSending(true);
    setError("");
    try {
      const detail = await api.agentSendMessage(props.serverId, conversationId, text);
      setActive(detail);
      setConversationId(detail.conversation.id);
      setDraft("");
      await reloadState({ preserveActive: true, preserveDrafts: true });
    } catch (e) {
      const message = errorMessage(e);
      setError(message);
      toast(message, { tone: "error" });
    } finally {
      setSending(false);
    }
  }

  async function decideAction(action: AgentActionView, approve: boolean) {
    setActionBusy(action.id);
    try {
      const detail = await api.agentResolveAction(
        props.serverId,
        action.id,
        approve,
        confirmTexts[action.id] || "",
      );
      setActive(detail);
      setConversationId(detail.conversation.id);
      await reloadState({ preserveActive: true, preserveDrafts: true });
      toast(approve ? "Action completed" : "Action denied");
      if (tab === "audit") void loadAudit();
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setActionBusy("");
    }
  }

  async function rollbackAction(action: AgentActionView) {
    setActionBusy(action.id);
    try {
      const detail = await api.agentRollbackAction(props.serverId, action.id);
      setActive(detail);
      await reloadState({ preserveActive: true, preserveDrafts: true });
      toast("Action rolled back");
      if (tab === "audit") void loadAudit();
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setActionBusy("");
    }
  }

  async function exportAudit() {
    try {
      const csv = await api.agentExportAudit(props.serverId);
      const blob = new Blob([csv], { type: "text/csv;charset=utf-8" });
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = `decora-agent-audit-${props.serverId}.csv`;
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      URL.revokeObjectURL(url);
      toast("Audit CSV exported");
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    }
  }

  if (loading && !state) {
    return (
      <div className="svc-page">
        <div className="ws-loading">
          <Spinner size={18} /> Loading Agent Connect…
        </div>
      </div>
    );
  }
  if (!state) {
    return (
      <div className="svc-page">
        <div className="form-error">{error || "Agent Connect could not load."}</div>
      </div>
    );
  }

  const modelOptions = models?.models?.length ? models.models : provider?.defaultModels ?? [];
  const modelList = modelOptions.some((m) => m.id === modelSelection) || !modelSelection
    ? modelOptions
    : [{ id: modelSelection, label: modelSelection }, ...modelOptions];
  const requiresManualModel = modelOptions.length === 0;
  const pending = (active?.actions ?? []).filter((action) => action.status === "pending");
  const recent = (active?.actions ?? [])
    .filter((action) => action.status !== "pending")
    .slice()
    .reverse()
    .slice(0, 4);
  const usage = state.usage;

  return (
    <div className="svc-page agent-page">
      <div className="svc-subbar agent-subbar">
        <div className="segmented" role="tablist" aria-label="Agent Connect sections">
          {(
            [
              ["chat", "Chat"],
              ["permissions", "Permissions"],
              ["providers", "Providers"],
              ["audit", "Audit"],
            ] as [AgentTab, string][]
          ).map(([id, label]) => (
            <button
              key={id}
              type="button"
              role="tab"
              aria-selected={tab === id}
              className={tab === id ? "active" : ""}
              onClick={() => setTab(id)}
            >
              {label}
              {id === "chat" && pending.length > 0 && (
                <span className="agent-tab-badge">{pending.length}</span>
              )}
            </button>
          ))}
        </div>
        <div className="ws-grow" />
        <span className="agent-usage" title="Monthly usage for this server">
          {usage.monthTokens.toLocaleString()}
          {usage.tokenCap > 0 ? ` / ${usage.tokenCap.toLocaleString()}` : ""} tokens
          {" · "}${usage.monthCostUsd.toFixed(2)}
          {usage.costCapUsd > 0 ? ` / $${usage.costCapUsd.toFixed(2)}` : ""}
        </span>
      </div>

      {usage.exhausted && (
        <div className="form-error">Monthly Agent Connect cap reached. Raise it in Permissions or wait for next month.</div>
      )}

      {tab === "chat" && (
        <div className="agent-chat-pane">
          <div className="agent-toolbar">
            <label className="agent-select">
              <span>Provider</span>
              <select value={providerId} onChange={(event) => void changeProvider(event.target.value)}>
                {state.providers.map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.label}
                    {item.configured ? "" : " (not connected)"}
                  </option>
                ))}
              </select>
            </label>
            <label className="agent-select">
              <span>Model</span>
              {requiresManualModel ? (
                <input
                  value={modelSelection}
                  placeholder="Enter model id"
                  onChange={(event) => setModelSelection(event.target.value)}
                  onBlur={() => void changeModel(modelSelection)}
                />
              ) : (
                <select value={modelSelection} onChange={(event) => void changeModel(event.target.value)}>
                  {modelList.map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.label || m.id}
                    </option>
                  ))}
                </select>
              )}
            </label>
            <div className="agent-select">
              <span>Effort</span>
              <div className="segmented agent-effort" role="group" aria-label="Effort">
                {EFFORTS.map((item) => (
                  <button
                    key={item.value}
                    type="button"
                    className={effort === item.value ? "active" : ""}
                    aria-pressed={effort === item.value}
                    onClick={() => void changeEffort(item.value)}
                  >
                    {item.label}
                  </button>
                ))}
              </div>
            </div>
            <div className="ws-grow" />
            <button type="button" className="btn secondary small" onClick={() => void newChat()}>
              <Icon name="plus" size={12} /> New chat
            </button>
            <label className="agent-select">
              <span>History</span>
              <select value={conversationId} onChange={(event) => void selectConversation(event.target.value)}>
                <option value="">New chat</option>
                {state.conversations.map((conv) => (
                  <option key={conv.id} value={conv.id}>
                    {conv.title}
                    {conv.pendingCount > 0 ? ` (${conv.pendingCount} pending)` : ""}
                  </option>
                ))}
              </select>
            </label>
          </div>

          {!providerConfigured && (
            <div className="agent-banner">
              <span>
                <strong>{provider?.label || "Provider"} is not connected.</strong> Add an API key in Providers —
                keys are stored in the OS keychain, never in SQLite.
              </span>
              <button type="button" className="btn secondary small" onClick={() => setTab("providers")}>
                Open Providers
              </button>
            </div>
          )}
          {models?.warning && providerConfigured && (
            <div className="agent-hint">{models.warning}</div>
          )}
          {error && <div className="form-error">{error}</div>}

          <div className="agent-chat-scroll">
            {!active || active.messages.length === 0 ? (
              <div className="agent-empty">
                <span className="agent-empty-mark">
                  <Icon name="agent" size={22} />
                </span>
                <strong>Agent Connect for this server</strong>
                <p>
                  Ask the agent to inspect the server or propose a change. Every write, deploy and delete action
                  waits for your approval card; reads only work for modules you enable in Permissions.
                </p>
                <p className="text-faint text-small">
                  Server logs, files and command output are treated as untrusted data. Never paste passwords or API
                  keys here — Decora keeps secrets in the OS keychain.
                </p>
              </div>
            ) : (
              <div className="agent-messages">
                {active.messages.map((msg) => (
                  <div key={msg.id} className={`agent-message ${msg.role}`}>
                    <div className="agent-message-head">
                      <span>{msg.role === "user" ? "You" : "Agent"}</span>
                      <span className="text-faint text-small">{formatTime(msg.createdAt)}</span>
                    </div>
                    <div className="agent-message-body">{msg.content}</div>
                    {msg.role === "assistant" && (msg.tokensIn > 0 || msg.tokensOut > 0) && (
                      <div className="agent-message-meta">
                        {msg.model} · {(msg.tokensIn + msg.tokensOut).toLocaleString()} tokens · ${msg.costUsd.toFixed(4)}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}

            {pending.length > 0 && (
              <div className="agent-actions-block">
                <div className="agent-actions-title">
                  <Icon name="warning" size={13} /> Waiting for approval · {pending.length}
                </div>
                {pending.map((action) => (
                  <ActionCard
                    key={action.id}
                    action={action}
                    moduleLabel={moduleLabel(action.module)}
                    confirmText={confirmTexts[action.id] || ""}
                    onConfirmText={(value) => setConfirmTexts((prev) => ({ ...prev, [action.id]: value }))}
                    busy={actionBusy === action.id}
                    onApprove={() => void decideAction(action, true)}
                    onDeny={() => void decideAction(action, false)}
                  />
                ))}
              </div>
            )}

            {recent.length > 0 && (
              <div className="agent-actions-block">
                <div className="agent-actions-title">Recent actions</div>
                {recent.map((action) => (
                  <ActionCard
                    key={action.id}
                    action={action}
                    moduleLabel={moduleLabel(action.module)}
                    confirmText=""
                    onConfirmText={() => undefined}
                    busy={actionBusy === action.id}
                    onRollback={() => void rollbackAction(action)}
                  />
                ))}
              </div>
            )}
          </div>

          <div className="agent-composer">
            <textarea
              rows={2}
              value={draft}
              placeholder="Ask the agent about this server… (never paste secrets)"
              aria-label="Message to agent"
              onChange={(event) => setDraft(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
                  event.preventDefault();
                  void sendMessage();
                }
              }}
            />
            <button
              type="button"
              className="btn primary"
              disabled={sending || !draft.trim() || !providerConfigured || !modelSelection}
              title={
                !providerConfigured
                  ? "Connect a provider first"
                  : !modelSelection
                    ? "Choose a model first"
                    : "Send (⌘/Ctrl+Enter)"
              }
              onClick={() => void sendMessage()}
            >
              {sending ? <Spinner size={13} /> : <Icon name="agent" size={14} />}
              Send
            </button>
          </div>
        </div>
      )}

      {tab === "providers" && (
        <div className="agent-providers-pane">
          <div className="agent-provider-list">
            {state.providers.map((item) => (
              <button
                key={item.id}
                type="button"
                className={`agent-provider-card ${selectedProvider === item.id ? "active" : ""}`}
                onClick={() => {
                  setSelectedProvider(item.id);
                  setProviderKey("");
                  setProviderBaseUrl(item.baseUrl || "");
                  setModels(null);
                  void loadModels(item.id);
                }}
              >
                <span className="agent-provider-mark">
                  <Icon name="agent" size={14} />
                </span>
                <span className="agent-provider-text">
                  <strong>{item.label}</strong>
                  <span>{item.description}</span>
                </span>
                <span className={`ws-chip ${item.configured ? "accent" : ""}`}>
                  {item.configured ? "Connected" : "Not connected"}
                </span>
              </button>
            ))}
          </div>

          {editProvider && (
            <section className="svc-card agent-provider-config">
              <div className="svc-card-head">
                <Icon name="key" size={14} />
                <span className="svc-card-title">{editProvider.label}</span>
                <span className="ws-chip">{editProvider.keyStored ? "Key in OS keychain" : editProvider.custom ? "Custom endpoint" : "No key"}</span>
                <div className="ws-grow" />
                <button type="button" className="btn secondary small" onClick={() => void loadModels(editProvider.id)} disabled={modelsLoading}>
                  {modelsLoading ? <Spinner size={11} /> : <Icon name="refresh" size={12} />} Load models
                </button>
              </div>
              <div className="agent-provider-body">
                <p className="text-muted text-small">{editProvider.description}</p>
                {editProvider.custom && (
                  <label className="field">
                    <span>Base URL</span>
                    <input
                      className="mono"
                      value={providerBaseUrl}
                      placeholder="https://api.example.com/v1"
                      spellCheck={false}
                      autoComplete="off"
                      onChange={(event) => setProviderBaseUrl(event.target.value)}
                      aria-label="Provider base URL"
                    />
                  </label>
                )}
                <label className="field">
                  <span>API key</span>
                  <input
                    type="password"
                    value={providerKey}
                    placeholder={editProvider.keyStored ? "Saved in the OS keychain — paste a new key to replace" : editProvider.custom ? "API key (optional for custom endpoints)" : "Paste API key"}
                    autoComplete="off"
                    spellCheck={false}
                    onChange={(event) => setProviderKey(event.target.value)}
                    aria-label="Provider API key"
                  />
                </label>
                <div className="agent-provider-actions">
                  <button
                    type="button"
                    className="btn primary small"
                    onClick={() => void saveProvider()}
                    disabled={savingProvider || (editProvider.requiresKey && !editProvider.keyStored && !providerKey.trim())}
                  >
                    {savingProvider ? <Spinner size={12} /> : <Icon name="save" size={12} />} Save connection
                  </button>
                  {editProvider.keyStored && (
                    <button type="button" className="btn secondary small" onClick={() => void removeProviderKey()} disabled={savingProvider}>
                      Remove key
                    </button>
                  )}
                  <span className="text-faint text-small">
                    Keys are stored only in the OS keychain. Decora never shows or sends saved keys.
                  </span>
                </div>
                {models?.provider === editProvider.id && (
                  <div className="agent-model-result">
                    {models.warning && <div className="agent-hint">{models.warning}</div>}
                    <div className="agent-model-chips">
                      {models.models.slice(0, 12).map((m) => (
                        <span className="agent-model-chip" key={m.id}>{m.label || m.id}</span>
                      ))}
                      {models.models.length === 0 && <span className="text-faint text-small">No models returned — enter a model id in Chat.</span>}
                    </div>
                  </div>
                )}
              </div>
            </section>
          )}
        </div>
      )}

      {tab === "permissions" && (
        <div className="agent-permissions-pane">
          <section className="svc-card">
            <div className="svc-card-head">
              <Icon name="shield" size={14} />
              <span className="svc-card-title">Limits & defaults</span>
              <div className="ws-grow" />
              <span className="text-faint text-small">0 = unlimited</span>
            </div>
            <div className="agent-limit-row">
              <label className="field">
                <span>Monthly token cap</span>
                <input type="number" min={0} value={tokenCap} onChange={(event) => setTokenCap(event.target.value)} />
              </label>
              <label className="field">
                <span>Monthly cost cap (USD)</span>
                <input type="number" min={0} step="0.5" value={costCap} onChange={(event) => setCostCap(event.target.value)} />
              </label>
              <div className="agent-limit-usage">
                <span>This month</span>
                <strong>
                  {usage.monthTokens.toLocaleString()} tokens · ${usage.monthCostUsd.toFixed(2)}
                </strong>
              </div>
              <div className="ws-grow" />
              <button type="button" className="btn secondary small" onClick={setAllRead}>
                Read for all
              </button>
              <button type="button" className="btn secondary small" onClick={clearPermissions}>
                Clear all
              </button>
              <button type="button" className="btn primary small" onClick={() => void savePermissions()} disabled={savingSettings}>
                {savingSettings ? <Spinner size={12} /> : <Icon name="save" size={12} />} Save permissions
              </button>
            </div>
          </section>

          <div className="agent-perm-grid">
            {state.modules.map((module) => {
              const perm = { ...emptyPermission(), ...(permDraft[module.id] ?? {}) };
              return (
                <div className="agent-perm-card" key={module.id}>
                  <div className="agent-perm-head">
                    <strong>{module.label}</strong>
                    <span>{module.description}</span>
                  </div>
                  <div className="agent-perm-toggle-row">
                    {ACCESS_KEYS.map((access) => (
                      <label key={access} className={`agent-perm-toggle ${access}`}>
                        <input
                          type="checkbox"
                          checked={perm[access]}
                          aria-label={`${module.label} ${ACCESS_LABELS[access]}`}
                          onChange={() => togglePermission(module.id, access)}
                        />
                        <span>{ACCESS_LABELS[access]}</span>
                      </label>
                    ))}
                  </div>
                </div>
              );
            })}
          </div>

          <section className="svc-card">
            <div className="svc-card-head">
              <Icon name="database" size={14} />
              <span className="svc-card-title">Database access (opt-in per database)</span>
              <div className="ws-grow" />
              <span className="text-faint text-small">Agent can only use checked databases</span>
            </div>
            <div className="agent-db-list">
              {state.databases.length === 0 ? (
                <div className="svc-empty">No saved databases on this server.</div>
              ) : (
                state.databases.map((db) => (
                  <label className="agent-db-row" key={db.id}>
                    <input
                      type="checkbox"
                      checked={allowDraft.includes(db.id) || allowDraft.includes(db.name)}
                      onChange={() => toggleAllow(db.id)}
                      aria-label={`Allow agent database ${db.name}`}
                    />
                    <span className="agent-db-name">
                      <strong>{db.name}</strong>
                      <span className="text-faint text-small">
                        {db.engine}
                        {db.databaseName ? ` · ${db.databaseName}` : ""}
                      </span>
                    </span>
                  </label>
                ))
              )}
            </div>
          </section>
        </div>
      )}

      {tab === "audit" && (
        <div className="agent-audit-pane">
          <div className="agent-audit-toolbar">
            <span className="text-muted text-small">
              Permission history, approvals, executions, rollbacks and dry runs for this server.
            </span>
            <div className="ws-grow" />
            <button type="button" className="btn secondary small" onClick={() => void loadAudit()} disabled={auditLoading}>
              {auditLoading ? <Spinner size={11} /> : <Icon name="refresh" size={12} />} Refresh
            </button>
            <button type="button" className="btn secondary small" onClick={() => void exportAudit()}>
              <Icon name="download" size={12} /> Export CSV
            </button>
          </div>
          {auditLoading && audit.length === 0 ? (
            <div className="ws-loading"><Spinner size={16} /> Loading audit history…</div>
          ) : audit.length === 0 ? (
            <div className="svc-card svc-empty">No agent activity yet.</div>
          ) : (
            <div className="agent-audit-list">
              {audit.map((event) => (
                <article className="agent-audit-row" key={event.id}>
                  <div className="agent-audit-head">
                    <span className={`ws-chip agent-decision ${statusTone(event.decision || event.kind)}`}>
                      {event.kind}
                      {event.decision ? ` · ${event.decision}` : ""}
                    </span>
                    <strong>{event.summary || event.tool || "Event"}</strong>
                    {event.risk && <span className={`agent-risk ${riskTone(event.risk)}`}>{event.risk}</span>}
                    <div className="ws-grow" />
                    <time className="text-faint text-small">{formatTime(event.createdAt)}</time>
                  </div>
                  <div className="agent-audit-meta">
                    {event.module ? moduleLabel(event.module) : ""}
                    {event.tool ? ` · ${event.tool}` : ""}
                    {event.reason ? ` · Why: ${event.reason}` : ""}
                  </div>
                  {(event.result || event.error || event.health) && (
                    <div className="agent-audit-result">
                      {event.result && <span>Result: {event.result}</span>}
                      {event.error && <span className="agent-tone-danger">Error: {event.error}</span>}
                      {event.health && <span>Health: {event.health}</span>}
                    </div>
                  )}
                  {(event.beforeData || event.afterData) && (
                    <details className="agent-audit-details">
                      <summary>Before / after snapshot</summary>
                      {event.beforeData && (
                        <div>
                          <span className="agent-audit-label">Before</span>
                          <pre>{event.beforeData}</pre>
                        </div>
                      )}
                      {event.afterData && (
                        <div>
                          <span className="agent-audit-label">After</span>
                          <pre>{event.afterData}</pre>
                        </div>
                      )}
                    </details>
                  )}
                </article>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

function ActionCard(props: {
  action: AgentActionView;
  moduleLabel: string;
  confirmText: string;
  onConfirmText: (value: string) => void;
  busy: boolean;
  onApprove?: () => void;
  onDeny?: () => void;
  onRollback?: () => void;
}) {
  const { action } = props;
  const pending = action.status === "pending";
  const canApprove = !action.destructive || props.confirmText.trim().toUpperCase() === "DELETE";
  return (
    <article className={`agent-action-card ${pending ? "pending" : `status-${action.status}`}`}>
      <div className="agent-action-head">
        <span className="agent-action-icon">
          <Icon name={action.destructive ? "warning" : "shield"} size={14} />
        </span>
        <div className="agent-action-title">
          <strong>{action.title}</strong>
          <span>
            {props.moduleLabel} · {action.access}
          </span>
        </div>
        <span className={`agent-risk ${riskTone(action.risk)}`}>{action.risk}</span>
        <span className={`ws-chip agent-decision ${statusTone(action.status)}`}>{action.status.replace("_", " ")}</span>
      </div>
      {action.reason && (
        <p className="agent-action-reason">
          <strong>Why needed:</strong> {action.reason}
        </p>
      )}
      {action.preview && <p className="agent-action-preview">{action.preview}</p>}
      {(action.arguments || action.preview || action.diff) && (
        <details className="agent-action-details">
          <summary>Exact action</summary>
          <div className="agent-action-exact">
            <span className="agent-audit-label">Arguments</span>
            <pre>{action.arguments || "{}"}</pre>
            {action.diff && (
              <>
                <span className="agent-audit-label">Preview / diff</span>
                <pre>{action.diff}</pre>
              </>
            )}
          </div>
        </details>
      )}
      {action.destructive && pending && (
        <div className="agent-destructive">
          <label className="field">
            <span>
              Destructive action — type <strong className="mono">DELETE</strong> to enable approval
            </span>
            <input
              className="mono"
              value={props.confirmText}
              placeholder="DELETE"
              autoComplete="off"
              onChange={(event) => props.onConfirmText(event.target.value)}
              aria-label={`Confirm destructive action ${action.title}`}
            />
          </label>
        </div>
      )}
      {!pending && (
        <div className="agent-action-result">
          {action.result && (
            <div>
              <span className="agent-audit-label">Result</span>
              <pre>{action.result}</pre>
            </div>
          )}
          {action.error && <div className="form-error">Error: {action.error}</div>}
          {action.healthStatus && (
            <div className="agent-action-health">
              <span className="status-dot" /> Health check: {action.healthStatus}
            </div>
          )}
        </div>
      )}
      <div className="agent-action-actions">
        {pending ? (
          <>
            <button type="button" className="btn secondary small" onClick={props.onDeny} disabled={props.busy}>
              Deny
            </button>
            <button
              type="button"
              className={`btn small ${action.destructive ? "danger" : "primary"}`}
              onClick={props.onApprove}
              disabled={props.busy || !canApprove}
            >
              {props.busy ? <Spinner size={11} /> : <Icon name="check" size={12} />}
              {action.destructive ? "Approve destructive action" : "Approve"}
            </button>
          </>
        ) : (
          <>
            {action.status === "succeeded" && action.rollbackSupported && props.onRollback && (
              <button type="button" className="btn secondary small" onClick={props.onRollback} disabled={props.busy}>
                {props.busy ? <Spinner size={11} /> : <Icon name="refresh" size={12} />} Rollback
              </button>
            )}
            {action.rolledBackAt && (
              <span className="text-faint text-small">Rolled back {formatTime(action.rolledBackAt)}</span>
            )}
          </>
        )}
      </div>
    </article>
  );
}

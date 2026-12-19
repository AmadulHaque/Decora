import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ClipboardSetText } from "../../../wailsjs/runtime/runtime";
import { api, errorMessage } from "../../lib/api";
import { renderMarkdown } from "../../lib/markdown";
import { toast } from "../../lib/toast";
import type {
  AgentActionView,
  AgentAttachmentInput,
  AgentAuditEvent,
  AgentConversationDetail,
  AgentModelsResult,
  AgentPermission,
  AgentPermissions,
  AgentServerSettingsInput,
  AgentState,
} from "../../lib/types";
import { Icon, Spinner } from "../../components/ui";

type SettingsTab = "permissions" | "providers" | "audit";
type Preset = "read" | "read_write" | "read_delete" | "read_deploy" | "all";

const EFFORTS = [
  { value: "low", label: "Low" },
  { value: "medium", label: "Medium" },
  { value: "high", label: "High" },
] as const;

const ACCESS_KEYS: (keyof AgentPermission)[] = ["read", "write", "deploy", "delete"];
const ACCESS_LABELS: Record<string, string> = {
  read: "Read",
  write: "Write",
  deploy: "Deploy",
  delete: "Delete",
};

const PRESETS: { id: Preset; label: string }[] = [
  { id: "read", label: "Read" },
  { id: "read_write", label: "Read+Write" },
  { id: "read_delete", label: "Read+Delete" },
  { id: "read_deploy", label: "Read+Deploy" },
  { id: "all", label: "All" },
];

const IMAGE_MIMES = ["image/png", "image/jpeg", "image/webp", "image/gif"];
const TEXT_FILE_RE = /\.(txt|md|json|csv|log|ya?ml|xml)$/i;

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

function inferSupportsImages(providerId: string, model: string): boolean {
  const p = providerId.toLowerCase();
  const m = model.toLowerCase();
  if (p === "anthropic" || p === "gemini") return true;
  if (p === "deepseek") return false;
  return ["vision", "gpt-4o", "gpt-4.1", "gpt-5", "claude", "gemini", "o3", "o4", "grok-4"].some((key) =>
    m.includes(key),
  );
}

function formatTime(value?: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
}

function formatDay(value?: string): string {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  const today = new Date();
  if (date.toDateString() === today.toDateString()) return formatTime(value);
  return date.toLocaleDateString(undefined, { day: "numeric", month: "short" });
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

function readFileAsDataURL(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result || ""));
    reader.onerror = () => reject(reader.error ?? new Error("could not read the file"));
    reader.readAsDataURL(file);
  });
}

async function copyText(text: string): Promise<void> {
  try {
    const ok = await ClipboardSetText(text);
    if (ok !== false) {
      toast("Response copied");
      return;
    }
  } catch {
    // fall through
  }
  try {
    await navigator.clipboard.writeText(text);
    toast("Response copied");
  } catch {
    toast("Clipboard is not available", { tone: "error" });
  }
}

export default function ServerAgent(props: { serverId: string }) {
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [settingsTab, setSettingsTab] = useState<SettingsTab>("permissions");
  const [state, setState] = useState<AgentState | null>(null);
  const [active, setActive] = useState<AgentConversationDetail | null>(null);
  const [conversationId, setConversationId] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const [draft, setDraft] = useState("");
  const [attachments, setAttachments] = useState<AgentAttachmentInput[]>([]);
  const [sending, setSending] = useState(false);
  const [actionBusy, setActionBusy] = useState("");
  const [confirmTexts, setConfirmTexts] = useState<Record<string, string>>({});
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const composerRef = useRef<HTMLTextAreaElement | null>(null);
  const conversationEndRef = useRef<HTMLDivElement | null>(null);
  const modelAnchorRef = useRef<HTMLDivElement | null>(null);

  const [providerId, setProviderId] = useState("anthropic");
  const [selectedProvider, setSelectedProvider] = useState("anthropic");
  const [modelSelection, setModelSelection] = useState("");
  const [effort, setEffort] = useState("medium");
  const [models, setModels] = useState<AgentModelsResult | null>(null);
  const [modelsLoading, setModelsLoading] = useState(false);
  const [modelPopoverOpen, setModelPopoverOpen] = useState(false);
  const [modelSearch, setModelSearch] = useState("");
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
      setSelectedProvider((prev) =>
        prev && next.providers.some((p) => p.id === prev) ? prev : next.settings.provider,
      );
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

  useEffect(() => {
    const el = composerRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 180)}px`;
  }, [draft]);

  useEffect(() => {
    if (!settingsOpen && !modelPopoverOpen) {
      conversationEndRef.current?.scrollIntoView({ block: "end" });
    }
  }, [active?.messages.length, active?.actions.length, settingsOpen, modelPopoverOpen]);

  useEffect(() => {
    if (!modelPopoverOpen) return;
    const onDown = (event: MouseEvent) => {
      if (modelAnchorRef.current && !modelAnchorRef.current.contains(event.target as Node)) {
        setModelPopoverOpen(false);
      }
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setModelPopoverOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [modelPopoverOpen]);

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
    if (settingsOpen && settingsTab === "audit") void loadAudit();
  }, [settingsOpen, settingsTab, loadAudit]);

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

  const modelOptions = models?.models?.length ? models.models : provider?.defaultModels ?? [];
  const modelList =
    modelOptions.some((m) => m.id === modelSelection) || !modelSelection
      ? modelOptions
      : [{ id: modelSelection, label: modelSelection, supportsImages: false }, ...modelOptions];
  const requiresManualModel = modelOptions.length === 0;
  const selectedModelOption = modelList.find((m) => m.id === modelSelection);
  const modelSupportsImages = Boolean(
    selectedModelOption?.supportsImages || inferSupportsImages(providerId, modelSelection),
  );
  const filteredModels = modelList.filter((m) => {
    const query = modelSearch.trim().toLowerCase();
    if (!query) return true;
    return (m.label || "").toLowerCase().includes(query) || m.id.toLowerCase().includes(query);
  });
  const effortIndex = effort === "low" ? 0 : effort === "high" ? 2 : 1;
  const modelTriggerLabel =
    selectedModelOption?.label || modelSelection || "Choose model";
  const providerLabel = provider?.label || providerId;
  const pending = (active?.actions ?? []).filter((action) => action.status === "pending");
  const recent = (active?.actions ?? [])
    .filter((action) => action.status !== "pending")
    .slice()
    .reverse()
    .slice(0, 4);
  const usage = state?.usage;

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
    if (!state) return;
    setProviderId(id);
    setSelectedProvider(id);
    setModelSelection("");
    setModelSearch("");
    setModels(null);
    setProviderBaseUrl(state.providers.find((p) => p.id === id)?.baseUrl || "");
    const loaded = await loadModels(id);
    const firstModel = loaded?.models?.[0]?.id ?? "";
    setModelSelection(firstModel);
    await saveSelection(id, firstModel, effort);
  }

  async function changeModel(value: string) {
    setModelSelection(value);
    setModelPopoverOpen(false);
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

  function applyPreset(preset: Preset) {
    if (!state) return;
    const next: AgentPermissions = {};
    for (const module of state.modules) {
      next[module.id] = {
        read: true,
        write: preset === "read_write" || preset === "all",
        deploy: preset === "read_deploy" || preset === "all",
        delete: preset === "read_delete" || preset === "all",
      };
    }
    setPermDraft(next);
  }

  function toggleAllow(id: string) {
    setAllowDraft((prev) => (prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]));
  }

  function newChat() {
    setConversationId("");
    setActive(null);
    setSettingsOpen(false);
    setDraft("");
    setAttachments([]);
  }

  async function selectConversation(id: string) {
    if (!id) {
      newChat();
      return;
    }
    try {
      const detail = await api.agentGetConversation(props.serverId, id);
      setConversationId(detail.conversation.id);
      setActive(detail);
      setSettingsOpen(false);
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    }
  }

  async function attachFiles(files: FileList | null) {
    if (!files || files.length === 0) return;
    if (!modelSupportsImages) {
      toast("Choose a model that supports images/files to attach", { tone: "error" });
      return;
    }
    const next = [...attachments];
    for (const file of Array.from(files)) {
      if (next.length >= 4) {
        toast("Attach at most 4 files or images", { tone: "error" });
        break;
      }
      if (file.type.startsWith("image/")) {
        if (!IMAGE_MIMES.includes(file.type)) {
          toast("Only PNG, JPEG, WebP or GIF images can be attached", { tone: "error" });
          continue;
        }
        if (file.size > 5 * 1024 * 1024) {
          toast(`${file.name} is larger than 5 MB`, { tone: "error" });
          continue;
        }
        try {
          const dataUrl = await readFileAsDataURL(file);
          const data = dataUrl.slice(dataUrl.indexOf(",") + 1);
          next.push({ kind: "image", name: file.name, mime: file.type, data });
        } catch (e) {
          toast(errorMessage(e), { tone: "error" });
        }
      } else {
        const isText = file.type.startsWith("text/") || file.type.includes("json") || file.type.includes("xml") || TEXT_FILE_RE.test(file.name);
        if (!isText) {
          toast("Attach images or text files (txt, md, json, csv, log, yml, xml)", { tone: "error" });
          continue;
        }
        if (file.size > 200 * 1024) {
          toast(`${file.name} is larger than 200 KB`, { tone: "error" });
          continue;
        }
        next.push({
          kind: "file",
          name: file.name,
          mime: file.type || "text/plain",
          data: await file.text(),
        });
      }
    }
    setAttachments(next);
    if (fileInputRef.current) fileInputRef.current.value = "";
  }

  async function sendMessage() {
    const text = draft.trim();
    if ((!text && attachments.length === 0) || sending || !state) return;
    setSending(true);
    setError("");
    try {
      const detail = await api.agentSendMessage(
        props.serverId,
        conversationId,
        text,
        attachments,
      );
      setActive(detail);
      setConversationId(detail.conversation.id);
      setDraft("");
      setAttachments([]);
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
      if (settingsOpen && settingsTab === "audit") void loadAudit();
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
      if (settingsOpen && settingsTab === "audit") void loadAudit();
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
  if (!state || !usage) {
    return (
      <div className="svc-page">
        <div className="form-error">{error || "Agent Connect could not load."}</div>
      </div>
    );
  }

  return (
    <div className="svc-page agent-page agent-claude">
      <div className="agent-layout">
        <aside className="agent-sidebar">
          <div className="agent-side-top">
            <span className="agent-side-brand">
              <span className="agent-side-mark">
                <Icon name="agent" size={14} />
              </span>
              Agent
            </span>
            <button
              type="button"
              className="agent-new-btn"
              title="New chat"
              aria-label="New chat"
              onClick={newChat}
            >
              <Icon name="plus" size={15} />
            </button>
          </div>
          <div className="agent-side-label">Chats</div>
          <div className="agent-history-list" aria-label="Chat history">
            {state.conversations.length === 0 ? (
              <div className="agent-history-empty">No chats yet</div>
            ) : (
              state.conversations.map((conv) => (
                <button
                  key={conv.id}
                  type="button"
                  className={`agent-history-item ${conversationId === conv.id && !settingsOpen ? "active" : ""}`}
                  onClick={() => void selectConversation(conv.id)}
                >
                  <span className="agent-history-title">{conv.title}</span>
                  <span className="agent-history-meta">
                    {conv.pendingCount > 0 && (
                      <span className="agent-tab-badge">{conv.pendingCount}</span>
                    )}
                    {formatDay(conv.updatedAt)}
                  </span>
                </button>
              ))
            )}
          </div>
          <div className="agent-side-foot">
            <div className="agent-side-usage">
              <span>This month</span>
              <strong>
                {usage.monthTokens.toLocaleString()}
                {usage.tokenCap > 0 ? ` / ${usage.tokenCap.toLocaleString()}` : ""} tokens
              </strong>
              <em>
                ${usage.monthCostUsd.toFixed(2)}
                {usage.costCapUsd > 0 ? ` / $${usage.costCapUsd.toFixed(2)}` : ""}
              </em>
            </div>
            <button
              type="button"
              className="agent-settings-btn"
              onClick={() => setSettingsOpen(true)}
            >
              <Icon name="gear" size={14} /> Agent Settings
            </button>
          </div>
        </aside>

        <section className="agent-main">
          {settingsOpen ? (
            <div className="agent-settings-view">
              <header className="agent-main-head">
                <button
                  type="button"
                  className="btn ghost small"
                  onClick={() => setSettingsOpen(false)}
                >
                  <Icon name="chevronLeft" size={13} /> Back to chat
                </button>
                <strong className="agent-main-title">Agent Settings</strong>
                <div className="ws-grow" />
                <div className="segmented agent-settings-tabs" role="tablist" aria-label="Agent settings sections">
                  {(
                    [
                      ["permissions", "Permissions"],
                      ["providers", "Providers"],
                      ["audit", "Audit"],
                    ] as [SettingsTab, string][]
                  ).map(([id, label]) => (
                    <button
                      key={id}
                      type="button"
                      role="tab"
                      aria-selected={settingsTab === id}
                      className={settingsTab === id ? "active" : ""}
                      onClick={() => setSettingsTab(id)}
                    >
                      {label}
                    </button>
                  ))}
                </div>
              </header>
              <div className="agent-settings-content">
                {usage.exhausted && (
                  <div className="form-error">
                    Monthly Agent Connect cap reached. Raise it in Permissions or wait for next month.
                  </div>
                )}

                {settingsTab === "permissions" && (
                  <div className="agent-permissions-pane">
                    <section className="svc-card">
                      <div className="svc-card-head">
                        <Icon name="shield" size={14} />
                        <span className="svc-card-title">Permissions & limits</span>
                        <div className="ws-grow" />
                        <span className="text-faint text-small">0 = unlimited</span>
                      </div>
                      <div className="agent-preset-row">
                        {PRESETS.map((preset) => (
                          <button
                            key={preset.id}
                            type="button"
                            className="btn secondary small"
                            onClick={() => applyPreset(preset.id)}
                          >
                            {preset.label}
                          </button>
                        ))}
                        <div className="ws-grow" />
                        <button
                          type="button"
                          className="btn primary small"
                          onClick={() => void savePermissions()}
                          disabled={savingSettings}
                        >
                          {savingSettings ? <Spinner size={12} /> : <Icon name="save" size={12} />}
                          Save permissions
                        </button>
                      </div>
                      <div className="agent-limit-row">
                        <label className="field">
                          <span>Monthly token cap</span>
                          <input
                            type="number"
                            min={0}
                            value={tokenCap}
                            onChange={(event) => setTokenCap(event.target.value)}
                          />
                        </label>
                        <label className="field">
                          <span>Monthly cost cap (USD)</span>
                          <input
                            type="number"
                            min={0}
                            step="0.5"
                            value={costCap}
                            onChange={(event) => setCostCap(event.target.value)}
                          />
                        </label>
                        <div className="agent-limit-usage">
                          <span>This month</span>
                          <strong>
                            {usage.monthTokens.toLocaleString()} tokens · ${usage.monthCostUsd.toFixed(2)}
                          </strong>
                        </div>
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
                        <span className="text-faint text-small">
                          Agent can only use checked databases
                        </span>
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

                {settingsTab === "providers" && (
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
                          <span className="ws-chip">
                            {editProvider.keyStored
                              ? "Key in OS keychain"
                              : editProvider.custom
                                ? "Custom endpoint"
                                : "No key"}
                          </span>
                          <div className="ws-grow" />
                          <button
                            type="button"
                            className="btn secondary small"
                            onClick={() => void loadModels(editProvider.id)}
                            disabled={modelsLoading}
                          >
                            {modelsLoading ? <Spinner size={11} /> : <Icon name="refresh" size={12} />}
                            Load models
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
                              placeholder={
                                editProvider.keyStored
                                  ? "Saved in the OS keychain — paste a new key to replace"
                                  : editProvider.custom
                                    ? "API key (optional for custom endpoints)"
                                    : "Paste API key"
                              }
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
                              disabled={
                                savingProvider ||
                                (editProvider.requiresKey &&
                                  !editProvider.keyStored &&
                                  !providerKey.trim())
                              }
                            >
                              {savingProvider ? <Spinner size={12} /> : <Icon name="save" size={12} />}
                              Save connection
                            </button>
                            {editProvider.keyStored && (
                              <button
                                type="button"
                                className="btn secondary small"
                                onClick={() => void removeProviderKey()}
                                disabled={savingProvider}
                              >
                                Remove key
                              </button>
                            )}
                            <span className="text-faint text-small">
                              Keys are stored only in the OS keychain. Decora never shows or sends
                              saved keys.
                            </span>
                          </div>
                          {models?.provider === editProvider.id && (
                            <div className="agent-model-result">
                              {models.warning && <div className="agent-hint">{models.warning}</div>}
                              <div className="agent-model-chips">
                                {models.models.slice(0, 12).map((m) => (
                                  <span className="agent-model-chip" key={m.id}>
                                    {m.label || m.id}
                                  </span>
                                ))}
                                {models.models.length === 0 && (
                                  <span className="text-faint text-small">
                                    No models returned — enter a model id in the model picker.
                                  </span>
                                )}
                              </div>
                            </div>
                          )}
                        </div>
                      </section>
                    )}
                  </div>
                )}

                {settingsTab === "audit" && (
                  <div className="agent-audit-pane">
                    <div className="agent-audit-toolbar">
                      <span className="text-muted text-small">
                        Permission history, approvals, executions, rollbacks and dry runs for this
                        server.
                      </span>
                      <div className="ws-grow" />
                      <button
                        type="button"
                        className="btn secondary small"
                        onClick={() => void loadAudit()}
                        disabled={auditLoading}
                      >
                        {auditLoading ? <Spinner size={11} /> : <Icon name="refresh" size={12} />}
                        Refresh
                      </button>
                      <button
                        type="button"
                        className="btn secondary small"
                        onClick={() => void exportAudit()}
                      >
                        <Icon name="download" size={12} /> Export CSV
                      </button>
                    </div>
                    {auditLoading && audit.length === 0 ? (
                      <div className="ws-loading">
                        <Spinner size={16} /> Loading audit history…
                      </div>
                    ) : audit.length === 0 ? (
                      <div className="svc-card svc-empty">No agent activity yet.</div>
                    ) : (
                      <div className="agent-audit-list">
                        {audit.map((event) => (
                          <article className="agent-audit-row" key={event.id}>
                            <div className="agent-audit-head">
                              <span
                                className={`ws-chip agent-decision ${statusTone(event.decision || event.kind)}`}
                              >
                                {event.kind}
                                {event.decision ? ` · ${event.decision}` : ""}
                              </span>
                              <strong>{event.summary || event.tool || "Event"}</strong>
                              {event.risk && (
                                <span className={`agent-risk ${riskTone(event.risk)}`}>
                                  {event.risk}
                                </span>
                              )}
                              <div className="ws-grow" />
                              <time className="text-faint text-small">
                                {formatTime(event.createdAt)}
                              </time>
                            </div>
                            <div className="agent-audit-meta">
                              {event.module ? moduleLabel(event.module) : ""}
                              {event.tool ? ` · ${event.tool}` : ""}
                              {event.reason ? ` · Why: ${event.reason}` : ""}
                            </div>
                            {(event.result || event.error || event.health) && (
                              <div className="agent-audit-result">
                                {event.result && <span>Result: {event.result}</span>}
                                {event.error && (
                                  <span className="agent-tone-danger">Error: {event.error}</span>
                                )}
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
            </div>
          ) : (
            <div className="agent-chat-view">
              <header className="agent-main-head">
                <div className="agent-main-title-wrap">
                  <span className="agent-main-mark">
                    <Icon name="agent" size={15} />
                  </span>
                  <div>
                    <strong className="agent-main-title">Agent Connect</strong>
                    <span className="agent-main-sub">
                      {providerLabel}
                      {modelSelection ? ` · ${modelTriggerLabel}` : ""} · {effort} effort
                    </span>
                  </div>
                </div>
                <button
                  type="button"
                  className="btn secondary small"
                  onClick={() => setSettingsOpen(true)}
                >
                  <Icon name="gear" size={13} /> Agent Settings
                </button>
              </header>

              {usage.exhausted && (
                <div className="form-error">
                  Monthly Agent Connect cap reached. Raise it in Permissions or wait for next month.
                </div>
              )}
              {!providerConfigured && (
                <div className="agent-banner">
                  <span>
                    <strong>{provider?.label || "Provider"} is not connected.</strong> Add an API key
                    in Agent Settings → Providers.
                  </span>
                  <button
                    type="button"
                    className="btn secondary small"
                    onClick={() => {
                      setSettingsTab("providers");
                      setSettingsOpen(true);
                    }}
                  >
                    Open Providers
                  </button>
                </div>
              )}
              {models?.warning && providerConfigured && (
                <div className="agent-hint">{models.warning}</div>
              )}
              {error && <div className="form-error">{error}</div>}

              <div className="agent-conversation" aria-live="polite">
                {!active || active.messages.length === 0 ? (
                  <div className="agent-empty-state">
                    <span className="agent-empty-mark large">
                      <Icon name="agent" size={26} />
                    </span>
                    <h2>How can I help with this server?</h2>
                    <p>
                      Ask about status, files, services or changes. Reads follow your module
                      permissions; every write, deploy or delete waits for your approval.
                    </p>
                  </div>
                ) : (
                  <div className="agent-thread">
                    {active.messages.map((msg) =>
                      msg.role === "user" ? (
                        <div key={msg.id} className="agent-msg-row user">
                          <div className="agent-user-bubble">
                            <div className="agent-user-text">{msg.content}</div>
                            <div className="agent-msg-time">{formatTime(msg.createdAt)}</div>
                          </div>
                        </div>
                      ) : (
                        <div key={msg.id} className="agent-msg-row assistant">
                          <span className="agent-assistant-avatar">
                            <Icon name="agent" size={13} />
                          </span>
                          <div className="agent-assistant-main">
                            <div
                              className="agent-markdown"
                              dangerouslySetInnerHTML={{
                                __html: renderMarkdown(msg.content, { agent: true }),
                              }}
                            />
                            <div className="agent-msg-foot">
                              <span className="agent-msg-meta">
                                {msg.model || modelSelection}
                                {msg.tokensIn + msg.tokensOut > 0
                                  ? ` · ${(msg.tokensIn + msg.tokensOut).toLocaleString()} tokens`
                                  : ""}
                                {msg.costUsd > 0 ? ` · $${msg.costUsd.toFixed(4)}` : ""}
                              </span>
                              <div className="ws-grow" />
                              <button
                                type="button"
                                className="agent-copy-btn"
                                title="Copy response"
                                aria-label="Copy response"
                                onClick={() => void copyText(msg.content)}
                              >
                                <Icon name="copy" size={12} /> Copy
                              </button>
                            </div>
                          </div>
                        </div>
                      ),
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
                            onConfirmText={(value) =>
                              setConfirmTexts((prev) => ({ ...prev, [action.id]: value }))
                            }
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
                    <div ref={conversationEndRef} />
                  </div>
                )}
              </div>

              <div className="agent-composer-shell">
                {attachments.length > 0 && (
                  <div className="agent-attachment-row">
                    {attachments.map((att, index) => (
                      <span className="agent-attachment-chip" key={`${att.name}-${index}`}>
                        <Icon name={att.kind === "image" ? "eye" : "file"} size={12} />
                        <span className="agent-attachment-name">{att.name}</span>
                        <button
                          type="button"
                          aria-label={`Remove ${att.name}`}
                          onClick={() =>
                            setAttachments((prev) => prev.filter((_, idx) => idx !== index))
                          }
                        >
                          <Icon name="close" size={10} />
                        </button>
                      </span>
                    ))}
                  </div>
                )}
                <textarea
                  ref={composerRef}
                  className="agent-composer-input"
                  rows={1}
                  value={draft}
                  placeholder={
                    providerConfigured
                      ? "Message Agent Connect…"
                      : "Connect an AI provider in Agent Settings to start…"
                  }
                  aria-label="Message to agent"
                  onChange={(event) => setDraft(event.target.value)}
                  onKeyDown={(event) => {
                    if (
                      event.key === "Enter" &&
                      !event.shiftKey &&
                      !event.nativeEvent.isComposing
                    ) {
                      event.preventDefault();
                      void sendMessage();
                    }
                  }}
                />
                <div className="agent-composer-bar">
                  {modelSupportsImages && (
                    <>
                      <input
                        ref={fileInputRef}
                        type="file"
                        hidden
                        multiple
                        accept="image/png,image/jpeg,image/webp,image/gif,.txt,.md,.json,.csv,.log,.yml,.yaml,.xml,text/plain,application/json"
                        onChange={(event) => void attachFiles(event.target.files)}
                      />
                      <button
                        type="button"
                        className="agent-attach-btn"
                        title="Attach image or text file"
                        aria-label="Attach file or image"
                        onClick={() => fileInputRef.current?.click()}
                      >
                        <Icon name="plus" size={17} />
                      </button>
                    </>
                  )}
                  <div className="ws-grow" />

                  <div className="agent-model-anchor" ref={modelAnchorRef}>
                    {modelPopoverOpen && (
                      <div
                        className="agent-model-popover"
                        role="dialog"
                        aria-label="Choose model and effort"
                      >
                        <div className="agent-model-pop-head">
                          <label className="agent-model-provider">
                            <span>Provider</span>
                            <select
                              aria-label="Provider"
                              value={providerId}
                              onChange={(event) => void changeProvider(event.target.value)}
                            >
                              {state.providers.map((item) => (
                                <option key={item.id} value={item.id}>
                                  {item.label}
                                  {item.configured ? "" : " (not connected)"}
                                </option>
                              ))}
                            </select>
                          </label>
                        </div>
                        <div className="agent-model-search">
                          <Icon name="search" size={13} />
                          <input
                            autoFocus
                            placeholder="Search models"
                            aria-label="Search models"
                            value={modelSearch}
                            onChange={(event) => setModelSearch(event.target.value)}
                          />
                        </div>
                        <div className="agent-model-options" role="listbox" aria-label="Models">
                          {modelsLoading ? (
                            <div className="agent-model-empty">
                              <Spinner size={12} /> Loading models…
                            </div>
                          ) : filteredModels.length === 0 ? (
                            <div className="agent-model-empty">No matching models.</div>
                          ) : (
                            filteredModels.map((model) => {
                              const activeModel = model.id === modelSelection;
                              return (
                                <button
                                  key={model.id}
                                  type="button"
                                  role="option"
                                  aria-selected={activeModel}
                                  className={`agent-model-option ${activeModel ? "active" : ""}`}
                                  onClick={() => void changeModel(model.id)}
                                >
                                  <span className="agent-model-option-main">
                                    <strong>{model.label || model.id}</strong>
                                    <span>{model.id}</span>
                                  </span>
                                  {model.supportsImages && (
                                    <span className="agent-model-vision" title="Supports images and files">
                                      Vision
                                    </span>
                                  )}
                                  {activeModel && (
                                    <span className="agent-model-check">
                                      <Icon name="check" size={11} />
                                    </span>
                                  )}
                                </button>
                              );
                            })
                          )}
                          {requiresManualModel && (
                            <label className="agent-manual-model">
                              <span>Model id</span>
                              <input
                                value={modelSelection}
                                placeholder="e.g. command-code-v1"
                                aria-label="Manual model id"
                                onChange={(event) => setModelSelection(event.target.value)}
                                onBlur={() => void saveSelection(providerId, modelSelection, effort)}
                              />
                            </label>
                          )}
                        </div>
                        <div className="agent-effort-box">
                          <div className="agent-effort-head">
                            <span>Effort</span>
                            <strong>{EFFORTS[effortIndex]?.label || "Medium"}</strong>
                          </div>
                          <input
                            type="range"
                            min={0}
                            max={2}
                            step={1}
                            value={effortIndex}
                            aria-label="Effort slider"
                            onChange={(event) =>
                              void changeEffort(EFFORTS[Number(event.target.value)]?.value || "medium")
                            }
                          />
                          <div className="agent-effort-labels">
                            <span>Low</span>
                            <span>Medium</span>
                            <span>High</span>
                          </div>
                        </div>
                      </div>
                    )}
                    <button
                      type="button"
                      className="agent-model-trigger"
                      aria-haspopup="dialog"
                      aria-expanded={modelPopoverOpen}
                      title="Model and effort"
                      onClick={() => setModelPopoverOpen((prev) => !prev)}
                    >
                      <span className="agent-model-trigger-label">{modelTriggerLabel}</span>
                      <span className="agent-model-trigger-effort">{EFFORTS[effortIndex]?.label}</span>
                      <Icon
                        name="chevronDown"
                        size={12}
                        className={modelPopoverOpen ? "flip" : ""}
                      />
                    </button>
                  </div>

                  <button
                    type="button"
                    className="agent-send-btn"
                    aria-label="Send message"
                    title="Send (Enter)"
                    disabled={
                      sending ||
                      (!draft.trim() && attachments.length === 0) ||
                      !providerConfigured ||
                      !modelSelection
                    }
                    onClick={() => void sendMessage()}
                  >
                    {sending ? <Spinner size={14} /> : <Icon name="arrowUp" size={16} />}
                  </button>
                </div>
              </div>
            </div>
          )}
        </section>
      </div>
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
        <span className={`ws-chip agent-decision ${statusTone(action.status)}`}>
          {action.status.replace("_", " ")}
        </span>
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
            <button
              type="button"
              className="btn secondary small"
              onClick={props.onDeny}
              disabled={props.busy}
            >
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
              <button
                type="button"
                className="btn secondary small"
                onClick={props.onRollback}
                disabled={props.busy}
              >
                {props.busy ? <Spinner size={11} /> : <Icon name="refresh" size={12} />} Rollback
              </button>
            )}
            {action.rolledBackAt && (
              <span className="text-faint text-small">
                Rolled back {formatTime(action.rolledBackAt)}
              </span>
            )}
          </>
        )}
      </div>
    </article>
  );
}

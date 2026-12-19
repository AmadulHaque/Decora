import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { MouseEvent as ReactMouseEvent } from "react";
import { ClipboardSetText, EventsOn } from "../../../wailsjs/runtime/runtime";
import { api, errorMessage } from "../../lib/api";
import { actionResultMarkdown, prettyJSON } from "../../lib/agentMarkdown";
import { renderMarkdown } from "../../lib/markdown";
import { toast } from "../../lib/toast";
import type {
  AgentActionView,
  AgentAttachmentInput,
  AgentAuditEvent,
  AgentChatMessage,
  AgentConversationDetail,
  AgentConversationSummary,
  AgentModelsResult,
  AgentPermission,
  AgentPermissions,
  AgentRule,
  AgentServerSettingsInput,
  AgentState,
  AgentStreamEvent,
} from "../../lib/types";
import { Icon, Modal, Spinner } from "../../components/ui";

type SettingsTab = "permissions" | "rules" | "providers" | "audit";
type Preset = "read_only" | "read_write" | "read_delete" | "read_deploy" | "all";

interface StreamState {
  messageId: string;
  chunks: string[];
  index: number;
  shown: string;
}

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
  { id: "read_only", label: "Read only" },
  { id: "read_write", label: "Read+Write" },
  { id: "read_delete", label: "Read+Delete" },
  { id: "read_deploy", label: "Read+Deploy" },
  { id: "all", label: "All" },
];

const IMAGE_MIMES = ["image/png", "image/jpeg", "image/webp", "image/gif"];
const TEXT_FILE_RE = /\.(txt|md|json|csv|log|ya?ml|xml)$/i;
const CONVERSATION_PAGE_SIZE = 10;
const AUDIT_PAGE_SIZE = 10;

const SLASH_COMMANDS = [
  { id: "clear", label: "/clear", description: "Start a new chat" },
  { id: "model", label: "/model", description: "Switch model and effort" },
  { id: "permissions", label: "/permissions", description: "Open Decora AI Settings permissions" },
  { id: "help", label: "/help", description: "Show slash commands" },
] as const;

interface ToolTag { name: string; status: string; message: string; }
interface QueuedMessage { text: string; attachments: AgentAttachmentInput[]; }
interface OptimisticUser { text: string; attachments: string[]; createdAt: string; }

function formatElapsed(ms: number): string {
  const sec = Math.max(0, Math.floor(ms / 1000));
  return `${sec}s`;
}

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

function splitStreamChunks(content: string): string[] {
  const lines = content.split("\n");
  const chunks: string[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (
      line.trim().startsWith("|") &&
      i + 1 < lines.length &&
      /^\s*\|?\s*:?-{2,}:?/.test(lines[i + 1])
    ) {
      chunks.push(`${line}\n${lines[i + 1]}\n`);
      i += 2;
      while (i < lines.length && lines[i].includes("|") && lines[i].trim() !== "") {
        chunks.push(`${lines[i]}\n`);
        i++;
      }
      continue;
    }
    if (line.trim().startsWith("```")) {
      let end = i + 1;
      while (end < lines.length && !lines[end].trim().startsWith("```")) end++;
      if (end < lines.length) end += 1;
      chunks.push(`${lines.slice(i, end).join("\n")}\n`);
      i = end;
      continue;
    }
    if (line.length > 90 && !/[*_`\[\]|#]/.test(line)) {
      const words = line.split(" ");
      let current = "";
      for (const word of words) {
        if (current && (current + " " + word).length > 52) {
          chunks.push(current + " ");
          current = word;
        } else {
          current = current ? current + " " + word : word;
        }
      }
      if (current) chunks.push(current + "\n");
      i++;
      continue;
    }
    chunks.push(`${line}\n`);
    i++;
  }
  return chunks.length > 0 ? chunks : [content];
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
  const [actionDetailId, setActionDetailId] = useState<string | null>(null);
  const [stream, setStream] = useState<StreamState | null>(null);
  const [liveText, setLiveText] = useState("");
  const liveTextRef = useRef("");
  const [liveStage, setLiveStage] = useState<{ stage: string; message: string }>({ stage: "", message: "" });
  const [toolTags, setToolTags] = useState<ToolTag[]>([]);
  const [selectedTool, setSelectedTool] = useState<ToolTag | null>(null);
  const [runStartedAt, setRunStartedAt] = useState<number | null>(null);
  const [elapsedMs, setElapsedMs] = useState(0);
  const [optimisticUser, setOptimisticUser] = useState<OptimisticUser | null>(null);
  const [queued, setQueued] = useState<QueuedMessage | null>(null);
  const queuedRef = useRef<QueuedMessage | null>(null);
  const [lastFailed, setLastFailed] = useState<QueuedMessage | null>(null);
  const [slashIndex, setSlashIndex] = useState(0);
  const [showJumpBottom, setShowJumpBottom] = useState(false);
  const autoScrollRef = useRef(true);
  const conversationRef = useRef<HTMLDivElement | null>(null);
  const runIdRef = useRef("");
  const runSeqRef = useRef(0);
  const stopPromiseRef = useRef<Promise<unknown> | null>(null);
  const [conversationSearch, setConversationSearch] = useState("");
  const [renamingId, setRenamingId] = useState("");
  const [renameDraft, setRenameDraft] = useState("");
  const [editingMessageId, setEditingMessageId] = useState("");
  const [workingChatId, setWorkingChatId] = useState("");
  const [unreadChats, setUnreadChats] = useState<Set<string>>(new Set());
  const conversationIdRef = useRef("");
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const composerRef = useRef<HTMLTextAreaElement | null>(null);
  const conversationEndRef = useRef<HTMLDivElement | null>(null);
  const modelAnchorRef = useRef<HTMLDivElement | null>(null);

  const [conversationList, setConversationList] = useState<AgentConversationSummary[]>([]);
  const [conversationTotal, setConversationTotal] = useState(0);
  const [conversationPage, setConversationPage] = useState(1);
  const [historyLoading, setHistoryLoading] = useState(false);

  const [rules, setRules] = useState<AgentRule[]>([]);
  const [ruleKind, setRuleKind] = useState<"want" | "avoid">("want");
  const [ruleBody, setRuleBody] = useState("");
  const [ruleEditingId, setRuleEditingId] = useState("");
  const [savingRule, setSavingRule] = useState(false);
  const [deletingRule, setDeletingRule] = useState("");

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
  const [sensitiveDraft, setSensitiveDraft] = useState("");
  const [allWarning, setAllWarning] = useState(false);

  const [auditEvents, setAuditEvents] = useState<AgentAuditEvent[]>([]);
  const [auditPage, setAuditPage] = useState(1);
  const [auditTotal, setAuditTotal] = useState(0);
  const [auditLoading, setAuditLoading] = useState(false);

  const syncFromState = useCallback(
    (
      next: AgentState,
      options?: {
        preserveActive?: boolean;
        preserveDrafts?: boolean;
        preserveHistory?: boolean;
      },
    ) => {
      setState(next);
      setProviderId(next.settings.provider);
      setModelSelection((prev) => next.settings.model || prev);
      setEffort(next.settings.effort || "medium");
      setSelectedProvider((prev) =>
        prev && next.providers.some((p) => p.id === prev) ? prev : next.settings.provider,
      );
      setRules(next.rules ?? []);
      if (!options?.preserveDrafts) {
        setPermDraft(clonePermissions(next.settings.permissions));
        setAllowDraft([...next.settings.databaseAllowlist]);
        setTokenCap(String(next.settings.tokenCap));
        setCostCap(String(next.settings.costCapUsd));
        setSensitiveDraft((next.settings.sensitiveBlocklist ?? []).join("\n"));
      }
      if (!options?.preserveHistory) {
        setConversationList(next.conversations ?? []);
        setConversationTotal(next.conversationsTotal ?? next.conversations?.length ?? 0);
        setConversationPage(1);
      }
      if (!options?.preserveActive) {
        if (next.active) {
          setActive(next.active);
          setConversationId(next.active.conversation.id);
        } else {
          setActive(null);
          setConversationId("");
        }
        setStream(null);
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
    conversationIdRef.current = conversationId;
  }, [conversationId]);

  useEffect(() => {
    const el = composerRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 180)}px`;
  }, [draft]);

  useEffect(() => {
    if (settingsOpen || modelPopoverOpen || !autoScrollRef.current) return;
    const el = conversationRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [
    active?.messages.length,
    active?.actions.length,
    sending,
    stream?.shown.length,
    liveText,
    toolTags.length,
    optimisticUser,
    settingsOpen,
    modelPopoverOpen,
  ]);

  useEffect(() => {
    if (!runStartedAt || !sending) return;
    const timer = window.setInterval(() => setElapsedMs(Date.now() - runStartedAt), 200);
    return () => window.clearInterval(timer);
  }, [runStartedAt, sending]);

  useEffect(() => {
    const off = EventsOn("agent:stream", (payload: unknown) => {
      const ev = payload as AgentStreamEvent;
      if (!ev || ev.serverId !== props.serverId || ev.runId !== runIdRef.current) return;
      if (ev.type === "status") {
        setLiveStage({ stage: ev.stage || "thinking", message: ev.message || "Thinking…" });
      } else if (ev.type === "delta") {
        liveTextRef.current += ev.text || "";
        setLiveText(liveTextRef.current);
        setLiveStage({ stage: "writing", message: "Writing answer…" });
      } else if (ev.type === "tool") {
        const tag: ToolTag = {
          name: ev.tool || "tool",
          status: ev.toolStatus || "done",
          message: ev.message || "",
        };
        setToolTags((prev) => {
          const idx = prev.findIndex((item) => item.name === tag.name);
          if (idx >= 0) {
            const next = [...prev];
            next[idx] = tag;
            return next;
          }
          return [...prev, tag];
        });
        setSelectedTool(tag);
        setLiveStage({ stage: "tool", message: ev.message || `Running ${tag.name}…` });
      } else if (ev.type === "error") {
        setError(ev.message || "Provider request failed");
        setLiveStage({ stage: "error", message: ev.message || "Failed" });
      } else if (ev.type === "done") {
        setLiveStage({ stage: "done", message: "Done" });
      } else if (ev.type === "stopped") {
        setLiveStage({ stage: "stopped", message: "Stopped" });
      }
    });
    return () => {
      if (typeof off === "function") off();
    };
  }, [props.serverId]);

  useEffect(() => {
    if (!stream) return;
    if (stream.index >= stream.chunks.length) {
      setStream(null);
      return;
    }
    const chunk = stream.chunks[stream.index] ?? "";
    const delay = stream.index === 0 ? 70 : Math.min(115, 45 + chunk.length * 2.2);
    const timer = window.setTimeout(() => {
      setStream((prev) => {
        if (!prev || prev.messageId !== stream.messageId) return prev;
        const nextIndex = prev.index + 1;
        return {
          ...prev,
          index: nextIndex,
          shown: prev.chunks.slice(0, nextIndex).join(""),
        };
      });
    }, delay);
    return () => window.clearTimeout(timer);
  }, [stream]);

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
    async (options?: {
      preserveActive?: boolean;
      preserveDrafts?: boolean;
      preserveHistory?: boolean;
    }) => {
      const next = await api.agentState(props.serverId);
      syncFromState(next, options);
      return next;
    },
    [props.serverId, syncFromState],
  );

  const loadConversationPage = useCallback(
    async (page: number) => {
      setHistoryLoading(true);
      try {
        const result = await api.agentConversations(
          props.serverId,
          page,
          CONVERSATION_PAGE_SIZE,
        );
        setConversationList(result.conversations);
        setConversationTotal(result.total);
        setConversationPage(result.page);
      } catch (e) {
        toast(errorMessage(e), { tone: "error" });
      } finally {
        setHistoryLoading(false);
      }
    },
    [props.serverId],
  );

  const loadAuditPage = useCallback(
    async (page: number) => {
      setAuditLoading(true);
      try {
        const result = await api.agentAudit(
          props.serverId,
          AUDIT_PAGE_SIZE,
          (page - 1) * AUDIT_PAGE_SIZE,
        );
        setAuditEvents(result.events);
        setAuditTotal(result.total);
        setAuditPage(page);
      } catch (e) {
        toast(errorMessage(e), { tone: "error" });
      } finally {
        setAuditLoading(false);
      }
    },
    [props.serverId],
  );

  useEffect(() => {
    if (settingsOpen && settingsTab === "audit") void loadAuditPage(auditPage);
  }, [settingsOpen, settingsTab, auditPage, loadAuditPage]);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      const q = conversationSearch.trim();
      if (!q) {
        void loadConversationPage(1);
        return;
      }
      api
        .agentSearchConversations(props.serverId, q, 1, CONVERSATION_PAGE_SIZE)
        .then((result) => {
          setConversationList(result.conversations);
          setConversationTotal(result.total);
          setConversationPage(1);
        })
        .catch(() => undefined);
    }, 260);
    return () => window.clearTimeout(timer);
  }, [conversationSearch, props.serverId]);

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
  const modelTriggerLabel = selectedModelOption?.label || modelSelection || "Choose model";
  const providerLabel = provider?.label || providerId;
  const pending = (active?.actions ?? []).filter((action) => action.status === "pending");
  const recent = (active?.actions ?? [])
    .filter((action) => action.status !== "pending")
    .slice()
    .reverse()
    .slice(0, 6);
  const actionDetail = actionDetailId
    ? (active?.actions ?? []).find((item) => item.id === actionDetailId) ?? null
    : null;
  const usage = state?.usage;
  const conversationPages = Math.max(1, Math.ceil(conversationTotal / CONVERSATION_PAGE_SIZE));
  const auditPages = Math.max(1, Math.ceil(auditTotal / AUDIT_PAGE_SIZE));

  const applyConversationDetail = useCallback(
    (detail: AgentConversationDetail, previousIds: Set<string>, animate: boolean) => {
      setActive(detail);
      setConversationId(detail.conversation.id);
      if (!animate) {
        setStream(null);
        return;
      }
      const fresh = detail.messages.filter(
        (message) => message.role === "assistant" && !previousIds.has(message.id),
      );
      if (fresh.length === 0) {
        setStream(null);
        return;
      }
      const target = fresh[fresh.length - 1];
      setStream({
        messageId: target.id,
        chunks: splitStreamChunks(target.content),
        index: 0,
        shown: "",
      });
    },
    [],
  );

  const messageIds = useCallback(
    (messages: AgentChatMessage[] | undefined) => new Set((messages ?? []).map((m) => m.id)),
    [],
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
        sensitiveBlocklist: state.settings.sensitiveBlocklist ?? [],
      };
      try {
        await api.agentSaveSettings(props.serverId, input);
        const next = await api.agentState(props.serverId);
        syncFromState(next, { preserveActive: true, preserveDrafts: true, preserveHistory: true });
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
      await reloadState({ preserveActive: true, preserveDrafts: true, preserveHistory: true });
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
      await reloadState({ preserveActive: true, preserveDrafts: true, preserveHistory: true });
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
        sensitiveBlocklist: sensitiveDraft
          .split(/[\n,;]+/)
          .map((entry) => entry.trim())
          .filter(Boolean),
      });
      await reloadState({ preserveActive: true, preserveHistory: true });
      setState((prev) => (prev ? { ...prev, settings: next } : prev));
      toast("Decora Chat permissions saved");
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setSavingSettings(false);
    }
  }

  async function saveRule() {
    const body = ruleBody.trim();
    if (!body) {
      toast("Write the rule first", { tone: "error" });
      return;
    }
    setSavingRule(true);
    try {
      const nextRules = await api.agentSaveRule(props.serverId, {
        id: ruleEditingId || undefined,
        kind: ruleKind,
        body,
      });
      setRules(nextRules);
      setRuleBody("");
      setRuleKind("want");
      setRuleEditingId("");
      toast(ruleEditingId ? "Rule updated" : "Rule added");
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setSavingRule(false);
    }
  }

  async function deleteRule(rule: AgentRule) {
    setDeletingRule(rule.id);
    try {
      const nextRules = await api.agentDeleteRule(props.serverId, rule.id);
      setRules(nextRules);
      if (ruleEditingId === rule.id) {
        setRuleEditingId("");
        setRuleBody("");
        setRuleKind("want");
      }
      toast("Rule deleted");
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setDeletingRule("");
    }
  }

  function editRule(rule: AgentRule) {
    setRuleEditingId(rule.id);
    setRuleKind(rule.kind === "avoid" ? "avoid" : "want");
    setRuleBody(rule.body);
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
    setAllWarning(preset === "all");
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

  const sendMessageRef = useRef<(text?: string, attachments?: AgentAttachmentInput[]) => Promise<void>>(async () => {});

  const scrollToBottom = useCallback((smooth = false) => {
    const el = conversationRef.current;
    if (!el) return;
    autoScrollRef.current = true;
    setShowJumpBottom(false);
    if (smooth) el.scrollTo({ top: el.scrollHeight, behavior: "smooth" });
    else el.scrollTop = el.scrollHeight;
  }, []);

  const stopRun = useCallback(async () => {
    if (!sending || !runIdRef.current) return;
    const runId = runIdRef.current;
    runSeqRef.current += 1;
    setSending(false);
    setStream(null);
    setLiveStage({ stage: "stopped", message: "Stopped" });
    setOptimisticUser(null);
    let stopPromise: Promise<unknown>;
    stopPromise = api
      .agentStop(props.serverId, runId)
      .then((result) => {
        if (result.detail) {
          setActive(result.detail);
          setConversationId(result.detail.conversation.id);
        }
        liveTextRef.current = "";
        setLiveText("");
        setToolTags([]);
        setSelectedTool(null);
        setRunStartedAt(null);
        setElapsedMs(0);
        setLastFailed(null);
        setError("");
        const queuedMessage = queuedRef.current;
        if (queuedMessage) {
          queuedRef.current = null;
          setQueued(null);
          void sendMessageRef.current(queuedMessage.text, queuedMessage.attachments);
        }
      })
      .catch((e) => {
        toast(errorMessage(e), { tone: "error" });
      })
      .finally(() => {
        if (stopPromiseRef.current === stopPromise) stopPromiseRef.current = null;
      });
    stopPromiseRef.current = stopPromise;
    await stopPromise;
  }, [sending, props.serverId]);

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape" && sending) {
        event.preventDefault();
        event.stopPropagation();
        void stopRun();
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [sending, stopRun]);

  const slashOpen = draft.startsWith("/") && !draft.includes(" ") && !draft.includes("\n");
  const slashFiltered = slashOpen
    ? SLASH_COMMANDS.filter((command) => command.label.startsWith(draft.toLowerCase()))
    : [];

  function executeSlash(id: string) {
    setDraft("");
    setSlashIndex(0);
    if (id === "clear") newChat();
    else if (id === "model") setModelPopoverOpen(true);
    else if (id === "permissions") {
      setSettingsTab("permissions");
      setSettingsOpen(true);
    } else if (id === "help") {
      toast("Slash commands: /clear, /model, /permissions, /help");
    }
  }

  function newChat() {
    setConversationId("");
    setActive(null);
    setSettingsOpen(false);
    setDraft("");
    setAttachments([]);
    setStream(null);
    setActionDetailId(null);
    setOptimisticUser(null);
    setEditingMessageId("");
    setError("");
    setLastFailed(null);
    autoScrollRef.current = true;
    setShowJumpBottom(false);
  }

  async function selectConversation(id: string) {
    if (!id) {
      newChat();
      return;
    }
    try {
      setUnreadChats((prev) => {
        const next = new Set(prev);
        next.delete(id);
        return next;
      });
      const detail = await api.agentGetConversation(props.serverId, id);
      setConversationId(detail.conversation.id);
      applyConversationDetail(detail, new Set(), false);
      setSettingsOpen(false);
      setActionDetailId(null);
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    }
  }

  async function attachFiles(files: FileList | null) {
    if (!files || files.length === 0) return;
    const next = [...attachments];
    for (const file of Array.from(files)) {
      if (next.length >= 4) {
        toast("Attach at most 4 files or images", { tone: "error" });
        break;
      }
      if (file.type.startsWith("image/")) {
        if (!modelSupportsImages) {
          toast(
            "This model does not support images. Attach a text file (.txt, .md, .json, .csv, .log) or choose a vision-capable model.",
            { tone: "error" },
          );
          continue;
        }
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
        const isText =
          file.type.startsWith("text/") ||
          file.type.includes("json") ||
          file.type.includes("xml") ||
          TEXT_FILE_RE.test(file.name);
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

  async function sendMessage(overrideText?: string, overrideAttachments?: AgentAttachmentInput[]) {
    if (stopPromiseRef.current) {
      try {
        await stopPromiseRef.current;
      } catch {
        // ignore stop errors; the new run proceeds
      }
    }
    const text = (overrideText ?? draft).trim();
    const atts = overrideAttachments ?? attachments;
    if ((!text && atts.length === 0) || sending || !state) return;
    const runId =
      typeof crypto !== "undefined" && "randomUUID" in crypto
        ? crypto.randomUUID()
        : `run-${Date.now()}-${Math.random().toString(36).slice(2)}`;
    runIdRef.current = runId;
    const seq = ++runSeqRef.current;
    autoScrollRef.current = true;
    setShowJumpBottom(false);
    setError("");
    setLastFailed(null);
    liveTextRef.current = "";
    setLiveText("");
    setToolTags([]);
    setSelectedTool(null);
    setLiveStage({ stage: "thinking", message: "Thinking…" });
    setRunStartedAt(Date.now());
    setElapsedMs(0);
    setOptimisticUser({ text, attachments: atts.map((att) => att.name), createdAt: new Date().toISOString() });
    setSending(true);
    if (conversationId) setWorkingChatId(conversationId);
    setDraft("");
    setAttachments([]);
    const previousIds = messageIds(active?.messages);
    const editingId = editingMessageId;
    let failed = false;
    try {
      const detail =
        editingId && conversationId
          ? await api.agentEditAndResend(props.serverId, conversationId, editingId, text, atts, runId)
          : await api.agentSendMessage(props.serverId, conversationId, text, atts, runId);
      if (seq !== runSeqRef.current) return;
      const activeConv = conversationIdRef.current;
      const switchedAway = Boolean(activeConv && activeConv !== detail.conversation.id);
      const hadLive = liveTextRef.current.length > 0;
      setOptimisticUser(null);
      setEditingMessageId("");
      liveTextRef.current = "";
      setLiveText("");
      setToolTags([]);
      setSelectedTool(null);
      setLiveStage({ stage: "", message: "" });
      if (switchedAway) {
        setUnreadChats((prev) => new Set(prev).add(detail.conversation.id));
        await loadConversationPage(conversationPage);
        return;
      }
      applyConversationDetail(detail, previousIds, !hadLive);
      if (detail.conversation.id) {
        setUnreadChats((prev) => {
          const next = new Set(prev);
          next.delete(detail.conversation.id);
          return next;
        });
      }
      await reloadState({ preserveActive: true, preserveDrafts: true, preserveHistory: true });
      await loadConversationPage(conversationSearch.trim() ? conversationPage : 1);
    } catch (e) {
      if (seq !== runSeqRef.current) return;
      failed = true;
      const message = errorMessage(e);
      setError(message);
      setLastFailed({ text, attachments: atts });
      setOptimisticUser(null);
      setLiveStage({ stage: "error", message });
      toast(message, { tone: "error" });
      try {
        const next = await api.agentState(props.serverId);
        syncFromState(next, { preserveActive: true, preserveDrafts: true, preserveHistory: true });
        await loadConversationPage(1);
      } catch {
        // best effort refresh
      }
    } finally {
      if (seq === runSeqRef.current) {
        setSending(false);
        setWorkingChatId("");
        setRunStartedAt(null);
        setElapsedMs(0);
        setLiveStage({ stage: "", message: "" });
      }
      if (!failed && seq === runSeqRef.current) {
        const q = queuedRef.current;
        if (q) {
          queuedRef.current = null;
          setQueued(null);
          window.setTimeout(() => void sendMessageRef.current(q.text, q.attachments), 40);
        }
      }
    }
  }

  sendMessageRef.current = sendMessage;

  function queueCurrentMessage() {
    const text = draft.trim();
    if (!text && attachments.length === 0) return;
    const next = { text, attachments: [...attachments] };
    queuedRef.current = next;
    setQueued(next);
    setDraft("");
    setAttachments([]);
  }

  function handleComposerSubmit() {
    if (slashFiltered.length > 0) {
      const chosen = slashFiltered[Math.min(slashIndex, slashFiltered.length - 1)];
      if (chosen) executeSlash(chosen.id);
      return;
    }
    if (sending) {
      queueCurrentMessage();
      return;
    }
    void sendMessage();
  }

  async function renameConversation(id: string) {
    const title = renameDraft.trim();
    if (!title) return;
    try {
      await api.agentRenameConversation(props.serverId, id, title);
      setRenamingId("");
      setRenameDraft("");
      await loadConversationPage(conversationPage);
      if (conversationId === id) {
        setActive((prev) =>
          prev ? { ...prev, conversation: { ...prev.conversation, title } } : prev,
        );
      }
      toast("Chat renamed");
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    }
  }

  async function deleteConversation(id: string) {
    try {
      await api.agentDeleteConversation(props.serverId, id);
      if (conversationId === id) {
        setConversationId("");
        setActive(null);
      }
      await loadConversationPage(1);
      toast("Chat deleted");
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    }
  }

  function copyCodeFromEvent(event: ReactMouseEvent<HTMLElement>) {
    const target = (event.target as HTMLElement).closest<HTMLElement>(".md-copy-code");
    if (!target) return;
    const block = target.closest(".md-code-block");
    const code = block?.querySelector("pre code")?.textContent ?? "";
    if (code) void copyText(code);
  }

  async function decideAction(action: AgentActionView, approve: boolean) {
    const previousIds = messageIds(active?.messages);
    setActionBusy(action.id);
    try {
      const detail = await api.agentResolveAction(
        props.serverId,
        action.id,
        approve,
        confirmTexts[action.id] || "",
      );
      applyConversationDetail(detail, previousIds, true);
      await reloadState({
        preserveActive: true,
        preserveDrafts: true,
        preserveHistory: true,
      });
      await loadConversationPage(conversationPage);
      toast(approve ? "Action completed" : "Action denied");
      if (settingsOpen && settingsTab === "audit") void loadAuditPage(auditPage);
    } catch (e) {
      toast(errorMessage(e), { tone: "error" });
    } finally {
      setActionBusy("");
    }
  }

  async function rollbackAction(action: AgentActionView) {
    const previousIds = messageIds(active?.messages);
    setActionBusy(action.id);
    try {
      const detail = await api.agentRollbackAction(props.serverId, action.id);
      applyConversationDetail(detail, previousIds, true);
      await reloadState({
        preserveActive: true,
        preserveDrafts: true,
        preserveHistory: true,
      });
      await loadConversationPage(conversationPage);
      toast("Action rolled back");
      if (settingsOpen && settingsTab === "audit") void loadAuditPage(auditPage);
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
      anchor.download = `decora-chat-audit-${props.serverId}.csv`;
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
      <div className="agent-loading-shell" role="status" aria-live="polite">
        <div className="agent-loader">
          <span className="agent-loader-spinner">
            <Spinner size={22} />
          </span>
          <div className="agent-loader-copy">
            <strong>Opening Decora Chat</strong>
            <span>Loading chats, permissions and model settings…</span>
          </div>
        </div>
      </div>
    );
  }
  if (!state || !usage) {
    return (
      <div className="svc-page">
        <div className="form-error">{error || "Decora Chat could not load."}</div>
      </div>
    );
  }

  return (
    <>
      <div className="svc-page agent-page agent-claude">
        <div className="agent-layout">
          <aside className="agent-sidebar">
            <div className="agent-side-top">
              <span className="agent-side-brand">
                <span className="agent-side-mark">
                  <Icon name="agent" size={14} />
                </span>
                Decora Chat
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
            <div className="agent-history-search">
              <Icon name="search" size={12} />
              <input
                value={conversationSearch}
                placeholder="Search chats"
                aria-label="Search chats"
                onChange={(event) => setConversationSearch(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === "Enter" && conversationSearch.trim()) {
                    api
                      .agentSearchConversations(props.serverId, conversationSearch.trim(), 1, CONVERSATION_PAGE_SIZE)
                      .then((result) => {
                        setConversationList(result.conversations);
                        setConversationTotal(result.total);
                        setConversationPage(1);
                      })
                      .catch((e) => toast(errorMessage(e), { tone: "error" }));
                  }
                }}
              />
            </div>
            <div className="agent-history-list" aria-label="Chat history">
              {conversationList.length === 0 ? (
                <div className="agent-history-empty">No chats yet</div>
              ) : (
                conversationList.map((conv) => {
                  const workingHere = sending && (workingChatId ? workingChatId === conv.id : conversationId === conv.id);
                  const isUnread = unreadChats.has(conv.id);
                  return (
                    <div
                      key={conv.id}
                      className={`agent-history-row ${conversationId === conv.id && !settingsOpen ? "active" : ""}`}
                    >
                      {renamingId === conv.id ? (
                        <div className="agent-history-rename">
                          <input
                            autoFocus
                            value={renameDraft}
                            aria-label="Rename chat"
                            onChange={(event) => setRenameDraft(event.target.value)}
                            onKeyDown={(event) => {
                              if (event.key === "Enter") void renameConversation(conv.id);
                              if (event.key === "Escape") setRenamingId("");
                            }}
                          />
                          <button type="button" aria-label="Save chat name" onClick={() => void renameConversation(conv.id)}>
                            <Icon name="check" size={11} />
                          </button>
                          <button type="button" aria-label="Cancel rename" onClick={() => setRenamingId("")}>
                            <Icon name="close" size={11} />
                          </button>
                        </div>
                      ) : (
                        <>
                          <button
                            type="button"
                            className="agent-history-item"
                            onClick={() => void selectConversation(conv.id)}
                          >
                            <span className="agent-history-title">{conv.title}</span>
                            <span className="agent-history-meta">
                              {workingHere && <span className="agent-working-dot" title="Working" />}
                              {isUnread && <span className="agent-unread-dot" title="New reply" />}
                              {conv.pendingCount > 0 && <span className="agent-tab-badge">{conv.pendingCount}</span>}
                              {formatDay(conv.updatedAt)}
                            </span>
                          </button>
                          <div className="agent-history-actions">
                            <button
                              type="button"
                              aria-label={`Rename chat ${conv.title}`}
                              title="Rename chat"
                              onClick={() => {
                                setRenamingId(conv.id);
                                setRenameDraft(conv.title);
                              }}
                            >
                              <Icon name="edit" size={11} />
                            </button>
                            <button
                              type="button"
                              aria-label={`Delete chat ${conv.title}`}
                              title="Delete chat"
                              onClick={() => void deleteConversation(conv.id)}
                            >
                              <Icon name="trash" size={11} />
                            </button>
                          </div>
                        </>
                      )}
                    </div>
                  );
                })
              )}
            </div>
            {(conversationTotal > CONVERSATION_PAGE_SIZE || conversationPages > 1) && (
              <div className="agent-history-pager" aria-label="Chat history pages">
                <button
                  type="button"
                  aria-label="Previous chat page"
                  disabled={conversationPage <= 1 || historyLoading}
                  onClick={() => void loadConversationPage(conversationPage - 1)}
                >
                  <Icon name="chevronLeft" size={12} />
                </button>
                <span>
                  {conversationPage} / {conversationPages}
                </span>
                <button
                  type="button"
                  aria-label="Next chat page"
                  disabled={conversationPage >= conversationPages || historyLoading}
                  onClick={() => void loadConversationPage(conversationPage + 1)}
                >
                  <Icon name="chevronRight" size={12} />
                </button>
              </div>
            )}
            <div className="agent-side-foot">
              <button
                type="button"
                className="agent-settings-btn"
                onClick={() => setSettingsOpen(true)}
              >
                <Icon name="gear" size={14} /> Decora AI Settings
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
                  <strong className="agent-main-title">Decora AI Settings</strong>
                  <div className="ws-grow" />
                  <div
                    className="segmented agent-settings-tabs"
                    role="tablist"
                    aria-label="Decora AI settings sections"
                  >
                    {(
                      [
                        ["permissions", "Permissions"],
                        ["rules", "Rules"],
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
                        onClick={() => {
                          setSettingsTab(id);
                          if (id === "audit") setAuditPage(1);
                        }}
                      >
                        {label}
                      </button>
                    ))}
                  </div>
                </header>
                <div className="agent-settings-content">
                  {usage.exhausted && (
                    <div className="form-error">
                      Monthly Decora Chat cap reached. Raise it in Permissions or wait for next
                      month.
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
                              {usage.monthTokens.toLocaleString()} tokens · $
                              {usage.monthCostUsd.toFixed(2)}
                            </strong>
                          </div>
                        </div>
                      </section>

                      {allWarning && (
                        <div className="agent-preset-warning" role="alert">
                          <span className="agent-preset-warning-icon">
                            <Icon name="warning" size={15} />
                          </span>
                          <div>
                            <strong>All permissions enabled together</strong>
                            <span>
                              All grants <strong>Terminal + Files + Databases</strong> permissions at
                              the same time. Decora Chat can run shell commands, read/edit files and
                              query opted-in databases (with approvals). Enable this only for a server
                              and chat you fully trust.
                            </span>
                          </div>
                        </div>
                      )}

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
                            Decora Chat can only use checked databases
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
                                  aria-label={`Allow Decora Chat database ${db.name}`}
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

                      <section className="svc-card agent-blocklist-card">
                        <div className="svc-card-head">
                          <Icon name="lock" size={14} />
                          <span className="svc-card-title">Sensitive tables &amp; columns blocklist</span>
                          <div className="ws-grow" />
                          <span className="text-faint text-small">Never read by Decora Chat</span>
                        </div>
                        <div className="agent-blocklist-body">
                          <label className="field">
                            <span>Blocked tables / columns</span>
                            <textarea
                              rows={3}
                              value={sensitiveDraft}
                              placeholder={"users.password\nsessions.token\naudit_logs"}
                              aria-label="Sensitive table and column blocklist"
                              onChange={(event) => setSensitiveDraft(event.target.value)}
                            />
                          </label>
                          <p className="agent-blocklist-help">
                            One per line: <code>table</code>, <code>table.column</code> or{" "}
                            <code>schema.table.column</code>. Queries touching these are refused,
                            database_tables hides blocked tables, and common password/token/secret/
                            hash/phone/email columns are always masked in provider results.
                          </p>
                        </div>
                      </section>
                    </div>
                  )}

                  {settingsTab === "rules" && (
                    <div className="agent-rules-pane">
                      <section className="svc-card">
                        <div className="svc-card-head">
                          <Icon name="list" size={14} />
                          <span className="svc-card-title">Rules</span>
                          <div className="ws-grow" />
                          <span className="text-faint text-small">
                            Included in every Decora Chat conversation on this server
                          </span>
                        </div>
                        <div className="agent-rule-form">
                          <label className="field agent-rule-kind">
                            <span>Rule type</span>
                            <select
                              aria-label="Rule type"
                              value={ruleKind}
                              onChange={(event) =>
                                setRuleKind(event.target.value === "avoid" ? "avoid" : "want")
                              }
                            >
                              <option value="want">Want</option>
                              <option value="avoid">Do not want</option>
                            </select>
                          </label>
                          <label className="field agent-rule-body">
                            <span>{ruleEditingId ? "Edit rule" : "New rule"}</span>
                            <textarea
                              aria-label="Rule text"
                              rows={2}
                              value={ruleBody}
                              placeholder="Tell Decora Chat what you want or do not want on this server…"
                              onChange={(event) => setRuleBody(event.target.value)}
                            />
                          </label>
                          <div className="agent-rule-form-actions">
                            <button
                              type="button"
                              className="btn primary small"
                              onClick={() => void saveRule()}
                              disabled={savingRule}
                            >
                              {savingRule ? (
                                <Spinner size={12} />
                              ) : (
                                <Icon name={ruleEditingId ? "save" : "plus"} size={12} />
                              )}
                              {ruleEditingId ? "Save rule" : "Add rule"}
                            </button>
                            {ruleEditingId && (
                              <button
                                type="button"
                                className="btn secondary small"
                                onClick={() => {
                                  setRuleEditingId("");
                                  setRuleBody("");
                                  setRuleKind("want");
                                }}
                              >
                                Cancel
                              </button>
                            )}
                          </div>
                        </div>
                      </section>

                      <section className="svc-card">
                        <div className="svc-card-head">
                          <Icon name="shield" size={14} />
                          <span className="svc-card-title">Saved rules</span>
                          <div className="ws-grow" />
                          <span className="text-faint text-small">
                            {rules.length} rule{rules.length === 1 ? "" : "s"}
                          </span>
                        </div>
                        {rules.length === 0 ? (
                          <div className="svc-empty">
                            No rules yet. Add what you want or do not want Decora Chat to do.
                          </div>
                        ) : (
                          <div className="agent-rule-list">
                            {rules.map((rule) => (
                              <div
                                className={`agent-rule-row ${ruleEditingId === rule.id ? "editing" : ""}`}
                                key={rule.id}
                              >
                                <span
                                  className={`agent-rule-kind-chip ${rule.kind === "avoid" ? "avoid" : "want"}`}
                                >
                                  {rule.kind === "avoid" ? "Do not want" : "Want"}
                                </span>
                                <span className="agent-rule-text">{rule.body}</span>
                                <div className="agent-rule-actions">
                                  <button
                                    type="button"
                                    className="agent-icon-btn"
                                    aria-label={`Edit rule ${rule.body}`}
                                    title="Edit rule"
                                    onClick={() => editRule(rule)}
                                  >
                                    <Icon name="edit" size={12} />
                                  </button>
                                  <button
                                    type="button"
                                    className="agent-icon-btn danger"
                                    aria-label={`Delete rule ${rule.body}`}
                                    title="Delete rule"
                                    disabled={deletingRule === rule.id}
                                    onClick={() => void deleteRule(rule)}
                                  >
                                    {deletingRule === rule.id ? (
                                      <Spinner size={11} />
                                    ) : (
                                      <Icon name="trash" size={12} />
                                    )}
                                  </button>
                                </div>
                              </div>
                            ))}
                          </div>
                        )}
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
                          onClick={() => void loadAuditPage(auditPage)}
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
                      <div className="agent-audit-pagination" aria-label="Audit pages">
                        <span className="agent-audit-page-info">
                          Page {auditPage} of {auditPages} · {auditTotal} event
                          {auditTotal === 1 ? "" : "s"}
                        </span>
                        <div className="ws-grow" />
                        <button
                          type="button"
                          className="btn secondary small"
                          aria-label="Previous audit page"
                          disabled={auditPage <= 1 || auditLoading}
                          onClick={() => setAuditPage((page) => Math.max(1, page - 1))}
                        >
                          <Icon name="chevronLeft" size={12} /> Previous
                        </button>
                        <button
                          type="button"
                          className="btn secondary small"
                          aria-label="Next audit page"
                          disabled={auditPage >= auditPages || auditLoading}
                          onClick={() =>
                            setAuditPage((page) => Math.min(auditPages, page + 1))
                          }
                        >
                          Next <Icon name="chevronRight" size={12} />
                        </button>
                      </div>
                      {auditLoading && auditEvents.length === 0 ? (
                        <div className="ws-loading">
                          <Spinner size={16} /> Loading audit history…
                        </div>
                      ) : auditEvents.length === 0 ? (
                        <div className="svc-card svc-empty">No Decora Chat activity yet.</div>
                      ) : (
                        <div className="agent-audit-list">
                          {auditEvents.map((event) => (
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
                                {(event.rows || event.durationMs) ? ` · ${event.rows ?? 0} row(s) · ${event.durationMs ?? 0}ms` : ""}
                              </div>
                              {event.statement && (
                                <div className="agent-audit-statement mono">{event.statement}</div>
                              )}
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
                                      <pre>{prettyJSON(event.beforeData)}</pre>
                                    </div>
                                  )}
                                  {event.afterData && (
                                    <div>
                                      <span className="agent-audit-label">After</span>
                                      <pre>{prettyJSON(event.afterData)}</pre>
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
                      <strong className="agent-main-title">Decora Chat</strong>
                      <span className="agent-main-sub">
                        {providerLabel}
                        {modelSelection ? ` · ${modelTriggerLabel}` : ""} · {effort} effort
                      </span>
                    </div>
                  </div>
                </header>

                {usage.exhausted && (
                  <div className="form-error">
                    Monthly Decora Chat cap reached. Raise it in Permissions or wait for next month.
                  </div>
                )}
                {!providerConfigured && (
                  <div className="agent-banner">
                    <span>
                      <strong>{provider?.label || "Provider"} is not connected.</strong> Add an API
                      key in Decora AI Settings → Providers.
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
                {error && (
                  <div className="agent-error-banner" role="alert">
                    <span>{error}</span>
                    <div className="ws-grow" />
                    {lastFailed && (
                      <button
                        type="button"
                        className="btn secondary small"
                        onClick={() => {
                          const failed = lastFailed;
                          setError("");
                          setLastFailed(null);
                          void sendMessage(failed.text, failed.attachments);
                        }}
                      >
                        <Icon name="refresh" size={12} /> Retry
                      </button>
                    )}
                  </div>
                )}

                <div
                  className="agent-conversation"
                  aria-live="polite"
                  ref={conversationRef}
                  onClick={copyCodeFromEvent}
                  onScroll={(event) => {
                    const el = event.currentTarget;
                    const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 48;
                    autoScrollRef.current = atBottom;
                    setShowJumpBottom(!atBottom);
                  }}
                >
                  {(!active || active.messages.length === 0) && !optimisticUser && !sending && !liveText ? (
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
                      {(active?.messages ?? []).map((msg) => {
                        const isStreaming = stream?.messageId === msg.id;
                        const content = isStreaming ? stream.shown : msg.content;
                        return msg.role === "user" ? (
                          <div key={msg.id} className="agent-msg-row user">
                            <div className="agent-user-bubble">
                              <div className="agent-user-text">{msg.content}</div>
                              <div className="agent-user-foot">
                                <span className="agent-msg-time">{formatTime(msg.createdAt)}</span>
                                <button
                                  type="button"
                                  className="agent-edit-msg-btn"
                                  title="Edit and resend"
                                  aria-label="Edit and resend message"
                                  onClick={() => {
                                    setDraft(msg.content);
                                    setEditingMessageId(msg.id);
                                    setOptimisticUser(null);
                                    composerRef.current?.focus();
                                  }}
                                >
                                  <Icon name="edit" size={11} /> Edit
                                </button>
                              </div>
                            </div>
                          </div>
                        ) : (
                          <div key={msg.id} className="agent-msg-row assistant">
                            <span className="agent-assistant-avatar">
                              <Icon name="agent" size={13} />
                            </span>
                            <div className="agent-assistant-main">
                              <div
                                className={`agent-markdown ${isStreaming ? "is-streaming" : ""}`}
                                aria-busy={isStreaming || undefined}
                                dangerouslySetInnerHTML={{
                                  __html: renderMarkdown(content, { agent: true }),
                                }}
                              />
                              {isStreaming && (
                                <span className="agent-stream-caret" aria-hidden="true" />
                              )}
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
                        );
                      })}

                      {optimisticUser && (
                        <div className="agent-msg-row user agent-optimistic-row">
                          <div className="agent-user-bubble">
                            <div className="agent-user-text">{optimisticUser.text}</div>
                            {optimisticUser.attachments.length > 0 && (
                              <div className="agent-user-attachments">
                                {optimisticUser.attachments.map((name) => (
                                  <span key={name}>{name}</span>
                                ))}
                              </div>
                            )}
                            <div className="agent-user-foot">
                              <span className="agent-msg-time">Sending…</span>
                            </div>
                          </div>
                        </div>
                      )}

                      {liveText && (
                        <div className="agent-msg-row assistant agent-live-message">
                          <span className="agent-assistant-avatar">
                            <Icon name="agent" size={13} />
                          </span>
                          <div className="agent-assistant-main">
                            <div
                              className="agent-markdown is-streaming"
                              dangerouslySetInnerHTML={{
                                __html: renderMarkdown(liveText, { agent: true }),
                              }}
                            />
                            <span className="agent-stream-caret" aria-hidden="true" />
                          </div>
                        </div>
                      )}

                      {sending && (
                        <div className="agent-live-block">
                          <div className="agent-live-status" role="status" aria-live="polite">
                            <span className="agent-live-dot" />
                            <strong>{liveStage.message || "Thinking…"}</strong>
                            <span className="agent-live-elapsed">{formatElapsed(elapsedMs)}</span>
                          </div>
                          {toolTags.length > 0 && (
                            <div className="agent-live-tools" aria-label="Tool steps">
                              {toolTags.map((tag) => (
                                <button
                                  key={tag.name}
                                  type="button"
                                  className={`agent-tool-tag ${tag.status}`}
                                  title={tag.message || tag.name}
                                  aria-label={`Tool step ${tag.name} ${tag.status}`}
                                  onClick={() => setSelectedTool(tag)}
                                >
                                  <span className="agent-tool-dot" />
                                  {tag.name}
                                  <span className="agent-tool-status">{tag.status}</span>
                                </button>
                              ))}
                            </div>
                          )}
                          {selectedTool && (
                            <div className="agent-tool-detail">
                              <strong>{selectedTool.name}</strong>
                              <span>{selectedTool.message || selectedTool.status}</span>
                            </div>
                          )}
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
                        <div className="agent-recent-row" aria-label="Recent actions">
                          <span className="agent-recent-label">Recent</span>
                          <div className="agent-recent-chips">
                            {recent.map((action) => (
                              <button
                                key={action.id}
                                type="button"
                                className={`agent-action-chip ${statusTone(action.status)}`}
                                title={action.title}
                                aria-label={`View action details: ${action.title}`}
                                onClick={() => setActionDetailId(action.id)}
                              >
                                <span className="agent-chip-dot" />
                                <span className="agent-chip-title">{action.title}</span>
                              </button>
                            ))}
                          </div>
                        </div>
                      )}
                      <div ref={conversationEndRef} />
                    </div>
                  )}
                </div>

                {showJumpBottom && (
                  <button
                    type="button"
                    className="agent-jump-bottom"
                    aria-label="Jump to latest"
                    title="Jump to latest"
                    onClick={() => scrollToBottom(true)}
                  >
                    <Icon name="arrowDown" size={13} /> Jump to latest
                  </button>
                )}

                <div className="agent-composer-shell">
                  {slashFiltered.length > 0 && (
                    <div className="agent-slash-menu" role="menu" aria-label="Slash commands">
                      {slashFiltered.map((command, index) => (
                        <button
                          key={command.id}
                          type="button"
                          role="menuitem"
                          className={index === Math.min(slashIndex, slashFiltered.length - 1) ? "active" : ""}
                          onMouseEnter={() => setSlashIndex(index)}
                          onClick={() => executeSlash(command.id)}
                        >
                          <strong>{command.label}</strong>
                          <span>{command.description}</span>
                        </button>
                      ))}
                    </div>
                  )}
                  {editingMessageId && (
                    <div className="agent-editing-row">
                      <Icon name="edit" size={11} />
                      <span>Editing message — send to update this chat</span>
                      <button
                        type="button"
                        aria-label="Cancel edit"
                        onClick={() => {
                          setEditingMessageId("");
                          setDraft("");
                        }}
                      >
                        <Icon name="close" size={10} />
                      </button>
                    </div>
                  )}
                  {queued && (
                    <div className="agent-queued-row">
                      <span>
                        Queued: <strong>{queued.text || queued.attachments[0]?.name}</strong>
                      </span>
                      <button
                        type="button"
                        aria-label="Remove queued message"
                        onClick={() => {
                          queuedRef.current = null;
                          setQueued(null);
                        }}
                      >
                        <Icon name="close" size={10} />
                      </button>
                    </div>
                  )}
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
                        ? "Message Decora Chat..."
                        : "Connect an AI provider in Decora AI Settings to start..."
                    }
                    aria-label="Message Decora Chat"
                    onChange={(event) => setDraft(event.target.value)}
                    onKeyDown={(event) => {
                      if (slashFiltered.length > 0) {
                        if (event.key === "ArrowDown") {
                          event.preventDefault();
                          setSlashIndex((index) => (index + 1) % slashFiltered.length);
                          return;
                        }
                        if (event.key === "ArrowUp") {
                          event.preventDefault();
                          setSlashIndex((index) => (index - 1 + slashFiltered.length) % slashFiltered.length);
                          return;
                        }
                        if (event.key === "Escape") {
                          event.preventDefault();
                          setDraft("");
                          return;
                        }
                      }
                      if (
                        event.key === "Enter" &&
                        !event.shiftKey &&
                        !event.nativeEvent.isComposing
                      ) {
                        event.preventDefault();
                        handleComposerSubmit();
                      }
                    }}
                  />
                  <div className="agent-composer-bar">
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
                      title={
                        modelSupportsImages
                          ? "Attach file or image"
                          : "Attach text file (images need a vision-capable model)"
                      }
                      aria-label="Attach file or image"
                      onClick={() => fileInputRef.current?.click()}
                    >
                      <Icon name="plus" size={17} />
                    </button>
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
                                      <span
                                        className="agent-model-vision"
                                        title="Supports images and files"
                                      >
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
                                  onBlur={() =>
                                    void saveSelection(providerId, modelSelection, effort)
                                  }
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
                                void changeEffort(
                                  EFFORTS[Number(event.target.value)]?.value || "medium",
                                )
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
                        <span className="agent-model-trigger-effort">
                          {EFFORTS[effortIndex]?.label}
                        </span>
                        <Icon
                          name="chevronDown"
                          size={12}
                          className={modelPopoverOpen ? "flip" : ""}
                        />
                      </button>
                    </div>

                    {sending ? (
                      <button
                        type="button"
                        className="agent-send-btn agent-stop-btn"
                        aria-label="Stop response"
                        title="Stop (Esc)"
                        onClick={() => void stopRun()}
                      >
                        <Icon name="stop" size={14} />
                      </button>
                    ) : (
                      <button
                        type="button"
                        className="agent-send-btn"
                        aria-label="Send message"
                        title="Send (Enter)"
                        disabled={
                          (!draft.trim() && attachments.length === 0) ||
                          !providerConfigured ||
                          !modelSelection
                        }
                        onClick={() => void sendMessage()}
                      >
                        <Icon name="arrowUp" size={16} />
                      </button>
                    )}
                  </div>
                </div>
              </div>
            )}
          </section>
        </div>
      </div>

      {actionDetail && (
        <Modal
          title="Action details"
          onClose={() => setActionDetailId(null)}
          wide
          className="agent-action-modal"
          footer={
            <button
              type="button"
              className="btn secondary"
              onClick={() => setActionDetailId(null)}
            >
              Close
            </button>
          }
        >
          <ActionCard
            action={actionDetail}
            moduleLabel={moduleLabel(actionDetail.module)}
            confirmText=""
            onConfirmText={() => undefined}
            busy={actionBusy === actionDetail.id}
            onRollback={() => void rollbackAction(actionDetail)}
          />
        </Modal>
      )}
    </>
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
  const resultMarkdown = useMemo(
    () =>
      actionResultMarkdown({
        title: action.title,
        module: action.module,
        moduleLabel: props.moduleLabel,
        status: action.status,
        result: action.result,
        error: action.error,
        healthStatus: action.healthStatus,
      }),
    [action, props.moduleLabel],
  );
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
      {action.preview && (
        <div
          className="agent-markdown agent-action-preview-md"
          dangerouslySetInnerHTML={{ __html: renderMarkdown(action.preview, { agent: true }) }}
        />
      )}
      {pending && !action.rollbackSupported && (
        <div className="agent-no-rollback-warning" role="note">
          <Icon name="warning" size={13} />
          <span>No rollback snapshot is available for this action — review carefully before approving.</span>
        </div>
      )}
      {!pending && (
        <div className="agent-action-result">
          <div
            className="agent-markdown agent-action-result-md"
            dangerouslySetInnerHTML={{
              __html: renderMarkdown(resultMarkdown, { agent: true }),
            }}
          />
          {action.healthStatus && (
            <div className="agent-action-health">
              <span className="status-dot" /> Health check: {action.healthStatus}
            </div>
          )}
        </div>
      )}
      {(action.arguments || action.preview || action.diff) && (
        <details className="agent-action-details">
          <summary>Exact action</summary>
          <div className="agent-action-exact">
            <span className="agent-audit-label">Arguments</span>
            <pre>{prettyJSON(action.arguments) || "{}"}</pre>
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

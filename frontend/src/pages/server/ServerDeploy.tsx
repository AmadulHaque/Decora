import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { BrowserOpenURL, EventsOn } from "../../../wailsjs/runtime/runtime";
import { api, errorMessage } from "../../lib/api";
import { useCachedQuery } from "../../lib/cache";
import { toast } from "../../lib/toast";
import type {
  DeployPreflight,
  DeployAccess,
  DeployHome,
  DeployJob,
  DeployKeyResult,
  DeployProject,
  DeployPythonStatus,
  DeployRecord,
  DeployRepoScan,
  DeployServiceSpec,
  DeployServiceStatus,
  DeployStack,
  DeployStep,
  DeployTemplateInput,
  DeployTemplateResult,
  DeployZipScan,
  DockerDeployStatus,
  GitHubTestResult,
  ServerRecord,
} from "../../lib/types";
import { Icon, Modal, Spinner } from "../../components/ui";
import ConfirmDialog from "../../components/ConfirmDialog";
import { BrandIcon } from "./deploy/brandIcons";
import {
  ALL_SERVICE_IDS,
  BRANCH_PATTERN,
  REPO_PATTERN,
  STAGES,
  TEMPLATE_CHOICES,
  deployServiceConfig,
  defaultEngine,
  defaultServiceName,
  emptyFlow,
  flowFromProject,
  folderError,
  formatBytes,
  formatDateTime,
  formatDuration,
  formatWhen,
  healthUrlError,
  normalizeRepo,
  projectFromFlow,
  serviceIconId,
  serviceLabel,
  serviceReadyForNext,
  serviceStatusLabel,
  serviceStatusTone,
  slugify,
  statusLabel,
  statusTone,
  suggestedServices,
  type FlowValues,
  type ServiceDraft,
  type StageId,
} from "./deploy/deployMeta";

const FALLBACK_STACKS: DeployStack[] = [
  { id: "laravel", label: "Laravel", description: "PHP framework with Artisan, queues and migrations.", icon: "layers" },
  { id: "nextjs", label: "Next.js", description: "React framework with server rendering or static export.", icon: "globe" },
  { id: "wordpress", label: "WordPress", description: "PHP content sites, themes and plugins.", icon: "edit" },
  { id: "go", label: "Go", description: "Compiled Go binary or web service.", icon: "terminal" },
  { id: "rust", label: "Rust", description: "Compiled Cargo binary or web service.", icon: "gear" },
  { id: "rails", label: "Ruby on Rails", description: "Ruby web app with migrations and assets.", icon: "notes" },
  { id: "spring", label: "Spring Boot", description: "Java or Kotlin service built with Maven or Gradle.", icon: "bolt" },
  { id: "dotnet", label: ".NET", description: "ASP.NET Core app published with dotnet.", icon: "code" },
  { id: "node", label: "Node.js", description: "JavaScript or TypeScript server and npm scripts.", icon: "package" },
  { id: "python", label: "Python", description: "Django, Flask, FastAPI or other WSGI apps.", icon: "activity" },
  { id: "php", label: "PHP", description: "Plain PHP apps and Composer projects.", icon: "code" },
  { id: "static", label: "Static site", description: "Prebuilt HTML, CSS and browser assets.", icon: "file" },
  { id: "docker", label: "Docker", description: "Build and run docker-compose.yml or a Dockerfile on the server.", icon: "docker" },
];

const FALLBACK_SERVICES: DeployServiceSpec[] = [
  { id: "database", label: "Database", description: "Give the app its own database and user.", engines: [{ id: "mysql", label: "MySQL" }, { id: "postgresql", label: "PostgreSQL" }, { id: "mongodb", label: "MongoDB" }, { id: "sqlite", label: "SQLite" }] },
  { id: "redis", label: "Redis", description: "Cache, sessions and queues on this server.", engines: [] },
  { id: "storage", label: "Storage", description: "Shared storage folder that survives every release.", engines: [{ id: "shared", label: "Shared folder" }, { id: "s3", label: "S3-compatible" }] },
  { id: "nginx", label: "Web server", description: "Nginx site and reverse proxy for the app.", engines: [{ id: "nginx", label: "Nginx" }, { id: "apache", label: "Apache" }, { id: "caddy", label: "Caddy" }] },
  { id: "queue", label: "Queue worker", description: "Background jobs for the app.", engines: [] },
  { id: "scheduler", label: "Scheduler", description: "Scheduled tasks every minute.", engines: [] },
];

type View = "home" | "flow" | "project" | "history" | "settings" | "deploying";

function openExternal(url: string) {
  try {
    BrowserOpenURL(url);
  } catch {
    window.open(url, "_blank", "noopener,noreferrer");
  }
}

function pythonFrameworkLabel(value: string): string {
  switch (value) {
    case "fastapi":
      return "FastAPI";
    case "flask":
      return "Flask";
    case "django":
      return "Django";
    default:
      return "Python";
  }
}

function pythonEngineLabel(value: string): string {
  return value === "gunicorn" ? "Gunicorn" : "Uvicorn";
}

function downloadText(filename: string, content: string) {
  const blob = new Blob([content], { type: "text/plain;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  document.body.removeChild(anchor);
  URL.revokeObjectURL(url);
}

function CodeEditor(props: {
  value: string;
  onChange: (value: string) => void;
  ariaLabel: string;
  placeholder?: string;
}) {
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);
  const gutterRef = useRef<HTMLDivElement | null>(null);
  const lines = Math.max(1, props.value.split("\n").length);
  function syncScroll() {
    if (gutterRef.current && textareaRef.current) {
      gutterRef.current.scrollTop = textareaRef.current.scrollTop;
    }
  }
  return (
    <div className="dep-code-editor">
      <div className="dep-code-gutter" ref={gutterRef} aria-hidden="true">
        {Array.from({ length: lines }, (_, index) => (
          <span key={index}>{index + 1}</span>
        ))}
      </div>
      <textarea
        ref={textareaRef}
        className="dep-code-textarea"
        value={props.value}
        onChange={(event) => props.onChange(event.target.value)}
        onScroll={syncScroll}
        placeholder={props.placeholder}
        aria-label={props.ariaLabel}
        spellCheck={false}
      />
    </div>
  );
}

function applyStatuses(list: ServiceDraft[], statuses: DeployServiceStatus[]): ServiceDraft[] {
  return list.map((service) => {
    const status = statuses.find((item) => item.id === service.id);
    if (!status) return service;
    return {
      ...service,
      status: status.status,
      statusMessage: status.message,
      installed: status.installed,
      existing: status.existing,
      active: status.active,
    };
  });
}

export default function ServerDeploy(props: { server: ServerRecord; reloadKey?: number }) {
  const serverId = props.server.id;
  const homeQuery = useCachedQuery<DeployHome>(
    `server:${serverId}:deploy-home`,
    () => api.deployHome(serverId),
    props.reloadKey ?? 0,
  );
  const home = homeQuery.data ?? null;
  const stacks = home?.stacks?.length ? home.stacks : FALLBACK_STACKS;
  const serviceSpecs = home?.services?.length ? home.services : FALLBACK_SERVICES;
  const github = home?.github ?? { connected: false, login: "" };

  const [view, setView] = useState<View>("home");
  const [flow, setFlow] = useState<FlowValues>(() => emptyFlow(serverId));
  const [stepIndex, setStepIndex] = useState(0);
  const [maxStep, setMaxStep] = useState(0);
  const [skippedStages, setSkippedStages] = useState<Set<StageId>>(new Set());
  const [servicesTouched, setServicesTouched] = useState(false);
  const [statuses, setStatuses] = useState<Record<string, DeployServiceStatus>>({});
  const [expandedServiceId, setExpandedServiceId] = useState("");
  const [busy, setBusy] = useState("");
  const [preflight, setPreflight] = useState<DeployPreflight | null>(null);
  const [projectAccess, setProjectAccess] = useState<DeployAccess | null>(null);
  const [dockerStatus, setDockerStatus] = useState<DockerDeployStatus | null>(null);
  const [dockerBusy, setDockerBusy] = useState("");
  const [dockerLogs, setDockerLogs] = useState("");
  const [dockerLogsOpen, setDockerLogsOpen] = useState(false);
  const [dockerRemoveConfirm, setDockerRemoveConfirm] = useState<DeployProject | null>(null);
  const [pythonStatus, setPythonStatus] = useState<DeployPythonStatus | null>(null);
  const [pythonBusy, setPythonBusy] = useState("");
  const [pythonLogs, setPythonLogs] = useState("");
  const [pythonLogsOpen, setPythonLogsOpen] = useState(false);
  const [accessMode, setAccessMode] = useState<"auto" | "port" | "domain">("auto");
  const [accessPort, setAccessPort] = useState("");
  const [accessDomain, setAccessDomain] = useState("");
  const [accessBusy, setAccessBusy] = useState(false);
  const [preflightBusy, setPreflightBusy] = useState(false);
  const [activeJob, setActiveJob] = useState<DeployJob | null>(null);
  const [currentJob, setCurrentJob] = useState<DeployJob | null>(null);
  const currentJobIdRef = useRef("");
  const [projectsLoadingId, setProjectsLoadingId] = useState("");
  const [currentProject, setCurrentProject] = useState<DeployProject | null>(null);
  const [history, setHistory] = useState<DeployRecord[]>([]);
  const [expandedHistoryId, setExpandedHistoryId] = useState("");
  const [historyLog, setHistoryLog] = useState<DeployRecord | null>(null);
  const [rollbackTarget, setRollbackTarget] = useState<{ record: DeployRecord; project?: DeployProject | null } | null>(null);
  const [settingsFlow, setSettingsFlow] = useState<FlowValues | null>(null);
  const [settingsStatuses, setSettingsStatuses] = useState<Record<string, DeployServiceStatus>>({});
  const [deleteConfirm, setDeleteConfirm] = useState<DeployProject | null>(null);
  const [deleteServerFiles, setDeleteServerFiles] = useState(false);
  const [repoBusy, setRepoBusy] = useState(false);
  const [repoError, setRepoError] = useState("");
  const [keyFeedback, setKeyFeedback] = useState<{ tone: "ok" | "error" | "info"; text: string } | null>(null);
  const [deployKey, setDeployKey] = useState<DeployKeyResult | null>(null);
  const [githubToken, setGithubToken] = useState("");
  const [templatePeek, setTemplatePeek] = useState<DeployTemplateResult | null>(null);
  const [settingsTemplatePeek, setSettingsTemplatePeek] = useState<DeployTemplateResult | null>(null);
  const [scriptSuggestion, setScriptSuggestion] = useState<{ before: string; after: string } | null>(null);
  const [showLog, setShowLog] = useState(false);
  const [tick, setTick] = useState(0);
  const logRef = useRef<HTMLPreElement | null>(null);

  const selectedStack = stacks.find((item) => item.id === flow.stack) ?? null;
  const basePath = `${flow.targetPath.trim().replace(/\/+$/, "")}/${flow.rootFolder.trim() || "app"}`;
  const repoNormalized = normalizeRepo(flow.repository);

  const sourceValid = useMemo(() => {
    if (!flow.name.trim()) return false;
    if (flow.source === "github") {
      return (
        REPO_PATTERN.test(repoNormalized) &&
        BRANCH_PATTERN.test(flow.branch.trim() || "main") &&
        (!flow.private || Boolean(flow.privateTestOk))
      );
    }
    if (flow.source === "zip") {
      return Boolean(flow.zipPath && flow.zipName);
    }
    return false;
  }, [flow.name, flow.source, repoNormalized, flow.branch, flow.private, flow.privateTestOk, flow.zipPath, flow.zipName]);

  const sourceError = useMemo(() => {
    if (flow.source === "github") {
      if (flow.repository.trim() && !REPO_PATTERN.test(repoNormalized)) {
        return "Enter a repository like owner/repo or a GitHub URL.";
      }
      if (!flow.name.trim()) return "Enter a project name.";
      if (flow.private && !flow.privateTestOk) {
        return "Test the private repository connection before continuing.";
      }
    } else if (flow.source === "zip") {
      if (!flow.zipPath) return "Choose a zip file first.";
      if (!flow.name.trim()) return "Enter a project name.";
    }
    return "";
  }, [flow.source, flow.repository, repoNormalized, flow.name, flow.private, flow.privateTestOk, flow.zipPath]);

  const folderValidation = folderError(flow.targetPath, flow.rootFolder);
  const healthValidation = healthUrlError(flow.healthCheckUrl);
  const timeoutValidation =
    !Number.isFinite(flow.timeoutSecs) || flow.timeoutSecs < 30 || flow.timeoutSecs > 1800
      ? "Timeout must be between 30 and 1800 seconds."
      : "";
  const invalidServices = flow.services.filter((service) => {
    const status = statuses[service.id];
    return !serviceReadyForNext({
      ...service,
      status: status?.status ?? service.status,
      existing: status?.existing ?? service.existing,
      active: status?.active ?? service.active,
    });
  });
  const expandedServiceSpec = serviceSpecs.find((spec) => spec.id === expandedServiceId);
  const expandedServiceDraft = flow.services.find((item) => item.id === expandedServiceId);

  const zipSkipped = flow.source === "zip";
  const skippedForDisplay = useMemo(() => {
    const next = new Set(skippedStages);
    if (zipSkipped) next.add("templates");
    return next;
  }, [skippedStages, zipSkipped]);

  useEffect(() => {
    const job = home?.activeJob ?? null;
    if (job && job.id) {
      setActiveJob(job);
      if (job.status === "running") {
        currentJobIdRef.current = job.id;
      }
    }
  }, [home?.activeJob]);

  useEffect(() => {
    const off = EventsOn("deploy:progress", (payload: unknown) => {
      const job = payload as DeployJob;
      if (!job || !job.id || job.serverId !== serverId) return;
      setActiveJob(job);
      if (currentJobIdRef.current === job.id) {
        setCurrentJob(job);
      }
      if (job.status !== "running") {
        void homeQuery.revalidate();
        if (job.status === "failed" && currentJobIdRef.current !== job.id) {
          toast(`${job.projectName || "Deployment"} failed: ${job.message || "check the deploy log"}`, {
            tone: "error",
          });
        }
      }
    });
    return () => {
      if (typeof off === "function") off();
    };
  }, [serverId, homeQuery]);

  useEffect(() => {
    if (!currentJob || currentJob.status !== "running") return;
    const timer = window.setInterval(() => setTick((value) => value + 1), 1000);
    return () => window.clearInterval(timer);
  }, [currentJob?.status, currentJob?.id]);

  useEffect(() => {
    if (!showLog || !logRef.current) return;
    logRef.current.scrollTop = logRef.current.scrollHeight;
  }, [showLog, currentJob?.log, tick]);

  const suggestionStack = view === "settings" ? settingsFlow?.stack ?? "" : flow.stack;
  useEffect(() => {
    if (!suggestionStack) {
      setScriptSuggestion(null);
      return;
    }
    let active = true;
    api
      .deployScriptSuggestion(suggestionStack)
      .then((suggestion) => {
        if (active) setScriptSuggestion({ before: suggestion.before, after: suggestion.after });
      })
      .catch(() => {
        if (active) setScriptSuggestion(null);
      });
    return () => {
      active = false;
    };
  }, [suggestionStack]);

  useEffect(() => {
    let active = true;
    if (view !== "project" || currentProject?.stack !== "docker") {
      setDockerStatus(null);
      return;
    }
    api
      .deployDockerStatus(serverId, currentProject.id)
      .then((value) => {
        if (active) setDockerStatus(value);
      })
      .catch(() => {
        if (active) setDockerStatus(null);
      });
    return () => {
      active = false;
    };
  }, [view, currentProject?.id, currentProject?.stack, serverId]);

  useEffect(() => {
    let active = true;
    if (view !== "project" || currentProject?.stack !== "python") {
      setPythonStatus(null);
      return;
    }
    api
      .deployPythonStatus(serverId, currentProject.id)
      .then((value) => {
        if (active) setPythonStatus(value);
      })
      .catch(() => {
        if (active) setPythonStatus(null);
      });
    return () => {
      active = false;
    };
  }, [view, currentProject?.id, currentProject?.stack, serverId]);

  const flowPreflightKey = useMemo(
    () =>
      JSON.stringify(
        flow.stack === "python"
          ? {
              stack: flow.stack,
              source: flow.source,
              repository: flow.repository,
              branch: flow.branch,
              zipPath: flow.zipPath,
              targetPath: flow.targetPath,
              rootFolder: flow.rootFolder,
              services: flow.services.map(deployServiceConfig),
            }
          : null,
      ),
    [flow.stack, flow.source, flow.repository, flow.branch, flow.zipPath, flow.targetPath, flow.rootFolder, flow.services],
  );
  useEffect(() => {
    if (view !== "flow" || stepIndex !== 7 || flow.stack !== "python" || !flow.source) return;
    let active = true;
    const timer = window.setTimeout(() => {
      setPreflightBusy(true);
      api
        .deployPreflight(serverId, projectFromFlow(flow))
        .then((pre) => {
          if (active) setPreflight(pre);
        })
        .catch(() => {
          if (active) setPreflight(null);
        })
        .finally(() => {
          if (active) setPreflightBusy(false);
        });
    }, 260);
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [view, stepIndex, flowPreflightKey, serverId]);

  const flowServiceKey = useMemo(
    () => JSON.stringify(flow.services.map(deployServiceConfig)),
    [flow.services],
  );
  useEffect(() => {
    if (view !== "flow" || stepIndex !== 2) return;
    if (!flow.services.length) {
      setStatuses({});
      return;
    }
    const configs = flow.services.map(deployServiceConfig);
    const timer = window.setTimeout(() => {
      api
        .deployServiceStatuses(serverId, configs)
        .then((list) => setStatuses(Object.fromEntries(list.map((item) => [item.id, item]))))
        .catch((error) => toast(errorMessage(error), { tone: "error" }));
    }, 120);
    return () => window.clearTimeout(timer);
  }, [view, stepIndex, flowServiceKey, serverId]);

  const settingsServiceKey = useMemo(
    () => JSON.stringify((settingsFlow?.services ?? []).map(deployServiceConfig)),
    [settingsFlow?.services],
  );
  useEffect(() => {
    if (view !== "settings" || !settingsFlow || !settingsFlow.services.length) {
      if (view !== "settings") setSettingsStatuses({});
      return;
    }
    const configs = settingsFlow.services.map(deployServiceConfig);
    const timer = window.setTimeout(() => {
      api
        .deployServiceStatuses(serverId, configs)
        .then((list) => setSettingsStatuses(Object.fromEntries(list.map((item) => [item.id, item]))))
        .catch(() => undefined);
    }, 120);
    return () => window.clearTimeout(timer);
  }, [view, settingsServiceKey, serverId, settingsFlow]);

  const updateFlow = useCallback((patch: Partial<FlowValues>) => {
    setFlow((prev) => ({ ...prev, ...patch }));
  }, []);

  const updateSettingsFlow = useCallback((patch: Partial<FlowValues>) => {
    setSettingsFlow((prev) => (prev ? { ...prev, ...patch } : prev));
  }, []);

  function openNewFlow() {
    const next = emptyFlow(serverId);
    setFlow(next);
    setStepIndex(0);
    setMaxStep(0);
    setSkippedStages(new Set());
    setServicesTouched(false);
    setStatuses({});
    setExpandedServiceId("");
    setTemplatePeek(null);
    setDeployKey(null);
    setKeyFeedback(null);
    setRepoError("");
    setPreflight(null);
    setView("flow");
  }

  function chooseSource(source: "" | "github" | "zip") {
    updateFlow({ source });
    try {
      localStorage.setItem("decora.deploy.lastSource", source);
    } catch {
      /* ignore */
    }
    setSkippedStages((prev) => {
      const next = new Set(prev);
      if (source === "zip") next.add("templates");
      else next.delete("templates");
      return next;
    });
    if (source !== "github") {
      setRepoError("");
    }
  }

  async function scanRepository() {
    const repo = repoNormalized;
    if (!repo || !REPO_PATTERN.test(repo)) {
      setRepoError("Enter a repository like owner/repo or a GitHub URL.");
      return;
    }
    setRepoBusy(true);
    setRepoError("");
    try {
      const scan: DeployRepoScan = await api.deployRepositoryScan(repo, flow.branch.trim());
      const suggestedName =
        flow.name.trim() || slugify(scan.suggestedFolder || repo.split("/")[1] || "app");
      updateFlow({
        repository: scan.repository,
        branch: scan.defaultBranch || flow.branch || "main",
        private: scan.private,
        repoScan: scan,
        detectedStack: scan.stack,
        detectedSignals: scan.detectedSignals,
        name: suggestedName,
        rootFolder:
          flow.rootFolder.trim() && flow.rootFolder !== slugify(flow.name)
            ? flow.rootFolder
            : scan.suggestedFolder || slugify(suggestedName),
        stack: flow.stack || scan.stack,
        pythonFramework: scan.pythonFramework || "",
        pythonServer: scan.pythonServer || "",
        pythonApp: scan.pythonApp || "",
        pythonStartCommand: scan.pythonStartCommand || "",
        pythonDependency: scan.pythonDependency || "",
        privateTestOk: scan.private ? false : flow.privateTestOk,
      });
      setServicesTouched(false);
      if (scan.stack) {
        setFlow((prev) => ({
          ...prev,
          services: suggestedServices(scan.stack, serviceSpecs, prev.rootFolder || prev.name || scan.suggestedFolder || "app"),
        }));
      }
    } catch (error) {
      setRepoError(errorMessage(error));
    } finally {
      setRepoBusy(false);
    }
  }

  async function chooseZip() {
    setBusy("pick-zip");
    try {
      const scan: DeployZipScan = await api.pickDeployZip();
      if (!scan || !scan.path) return;
      const name =
        flow.name.trim() || scan.name.replace(/\.zip$/i, "") || scan.suggestedFolder || "app";
      updateFlow({
        zipScan: scan,
        zipPath: scan.path,
        zipName: scan.name,
        zipSize: scan.size,
        name,
        rootFolder: scan.suggestedFolder || slugify(name),
        stack: scan.stack || flow.stack,
        detectedStack: scan.stack,
        detectedSignals: scan.detectedSignals,
        pythonFramework: scan.pythonFramework || "",
        pythonServer: scan.pythonServer || "",
        pythonApp: scan.pythonApp || "",
        pythonStartCommand: scan.pythonStartCommand || "",
        pythonDependency: scan.pythonDependency || "",
      });
      setServicesTouched(false);
      if (scan.stack) {
        setFlow((prev) => ({
          ...prev,
          services: suggestedServices(scan.stack, serviceSpecs, scan.suggestedFolder || slugify(name)),
        }));
      }
      toast(`Scanned ${scan.name} (${scan.fileCount} files)`);
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function rescanZip() {
    if (!flow.zipPath) return;
    setBusy("pick-zip");
    try {
      const scan: DeployZipScan = await api.scanDeployZip(flow.zipPath);
      updateFlow({
        zipScan: scan,
        zipName: scan.name,
        zipSize: scan.size,
        detectedStack: scan.stack,
        detectedSignals: scan.detectedSignals,
        stack: scan.stack || flow.stack,
        rootFolder: scan.suggestedFolder || flow.rootFolder,
        pythonFramework: scan.pythonFramework || "",
        pythonServer: scan.pythonServer || "",
        pythonApp: scan.pythonApp || "",
        pythonStartCommand: scan.pythonStartCommand || "",
        pythonDependency: scan.pythonDependency || "",
      });
      toast(scan.stackLabel ? `Detected ${scan.stackLabel}` : "Zip scanned");
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function generateDeployKey(repository: string) {
    const repo = normalizeRepo(repository);
    setBusy("key");
    setKeyFeedback(null);
    try {
      const key = await api.generateDeployKey(
        repo,
        repo ? `${repo.split("/")[1] || "repo"}-decora` : "Decora deploy key",
      );
      setDeployKey(key);
      if (github.connected && repo) {
        try {
          await api.addGitHubDeployKey(repo, key.publicKey, key.title);
          setKeyFeedback({
            tone: "ok",
            text: `Deploy key generated and added to ${repo} via GitHub API (read-only).`,
          });
        } catch (error) {
          setKeyFeedback({
            tone: "error",
            text: `Key generated, but automatic add failed: ${errorMessage(error)} Use the manual steps below.`,
          });
        }
      } else {
        setKeyFeedback({
          tone: "info",
          text: "Deploy key generated. Copy the public key to GitHub using the steps below.",
        });
      }
    } catch (error) {
      setKeyFeedback({ tone: "error", text: errorMessage(error) });
    } finally {
      setBusy("");
    }
  }

  async function saveDeployKey(repository: string) {
    if (!deployKey) return;
    setBusy("key-save");
    try {
      const target = await api.saveDeployKey(deployKey.privateKey, normalizeRepo(repository));
      if (target) toast(`Saved private key to ${target}`);
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function testRepoConnection(repository: string, onResult?: (ok: boolean) => void) {
    const repo = normalizeRepo(repository);
    if (!repo || !REPO_PATTERN.test(repo)) {
      toast("Enter a repository like owner/repo first", { tone: "error" });
      return;
    }
    setBusy("github-test");
    setKeyFeedback(null);
    try {
      const check: GitHubTestResult = await api.testGitHubConnection(repo, deployKey?.publicKey ?? "");
      setKeyFeedback({ tone: check.ok ? "ok" : "error", text: check.message });
      onResult?.(check.ok);
      toast(check.message, { tone: check.ok ? "success" : "error" });
    } catch (error) {
      const message = errorMessage(error);
      setKeyFeedback({ tone: "error", text: message });
      onResult?.(false);
      toast(message, { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function connectGitHub() {
    if (!githubToken.trim()) {
      toast("Enter a GitHub token first", { tone: "error" });
      return;
    }
    setBusy("github-connect");
    try {
      const next = await api.connectGitHub(githubToken.trim());
      setGithubToken("");
      await homeQuery.revalidate();
      toast(`Connected to GitHub as @${next.login}`);
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function disconnectGitHub() {
    setBusy("github-connect");
    try {
      await api.disconnectGitHub();
      await homeQuery.revalidate();
      toast("Disconnected from GitHub");
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  function chooseStack(id: string) {
    setFlow((prev) => {
      const nextServices = servicesTouched
        ? prev.services
        : suggestedServices(id, serviceSpecs, prev.rootFolder || prev.name || "app");
      return { ...prev, stack: id, services: nextServices };
    });
    setStatuses({});
    setExpandedServiceId("");
    setTemplatePeek(null);
  }

  function toggleService(spec: DeployServiceSpec) {
    setServicesTouched(true);
    setFlow((prev) => {
      const existing = prev.services.find((item) => item.id === spec.id);
      if (existing) {
        return { ...prev, services: prev.services.filter((item) => item.id !== spec.id) };
      }
      const name = defaultServiceName(spec.id, prev.rootFolder || prev.name || "app");
      const draft: ServiceDraft = {
        id: spec.id,
        engine: defaultEngine(spec.id),
        mode: "existing",
        name,
        domain: "",
        confirmed: false,
        suggested: false,
      };
      const next = [...prev.services, draft].sort(
        (a, b) => ALL_SERVICE_IDS.indexOf(a.id) - ALL_SERVICE_IDS.indexOf(b.id),
      );
      return { ...prev, services: next };
    });
  }

  function patchService(id: string, patch: Partial<ServiceDraft>) {
    setServicesTouched(true);
    setFlow((prev) => ({
      ...prev,
      services: prev.services.map((service) =>
        service.id === id ? { ...service, ...patch } : service,
      ),
    }));
    setStatuses((prev) => {
      if (!prev[id]) return prev;
      const next = { ...prev };
      delete next[id];
      return next;
    });
  }

  function patchServiceFor(id: string, patch: Partial<ServiceDraft>, target: "flow" | "settings") {
    if (target === "flow") {
      patchService(id, patch);
      return;
    }
    setSettingsFlow((prev) =>
      prev
        ? {
            ...prev,
            services: prev.services.map((service) =>
              service.id === id ? { ...service, ...patch } : service,
            ),
          }
        : prev,
    );
    setSettingsStatuses((prev) => {
      if (!prev[id]) return prev;
      const next = { ...prev };
      delete next[id];
      return next;
    });
  }

  async function testService(id: string, target: "flow" | "settings") {
    const source = target === "flow" ? flow : settingsFlow;
    if (!source) return;
    const service = source.services.find((item) => item.id === id);
    if (!service) return;
    setBusy(`test-${id}`);
    try {
      const status = await api.testDeployService(serverId, deployServiceConfig(service));
      if (target === "flow") {
        setStatuses((prev) => ({ ...prev, [id]: status }));
        setFlow((prev) => ({
          ...prev,
          services: applyStatuses(prev.services, [status]),
        }));
      } else {
        setSettingsStatuses((prev) => ({ ...prev, [id]: status }));
        setSettingsFlow((prev) =>
          prev ? { ...prev, services: applyStatuses(prev.services, [status]) } : prev,
        );
      }
      toast(status.message || serviceStatusLabel({ ...service, status: status.status }), {
        tone: status.status === "ready" ? "success" : "info",
      });
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  function skipServicesStage() {
    setServicesTouched(true);
    setFlow((prev) => {
      const base = prev.services.length
        ? prev.services
        : suggestedServices(prev.stack, serviceSpecs, prev.rootFolder || prev.name || "app");
      return {
        ...prev,
        services: base.map((service) => ({
          ...service,
          mode: "skip",
          confirmed: false,
        })),
      };
    });
    setSkippedStages((prev) => new Set(prev).add("services"));
    setStatuses({});
    moveTo(3);
  }

  function skipScriptsStage() {
    setSkippedStages((prev) => new Set(prev).add("scripts"));
    updateFlow({ beforeScript: "", afterScript: "" });
    moveTo(5);
  }

  function applySuggestedScript(which: "before" | "after") {
    if (!scriptSuggestion) return;
    if (which === "before") updateFlow({ beforeScript: scriptSuggestion.before });
    else updateFlow({ afterScript: scriptSuggestion.after });
  }

  function ensureStageDefaultsForFastLane() {
    setFlow((prev) => {
      const services = prev.services.length
        ? prev.services
        : suggestedServices(prev.stack, serviceSpecs, prev.rootFolder || prev.name || "app");
      return {
        ...prev,
        mode: prev.mode || "managed",
        targetPath: prev.targetPath || "/var/www",
        rootFolder: prev.rootFolder || slugify(prev.name || "app"),
        keepReleases: prev.keepReleases || 5,
        environment: prev.environment || "production",
        timeoutSecs: prev.timeoutSecs || 300,
        template: prev.template || "manual",
        services,
      };
    });
  }

  function skipToDeployment() {
    if (!flow.stack) return;
    ensureStageDefaultsForFastLane();
    setMaxStep(7);
    setStepIndex(7);
    setView("flow");
  }

  function reviewPythonDeployment() {
    if (flow.stack !== "python" || !flow.source || !flow.name.trim()) return;
    const rootFolder = flow.rootFolder.trim() || slugify(flow.name);
    const targetPath = flow.targetPath.trim() || "/var/www";
    if (folderError(targetPath, rootFolder)) return;
    setFlow((prev) => ({
      ...prev,
      name: prev.name.trim(),
      rootFolder,
      targetPath,
      mode: "managed",
      services: [],
      beforeScript: "",
      afterScript: "",
      template: "manual",
      keepReleases: prev.keepReleases || 5,
      timeoutSecs: prev.timeoutSecs || 300,
    }));
    setServicesTouched(true);
    setMaxStep(7);
    setStepIndex(7);
    setView("flow");
  }

  function moveTo(nextIndex: number) {
    if (nextIndex < 0) {
      setView("home");
      return;
    }
    if (zipSkipped && nextIndex === 6) nextIndex = 7;
    if (nextIndex > 7) nextIndex = 7;
    setStepIndex(nextIndex);
    setMaxStep((value) => Math.max(value, nextIndex));
  }

  function goNext() {
    const stage = STAGES[stepIndex];
    if (stage.id === "source") {
      if (!sourceValid) return;
      try {
        localStorage.setItem("decora.deploy.lastSource", flow.source || "github");
      } catch {
        /* ignore */
      }
      setFlow((prev) => ({
        ...prev,
        name: prev.name.trim(),
        rootFolder: prev.rootFolder.trim() || slugify(prev.name.trim()),
        stack: prev.stack || prev.detectedStack || "",
        services:
          prev.services.length || !(prev.stack || prev.detectedStack)
            ? prev.services
            : suggestedServices(
                prev.stack || prev.detectedStack || "",
                serviceSpecs,
                prev.rootFolder || prev.name,
              ),
      }));
      moveTo(1);
      return;
    }
    if (stage.id === "stack") {
      if (!flow.stack) return;
      if (!servicesTouched && !flow.services.length) {
        setFlow((prev) => ({
          ...prev,
          services: suggestedServices(
            prev.stack,
            serviceSpecs,
            prev.rootFolder || prev.name || "app",
          ),
        }));
      }
      moveTo(2);
      return;
    }
    if (stage.id === "services") {
      if (invalidServices.length > 0) {
        toast("Finish setting up the selected services, or Skip this stage.", { tone: "error" });
        return;
      }
      moveTo(3);
      return;
    }
    if (stage.id === "folder") {
      if (folderValidation) return;
      moveTo(4);
      return;
    }
    if (stage.id === "scripts") {
      if (timeoutValidation) return;
      moveTo(5);
      return;
    }
    if (stage.id === "checks") {
      if (healthValidation) return;
      moveTo(zipSkipped ? 7 : 6);
      return;
    }
    if (stage.id === "templates") {
      moveTo(7);
      return;
    }
    if (stage.id === "review") {
      void startDeployment();
    }
  }

  function goBack() {
    if (stepIndex === 0) {
      setView("home");
      return;
    }
    let prev = stepIndex - 1;
    if (stepIndex === 7 && zipSkipped) prev = 5;
    setStepIndex(prev);
  }

  function canJumpTo(index: number): boolean {
    if (index === stepIndex) return false;
    if (zipSkipped && index === 6) return false;
    return index <= maxStep;
  }

  function jumpToStage(index: number) {
    if (canJumpTo(index)) {
      setStepIndex(index);
      setView("flow");
    }
  }

  async function startDeployment() {
    if (busy === "start" || busy === "redeploy") return;
    setBusy("start");
    try {
      const project = projectFromFlow(flow);
      setPreflightBusy(true);
      const pre = await api.deployPreflight(serverId, project);
      setPreflight(pre);
      setPreflightBusy(false);
      if ((pre.missing ?? []).length > 0) {
        toast("Fix the missing deploy permissions before continuing.", { tone: "error" });
        return;
      }
      const job = await api.startDeploy(project);
      currentJobIdRef.current = job.id;
      setCurrentJob(job);
      setActiveJob(job);
      setView("deploying");
      setShowLog(false);
      if (job.alreadyRunning) {
        toast(job.message || "A deploy is already running for this project", { tone: "info" });
      }
      await homeQuery.revalidate();
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setPreflightBusy(false);
      setBusy("");
    }
  }

  async function recheckProjectPreflight(projectId: string) {
    setPreflightBusy(true);
    try {
      const project = currentProject?.id === projectId ? currentProject : await api.getDeployProject(projectId);
      const pre = await api.deployPreflight(serverId, project);
      setPreflight(pre);
      if ((pre.missing ?? []).length === 0) toast("Deploy prerequisites are ready.");
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setPreflightBusy(false);
    }
  }

  async function applyProjectPreflightFix(projectId: string) {
    setPreflightBusy(true);
    try {
      const project = currentProject?.id === projectId ? currentProject : await api.getDeployProject(projectId);
      await api.deployApplyPermissionFix(serverId, project);
      const pre = await api.deployPreflight(serverId, project);
      setPreflight(pre);
      if ((pre.missing ?? []).length === 0) {
        toast("Prerequisites fixed. Continuing deployment…");
        setPreflightBusy(false);
        await redeployProject(projectId);
      } else {
        toast("Some prerequisites still need an administrator.", { tone: "error" });
      }
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setPreflightBusy(false);
    }
  }

  async function refreshPythonStatus(projectId: string) {
    try {
      setPythonStatus(await api.deployPythonStatus(serverId, projectId));
    } catch (error) {
      setPythonStatus(null);
      toast(errorMessage(error), { tone: "error" });
    }
  }

  async function pythonAction(projectId: string, action: string) {
    setPythonBusy(action);
    try {
      const result = await api.deployPythonAction(serverId, projectId, action);
      toast(result.message || "Done");
      await refreshPythonStatus(projectId);
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setPythonBusy("");
    }
  }

  async function showPythonLogs(projectId: string) {
    setPythonLogsOpen(true);
    setPythonLogs("Loading service logs…");
    try {
      setPythonLogs(await api.deployPythonLogs(serverId, projectId, 200));
    } catch (error) {
      setPythonLogs(errorMessage(error));
    }
  }

  function renderPreflightPanel(project: DeployProject) {
    if (!preflight || (preflight.missing ?? []).length === 0) return null;
    return (
      <section className="dep-preflight-panel" role="alert">
        <div className="dep-preflight-head">
          <span className="dep-preflight-icon"><Icon name="warning" size={16} /></span>
          <div>
            <strong>Missing prerequisites</strong>
            <span>{preflight.summary || "Decora needs prerequisite fixes before deploying."}</span>
          </div>
        </div>
        <ul className="dep-preflight-missing">
          {(preflight.missing ?? []).map((item) => (
            <li key={item}>{item}</li>
          ))}
        </ul>
        <div className="dep-preflight-actions">
          <button type="button" className="dep-chip-btn" onClick={() => void recheckProjectPreflight(project.id)} disabled={preflightBusy}>
            {preflightBusy ? <Spinner size={11} /> : <Icon name="refresh" size={12} />} Re-check
          </button>
          <button type="button" className="dep-chip-btn" onClick={() => void copyPreflightFix()}>
            <Icon name="copy" size={12} /> Copy fix commands
          </button>
          {preflight.canApply && (
            <button
              type="button"
              className="dep-primary-btn"
              onClick={() => void applyProjectPreflightFix(project.id)}
              disabled={preflightBusy}
            >
              {preflightBusy ? <Spinner size={12} /> : <Icon name="shield" size={13} />} Apply fix &amp; continue
            </button>
          )}
        </div>
        <pre className="dep-preflight-script">{preflight.fixScript}</pre>
        {!preflight.canApply && (
          <p className="dep-quiet">
            This connection has no root or passwordless sudo. Copy these commands, run them as an administrator, then press Re-check.
          </p>
        )}
      </section>
    );
  }

  async function recheckPreflight() {
    setPreflightBusy(true);
    try {
      const pre = await api.deployPreflight(serverId, projectFromFlow(flow));
      setPreflight(pre);
      if ((pre.missing ?? []).length === 0) {
        toast("Deploy permissions are ready.");
      }
      return pre;
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
      return null;
    } finally {
      setPreflightBusy(false);
    }
  }

  async function applyPreflightFix() {
    setPreflightBusy(true);
    try {
      await api.deployApplyPermissionFix(serverId, projectFromFlow(flow));
      const pre = await api.deployPreflight(serverId, projectFromFlow(flow));
      setPreflight(pre);
      if ((pre.missing ?? []).length === 0) {
        toast("Prerequisites fixed. Continuing deployment…");
        setPreflightBusy(false);
        await startDeployment();
      } else {
        toast("Some permissions still need an administrator.", { tone: "error" });
      }
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setPreflightBusy(false);
    }
  }

  async function copyPreflightFix() {
    const text = preflight?.fixScript ?? "";
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      toast("Fix commands copied");
    } catch {
      toast("Could not copy the fix commands", { tone: "error" });
    }
  }

  async function exposeProjectAccess() {
    if (!originProject) return;
    setAccessBusy(true);
    try {
      const result = await api.deployExposeProject(serverId, originProject.id, {
        mode: accessMode,
        port: accessMode === "port" ? Number(accessPort) || 0 : undefined,
        domain: accessMode === "domain" ? accessDomain.trim() : undefined,
      });
      setProjectAccess(result);
      if (result.url) {
        toast(result.message || "Access ready: " + result.url);
      }
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setAccessBusy(false);
    }
  }

  async function refreshDockerStatus(projectId: string) {
    try {
      setDockerStatus(await api.deployDockerStatus(serverId, projectId));
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    }
  }

  async function showDockerLogs(projectId: string) {
    setDockerLogsOpen(true);
    setDockerLogs("Loading container logs…");
    try {
      setDockerLogs(await api.deployDockerLogs(serverId, projectId, 200));
    } catch (error) {
      setDockerLogs(errorMessage(error));
    }
  }

  async function stopDocker(projectId: string) {
    setDockerBusy("stop");
    try {
      await api.deployDockerStop(serverId, projectId);
      toast("Docker containers stopped.");
      await refreshDockerStatus(projectId);
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setDockerBusy("");
    }
  }

  async function removeDocker(projectId: string) {
    setDockerBusy("remove");
    try {
      await api.deployDockerRemove(serverId, projectId);
      toast("Docker containers removed.");
      setDockerRemoveConfirm(null);
      await refreshDockerStatus(projectId);
      await homeQuery.revalidate();
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setDockerBusy("");
    }
  }

  async function redeployProject(projectId: string) {
    setBusy("redeploy");
    try {
      const project = currentProject?.id === projectId ? currentProject : await api.getDeployProject(projectId);
      if (project.stack === "python") {
        setPreflightBusy(true);
        const pre = await api.deployPreflight(serverId, project);
        setPreflight(pre);
        setPreflightBusy(false);
        if ((pre.missing ?? []).length > 0) {
          toast("Fix the missing Python prerequisites before deploying.", { tone: "error" });
          if (view !== "project" || currentProject?.id !== projectId) {
            setCurrentProject(project);
            setView("project");
          }
          return;
        }
      }
      const job = await api.redeployProject(projectId);
      currentJobIdRef.current = job.id;
      setCurrentJob(job);
      setActiveJob(job);
      setView("deploying");
      setShowLog(false);
      if (job.alreadyRunning) {
        toast(job.message || "A deploy is already running for this project", { tone: "info" });
      }
      await homeQuery.revalidate();
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function openProject(projectId: string, targetView: "project" | "history" | "settings" = "project") {
    setProjectsLoadingId(projectId);
    try {
      const project = await api.getDeployProject(projectId);
      setCurrentProject(project);
      setPreflight(null);
      api
        .deployAccessForProject(serverId, projectId)
        .then((access) => setProjectAccess(access && access.url ? access : null))
        .catch(() => setProjectAccess(null));
      if (targetView === "settings") {
        const draft = flowFromProject(project);
        setSettingsFlow(draft);
        setSettingsStatuses({});
        setSettingsTemplatePeek(null);
        setView("settings");
      } else {
        const rows = await api.deployHistory(projectId, 80, 0);
        setHistory(rows);
        setExpandedHistoryId("");
        setView(targetView);
      }
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setProjectsLoadingId("");
    }
  }

  async function loadHistory(projectId: string) {
    try {
      const rows = await api.deployHistory(projectId, 80, 0);
      setHistory(rows);
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    }
  }

  async function confirmRollback() {
    if (!rollbackTarget) return;
    const { record, project } = rollbackTarget;
    setRollbackTarget(null);
    setBusy("rollback");
    try {
      const response = await api.deployRollback(
        serverId,
        record.targetPath || project?.targetPath || "",
        record.rootFolder || project?.rootFolder || "",
        record.release,
      );
      if (response.success) {
        toast(response.message || `Rolled back to ${record.release}`);
        if (currentProject?.id) {
          const refreshed = await api.getDeployProject(currentProject.id);
          setCurrentProject(refreshed);
          await loadHistory(currentProject.id);
        }
      } else {
        toast(response.message || "Rollback failed", { tone: "error" });
      }
      await homeQuery.revalidate();
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function retryDeployment() {
    if (currentJob?.projectId) {
      await redeployProject(currentJob.projectId);
    } else {
      await startDeployment();
    }
  }

  async function goBackToLastVersion() {
    const projectId = currentJob?.projectId || currentProject?.id;
    if (!projectId) {
      toast("No previous version is available.", { tone: "error" });
      return;
    }
    try {
      const rows = await api.deployHistory(projectId, 80, 0);
      const target = rows.find(
        (row) =>
          row.release &&
          row.release !== currentJob?.release &&
          (row.status === "success" || row.status === "rolled_back"),
      );
      if (!target) {
        toast("No previous version is available.", { tone: "error" });
        return;
      }
      setRollbackTarget({ record: target, project: currentProject });
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    }
  }

  async function saveSettings() {
    if (!settingsFlow) return;
    setBusy("save-settings");
    try {
      const saved = await api.saveDeployProject(projectFromFlow(settingsFlow));
      setSettingsFlow(flowFromProject(saved));
      setCurrentProject(saved);
      toast("Project settings saved");
      await homeQuery.revalidate();
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function deleteProject() {
    if (!deleteConfirm) return;
    const target = deleteConfirm;
    setDeleteConfirm(null);
    setBusy("delete-project");
    try {
      await api.deleteDeployProject(target.id, deleteServerFiles);
      setDeleteServerFiles(false);
      toast("Deployment project deleted");
      setView("home");
      await homeQuery.revalidate();
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function loadTemplate(trigger: string, useSettings: boolean) {
    const source = useSettings ? settingsFlow : flow;
    if (!source) return;
    setBusy("template");
    try {
      const input: DeployTemplateInput = {
        stack: source.stack,
        mode: source.mode,
        repository: normalizeRepo(source.repository),
        branch: source.branch.trim() || "main",
        trigger,
        targetPath: source.targetPath.trim(),
        rootFolder: source.rootFolder.trim(),
        beforeScript: source.beforeScript,
        afterScript: source.afterScript,
        healthCheckUrl: source.healthCheckUrl.trim(),
        keepReleases: source.keepReleases,
      };
      const generated = await api.deployTemplate(input);
      if (useSettings) setSettingsTemplatePeek(generated);
      else setTemplatePeek(generated);
    } catch (error) {
      toast(errorMessage(error), { tone: "error" });
    } finally {
      setBusy("");
    }
  }

  async function copyValue(value: string, label: string) {
    try {
      await navigator.clipboard.writeText(value);
      toast(`${label} copied`);
    } catch {
      toast("Could not copy", { tone: "error" });
    }
  }

  function currentElapsed(step: DeployStep): string {
    if (step.status === "done" || step.status === "failed") return formatDuration(step.durationMs);
    if (step.status === "running" && step.startedAt) {
      const started = new Date(step.startedAt).getTime();
      if (!Number.isNaN(started)) {
        return formatDuration(Math.max(0, Date.now() - started));
      }
    }
    return "";
  }

  const originProject = currentProject;

  function renderServiceConfig(service: ServiceDraft, target: "flow" | "settings") {
    const spec = serviceSpecs.find((item) => item.id === service.id);
    const status = target === "flow" ? statuses[service.id] : settingsStatuses[service.id];
    const source = target === "flow" ? flow : settingsFlow;
    if (!source) return null;
    const engines = spec?.engines ?? [];
    const enabledEngines =
      service.id === "nginx"
        ? engines.filter((engine) => engine.id === "nginx")
        : service.id === "storage"
          ? engines.filter((engine) => engine.id === "shared")
          : engines;
    const mode = service.mode || "existing";
    const mergedService: ServiceDraft = {
      ...service,
      status: status?.status ?? service.status,
      existing: status?.existing ?? service.existing,
      active: status?.active ?? service.active,
      statusMessage: status?.message ?? service.statusMessage,
    };
    const createConfirmText = (() => {
      if (service.id === "database") {
        return `Decora will create database “${service.name || "app"}” and user “${service.name || "app"}” in ${service.engine || "MySQL"}, with a password saved in the OS keychain and shared .env.`;
      }
      if (service.id === "storage") {
        return "Decora will create the shared storage folder and link it into every release.";
      }
      if (service.id === "nginx") {
        return `Decora will install or start ${service.engine || "Nginx"} and use it for this deployment.`;
      }
      if (service.id === "queue") {
        return "Decora will create a background queue worker service for this project.";
      }
      if (service.id === "scheduler") {
        return "Decora will add a scheduler cron entry for this project.";
      }
      return "Decora will start or install Redis for this deploy.";
    })();
    return (
      <div className="dep-service-config">
        {enabledEngines.length > 1 && (
          <div className="dep-field">
            <span className="dep-field-label">{service.id === "database" ? "Engine" : "Type"}</span>
            <div className="dep-segmented">
              {enabledEngines.map((engine) => (
                <button
                  key={engine.id}
                  type="button"
                  className={`dep-segment ${service.engine === engine.id ? "active" : ""}`}
                  onClick={() => patchServiceFor(service.id, { engine: engine.id }, target)}
                >
                  {engine.label}
                </button>
              ))}
            </div>
          </div>
        )}
        {service.id === "database" && (
          <label className="dep-field">
            <span className="dep-field-label">Database name</span>
            <input
              className="text-input mono"
              value={service.name ?? ""}
              onChange={(event) => patchServiceFor(service.id, { name: event.target.value }, target)}
              placeholder="app"
              aria-label="Database name"
              spellCheck={false}
            />
          </label>
        )}
        {service.id === "nginx" && (
          <label className="dep-field">
            <span className="dep-field-label">
              Domain <small>optional</small>
            </span>
            <input
              className="text-input mono"
              value={service.domain ?? ""}
              onChange={(event) => patchServiceFor(service.id, { domain: event.target.value }, target)}
              placeholder="app.example.com"
              aria-label="Service domain"
              spellCheck={false}
            />
          </label>
        )}
        <div className="dep-field">
          <span className="dep-field-label">Setup</span>
          <div className="dep-segmented">
            <button
              type="button"
              className={`dep-segment ${mode === "existing" ? "active" : ""}`}
              onClick={() => patchServiceFor(service.id, { mode: "existing", confirmed: false }, target)}
            >
              Use existing
            </button>
            <button
              type="button"
              className={`dep-segment ${mode === "create" ? "active" : ""}`}
              onClick={() => patchServiceFor(service.id, { mode: "create", confirmed: false }, target)}
            >
              Create new
            </button>
          </div>
        </div>
        {mode === "create" && (
          <div className="dep-confirm-line">
            <p>{createConfirmText}</p>
            {service.confirmed ? (
              <span className="dep-status-pill ready">
                <Icon name="check" size={12} /> Confirmed
              </span>
            ) : (
              <button
                type="button"
                className="dep-chip-btn primary"
                onClick={() => patchServiceFor(service.id, { confirmed: true }, target)}
              >
                Confirm create
              </button>
            )}
          </div>
        )}
        <div className="dep-service-actions">
          <span className={`dep-status-pill ${serviceStatusTone(mergedService)}`}>
            <span className={`dep-dot ${serviceStatusTone(mergedService)}`} />
            {serviceStatusLabel(mergedService)}
          </span>
          <span className="dep-status-message">{mergedService.statusMessage || ""}</span>
          <button
            type="button"
            className="dep-chip-btn"
            onClick={() => void testService(service.id, target)}
            disabled={busy === `test-${service.id}`}
          >
            {busy === `test-${service.id}` ? <Spinner size={11} /> : <Icon name="shield" size={12} />}
            Test connection
          </button>
        </div>
      </div>
    );
  }

  function renderGitHubConnection() {
    return (
      <div className="dep-github-connect">
        {github.connected ? (
          <>
            <span className="dep-status-pill ready">
              <Icon name="link" size={11} /> GitHub @{github.login}
            </span>
            <button
              type="button"
              className="dep-chip-btn"
              onClick={() => void disconnectGitHub()}
              disabled={busy === "github-connect"}
            >
              Disconnect
            </button>
          </>
        ) : (
          <>
            <input
              type="password"
              className="text-input"
              value={githubToken}
              onChange={(event) => setGithubToken(event.target.value)}
              placeholder="GitHub token (optional)"
              aria-label="GitHub personal access token"
              autoComplete="off"
            />
            <button
              type="button"
              className="dep-chip-btn"
              onClick={() => void connectGitHub()}
              disabled={busy === "github-connect" || !githubToken.trim()}
            >
              Connect
            </button>
          </>
        )}
      </div>
    );
  }

  function renderPrivateKeyPanel(repository: string, onTest: (ok: boolean) => void, compact = false) {
    return (
      <div className={`dep-key-panel ${compact ? "compact" : ""}`}>
        <ol className="dep-key-steps">
          <li>Generate a deploy key below and copy its public key.</li>
          <li>
            GitHub → repository <strong>Settings → Deploy keys → Add deploy key</strong>; paste it
            read-only and add.
          </li>
          <li>Keep the matching private key on the server (for example ~/.ssh/decora_deploy, chmod 600).</li>
          <li>Click <strong>Test connection</strong> before continuing.</li>
        </ol>
        {deployKey && (
          <div className="dep-key-value-row">
            <code>{deployKey.publicKey}</code>
            <button
              type="button"
              className="dep-chip-btn"
              onClick={() => void copyValue(deployKey.publicKey, "Public key")}
            >
              <Icon name="copy" size={12} /> Copy
            </button>
          </div>
        )}
        {keyFeedback && (
          <div className={`dep-feedback ${keyFeedback.tone}`}>
            <Icon
              name={
                keyFeedback.tone === "ok"
                  ? "check"
                  : keyFeedback.tone === "error"
                    ? "warning"
                    : "info"
              }
              size={13}
            />
            <span>{keyFeedback.text}</span>
          </div>
        )}
        <div className="dep-key-actions">
          <button
            type="button"
            className="dep-chip-btn"
            onClick={() => void generateDeployKey(repository)}
            disabled={busy === "key"}
          >
            {busy === "key" ? <Spinner size={11} /> : <Icon name="key" size={12} />}
            {deployKey ? "New key" : "Generate deploy key"}
          </button>
          {deployKey && (
            <button
              type="button"
              className="dep-chip-btn"
              onClick={() => void saveDeployKey(repository)}
              disabled={busy === "key-save"}
            >
              <Icon name="download" size={12} /> Save private key
            </button>
          )}
          <button
            type="button"
            className="dep-chip-btn primary"
            onClick={() => void testRepoConnection(repository, onTest)}
            disabled={busy === "github-test" || !repository.trim()}
          >
            {busy === "github-test" ? <Spinner size={11} /> : <Icon name="shield" size={12} />}
            Test connection
          </button>
        </div>
      </div>
    );
  }

  function renderTemplatePeek(template: DeployTemplateResult) {
    return (
      <div className="dep-template-peek">
        <div className="dep-template-head-row">
          <span className="mono">{template.workflowPath}</span>
          <div className="dep-inline-row">
            <button type="button" className="dep-chip-btn" onClick={() => void copyValue(template.workflow, "Workflow")}>
              <Icon name="copy" size={11} /> Copy workflow
            </button>
            <button type="button" className="dep-chip-btn" onClick={() => downloadText("deploy.yml", template.workflow)}>
              <Icon name="download" size={11} /> Download deploy.yml
            </button>
            <button type="button" className="dep-chip-btn" onClick={() => void copyValue(template.script, "deploy.sh")}>
              <Icon name="copy" size={11} /> Copy deploy.sh
            </button>
            <button type="button" className="dep-chip-btn" onClick={() => downloadText("deploy.sh", template.script)}>
              <Icon name="download" size={11} /> Download deploy.sh
            </button>
          </div>
        </div>
        <pre className="dep-yaml">{template.workflow}</pre>
      </div>
    );
  }

  function renderReview() {
    const services = flow.services.filter((service) => service.id);
    const scriptsLabel = flow.beforeScript.trim() || flow.afterScript.trim() ? "Custom" : "None";
    const selectedTemplate = TEMPLATE_CHOICES.find((item) => item.id === flow.template)?.label ?? "Manual only";
    return (
      <div className="dep-stage dep-review">
        <div className="dep-review-list">
          <button type="button" className="dep-review-row" onClick={() => jumpToStage(0)}>
            <span>Project</span>
            <strong>{flow.name || "—"}</strong>
            <em>Edit</em>
          </button>
          <button type="button" className="dep-review-row" onClick={() => jumpToStage(0)}>
            <span>Source</span>
            <strong className="mono">
              {flow.source === "zip"
                ? flow.zipName || "Local zip"
                : `${repoNormalized || "owner/repo"} · ${flow.branch || "main"}`}
            </strong>
            <em>Edit</em>
          </button>
          <button type="button" className="dep-review-row" onClick={() => jumpToStage(1)}>
            <span>Stack</span>
            <strong className="dep-review-stack">
              <BrandIcon id={flow.stack} size={15} />
              {selectedStack?.label ?? flow.stack}
            </strong>
            <em>Edit</em>
          </button>
          {flow.stack === "python" && (
            <button type="button" className="dep-review-row" onClick={() => jumpToStage(1)}>
              <span>Python runtime</span>
              <strong>
                {pythonEngineLabel(flow.pythonServer || "")}
                {flow.pythonApp ? ` · ${flow.pythonApp}` : " · auto-detected"}
                {" · auto port · nginx proxy"}
              </strong>
              <em>Edit</em>
            </button>
          )}
          <button type="button" className="dep-review-row" onClick={() => jumpToStage(2)}>
            <span>Services</span>
            <strong>
              {services.length
                ? services
                    .map((service) => {
                      const mode = service.mode || "existing";
                      const status = statuses[service.id]?.status ?? service.status;
                      const suffix =
                        mode === "skip"
                          ? "skipped"
                          : mode === "create" && service.confirmed
                            ? "will be created"
                            : status === "ready"
                              ? "existing"
                              : serviceStatusLabel({ ...service, status });
                      return `${serviceLabel(service, serviceSpecs)} (${suffix})`;
                    })
                    .join(", ")
                : "None"}
            </strong>
            <em>Edit</em>
          </button>
          <button type="button" className="dep-review-row" onClick={() => jumpToStage(3)}>
            <span>Deploy type</span>
            <strong>{flow.mode === "managed" ? "Managed releases" : "Simple"}</strong>
            <em>Edit</em>
          </button>
          <button type="button" className="dep-review-row" onClick={() => jumpToStage(3)}>
            <span>Folder</span>
            <strong className="mono">{basePath}</strong>
            <em>Edit</em>
          </button>
          <button type="button" className="dep-review-row" onClick={() => jumpToStage(4)}>
            <span>Scripts</span>
            <strong>{scriptsLabel}</strong>
            <em>Edit</em>
          </button>
          <button type="button" className="dep-review-row" onClick={() => jumpToStage(5)}>
            <span>Health check</span>
            <strong className="mono">{flow.healthCheckUrl.trim() || "Not set"}</strong>
            <em>Edit</em>
          </button>
          <button type="button" className="dep-review-row" onClick={() => jumpToStage(5)}>
            <span>Releases kept</span>
            <strong>{flow.mode === "managed" ? flow.keepReleases : "Not used (Simple)"}</strong>
            <em>Edit</em>
          </button>
          <button
            type="button"
            className="dep-review-row"
            onClick={() => jumpToStage(zipSkipped ? 5 : 6)}
          >
            <span>GitHub Actions</span>
            <strong>{zipSkipped ? "Skipped (local zip)" : selectedTemplate}</strong>
            <em>Edit</em>
          </button>
        </div>
        {flow.stack === "docker" && (
          <div className="dep-docker-note compact">
            <BrandIcon id="docker" size={15} />
            <div>
              <span>
                Docker deploy: build image → start containers on an internal port → run checks → switch current. After deploy, use Access to expose it on a free port; Open, logs, stop and remove are on the project page.
              </span>
            </div>
          </div>
        )}
      </div>
    );
  }

  function renderHistoryRows(rows: DeployRecord[]) {
    if (!rows.length) {
      return <p className="dep-quiet">No deployments yet.</p>;
    }
    const liveRelease = rows.find((row) => row.release && (row.status === "success" || row.status === "rolled_back"))?.release;
    return (
      <div className="dep-history-list">
        {rows.map((row) => {
          const failedStep = row.steps?.find((step) => step.status === "failed");
          const expanded = expandedHistoryId === row.id;
          const isManaged = row.mode === "managed";
          return (
            <div key={row.id} className={`dep-history-item ${expanded ? "expanded" : ""}`}>
              <button
                type="button"
                className="dep-history-row"
                onClick={() => setExpandedHistoryId(expanded ? "" : row.id)}
              >
                <span className={`dep-status-dot ${statusTone(row.status)}`} />
                <span className={`dep-status-badge ${statusTone(row.status)}`}>{statusLabel(row.status)}</span>
                <span className="dep-history-main">
                  <strong>{row.sourceDetail || row.repository || row.source}</strong>
                  <small>
                    {formatDateTime(row.createdAt)} · {formatDuration(row.durationMs)} · {row.trigger || "manual"}
                  </small>
                </span>
                {row.release && row.release === liveRelease && <span className="dep-live-chip">Live now</span>}
                {row.release && isManaged && <span className="dep-quiet mono">{row.release}</span>}
              </button>
              {expanded && (
                <div className="dep-history-detail">
                  <p>{row.message}</p>
                  {failedStep && (
                    <p className="dep-inline-error">
                      Failed at {failedStep.name}: {failedStep.message || "The step failed."}
                    </p>
                  )}
                  <div className="dep-inline-row">
                    <button type="button" className="dep-chip-btn" onClick={() => setHistoryLog(row)}>
                      <Icon name="file" size={11} /> View log
                    </button>
                    {row.release && isManaged && row.status !== "rolled_back" && row.release !== liveRelease && (
                      <button
                        type="button"
                        className="dep-chip-btn"
                        onClick={() => setRollbackTarget({ record: row, project: originProject })}
                      >
                        <Icon name="refresh" size={11} /> Rollback to this version
                      </button>
                    )}
                  </div>
                </div>
              )}
            </div>
          );
        })}
      </div>
    );
  }

  function renderDeploying() {
    const job = currentJob!;
    const failed = job.status === "failed" || job.status === "interrupted";
    const succeeded = job.status === "success";
    const running = job.status === "running";
    const projectData = originProject && originProject.id === job.projectId ? originProject : null;
    const mode = projectData?.mode ?? flow.mode;
    return (
      <div className="dep-deploying-screen">
        <header className="dep-header compact">
          <div className="dep-flow-head-left">
            <button
              type="button"
              className="dep-icon-btn"
              onClick={() => { setView("home"); void homeQuery.revalidate(); }}
              aria-label="Back to Deploy home"
            >
              <Icon name="chevronRight" size={14} className="flip" />
            </button>
            <div>
              <h2>{job.projectName || "Deploying"}</h2>
              <span className="dep-quiet">
                {running ? "Deploying…" : succeeded ? "Deployed" : "Deployment failed"}
                {running ? " · you can leave this screen; it keeps running" : ""}
              </span>
            </div>
          </div>
          {job.alreadyRunning && (
            <span className="dep-detected-chip">A deploy is already running for this project</span>
          )}
        </header>

        {succeeded && (
          <section className="dep-success-card">
            <span className="dep-success-mark"><Icon name="check" size={20} /></span>
            <div className="dep-success-main">
              <strong>Deployed</strong>
              <span>
                {formatDuration(job.durationMs)} · {job.sourceDetail || projectData?.zipName || flow.zipName || "deployed"}
              </span>
            </div>
            <div className="dep-success-actions">
              {job.siteUrl && (
                <button type="button" className="dep-primary-btn" onClick={() => openExternal(job.siteUrl)}>
                  <Icon name="globe" size={13} /> Open site
                </button>
              )}
              {mode === "managed" && (
                <button
                  type="button"
                  className="dep-chip-btn"
                  onClick={() => {
                    const projectId = job.projectId || originProject?.id || "";
                    if (!projectId) return;
                    void api.deployHistory(projectId, 50, 0).then((rows) => {
                      const current = rows.find((row) => row.id === job.id);
                      if (current?.release) setRollbackTarget({ record: current, project: projectData ?? originProject });
                      else toast("No version to roll back to.", { tone: "error" });
                    });
                  }}
                >
                  <Icon name="refresh" size={12} /> Rollback
                </button>
              )}
              <button type="button" className="dep-chip-btn" onClick={() => { setView("home"); void homeQuery.revalidate(); }}>
                Done
              </button>
            </div>
          </section>
        )}

        {failed && (
          <section className="dep-failure-card">
            <span className="dep-failure-mark"><Icon name="warning" size={18} /></span>
            <div className="dep-failure-main">
              <strong>{job.status === "interrupted" ? "Deployment interrupted" : "Deployment failed"}</strong>
              <p>{job.message || "The deployment did not finish."}</p>
            </div>
            <div className="dep-failure-actions">
              <button type="button" className="dep-primary-btn" onClick={() => void retryDeployment()}>
                Try again
              </button>
              {mode === "managed" && job.release && (
                <button type="button" className="dep-chip-btn" onClick={() => void goBackToLastVersion()}>
                  Go back to last version
                </button>
              )}
            </div>
          </section>
        )}

        <section className="dep-step-list-card">
          <div className="dep-steps-list">
            {job.steps.map((step) => (
              <div key={step.id} className={`dep-step-row ${step.status}`}>
                <span className={`dep-step-icon ${step.status}`}>
                  {step.status === "running" ? (
                    <Spinner size={13} />
                  ) : step.status === "done" ? (
                    <Icon name="check" size={13} />
                  ) : step.status === "failed" ? (
                    <Icon name="close" size={13} />
                  ) : step.status === "skipped" ? (
                    "–"
                  ) : (
                    <span className="dep-step-wait-dot" />
                  )}
                </span>
                <div className="dep-step-main">
                  <strong>{step.name}</strong>
                  {step.message && <span className="dep-step-message">{step.message}</span>}
                </div>
                <span className="dep-step-time">{currentElapsed(step)}</span>
              </div>
            ))}
          </div>
          <div className="dep-log-bar">
            <button
              type="button"
              className="dep-chip-btn"
              onClick={() => setShowLog((value) => !value)}
            >
              {showLog ? "Hide log" : "Show log"}
            </button>
            {showLog && (
              <>
                <button type="button" className="dep-chip-btn" onClick={() => void copyValue(job.log || "", "Log")}>
                  <Icon name="copy" size={11} /> Copy
                </button>
                <div className="dep-live-dot"><span /> Live log</div>
              </>
            )}
          </div>
          {showLog && (
            <pre className="dep-log-view" ref={logRef} aria-label="Deploy log">
              {job.log || "Waiting for output…"}
            </pre>
          )}
        </section>
      </div>
    );
  }

  function toggleSettingsServiceMode() {
    if (!settingsFlow) return;
    const missing = serviceSpecs.find((spec) => !settingsFlow.services.some((service) => service.id === spec.id));
    if (missing) {
      setSettingsFlow({
        ...settingsFlow,
        services: [
          ...settingsFlow.services,
          {
            id: missing.id,
            engine: defaultEngine(missing.id),
            mode: "existing",
            name: defaultServiceName(missing.id, settingsFlow.rootFolder || settingsFlow.name),
          },
        ],
      });
      return;
    }
    const last = settingsFlow.services[settingsFlow.services.length - 1];
    setSettingsFlow({
      ...settingsFlow,
      services: settingsFlow.services.filter((service) => service.id !== last.id),
    });
  }

  if (homeQuery.loading && !home) {
    return (
      <div className="dep-page">
        <div className="ws-loading">
          <Spinner size={18} /> Reading deploy projects…
        </div>
      </div>
    );
  }

  return (
    <div className="dep-page">
      {homeQuery.error && <div className="form-error">{homeQuery.error}</div>}

      {view === "home" && (
        <div className="dep-home">
          <header className="dep-header">
            <div>
              <h2>Deploy</h2>
              <span className="dep-quiet">{props.server.name}</span>
            </div>
            <button type="button" className="dep-primary-btn" onClick={openNewFlow}>
              <Icon name="plus" size={13} /> New deployment
            </button>
          </header>

          {!home?.projects?.length ? (
            <div className="dep-empty-home">
              <p>Deploy your first project</p>
              <button type="button" className="dep-primary-btn" onClick={openNewFlow}>
                <Icon name="plus" size={13} /> New deployment
              </button>
            </div>
          ) : (
            <div className="dep-project-grid">
              {home.projects.map((project) => {
                const running = activeJob && activeJob.projectId === project.id && activeJob.status === "running";
                const last = project.lastDeployment;
                const status = running ? "running" : last?.status ?? "";
                const stack = stacks.find((item) => item.id === project.stack);
                return (
                  <article key={project.id} className="dep-project-card" onClick={() => void openProject(project.id)}>
                    <div className="dep-project-top">
                      <span className="dep-project-icon">
                        <BrandIcon id={project.stack} size={20} />
                      </span>
                      <div className="dep-project-name">
                        <strong>{project.name}</strong>
                        <span>
                          {stack?.label ?? project.stack} · {project.source === "zip" ? project.zipName || "Local zip" : `${project.repository}@${project.branch}`}
                        </span>
                      </div>
                      {projectsLoadingId === project.id ? (
                        <Spinner size={13} />
                      ) : (
                        <span className={`dep-status-badge ${statusTone(status)}`}>
                          {running ? "Deploying" : statusLabel(last?.status ?? "")}
                        </span>
                      )}
                    </div>
                    <div className="dep-project-foot">
                      <span className="dep-quiet">
                        {running
                          ? activeJob?.message || "Deploying…"
                          : last
                            ? `${formatWhen(last.createdAt)} · ${formatDuration(last.durationMs)}`
                            : "Never deployed"}
                      </span>
                      {running ? (
                        <button
                          type="button"
                          className="dep-chip-btn"
                          onClick={(event) => {
                            event.stopPropagation();
                            if (activeJob) {
                              currentJobIdRef.current = activeJob.id;
                              setCurrentJob(activeJob);
                              setView("deploying");
                            }
                          }}
                        >
                          <Spinner size={11} /> View progress
                        </button>
                      ) : (
                        <button
                          type="button"
                          className="dep-chip-btn primary"
                          onClick={(event) => {
                            event.stopPropagation();
                            void redeployProject(project.id);
                          }}
                          disabled={busy === "redeploy"}
                        >
                          <Icon name="refresh" size={12} /> Redeploy
                        </button>
                      )}
                    </div>
                  </article>
                );
              })}
            </div>
          )}
        </div>
      )}

      {view === "flow" && (
        <div className="dep-flow">
          <header className="dep-header compact">
            <div className="dep-flow-head-left">
              <button type="button" className="dep-icon-btn" onClick={() => setView("home")} aria-label="Back to Deploy home">
                <Icon name="chevronRight" size={14} className="flip" />
              </button>
              <div>
                <h2>{STAGES[stepIndex].question}</h2>
                <span className="dep-quiet">
                  Stage {stepIndex + 1} of {STAGES.length} · {STAGES[stepIndex].label}
                </span>
              </div>
            </div>
            {stepIndex >= 1 && stepIndex <= 6 && (
              <button
                type="button"
                className="dep-skip-link"
                onClick={skipToDeployment}
                disabled={!flow.stack}
              >
                Skip to Deployment →
              </button>
            )}
          </header>

          <nav className="dep-progress" aria-label="Deployment stages">
            {STAGES.map((stage, index) => {
              const skipped = skippedForDisplay.has(stage.id);
              const current = index === stepIndex;
              const done = index < stepIndex && !skipped;
              const clickable = canJumpTo(index);
              return (
                <button
                  key={stage.id}
                  type="button"
                  className={`dep-progress-step ${current ? "current" : ""} ${done ? "done" : ""} ${skipped ? "skipped" : ""}`}
                  disabled={!clickable}
                  onClick={() => jumpToStage(index)}
                  aria-current={current ? "step" : undefined}
                >
                  <span className="dep-progress-dot">
                    {done ? <Icon name="check" size={10} /> : skipped ? "–" : index + 1}
                  </span>
                  <span>{stage.label}</span>
                </button>
              );
            })}
          </nav>

          <div className="dep-stage-card">
            {stepIndex === 0 && (
              <div className="dep-stage">
                <div className="dep-source-grid">
                  <button
                    type="button"
                    className={`dep-choice-tile ${flow.source === "github" ? "selected" : ""}`}
                    onClick={() => chooseSource("github")}
                    aria-pressed={flow.source === "github"}
                  >
                    <span className="dep-tile-icon github"><BrandIcon id="github" size={22} /></span>
                    <span>
                      <strong>GitHub repository</strong>
                      <small>Pull from a repo on GitHub.</small>
                    </span>
                    {flow.source === "github" && <span className="dep-tile-check"><Icon name="check" size={11} /></span>}
                  </button>
                  <button
                    type="button"
                    className={`dep-choice-tile ${flow.source === "zip" ? "selected" : ""}`}
                    onClick={() => chooseSource("zip")}
                    aria-pressed={flow.source === "zip"}
                  >
                    <span className="dep-tile-icon"><Icon name="package" size={20} /></span>
                    <span>
                      <strong>Local zip</strong>
                      <small>Upload a zip file from this computer.</small>
                    </span>
                    {flow.source === "zip" && <span className="dep-tile-check"><Icon name="check" size={11} /></span>}
                  </button>
                </div>

                {flow.source === "github" && (
                  <div className="dep-stage-body">
                    <div className="dep-row-fields">
                      <label className="dep-field grow">
                        <span className="dep-field-label">Repository</span>
                        <div className="dep-input-row">
                          <input
                            className="text-input mono"
                            value={flow.repository}
                            onChange={(event) => {
                              updateFlow({ repository: event.target.value, privateTestOk: false });
                              setRepoError("");
                            }}
                            onBlur={() => {
                              if (repoNormalized && REPO_PATTERN.test(repoNormalized) && flow.repoScan?.repository !== repoNormalized) {
                                void scanRepository();
                              }
                            }}
                            onKeyDown={(event) => {
                              if (event.key === "Enter") {
                                event.preventDefault();
                                (event.target as HTMLInputElement).blur();
                              }
                            }}
                            placeholder="owner/repo or github.com/owner/repo"
                            aria-label="GitHub repository"
                            spellCheck={false}
                          />
                          <button
                            type="button"
                            className="dep-chip-btn"
                            onClick={() => void scanRepository()}
                            disabled={repoBusy}
                            aria-label="Read repository"
                          >
                            {repoBusy ? <Spinner size={11} /> : <Icon name="refresh" size={12} />}
                            Read
                          </button>
                        </div>
                      </label>
                      <label className="dep-field">
                        <span className="dep-field-label">Branch</span>
                        <input
                          className="text-input mono"
                          value={flow.branch}
                          onChange={(event) => updateFlow({ branch: event.target.value })}
                          placeholder="main"
                          aria-label="Deploy branch"
                          spellCheck={false}
                        />
                      </label>
                    </div>
                    <div className="dep-inline-row">
                      <label className="dep-check">
                        <input
                          type="checkbox"
                          checked={flow.private}
                          onChange={(event) => updateFlow({ private: event.target.checked, privateTestOk: false })}
                        />
                        <span>Private repository</span>
                      </label>
                      {flow.repoScan?.stack && (
                        <span className="dep-detected-tag">
                          <BrandIcon id={flow.repoScan.stack} size={13} /> Detected {flow.repoScan.stackLabel}
                        </span>
                      )}
                    </div>
                    {flow.private && (
                      <div className="dep-private-box">
                        <div className="dep-inline-row">
                          <strong className="dep-mini-title">Private repo deploy key</strong>
                          {renderGitHubConnection()}
                        </div>
                        {renderPrivateKeyPanel(flow.repository, (ok) => updateFlow({ privateTestOk: ok }))}
                      </div>
                    )}
                    <label className="dep-field">
                      <span className="dep-field-label">Project name</span>
                      <input
                        className="text-input"
                        value={flow.name}
                        onChange={(event) => {
                          const name = event.target.value;
                          updateFlow({
                            name,
                            rootFolder: flow.rootFolder && flow.rootFolder !== slugify(flow.name) ? flow.rootFolder : slugify(name),
                          });
                        }}
                        placeholder="my-project"
                        aria-label="Project name"
                      />
                    </label>
                    {(repoError || sourceError) && <p className="dep-inline-error">{repoError || sourceError}</p>}
                  </div>
                )}

                {flow.source === "zip" && (
                  <div className="dep-stage-body">
                    {!flow.zipScan ? (
                      <button
                        type="button"
                        className="dep-drop-zone"
                        onClick={() => void chooseZip()}
                        onDragOver={(event) => event.preventDefault()}
                        onDrop={(event) => {
                          event.preventDefault();
                          void chooseZip();
                        }}
                        disabled={busy === "pick-zip"}
                      >
                        <span className="dep-drop-icon"><Icon name="upload" size={20} /></span>
                        <strong>Choose a .zip archive</strong>
                        <small>or drop it here</small>
                        {busy === "pick-zip" && <Spinner size={13} />}
                      </button>
                    ) : (
                      <div className="dep-zip-card">
                        <span className="dep-project-icon"><Icon name="package" size={19} /></span>
                        <div className="dep-zip-main">
                          <strong>{flow.zipScan.name}</strong>
                          <span>{formatBytes(flow.zipScan.size)} · {flow.zipScan.fileCount} files</span>
                        </div>
                        {flow.zipScan.stack && (
                          <span className="dep-detected-tag">
                            <BrandIcon id={flow.zipScan.stack} size={13} /> Detected {flow.zipScan.stackLabel}
                          </span>
                        )}
                        <button type="button" className="dep-chip-btn" onClick={() => void rescanZip()}>
                          <Icon name="refresh" size={11} /> Rescan
                        </button>
                        <button type="button" className="dep-chip-btn" onClick={() => void chooseZip()}>
                          Change zip
                        </button>
                      </div>
                    )}
                    {flow.zipScan?.stack && (
                      <p className="dep-quiet">Scanned safely before upload. Bad zips fail here with a plain reason.</p>
                    )}
                    <label className="dep-field">
                      <span className="dep-field-label">Project name</span>
                      <input
                        className="text-input"
                        value={flow.name}
                        onChange={(event) => {
                          const name = event.target.value;
                          updateFlow({
                            name,
                            rootFolder: flow.rootFolder && flow.rootFolder !== slugify(flow.name) ? flow.rootFolder : slugify(name),
                          });
                        }}
                        placeholder="my-project"
                        aria-label="Project name"
                      />
                    </label>
                    {sourceError && <p className="dep-inline-error">{sourceError}</p>}
                  </div>
                )}
              </div>
            )}

            {stepIndex === 1 && (
              <div className="dep-stage">
                <div className="dep-stack-grid">
                  {stacks.map((stack) => {
                    const selected = flow.stack === stack.id;
                    const detected = flow.detectedStack === stack.id;
                    return (
                      <button
                        key={stack.id}
                        type="button"
                        className={`dep-stack-tile ${selected ? "selected" : ""}`}
                        onClick={() => chooseStack(stack.id)}
                        aria-pressed={selected}
                        title={stack.description}
                      >
                        <span className="dep-brand-icon-wrap">
                          <BrandIcon id={stack.id} size={24} />
                        </span>
                        <span className="dep-stack-label">{stack.label}</span>
                        {detected && <span className="dep-detected-chip">Detected</span>}
                        {selected && <span className="dep-tile-check"><Icon name="check" size={11} /></span>}
                      </button>
                    );
                  })}
                </div>
                {flow.detectedSignals?.length ? (
                  <p className="dep-quiet">Detected from {flow.detectedSignals.slice(0, 2).join(", ")}.</p>
                ) : null}
                {flow.stack === "docker" && (
                  <div className="dep-docker-note">
                    <BrandIcon id="docker" size={15} />
                    <div>
                      <strong>How Docker deploy works</strong>
                      <span>
                        Decora runs <span className="mono">docker compose</span> when a Compose file exists, otherwise builds the Dockerfile. It creates a shared <span className="mono">.env</span> on the server from your example file if needed, builds the image, starts containers on an internal port, and proxies Auto/Port/Domain access through nginx. Stop, remove, logs and status are on the project page.
                      </span>
                    </div>
                  </div>
                )}
                {flow.stack === "python" && (
                  <div className="dep-python-quick">
                    <div className="dep-docker-note compact dep-python-detect">
                      <BrandIcon id="python" size={15} />
                      <div>
                        <strong>
                          {pythonFrameworkLabel(flow.pythonFramework || "")} ·{" "}
                          {pythonEngineLabel(flow.pythonServer || "")}
                        </strong>
                        <span>
                          {flow.pythonApp ? (
                            <span className="mono">{flow.pythonApp}</span>
                          ) : (
                            "Detected automatically after the build"
                          )}
                          {flow.pythonDependency ? ` · ${flow.pythonDependency}` : ""}
                          {" · auto port · nginx proxy"}
                        </span>
                      </div>
                    </div>
                    <div className="dep-python-quick-row">
                      <div className="dep-row-fields">
                        <label className="dep-field">
                          <span className="dep-field-label">Folder path</span>
                          <input
                            className="text-input mono"
                            value={flow.targetPath}
                            onChange={(event) => updateFlow({ targetPath: event.target.value })}
                            placeholder="/var/www"
                            aria-label="Python folder path"
                            spellCheck={false}
                          />
                        </label>
                        <label className="dep-field">
                          <span className="dep-field-label">Folder name</span>
                          <input
                            className="text-input mono"
                            value={flow.rootFolder}
                            onChange={(event) => updateFlow({ rootFolder: event.target.value })}
                            placeholder={slugify(flow.name || "app")}
                            aria-label="Python folder name"
                            spellCheck={false}
                          />
                        </label>
                      </div>
                      <button
                        type="button"
                        className="dep-primary-btn"
                        onClick={reviewPythonDeployment}
                        disabled={
                          !flow.source ||
                          !flow.name.trim() ||
                          Boolean(folderError(flow.targetPath, flow.rootFolder || slugify(flow.name)))
                        }
                      >
                        Review &amp; deploy
                      </button>
                    </div>
                    {folderError(flow.targetPath, flow.rootFolder || slugify(flow.name)) && (
                      <p className="dep-inline-error">
                        {folderError(flow.targetPath, flow.rootFolder || slugify(flow.name))}
                      </p>
                    )}
                  </div>
                )}
              </div>
            )}

            {stepIndex === 2 && (
              <div className="dep-stage dep-stage-services">
                <div className="dep-service-tools">
                  <span className="dep-quiet">Suggested for {selectedStack?.label || "this stack"} — toggle anything off.</span>
                  <button type="button" className="dep-skip-link" onClick={skipServicesStage}>
                    Skip this stage
                  </button>
                </div>
                {flow.stack === "docker" && (
                  <div className="dep-docker-note compact">
                    <BrandIcon id="docker" size={15} />
                    <div>
                      <span>Docker Compose manages its own containers and services. Skip this stage unless you also want Decora to prepare a host database, Redis or storage.</span>
                    </div>
                  </div>
                )}
                <div className="dep-service-grid">
                  {serviceSpecs.map((spec) => {
                    const service = flow.services.find((item) => item.id === spec.id);
                    if (service) {
                      const expanded = expandedServiceId === spec.id;
                      return (
                        <div key={spec.id} className={`dep-service-tile-wrap selected ${expanded ? "expanded" : ""}`}>
                          <div className="dep-service-tile-row">
                            <button
                              type="button"
                              className="dep-service-tile selected"
                              onClick={() => setExpandedServiceId(expanded ? "" : spec.id)}
                              aria-pressed="true"
                              aria-label={`Configure ${spec.label}`}
                              aria-expanded={expanded}
                              title={spec.description}
                            >
                              <span className="dep-brand-icon-wrap">
                                <BrandIcon id={serviceIconId(service)} size={20} />
                              </span>
                              <span className="dep-service-tile-text">
                                <span className="dep-stack-label">{spec.label}</span>
                                {service.suggested && service.mode !== "skip" && <span className="dep-detected-chip">Suggested</span>}
                                {service.mode === "skip" && <span className="dep-detected-chip muted">Skipped</span>}
                              </span>
                              <span className="dep-tile-check"><Icon name="check" size={11} /></span>
                            </button>
                            <button
                              type="button"
                              className="dep-tile-remove"
                              aria-label={`Remove ${spec.label}`}
                              title="Remove service"
                              onClick={() => {
                                setExpandedServiceId("");
                                toggleService(spec);
                              }}
                            >
                              <Icon name="close" size={11} />
                            </button>
                          </div>
                        </div>
                      );
                    }
                    return (
                      <button
                        key={spec.id}
                        type="button"
                        className="dep-service-tile"
                        onClick={() => {
                          toggleService(spec);
                          setExpandedServiceId(spec.id);
                        }}
                        aria-pressed="false"
                        title={spec.description}
                      >
                        <span className="dep-brand-icon-wrap">
                          <BrandIcon id={spec.id} size={20} />
                        </span>
                        <span className="dep-stack-label">{spec.label}</span>
                      </button>
                    );
                  })}
                </div>
                {expandedServiceSpec && expandedServiceDraft && (
                  <div className="dep-service-detail">
                    <div className="dep-service-detail-head">
                      <div className="dep-service-detail-title">
                        <span className="dep-brand-icon-wrap">
                          <BrandIcon id={serviceIconId(expandedServiceDraft)} size={18} />
                        </span>
                        <div>
                          <strong>{expandedServiceSpec.label}</strong>
                          {expandedServiceDraft.suggested && expandedServiceDraft.mode !== "skip" && (
                            <span className="dep-detected-chip">Suggested</span>
                          )}
                          {expandedServiceDraft.mode === "skip" && (
                            <span className="dep-detected-chip muted">Skipped</span>
                          )}
                        </div>
                      </div>
                      <button
                        type="button"
                        className="dep-chip-btn"
                        onClick={() => {
                          setExpandedServiceId("");
                          toggleService(expandedServiceSpec);
                        }}
                      >
                        <Icon name="close" size={11} /> Remove service
                      </button>
                    </div>
                    {renderServiceConfig(expandedServiceDraft, "flow")}
                  </div>
                )}
                {invalidServices.length > 0 && (
                  <p className="dep-inline-error">
                    Set up {serviceLabel(invalidServices[0], serviceSpecs)} (Test connection or Confirm create), or Skip this stage.
                  </p>
                )}
              </div>
            )}

            {stepIndex === 3 && (
              <div className="dep-stage">
                <div className="dep-mode-grid">
                  <button
                    type="button"
                    className={`dep-mode-tile ${flow.mode === "managed" ? "selected" : ""}`}
                    onClick={() => updateFlow({ mode: "managed" })}
                    aria-pressed={flow.mode === "managed"}
                  >
                    <span className="dep-mode-head">
                      <strong>Managed</strong>
                      <em>Recommended</em>
                      {flow.mode === "managed" && <span className="dep-tile-check"><Icon name="check" size={11} /></span>}
                    </span>
                    <span className="dep-tree">
                      <span>current → releases/&lt;new&gt;</span>
                      <span>shared/</span>
                      <span>storage/</span>
                    </span>
                    <small>New release built first; live switches only after checks pass. Rollback is one click.</small>
                  </button>
                  <button
                    type="button"
                    className={`dep-mode-tile ${flow.mode === "simple" ? "selected" : ""}`}
                    onClick={() => updateFlow({ mode: "simple" })}
                    aria-pressed={flow.mode === "simple"}
                  >
                    <span className="dep-mode-head">
                      <strong>Simple</strong>
                      {flow.mode === "simple" && <span className="dep-tile-check"><Icon name="check" size={11} /></span>}
                    </span>
                    <span className="dep-tree">
                      <span>app/ (files updated directly)</span>
                    </span>
                    <small>Files deploy straight into the folder in place.</small>
                  </button>
                </div>
                <div className="dep-row-fields">
                  <label className="dep-field">
                    <span className="dep-field-label">Folder path</span>
                    <input
                      className="text-input mono"
                      value={flow.targetPath}
                      onChange={(event) => updateFlow({ targetPath: event.target.value })}
                      placeholder="/var/www"
                      aria-label="Folder path"
                      spellCheck={false}
                    />
                  </label>
                  <label className="dep-field">
                    <span className="dep-field-label">Folder name</span>
                    <input
                      className="text-input mono"
                      value={flow.rootFolder}
                      onChange={(event) => updateFlow({ rootFolder: event.target.value })}
                      placeholder="my-project"
                      aria-label="Root folder name"
                      spellCheck={false}
                    />
                  </label>
                </div>
                <div className="dep-path-preview">
                  <Icon name="folder" size={14} />
                  <span className="mono">
                    {flow.mode === "managed" ? `${basePath}/current` : basePath}
                  </span>
                </div>
                {folderValidation && <p className="dep-inline-error">{folderValidation}</p>}
                <p className="dep-quiet">Deploying on {props.server.name}.</p>
              </div>
            )}

            {stepIndex === 4 && (
              <div className="dep-stage">
                <div className="dep-service-tools">
                  <span className="dep-quiet">Optional. Leave empty and their steps are skipped.</span>
                  <button type="button" className="dep-skip-link" onClick={skipScriptsStage}>
                    Skip this stage
                  </button>
                </div>
                <div className="dep-scripts-grid">
                  <div className="dep-field">
                    <div className="dep-field-head">
                      <span className="dep-field-label">Before deploy</span>
                      {scriptSuggestion?.before && (
                        <button type="button" className="dep-chip-btn" onClick={() => applySuggestedScript("before")}>
                          <Icon name="sparkle" size={11} /> Use suggested
                        </button>
                      )}
                    </div>
                    <CodeEditor
                      value={flow.beforeScript}
                      onChange={(value) => updateFlow({ beforeScript: value })}
                      ariaLabel="Before deploy script"
                      placeholder="# commands to run before building (optional)"
                    />
                  </div>
                  <div className="dep-field">
                    <div className="dep-field-head">
                      <span className="dep-field-label">After deploy</span>
                      {scriptSuggestion?.after && (
                        <button type="button" className="dep-chip-btn" onClick={() => applySuggestedScript("after")}>
                          <Icon name="sparkle" size={11} /> Use suggested
                        </button>
                      )}
                    </div>
                    <CodeEditor
                      value={flow.afterScript}
                      onChange={(value) => updateFlow({ afterScript: value })}
                      ariaLabel="After deploy script"
                      placeholder="# commands to run after deploy (optional)"
                    />
                  </div>
                </div>
                <div className="dep-row-fields small">
                  <label className="dep-field">
                    <span className="dep-field-label">Environment</span>
                    <input
                      className="text-input mono"
                      value={flow.environment}
                      onChange={(event) => updateFlow({ environment: event.target.value })}
                      placeholder="production"
                      aria-label="Environment"
                    />
                  </label>
                  <label className="dep-field">
                    <span className="dep-field-label">Timeout (minutes)</span>
                    <input
                      className="text-input mono"
                      type="number"
                      min={0.5}
                      max={30}
                      step={0.5}
                      value={flow.timeoutSecs / 60}
                      onChange={(event) =>
                        updateFlow({ timeoutSecs: Math.round(Number(event.target.value) * 60) || 300 })
                      }
                      aria-label="Script timeout minutes"
                    />
                  </label>
                </div>
                {timeoutValidation && <p className="dep-inline-error">{timeoutValidation}</p>}
              </div>
            )}

            {stepIndex === 5 && (
              <div className="dep-stage">
                <label className="dep-field">
                  <span className="dep-field-label">
                    Health check URL <small>optional</small>
                  </span>
                  <input
                    className="text-input mono"
                    value={flow.healthCheckUrl}
                    onChange={(event) => updateFlow({ healthCheckUrl: event.target.value })}
                    placeholder="https://app.example.com/health"
                    aria-label="Health check URL"
                    spellCheck={false}
                  />
                </label>
                <p className="dep-quiet">
                  Optional. If set, the new version must answer here before it goes live.
                </p>
                {healthValidation && <p className="dep-inline-error">{healthValidation}</p>}
                {flow.mode === "managed" ? (
                  <div className="dep-field">
                    <span className="dep-field-label">Keep releases</span>
                    <div className="dep-stepper">
                      <button type="button" onClick={() => updateFlow({ keepReleases: Math.max(1, flow.keepReleases - 1) })} aria-label="Fewer releases">−</button>
                      <strong>{flow.keepReleases}</strong>
                      <button type="button" onClick={() => updateFlow({ keepReleases: Math.min(50, flow.keepReleases + 1) })} aria-label="More releases">+</button>
                    </div>
                  </div>
                ) : (
                  <p className="dep-quiet">Keep releases is not used in Simple mode.</p>
                )}
                <label className="dep-check">
                  <input
                    type="checkbox"
                    checked={flow.notifyFailure}
                    onChange={(event) => updateFlow({ notifyFailure: event.target.checked })}
                  />
                  <span>Tell me if a deployment fails</span>
                </label>
              </div>
            )}

            {stepIndex === 6 && (
              <div className="dep-stage">
                {zipSkipped ? (
                  <div className="dep-skipped-note">
                    <Icon name="info" size={15} />
                    <span>GitHub Actions templates are skipped for a local zip. This stage reappears if you switch the source to GitHub.</span>
                  </div>
                ) : (
                  <>
                    <div className="dep-template-grid">
                      {TEMPLATE_CHOICES.map((choice) => (
                        <button
                          key={choice.id}
                          type="button"
                          className={`dep-template-tile ${flow.template === choice.id ? "selected" : ""}`}
                          onClick={() => {
                            updateFlow({ template: choice.id });
                            setTemplatePeek(null);
                          }}
                          aria-pressed={flow.template === choice.id}
                        >
                          <span className="dep-template-head">
                            <strong>{choice.label}</strong>
                            {flow.template === choice.id && <span className="dep-tile-check"><Icon name="check" size={11} /></span>}
                          </span>
                          <small>{choice.description}</small>
                        </button>
                      ))}
                    </div>
                    <div className="dep-template-actions">
                      <button
                        type="button"
                        className="dep-chip-btn"
                        onClick={() => void loadTemplate(flow.template, false)}
                        disabled={busy === "template" || !flow.repository.trim()}
                      >
                        {busy === "template" ? <Spinner size={11} /> : <Icon name="code" size={12} />}
                        View template
                      </button>
                      <span className="dep-quiet">
                        Selected: {TEMPLATE_CHOICES.find((item) => item.id === flow.template)?.label}
                      </span>
                    </div>
                    {templatePeek && renderTemplatePeek(templatePeek)}
                  </>
                )}
              </div>
            )}

            {stepIndex === 7 && renderReview()}

            {stepIndex === 7 && preflight && (preflight.missing ?? []).length > 0 && (
              <section className="dep-preflight-panel" role="alert">
                <div className="dep-preflight-head">
                  <span className="dep-preflight-icon"><Icon name="warning" size={16} /></span>
                  <div>
                    <strong>Missing prerequisites</strong>
                    <span>{preflight.summary || "Decora needs prerequisite fixes before deploying."}</span>
                  </div>
                </div>
                <ul className="dep-preflight-missing">
                  {(preflight.missing ?? []).map((item) => (
                    <li key={item}>{item}</li>
                  ))}
                </ul>
                <div className="dep-preflight-actions">
                  <button type="button" className="dep-chip-btn" onClick={() => void recheckPreflight()} disabled={preflightBusy}>
                    {preflightBusy ? <Spinner size={11} /> : <Icon name="refresh" size={12} />} Re-check
                  </button>
                  <button type="button" className="dep-chip-btn" onClick={() => void copyPreflightFix()}>
                    <Icon name="copy" size={12} /> Copy fix commands
                  </button>
                  {preflight.canApply && (
                    <button type="button" className="dep-primary-btn" onClick={() => void applyPreflightFix()} disabled={preflightBusy}>
                      {preflightBusy ? <Spinner size={12} /> : <Icon name="shield" size={13} />} Apply fix &amp; continue
                    </button>
                  )}
                </div>
                <pre className="dep-preflight-script">{preflight.fixScript}</pre>
                {!preflight.canApply && (
                  <p className="dep-quiet">
                    This connection has no root or passwordless sudo. Copy these commands, run them as an administrator, then press Re-check.
                  </p>
                )}
              </section>
            )}
          </div>

          <footer className="dep-stage-footer">
            <button type="button" className="dep-back-btn" onClick={goBack}>
              Back
            </button>
            <div className="dep-footer-right">
              {stepIndex === 7 ? (
                <button
                  type="button"
                  className="dep-deployment-btn"
                  onClick={() => void startDeployment()}
                  disabled={busy === "start" || !flow.source || !flow.stack}
                >
                  {busy === "start" ? <Spinner size={13} /> : <Icon name="upload" size={13} />}
                  Deployment
                </button>
              ) : (
                <button
                  type="button"
                  className="dep-primary-btn"
                  onClick={goNext}
                  disabled={
                    (STAGES[stepIndex].id === "source" && !sourceValid) ||
                    (STAGES[stepIndex].id === "stack" && !flow.stack) ||
                    (STAGES[stepIndex].id === "services" && invalidServices.length > 0) ||
                    (STAGES[stepIndex].id === "folder" && Boolean(folderValidation)) ||
                    (STAGES[stepIndex].id === "scripts" && Boolean(timeoutValidation)) ||
                    (STAGES[stepIndex].id === "checks" && Boolean(healthValidation))
                  }
                >
                  Next <Icon name="chevronRight" size={12} />
                </button>
              )}
            </div>
          </footer>
        </div>
      )}

      {view === "project" && originProject && (
        <div className="dep-project-page">
          <header className="dep-header compact">
            <div className="dep-flow-head-left">
              <button type="button" className="dep-icon-btn" onClick={() => { setView("home"); void homeQuery.revalidate(); }} aria-label="Back to Deploy home">
                <Icon name="chevronRight" size={14} className="flip" />
              </button>
              <span className="dep-project-icon"><BrandIcon id={originProject.stack} size={20} /></span>
              <div>
                <h2>{originProject.name}</h2>
                <span className="dep-quiet">
                  {stacks.find((item) => item.id === originProject.stack)?.label ?? originProject.stack}
                </span>
              </div>
            </div>
            <div className="dep-header-actions">
              <button type="button" className="dep-chip-btn" onClick={() => void openProject(originProject.id, "history")}>
                <Icon name="clock" size={12} /> History
              </button>
              <button type="button" className="dep-chip-btn" onClick={() => void openProject(originProject.id, "settings")}>
                <Icon name="gear" size={12} /> Settings
              </button>
              <button
                type="button"
                className="dep-primary-btn"
                onClick={() => void redeployProject(originProject.id)}
                disabled={busy === "redeploy"}
              >
                {busy === "redeploy" ? <Spinner size={12} /> : <Icon name="refresh" size={12} />} Deploy now
              </button>
            </div>
          </header>

          {activeJob && activeJob.projectId === originProject.id && activeJob.status === "running" && (
            <button
              type="button"
              className="dep-running-banner"
              onClick={() => {
                currentJobIdRef.current = activeJob.id;
                setCurrentJob(activeJob);
                setView("deploying");
              }}
            >
              <Spinner size={13} /> Deploying… {activeJob.message} — view progress
            </button>
          )}

          <section className="dep-card dep-access-card">
            <div className="dep-card-head">
              <strong>Access</strong>
              {projectAccess?.url && (
                <span className="dep-access-url mono">{projectAccess.url}</span>
              )}
            </div>
            {projectAccess?.url ? (
              <div className="dep-access-live">
                <span className="status-dot" />
                <span>Live · {projectAccess.url}</span>
                <div className="ws-grow" />
                <button type="button" className="dep-chip-btn" onClick={() => openExternal(projectAccess.url!)}>
                  <Icon name="external" size={12} /> Open
                </button>
                <button type="button" className="dep-chip-btn" onClick={() => void navigator.clipboard.writeText(projectAccess.url!).then(() => toast("URL copied")).catch(() => toast("Could not copy URL", { tone: "error" }))}>
                  <Icon name="copy" size={12} /> Copy
                </button>
              </div>
            ) : (
              <p className="dep-quiet">No access URL assigned yet. Choose Auto, a port (8000–8999), or connect a domain.</p>
            )}
            <div className="dep-access-form">
              <label className="field">
                <span>Access mode</span>
                <select value={accessMode} onChange={(event) => setAccessMode(event.target.value as "auto" | "port" | "domain")} aria-label="Access mode">
                  <option value="auto">Auto — free port</option>
                  <option value="port">Port</option>
                  <option value="domain">Domain</option>
                </select>
              </label>
              {accessMode === "port" && (
                <label className="field">
                  <span>Port (8000–8999)</span>
                  <input type="number" min={8000} max={8999} value={accessPort} onChange={(event) => setAccessPort(event.target.value)} aria-label="Access port" />
                </label>
              )}
              {accessMode === "domain" && (
                <label className="field dep-access-domain">
                  <span>Domain</span>
                  <input value={accessDomain} placeholder="app.example.com" onChange={(event) => setAccessDomain(event.target.value)} aria-label="Access domain" />
                </label>
              )}
              <button type="button" className="dep-primary-btn" onClick={() => void exposeProjectAccess()} disabled={accessBusy}>
                {accessBusy ? <Spinner size={12} /> : <Icon name="globe" size={13} />}
                {projectAccess?.url ? "Update access" : accessMode === "domain" ? "Connect domain" : "Expose on port"}
              </button>
            </div>
            {projectAccess?.firewallNote && <p className="dep-quiet">{projectAccess.firewallNote}</p>}
            {projectAccess?.error && <p className="dep-inline-error">{projectAccess.error}</p>}
            {projectAccess?.vhostPath && <p className="dep-quiet mono">{projectAccess.vhostPath}</p>}
          </section>

          {originProject.stack === "docker" && (
            <section className="dep-card dep-docker-card">
              <div className="dep-card-head">
                <strong>Docker</strong>
                <span className={`dep-docker-pill ${dockerStatus?.running ? "ok" : dockerStatus?.available === false ? "error" : ""}`}>
                  <span /> {dockerStatus?.available === false ? "Unavailable" : dockerStatus?.running ? "Running" : dockerStatus ? "Stopped" : "Checking…"}
                </span>
              </div>
              <p className="dep-quiet">
                {dockerStatus?.message || "Checking container status…"}
                {dockerStatus?.port ? ` Internal app port: ${dockerStatus.port}.` : ""}
              </p>
              {dockerStatus?.containers && <pre className="dep-docker-containers">{dockerStatus.containers}</pre>}
              <div className="dep-inline-row">
                <button type="button" className="dep-chip-btn" onClick={() => void refreshDockerStatus(originProject.id)}>
                  <Icon name="refresh" size={12} /> Refresh status
                </button>
                <button type="button" className="dep-chip-btn" onClick={() => void showDockerLogs(originProject.id)}>
                  <Icon name="terminal" size={12} /> View logs
                </button>
                <button type="button" className="dep-chip-btn" onClick={() => void stopDocker(originProject.id)} disabled={dockerBusy === "stop" || !dockerStatus?.running}>
                  {dockerBusy === "stop" ? <Spinner size={11} /> : <Icon name="pause" size={12} />} Stop containers
                </button>
                <button type="button" className="dep-chip-btn danger" onClick={() => setDockerRemoveConfirm(originProject)} disabled={dockerBusy === "remove"}>
                  <Icon name="trash" size={12} /> Remove containers
                </button>
              </div>
            </section>
          )}

          {originProject.stack === "python" && (
            <section className="dep-card dep-docker-card dep-python-card">
              <div className="dep-card-head">
                <strong>Python runtime</strong>
                <span
                  className={`dep-docker-pill ${
                    pythonStatus?.running ? "ok" : pythonStatus?.available === false ? "error" : ""
                  }`}
                >
                  <span />{" "}
                  {pythonStatus?.status === "running"
                    ? "Running"
                    : pythonStatus?.status === "stopped"
                      ? "Stopped"
                      : pythonStatus
                        ? "Not deployed"
                        : "Checking…"}
                </span>
              </div>
              <p className="dep-quiet">
                {pythonStatus?.message ||
                  "Checking the Python service…"}
              </p>
              {pythonStatus?.configured && (
                <>
                  <div className="dep-python-meta">
                    <span>
                      <em>Engine</em>
                      <strong>{pythonEngineLabel(pythonStatus.engine)}</strong>
                    </span>
                    <span>
                      <em>App</em>
                      <strong className="mono">{pythonStatus.app}</strong>
                    </span>
                    <span>
                      <em>Listen</em>
                      <strong className="mono">
                        127.0.0.1:{pythonStatus.port} · {pythonStatus.workers || 1}w
                      </strong>
                    </span>
                    <span>
                      <em>Service</em>
                      <strong className="mono">{pythonStatus.serviceName}</strong>
                    </span>
                  </div>
                  {pythonStatus.command && <pre className="dep-docker-containers">{pythonStatus.command}</pre>}
                </>
              )}
              <div className="dep-inline-row">
                <button
                  type="button"
                  className="dep-chip-btn"
                  onClick={() => void refreshPythonStatus(originProject.id)}
                >
                  <Icon name="refresh" size={12} /> Refresh status
                </button>
                <button
                  type="button"
                  className="dep-chip-btn"
                  onClick={() => void showPythonLogs(originProject.id)}
                  disabled={!pythonStatus?.configured}
                >
                  <Icon name="terminal" size={12} /> View logs
                </button>
                {pythonStatus?.running ? (
                  <button
                    type="button"
                    className="dep-chip-btn"
                    onClick={() => void pythonAction(originProject.id, "stop")}
                    disabled={pythonBusy === "stop"}
                  >
                    {pythonBusy === "stop" ? <Spinner size={11} /> : <Icon name="pause" size={12} />} Stop
                  </button>
                ) : (
                  <button
                    type="button"
                    className="dep-chip-btn"
                    onClick={() => void pythonAction(originProject.id, "start")}
                    disabled={pythonBusy === "start" || !pythonStatus?.configured}
                  >
                    {pythonBusy === "start" ? <Spinner size={11} /> : <Icon name="play" size={12} />} Start
                  </button>
                )}
                <button
                  type="button"
                  className="dep-chip-btn"
                  onClick={() => void pythonAction(originProject.id, "restart")}
                  disabled={pythonBusy === "restart" || !pythonStatus?.configured}
                >
                  {pythonBusy === "restart" ? <Spinner size={11} /> : <Icon name="refresh" size={12} />} Restart
                </button>
              </div>
            </section>
          )}

          {originProject.stack === "python" && renderPreflightPanel(originProject)}

          <section className="dep-card">
            <div className="dep-card-head">
              <strong>Last deploy</strong>
            </div>
            {originProject.lastDeployment ? (
              <div className="dep-summary-row">
                <span className={`dep-status-badge ${statusTone(originProject.lastDeployment.status)}`}>
                  {statusLabel(originProject.lastDeployment.status)}
                </span>
                <span>{originProject.lastDeployment.message}</span>
                <span className="dep-quiet">
                  {formatWhen(originProject.lastDeployment.createdAt)} · {formatDuration(originProject.lastDeployment.durationMs)}
                </span>
                {originProject.lastDeployment.siteUrl && (
                  <button type="button" className="dep-chip-btn" onClick={() => openExternal(originProject.lastDeployment!.siteUrl)}>
                    Open site
                  </button>
                )}
              </div>
            ) : (
              <p className="dep-quiet">Not deployed yet.</p>
            )}
          </section>

          <section className="dep-card">
            <div className="dep-card-head">
              <strong>Recent deployments</strong>
            </div>
            {renderHistoryRows(history.slice(0, 5))}
          </section>
        </div>
      )}

      {view === "history" && originProject && (
        <div className="dep-project-page">
          <header className="dep-header compact">
            <div className="dep-flow-head-left">
              <button type="button" className="dep-icon-btn" onClick={() => void openProject(originProject.id, "project")} aria-label="Back to project">
                <Icon name="chevronRight" size={14} className="flip" />
              </button>
              <div>
                <h2>History · {originProject.name}</h2>
                <span className="dep-quiet">Newest first · local records</span>
              </div>
            </div>
            <div className="dep-header-actions">
              <button type="button" className="dep-primary-btn" onClick={() => void redeployProject(originProject.id)} disabled={busy === "redeploy"}>
                <Icon name="refresh" size={12} /> Deploy now
              </button>
            </div>
          </header>
          <section className="dep-card">
            {renderHistoryRows(history)}
          </section>
        </div>
      )}

      {view === "settings" && originProject && settingsFlow && (
        <div className="dep-project-page">
          <header className="dep-header compact">
            <div className="dep-flow-head-left">
              <button type="button" className="dep-icon-btn" onClick={() => void openProject(originProject.id, "project")} aria-label="Back to project">
                <Icon name="chevronRight" size={14} className="flip" />
              </button>
              <div>
                <h2>Project settings</h2>
                <span className="dep-quiet">{originProject.name}</span>
              </div>
            </div>
            <div className="dep-header-actions">
              <button
                type="button"
                className="dep-primary-btn"
                onClick={() => void saveSettings()}
                disabled={busy === "save-settings"}
              >
                {busy === "save-settings" ? <Spinner size={12} /> : <Icon name="save" size={12} />} Save changes
              </button>
            </div>
          </header>

          <div className="dep-settings-grid">
            <section className="dep-card">
              <div className="dep-card-head"><strong>Basics</strong></div>
              <div className="dep-row-fields">
                <label className="dep-field">
                  <span className="dep-field-label">Project name</span>
                  <input className="text-input" value={settingsFlow.name} onChange={(event) => updateSettingsFlow({ name: event.target.value })} />
                </label>
                <label className="dep-field">
                  <span className="dep-field-label">Source</span>
                  <input className="text-input mono" value={settingsFlow.source === "zip" ? settingsFlow.zipName || "Local zip" : `${settingsFlow.repository}@${settingsFlow.branch}`} readOnly />
                </label>
                <label className="dep-field">
                  <span className="dep-field-label">Stack</span>
                  <span className="dep-select-like">
                    <BrandIcon id={settingsFlow.stack} size={15} />
                    {stacks.find((item) => item.id === settingsFlow.stack)?.label ?? settingsFlow.stack}
                    <button type="button" className="dep-chip-btn" onClick={() => {
                      setFlow(flowFromProject(originProject));
                      setStepIndex(1);
                      setMaxStep(1);
                      setServicesTouched(true);
                      setView("flow");
                    }}>
                      Change
                    </button>
                  </span>
                </label>
                <label className="dep-field">
                  <span className="dep-field-label">Folder path / name</span>
                  <div className="dep-input-row">
                    <input className="text-input mono" value={settingsFlow.targetPath} onChange={(event) => updateSettingsFlow({ targetPath: event.target.value })} aria-label="Folder path" />
                    <input className="text-input mono" value={settingsFlow.rootFolder} onChange={(event) => updateSettingsFlow({ rootFolder: event.target.value })} aria-label="Folder name" />
                  </div>
                </label>
              </div>
            </section>

            <section className="dep-card">
              <div className="dep-card-head"><strong>Release</strong></div>
              <div className="dep-inline-row">
                <div className="dep-segmented">
                  <button type="button" className={`dep-segment ${settingsFlow.mode === "managed" ? "active" : ""}`} onClick={() => updateSettingsFlow({ mode: "managed" })}>Managed</button>
                  <button type="button" className={`dep-segment ${settingsFlow.mode === "simple" ? "active" : ""}`} onClick={() => updateSettingsFlow({ mode: "simple" })}>Simple</button>
                </div>
                {settingsFlow.mode === "managed" && (
                  <label className="dep-field inline">
                    <span className="dep-field-label">Releases kept</span>
                    <div className="dep-stepper">
                      <button type="button" onClick={() => updateSettingsFlow({ keepReleases: Math.max(1, settingsFlow.keepReleases - 1) })}>−</button>
                      <strong>{settingsFlow.keepReleases}</strong>
                      <button type="button" onClick={() => updateSettingsFlow({ keepReleases: Math.min(50, settingsFlow.keepReleases + 1) })}>+</button>
                    </div>
                  </label>
                )}
              </div>
            </section>

            <section className="dep-card wide">
              <div className="dep-card-head">
                <strong>Services</strong>
                <button type="button" className="dep-chip-btn" onClick={toggleSettingsServiceMode}>
                  Toggle service
                </button>
              </div>
              <div className="dep-settings-services">
                {serviceSpecs.map((spec) => {
                  const service = settingsFlow.services.find((item) => item.id === spec.id);
                  if (!service) return null;
                  return (
                    <div key={spec.id} className="dep-settings-service">
                      <span className="dep-selected-service-head">
                        <BrandIcon id={serviceIconId(service)} size={16} />
                        <strong>{spec.label}</strong>
                      </span>
                      {renderServiceConfig(service, "settings")}
                    </div>
                  );
                })}
                {!settingsFlow.services.length && (
                  <div className="dep-inline-row">
                    {serviceSpecs.map((spec) => (
                      <button
                        key={spec.id}
                        type="button"
                        className="dep-chip-btn"
                        onClick={() =>
                          updateSettingsFlow({
                            services: [
                              ...settingsFlow.services,
                              {
                                id: spec.id,
                                engine: defaultEngine(spec.id),
                                mode: "existing",
                                name: defaultServiceName(spec.id, settingsFlow.rootFolder || settingsFlow.name),
                              },
                            ],
                          })
                        }
                      >
                        <BrandIcon id={spec.id} size={13} /> {spec.label}
                      </button>
                    ))}
                  </div>
                )}
              </div>
            </section>

            <section className="dep-card wide">
              <div className="dep-card-head"><strong>Scripts</strong></div>
              <div className="dep-scripts-grid">
                <div className="dep-field">
                  <div className="dep-field-head">
                    <span className="dep-field-label">Before deploy</span>
                    {scriptSuggestion?.before && (
                      <button type="button" className="dep-chip-btn" onClick={() => updateSettingsFlow({ beforeScript: scriptSuggestion.before })}>
                        <Icon name="sparkle" size={11} /> Use suggested
                      </button>
                    )}
                  </div>
                  <CodeEditor value={settingsFlow.beforeScript} onChange={(value) => updateSettingsFlow({ beforeScript: value })} ariaLabel="Before deploy script" />
                </div>
                <div className="dep-field">
                  <div className="dep-field-head">
                    <span className="dep-field-label">After deploy</span>
                    {scriptSuggestion?.after && (
                      <button type="button" className="dep-chip-btn" onClick={() => updateSettingsFlow({ afterScript: scriptSuggestion.after })}>
                        <Icon name="sparkle" size={11} /> Use suggested
                      </button>
                    )}
                  </div>
                  <CodeEditor value={settingsFlow.afterScript} onChange={(value) => updateSettingsFlow({ afterScript: value })} ariaLabel="After deploy script" />
                </div>
              </div>
              <div className="dep-row-fields small">
                <label className="dep-field">
                  <span className="dep-field-label">Environment</span>
                  <input className="text-input mono" value={settingsFlow.environment} onChange={(event) => updateSettingsFlow({ environment: event.target.value })} />
                </label>
                <label className="dep-field">
                  <span className="dep-field-label">Timeout (seconds)</span>
                  <input className="text-input mono" type="number" value={settingsFlow.timeoutSecs} onChange={(event) => updateSettingsFlow({ timeoutSecs: Number(event.target.value) || 300 })} />
                </label>
              </div>
            </section>

            <section className="dep-card wide">
              <div className="dep-card-head"><strong>Checks &amp; alerts</strong></div>
              <label className="dep-field">
                <span className="dep-field-label">Health check URL <small>optional</small></span>
                <input className="text-input mono" value={settingsFlow.healthCheckUrl} onChange={(event) => updateSettingsFlow({ healthCheckUrl: event.target.value })} spellCheck={false} />
              </label>
              {healthUrlError(settingsFlow.healthCheckUrl) && (
                <p className="dep-inline-error">{healthUrlError(settingsFlow.healthCheckUrl)}</p>
              )}
              <div className="dep-inline-row">
                <label className="dep-check">
                  <input type="checkbox" checked={settingsFlow.notifyFailure} onChange={(event) => updateSettingsFlow({ notifyFailure: event.target.checked })} />
                  <span>Tell me if a deployment fails</span>
                </label>
                <label className="dep-check">
                  <input type="checkbox" checked={settingsFlow.autoDeploy} onChange={(event) => updateSettingsFlow({ autoDeploy: event.target.checked })} />
                  <span>Auto-deploy on push</span>
                </label>
              </div>
            </section>

            <section className="dep-card wide">
              <div className="dep-card-head">
                <strong>GitHub</strong>
                <div className="dep-inline-row">
                  {renderGitHubConnection()}
                  <button
                    type="button"
                    className="dep-chip-btn"
                    onClick={() => void loadTemplate(settingsFlow.template, true)}
                    disabled={busy === "template" || settingsFlow.source !== "github"}
                  >
                    {busy === "template" ? <Spinner size={11} /> : <Icon name="code" size={12} />} View workflow template
                  </button>
                </div>
              </div>
              {settingsFlow.private && settingsFlow.repository && renderPrivateKeyPanel(settingsFlow.repository, (ok) => updateSettingsFlow({ privateTestOk: ok }), true)}
              {settingsTemplatePeek && renderTemplatePeek(settingsTemplatePeek)}
            </section>

            <section className="dep-card wide danger-zone">
              <div className="dep-card-head"><strong>Danger zone</strong></div>
              <p className="dep-quiet">Delete this deploy project from Decora. Server files are kept unless you choose to delete them too.</p>
              <div className="dep-inline-row">
                <button type="button" className="dep-chip-btn danger" onClick={() => { setDeleteServerFiles(false); setDeleteConfirm(originProject); }}>
                  Delete deploy project
                </button>
              </div>
            </section>
          </div>
        </div>
      )}

      {view === "deploying" && currentJob && renderDeploying()}

      {rollbackTarget && (
        <ConfirmDialog
          title={`Go back to ${rollbackTarget.record.release}?`}
          message={
            <p>
              Switch the live version to <span className="mono">{rollbackTarget.record.release}</span>{" "}
              from {formatDateTime(rollbackTarget.record.createdAt)}? The current version stays available.
            </p>
          }
          confirmLabel="Go back"
          onConfirm={() => void confirmRollback()}
          onClose={() => setRollbackTarget(null)}
        />
      )}

      {deleteConfirm && (
        <ConfirmDialog
          title={`Delete ${deleteConfirm.name}?`}
          message={
            <div className="dep-danger-confirm">
              <p>This removes the deploy project from Decora. Existing deployments on the server stay live.</p>
              <label className="dep-check">
                <input type="checkbox" checked={deleteServerFiles} onChange={(event) => setDeleteServerFiles(event.target.checked)} />
                <span>Also delete the app files on the server (separate choice, cannot be undone)</span>
              </label>
            </div>
          }
          confirmLabel="Delete project"
          danger
          onConfirm={() => void deleteProject()}
          onClose={() => { setDeleteConfirm(null); setDeleteServerFiles(false); }}
        />
      )}

      {dockerLogsOpen && (
        <Modal
          title={`Docker logs — ${originProject?.name || "project"}`}
          onClose={() => setDockerLogsOpen(false)}
          wide
          footer={
            <button type="button" className="btn secondary" onClick={() => setDockerLogsOpen(false)}>
              Close
            </button>
          }
        >
          <pre className="dep-docker-logs">{dockerLogs || "No logs yet."}</pre>
        </Modal>
      )}

      {pythonLogsOpen && (
        <Modal
          title={`Python service logs — ${originProject?.name || "project"}`}
          onClose={() => setPythonLogsOpen(false)}
          wide
          footer={
            <>
              <button type="button" className="btn secondary" onClick={() => setPythonLogsOpen(false)}>
                Close
              </button>
              {originProject?.id && (
                <button
                  type="button"
                  className="btn secondary"
                  onClick={() => void showPythonLogs(originProject.id)}
                >
                  <Icon name="refresh" size={13} /> Refresh
                </button>
              )}
            </>
          }
        >
          <pre className="dep-docker-logs">{pythonLogs || "No logs yet."}</pre>
        </Modal>
      )}

      {dockerRemoveConfirm && (
        <ConfirmDialog
          title="Remove Docker containers?"
          message={
            <p>
              Stop and remove the containers for <strong>{dockerRemoveConfirm.name}</strong>? Named volumes and deployed files stay; you can deploy again to recreate them.
            </p>
          }
          confirmLabel="Remove containers"
          danger
          onConfirm={() => void removeDocker(dockerRemoveConfirm.id)}
          onClose={() => setDockerRemoveConfirm(null)}
        />
      )}

      {historyLog && (
        <Modal
          title={`Deploy log — ${historyLog.rootFolder}`}
          onClose={() => setHistoryLog(null)}
          wide
          footer={
            <button type="button" className="btn secondary" onClick={() => setHistoryLog(null)}>
              Close
            </button>
          }
        >
          <div className="dep-log-modal">
            <pre>{historyLog.output || "No log recorded."}</pre>
          </div>
        </Modal>
      )}
    </div>
  );
}

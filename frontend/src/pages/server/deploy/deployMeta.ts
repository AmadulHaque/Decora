import type {
  DeployProject,
  DeployRepoScan,
  DeployServiceConfig,
  DeployServiceSpec,
  DeployZipScan,
} from "../../../lib/types";

export type StageId =
  | "source"
  | "stack"
  | "services"
  | "folder"
  | "scripts"
  | "checks"
  | "templates"
  | "review";

export interface StageDef {
  id: StageId;
  label: string;
  question: string;
}

export const STAGES: StageDef[] = [
  { id: "source", label: "Source", question: "What project will you deploy?" },
  { id: "stack", label: "Stack", question: "Which stack is this project?" },
  { id: "services", label: "Services", question: "What services does this project need?" },
  { id: "folder", label: "Folder", question: "How should it be deployed, and into which folder?" },
  { id: "scripts", label: "Scripts", question: "Any commands to run before or after deploy?" },
  { id: "checks", label: "Checks", question: "After deploy, should Decora check the site is up?" },
  { id: "templates", label: "GitHub", question: "Want GitHub to deploy automatically on every push?" },
  { id: "review", label: "Review", question: "Review your deployment" },
];

export interface ServiceDraft extends DeployServiceConfig {
  label?: string;
  suggested?: boolean;
  status?: string;
  statusMessage?: string;
  installed?: boolean;
  existing?: boolean;
  active?: boolean;
}

export interface FlowValues {
  id: string;
  serverId: string;
  name: string;
  source: "" | "github" | "zip";
  stack: string;
  repository: string;
  branch: string;
  zipPath: string;
  zipName: string;
  zipSize: number;
  private: boolean;
  mode: "managed" | "simple";
  targetPath: string;
  rootFolder: string;
  beforeScript: string;
  afterScript: string;
  healthCheckUrl: string;
  keepReleases: number;
  environment: string;
  timeoutSecs: number;
  services: ServiceDraft[];
  template: "manual" | "push" | "tag";
  autoDeploy: boolean;
  notifyFailure: boolean;
  detectedStack?: string;
  detectedSignals?: string[];
  pythonFramework?: string;
  pythonServer?: string;
  pythonApp?: string;
  pythonStartCommand?: string;
  pythonDependency?: string;
  zipScan?: DeployZipScan | null;
  repoScan?: DeployRepoScan | null;
  privateTestOk?: boolean;
}

export function emptyFlow(serverId: string): FlowValues {
  let lastSource: "" | "github" | "zip" = "";
  try {
    const value = localStorage.getItem("decora.deploy.lastSource");
    if (value === "github" || value === "zip") lastSource = value;
  } catch {
    /* ignore */
  }
  return {
    id: "",
    serverId,
    name: "",
    source: lastSource,
    stack: "",
    repository: "",
    branch: "main",
    zipPath: "",
    zipName: "",
    zipSize: 0,
    private: false,
    mode: "managed",
    targetPath: "/var/www",
    rootFolder: "",
    beforeScript: "",
    afterScript: "",
    healthCheckUrl: "",
    keepReleases: 5,
    environment: "production",
    timeoutSecs: 300,
    services: [],
    template: "manual",
    autoDeploy: false,
    notifyFailure: true,
    privateTestOk: false,
  };
}

export function flowFromProject(project: DeployProject): FlowValues {
  return {
    id: project.id,
    serverId: project.serverId,
    name: project.name,
    source: project.source === "zip" ? "zip" : "github",
    stack: project.stack,
    repository: project.repository,
    branch: project.branch || "main",
    zipPath: project.zipPath,
    zipName: project.zipName,
    zipSize: project.zipSize,
    private: project.private,
    mode: project.mode === "simple" ? "simple" : "managed",
    targetPath: project.targetPath,
    rootFolder: project.rootFolder,
    beforeScript: project.beforeScript,
    afterScript: project.afterScript,
    healthCheckUrl: project.healthCheckUrl,
    keepReleases: project.keepReleases || 5,
    environment: project.environment || "production",
    timeoutSecs: project.timeoutSecs || 300,
    services: (project.services ?? []).map((svc) => ({ ...svc })),
    template:
      project.template === "push" || project.template === "tag" ? project.template : "manual",
    autoDeploy: project.autoDeploy,
    notifyFailure: project.notifyFailure,
  };
}

export function projectFromFlow(flow: FlowValues): DeployProject {
  return {
    id: flow.id,
    serverId: flow.serverId,
    name: flow.name.trim(),
    source: flow.source,
    stack: flow.stack,
    repository: flow.repository.trim(),
    branch: flow.branch.trim() || "main",
    zipPath: flow.zipPath,
    zipName: flow.zipName,
    zipSize: flow.zipSize,
    private: flow.private,
    mode: flow.mode,
    targetPath: flow.targetPath.trim(),
    rootFolder: flow.rootFolder.trim(),
    beforeScript: flow.beforeScript,
    afterScript: flow.afterScript,
    healthCheckUrl: flow.healthCheckUrl.trim(),
    keepReleases: flow.keepReleases,
    environment: flow.environment.trim() || "production",
    timeoutSecs: flow.timeoutSecs || 300,
    services: flow.services.map((svc) => ({
      id: svc.id,
      engine: svc.engine,
      mode: svc.mode || "existing",
      name: svc.name,
      domain: svc.domain,
      confirmed: svc.confirmed,
    })),
    template: flow.template,
    autoDeploy: flow.autoDeploy,
    notifyFailure: flow.notifyFailure,
    createdAt: "",
    updatedAt: "",
  };
}

export const SERVICE_ICON_DEFAULTS: Record<string, string> = {
  mysql: "mysql",
  postgresql: "postgresql",
  mongodb: "mongodb",
  sqlite: "sqlite",
  redis: "redis",
  storage: "storage",
  nginx: "nginx",
  queue: "queue",
  scheduler: "scheduler",
};

export function serviceIconId(service: ServiceDraft): string {
  if (service.id === "database" && service.engine) return service.engine;
  return service.id;
}

export function serviceLabel(service: ServiceDraft, specs: DeployServiceSpec[]): string {
  const spec = specs.find((item) => item.id === service.id);
  const base = spec?.label ?? SERVICE_LABEL_FALLBACK[service.id] ?? service.id;
  if (service.id === "database" && service.engine) {
    const engine = spec?.engines.find((item) => item.id === service.engine)?.label;
    return engine ? `${base} · ${engine}` : base;
  }
  return base;
}

const SERVICE_LABEL_FALLBACK: Record<string, string> = {
  database: "Database",
  redis: "Redis",
  storage: "Storage",
  nginx: "Web server",
  queue: "Queue worker",
  scheduler: "Scheduler",
};

export function serviceDescription(id: string, specs: DeployServiceSpec[]): string {
  return (
    specs.find((item) => item.id === id)?.description ??
    SERVICE_DESCRIPTION_FALLBACK[id] ??
    ""
  );
}

const SERVICE_DESCRIPTION_FALLBACK: Record<string, string> = {
  database: "Give the app its own database and user.",
  redis: "Cache, sessions and queues on this server.",
  storage: "Shared storage folder that survives every release.",
  nginx: "Nginx site and reverse proxy for the app.",
  queue: "Background jobs for the app.",
  scheduler: "Scheduled tasks every minute.",
};

interface StackServiceSuggestion {
  id: string;
  engine?: string;
}

const STACK_SUGGESTIONS: Record<string, StackServiceSuggestion[]> = {
  laravel: [
    { id: "database", engine: "mysql" },
    { id: "redis" },
    { id: "storage", engine: "shared" },
    { id: "nginx", engine: "nginx" },
    { id: "queue" },
    { id: "scheduler" },
  ],
  nextjs: [{ id: "nginx", engine: "nginx" }],
  wordpress: [
    { id: "database", engine: "mysql" },
    { id: "nginx", engine: "nginx" },
    { id: "storage", engine: "shared" },
  ],
  go: [{ id: "nginx", engine: "nginx" }],
  rust: [{ id: "nginx", engine: "nginx" }],
  rails: [
    { id: "database", engine: "postgresql" },
    { id: "redis" },
    { id: "nginx", engine: "nginx" },
    { id: "storage", engine: "shared" },
    { id: "queue" },
    { id: "scheduler" },
  ],
  spring: [{ id: "nginx", engine: "nginx" }],
  dotnet: [{ id: "nginx", engine: "nginx" }],
  node: [{ id: "nginx", engine: "nginx" }],
  python: [],
  php: [{ id: "nginx", engine: "nginx" }],
  static: [{ id: "nginx", engine: "nginx" }],
  docker: [],
};

export const ALL_SERVICE_IDS = ["database", "redis", "storage", "nginx", "queue", "scheduler"];

export function suggestedServices(stack: string, specs: DeployServiceSpec[], rootName: string): ServiceDraft[] {
  const list = STACK_SUGGESTIONS[stack] ?? [];
  return list.map((item) => ({
    id: item.id,
    engine: item.engine ?? defaultEngine(item.id),
    mode: "existing",
    name: defaultServiceName(item.id, rootName),
    label: specs.find((spec) => spec.id === item.id)?.label ?? SERVICE_LABEL_FALLBACK[item.id],
    suggested: true,
    confirmed: false,
  }));
}

export function defaultEngine(id: string): string {
  switch (id) {
    case "database":
      return "mysql";
    case "storage":
      return "shared";
    case "nginx":
      return "nginx";
    default:
      return "";
  }
}

export function defaultServiceName(id: string, rootName: string): string {
  const slug = slugify(rootName || "app");
  switch (id) {
    case "database":
      return slug;
    case "redis":
      return slug;
    case "storage":
      return slug;
    default:
      return "";
  }
}

export function slugify(value: string): string {
  const out = value
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 64)
    .replace(/-+$/g, "");
  return out || "app";
}

export function normalizeRepo(value: string): string {
  return value
    .trim()
    .replace(/^https?:\/\/github\.com\//, "")
    .replace(/^git@github\.com:/, "")
    .replace(/\.git$/, "")
    .replace(/^\/+|\/+$/g, "");
}

export const REPO_PATTERN = /^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/;
export const BRANCH_PATTERN = /^[A-Za-z0-9._/-]{1,100}$/;
export const TARGET_PATH_PATTERN = /^\/[A-Za-z0-9._/@+-]*$/;
export const ROOT_FOLDER_PATTERN = /^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/;

export function healthUrlError(value: string): string {
  const raw = value.trim();
  if (!raw) return "";
  try {
    const parsed = new URL(raw);
    if ((parsed.protocol !== "http:" && parsed.protocol !== "https:") || !parsed.host) {
      return "Enter a URL starting with http:// or https://";
    }
    return "";
  } catch {
    return "Enter a URL starting with http:// or https://";
  }
}

export function folderError(targetPath: string, rootFolder: string): string {
  const target = targetPath.trim();
  if (!target || !target.startsWith("/") || !TARGET_PATH_PATTERN.test(target) || target.includes("..")) {
    return "Folder path must be an absolute path, like /var/www";
  }
  if (target === "/") return "Folder path cannot be the server root";
  if (!rootFolder.trim() || !ROOT_FOLDER_PATTERN.test(rootFolder.trim())) {
    return "Folder name must be one name without slashes";
  }
  return "";
}

export interface TemplateChoice {
  id: "push" | "tag" | "manual";
  label: string;
  description: string;
}

export const TEMPLATE_CHOICES: TemplateChoice[] = [
  {
    id: "push",
    label: "Deploy on push",
    description: "Run the workflow on every push to the chosen branch.",
  },
  {
    id: "tag",
    label: "Deploy on tag",
    description: "Run the workflow when a version tag like v1.0.0 is pushed.",
  },
  {
    id: "manual",
    label: "Manual only",
    description: "Keep the template ready and start deploys from Decora.",
  },
];

export function serviceStatusLabel(service: ServiceDraft): string {
  if (service.mode === "skip") return "Skipped";
  if (service.status === "ready") return service.existing ? "Existing · ready" : "Ready";
  if (service.status === "needs_setup") {
    return service.mode === "create" && service.confirmed ? "Will be created" : "Needs setup";
  }
  if (service.status === "missing") return "Missing";
  return "Needs setup";
}

export function serviceStatusTone(service: ServiceDraft): "ready" | "warn" | "error" | "off" {
  if (service.mode === "skip") return "off";
  if (service.status === "ready") return "ready";
  if (service.status === "needs_setup") {
    return service.mode === "create" && service.confirmed ? "ready" : "warn";
  }
  return "error";
}

export function serviceReadyForNext(service: ServiceDraft): boolean {
  if (!service.id) return true;
  if (service.mode === "skip") return true;
  if (service.status === "ready") return true;
  if (service.mode === "create" && service.confirmed) {
    return Boolean(service.name?.trim());
  }
  return false;
}

export function formatDuration(ms: number): string {
  if (!ms || ms < 0) return "0s";
  const total = Math.round(ms / 1000);
  if (total < 60) return `${total}s`;
  const minutes = Math.floor(total / 60);
  const seconds = total % 60;
  return seconds ? `${minutes}m ${seconds}s` : `${minutes}m`;
}

export function formatWhen(value: string): string {
  if (!value) return "Never";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  const diff = Date.now() - date.getTime();
  if (diff < 60_000) return "just now";
  if (diff < 3_600_000) return `${Math.max(1, Math.round(diff / 60_000))}m ago`;
  if (diff < 86_400_000) return `${Math.round(diff / 3_600_000)}h ago`;
  if (diff < 7 * 86_400_000) return `${Math.round(diff / 86_400_000)}d ago`;
  return date.toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

export function formatDateTime(value: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

export function formatBytes(size: number): string {
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / (1024 * 1024)).toFixed(1)} MB`;
}

export function statusLabel(status: string): string {
  switch (status) {
    case "success":
      return "Success";
    case "failed":
      return "Failed";
    case "running":
      return "Deploying";
    case "interrupted":
      return "Interrupted";
    case "rolled_back":
      return "Rolled back";
    default:
      return status || "Never deployed";
  }
}

export function statusTone(status: string): "ok" | "error" | "warn" | "off" {
  switch (status) {
    case "success":
      return "ok";
    case "failed":
      return "error";
    case "running":
      return "warn";
    case "interrupted":
      return "error";
    case "rolled_back":
      return "warn";
    default:
      return "off";
  }
}

export function deployServiceConfig(service: ServiceDraft): DeployServiceConfig {
  return {
    id: service.id,
    engine: service.engine,
    mode: service.mode || "existing",
    name: service.name?.trim(),
    domain: service.domain?.trim(),
    confirmed: Boolean(service.confirmed),
  };
}

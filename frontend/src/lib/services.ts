import type { ShellTab, TabKind } from "./types";
import { APP_EDITION, type Edition } from "./edition";

export type ServiceId = "finance" | "servers" | "databases" | "domains" | "backups" | "notes";

export interface ServiceMeta {
  id: ServiceId;
  label: string;
  icon: string;
  description: string;
}

const ALL_SERVICE_IDS: ServiceId[] = [
  "finance",
  "servers",
  "databases",
  "domains",
  "backups",
  "notes",
];

export function servicesForEdition(edition: Edition): ServiceId[] {
  return edition === "public"
    ? ALL_SERVICE_IDS.filter((id) => id !== "finance")
    : [...ALL_SERVICE_IDS];
}

export const ALL_SERVICES: ServiceId[] = servicesForEdition(APP_EDITION);

const ALL_SERVICE_META: ServiceMeta[] = [
  {
    id: "finance",
    label: "Finance",
    icon: "wallet",
    description: "Accounts, transactions, budgets, bills, goals and reports.",
  },
  {
    id: "servers",
    label: "Servers",
    icon: "server",
    description: "SSH connections, terminals, files and server status.",
  },
  {
    id: "databases",
    label: "Databases",
    icon: "database",
    description: "PostgreSQL, MySQL and SQLite workspaces.",
  },
  {
    id: "domains",
    label: "Domains",
    icon: "globe",
    description: "Domain, SSL and DNS expiry tracking.",
  },
  {
    id: "backups",
    label: "Backups",
    icon: "shield",
    description: "Server and database backup jobs, history and restore.",
  },
  {
    id: "notes",
    label: "Notes",
    icon: "notes",
    description: "Local markdown pages, runbooks and ideas.",
  },
];

export function serviceMetaForEdition(edition: Edition): ServiceMeta[] {
  const allowed = servicesForEdition(edition);
  return ALL_SERVICE_META.filter((meta) => allowed.includes(meta.id));
}

export const SERVICE_META: ServiceMeta[] = serviceMetaForEdition(APP_EDITION);

export function parseEnabledServices(raw?: string): ServiceId[] {
  if (!raw) return [...ALL_SERVICES];
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) return [...ALL_SERVICES];
    const out: ServiceId[] = [];
    for (const id of ALL_SERVICES) {
      if (parsed.includes(id)) out.push(id);
    }
    return out;
  } catch {
    return [...ALL_SERVICES];
  }
}

export function serializeEnabledServices(services: ServiceId[]): string {
  return JSON.stringify(ALL_SERVICES.filter((id) => services.includes(id)));
}

export function serviceForTab(kind: TabKind): ServiceId | null {
  switch (kind) {
    case "finance":
      return "finance";
    case "server":
      return "servers";
    case "database":
      return "databases";
    case "domains":
      return "domains";
    case "backups":
      return "backups";
    case "notes":
      return "notes";
    default:
      return null;
  }
}

export function tabIsEnabled(tab: ShellTab, enabled: ServiceId[]): boolean {
  const service = serviceForTab(tab.kind);
  return service === null || enabled.includes(service);
}

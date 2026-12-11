import type { ShellTab, TabKind } from "./types";

export type ServiceId = "finance" | "servers" | "databases" | "notes";

export interface ServiceMeta {
  id: ServiceId;
  label: string;
  icon: string;
  description: string;
}

export const ALL_SERVICES: ServiceId[] = ["finance", "servers", "databases", "notes"];

export const SERVICE_META: ServiceMeta[] = [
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
    id: "notes",
    label: "Notes",
    icon: "notes",
    description: "Local markdown pages, runbooks and ideas.",
  },
];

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

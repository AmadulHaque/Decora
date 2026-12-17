import type { DomainAutoRenew } from "./types";

export interface DomainNameValidation {
  normalized: string;
  valid: boolean;
  error: string;
}

const DOMAIN_LABEL = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

export function validateDomainName(raw: string): DomainNameValidation {
  const trimmed = raw.trim();
  if (!trimmed) {
    return { normalized: "", valid: false, error: "Enter a domain name." };
  }
  if (/[\s/\\:?#@]/.test(trimmed)) {
    return {
      normalized: trimmed.toLowerCase(),
      valid: false,
      error: "Enter a domain like example.com.",
    };
  }
  const lower = trimmed.replace(/\.+$/, "").toLowerCase();
  if (!lower) {
    return { normalized: "", valid: false, error: "Enter a domain name." };
  }
  let host = lower;
  if (!/^[a-z0-9.-]+$/.test(lower)) {
    try {
      host = new URL(`http://${lower}`).hostname.toLowerCase();
    } catch {
      return {
        normalized: lower,
        valid: false,
        error: "Enter a domain like example.com.",
      };
    }
  }
  host = host.replace(/\.+$/, "");
  if (!host || host.length > 253) {
    return {
      normalized: host,
      valid: false,
      error: "Enter a domain like example.com.",
    };
  }
  const labels = host.split(".");
  if (labels.length < 2 || labels[labels.length - 1].length < 2) {
    return {
      normalized: host,
      valid: false,
      error: "Enter a domain like example.com.",
    };
  }
  for (const label of labels) {
    if (!DOMAIN_LABEL.test(label)) {
      return {
        normalized: host,
        valid: false,
        error: "Enter a domain like example.com.",
      };
    }
  }
  return { normalized: host, valid: true, error: "" };
}

export function expiryStatusForDays(days?: number): string {
  if (days === undefined || days === null) return "unknown";
  if (days < 0) return "expired";
  if (days <= 7) return "critical";
  if (days <= 30) return "soon";
  return "safe";
}

export function expiryDaysText(days?: number, prefix = "Expires"): string {
  if (days === undefined || days === null) return "No expiry date";
  if (days < 0) {
    const ago = -days;
    return `Expired ${ago} ${ago === 1 ? "day" : "days"} ago`;
  }
  if (days === 0) return "Expires today";
  if (days === 1) return "Expires tomorrow";
  const verb = prefix === "SSL expires" ? "SSL expires" : prefix;
  return `${verb} in ${days} days`;
}

export function expiryTone(status?: string): "ok" | "warn" | "danger" | "muted" {
  switch (status) {
    case "safe":
      return "ok";
    case "soon":
      return "warn";
    case "critical":
    case "expired":
    case "problem":
      return "danger";
    default:
      return "muted";
  }
}

export function expiryStatusLabel(status?: string): string {
  switch (status) {
    case "safe":
      return "Safe";
    case "soon":
      return "Expiring soon";
    case "critical":
      return "Expires soon";
    case "expired":
      return "Expired";
    case "problem":
      return "Certificate problem";
    default:
      return "No expiry date";
  }
}

const MONTHS = [
  "Jan", "Feb", "Mar", "Apr", "May", "Jun",
  "Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
];

export function formatDateOnly(value?: string): string {
  if (!value) return "—";
  const datePart = value.slice(0, 10);
  const parts = datePart.split("-");
  if (parts.length !== 3) return value;
  const year = Number(parts[0]);
  const month = Number(parts[1]);
  const day = Number(parts[2]);
  if (!year || month < 1 || month > 12 || !day) return value;
  return `${String(day).padStart(2, "0")} ${MONTHS[month - 1]} ${year}`;
}

export function formatCheckedAt(value?: string): string {
  if (!value) return "Never";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString(undefined, {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function formatCheckedDate(value?: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleDateString(undefined, {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

export function autoRenewLabel(value: DomainAutoRenew | string): string {
  switch (value) {
    case "on":
      return "Auto-renew on";
    case "off":
      return "Auto-renew off";
    default:
      return "Auto-renew unknown";
  }
}

export function autoRenewShort(value: DomainAutoRenew | string): string {
  switch (value) {
    case "on":
      return "On";
    case "off":
      return "Off";
    default:
      return "Unknown";
  }
}

export function progressPercent(done: number, total: number): number {
  if (total <= 0) return 0;
  return Math.max(0, Math.min(100, Math.round((done / total) * 100)));
}

export function jobLabel(job: { kind: string; done: number; total: number }): string {
  if (job.kind === "import") {
    return `${job.done} / ${job.total}`;
  }
  return `${job.done} / ${job.total} checked`;
}

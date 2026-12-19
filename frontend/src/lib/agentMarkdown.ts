export function unescapeLiteralEscapes(value: string): string {
  return value
    .replace(/\\r\\n/g, "\n")
    .replace(/\\n/g, "\n")
    .replace(/\\t/g, "\t");
}

export function prettyJSON(value: string): string {
  const raw = (value || "").trim();
  if (!raw) return "";
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return unescapeLiteralEscapes(raw);
  }
}

function humanizeKey(key: string): string {
  const trimmed = key.trim();
  if (!trimmed) return "Value";
  const spaced = trimmed
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/[_.-]+/g, " ");
  return spaced
    .split(/\s+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1).toLowerCase())
    .join(" ");
}

function tableCell(value: string): string {
  const clean = value
    .replace(/\r\n/g, "\n")
    .replace(/\n/g, " ")
    .replace(/\|/g, "·")
    .replace(/\s+/g, " ")
    .trim();
  if (!clean) return "—";
  return clean.length > 130 ? `${clean.slice(0, 130)}…` : clean;
}

function fencedCode(lang: string, body: string): string {
  const fence = body.includes("```") ? "````" : "```";
  const trimmed = body.replace(/\n+$/, "");
  return `${fence}${lang || "text"}\n${trimmed}\n${fence}`;
}

function collectResult(
  prefix: string,
  value: unknown,
  rows: [string, string][],
  blocks: { title: string; body: string; lang: string }[],
): void {
  const label = humanizeKey(prefix);
  if (Array.isArray(value)) {
    if (value.length === 0) {
      rows.push([label, "None"]);
      return;
    }
    const scalar = value.every((item) => item === null || ["string", "number", "boolean"].includes(typeof item));
    if (scalar) {
      rows.push([label, value.map((item) => tableCell(String(item))).join(", ")]);
      return;
    }
    blocks.push({ title: label, body: JSON.stringify(value, null, 2), lang: "json" });
    return;
  }
  if (value && typeof value === "object") {
    for (const key of Object.keys(value as Record<string, unknown>).sort()) {
      collectResult(prefix ? `${prefix} ${key}` : key, (value as Record<string, unknown>)[key], rows, blocks);
    }
    return;
  }
  if (typeof value === "string") {
    const text = unescapeLiteralEscapes(value);
    if (text.includes("\n") || text.length > 100) {
      blocks.push({ title: label, body: text, lang: "text" });
      return;
    }
    rows.push([label, tableCell(text)]);
    return;
  }
  if (typeof value === "boolean") {
    rows.push([label, value ? "Yes" : "No"]);
    return;
  }
  if (value === null || value === undefined) {
    rows.push([label, "—"]);
    return;
  }
  rows.push([label, tableCell(String(value))]);
}

export function actionResultMarkdown(action: {
  title: string;
  module: string;
  moduleLabel?: string;
  status: string;
  result?: string;
  error?: string;
  healthStatus?: string;
}): string {
  const title = action.title.replace(/\|/g, " ").replace(/\s+/g, " ").trim() || "Server action";
  const heading =
    action.status === "failed"
      ? `### Action failed — ${title}`
      : action.status === "rolled_back"
        ? `### Action rolled back — ${title}`
        : `### Action completed — ${title}`;
  const statusLabel =
    action.status === "succeeded"
      ? "Completed"
      : action.status === "failed"
        ? "Failed"
        : action.status === "rolled_back"
          ? "Rolled back"
          : action.status.replace(/_/g, " ");
  const lines: string[] = [
    heading,
    "",
    "| Check | Detail |",
    "| --- | --- |",
    `| Module | ${tableCell(action.moduleLabel || action.module)} |`,
    `| Status | **${tableCell(statusLabel)}** |`,
  ];
  if (action.healthStatus) {
    lines.push(`| Health check | ${tableCell(unescapeLiteralEscapes(action.healthStatus))} |`);
  }
  lines.push("");

  if (action.error) {
    lines.push(`**What went wrong**`, "", `> ${tableCell(unescapeLiteralEscapes(action.error))}`, "");
    if (action.error.includes("\n") || action.error.includes("\\n")) {
      lines.push(fencedCode("text", unescapeLiteralEscapes(action.error)), "");
    }
  }

  const rows: [string, string][] = [];
  const blocks: { title: string; body: string; lang: string }[] = [];
  const raw = (action.result || "").trim();
  if (raw) {
    try {
      const decoded = JSON.parse(raw);
      collectResult("", decoded, rows, blocks);
    } catch {
      blocks.push({ title: "Output", body: unescapeLiteralEscapes(raw), lang: "text" });
    }
  }
  if (rows.length > 0) {
    lines.push("| Field | Value |", "| --- | --- |");
    for (const [label, value] of rows) {
      lines.push(`| ${tableCell(label)} | ${tableCell(value)} |`);
    }
    lines.push("");
  }
  for (const block of blocks) {
    lines.push(`#### ${block.title}`, "", fencedCode(block.lang, block.body), "");
  }
  if (!action.error && !raw && rows.length === 0 && blocks.length === 0) {
    lines.push("The action finished and the server reported no additional details.", "");
  }
  return lines.join("\n").trim();
}

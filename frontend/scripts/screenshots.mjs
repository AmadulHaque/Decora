// Visual verification harness: serves the built frontend and drives it with
// an injected in-memory backend, capturing every screen in light and dark.
// Usage: node scripts/screenshots.mjs [phase] [--only=name]
import { createServer } from "node:http";
import { readFile } from "node:fs/promises";
import { mkdirSync, existsSync } from "node:fs";
import { extname, join, resolve } from "node:path";
import { chromium } from "playwright";

const ROOT = resolve(import.meta.dirname, "..");
const DIST = join(ROOT, "dist");
const OUT_ROOT = resolve(ROOT, "..", "docs", "screenshots");
const PHASE = process.argv[2] || "phase1";
const ONLY = (process.argv.find((a) => a.startsWith("--only=")) || "").slice(7);
const ONLY_SHOTS = (process.env.ONLY_SHOTS || "").split(",").filter(Boolean);
const BRAND_NAME = process.env.BRAND_NAME || "Decora";
const EDITION = process.env.EDITION === "public" ? "public" : "personal";
const RENAME_SHOTS = process.env.RENAME_SHOTS === "1";
const DEPLOY_SHOTS = process.env.DEPLOY_SHOTS === "1";
const PYTHON_SHOTS = process.env.PYTHON_SHOTS === "1";
const DOCKER_SHOTS = process.env.DOCKER_SHOTS === "1";
const RUNTIMES_SHOTS = process.env.RUNTIMES_SHOTS === "1";
const CRON_SHOTS = process.env.CRON_SHOTS === "1";
const PROCESSES_SHOTS = process.env.PROCESSES_SHOTS === "1";
const USERS_SHOTS = process.env.USERS_SHOTS === "1";
const FIREWALL_SHOTS = process.env.FIREWALL_SHOTS === "1";
const DESIGN_SHOTS = process.env.DESIGN_SHOTS === "1";
const DOCS_SHOTS = process.env.DOCS_SHOTS === "1";
const BACKUPS_SHOTS = process.env.BACKUPS_SHOTS === "1";
const DATABASES_SHOTS = process.env.DATABASES_SHOTS === "1";
const AGENT_SHOTS = process.env.AGENT_SHOTS === "1";
const OVERVIEW_SHOTS = process.env.OVERVIEW_SHOTS === "1";
const CHAT_ADVANCED_SHOTS = process.env.CHAT_ADVANCED_SHOTS === "1";
const NOTES_FIX_SHOTS = process.env.NOTES_FIX_SHOTS === "1";
const DATABASES_FIX_SHOTS = process.env.DATABASES_FIX_SHOTS === "1";
const STOP_AFTER_HOME = process.env.STOP_AFTER_HOME === "1";
const OUT = DOCS_SHOTS
  ? resolve(ROOT, "..", "docs", "assets", "screenshots")
  : join(OUT_ROOT, PHASE);
if (DOCS_SHOTS) mkdirSync(OUT, { recursive: true });
const PORT = 4173;
const [VIEW_W, VIEW_H] = (process.env.VIEWPORT || "1440x900")
  .split("x")
  .map((n) => Number(n) || 0);

const MIME = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".json": "application/json",
  ".woff2": "font/woff2",
};

if (!existsSync(join(DIST, "index.html"))) {
  console.error("dist/index.html missing — run `npm run build` first.");
  process.exit(1);
}

const server = createServer(async (req, res) => {
  try {
    const url = new URL(req.url || "/", `http://localhost:${PORT}`);
    let file = join(DIST, decodeURIComponent(url.pathname));
    if (url.pathname === "/" || !existsSync(file)) file = join(DIST, "index.html");
    const body = await readFile(file);
    res.writeHead(200, { "content-type": MIME[extname(file)] || "application/octet-stream" });
    res.end(body);
  } catch {
    res.writeHead(404);
    res.end("not found");
  }
});

await new Promise((ok) => server.listen(PORT, "127.0.0.1", ok));

// ---------------------------------------------------------------------------
// Injected fake backend. Mirrors Go method names and JSON shapes exactly.
// ---------------------------------------------------------------------------
function mockBackend({ theme, brandName, edition }) {
  const now = "2026-12-10";
  const settings = {
    theme,
    numerals: "latin",
    brand_name: brandName,
    brand_icon: "",
    confirm_quit: "true",
    language: "en",
    enabled_services: JSON.stringify(
      edition === "public"
        ? ["servers", "databases", "notes"]
        : ["finance", "servers", "databases", "notes"],
    ),
    services_initialized: "true",
    finance_storage: "local",
    google_sheet_name: "Decora Finance",
    backups_local_dir: "/Users/me/Library/Application Support/Decora/data/backups",
    backups_notify: "true",
    backups_missed_mode: "ask",
  };

  let financeStatus = {
    mode: "local",
    configured: false,
    connected: false,
    secretStored: false,
    clientId: "",
    sheetName: "Decora Finance",
    sheetId: "",
    sheetUrl: "",
    email: "",
    lastSyncedAt: "",
    pending: 0,
    state: "local",
    schemaVersion: "1",
    error: "",
    initError: "",
  };

  let notesSyncStatus = {
    configured: false,
    connected: false,
    secretStored: false,
    clientId: "",
    folderName: "Decora Notes",
    folderId: "",
    email: "",
    lastSyncedAt: "",
    state: "not_configured",
    error: "",
  };
  window.__notesSyncConnectCalls = 0;

  const accounts = [
    { id: "acc-cash", name: "নগদ", type: "cash", balance: 1850000, openingBalance: 1000000, currency: "BDT", isArchived: false, sortOrder: 1, createdAt: now, updatedAt: now },
    { id: "acc-dbb", name: "Dutch-Bangla Bank", type: "bank", provider: "DBBL", identifier: "4821", balance: 8450000, openingBalance: 5000000, currency: "BDT", isArchived: false, sortOrder: 2, createdAt: now, updatedAt: now },
    { id: "acc-bkash", name: "বিকাশ", type: "mobile", provider: "bKash", identifier: "0171", balance: 320000, openingBalance: 50000, currency: "BDT", isArchived: false, sortOrder: 3, createdAt: now, updatedAt: now },
    { id: "acc-old", name: "Old wallet", type: "other", balance: 0, openingBalance: 0, currency: "BDT", isArchived: true, sortOrder: 4, createdAt: now, updatedAt: now },
  ];

  const categories = [
    { id: "cat-food", name: "খাবার ও রেস্টুরেন্ট", kind: "expense", icon: "utensils", color: "#ea580c", isSystem: true, isArchived: false, sortOrder: 2 },
    { id: "cat-grocery", name: "বাজার ও মুদি", kind: "expense", icon: "cart", color: "#16a34a", isSystem: true, isArchived: false, sortOrder: 3 },
    { id: "cat-transport", name: "যাতায়াত", kind: "expense", icon: "bus", color: "#0284c7", isSystem: true, isArchived: false, sortOrder: 4 },
    { id: "cat-rent", name: "বাসা ভাড়া", kind: "expense", icon: "home", color: "#7c3aed", isSystem: true, isArchived: false, sortOrder: 1 },
    { id: "cat-salary", name: "বেতন", kind: "income", icon: "wallet", color: "#15803d", isSystem: true, isArchived: false, sortOrder: 1 },
    { id: "cat-freelance", name: "ফ্রিল্যান্সিং", kind: "income", icon: "laptop", color: "#0284c7", isSystem: true, isArchived: false, sortOrder: 3 },
    { id: "cat-tr", name: "নিজের অ্যাকাউন্টে স্থানান্তর", kind: "transfer", icon: "transfer", color: "#0f766e", isSystem: true, isArchived: false, sortOrder: 1 },
    { id: "cat-util", name: "বিদ্যুৎ / গ্যাস / পানি", kind: "expense", icon: "bolt", color: "#ca8a04", isSystem: true, isArchived: false, sortOrder: 5 },
    { id: "cat-unused", name: "Unused category", kind: "expense", icon: "dots", color: "#64748b", isSystem: false, isArchived: false, sortOrder: 99 },
  ];

  const tx = (id, kind, amount, date, accountId, categoryId, note) => ({
    id, kind, amount, date, accountId, categoryId, note,
    createdAt: now + "T09:00:00Z", updatedAt: now + "T09:00:00Z",
  });

  let transactions = [
    tx("tx-1", "expense", 45000, "2026-12-10", "acc-cash", "cat-grocery", "কাঁচাবাজার"),
    tx("tx-2", "expense", 120000, "2026-12-09", "acc-bkash", "cat-transport", "রিকশা ও বাস ভাড়া"),
    tx("tx-3", "income", 800000, "2026-12-08", "acc-dbb", "cat-freelance", "Client invoice — December"),
    tx("tx-4", "expense", 250000, "2026-12-07", "acc-cash", "cat-food", "পরিবারের সাথে রাতের খাবার"),
    tx("tx-5", "transfer", 300000, "2026-12-06", "acc-dbb", undefined, "ATM withdrawal"),
    tx("tx-6", "expense", 1500000, "2026-12-02", "acc-dbb", "cat-rent", "বাসা ভাড়া"),
    tx("tx-7", "income", 3400000, "2026-12-01", "acc-dbb", "cat-salary", "Monthly salary"),
  ];

  const dashboard = {
    totalBalance: 10620000,
    monthIncome: 4200000,
    monthExpense: 2860000,
    monthSavings: 1340000,
    prevIncome: 3900000,
    prevExpense: 3100000,
    receivable: 500000,
    payable: 210000,
    receivablePeople: 2,
    payablePeople: 1,
    accounts,
    recent: transactions.slice(0, 5),
    expenseByCategory: { "cat-rent": 1500000, "cat-food": 250000, "cat-transport": 120000, "cat-grocery": 45000 },
  };

  const cashflow = [
    { month: "2026-07", label: "Jul", income: 3600000, expense: 2900000 },
    { month: "2026-08", label: "Aug", income: 4100000, expense: 3300000 },
    { month: "2026-09", label: "Sep", income: 3800000, expense: 2700000 },
    { month: "2026-10", label: "Oct", income: 4500000, expense: 3500000 },
    { month: "2026-11", label: "Nov", income: 3900000, expense: 3100000 },
    { month: "2026-12", label: "Dec", income: 4200000, expense: 2860000 },
  ];

  const budgets = [
    { id: "b1", name: "Groceries", categoryId: "cat-grocery", categoryName: "বাজার ও মুদি", period: "monthly", limit: 800000, spent: 640000, percent: 80, startDate: "2026-01-01", endDate: undefined, periodStart: "2026-12-01", periodEnd: "2026-12-31", isActive: true },
    { id: "b2", name: "Transport", categoryId: "cat-transport", categoryName: "যাতায়াত", period: "monthly", limit: 300000, spent: 198000, percent: 66, startDate: "2026-01-01", endDate: undefined, periodStart: "2026-12-01", periodEnd: "2026-12-31", isActive: true },
    { id: "b3", name: "Dining", categoryId: "cat-food", categoryName: "খাবার ও রেস্টুরেন্ট", period: "monthly", limit: 400000, spent: 250000, percent: 63, startDate: "2026-01-01", endDate: undefined, periodStart: "2026-12-01", periodEnd: "2026-12-31", isActive: true },
  ];

  let bills = [
    { id: "bill-1", name: "Electricity", amount: 240000, accountId: "acc-bkash", accountName: "বিকাশ", categoryId: "cat-util", categoryName: "বিদ্যুৎ / গ্যাস / পানি", recurrence: "monthly", dueDate: "2026-12-05", reminderDays: 3, isActive: true, lastPaidAt: "", nextDue: "2026-12-05", status: "overdue", createdAt: now, updatedAt: now },
    { id: "bill-2", name: "Internet", amount: 120000, accountId: "acc-dbb", accountName: "Dutch-Bangla Bank", categoryId: "cat-util", categoryName: "বিদ্যুৎ / গ্যাস / পানি", recurrence: "monthly", dueDate: "2026-12-11", reminderDays: 3, isActive: true, lastPaidAt: "", nextDue: "2026-12-11", status: "due_soon", createdAt: now, updatedAt: now },
    { id: "bill-3", name: "House rent", amount: 1500000, accountId: "acc-dbb", accountName: "Dutch-Bangla Bank", categoryId: "cat-rent", categoryName: "বাসা ভাড়া", recurrence: "monthly", dueDate: "2026-12-02", reminderDays: 3, isActive: true, lastPaidAt: "2026-12-02", nextDue: "2027-01-02", status: "upcoming", createdAt: now, updatedAt: now },
  ];

  const goalContrib = (id, goalId, amount, date, note) => ({
    id, goalId, amount, date, accountId: "acc-dbb", accountName: "Dutch-Bangla Bank", note, createdAt: now,
  });

  let goals = [
    {
      id: "goal-1", name: "Emergency fund", targetAmount: 1000000, targetDate: "2027-06-30",
      accountId: "acc-dbb", accountName: "Dutch-Bangla Bank", monthlyContribution: 50000,
      isArchived: false, saved: 450000, progress: 45,
      contributions: [
        goalContrib("gc-1", "goal-1", 300000, "2026-11-10", "November saving"),
        goalContrib("gc-2", "goal-1", 150000, "2026-12-05", "Bonus top-up"),
      ],
      createdAt: now, updatedAt: now,
    },
    {
      id: "goal-2", name: "Cox's Bazar trip", targetAmount: 600000, targetDate: "2027-01-15",
      accountId: "acc-bkash", accountName: "বিকাশ", monthlyContribution: 20000,
      isArchived: false, saved: 300000, progress: 50,
      contributions: [
        goalContrib("gc-3", "goal-2", 200000, "2026-10-20", "Started the trip fund"),
        goalContrib("gc-4", "goal-2", 100000, "2026-12-01", ""),
      ],
      createdAt: now, updatedAt: now,
    },
  ];

  const people = [
    { id: "p1", name: "রফিক", phone: "0171-000000", createdAt: now },
    { id: "p2", name: "সুমি", phone: "", createdAt: now },
  ];

  let loans = [
    { id: "l1", personId: "p1", personName: "রফিক", direction: "receivable", principal: 500000, paid: 200000, remaining: 300000, status: "partial", date: "2026-11-05", accountId: "acc-cash", dueDate: "2026-12-20", note: "Hospital bill", createdAt: now },
    { id: "l2", personId: "p2", personName: "সুমি", direction: "payable", principal: 210000, paid: 0, remaining: 210000, status: "active", date: "2026-12-01", accountId: "acc-bkkash", note: "Rent", createdAt: now },
  ];
  loans[1].accountId = "acc-bkash";

  const loanPayments = {
    l1: [
      { id: "lp1", loanId: "l1", amount: 150000, date: "2026-11-20", accountId: "acc-cash", note: "First instalment", createdAt: now },
      { id: "lp2", loanId: "l1", amount: 50000, date: "2026-12-02", accountId: "acc-cash", note: "", createdAt: now },
    ],
    l2: [],
  };

  const tasks = [
    { id: "task-1", title: "Pay electricity bill", done: false, sortOrder: 1, createdAt: now, updatedAt: now },
    { id: "task-2", title: "Move ৳5,000 to savings", done: false, sortOrder: 2, createdAt: now, updatedAt: now },
    { id: "task-3", title: "Send rent receipt to landlord", done: true, sortOrder: 3, createdAt: now, updatedAt: now },
  ];

  let servers = [
    { id: "srv-1", name: "demo-server", host: "203.0.113.10", port: 22, username: "root", authType: "key", keyPath: "~/.ssh/id_ed25519", groupName: "Demo", sortOrder: 1, hasSecret: true, createdAt: now, updatedAt: now },
    { id: "srv-2", name: "demo-staging", host: "203.0.113.11", port: 22, username: "deploy", authType: "password", groupName: "Demo", sortOrder: 2, hasSecret: true, createdAt: now, updatedAt: now },
    { id: "srv-3", name: "demo-nas", host: "192.0.2.12", port: 22, username: "admin", authType: "key", groupName: "Home", sortOrder: 3, hasSecret: true, createdAt: now, updatedAt: now },
  ];

  let sshKeys = [
    {
      id: "key-deploy",
      name: "Laptop deploy",
      type: "ed25519",
      fingerprint: "SHA256:8fJ0m8m2vQ1kX9pQ3sT7uW2yZ5aB8cD1eF4gH7iJ0kL",
      publicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIL8m2vQ1kX9pQ3sT7uW2yZ5aB8cD1eF4gH owner@laptop",
      comment: "owner@laptop",
      hasPrivate: true,
      passphraseProtected: false,
      createdAt: now,
      lastUsedAt: now,
      installs: [
        {
          id: "inst-1",
          keyId: "key-deploy",
          serverId: "srv-1",
          serverName: "demo-server",
          remoteUser: "root",
          installedAt: now,
          lastVerifiedAt: now,
        },
      ],
    },
    {
      id: "key-locked",
      name: "Backup key",
      type: "rsa",
      fingerprint: "SHA256:3cD1eF4gH7iJ0kL8fJ0m8m2vQ1kX9pQ3sT7uW2yZ5aB8cD",
      publicKey: "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAACAQ owner@backup",
      comment: "Passphrase protected",
      hasPrivate: true,
      passphraseProtected: true,
      createdAt: now,
      lastUsedAt: "",
      installs: [],
    },
    {
      id: "key-ci",
      name: "CI runner (public)",
      type: "ed25519",
      fingerprint: "SHA256:7uW2yZ5aB8cD1eF4gH7iJ0kL8fJ0m8m2vQ1kX9pQ3sT7uW2yZ5aB8cD",
      publicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI ci@runner",
      comment: "",
      hasPrivate: false,
      passphraseProtected: false,
      createdAt: now,
      lastUsedAt: "",
      installs: [],
    },
  ];

  const cloneKey = (key) => ({ ...key, installs: key.installs.map((install) => ({ ...install })) });
  const remoteSshKeys = [
    {
      name: "id_ed25519",
      path: "/home/deploy/.ssh/id_ed25519",
      type: "ed25519",
      kind: "private",
      fingerprint: "SHA256:8fJ0m8m2vQ1kX9pQ3sT7uW2yZ5aB8cD1eF4gH7iJ0kL",
      publicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIL8m2vQ1kX9pQ owner@laptop",
      comment: "deploy@prod",
      passphraseProtected: false,
    },
    {
      name: "id_ed25519",
      path: "/home/deploy/.ssh/id_ed25519.pub",
      type: "ed25519",
      kind: "public",
      fingerprint: "SHA256:8fJ0m8m2vQ1kX9pQ3sT7uW2yZ5aB8cD1eF4gH7iJ0kL",
      publicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIL8m2vQ1kX9pQ owner@laptop",
      comment: "deploy@prod",
      passphraseProtected: false,
    },
    {
      name: "deploy_rsa",
      path: "/home/deploy/.ssh/deploy_rsa",
      type: "rsa",
      kind: "private",
      fingerprint: "SHA256:3cD1eF4gH7iJ0kL8fJ0m8m2vQ1kX9pQ3sT7uW2yZ5aB8cD",
      publicKey: "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAACAQ deploy@backup",
      comment: "deploy@backup",
      passphraseProtected: true,
    },
  ];
  let sshKeySources = [
    { serverId: "srv-1", username: "deploy", folder: "/home/deploy/.ssh", updatedAt: now },
  ];
  window.__clearSshKeys = () => {
    sshKeys = [];
  };
  const makeKey = (input, extra) => ({
    id: `key-${Math.random().toString(36).slice(2, 8)}`,
    name: input.name || "New key",
    type: input.type || "ed25519",
    fingerprint: "SHA256:9aB8cD1eF4gH7iJ0kL8fJ0m8m2vQ1kX9pQ3sT7uW2yZ5a",
    publicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAInewkey owner@decora",
    comment: input.comment || "",
    hasPrivate: extra?.hasPrivate !== false,
    passphraseProtected: Boolean(input.passphrase),
    createdAt: now,
    lastUsedAt: "",
    installs: [],
  });

  let databases = [
    { id: "db-1", name: "Prod PostgreSQL", engine: "postgresql", host: "127.0.0.1", port: 5432, username: "app", databaseName: "decora", serverId: "srv-1", sortOrder: 1, hasSecret: true, createdAt: now, updatedAt: now },
    { id: "db-2", name: "Local SQLite", engine: "sqlite", host: "", port: 0, username: "", databaseName: "", filePath: "~/Projects/decora/data.db", sortOrder: 2, hasSecret: false, createdAt: now, updatedAt: now },
    { id: "db-3", name: "MariaDB", engine: "mysql", host: "203.0.113.11", port: 3306, username: "root", databaseName: "analytics", serverId: "srv-2", sortOrder: 3, hasSecret: true, createdAt: now, updatedAt: now },
  ];

  let noteFolders = [
    { id: "nf-work", parentId: "", name: "Work", sortOrder: 1, createdAt: now, updatedAt: now },
    { id: "nf-projects", parentId: "nf-work", name: "Projects", sortOrder: 1, createdAt: now, updatedAt: now },
  ];

  let notes = [
    { id: "note-1", title: "Runbook — demo-server", icon: "server", folderId: "nf-projects", preview: "Restart nginx, check certificates, tail the app log…", createdAt: now, updatedAt: now },
    { id: "note-2", title: "Backup checklist", icon: "shield", preview: "Nightly backups land in object storage; test one restore monthly.", createdAt: now, updatedAt: now },
    { id: "note-3", title: "Reading list", icon: "notes", preview: "Designing Data-Intensive Applications — chapter 5", createdAt: now, updatedAt: now },
    { id: "note-4", title: "Deploy checklist", icon: "notes", folderId: "nf-work", preview: "Pull, build, verify health, then announce.", createdAt: now, updatedAt: now },
  ];

  const noteFolderPath = (id) => {
    const parts = [];
    const seen = new Set();
    let current = id;
    while (current && !seen.has(current)) {
      seen.add(current);
      const folder = noteFolders.find((item) => item.id === current);
      if (!folder) break;
      parts.unshift(folder.name);
      current = folder.parentId;
    }
    return ["Notes", ...parts].join(" / ");
  };

  const noteContent = {
    "note-1": "# Runbook — demo-server\n\n## Deploy\n1. Pull the latest build\n2. Restart the service\n3. Check health\n\n```bash\nsystemctl restart decora\ncurl -s localhost:8080/health\n```\n\n> Keep a backup before every migration.\n",
    "note-2": "# Backup checklist\n\n- [ ] Check last night's run\n- [ ] Test one restore\n- [ ] Confirm the off-site copy\n",
    "note-3": "# Reading list\n\n- **Designing Data-Intensive Applications** — chapter 5\n- The Art of Doing Science and Engineering\n",
    "note-4": "# Deploy checklist\n\n- [ ] Pull the latest build\n- [ ] Run the test suite\n- [ ] Verify /health\n",
  };
  const restoreNotesTestState = () => {
    try {
      const raw = localStorage.getItem("decora.test.notesState");
      if (!raw) return;
      const saved = JSON.parse(raw);
      if (Array.isArray(saved.notes)) notes = saved.notes;
      if (Array.isArray(saved.folders)) noteFolders = saved.folders;
      if (saved.content && typeof saved.content === "object") {
        Object.keys(noteContent).forEach((key) => delete noteContent[key]);
        Object.assign(noteContent, saved.content);
      }
    } catch {}
  };
  const persistNotesTestState = () => {
    if (!window.__notesTestPersist) return;
    try {
      localStorage.setItem("decora.test.notesState", JSON.stringify({ notes, folders: noteFolders, content: noteContent }));
    } catch {}
  };
  if (localStorage.getItem("decora.test.notesCleared") === "1") {
    notes = [];
    noteFolders = [];
    Object.keys(noteContent).forEach((key) => delete noteContent[key]);
    localStorage.removeItem("decora.test.notesCleared");
  } else {
    restoreNotesTestState();
  }
  window.__clearNotes = () => {
    notes = [];
    noteFolders = [];
    Object.keys(noteContent).forEach((key) => delete noteContent[key]);
    localStorage.removeItem("decora.test.notesState");
    localStorage.setItem("decora.test.notesCleared", "1");
  };
  window.__noteSaves = [];

  const overview = {
    hostname: "prod-01", os: "Ubuntu 24.04.1 LTS", kernel: "6.8.0-45-generic", arch: "x86_64",
    uptime: "up 42 days, 6 hours", load: "0.14, 0.22, 0.19", cores: "8", cpuModel: "AMD EPYC 7B12",
    cpuPercent: 12.5,
    memoryTotal: "16.0 GiB", memoryUsed: "6.4 GiB", memoryPercent: 40,
    swapTotal: "2.0 GiB", swapUsed: "128 MiB", swapPercent: 6,
    disks: [
      { filesystem: "/dev/vda1", mount: "/", size: "160G", used: "62G", available: "90G", percent: "41%" },
      { filesystem: "/dev/vdb1", mount: "/data", size: "500G", used: "210G", available: "265G", percent: "44%" },
    ],
    network: [
      { name: "eth0", address: "203.0.113.10/24" },
      { name: "docker0", address: "172.17.0.1/16" },
    ],
    services: [
      { name: "nginx", active: true },
      { name: "postgresql", active: true },
      { name: "docker", active: true },
      { name: "ufw", active: true },
      { name: "redis-server", active: false },
      { name: "ssh", active: true },
      { name: "cron", active: true },
    ],
  };

  const tables = [
    { schema: "public", name: "accounts", rows: 12 },
    { schema: "public", name: "budgets", rows: 6 },
    { schema: "public", name: "categories", rows: 24 },
    { schema: "public", name: "transactions", rows: 1842 },
    { schema: "public", name: "users", rows: 3 },
  ];
  const defaultDbRows = () => ({
    users: [
      ["1", "Alex", "alex@example.com", "2026-12-01T09:12:00Z"],
      ["2", "Sam", "sam@example.com", "2026-12-02T10:08:00Z"],
      ["3", "Riley", "riley@example.com", null],
    ],
    accounts: [
      ["1", "Cash", "bdt"],
      ["2", "Bank", "bdt"],
    ],
  });
  let dbRowData = defaultDbRows();
  window.__dbFixture = window.__dbFixture || { noPk: false, readOnly: false, failTest: false };
  window.__dbRowSaves = window.__dbRowSaves || [];
  const dbColumnsFor = (table) =>
    table === "users"
      ? [
          { name: "id", type: "integer", nullable: false, hasDefault: true, default: "nextval", primaryKey: true, autoIncrement: true },
          { name: "name", type: "text", nullable: false, hasDefault: false, primaryKey: false, autoIncrement: false },
          { name: "email", type: "text", nullable: true, hasDefault: false, primaryKey: false, autoIncrement: false },
          { name: "created_at", type: "text", nullable: true, hasDefault: false, primaryKey: false, autoIncrement: false },
        ]
      : [
          { name: "id", type: "integer", nullable: false, hasDefault: true, default: "nextval", primaryKey: true, autoIncrement: true },
          { name: "name", type: "text", nullable: false, hasDefault: false, primaryKey: false, autoIncrement: false },
        ];
  const dbColumnsForTable = (table) => (table === "accounts" || table === "users" ? dbColumnsFor(table) : dbColumnsFor(table === "users" ? "users" : "accounts"));

  // A small terminal emulator for the PTY UI. It echoes keystrokes, supports
  // history, Tab completion, su/exit and the commands used by the captures.
  const terminalSessions = new Map();
  let clipboardText = "";

  function terminalBase64(text) {
    const bytes = new TextEncoder().encode(text);
    let binary = "";
    for (const byte of bytes) binary += String.fromCharCode(byte);
    return btoa(binary);
  }

  function terminalEmit(event, payload) {
    const handlers = window.__events?.[event];
    if (!handlers) return;
    for (const handler of handlers) handler(payload);
  }

  function terminalEcho(session, text) {
    terminalEmit("terminal:data", { sessionId: session.id, data: terminalBase64(text) });
  }

  function terminalPrompt(session) {
    const sigil = session.user === "root" ? "#" : "$";
    return `${session.user}@${session.host}:${session.cwd}${sigil} `;
  }

  function terminalHome(session) {
    if (!session.serverId) return `/Users/${session.user}`;
    return session.user === "root" ? "/root" : `/home/${session.user}`;
  }

  function terminalAbsoluteCwd(session) {
    if (session.cwd === "~") return terminalHome(session);
    if (session.cwd.startsWith("~/")) return terminalHome(session) + session.cwd.slice(1);
    return session.cwd;
  }

  function terminalRedraw(session) {
    terminalEcho(session, `\r${terminalPrompt(session)}${session.line}\x1b[K`);
  }

  const TERMINAL_COMMANDS = [
    "apt", "cat", "cd", "clear", "crontab", "df", "docker", "du", "echo", "exit",
    "find", "free", "grep", "hostname", "htop", "journalctl", "kill", "ls", "mkdir",
    "mv", "nginx", "ps", "pwd", "rm", "ss", "sudo", "systemctl", "tail", "top",
    "ufw", "uname", "uptime", "who", "whoami",
  ];
  const TERMINAL_DIRS = [
    "Documents", "Downloads", "backups", "etc", "home", "logs", "opt", "projects",
    "srv", "tmp", "var",
  ];
  const TERMINAL_FILES = [
    "README.md", "app", "backup.tar.gz", "deploy.sh", "docker-compose.yml", ".env",
  ];

  function terminalComplete(session) {
    const match = /(^|\s)(\S*)$/.exec(session.line);
    const word = match ? match[2] : "";
    const before = session.line.slice(0, session.line.length - word.length);
    const command = before.trim().split(/\s+/)[0] || "";
    const expectDir = command === "cd";
    const pool =
      before.includes(" ") || before.includes("/")
        ? [...TERMINAL_DIRS, ...TERMINAL_FILES]
        : TERMINAL_COMMANDS;
    let choices = pool.filter((item) => item.startsWith(word));
    if (expectDir) choices = choices.filter((item) => TERMINAL_DIRS.includes(item));
    if (!choices.length) return;

    if (choices.length === 1) {
      const suffix = TERMINAL_DIRS.includes(choices[0]) ? "/" : "";
      session.line = before + choices[0] + suffix;
      terminalRedraw(session);
      return;
    }

    let prefix = choices[0];
    for (const choice of choices.slice(1)) {
      let i = 0;
      while (i < prefix.length && i < choice.length && prefix[i] === choice[i]) i += 1;
      prefix = prefix.slice(0, i);
    }
    if (prefix.length > word.length) {
      session.line = before + prefix;
      terminalRedraw(session);
      return;
    }
    terminalEcho(session, `\r\n${choices.join("  ")}\r\n`);
    terminalRedraw(session);
  }

  function terminalLs(session, long) {
    const user = session.user;
    if (!long) {
      const dirs = ["app", "backups", "logs"].map((name) => `\x1b[1;34m${name}\x1b[0m`);
      const files = ["README.md", "deploy.sh", "docker-compose.yml", ".env"];
      terminalEcho(session, `${dirs.join("  ")}  ${files.join("  ")}\r\n`);
      return;
    }
    const lines = [
      "total 48",
      `drwx------  7 ${user} ${user} 4096 Dec 12 10:41 \x1b[1;34m.\x1b[0m`,
      "drwxr-xr-x 22 root root 4096 Dec 11 18:02 \x1b[1;34m..\x1b[0m",
      `-rw-------  1 ${user} ${user}  320 Dec 12 09:15 \x1b[1;33m.env\x1b[0m`,
      `-rw-r--r--  1 ${user} ${user} 1240 Dec 12 10:24 README.md`,
      `drwxr-xr-x  5 ${user} ${user} 4096 Dec 12 10:31 \x1b[1;34mapp\x1b[0m`,
      `drwxr-xr-x  2 ${user} ${user} 4096 Dec 12 09:02 \x1b[1;34mbackups\x1b[0m`,
      `-rw-r--r--  1 ${user} ${user}  892 Dec 10 14:48 docker-compose.yml`,
      `drwxr-xr-x  3 ${user} ${user} 4096 Dec 11 16:20 \x1b[1;34mlogs\x1b[0m`,
      `-rwxr-xr-x  1 ${user} ${user} 2048 Dec 12 10:05 \x1b[1;32mdeploy.sh\x1b[0m`,
    ];
    terminalEcho(session, lines.join("\r\n") + "\r\n");
  }

  function terminalRunCommand(session) {
    const command = session.line.trim();
    session.history.push(command);
    session.historyIndex = session.history.length;
    session.line = "";
    terminalEcho(session, "\r\n");

    if (!command) {
      terminalEcho(session, terminalPrompt(session));
      return;
    }

    const parts = command.split(/\s+/);
    const head = parts[0];
    const args = parts.slice(1);

    if (head === "clear") {
      terminalEcho(session, `\x1b[H\x1b[2J${terminalPrompt(session)}`);
      return;
    }
    if (head === "exit" || head === "logout") {
      if (session.user !== "root") {
        session.user = "root";
        session.cwd = "~";
        terminalEcho(session, terminalPrompt(session));
      } else {
        terminalEcho(session, "logout\r\n");
        session.closed = true;
        terminalEmit("terminal:exit", { sessionId: session.id, code: 0 });
      }
      return;
    }

    const su = /^(?:sudo\s+)?su(?:\s+-\s*|\s+)?([A-Za-z0-9._-]+)?$/.exec(command);
    if (su) {
      session.user = su[1] || "root";
      session.cwd = "~";
      terminalEcho(session, terminalPrompt(session));
      return;
    }

    if (head === "pwd") {
      terminalEcho(session, `${terminalAbsoluteCwd(session)}\r\n`);
    } else if (head === "whoami") {
      terminalEcho(session, `${session.user}\r\n`);
    } else if (head === "hostname") {
      terminalEcho(session, `${session.host}\r\n`);
    } else if (head === "id") {
      terminalEcho(session, `uid=1000(${session.user}) gid=1000(${session.user}) groups=1000(${session.user})\r\n`);
    } else if (head === "ls") {
      terminalLs(session, args.includes("-la") || args.includes("-l") || args.includes("-al"));
    } else if (head === "cd") {
      let target = args[0] || "~";
      if (target === "--") target = args[1] || "~";
      if (
        (target.startsWith("'") && target.endsWith("'")) ||
        (target.startsWith('"') && target.endsWith('"'))
      ) {
        target = target.slice(1, -1);
      }
      if (target === "~" || target === "-") session.cwd = "~";
      else if (target === "..") {
        session.cwd =
          session.cwd === "~" || session.cwd === "/"
            ? "/"
            : session.cwd.replace(/\/?[^/]+$/, "") || "/";
      } else if (target.startsWith("/")) {
        session.cwd = target.replace(/\/+$/, "") || "/";
      } else {
        session.cwd =
          session.cwd === "~"
            ? `~/${target.replace(/\/+$/, "")}`
            : `${session.cwd}/${target.replace(/\/+$/, "")}`;
      }
    } else if (head === "free") {
      terminalEcho(
        session,
        [
          "              total        used        free      shared  buff/cache   available",
          "Mem:           7.8Gi       2.1Gi       1.2Gi        32Mi       4.5Gi       5.4Gi",
          "Swap:          2.0Gi          0B       2.0Gi",
        ].join("\r\n") + "\r\n",
      );
    } else if (head === "df") {
      terminalEcho(
        session,
        [
          "Filesystem      Size  Used Avail Use% Mounted on",
          "/dev/vda1        79G   28G   48G  37% /",
          "tmpfs           3.9G     0  3.9G   0% /dev/shm",
          "/dev/vdb1       196G   74G  113G  40% /var",
        ].join("\r\n") + "\r\n",
      );
    } else if (head === "uname") {
      terminalEcho(session, `Linux ${session.host} 6.8.0-45-generic #45-Ubuntu SMP x86_64 GNU/Linux\r\n`);
    } else if (head === "uptime") {
      terminalEcho(session, " 10:42:17 up 32 days,  4:11,  1 user,  load average: 0.08, 0.03, 0.01\r\n");
    } else if (head === "docker") {
      terminalEcho(
        session,
        [
          "NAMES        IMAGE                 STATUS         PORTS",
          "web-1        ghcr.io/acme/web:2    Up 3 days      0.0.0.0:443->443/tcp",
          "db-1         postgres:16           Up 3 days      5432/tcp",
        ].join("\r\n") + "\r\n",
      );
    } else if (head === "echo") {
      terminalEcho(session, `${args.join(" ")}\r\n`);
    } else if (head === "cat" && args[0] === "README.md") {
      terminalEcho(session, "# Production notes\r\n\r\nService is healthy.\r\n");
    } else {
      terminalEcho(session, `\x1b[31msh: 1: ${head}: not found\x1b[0m\r\n`);
    }

    terminalEcho(session, terminalPrompt(session));
  }

  function terminalInput(session, data) {
    if (session.closed) return;
    let index = 0;
    while (index < data.length) {
      const char = data[index];
      if (char === "\x1b") {
        const sequence = /^\x1b\[[0-9;?]*[A-Za-z~]/.exec(data.slice(index));
        if (sequence) {
          if (sequence[0] === "\x1b[A" && session.history.length) {
            session.historyIndex = Math.max(0, session.historyIndex - 1);
            session.line = session.history[session.historyIndex] || "";
            terminalRedraw(session);
          } else if (sequence[0] === "\x1b[B" && session.history.length) {
            session.historyIndex = Math.min(session.history.length, session.historyIndex + 1);
            session.line =
              session.historyIndex >= session.history.length
                ? ""
                : session.history[session.historyIndex];
            terminalRedraw(session);
          }
          index += sequence[0].length;
          continue;
        }
        index += 1;
        continue;
      }
      if (char === "\r" || char === "\n") {
        if (char === "\n" && session.lastWasCR) {
          session.lastWasCR = false;
          index += 1;
          continue;
        }
        session.lastWasCR = char === "\r";
        terminalRunCommand(session);
        index += 1;
        continue;
      }
      session.lastWasCR = false;
      if (char === "\x7f" || char === "\b") {
        if (session.line.length) {
          session.line = session.line.slice(0, -1);
          terminalEcho(session, "\b \b");
        }
      } else if (char === "\t") {
        terminalComplete(session);
      } else if (char === "\x03") {
        session.line = "";
        terminalEcho(session, `^C\r\n${terminalPrompt(session)}`);
      } else if (char === "\x0c") {
        terminalEcho(session, `\x1b[H\x1b[2J${terminalPrompt(session)}${session.line}`);
      } else if (char >= " ") {
        session.line += char;
        terminalEcho(session, char);
      }
      index += 1;
    }
  }

  function terminalStart(id, serverId, cols, rows) {
    const session = {
      id,
      serverId,
      user: serverId ? "root" : "demo",
      host: serverId ? "demo-server" : "demo-laptop",
      cwd: "~",
      line: "",
      history: [],
      historyIndex: 0,
      cols,
      rows,
      closed: false,
      lastWasCR: false,
    };
    terminalSessions.set(id, session);
    window.setTimeout(() => {
      if (!session.closed) terminalEcho(session, terminalPrompt(session));
    }, 30);
    return session;
  }

  function modeSymbolic(mode, isDir) {
    const bits = Number.parseInt(String(mode).slice(-3), 8);
    let out = isDir ? "d" : "-";
    for (const shift of [6, 3, 0]) {
      out += bits & (1 << (shift + 2)) ? "r" : "-";
      out += bits & (1 << (shift + 1)) ? "w" : "-";
      out += bits & (1 << shift) ? "x" : "-";
    }
    return out;
  }

  const rootFileEntries = [
    { name: ".bun", path: "/root/.bun", isDir: true, size: 0, modTime: "2026-12-12T18:18:00Z", mode: "drwxr-xr-x", modeOctal: "0755", owner: "root", group: "root" },
    { name: ".cache", path: "/root/.cache", isDir: true, size: 0, modTime: "2026-12-05T04:44:00Z", mode: "drwx------", modeOctal: "0700", owner: "root", group: "root" },
    { name: ".config", path: "/root/.config", isDir: true, size: 0, modTime: "2026-12-11T16:12:00Z", mode: "drwx------", modeOctal: "0700", owner: "root", group: "root" },
    { name: ".local", path: "/root/.local", isDir: true, size: 0, modTime: "2026-12-05T08:38:00Z", mode: "drwx------", modeOctal: "0700", owner: "root", group: "root" },
    { name: ".ssh", path: "/root/.ssh", isDir: true, size: 0, modTime: "2026-12-05T04:30:00Z", mode: "drwx------", modeOctal: "0700", owner: "root", group: "root" },
    { name: ".step", path: "/root/.step", isDir: true, size: 0, modTime: "2026-12-12T13:09:00Z", mode: "drwx------", modeOctal: "0700", owner: "root", group: "root" },
    { name: ".bash_history", path: "/root/.bash_history", isDir: false, size: 2765, modTime: "2026-12-13T15:19:00Z", mode: "-rw-------", modeOctal: "0600", owner: "root", group: "root" },
    { name: ".bashrc", path: "/root/.bashrc", isDir: false, size: 3072, modTime: "2024-04-22T13:04:00Z", mode: "-rw-r--r--", modeOctal: "0644", owner: "root", group: "root" },
    { name: ".lesshst", path: "/root/.lesshst", isDir: false, size: 20, modTime: "2026-12-10T13:09:00Z", mode: "-rw-------", modeOctal: "0600", owner: "root", group: "root" },
    { name: ".profile", path: "/root/.profile", isDir: false, size: 161, modTime: "2024-04-22T13:04:00Z", mode: "-rw-r--r--", modeOctal: "0644", owner: "root", group: "root" },
  ];
  const serverFilesData = {
    "/root": rootFileEntries,
    "/root/Documents": [
      { name: "projects", path: "/root/Documents/projects", isDir: true, size: 0, modTime: "2026-12-12T12:20:00Z", mode: "drwxr-xr-x", modeOctal: "0755", owner: "root", group: "root" },
      { name: "backups", path: "/root/Documents/backups", isDir: true, size: 0, modTime: "2026-12-11T09:10:00Z", mode: "drwxr-xr-x", modeOctal: "0755", owner: "root", group: "root" },
      { name: "runbook.md", path: "/root/Documents/runbook.md", isDir: false, size: 1480, modTime: "2026-12-12T10:24:00Z", mode: "-rw-r--r--", modeOctal: "0644", owner: "root", group: "root" },
      { name: "deploy.sh", path: "/root/Documents/deploy.sh", isDir: false, size: 2048, modTime: "2026-12-12T10:05:00Z", mode: "-rwxr-xr-x", modeOctal: "0755", owner: "root", group: "root" },
      { name: "notes.txt", path: "/root/Documents/notes.txt", isDir: false, size: 640, modTime: "2026-12-10T16:12:00Z", mode: "-rw-r--r--", modeOctal: "0644", owner: "root", group: "root" },
      { name: "settings.json", path: "/root/Documents/settings.json", isDir: false, size: 420, modTime: "2026-12-11T14:30:00Z", mode: "-rw-r--r--", modeOctal: "0644", owner: "root", group: "root" },
    ],
    "/var/www": [
      { name: "api", path: "/var/www/api", isDir: true, size: 0, modTime: "2026-12-12T12:41:00Z", mode: "drwxr-xr-x", modeOctal: "0755", owner: "deploy", group: "www-data" },
      { name: "html", path: "/var/www/html", isDir: true, size: 0, modTime: "2026-12-12T14:22:00Z", mode: "drwxr-xr-x", modeOctal: "0755", owner: "deploy", group: "www-data" },
      { name: "README.md", path: "/var/www/README.md", isDir: false, size: 348, modTime: "2026-12-11T12:22:00Z", mode: "-rw-r--r--", modeOctal: "0644", owner: "root", group: "root" },
      { name: "deploy.sh", path: "/var/www/deploy.sh", isDir: false, size: 2048, modTime: "2026-12-12T10:05:00Z", mode: "-rwxr-xr-x", modeOctal: "0755", owner: "deploy", group: "www-data" },
    ],
    "/var/www/html": [
      { name: "assets", path: "/var/www/html/assets", isDir: true, size: 0, modTime: "2026-12-12T13:10:00Z", mode: "drwxr-xr-x", modeOctal: "0755", owner: "deploy", group: "www-data" },
      { name: "index.html", path: "/var/www/html/index.html", isDir: false, size: 1240, modTime: "2026-12-12T14:22:00Z", mode: "-rw-r--r--", modeOctal: "0644", owner: "deploy", group: "www-data" },
      { name: "styles.css", path: "/var/www/html/styles.css", isDir: false, size: 892, modTime: "2026-12-12T13:35:00Z", mode: "-rw-r--r--", modeOctal: "0644", owner: "deploy", group: "www-data" },
      { name: "app.js", path: "/var/www/html/app.js", isDir: false, size: 512, modTime: "2026-12-12T13:36:00Z", mode: "-rw-r--r--", modeOctal: "0644", owner: "deploy", group: "www-data" },
      { name: ".env", path: "/var/www/html/.env", isDir: false, size: 320, modTime: "2026-12-11T09:15:00Z", mode: "-rw-------", modeOctal: "0600", owner: "deploy", group: "www-data" },
    ],
    "/var/www/html/assets": [
      { name: "logo.svg", path: "/var/www/html/assets/logo.svg", isDir: false, size: 2140, modTime: "2026-12-10T11:05:00Z", mode: "-rw-r--r--", modeOctal: "0644", owner: "deploy", group: "www-data" },
      { name: "app.js", path: "/var/www/html/assets/app.js", isDir: false, size: 1024, modTime: "2026-12-12T13:36:00Z", mode: "-rw-r--r--", modeOctal: "0644", owner: "deploy", group: "www-data" },
    ],
  };
  const serverFileContents = {
    "/root/.bashrc": "# ~/.bashrc\n\nexport EDITOR=vim\nalias ll='ls -alF'\n",
    "/root/.profile": "# ~/.profile\n\nsource ~/.bashrc\n",
    "/var/www/README.md": "# Production site\n\nBuilt assets live in html/. Deploy with deploy.sh.\n",
    "/var/www/deploy.sh": "#!/usr/bin/env bash\nset -euo pipefail\nrsync -az ./ html/\n",
    "/var/www/html/index.html": "<!doctype html>\n<html lang=\"en\">\n<head>\n  <meta charset=\"utf-8\" />\n  <title>Production</title>\n  <link rel=\"stylesheet\" href=\"/styles.css\" />\n</head>\n<body>\n  <main>\n    <h1>Production is healthy</h1>\n    <p>Served by nginx on Ubuntu.</p>\n  </main>\n  <script src=\"/app.js\"></script>\n</body>\n</html>\n",
    "/var/www/html/styles.css": "body {\n  margin: 0;\n  font-family: system-ui, sans-serif;\n  background: #f8fafc;\n}\n",
    "/var/www/html/app.js": "console.log('ready');\n",
    "/var/www/html/.env": "APP_ENV=production\n",
  };

  const DEPLOY_STACKS = [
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
  const deployMockScan = {
    path: "/tmp/laravel-shop.zip",
    name: "laravel-shop.zip",
    size: 1843200,
    fileCount: 128,
    stack: "laravel",
    stackLabel: "Laravel",
    detectedSignals: ["Found artisan", "composer.json requires laravel/framework"],
    archiveRoot: "laravel-shop",
    suggestedFolder: "laravel-shop",
  };
  const deployState = {
    github: { connected: false, login: "" },
    deployments: [
      {
        id: "dep-1", serverId: "srv-1", source: "zip", stack: "laravel", mode: "managed",
        targetPath: "/var/www", rootFolder: "laravel-shop", repository: "", branch: "",
        beforeScript: "php artisan down --retry=30\n", afterScript: "php artisan migrate --force\nphp artisan config:cache\n",
        healthCheckUrl: "https://shop.example.com/health", keepReleases: 5, environment: "production",
        status: "success", message: "Deployed release 20261215-093000-a1b2 to /var/www/laravel-shop/current",
        release: "20261215-093000-a1b2",
        output: "==> Uploading archive...\n==> Before deploy\n==> Extracting laravel-shop.zip\n==> After deploy\n==> Health check passed\nRelease 20261215-093000-a1b2 is live at /var/www/laravel-shop/current",
        createdAt: "2026-12-15T09:30:00Z", updatedAt: "2026-12-15T09:30:00Z",
      },
      {
        id: "dep-2", serverId: "srv-1", source: "zip", stack: "nextjs", mode: "simple",
        targetPath: "/var/www", rootFolder: "preview-site", repository: "", branch: "",
        beforeScript: "", afterScript: "", healthCheckUrl: "https://preview.example.com/health", keepReleases: 5, environment: "production",
        status: "failed", message: "Health check failed after direct deploy.",
        release: "",
        output: "==> Uploading archive...\n==> Extracting preview-site.zip\nHealth check failed after direct deploy.",
        createdAt: "2026-12-14T18:05:00Z", updatedAt: "2026-12-14T18:05:00Z",
      },
    ],
    releases: [
      { id: "rel-1", serverId: "srv-1", targetPath: "/var/www", rootFolder: "laravel-shop", release: "20261215-093000-a1b2", active: true, createdAt: "2026-12-15T09:30:00Z" },
      { id: "rel-2", serverId: "srv-1", targetPath: "/var/www", rootFolder: "laravel-shop", release: "20261214-180500-77cd", active: false, createdAt: "2026-12-14T18:05:00Z" },
    ],
  };

  const DEPLOY_SERVICES = [
    { id: "database", label: "Database", description: "Give the app its own database and user.", engines: [{ id: "mysql", label: "MySQL" }, { id: "postgresql", label: "PostgreSQL" }, { id: "mongodb", label: "MongoDB" }, { id: "sqlite", label: "SQLite" }] },
    { id: "redis", label: "Redis", description: "Cache, sessions and queues on this server.", engines: [] },
    { id: "storage", label: "Storage", description: "Shared storage folder that survives every release.", engines: [{ id: "shared", label: "Shared folder" }, { id: "s3", label: "S3-compatible" }] },
    { id: "nginx", label: "Web server", description: "Nginx site and reverse proxy for the app.", engines: [{ id: "nginx", label: "Nginx" }, { id: "apache", label: "Apache" }, { id: "caddy", label: "Caddy" }] },
    { id: "queue", label: "Queue worker", description: "Background jobs for the app.", engines: [] },
    { id: "scheduler", label: "Scheduler", description: "Scheduled tasks every minute.", engines: [] },
  ];
  const makeMockSteps = (project) => {
    const steps = [];
    if ((project.services || []).some((svc) => svc.mode === "create")) steps.push({ id: "services", name: "Preparing services" });
    steps.push({ id: "code", name: "Getting the code" });
    steps.push({ id: "prepare", name: "Preparing the new version" });
    if ((project.beforeScript || "").trim()) steps.push({ id: "before", name: "Running Before script" });
    steps.push({ id: "build", name: "Building" });
    if ((project.afterScript || "").trim()) steps.push({ id: "after", name: "Running After script" });
    if (project.stack === "python") {
      if (project.mode === "managed") steps.push({ id: "switch", name: "Switching to the new version" });
      steps.push({ id: "serve", name: "Starting the Python app" });
      if ((project.healthCheckUrl || "").trim()) steps.push({ id: "health", name: "Checking the site is up" });
      return steps.map((step) => ({ ...step, status: "waiting", startedAt: "", durationMs: 0, message: "", log: "" }));
    }
    if ((project.healthCheckUrl || "").trim()) steps.push({ id: "health", name: "Checking the site is up" });
    if (project.mode === "managed") steps.push({ id: "switch", name: "Switching to the new version" });
    return steps.map((step) => ({ ...step, status: "waiting", startedAt: "", durationMs: 0, message: "", log: "" }));
  };
  const deployProjects = [
    {
      id: "proj-laravel", serverId: "srv-1", name: "laravel-shop", source: "github", stack: "laravel",
      repository: "demo-org/decora-shop", branch: "main", zipPath: "", zipName: "", zipSize: 0,
      private: true, mode: "managed", targetPath: "/var/www", rootFolder: "laravel-shop",
      beforeScript: "php artisan down --retry=30", afterScript: "php artisan migrate --force\nphp artisan config:cache",
      healthCheckUrl: "https://shop.example.com/health", keepReleases: 5, environment: "production",
      timeoutSecs: 300,
      services: [
        { id: "database", engine: "mysql", mode: "existing", name: "laravel_shop", confirmed: false },
        { id: "redis", mode: "existing", name: "laravel-shop", confirmed: false },
        { id: "storage", engine: "shared", mode: "existing", name: "laravel-shop", confirmed: false },
        { id: "nginx", engine: "nginx", mode: "existing", domain: "shop.example.com", confirmed: false },
        { id: "queue", mode: "existing", name: "", confirmed: false },
        { id: "scheduler", mode: "existing", name: "", confirmed: false },
      ],
      template: "push", autoDeploy: true, notifyFailure: true,
      createdAt: "2026-12-10T08:00:00Z", updatedAt: "2026-12-16T14:22:00Z",
    },
    {
      id: "proj-next", serverId: "srv-1", name: "storefront-next", source: "github", stack: "nextjs",
      repository: "demo-org/storefront-next", branch: "main", zipPath: "", zipName: "", zipSize: 0,
      private: false, mode: "simple", targetPath: "/var/www", rootFolder: "storefront-next",
      beforeScript: "", afterScript: "", healthCheckUrl: "", keepReleases: 5, environment: "production",
      timeoutSecs: 300,
      services: [{ id: "nginx", engine: "nginx", mode: "existing", domain: "store.example.com", confirmed: false }],
      template: "manual", autoDeploy: false, notifyFailure: true,
      createdAt: "2026-12-12T09:00:00Z", updatedAt: "2026-12-16T11:05:00Z",
    },
    {
      id: "proj-static", serverId: "srv-1", name: "site-static", source: "zip", stack: "static",
      repository: "", branch: "main", zipPath: "/tmp/site-static.zip", zipName: "site-static.zip", zipSize: 920000,
      private: false, mode: "managed", targetPath: "/var/www", rootFolder: "site-static",
      beforeScript: "", afterScript: "", healthCheckUrl: "", keepReleases: 5, environment: "production",
      timeoutSecs: 300, services: [], template: "manual", autoDeploy: false, notifyFailure: true,
      createdAt: "2026-12-13T10:00:00Z", updatedAt: "2026-12-13T10:00:00Z",
    },
    {
      id: "proj-docker", serverId: "srv-1", name: "demo-app-docker", source: "github", stack: "docker",
      repository: "demo-org/demo-app", branch: "main", zipPath: "", zipName: "", zipSize: 0,
      private: true, mode: "managed", targetPath: "/var/www", rootFolder: "demo-app-docker",
      beforeScript: "", afterScript: "", healthCheckUrl: "", keepReleases: 3, environment: "production",
      timeoutSecs: 600, services: [], template: "manual", autoDeploy: false, notifyFailure: true,
      createdAt: "2026-12-19T15:00:00Z", updatedAt: "2026-12-19T15:00:00Z",
    },
    {
      id: "proj-python", serverId: "srv-1", name: "scraper-api", source: "github", stack: "python",
      repository: "demo-org/scraper-api", branch: "main", zipPath: "", zipName: "", zipSize: 0,
      private: false, mode: "managed", targetPath: "/var/www", rootFolder: "scraper-api",
      beforeScript: "", afterScript: "", healthCheckUrl: "", keepReleases: 5, environment: "production",
      timeoutSecs: 300, services: [], template: "manual", autoDeploy: false, notifyFailure: true,
      createdAt: "2026-12-19T19:00:00Z", updatedAt: "2026-12-19T19:00:00Z",
    },
  ];
  try {
    if (localStorage.getItem("__deployEmpty") === "1") deployProjects.length = 0;
  } catch {}
  const stepRow = (id, name, status, durationMs, message = "", log = "") => ({
    id, name, status, startedAt: "2026-12-16T14:20:00Z", durationMs, message, log,
  });
  const deployHistories = {
    "proj-laravel": [
      {
        id: "dep-laravel-1", serverId: "srv-1", projectId: "proj-laravel", source: "github",
        sourceDetail: "demo-org/decora-shop@main · 8f2a1c4", trigger: "manual", stack: "laravel",
        mode: "managed", targetPath: "/var/www", rootFolder: "laravel-shop",
        repository: "demo-org/decora-shop", branch: "main",
        beforeScript: "php artisan down --retry=30", afterScript: "php artisan migrate --force\nphp artisan config:cache",
        healthCheckUrl: "https://shop.example.com/health", keepReleases: 5, environment: "production",
        status: "success", message: "Deployed release 20261216-142200-9f2a to /var/www/laravel-shop/current",
        release: "20261216-142200-9f2a", siteUrl: "https://shop.example.com",
        steps: [
          stepRow("code", "Getting the code", "done", 4200, "", "Cloning demo-org/decora-shop (main)…\nCloning into '/tmp/decora-deploy-…/src'...\nReceiving objects: 100% (128/128), done."),
          stepRow("prepare", "Preparing the new version", "done", 1800, "", "Prepared /var/www/laravel-shop/releases/20261216-142200-9f2a"),
          stepRow("before", "Running Before script", "done", 1200, "", "==> Before deploy\nApplication is now in maintenance mode."),
          stepRow("build", "Building", "done", 18400, "", "Installing dependencies from lock file\nGenerating optimized autoload files\nBuild complete."),
          stepRow("after", "Running After script", "done", 3900, "", "Migrating: 2026_12_10_add_orders\nConfiguration cached successfully."),
          stepRow("health", "Checking the site is up", "done", 8200, "", "Checking https://shop.example.com/health … ok"),
          stepRow("switch", "Switching to the new version", "done", 900, "", "Release 20261216-142200-9f2a is live at /var/www/laravel-shop/current"),
        ],
        log: "Cloning demo-org/decora-shop (main)…\nPrepared /var/www/laravel-shop/releases/20261216-142200-9f2a\n==> Before deploy\nApplication is now in maintenance mode.\n==> Building\nInstalling dependencies from lock file\n==> After deploy\nConfiguration cached successfully.\nChecking https://shop.example.com/health … ok\nRelease 20261216-142200-9f2a is live at /var/www/laravel-shop/current",
        durationMs: 38600, createdAt: "2026-12-16T14:22:00Z", updatedAt: "2026-12-16T14:22:40Z",
      },
      {
        id: "dep-laravel-2", serverId: "srv-1", projectId: "proj-laravel", source: "github",
        sourceDetail: "demo-org/decora-shop@main · 5b991de", trigger: "manual", stack: "laravel",
        mode: "managed", targetPath: "/var/www", rootFolder: "laravel-shop",
        repository: "demo-org/decora-shop", branch: "main",
        beforeScript: "", afterScript: "", healthCheckUrl: "https://shop.example.com/health",
        keepReleases: 5, environment: "production", status: "success",
        message: "Deployed release 20261214-180500-77cd to /var/www/laravel-shop/current",
        release: "20261214-180500-77cd", siteUrl: "https://shop.example.com",
        steps: [], log: "", durationMs: 51200,
        createdAt: "2026-12-14T18:05:00Z", updatedAt: "2026-12-14T18:05:51Z",
      },
      {
        id: "dep-laravel-3", serverId: "srv-1", projectId: "proj-laravel", source: "github",
        sourceDetail: "demo-org/decora-shop@main · c41a0f2", trigger: "manual", stack: "laravel",
        mode: "managed", targetPath: "/var/www", rootFolder: "laravel-shop",
        repository: "demo-org/decora-shop", branch: "main",
        beforeScript: "", afterScript: "", healthCheckUrl: "https://shop.example.com/health",
        keepReleases: 5, environment: "production", status: "failed",
        message: "The build failed. The log shows the exact error.",
        release: "20261213-101500-3c4d", siteUrl: "",
        steps: [
          stepRow("code", "Getting the code", "done", 3100),
          stepRow("prepare", "Preparing the new version", "done", 1500),
          stepRow("build", "Building", "failed", 8400, "The build failed. The log shows the exact error.", "npm ERR! Missing script: build"),
          stepRow("switch", "Switching to the new version", "skipped", 0, "Not run because an earlier step failed."),
        ],
        log: "Cloning demo-org/decora-shop (main)…\n==> Building\n> shop@1.0.0 build\nnpm ERR! Missing script: build\nERROR: The build failed. The log shows the exact error.",
        durationMs: 13000, createdAt: "2026-12-13T10:15:00Z", updatedAt: "2026-12-13T10:15:13Z",
      },
    ],
    "proj-next": [
      {
        id: "dep-next-1", serverId: "srv-1", projectId: "proj-next", source: "github",
        sourceDetail: "demo-org/storefront-next@main", trigger: "manual", stack: "nextjs",
        mode: "simple", targetPath: "/var/www", rootFolder: "storefront-next",
        repository: "demo-org/storefront-next", branch: "main",
        beforeScript: "", afterScript: "", healthCheckUrl: "", keepReleases: 5, environment: "production",
        status: "failed", message: "The build failed. The log shows the exact error.",
        release: "", siteUrl: "",
        steps: [
          stepRow("code", "Getting the code", "done", 2800),
          stepRow("prepare", "Preparing the new version", "done", 1100),
          stepRow("build", "Building", "failed", 7200, "The build failed. The log shows the exact error.", "Error: Cannot find module 'next'"),
        ],
        log: "Cloning demo-org/storefront-next (main)…\n==> Building\nError: Cannot find module 'next'",
        durationMs: 11100, createdAt: "2026-12-16T11:05:00Z", updatedAt: "2026-12-16T11:05:11Z",
      },
    ],
    "proj-static": [],
    "proj-docker": [],
    "proj-python": [
      {
        id: "dep-python-1", serverId: "srv-1", projectId: "proj-python", source: "github",
        sourceDetail: "demo-org/scraper-api@main · 4c1a2f9", trigger: "manual", stack: "python",
        mode: "managed", targetPath: "/var/www", rootFolder: "scraper-api",
        repository: "demo-org/scraper-api", branch: "main",
        beforeScript: "", afterScript: "", healthCheckUrl: "",
        keepReleases: 5, environment: "production",
        status: "success",
        message: "Deployed release 20261219-190500-a1b2 to /var/www/scraper-api/current",
        release: "20261219-190500-a1b2", siteUrl: "http://203.0.113.10:8102",
        steps: [
          stepRow("code", "Getting the code", "done", 3200),
          stepRow("prepare", "Preparing the new version", "done", 1200),
          stepRow("build", "Building", "done", 14000, "", "Python engine ready: uvicorn"),
          stepRow("switch", "Switching to the new version", "done", 800),
          stepRow("serve", "Starting the Python app", "done", 4500, "", "Python app is running with Uvicorn on 127.0.0.1:8100 (2 workers, app main:app).\nnginx proxy is live at http://203.0.113.10:8102"),
        ],
        log: "Detected fastapi with uvicorn (app main:app).\nPython engine ready: uvicorn\nPython app is running with Uvicorn on 127.0.0.1:8100 (2 workers, app main:app).\nnginx proxy is live at http://203.0.113.10:8102",
        durationMs: 23700, createdAt: "2026-12-19T19:05:00Z", updatedAt: "2026-12-19T19:05:24Z",
      },
    ],
  };
  let deployJobSeq = 0;
  let deployCurrentJob = null;
  const latestDeployment = (projectId) => {
    const rows = deployHistories[projectId] || [];
    return rows.length ? rows[0] : null;
  };
  function mockServiceStatus(cfg) {
    const mode = cfg.mode || "existing";
    const base = { id: cfg.id, engine: cfg.engine || "", mode, name: cfg.name || "laravel_shop", installed: true, existing: true, active: true };
    if (mode === "skip") return { ...base, status: "missing", message: "Skipped" };
    if (cfg.id === "database") {
      if (mode === "create") return { ...base, existing: false, status: "needs_setup", message: `Will create database ${cfg.name} and user ${cfg.name} in ${cfg.engine || "MySQL"}.` };
      return { ...base, status: "ready", message: `Existing database ${cfg.name} will be reused.` };
    }
    if (mode === "create") return { ...base, existing: false, status: "needs_setup", message: `${cfg.id} will be configured with the deploy.` };
    return { ...base, status: "ready", message: `${cfg.id} is ready and will be reused.` };
  }
  function makeMockJob(project, overrides = {}) {
    deployJobSeq += 1;
    const steps = makeMockSteps(project);
    return {
      id: `job-${deployJobSeq}`, projectId: project.id, projectName: project.name, serverId: "srv-1",
      stack: project.stack, sourceDetail: project.source === "zip" ? project.zipName : `${project.repository}@${project.branch}`,
      status: "running", message: "Starting deployment…", release: `20261217-021${deployJobSeq}00-a${deployJobSeq}f`,
      siteUrl: "", steps, log: "", startedAt: "2026-12-17T02:10:00Z", durationMs: 0,
      ...overrides,
    };
  }

  // ---- Domains mock ----
  function daysBetweenDates(date) {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(date || "")) return undefined;
    const [y, m, d] = date.split("-").map(Number);
    const expiry = Date.UTC(y, m - 1, d);
    const today = Date.UTC(2026, 11, 17);
    return Math.round((expiry - today) / 86400000);
  }
  function domainStatusForDays(days) {
    if (days === undefined) return "unknown";
    if (days < 0) return "expired";
    if (days <= 7) return "critical";
    if (days <= 30) return "soon";
    return "safe";
  }
  const domainSslFor = (host, opts = {}) => {
    const ok = opts.ok !== false;
    const notAfter = opts.notAfter || "2027-02-25T00:00:00Z";
    const daysLeft = daysBetweenDates(notAfter.slice(0, 10));
    return {
      checkedAt: opts.checkedAt || "2026-12-17T09:20:00Z",
      ok,
      issuer: opts.issuer || (ok ? "CN=Cloudflare Inc ECC CA-3, O=Cloudflare, Inc., C=US" : "CN=R3, O=Let's Encrypt"),
      notBefore: opts.notBefore || "2026-11-27T00:00:00Z",
      notAfter,
      sans: opts.sans || [host, `www.${host}`],
      errorMessage: opts.errorMessage || (ok ? "" : "Certificate verification failed: x509: certificate has expired or is not yet valid"),
      daysLeft,
      status: ok ? domainStatusForDays(daysLeft) : "problem",
    };
  };
  const mkDomain = (id, name, registrar, expiryDate, autoRenew, serverId, serverName, siteName, notes, sslOpts) => {
    const daysLeft = expiryDate ? daysBetweenDates(expiryDate) : undefined;
    return {
      id, name, registrar, expiryDate: expiryDate || undefined, autoRenew,
      serverId: serverId || undefined, serverName: serverName || undefined,
      siteName: siteName || undefined, notes: notes || undefined,
      daysLeft, expiryStatus: domainStatusForDays(daysLeft),
      ssl: sslOpts ? domainSslFor(name, sslOpts) : undefined,
      createdAt: "2026-01-10T10:00:00Z", updatedAt: "2026-12-17T09:20:00Z",
    };
  };
  let domainRecords = [
    mkDomain("dom-1", "demo-shop.com", "Cloudflare", "2027-01-05", "on", "srv-1", "demo-server", "demo-shop", "Primary shop domain", { notAfter: "2027-02-25T00:00:00Z" }),
    mkDomain("dom-2", "decora.example.com", "Namecheap", "2026-12-24", "off", "srv-1", "demo-server", "Decora site", "", { ok: false, notAfter: "2026-12-23T00:00:00Z" }),
    mkDomain("dom-3", "shop.example.org", "Porkbun", "2026-12-15", "off", "srv-2", "demo-staging", "demo-staging shop", "", { notAfter: "2027-01-20T00:00:00Z" }),
    mkDomain("dom-4", "api.example.org", "Cloudflare", "2027-08-19", "on", "srv-1", "demo-server", "API", "", { notAfter: "2027-04-30T00:00:00Z", checkedAt: "2026-12-17T09:00:00Z" }),
    mkDomain("dom-5", "notes.example.net", "Dynadot", "", "unknown", "", "", "Notes wiki", "", null),
  ];
  let domainAlerts = [
    { id: "alert-1", domainId: "dom-2", domainName: "decora.example.com", kind: "domain", thresholdDays: 7, expiryDate: "2026-12-24", firedAt: "2026-12-17T08:00:00Z" },
    { id: "alert-2", domainId: "dom-3", domainName: "shop.example.org", kind: "domain", thresholdDays: 1, expiryDate: "2026-12-15", firedAt: "2026-12-16T08:05:00Z" },
    { id: "alert-3", domainId: "dom-1", domainName: "demo-shop.com", kind: "domain", thresholdDays: 30, expiryDate: "2027-01-05", firedAt: "2026-12-06T08:00:00Z", dismissedAt: "2026-12-10T08:00:00Z" },
  ];
  try {
    if (localStorage.getItem("__domainsEmpty") === "1") {
      domainRecords = [];
      domainAlerts = [];
    }
  } catch {}
  const cloneDomain = (domain) => ({
    ...domain,
    ssl: domain.ssl ? { ...domain.ssl, sans: [...domain.ssl.sans] } : undefined,
  });
  const domainRdapFor = (domain) => ({
    checkedAt: "2026-12-17T09:30:00Z",
    ok: true,
    source: "rdap",
    registrar: domain.registrar === "Cloudflare" ? "Cloudflare, Inc." : domain.registrar || "Cloudflare, Inc.",
    createdDate: "2021-01-05T00:00:00Z",
    expiryDate: domain.expiryDate || "2027-01-05T00:00:00Z",
    status: ["client transfer prohibited", "client update prohibited"],
    nameServers: ["dana.ns.cloudflare.com", "rob.ns.cloudflare.com"],
    errorMessage: "",
    cached: false,
  });
  const domainDnsFor = (domain) => ({
    checkedAt: "2026-12-17T09:35:00Z",
    ok: true,
    records: {
      A: ["203.0.113.20"],
      AAAA: ["2400:cb00:2048:1::681c:1"],
      CNAME: domain.id === "dom-1" ? ["proxy.example.net"] : [],
      MX: ["10 mail.example.com", "20 backup.example.com"],
      TXT: ["v=spf1 include:_spf.cloudflare.com ~all", "google-site-verification=decora-demo"],
      NS: ["dana.ns.cloudflare.com", "rob.ns.cloudflare.com"],
    },
    errorMessage: "",
    cached: false,
  });
  const mockDomainDetail = (id) => {
    const domain = domainRecords.find((item) => item.id === id);
    if (!domain) throw new Error("domain not found");
    return {
      domain: cloneDomain(domain),
      ssl: domain.ssl ? { ...domain.ssl, sans: [...domain.ssl.sans] } : undefined,
      rdap: domainRdapFor(domain),
      dns: domainDnsFor(domain),
      alerts: domainAlerts.filter((alert) => alert.domainId === id).map((alert) => ({ ...alert })),
    };
  };
  const mockDomainSummary = () => {
    const summary = {
      total: domainRecords.length, expiringSoon: 0, expired: 0,
      sslExpiringSoon: 0, sslExpired: 0, autoRenewOff: 0, activeAlerts: 0,
    };
    for (const domain of domainRecords) {
      if (domain.daysLeft !== undefined) {
        if (domain.daysLeft < 0) summary.expired++;
        else if (domain.daysLeft <= 30) summary.expiringSoon++;
      }
      if (domain.ssl && domain.ssl.daysLeft !== undefined) {
        if (domain.ssl.daysLeft < 0) summary.sslExpired++;
        else if (domain.ssl.daysLeft <= 30) summary.sslExpiringSoon++;
      }
      if (domain.autoRenew === "off") summary.autoRenewOff++;
    }
    summary.activeAlerts = domainAlerts.filter((alert) => !alert.dismissedAt).length;
    return summary;
  };
  const mockNormalizeName = (raw) => {
    const trimmed = String(raw || "").trim();
    if (!trimmed) return { normalized: "", valid: false, error: "Enter a domain name." };
    if (/[\s/\\:?#@]/.test(trimmed)) return { normalized: trimmed.toLowerCase(), valid: false, error: "Enter a domain like example.com." };
    const normalized = trimmed.replace(/\.+$/, "").toLowerCase();
    const labels = normalized.split(".");
    const valid = normalized.length <= 253 && labels.length >= 2 &&
      labels.every((label) => label.length > 0 && label.length <= 63 && /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$/.test(label)) &&
      labels[labels.length - 1].length >= 2;
    return valid
      ? { normalized, valid: true, error: "" }
      : { normalized, valid: false, error: "Enter a domain like example.com." };
  };
  const splitImportCsv = (line, delimiter) => {
    const out = [];
    let current = "";
    let quoted = false;
    for (let i = 0; i < line.length; i += 1) {
      const char = line[i];
      if (char === '"') {
        if (quoted && line[i + 1] === '"') { current += '"'; i += 1; }
        else quoted = !quoted;
      } else if (char === delimiter && !quoted) {
        out.push(current.trim());
        current = "";
      } else {
        current += char;
      }
    }
    out.push(current.trim());
    return out;
  };
  const parseDomainImport = (text) => {
    const lines = String(text || "").replace(/^\uFEFF/, "").replace(/\r\n/g, "\n").split("\n");
    const rows = [];
    let rowNumber = 0;
    let headerSeen = false;
    for (const rawLine of lines) {
      const line = rawLine.trim();
      if (!line || line.startsWith("#")) continue;
      const delimiter = line.includes(",") ? "," : line.includes("\t") ? "\t" : "";
      const fields = delimiter ? splitImportCsv(line, delimiter) : [line];
      if (!headerSeen && ["domain", "domain name", "name"].includes((fields[0] || "").toLowerCase())) {
        headerSeen = true;
        continue;
      }
      rowNumber += 1;
      const row = { row: rowNumber, raw: line, name: "", registrar: "", expiry: "", autoRenew: "unknown", error: "" };
      const nameCheck = mockNormalizeName(fields[0] || "");
      if (!nameCheck.valid) row.error = nameCheck.error;
      else row.name = nameCheck.normalized;
      if (fields[1]) row.registrar = fields[1];
      if (fields[2]) {
        const value = fields[2].trim();
        if (!/^\d{4}-\d{2}-\d{2}$/.test(value) || daysBetweenDates(value) === undefined) {
          row.error = row.error || "expiry date must look like 2027-01-16";
        } else {
          row.expiry = value;
        }
      }
      if (fields[3]) {
        const value = fields[3].trim().toLowerCase();
        if (["on", "yes", "true", "1"].includes(value)) row.autoRenew = "on";
        else if (["off", "no", "false", "0"].includes(value)) row.autoRenew = "off";
        else if (["unknown", "don't know", "dont know", "?", "n/a"].includes(value)) row.autoRenew = "unknown";
        else row.error = row.error || "auto-renew must be on, off or unknown";
      }
      rows.push(row);
    }
    return rows;
  };
  const previewDomainImport = (text) => {
    const rows = parseDomainImport(text);
    const existing = new Set(domainRecords.map((item) => item.name));
    const seen = new Set();
    let newCount = 0;
    let duplicates = 0;
    let invalid = 0;
    const invalidRows = [];
    for (const row of rows) {
      if (row.error) {
        invalid += 1;
        invalidRows.push({ row: row.row, value: row.raw, status: "invalid", message: row.error });
        continue;
      }
      if (existing.has(row.name) || seen.has(row.name)) {
        duplicates += 1;
        continue;
      }
      seen.add(row.name);
      newCount += 1;
    }
    return { total: rows.length, new: newCount, duplicates, invalid, invalidRows };
  };
  let domainJobSeq = 0;
  const domainJobs = {};
  const domainJobTimers = {};
  function emitDomainEvent(name, payload) {
    const handlers = window.__events?.[name] || [];
    for (const handler of handlers) handler({ ...payload });
  }
  function scheduleDomainJob(initial, snapshots, finalStatus, message) {
    domainJobs[initial.id] = { ...initial };
    const timers = [];
    domainJobTimers[initial.id] = timers;
    let index = 0;
    const tick = () => {
      const current = domainJobs[initial.id];
      if (!current || current.status === "cancelled") return;
      if (index < snapshots.length) {
        const snap = { ...snapshots[index], status: "running" };
        index += 1;
        domainJobs[initial.id] = snap;
        emitDomainEvent("domains:job", snap);
        timers.push(window.setTimeout(tick, 90));
      } else {
        const final = {
          ...current,
          status: finalStatus,
          message,
          done: initial.total,
          finishedAt: new Date().toISOString(),
        };
        domainJobs[initial.id] = final;
        emitDomainEvent("domains:job", final);
      }
    };
    timers.push(window.setTimeout(tick, 120));
  }
  try {
    window.__clearDomains = () => {
      domainRecords = [];
      domainAlerts = [];
    };
  } catch {}

  // ---- Backups mock ----
  const backupNowIso = "2026-12-17T10:00:00Z";
  const backupLocalDir = "/Users/me/Library/Application Support/Decora/data/backups";
  const backupRemoteDir = "/var/backups/decora";
  const checksumOf = (char) => char.repeat(64);
  const backupJobDefs = [
    {
      id: "bj-pg", name: "PostgreSQL nightly", type: "database", serverId: "srv-1", destination: "server",
      databaseRef: { databaseId: "db-1", engine: "postgresql", database: "decora", host: "127.0.0.1", port: 5432, username: "app" },
      scheduleKind: "daily", scheduleTime: "02:00", scheduleWeekday: 0,
      targetLocalDir: "", targetRemoteDir: backupRemoteDir,
      keepLastN: 7, keepDays: 30, compression: true, enabled: true,
      overdue: false, nextDue: "2026-12-18T02:00:00Z",
      createdAt: "2026-12-01T09:00:00Z", updatedAt: backupNowIso,
    },
    {
      id: "bj-mysql", name: "MySQL analytics", type: "database", serverId: "srv-1", destination: "local",
      databaseRef: { databaseId: "db-3", engine: "mysql", database: "analytics", host: "203.0.113.11", port: 3306, username: "root" },
      scheduleKind: "daily", scheduleTime: "03:30", scheduleWeekday: 0,
      targetLocalDir: backupLocalDir, targetRemoteDir: "",
      keepLastN: 3, keepDays: 14, compression: true, enabled: true,
      overdue: true, overdueReason: "No successful backup in 48 hours", nextDue: "2026-12-18T03:30:00Z",
      createdAt: "2026-12-01T09:00:00Z", updatedAt: backupNowIso,
    },
    {
      id: "bj-staging", name: "demo-staging DB dump", type: "database", serverId: "srv-2", destination: "server",
      databaseRef: { databaseId: "db-4", engine: "postgresql", database: "staging", host: "203.0.113.11", port: 5432, username: "deploy" },
      scheduleKind: "weekly", scheduleTime: "05:00", scheduleWeekday: 0,
      targetLocalDir: "", targetRemoteDir: "/var/backups/staging",
      keepLastN: 2, keepDays: 7, compression: true, enabled: true,
      overdue: false, nextDue: "2026-12-19T05:00:00Z",
      createdAt: "2026-12-05T09:00:00Z", updatedAt: backupNowIso,
    },
    {
      id: "bj-files", name: "Shop storage files", type: "files", serverId: "srv-1", destination: "s3", s3Endpoint: "https://s3.example.com", s3Region: "us-east-1", s3Bucket: "decora-backups", s3Prefix: "production", s3CredentialsStored: true,
      sourcePath: "/var/www/demo-shop/current/storage", excludePatterns: ["*.log", "cache"],
      scheduleKind: "daily", scheduleTime: "04:00", scheduleWeekday: 0,
      targetLocalDir: "", targetRemoteDir: "",
      keepLastN: 2, keepDays: 0, compression: true, enabled: true,
      overdue: false, nextDue: "2026-12-18T04:00:00Z",
      createdAt: "2026-12-02T09:00:00Z", updatedAt: backupNowIso,
    },
    {
      id: "bj-manual", name: "Manual database dump", type: "database", serverId: "srv-1", destination: "google_drive",
      gdriveFolderId: "1AbCdEfGhIjKlMnOpQrStUvWxYz", gdriveCredentialsStored: true,
      databaseRef: { databaseId: "db-1", engine: "postgresql", database: "decora", host: "127.0.0.1", port: 5432, username: "app" },
      scheduleKind: "manual", scheduleTime: "02:00", scheduleWeekday: 0,
      targetLocalDir: "", targetRemoteDir: "",
      keepLastN: 0, keepDays: 0, compression: true, enabled: false,
      overdue: false, nextDue: "",
      createdAt: "2026-12-10T09:00:00Z", updatedAt: backupNowIso,
    },
  ];
  let backupRuns = [
    {
      id: "run-pg-2", jobId: "bj-pg", jobName: "PostgreSQL nightly", serverId: "srv-1", serverName: "demo-server",
      trigger: "scheduled", status: "success", scheduledFor: "2026-12-17T02:00:00Z",
      startedAt: "2026-12-17T02:00:05Z", finishedAt: "2026-12-17T02:01:20Z", durationMs: 75000,
      sizeBytes: 52428800, checksumSha256: checksumOf("a"),
      localPath: `${backupLocalDir}/backup-postgresql-nightly-20261217-020005-a1b2c3d4.dump`,
      remotePath: `${backupRemoteDir}/backup-postgresql-nightly-20261217-020005-a1b2c3d4.dump`,
      fileName: "backup-postgresql-nightly-20261217-020005-a1b2c3d4.dump",
      errorMessage: "", errorDetail: "", verified: true, createdByApp: true,
    },
    {
      id: "run-pg-1", jobId: "bj-pg", jobName: "PostgreSQL nightly", serverId: "srv-1", serverName: "demo-server",
      trigger: "scheduled", status: "success", scheduledFor: "2026-12-16T02:00:00Z",
      startedAt: "2026-12-16T02:00:04Z", finishedAt: "2026-12-16T02:01:15Z", durationMs: 71000,
      sizeBytes: 52100000, checksumSha256: checksumOf("b"),
      localPath: `${backupLocalDir}/backup-postgresql-nightly-20261216-020004-9f8e7d6c.dump`,
      remotePath: `${backupRemoteDir}/backup-postgresql-nightly-20261216-020004-9f8e7d6c.dump`,
      fileName: "backup-postgresql-nightly-20261216-020004-9f8e7d6c.dump",
      errorMessage: "", errorDetail: "", verified: true, createdByApp: true,
    },
    {
      id: "run-mysql-2", jobId: "bj-mysql", jobName: "MySQL analytics", serverId: "srv-1", serverName: "demo-server",
      trigger: "manual", status: "failed", scheduledFor: "",
      startedAt: "2026-12-17T08:15:02Z", finishedAt: "2026-12-17T08:15:04Z", durationMs: 2100,
      sizeBytes: 0, checksumSha256: "", localPath: "", remotePath: "", fileName: "",
      errorMessage: "Database password was refused.",
      errorDetail: "mysqldump: Got error: 1045: Access denied for user 'root'@'203.0.113.11' (using password: YES) when trying to connect",
      verified: false, createdByApp: true,
    },
    {
      id: "run-mysql-1", jobId: "bj-mysql", jobName: "MySQL analytics", serverId: "srv-1", serverName: "demo-server",
      trigger: "scheduled", status: "success", scheduledFor: "2026-12-14T03:30:00Z",
      startedAt: "2026-12-14T03:30:04Z", finishedAt: "2026-12-14T03:31:02Z", durationMs: 58000,
      sizeBytes: 134217728, checksumSha256: checksumOf("c"),
      localPath: `${backupLocalDir}/backup-mysql-analytics-20261214-033004-3d4e5f6a.sql`,
      remotePath: `${backupRemoteDir}/backup-mysql-analytics-20261214-033004-3d4e5f6a.sql`,
      fileName: "backup-mysql-analytics-20261214-033004-3d4e5f6a.sql",
      errorMessage: "", errorDetail: "", verified: true, createdByApp: true,
    },
    {
      id: "run-files-1", jobId: "bj-files", jobName: "Shop storage files", serverId: "srv-1", serverName: "demo-server",
      trigger: "scheduled", status: "success", scheduledFor: "2026-12-17T04:00:00Z",
      startedAt: "2026-12-17T04:00:02Z", finishedAt: "2026-12-17T04:00:43Z", durationMs: 41200,
      sizeBytes: 298844160, checksumSha256: checksumOf("d"),
      localPath: "", remotePath: "",
      destination: "s3", destinationDetail: "s3://decora-backups/production/backup-shop-storage-files-20261217-040002-b2c3d4e5.tar.gz",
      fileName: "backup-shop-storage-files-20261217-040002-b2c3d4e5.tar.gz",
      errorMessage: "", errorDetail: "", verified: true, createdByApp: true,
    },
    {
      id: "run-files-2", jobId: "bj-files", jobName: "Shop storage files", serverId: "srv-1", serverName: "demo-server",
      trigger: "scheduled", status: "success", scheduledFor: "2026-12-16T04:00:00Z",
      startedAt: "2026-12-16T04:00:02Z", finishedAt: "2026-12-16T04:00:40Z", durationMs: 38100,
      sizeBytes: 296000000, checksumSha256: checksumOf("e"),
      localPath: `${backupLocalDir}/backup-shop-storage-files-20261216-040002-a7b8c9d0.tar.gz`,
      remotePath: `${backupRemoteDir}/backup-shop-storage-files-20261216-040002-a7b8c9d0.tar.gz`,
      fileName: "backup-shop-storage-files-20261216-040002-a7b8c9d0.tar.gz",
      errorMessage: "", errorDetail: "", verified: true, createdByApp: true,
    },
    {
      id: "run-files-3", jobId: "bj-files", jobName: "Shop storage files", serverId: "srv-1", serverName: "demo-server",
      trigger: "scheduled", status: "success", scheduledFor: "2026-12-15T04:00:00Z",
      startedAt: "2026-12-15T04:00:03Z", finishedAt: "2026-12-15T04:00:39Z", durationMs: 36500,
      sizeBytes: 294000000, checksumSha256: checksumOf("f"),
      localPath: `${backupLocalDir}/backup-shop-storage-files-20261215-040003-0e1f2a3b.tar.gz`,
      remotePath: `${backupRemoteDir}/backup-shop-storage-files-20261215-040003-0e1f2a3b.tar.gz`,
      fileName: "backup-shop-storage-files-20261215-040003-0e1f2a3b.tar.gz",
      errorMessage: "", errorDetail: "", verified: true, createdByApp: true,
    },
  ];
  let backupRestores = [];
  let backupMissed = [
    {
      jobId: "bj-mysql", jobName: "MySQL analytics", serverId: "srv-1", serverName: "demo-server",
      scheduledFor: "2026-12-17T03:30:00Z", scheduleKind: "daily", scheduleTime: "03:30", scheduleWeekday: 0,
    },
  ];
  try {
    if (localStorage.getItem("__backupsEmpty") === "1") {
      backupJobDefs.length = 0;
      backupRuns = [];
      backupRestores = [];
      backupMissed = [];
    }
  } catch {}
  const cloneBackupRun = (run) => (run ? { ...run } : undefined);
  const cloneBackupJob = (job) => ({
    ...job,
    databaseRef: job.databaseRef ? { ...job.databaseRef } : undefined,
    excludePatterns: job.excludePatterns ? [...job.excludePatterns] : undefined,
  });
  const backupJobById = (id) => backupJobDefs.find((job) => job.id === id);
  const backupServerName = (serverId) => servers.find((server) => server.id === serverId)?.name;
  const decorateBackupJob = (job) => {
    const runs = backupRuns
      .filter((run) => run.jobId === job.id && !run.deletedAt)
      .sort((a, b) => (a.startedAt < b.startedAt ? 1 : -1));
    const lastRun = runs[0] ? { ...runs[0] } : undefined;
    return {
      ...cloneBackupJob(job),
      serverName: backupServerName(job.serverId),
      lastRun,
      lastFailed: lastRun?.status === "failed",
    };
  };
  const backupSummaryMock = () => {
    const jobs = backupJobDefs.map(decorateBackupJob);
    const summary = {
      totalJobs: jobs.length,
      runningJobs: jobs.filter((job) => job.lastRun?.status === "running").length,
      failedLastJobs: jobs.filter((job) => job.lastFailed).length,
      overdueJobs: jobs.filter((job) => job.overdue).length,
      missedDue: backupMissed.length,
    };
    const successes = backupRuns
      .filter((run) => run.status === "success" && !run.deletedAt)
      .sort((a, b) => ((a.finishedAt || a.startedAt) < (b.finishedAt || b.startedAt) ? 1 : -1));
    if (successes[0]) {
      summary.lastSuccessAt = successes[0].finishedAt || successes[0].startedAt;
      summary.lastSuccessJob = successes[0].jobName;
      summary.lastSuccessRunId = successes[0].id;
    }
    return summary;
  };
  let backupJobSeq = 0;
  let backupRunSeq = 0;
  let backupRestoreSeq = 0;
  const backupRunTimers = {};
  const backupRestoreTimers = {};
  function emitBackupEvent(name, payload) {
    const handlers = window.__events?.[name] || [];
    for (const handler of handlers) handler({ ...payload });
  }
  function simulateBackupRun(run) {
    const phases = ["queued", "dump", "checksum", "download", "verify", "move", "done"];
    let index = 0;
    const step = () => {
      const current = backupRuns.find((item) => item.id === run.id);
      if (!current || current.status !== "running") return;
      const phase = phases[index];
      index += 1;
      if (phase === "done") {
        const finished = new Date().toISOString();
        const fileName = `backup-live-${current.id}.dump`;
        Object.assign(current, {
          status: "success",
          finishedAt: finished,
          durationMs: 1800,
          sizeBytes: 41943040,
          checksumSha256: checksumOf("9"),
          localPath: `${backupLocalDir}/${fileName}`,
          remotePath: `${backupRemoteDir}/${fileName}`,
          fileName,
          verified: true,
          errorMessage: "",
          errorDetail: "",
        });
        emitBackupEvent("backups:progress", {
          runId: run.id, jobId: run.jobId, serverId: run.serverId,
          phase: "done", status: "success", message: "Backup complete",
        });
        emitBackupEvent("backups:run", { ...current });
        return;
      }
      emitBackupEvent("backups:progress", {
        runId: run.id, jobId: run.jobId, serverId: run.serverId,
        phase,
        bytesDone: phase === "download" ? 20971520 : 0,
        bytesTotal: phase === "download" ? 41943040 : 0,
        message: phase === "dump" ? "Running backup on demo-server" : phase,
      });
      backupRunTimers[run.id] = window.setTimeout(step, 260);
    };
    step();
  }
  function simulateBackupRestore(restore) {
    const steps = [
      { delay: 180, phase: "safety", message: "Taking a safety backup of the target" },
      { delay: 480, phase: "upload", message: "Uploading the backup to the target server" },
      { delay: 780, phase: "restore", message: `Restoring into ${restore.targetDatabase}` },
      { delay: 1080, phase: "verify", message: "Checking the restored database" },
      { delay: 1380, phase: "done", message: "Restore complete." },
    ];
    const timers = [];
    backupRestoreTimers[restore.id] = timers;
    for (const step of steps) {
      timers.push(window.setTimeout(() => {
        const current = backupRestores.find((item) => item.id === restore.id);
        if (!current || current.status !== "running") return;
        if (step.phase === "done") {
          current.status = "success";
          current.finishedAt = new Date().toISOString();
          current.verified = true;
          current.message = restore.targetEngine === "redis"
            ? "RDB file placed. Restart Redis manually."
            : "Restore complete.";
          emitBackupEvent("backups:progress", {
            restoreId: restore.id, runId: restore.runId, phase: "done",
            status: "success", message: current.message,
          });
          emitBackupEvent("backups:restore", { ...current });
        } else {
          emitBackupEvent("backups:progress", {
            restoreId: restore.id, runId: restore.runId, phase: step.phase,
            message: step.message, bytesDone: step.phase === "upload" ? 1048576 : 0,
            bytesTotal: step.phase === "upload" ? 52428800 : 0,
          });
        }
      }, step.delay));
    }
  }

  let mockMysqlVariant = "";
  let mockMongoInstalled = false;

  // ---- Agent Connect mock ----
  const agentDefaultModels = {
    anthropic: [
      { id: "claude-sonnet-4-5", label: "Claude Sonnet 4.5", inputPerMillion: 3, outputPerMillion: 15 },
      { id: "claude-opus-4-1", label: "Claude Opus 4.1", inputPerMillion: 15, outputPerMillion: 75 },
      { id: "claude-haiku-4-5", label: "Claude Haiku 4.5", inputPerMillion: 1, outputPerMillion: 5 },
    ],
    openai: [
      { id: "gpt-5", label: "GPT-5" },
      { id: "gpt-4.1", label: "GPT-4.1" },
      { id: "gpt-4o", label: "GPT-4o" },
    ],
    gemini: [{ id: "gemini-2.5-pro", label: "Gemini 2.5 Pro" }, { id: "gemini-2.5-flash", label: "Gemini 2.5 Flash" }],
    openrouter: [{ id: "anthropic/claude-sonnet-4", label: "Claude Sonnet 4" }, { id: "openai/gpt-4.1", label: "GPT-4.1" }],
    deepseek: [{ id: "deepseek-chat", label: "DeepSeek Chat" }, { id: "deepseek-reasoner", label: "DeepSeek Reasoner" }],
    groq: [{ id: "llama-3.3-70b-versatile", label: "Llama 3.3 70B" }],
    mistral: [{ id: "mistral-large-latest", label: "Mistral Large" }],
    xai: [{ id: "grok-4", label: "Grok 4" }],
    together: [{ id: "meta-llama/Llama-3.3-70B-Instruct-Turbo", label: "Llama 3.3 70B Turbo" }],
    custom: [],
  };
  const mockAgentModelVision = (providerId, modelId) => {
    if (providerId === "anthropic" || providerId === "gemini") return true;
    if (providerId === "deepseek") return false;
    const m = String(modelId).toLowerCase();
    return ["vision", "gpt-4o", "gpt-4.1", "gpt-5", "claude", "gemini", "o3", "o4", "grok-4"].some((key) => m.includes(key));
  };
  const mockAgentModelsFor = (providerId) =>
    (agentDefaultModels[providerId] || []).map((model) => ({
      ...model,
      supportsImages: mockAgentModelVision(providerId, model.id),
    }));
  const mockAgentProviders = [
    ["anthropic", "Claude", "anthropic", "Anthropic Claude models.", "https://api.anthropic.com", false, true],
    ["openai", "OpenAI / ChatGPT", "openai", "OpenAI GPT and reasoning models.", "https://api.openai.com/v1", false, true],
    ["gemini", "Google Gemini", "gemini", "Google Gemini models.", "https://generativelanguage.googleapis.com", false, true],
    ["openrouter", "OpenRouter", "openai-compatible", "Many providers through one OpenRouter key.", "https://openrouter.ai/api/v1", false, true],
    ["deepseek", "DeepSeek", "openai-compatible", "DeepSeek chat and reasoning models.", "https://api.deepseek.com/v1", false, true],
    ["groq", "Groq", "openai-compatible", "Fast open models on Groq.", "https://api.groq.com/openai/v1", false, true],
    ["mistral", "Mistral", "openai-compatible", "Mistral models.", "https://api.mistral.ai/v1", false, true],
    ["xai", "xAI Grok", "openai-compatible", "xAI Grok models.", "https://api.x.ai/v1", false, true],
    ["together", "Together AI", "openai-compatible", "Open models hosted by Together AI.", "https://api.together.xyz/v1", false, true],
    ["custom", "Custom OpenAI-compatible", "openai-compatible", "Any OpenAI-compatible endpoint (for example Command Code).", "", true, false],
  ].map(([id, label, kind, description, baseUrl, custom, requiresKey]) => ({
    id, label, kind, description, custom, requiresKey, baseUrl, defaultBaseUrl: baseUrl,
    defaultModels: mockAgentModelsFor(id), models: mockAgentModelsFor(id),
    configured: id === "anthropic" || id === "deepseek", keyStored: id === "anthropic" || id === "deepseek",
  }));
  const mockAgentSettings = {
    serverId: "srv-1", provider: "anthropic", model: "claude-sonnet-4-5", effort: "medium",
    tokenCap: 200000, costCapUsd: 5,
    permissions: {
      overview: { read: true, write: false, deploy: false, delete: false },
      files: { read: true, write: true, deploy: false, delete: true },
      databases: { read: true, write: true, deploy: false, delete: false },
      backups: { read: true, write: true, deploy: false, delete: false },
      deploy: { read: true, write: false, deploy: true, delete: false },
      quick_actions: { read: true, write: false, deploy: false, delete: false },
      processes: { read: true, write: true, deploy: false, delete: false },
    },
    databaseAllowlist: ["db-1"], sensitiveBlocklist: ["users.password", "audit_logs"],
    updatedAt: "2026-12-18T09:00:00Z",
  };
  let mockAgentMessages = [
    { id: "msg-1", conversationId: "conv-1", role: "user", content: "Why is the queue worker stopped? Check its config and old log file.", tokensIn: 0, tokensOut: 0, costUsd: 0, model: "", createdAt: "2026-12-18T09:10:00Z" },
    { id: "msg-2", conversationId: "conv-1", role: "assistant", content: "### Queue worker check\n\nThe queue worker is stopped and `REDIS_QUEUE` is missing from `/var/www/app/.env`. I also found an old log file to remove.\n\n| Item | Finding |\n| --- | --- |\n| Service | **inactive** |\n| Environment | `REDIS_QUEUE` missing |\n| Disk | old log uses 42 MB |\n\n```bash\nsystemctl status queue-worker --no-pager\n```\n\nI prepared two changes for your approval below.", tokensIn: 1800, tokensOut: 240, costUsd: 0.009, model: "claude-sonnet-4-5", createdAt: "2026-12-18T09:10:05Z" },
  ];
  let mockAgentActions = [
    {
      id: "act-1", conversationId: "conv-1", serverId: "srv-1", tool: "files_write", module: "files", access: "write",
      title: "Update .env queue config", reason: "Queue worker is stopped because REDIS_QUEUE is missing from the app environment.",
      arguments: JSON.stringify({ path: "/var/www/app/.env", content: "REDIS_QUEUE=default\n", reason: "Queue worker is stopped because REDIS_QUEUE is missing from the app environment." }),
      preview: "Write /var/www/app/.env (19 bytes). Existing content is snapshotted for rollback.",
      diff: "--- before (1 lines)\n+++ after (1 lines)\n- APP_ENV=production\n+ REDIS_QUEUE=default",
      risk: "medium", destructive: false, status: "pending", rollbackSupported: true,
      createdAt: "2026-12-18T09:10:06Z",
    },
    {
      id: "act-2", conversationId: "conv-1", serverId: "srv-1", tool: "files_delete", module: "files", access: "delete",
      title: "Delete old queue log", reason: "The old queue log is no longer needed and uses 42 MB on the disk.",
      arguments: JSON.stringify({ path: "/var/www/app/storage/logs/old.log", reason: "The old queue log is no longer needed and uses 42 MB on the disk." }),
      preview: "Permanently remove /var/www/app/storage/logs/old.log. A snapshot is captured for rollback.",
      diff: "", risk: "high", destructive: true, status: "pending", rollbackSupported: true,
      createdAt: "2026-12-18T09:10:07Z",
    },
    {
      id: "act-3", conversationId: "conv-1", serverId: "srv-1", tool: "service_action", module: "processes", access: "write",
      title: "Restart queue worker", reason: "Apply the environment change after the owner approved it.",
      arguments: JSON.stringify({ name: "queue-worker", action: "restart", reason: "Apply the environment change after the owner approved it." }),
      preview: "Run systemctl restart for queue-worker.", diff: "", risk: "medium", destructive: false,
      result: JSON.stringify({ output: "queue-worker restarted", message: "Restarted queue-worker", exitCode: 0 }),
      healthStatus: "healthy · load 0.42 · memory 1.2 GB · CPU 12.5%", status: "succeeded",
      rollbackSupported: false, createdAt: "2026-12-18T08:40:00Z", completedAt: "2026-12-18T08:40:04Z",
    },
    {
      id: "act-4", conversationId: "conv-1", serverId: "srv-1", tool: "database_execute", module: "databases", access: "write",
      title: "Update user roles in appdb", reason: "Promote the requested operations account to admin as requested.",
      arguments: JSON.stringify({ database: "db-1", statement: "UPDATE users SET role = 'admin'", reason: "Promote the requested operations account to admin as requested." }),
      preview: "Execute SQL on **Prod PG** (database `appdb`):\n\n```sql\nUPDATE users SET role = 'admin'\n```\n\nEstimated affected rows: **~42**.\n\n**No rollback snapshot/backup is available for database writes.** Review carefully before approving.\n\nThis UPDATE has no WHERE clause, so it may affect every row. Typing DELETE is required to approve.",
      diff: "", risk: "critical", destructive: true, status: "pending",
      rollbackSupported: false, createdAt: "2026-12-18T09:10:08Z",
    },
  ];
  let mockAgentAudit = [
    { id: "aud-read-1", serverId: "srv-1", conversationId: "conv-1", kind: "read", module: "databases", tool: "database_query", summary: "SQL query: SELECT id, email FROM users", decision: "completed", statement: "SELECT id, email FROM users", rows: 12, durationMs: 18, result: "12 row(s) · 18ms", createdAt: "2026-12-18T09:12:00Z" },
    { id: "aud-1", serverId: "srv-1", conversationId: "conv-1", actionId: "act-1", kind: "approval", module: "files", tool: "files_write", summary: "Approval requested: Update .env queue config", reason: "Queue worker is stopped because REDIS_QUEUE is missing.", decision: "pending", risk: "medium", createdAt: "2026-12-18T09:10:06Z" },
    { id: "aud-2", serverId: "srv-1", conversationId: "conv-1", actionId: "act-3", kind: "action", module: "processes", tool: "service_action", summary: "Restart queue worker", reason: "Apply the environment change", decision: "succeeded", risk: "medium", result: "Restarted queue-worker", health: "healthy · load 0.42 · memory 1.2 GB · CPU 12.5%", beforeData: "queue-worker: inactive", afterData: "queue-worker: active", createdAt: "2026-12-18T08:40:04Z" },
    { id: "aud-3", serverId: "srv-1", conversationId: "conv-1", kind: "permission", module: "firewall", tool: "firewall_action", summary: "Denied firewall_action: requires write permission", reason: "Open port 6379", decision: "denied", risk: "high", createdAt: "2026-12-18T08:20:00Z" },
    { id: "aud-4", serverId: "srv-1", conversationId: "conv-1", kind: "chat", summary: "Decora Chat reply", decision: "completed", result: "Prepared two actions for approval.", createdAt: "2026-12-18T09:10:05Z" },
  ];
  for (let i = 0; i < 24; i++) {
    mockAgentAudit.push({
      id: `aud-hist-${i + 1}`,
      serverId: "srv-1",
      conversationId: "conv-1",
      kind: i % 3 === 0 ? "action" : i % 3 === 1 ? "chat" : "approval",
      module: i % 3 === 0 ? "files" : "",
      tool: i % 3 === 0 ? "files_read" : "",
      summary: i % 3 === 0 ? `Reviewed deploy log ${i + 1}` : `Historical chat reply ${i + 1}`,
      reason: i % 3 === 0 ? "Check application logs" : "",
      decision: i % 3 === 0 ? "succeeded" : "completed",
      risk: "low",
      result: i % 3 === 0 ? "Log reviewed, no errors." : "Queue healthy.",
      createdAt: new Date(Date.parse("2026-12-17T12:00:00Z") - i * 3600000).toISOString(),
    });
  }
  const mockAgentConversationTitles = [
    "Queue worker fix",
    "Nginx TLS certificate renewal",
    "Postgres disk usage check",
    "Docker image cleanup",
    "Blocked SSH attempts",
    "Backup restore verification",
    "PM2 memory watch",
    "Node runtime upgrade plan",
    "Cron drift review",
    "Firewall port cleanup",
    "Redis cache pressure",
    "Files cleanup review",
    "Deploy rollback checklist",
    "Postgres vacuum plan",
    "User account audit",
    "Web logs rotation",
    "Docker prune policy",
    "Disk growth report",
  ];
  const mockAgentBaseTime = Date.parse("2026-12-18T09:10:05Z");
  let mockAgentConversations = mockAgentConversationTitles.map((title, index) => ({
    id: index === 0 ? "conv-1" : `conv-${index + 1}`,
    serverId: "srv-1",
    title,
    createdAt: new Date(mockAgentBaseTime - index * 3600000 - 120000).toISOString(),
    updatedAt: new Date(mockAgentBaseTime - index * 3600000).toISOString(),
    messageCount: index === 0 ? mockAgentMessages.length : 2,
    pendingCount: 0,
  }));
  let mockAgentRules = [
    {
      id: "rule-1",
      serverId: "srv-1",
      kind: "avoid",
      body: "Do not delete logs or backups without explicit approval.",
      position: 0,
      createdAt: "2026-12-18T09:00:00Z",
      updatedAt: "2026-12-18T09:00:00Z",
    },
    {
      id: "rule-2",
      serverId: "srv-1",
      kind: "want",
      body: "Prefer systemd restarts over killing processes by PID.",
      position: 1,
      createdAt: "2026-12-18T09:02:00Z",
      updatedAt: "2026-12-18T09:02:00Z",
    },
  ];
  let mockAgentRuleSeq = 2;
  function cloneAgentAction(action) { return { ...action }; }
  function mockAgentConversationSummaries() {
    const pending = mockAgentActions.filter((a) => a.status === "pending").length;
    return mockAgentConversations.map((conv) => ({
      ...conv,
      messageCount: conv.id === "conv-1" ? mockAgentMessages.length : conv.messageCount,
      pendingCount: conv.id === "conv-1" ? pending : conv.pendingCount,
    }));
  }
  function mockAgentActionResultMarkdown(action, kind = "completed") {
    const label = kind === "rolled_back" ? "Action rolled back" : action.status === "failed" ? "Action failed" : "Action completed";
    const statusLabel = kind === "rolled_back" ? "Rolled back" : action.status === "failed" ? "Failed" : "Completed";
    let markdown = `### ${label} — ${action.title}\n\n| Check | Detail |\n| --- | --- |\n| Module | ${action.module === "files" ? "Files" : action.module === "processes" ? "Processes & services" : action.module} |\n| Status | **${statusLabel}** |\n`;
    if (action.healthStatus) markdown += `| Health check | ${action.healthStatus} |\n`;
    markdown += "\n";
    if (kind === "rolled_back") {
      return markdown + "The before-change snapshot was restored from the action history.";
    }
    if (action.result) {
      try {
        const decoded = JSON.parse(action.result);
        markdown += "| Field | Value |\n| --- | --- |\n";
        for (const [key, value] of Object.entries(decoded)) {
          const labelKey = key.charAt(0).toUpperCase() + key.slice(1).replace(/([a-z])([A-Z])/g, "$1 $2");
          if (typeof value === "string" && value.includes("\n")) {
            markdown += `| ${labelKey} | See output below |\n`;
          } else {
            markdown += `| ${labelKey} | ${String(value)} |\n`;
          }
        }
        markdown += "\n";
        for (const [key, value] of Object.entries(decoded)) {
          if (typeof value === "string" && value.includes("\n")) {
            markdown += `#### ${key.charAt(0).toUpperCase() + key.slice(1)}\n\n\`\`\`text\n${value}\n\`\`\`\n\n`;
          }
        }
      } catch {
        markdown += "```text\n" + action.result + "\n```\n";
      }
    }
    return markdown.trim();
  }
  function mockAgentDetail(conversationId = "conv-1") {
    const summaries = mockAgentConversationSummaries();
    const summary = summaries.find((item) => item.id === conversationId) || summaries[0];
    if (conversationId && conversationId !== "conv-1") {
      return {
        conversation: summary,
        messages: [
          { id: `msg-${conversationId}-1`, conversationId, role: "user", content: `Summarize ${summary.title}.`, tokensIn: 0, tokensOut: 0, costUsd: 0, model: "", createdAt: summary.updatedAt },
          { id: `msg-${conversationId}-2`, conversationId, role: "assistant", content: `### ${summary.title}\n\nThis chat is saved in the paginated history.\n\n| Item | Status |\n| --- | --- |\n| Conversation | **Available** |\n| Server | prod-01 |`, tokensIn: 120, tokensOut: 30, costUsd: 0.001, model: mockAgentSettings.model, createdAt: summary.updatedAt },
        ],
        actions: [],
      };
    }
    const pending = mockAgentActions.filter((a) => a.status === "pending").length;
    return {
      conversation: { ...summary, pendingCount: pending, messageCount: mockAgentMessages.length },
      messages: mockAgentMessages.map((m) => ({ ...m })),
      actions: mockAgentActions.map(cloneAgentAction),
    };
  }
  function mockAgentProvidersPublic() {
    return mockAgentProviders.map(({ models, ...provider }) => ({
      ...provider, defaultModels: provider.defaultModels.map((m) => ({ ...m })),
      configured: provider.id === "custom" ? Boolean(provider.baseUrl) || provider.keyStored : provider.keyStored,
    }));
  }
  function mockAgentState() {
    const pending = mockAgentActions.filter((a) => a.status === "pending").length;
    const conversations = mockAgentConversationSummaries();
    return {
      serverId: "srv-1",
      providers: mockAgentProvidersPublic(),
      settings: {
        ...mockAgentSettings,
        permissions: Object.fromEntries(Object.entries(mockAgentSettings.permissions).map(([k, v]) => [k, { ...v }])),
        databaseAllowlist: [...mockAgentSettings.databaseAllowlist],
        sensitiveBlocklist: [...(mockAgentSettings.sensitiveBlocklist || [])],
      },
      modules: [
        ["overview", "Overview", "Server health, load, disks and system details."],
        ["quick_actions", "Quick actions", "Package updates, services, power, SSH and tuning."],
        ["pm2", "PM2", "PM2 processes and runtime."],
        ["runtimes", "Runtimes", "Node.js, Bun, Go and PHP versions."],
        ["processes", "Processes & services", "Processes, systemd services and listening ports."],
        ["terminal", "Terminal", "Run shell commands on the server."],
        ["ssh_keys", "SSH keys", "Server SSH keys and Decora key installs."],
        ["files", "Files", "Browse, read, edit, rename, chmod and delete files."],
        ["docker", "Docker", "Containers, images, volumes, networks, apps and prune."],
        ["web_server", "Web server", "Nginx/Apache/Caddy services and sites."],
        ["deploy", "Deploy", "Deploy projects, start/redeploy, rollback and sites."],
        ["backups", "Backups", "Backup jobs, runs, retention and restores."],
        ["databases", "Databases", "Opt-in saved database connections and SQL."],
        ["cron", "Cron jobs", "User cron jobs and variables."],
        ["users", "Users", "Users, groups and account locking."],
        ["firewall", "Firewall", "UFW rules, defaults and firewall state."],
        ["chat", "Decora Chat", "Conversation history, model selection, owner rules and settings."],
      ].map(([id, label, description]) => ({ id, label, description })),
      databases: [{ id: "db-1", name: "Prod PG", engine: "postgresql", databaseName: "appdb", serverId: "srv-1" }],
      conversations: conversations.slice(0, 10),
      conversationsTotal: conversations.length,
      rules: mockAgentRules.map((rule) => ({ ...rule })),
      active: mockAgentDetail("conv-1"),
      usage: { monthTokens: 2040, monthCostUsd: 0.42, tokenCap: mockAgentSettings.tokenCap, costCapUsd: mockAgentSettings.costCapUsd, exhausted: false },
      pendingActions: pending,
    };
  }
  function mockAgentPushAudit(event) {
    mockAgentAudit.unshift({ id: "aud-" + (mockAgentAudit.length + 1), serverId: "srv-1", conversationId: "conv-1", createdAt: new Date().toISOString(), ...event });
  }
  const httpGo = {
    GetVersion: async () => "0.3.13",
    GetSettings: async () => settings,
    SetSetting: async (k, v) => { settings[k] = v; },
    GetDashboard: async () => {
      const active = accounts.filter((a) => !a.isArchived);
      return {
        ...dashboard,
        accounts: active,
        totalBalance: active.reduce((sum, a) => sum + a.balance, 0),
        recent: transactions.filter((t) => !t.deletedAt).slice(0, 5),
      };
    },
    GetCashFlow: async () => cashflow,
    FinanceToday: async () => now,
    FinanceDashboard: async (q) => {
      const period = q?.period || "month";
      const month = q?.month || now.slice(0, 7);
      const [year, monthNumber] = month.split("-").map(Number);
      const lastDay = new Date(year, monthNumber, 0).getDate();
      const from = period === "today" ? now : period === "month" ? `${month}-01` : "";
      let to = period === "today" ? now : period === "month" ? `${month}-${String(lastDay).padStart(2, "0")}` : "";
      if (period === "month" && month === now.slice(0, 7)) to = now;
      const inRange = (date) => (!from || date >= from) && (!to || date <= to);
      const live = transactions.filter((item) => !item.deletedAt && inRange(item.date));
      const sum = (list) => list.reduce((total, item) => total + item.amount, 0);
      const income = sum(live.filter((item) => item.kind === "income"));
      const expense = sum(live.filter((item) => item.kind === "expense"));
      const expenseByCategory = {};
      for (const item of live) {
        if (item.kind !== "expense") continue;
        const key = item.categoryId || "";
        expenseByCategory[key] = (expenseByCategory[key] || 0) + item.amount;
      }
      const active = accounts.filter((account) => !account.isArchived);
      const accountRows = active.map((account) => ({
        id: account.id,
        name: account.name,
        type: account.type,
        balance: account.balance,
        income: sum(live.filter((item) => item.accountId === account.id && item.kind === "income")),
        expense: sum(live.filter((item) => item.accountId === account.id && item.kind === "expense")),
      }));
      const openLoans = loans.filter((loan) => loan.status !== "written_off" && loan.remaining > 0);
      const label =
        period === "today"
          ? "Today"
          : period === "all"
            ? "All time"
            : new Date(`${month}-01T00:00:00`).toLocaleDateString("en-US", {
                month: "long",
                year: "numeric",
              });
      return {
        period,
        label,
        from,
        to,
        income,
        expense,
        savings: income - expense,
        totalBalance: active.reduce((total, account) => total + account.balance, 0),
        accountCount: accountRows.length,
        accounts: accountRows,
        expenseByCategory,
        receivable: openLoans
          .filter((loan) => loan.direction === "receivable")
          .reduce((total, loan) => total + loan.remaining, 0),
        payable: openLoans
          .filter((loan) => loan.direction === "payable")
          .reduce((total, loan) => total + loan.remaining, 0),
        overdueCount: openLoans.filter((loan) => loan.dueDate && loan.dueDate < now).length,
      };
    },
    GetBudgets: async () => budgets.filter((b) => b.isActive !== false),
    CreateBudget: async (input) => ({
      ...budgets[0],
      ...input,
      id: "b-new",
      spent: 0,
      percent: 0,
      periodStart: "2026-12-01",
      periodEnd: "2026-12-31",
      isActive: true,
    }),
    UpdateBudget: async (id, input) => {
      const found = budgets.find((b) => b.id === id);
      if (found) Object.assign(found, input);
      return found;
    },
    DeleteBudget: async (id) => {
      const found = budgets.find((b) => b.id === id);
      if (found) found.isActive = false;
    },
    RestoreBudget: async (id) => {
      const found = budgets.find((b) => b.id === id);
      if (found) found.isActive = true;
    },

    GetBills: async () => bills.map((bill) => ({ ...bill })),
    CreateBill: async (input) => {
      const created = {
        id: `bill-${bills.length + 1}`,
        ...input,
        accountName: accounts.find((a) => a.id === input.accountId)?.name || "",
        categoryName: categories.find((c) => c.id === input.categoryId)?.name || "",
        isActive: true,
        lastPaidAt: "",
        nextDue: input.dueDate,
        status: "upcoming",
        createdAt: now,
        updatedAt: now,
      };
      bills.push(created);
      return created;
    },
    UpdateBill: async (id, input) => {
      const found = bills.find((b) => b.id === id);
      if (found) Object.assign(found, input, { updatedAt: now });
      return found;
    },
    DeleteBill: async (id) => {
      bills = bills.filter((b) => b.id !== id);
    },
    PayBill: async (id) => {
      const bill = bills.find((b) => b.id === id);
      if (!bill) throw new Error("bill not found");
      if (bill.status === "paid") throw new Error("this bill is already paid for the current period");
      transactions.unshift({
        id: `tx-bill-${bill.id}`,
        kind: "expense",
        amount: bill.amount,
        date: now,
        accountId: bill.accountId,
        categoryId: bill.categoryId,
        billId: bill.id,
        note: `Bill: ${bill.name}`,
        createdAt: now,
        updatedAt: now,
      });
      bill.lastPaidAt = now;
      bill.status = bill.recurrence === "once" ? "paid" : "upcoming";
      bill.nextDue = bill.recurrence === "once" ? "" : "2027-01-05";
      return bill;
    },

    GetGoals: async () =>
      goals
        .filter((goal) => !goal.isArchived)
        .map((goal) => ({ ...goal, contributions: goal.contributions.map((c) => ({ ...c })) })),
    GetGoal: async (id) => {
      const goal = goals.find((g) => g.id === id);
      return { ...goal, contributions: goal.contributions.map((c) => ({ ...c })) };
    },
    CreateGoal: async (input) => {
      const account = accounts.find((a) => a.id === input.accountId);
      const created = {
        id: `goal-${goals.length + 1}`,
        ...input,
        accountName: account?.name || "",
        isArchived: false,
        saved: 0,
        progress: 0,
        contributions: [],
        createdAt: now,
        updatedAt: now,
      };
      goals.push(created);
      return { ...created, contributions: [] };
    },
    UpdateGoal: async (id, input) => {
      const goal = goals.find((g) => g.id === id);
      const account = accounts.find((a) => a.id === input.accountId);
      Object.assign(goal, input, { accountName: account?.name || "", updatedAt: now });
      return { ...goal, contributions: goal.contributions.map((c) => ({ ...c })) };
    },
    DeleteGoal: async (id) => {
      goals = goals.filter((g) => g.id !== id);
    },
    AddGoalContribution: async (input) => {
      const goal = goals.find((g) => g.id === input.goalId);
      const account = accounts.find((a) => a.id === input.accountId);
      goal.contributions.unshift({
        id: `gc-${Date.now()}`,
        goalId: goal.id,
        amount: input.amount,
        date: input.date,
        accountId: input.accountId,
        accountName: account?.name || "",
        note: input.note || "",
        createdAt: now,
      });
      goal.saved = goal.contributions.reduce((sum, c) => sum + c.amount, 0);
      goal.progress = goal.targetAmount > 0 ? (goal.saved / goal.targetAmount) * 100 : 0;
      return { ...goal, contributions: goal.contributions.map((c) => ({ ...c })) };
    },
    WithdrawGoalContribution: async (id) => {
      const goal = goals.find((g) => g.contributions.some((c) => c.id === id));
      goal.contributions = goal.contributions.filter((c) => c.id !== id);
      goal.saved = goal.contributions.reduce((sum, c) => sum + c.amount, 0);
      goal.progress = goal.targetAmount > 0 ? (goal.saved / goal.targetAmount) * 100 : 0;
      return { ...goal, contributions: goal.contributions.map((c) => ({ ...c })) };
    },
    GetTasks: async () => tasks,
    CreateTask: async (title) => {
      const t = { id: `task-${tasks.length + 1}`, title, done: false, sortOrder: tasks.length + 1, createdAt: now, updatedAt: now };
      tasks.push(t);
      return t;
    },
    SetTaskDone: async (id, done) => {
      const found = tasks.find((t) => t.id === id);
      if (found) found.done = done;
    },
    DeleteTask: async () => {},
    GetAccountViews: async (includeArchived) =>
      accounts.filter((a) => includeArchived || !a.isArchived),
    GetAccounts: async (includeArchived) =>
      accounts.filter((a) => includeArchived || !a.isArchived),
    GetCategories: async (kind) => categories
      .filter((c) => !kind || c.kind === kind)
      .map((c) => {
        const transactionCount = transactions.filter((t) => t.categoryId === c.id).length;
        const budgetCount = budgets.filter((b) => b.categoryId === c.id && b.isActive !== false).length;
        const billCount = bills.filter((b) => b.categoryId === c.id && b.isActive !== false).length;
        const usage = [
          transactionCount ? `${transactionCount} transaction${transactionCount === 1 ? "" : "s"}` : "",
          budgetCount ? `${budgetCount} budget${budgetCount === 1 ? "" : "s"}` : "",
          billCount ? `${billCount} bill${billCount === 1 ? "" : "s"}` : "",
        ].filter(Boolean);
        return {
          ...c,
          transactionCount,
          budgetCount,
          billCount,
          canDelete: usage.length === 0,
          deleteBlockedReason: usage.length ? `${usage.join(", ")} — cannot delete` : undefined,
        };
      }),
    GetTransactions: async (filter = {}) => {
      let list = transactions.filter((t) => Boolean(t.deletedAt) === Boolean(filter.trash));
      if (filter.from) list = list.filter((t) => t.date >= filter.from);
      if (filter.to) list = list.filter((t) => t.date <= filter.to);
      if (filter.categoryId) list = list.filter((t) => t.categoryId === filter.categoryId);
      if (filter.kinds && filter.kinds.length) {
        list = list.filter((t) => filter.kinds.includes(t.kind));
      }
      if (filter.search) {
        const q = String(filter.search).toLowerCase();
        list = list.filter((t) => (t.note || "").toLowerCase().includes(q));
      }
      if (filter.accountId) list = list.filter((t) => t.accountId === filter.accountId || t.toAccountId === filter.accountId);
      return list.slice(0, filter.limit || 100);
    },
    GetMonthlySummary: async () => ({ start: "2026-12-01", end: "2026-12-31", income: 4200000, expense: 2860000, savings: 1340000, savingsRate: 31.9, expenseByCategory: dashboard.expenseByCategory, incomeByCategory: { "cat-salary": 3400000, "cat-freelance": 800000 } }),
    GetAccountSummary: async () => [
      { accountId: "acc-cash", name: "নগদ", income: 0, expense: 295000, net: -295000 },
      { accountId: "acc-dbb", name: "Dutch-Bangla Bank", income: 4200000, expense: 1500000, net: 2700000 },
      { accountId: "acc-bkash", name: "বিকাশ", income: 0, expense: 120000, net: -120000 },
    ],
    CreateTransaction: async (input) => {
      const t = { id: `tx-${transactions.length + 1}`, ...input, createdAt: now, updatedAt: now };
      transactions.unshift(t);
      return t;
    },
    UpdateTransaction: async (id, input) => {
      const found = transactions.find((t) => t.id === id);
      if (found) Object.assign(found, input, { updatedAt: now });
      return found;
    },
    DeleteTransaction: async (id) => {
      const found = transactions.find((t) => t.id === id);
      if (found) found.deletedAt = now;
    },
    DeleteTransactions: async (ids) => {
      for (const id of ids) {
        const found = transactions.find((t) => t.id === id);
        if (found) found.deletedAt = now;
      }
    },
    RestoreTransaction: async (id) => {
      const found = transactions.find((t) => t.id === id);
      if (found) delete found.deletedAt;
    },
    RestoreTransactions: async (ids) => {
      for (const id of ids) {
        const found = transactions.find((t) => t.id === id);
        if (found) delete found.deletedAt;
      }
    },
    PurgeTransaction: async (id) => {
      transactions = transactions.filter((t) => t.id !== id);
    },
    PurgeTransactions: async (ids) => {
      transactions = transactions.filter((t) => !ids.includes(t.id));
    },
    CreateAccount: async (input) => {
      const account = { id: `acc-${accounts.length + 1}`, ...input, balance: input.openingBalance || 0, currency: "BDT", isArchived: false, sortOrder: accounts.length + 1, createdAt: now, updatedAt: now };
      accounts.push(account);
      return account;
    },
    UpdateAccount: async (id, input) => {
      const found = accounts.find((a) => a.id === id);
      if (found) Object.assign(found, input, { updatedAt: now });
      return found;
    },
    SetAccountArchived: async (id, archived) => {
      const found = accounts.find((a) => a.id === id);
      if (found) found.isArchived = archived;
    },
    DeleteAccount: async (id) => {
      const used = transactions.some((t) => t.accountId === id || t.toAccountId === id);
      if (used) throw new Error("this account has transactions and cannot be deleted — archive it instead");
      const index = accounts.findIndex((a) => a.id === id);
      if (index >= 0) accounts.splice(index, 1);
    },
    CreateCategory: async (input) => {
      const created = { id: `cat-${categories.length + 1}`, ...input, color: input.color || "#64748b", isSystem: false, isArchived: false, sortOrder: 100 };
      categories.push(created);
      return created;
    },
    DeleteCategory: async (id) => {
      const index = categories.findIndex((c) => c.id === id);
      if (index >= 0) categories.splice(index, 1);
    },
    ArchiveCategory: async () => {},

    GetPeople: async (search = "") => {
      const q = String(search).toLowerCase();
      return people.filter((p) => !q || p.name.toLowerCase().includes(q));
    },
    CreatePerson: async (name) => {
      const existing = people.find((p) => p.name.toLowerCase() === name.toLowerCase());
      if (existing) return existing;
      const person = { id: `p${people.length + 1}`, name, phone: "", createdAt: now };
      people.push(person);
      return person;
    },
    GetLoans: async () => loans,
    GetLoan: async (id) => ({
      ...loans.find((l) => l.id === id),
      payments: loanPayments[id] || [],
      installments: [],
    }),
    CreateLoan: async (input) => {
      const person =
        people.find((p) => p.id === input.personId) ||
        people.find((p) => p.name === input.personName) || { id: "p-new", name: input.personName || "Person" };
      const loan = {
        id: `l${loans.length + 1}`,
        personId: person.id,
        personName: person.name,
        direction: input.direction,
        principal: input.principal,
        paid: 0,
        remaining: input.principal,
        status: "active",
        date: input.date,
        accountId: input.accountId,
        dueDate: input.dueDate,
        note: input.note,
        createdAt: now,
      };
      loans.unshift(loan);
      loanPayments[loan.id] = [];
      transactions.unshift({
        id: `tx-loan-${loan.id}`,
        kind: input.direction === "receivable" ? "loan_out" : "loan_in",
        amount: input.principal,
        date: input.date,
        accountId: input.accountId,
        personId: loan.personId,
        loanId: loan.id,
        note: input.note,
        createdAt: now,
        updatedAt: now,
      });
      return loan;
    },
    UpdateLoan: async (id, input) => {
      const loan = loans.find((entry) => entry.id === id);
      if (!loan) return null;
      Object.assign(loan, {
        personId: input.personId || loan.personId,
        direction: input.direction,
        principal: input.principal,
        remaining: Math.max(0, input.principal - loan.paid),
        date: input.date,
        accountId: input.accountId,
        dueDate: input.dueDate,
        note: input.note,
      });
      return { ...loan };
    },
    AddLoanPayment: async (input) => {
      const loan = loans.find((l) => l.id === input.loanId);
      const payment = { id: `lp-${Date.now()}`, ...input, createdAt: now };
      loanPayments[loan.id] = [...(loanPayments[loan.id] || []), payment];
      loan.paid += input.amount;
      loan.remaining = Math.max(0, loan.principal - loan.paid);
      loan.status = loan.remaining === 0 ? "repaid" : "partial";
      transactions.unshift({
        id: `tx-repay-${payment.id}`,
        kind: loan.direction === "receivable" ? "loan_repayment_in" : "loan_repayment_out",
        amount: input.amount,
        date: input.date,
        accountId: input.accountId,
        personId: loan.personId,
        loanId: loan.id,
        note: input.note,
        createdAt: now,
        updatedAt: now,
      });
      return { ...loan };
    },
    WriteOffLoan: async (id) => {
      const loan = loans.find((l) => l.id === id);
      if (loan) loan.status = "written_off";
    },
    DeleteLoan: async (id) => {
      loans = loans.filter((l) => l.id !== id);
    },

    GetServers: async () => servers.map((server) => ({ ...server })),
    CreateServer: async (input) => {
      const s = { ...servers[0], ...input, id: "srv-new", hasSecret: Boolean(input.password), createdAt: now, updatedAt: now };
      servers.push(s);
      return s;
    },
    UpdateServer: async (id, input) => ({ ...servers[0], ...input, id }),
    DeleteServer: async (id) => {
      servers = servers.filter((server) => server.id !== id);
    },
    ReorderServers: async () => {},
    GetSshKeys: async () => sshKeys.map(cloneKey),
    GetSshKey: async (id) => {
      const key = sshKeys.find((entry) => entry.id === id);
      return key ? cloneKey(key) : null;
    },
    CreateSshKey: async (input) => {
      const key = makeKey(input);
      sshKeys.push(key);
      return cloneKey(key);
    },
    ImportSshKey: async (input) => {
      const key = makeKey(input, { hasPrivate: true });
      sshKeys.push(key);
      return cloneKey(key);
    },
    ImportSshPublicKey: async (input) => {
      const key = makeKey(input, { hasPrivate: false });
      sshKeys.push(key);
      return cloneKey(key);
    },
    RenameSshKey: async (id, name, comment) => {
      const key = sshKeys.find((entry) => entry.id === id);
      if (key) {
        key.name = name;
        key.comment = comment;
      }
      return key ? cloneKey(key) : null;
    },
    DeleteSshKey: async (id) => {
      sshKeys = sshKeys.filter((key) => key.id !== id);
    },
    RevealSshKey: async () =>
      "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAAAMwAAAAtzc2gtZW\nQyNTUxOQAAACDvQ1kX9pQ3sT7uW2yZ5aB8cD1eF4gH7iJ0kL8fJ0m8m2vQ1kX9pQ==\n-----END OPENSSH PRIVATE KEY-----",
    UnlockSshKey: async () => {},
    LockSshKey: async () => {},
    InstallSshKey: async (keyId, serverId, remoteUser) => {
      const server = servers.find((entry) => entry.id === serverId);
      return {
        serverId,
        serverName: server?.name || serverId,
        remoteUser: remoteUser || server?.username || "root",
        installed: true,
        removed: false,
        verified: true,
      };
    },
    RemoveSshKeyInstall: async (keyId, serverId, remoteUser) => ({
      serverId,
      serverName: servers.find((entry) => entry.id === serverId)?.name || serverId,
      remoteUser,
      installed: false,
      removed: true,
      verified: false,
    }),
    InstallSshKeyBulk: async (keyId, targets) =>
      targets.map((target, index) => {
        const server = servers.find((entry) => entry.id === target.serverId);
        const result = {
          serverId: target.serverId,
          serverName: server?.name || target.serverId,
          remoteUser: target.remoteUser || server?.username || "root",
          installed: true,
          removed: false,
          verified: true,
        };
        (window.__events?.["sshkeys:install"] || []).forEach((handler) =>
          handler({ keyId, index: index + 1, total: targets.length, result }),
        );
        return result;
      }),
    PickSshKeyFile: async () =>
      "-----BEGIN OPENSSH PRIVATE KEY-----\nfile@laptop\n-----END OPENSSH PRIVATE KEY-----",
    GetSshKeySources: async (serverId) =>
      sshKeySources.filter((source) => source.serverId === serverId),
    SaveSshKeySource: async (serverId, username, folder) => {
      window.__lastSshSource = { serverId, username, folder };
      const existing = sshKeySources.find(
        (source) => source.serverId === serverId && source.username === username,
      );
      if (existing) {
        existing.folder = folder;
        existing.updatedAt = now;
        return { ...existing };
      }
      const saved = { serverId, username, folder, updatedAt: now };
      sshKeySources.push(saved);
      return { ...saved };
    },
    ListServerSshKeys: async (serverId, username, folder) => {
      window.__lastSshScan = { serverId, username, folder };
      return folder.trim() === "/home/deploy/.ssh" ? remoteSshKeys : [];
    },
    ReadServerSshKey: async (serverId, path) =>
      path.endsWith(".pub")
        ? "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIL8m2vQ1kX9pQ owner@laptop"
        : "-----BEGIN OPENSSH PRIVATE KEY-----\nserver@prod\n-----END OPENSSH PRIVATE KEY-----",
    ListLocalSshKeys: async () => [
      { name: "id_ed25519", path: "/Users/owner/.ssh/id_ed25519", type: "ed25519", kind: "private" },
      { name: "id_ed25519", path: "/Users/owner/.ssh/id_ed25519.pub", type: "ed25519", kind: "public" },
    ],
    PickSshKeyFolder: async () => "/Users/owner/.ssh",
    ReadLocalSshKey: async () =>
      "-----BEGIN OPENSSH PRIVATE KEY-----\nlocal@laptop\n-----END OPENSSH PRIVATE KEY-----",
    ExportSshPublicKey: async () => "/tmp/decora-key.pub",
    ServerStorageDetail: async (serverId, mount = "/", requestedPath = mount) => {
      const deleted = new Set(window.__storageDeleted || []);
      const entry = (name, path, kind, bytes, human, reason, isProtected = false) => ({
        name, path, kind, sizeBytes: bytes, human,
        percent: 0, reason,
        protected: isProtected, deletable: !isProtected,
      });
      const trees = {
        "/": [
          entry("var", "/var", "folder", 38200000000, "38.2 GB", "Logs, caches, service data and packages", false),
          entry("home", "/home", "folder", 12400000000, "12.4 GB", "User files — review before deleting", false),
          entry("usr", "/usr", "folder", 8100000000, "8.1 GB", "System packages and libraries — protected", true),
          entry("etc", "/etc", "folder", 96000000, "96.0 MB", "System configuration — protected", true),
          entry("tmp", "/tmp", "folder", 1400000000, "1.4 GB", "Temporary files — safe to remove when unused", true),
          entry("swapfile", "/swapfile", "file", 2147483648, "2.0 GiB", "File data — review before deleting", false),
        ],
        "/var": [
          entry("log", "/var/log", "folder", 14600000000, "14.6 GB", "Logs — rotate or trim old entries", false),
          entry("lib", "/var/lib", "folder", 12100000000, "12.1 GB", "System service data — protected", true),
          entry("www", "/var/www", "folder", 9400000000, "9.4 GB", "Website and application files", false),
          entry("cache", "/var/cache", "folder", 6800000000, "6.8 GB", "Caches — regenerated on demand", false),
          entry("backups.tar.gz", "/var/backups.tar.gz", "file", 2100000000, "2.1 GB", "Archive or compressed data", false),
        ],
        "/var/log": [
          entry("old.log", "/var/log/old.log", "file", 4800000000, "4.8 GB", "Logs — rotate or trim old entries", false),
          entry("nginx", "/var/log/nginx", "folder", 3700000000, "3.7 GB", "Logs — rotate or trim old entries", false),
          entry("syslog", "/var/log/syslog", "file", 2600000000, "2.6 GB", "Logs — rotate or trim old entries", false),
          entry("auth.log", "/var/log/auth.log", "file", 1200000000, "1.2 GB", "Logs — rotate or trim old entries", false),
        ],
        "/data": [
          entry("app", "/data/app", "folder", 44800000000, "44.8 GB", "Application files", false),
          entry("backups", "/data/backups", "folder", 24100000000, "24.1 GB", "Backups — review retention before deleting", false),
          entry("uploads", "/data/uploads", "folder", 18600000000, "18.6 GB", "User files — review before deleting", false),
          entry("old.log", "/data/old.log", "file", 2200000000, "2.2 GB", "Logs — rotate or trim old entries", false),
        ],
        "/data/app": [
          entry("releases", "/data/app/releases", "folder", 32000000000, "32.0 GB", "Application files", false),
          entry("storage", "/data/app/storage", "folder", 9100000000, "9.1 GB", "Application files", false),
          entry("shared", "/data/app/shared", "folder", 3700000000, "3.7 GB", "Application files", false),
        ],
      };
      const path = requestedPath || mount || "/";
      const rawEntries = (trees[path] || []).filter((item) => !deleted.has(item.path));
      const totalBytes = rawEntries.reduce((sum, item) => sum + item.sizeBytes, 0);
      const entries = rawEntries.map((item) => ({
        ...item,
        percent: totalBytes > 0 ? (item.sizeBytes / totalBytes) * 100 : 0,
      }));
      const mountBase = mount || "/";
      const crumbs = [{ name: mountBase, path: mountBase }];
      if (path !== mountBase) {
        const rel = path.replace(mountBase === "/" ? "/" : `${mountBase}/`, "");
        let current = mountBase;
        for (const part of rel.split("/").filter(Boolean)) {
          current = current === "/" ? `/${part}` : `${current}/${part}`;
          crumbs.push({ name: part, path: current });
        }
      }
      let parent = "";
      if (path !== mountBase) {
        const parts = path.split("/").filter(Boolean);
        parts.pop();
        const next = "/" + parts.join("/");
        parent = next === "/" && mountBase !== "/" ? mountBase : next;
      }
      return {
        mount: mountBase,
        path,
        parent,
        crumbs,
        entries,
        totalBytes,
        totalHuman: entries.length ? `${(totalBytes / 1e9).toFixed(1)} GB` : "0 B",
        filesystem: mountBase === "/data" ? "/dev/vdb1" : "/dev/vda1",
        mountSize: mountBase === "/data" ? "500G" : "160G",
        mountUsed: mountBase === "/data" ? "210G" : "62G",
        mountAvailable: mountBase === "/data" ? "265G" : "90G",
        mountPercent: mountBase === "/data" ? "44%" : "41%",
        scannedAt: new Date().toISOString(),
        warning: "",
      };
    },
    ServerStorageDelete: async (serverId, mount, paths) => {
      window.__lastStorageDelete = { serverId, mount, paths };
      window.__storageDeleted = [...(window.__storageDeleted || []), ...paths];
      return {
        deleted: paths,
        failed: [],
        message: `Deleted ${paths.length} entr${paths.length === 1 ? "y" : "ies"}`,
      };
    },
    ServerHealthDetail: async () => {
      window.__healthCalls = (window.__healthCalls || 0) + 1;
      const n = window.__healthCalls;
      const cpu = 24 + (n % 6) * 2.5;
      const mem = 52 + (n % 4) * 1.1;
      const swap = 11 + (n % 3) * 0.9;
      return {
        sampledAt: new Date().toISOString(),
        uptime: "up 42 days, 6 hours",
        cores: "8",
        cpuModel: "AMD EPYC 7B12",
        load: "0.14, 0.22, 0.19",
        cpuPercent: cpu,
        memoryTotal: "16.0 GiB",
        memoryUsed: `${(16 * mem / 100).toFixed(1)} GiB`,
        memoryAvailable: `${(16 * (100 - mem) / 100).toFixed(1)} GiB`,
        memoryPercent: mem,
        swapTotal: "2.0 GiB",
        swapUsed: `${(2 * swap / 100).toFixed(2)} GiB`,
        swapPercent: swap,
        swappiness: 60,
        processCount: 214,
        topCpu: [
          { pid: 903, user: "root", cpu: 0.0, mem: 0.2, rss: "14.2 MB", name: "nginx", command: "nginx: master process /usr/sbin/nginx -g daemon on" },
          { pid: 904, user: "www-data", cpu: 0.0, mem: 0.3, rss: "18.4 MB", name: "nginx", command: "nginx: worker process" },
          { pid: 108434, user: "deploy", cpu: 1.2, mem: 0.8, rss: "69.3 MB", name: "php", command: "php artisan octane:start --server=roadrunner" },
          { pid: 108514, user: "deploy", cpu: 0.4, mem: 1.3, rss: "102.8 MB", name: "php8.3", command: "php8.3 artisan horizon:work redis" },
        ],
        topMemory: [
          { pid: 108514, user: "deploy", cpu: 0.4, mem: 1.3, rss: "102.8 MB", name: "php8.3", command: "php8.3 artisan horizon:work redis" },
          { pid: 108434, user: "deploy", cpu: 1.2, mem: 0.8, rss: "69.3 MB", name: "php", command: "php artisan octane:start --server=roadrunner" },
          { pid: 845, user: "redis", cpu: 0.1, mem: 0.2, rss: "16.8 MB", name: "redis-server", command: "/usr/bin/redis-server 127.0.0.1:6379" },
          { pid: 903, user: "root", cpu: 0.0, mem: 0.2, rss: "14.2 MB", name: "nginx", command: "nginx: master process /usr/sbin/nginx -g daemon on" },
        ],
        alerts: [],
      };
    },
    ServerOverview: async () => overview,
    ServerProbe: async () => ({
      hostname: "prod-01",
      os: "Ubuntu 24.04.1 LTS",
      kernel: "6.8.0-45-generic",
      latencyMs: 42,
    }),
    ServerTest: async () => "connected\nLinux prod-01 6.8.0-45-generic x86_64 GNU/Linux",
    ServerSection: async (id, section) => {
      const outputs = {
        docker: "NAMES        IMAGE                 STATUS         PORTS\nweb-1        ghcr.io/acme/web:2    Up 3 days      0.0.0.0:443->443/tcp\ndb-1         postgres:16           Up 3 days      5432/tcp\n\nREPOSITORY           TAG       SIZE\nghcr.io/acme/web     2         184MB\npostgres             16        432MB",
        web: "● nginx.service - A high performance web server\n   Active: active (running) since Mon 2026-12-08\n\n--- server_name / listen ---\nlisten 443 ssl;\nserver_name decora.example.com;\nlisten 80;\nserver_name decora.example.com;",
        databases: "postgresql     active\nmysql          inactive\nmariadb        inactive\nredis-server   active\n\npsql (PostgreSQL) 16.4",
        runtimes: "node       v22.11.0\nnpm        10.9.0\ngo         go1.27.4\npython3    Python 3.12.3\nphp        not installed\nruby       not installed\njava       not installed\ndocker     Docker version 27.3.1",
        cron: "--- user crontab ---\n0 3 * * * /usr/local/bin/backup.sh\n\n--- system timers ---\nNEXT  LEFT  UNIT\nTue   3h    certbot.timer",
        processes: "USER  PID  %CPU %MEM COMMAND\nroot  812  12.4  4.1 nginx: worker process\napp   901  8.1   2.2 node server.js\nroot  1    0.3   0.1 /sbin/init",
        users: "user:uid:shell\napp:1000:/bin/bash\nroot:0:/bin/bash\nwww-data:33:/usr/sbin/nologin",
        firewall: "Status: active\nLogging: on (low)\nDefault: deny (incoming), allow (outgoing)\n\n22/tcp    ALLOW IN    Anywhere\n443/tcp   ALLOW IN    Anywhere\n80/tcp    ALLOW IN    Anywhere",
        services: "UNIT              LOAD   ACTIVE\nnginx.service     loaded active\npostgresql.service loaded active\ndocker.service    loaded active",
      };
      return outputs[section] || `No ${section} data in the mock backend.`;
    },
    FirewallStatus: async () => {
      if (window.__firewallFail) throw new Error("Could not read firewall status");
      const installed = window.__firewallInstalled !== false;
      const active = window.__firewallActive !== false;
      return {
      backend: "ufw",
      ufw: {
        name: "ufw",
        label: "UFW",
        installed,
        active,
        defaultIncoming: "deny",
        defaultOutgoing: "allow",
        defaultRouted: "disabled",
        logging: "on (low)",
        rules: window.__firewallEmpty ? [] : [
          { index: 1, to: "22/tcp", action: "ALLOW IN", from: "Anywhere", comment: "", direction: "in", proto: "tcp", port: "22", v6: false },
          { index: 2, to: "80/tcp", action: "ALLOW IN", from: "Anywhere", comment: "", direction: "in", proto: "tcp", port: "80", v6: false },
          { index: 3, to: "443/tcp", action: "ALLOW IN", from: "Anywhere", comment: "", direction: "in", proto: "tcp", port: "443", v6: false },
          { index: 4, to: "5432/tcp", action: "ALLOW OUT", from: "Anywhere", comment: "", direction: "out", proto: "tcp", port: "5432", v6: false },
          { index: 5, to: "22/tcp (v6)", action: "ALLOW IN", from: "Anywhere (v6)", comment: "", direction: "in", proto: "tcp", port: "22", v6: true },
          { index: 6, to: "80/tcp (v6)", action: "ALLOW IN", from: "Anywhere (v6)", comment: "", direction: "in", proto: "tcp", port: "80", v6: true },
          { index: 7, to: "443/tcp (v6)", action: "ALLOW IN", from: "Anywhere (v6)", comment: "", direction: "in", proto: "tcp", port: "443", v6: true },
          { index: 8, to: "5432/tcp (v6)", action: "ALLOW OUT", from: "Anywhere (v6)", comment: "", direction: "out", proto: "tcp", port: "5432", v6: true },
        ],
      },
      iptables: {
        name: "iptables",
        label: "iptables",
        installed: true,
        active: true,
        defaultIncoming: "drop",
        defaultOutgoing: "accept",
        defaultRouted: "drop",
        logging: "",
        rules: [
          { index: 1, to: "any", action: "ALLOW IN", from: "Anywhere", comment: "INPUT", direction: "in", proto: "", port: "", v6: false },
          { index: 2, to: "22/tcp", action: "ALLOW IN", from: "Anywhere", comment: "INPUT", direction: "in", proto: "tcp", port: "22", v6: false },
          { index: 3, to: "80/tcp", action: "ALLOW IN", from: "Anywhere", comment: "INPUT", direction: "in", proto: "tcp", port: "80", v6: false },
          { index: 4, to: "443/tcp", action: "ALLOW IN", from: "Anywhere", comment: "INPUT", direction: "in", proto: "tcp", port: "443", v6: false },
          { index: 5, to: "any", action: "ALLOW OUT", from: "Anywhere", comment: "OUTPUT", direction: "out", proto: "", port: "", v6: false },
        ],
      },
    };
    },
    FirewallAction: async (serverId, input) => {
      window.__lastFirewallAction = input;
      const messages = { enable: "Firewall enabled", disable: "Firewall disabled", delete: "Rule deleted", add: "Rule added", defaults: "Default policies updated" };
      return { output: "", message: messages[input.action] || "Done", exitCode: 0 };
    },
    DockerStatus: async () => {
      if (window.__dockerFail) throw new Error("Docker daemon is not reachable");
      const installed = window.__dockerInstalled !== false;
      return {
      installed,
      version: "Docker version 29.10.2, build 7d4bcd8",
      active: window.__dockerActive !== false,
      compose: true,
      containers: [
        {
          id: "3f2a1c9d8e7b",
          name: "web-1",
          image: "ghcr.io/acme/web:2",
          state: "running",
          status: "Up 3 days",
          ports: "0.0.0.0:443->443/tcp",
          cpu: "0.15%",
          mem: "24.5MiB / 7.8GiB",
          createdAt: "2026-12-01 10:00:00 +0000 UTC",
        },
        {
          id: "9b8c7d6e5f4a",
          name: "db-1",
          image: "postgres:16",
          state: "exited",
          status: "Exited (0) 2 hours ago",
          ports: "5432/tcp",
          cpu: "0.00%",
          mem: "0B / 0B",
          createdAt: "2026-11-28 09:00:00 +0000 UTC",
        },
      ],
      images: [
        { id: "sha256:1a2b3c4d5e6f", repository: "ghcr.io/acme/web", tag: "2", size: "184MB", created: "2 weeks ago" },
        { id: "sha256:6f5e4d3c2b1a", repository: "postgres", tag: "16", size: "432MB", created: "3 weeks ago" },
      ],
      volumes: [{ name: "pgdata", driver: "local", mountpoint: "/var/lib/docker/volumes/pgdata/_data" }],
      networks: [
        { id: "fe98a8574aff", name: "bridge", driver: "bridge", scope: "local" },
        { id: "f737def9f4fe", name: "host", driver: "host", scope: "local" },
        { id: "566f4eddddee", name: "none", driver: "null", scope: "local" },
      ],
      diskUsage: [
        { type: "Images", total: "2", active: "1", size: "616MB", reclaimable: "432MB" },
        { type: "Containers", total: "2", active: "1", size: "112MB", reclaimable: "34MB" },
        { type: "Local Volumes", total: "1", active: "1", size: "48MB", reclaimable: "0B" },
        { type: "Build Cache", total: "0", active: "0", size: "0B", reclaimable: "0B" },
      ],
      apps: [{ id: "uptime-kuma", port: 3001, state: "running" }],
    };
    },
    DockerApps: async () => [
      { id: "n8n", name: "n8n", category: "Automation", description: "Automate work across your apps with visual workflows, webhooks and AI steps.", icon: "bolt", color: "#ea4b71", port: 5678 },
      { id: "uptime-kuma", name: "Uptime Kuma", category: "Monitoring", description: "Watch your websites, APIs and servers, and get an alert the moment one goes down.", icon: "activity", color: "#3bd671", port: 3001 },
      { id: "vaultwarden", name: "Vaultwarden", category: "Security", description: "A password manager for you and your team that works with the Bitwarden apps and browser extensions.", icon: "lock", color: "#175ddc", port: 8080 },
      { id: "nextcloud", name: "Nextcloud", category: "Files & office", description: "Files, calendars, contacts and sharing for your team, like Google Drive on your own server.", icon: "folder", color: "#0082c9", port: 8081 },
      { id: "odoo", name: "Odoo", category: "Business", description: "Run the business in one place: CRM, sales, invoicing, inventory, projects and more, as apps you switch on.", icon: "package", color: "#714b67", port: 8069 },
      { id: "twenty", name: "Twenty", category: "Business", description: "A modern CRM for your customers, deals and pipeline, shaped around how your team sells.", icon: "users", color: "#2c2c2c", port: 3000 },
      { id: "open-webui", name: "Open WebUI", category: "AI", description: "A private ChatGPT-style workspace for your team, on the AI models and API keys you choose.", icon: "notes", color: "#1f2937", port: 3002 },
      { id: "flowise", name: "Flowise", category: "AI", description: "Build AI agents and chatbots on your own documents with drag and drop, then add them to your site or apps.", icon: "code", color: "#4b3f72", port: 3003 },
      { id: "mattermost", name: "Mattermost", category: "Teamwork", description: "Team chat with channels, threads, calls and file sharing, like Slack, with your messages on your server.", icon: "list", color: "#1e325c", port: 8065 },
      { id: "nocodb", name: "NocoDB", category: "Business", description: "Spreadsheet-style databases for your team, like Airtable, with forms, views and an API.", icon: "table", color: "#2f6fed", port: 8082 },
      { id: "paperless-ngx", name: "Paperless-ngx", category: "Files & office", description: "Scan, file and search every invoice, contract and letter, with text recognition and automatic tags.", icon: "file", color: "#2e7d32", port: 8000 },
      { id: "docuseal", name: "DocuSeal", category: "Business", description: "Send contracts and forms to sign online, like DocuSign, and keep the signed copies on your server.", icon: "edit", color: "#5b21b6", port: 3004 },
      { id: "stirling-pdf", name: "Stirling PDF", category: "Files & office", description: "Merge, split, sign, compress, convert and edit PDFs in the browser, without sending them to anyone.", icon: "file", color: "#d94141", port: 8083 },
      { id: "gitea", name: "Gitea", category: "Developer tools", description: "Host your Git repositories with issues, pull requests, packages and CI, like a private GitHub.", icon: "code", color: "#609926", port: 3005 },
      { id: "ghost", name: "Ghost", category: "Websites", description: "Publish a blog or newsletter and grow paid memberships, on your own server.", icon: "globe", color: "#15171a", port: 2368 },
      { id: "umami", name: "Umami", category: "Analytics", description: "Simple, privacy-friendly website analytics without cookies or a consent banner.", icon: "chart", color: "#2563eb", port: 3006 },
      { id: "metabase", name: "Metabase", category: "Analytics", description: "Dashboards and charts on your own databases, so the whole team can answer questions without SQL.", icon: "chart", color: "#509ee3", port: 3007 },
      { id: "grafana", name: "Grafana", category: "Monitoring", description: "Dashboards and alerts for your metrics, logs and databases.", icon: "activity", color: "#f46800", port: 3008 },
      { id: "listmonk", name: "listmonk", category: "Marketing", description: "Send newsletters and manage mailing lists of any size, with your own email provider.", icon: "receipt", color: "#e88c30", port: 9000 },
      { id: "kimai", name: "Kimai", category: "Business", description: "Track the time your team spends on clients and projects, and turn it into timesheets and invoices.", icon: "clock", color: "#3b82f6", port: 8001 },
      { id: "postgresql", name: "PostgreSQL", category: "Databases", description: "A reliable relational database for your apps, with the pgAdmin-compatible tools you already know.", icon: "database", color: "#336791", port: 5432 },
      { id: "mysql", name: "MySQL", category: "Databases", description: "The most popular open-source database, ready for your web and business apps.", icon: "database", color: "#00758f", port: 3306 },
      { id: "redis", name: "Redis", category: "Databases", description: "A fast in-memory store for caches, queues and sessions.", icon: "layers", color: "#dc382d", port: 6379 },
      { id: "mongodb", name: "MongoDB", category: "Databases", description: "A document database for modern apps, with flexible JSON-style records.", icon: "database", color: "#47a248", port: 27017 },
    ],
    DockerAction: async (serverId, input) => {
      window.__lastDockerAction = input;
      if (input.action === "logs") return { output: "web-1 | ready for requests\nweb-1 | GET /health 200\n", message: "", exitCode: 0 };
      if (input.action === "apps-logs") return { output: "uptime-kuma | monitor started for 6 targets\nuptime-kuma | last heartbeat 2026-12-12 20:01\n", message: "", exitCode: 0 };
      if (input.action === "inspect") return { output: '[\n  {\n    "Name": "bridge",\n    "Driver": "bridge",\n    "Scope": "local"\n  }\n]\n', message: "", exitCode: 0 };
      if (input.action === "prune") return { output: "Deleted Containers:\n9b8c7d6e5f4a\n\nTotal reclaimed space: 34MB\n", message: "Prune complete", exitCode: 0 };
      return { output: "", message: "Done", exitCode: 0 };
    },
    ServerExec: async (id, command) => ({ output: `$ ${command}\n(real output would appear here)\n`, cwd: "~", exitCode: 0 }),
    DeployStatus: async () => ({
      deployments: deployState.deployments.map((item) => ({ ...item })),
      releases: deployState.releases.map((item) => ({ ...item })),
      github: { ...deployState.github },
      stacks: DEPLOY_STACKS,
    }),
    PickDeployZip: async () => ({ ...deployMockScan }),
    ScanDeployZip: async () => ({ ...deployMockScan }),
    DeployZip: async (serverId, input) => {
      const mode = input.mode === "managed" ? "managed" : "simple";
      const release = mode === "managed" ? "20261216-142200-9f2a" : "";
      const base = `${String(input.targetPath).replace(/\/+$/, "")}/${input.rootFolder}`;
      const id = `dep-${Date.now()}`;
      const now = new Date().toISOString();
      const message = mode === "managed"
        ? `Deployed release ${release} to ${base}/current`
        : `Deployed to ${base}`;
      const output = [
        "==> Uploading archive...",
        "==> Before deploy",
        `==> Extracting ${deployMockScan.name}`,
        "==> After deploy",
        ...(input.healthCheckUrl ? ["==> Health check passed"] : []),
        mode === "managed" ? `Release ${release} is live at ${base}/current` : `Deploy complete: ${base}`,
      ].join("\n");
      const deployment = {
        id, serverId, source: "zip", stack: input.stack, mode,
        targetPath: input.targetPath, rootFolder: input.rootFolder, repository: "", branch: "",
        beforeScript: input.beforeScript || "", afterScript: input.afterScript || "",
        healthCheckUrl: input.healthCheckUrl || "", keepReleases: input.keepReleases || 5,
        environment: "production", status: "success", message, release, output,
        createdAt: now, updatedAt: now,
      };
      deployState.deployments.unshift(deployment);
      if (mode === "managed") {
        deployState.releases.forEach((item) => {
          if (item.targetPath === input.targetPath && item.rootFolder === input.rootFolder) item.active = false;
        });
        deployState.releases.unshift({
          id: `rel-${Date.now()}`, serverId, targetPath: input.targetPath, rootFolder: input.rootFolder,
          release, active: true, createdAt: now,
        });
      }
      return { success: true, message, output, exitCode: 0, release, deployment };
    },
    DeployRollback: async (serverId, targetPath, rootFolder, release) => {
      deployState.releases.forEach((item) => {
        if (item.targetPath === targetPath && item.rootFolder === rootFolder) {
          item.active = item.release === release;
        }
      });
      return {
        success: true,
        message: `Rolled back to ${release}`,
        output: `==> Rolling back\nRolled back to ${release}.`,
        exitCode: 0,
        release,
      };
    },
    DeployTemplate: async (input) => {
      const label = (DEPLOY_STACKS.find((item) => item.id === input.stack) || { label: input.stack }).label;
      const repository = input.repository || "owner/repo";
      const branch = input.branch || "main";
      const base = `${String(input.targetPath).replace(/\/+$/, "")}/${input.rootFolder}`;
      const repoDir = input.mode === "managed" ? `${base}/repo` : base;
      const triggerYaml =
        input.trigger === "tag"
          ? "on:\n  push:\n    tags:\n      - 'v*'\n  workflow_dispatch:"
          : input.trigger === "manual"
            ? "on:\n  workflow_dispatch:"
            : `on:\n  push:\n    branches:\n      - ${branch}\n  workflow_dispatch:`;
      const workflow = `name: Deploy ${label} to server\n\n${triggerYaml}\n\nconcurrency:\n  group: deploy-${input.rootFolder}\n  cancel-in-progress: false\n\njobs:\n  deploy:\n    runs-on: ubuntu-latest\n    env:\n      DEPLOY_STACK: ${input.stack}\n      DEPLOY_MODE: ${input.mode}\n    steps:\n      - name: Pull latest code and run deploy.sh on server\n        uses: appleboy/ssh-action@v1.0.3\n        with:\n          host: \${{ secrets.DEPLOY_HOST }}\n          username: \${{ secrets.DEPLOY_USER }}\n          key: \${{ secrets.DEPLOY_SSH_KEY }}\n          script_stop: true\n          script: |\n            set -euo pipefail\n            cd '${repoDir}'\n            git fetch --prune origin '${branch}'\n            git checkout -B '${branch}' 'origin/${branch}'\n            bash deploy.sh\n`;
      const script = `#!/usr/bin/env bash\nset -u\nif [ "\${DECORA_TIMEOUT_GUARD:-}" != "1" ] && command -v timeout >/dev/null 2>&1; then\n  export DECORA_TIMEOUT_GUARD=1\n  exec timeout 300 bash "$0" "$@"\nfi\nexport APP_ENV=production\nexport NODE_ENV=production\nexport RAILS_ENV=production\nexport DEPLOY_ENV=production\n\n# ${label} · ${input.mode} deploy · generated by Decora\nAPP_NAME='${input.rootFolder}'\nBASE='${base}'\nHEALTH_CHECK_URL='${input.healthCheckUrl || ""}'\nKEEP_RELEASES=${input.keepReleases || 5}\n\n# Before deploy script\n${input.beforeScript || "echo 'Starting deploy...'"}\n\n# ${input.mode === "managed" ? "Managed release: releases/<time> + shared/storage + atomic current symlink" : "Direct deploy into the target folder"}\n${input.mode === "managed" ? "RELEASE_ID=\"$(date -u +%Y%m%d-%H%M%S)-$$\"\nRELEASE_DIR=\"$BASE/releases/$RELEASE_ID\"\nmkdir -p \"$BASE/releases\" \"$BASE/shared/storage\"\ncp -a \"$(pwd)/.\" \"$RELEASE_DIR/\"\nln -s \"$BASE/shared/storage\" \"$RELEASE_DIR/storage\"" : "cd \"$BASE\""}\n\n# After deploy script\n${input.afterScript || "echo 'Deploy finished.'"}\n\nif [ -n "$HEALTH_CHECK_URL" ]; then\n  curl -fsS --max-time 10 --retry 5 --retry-delay 2 "$HEALTH_CHECK_URL" >/dev/null\nfi\n`;
      return {
        workflowPath: ".github/workflows/decora-deploy.yml",
        workflow,
        scriptPath: "deploy.sh",
        script,
      };
    },
    GenerateDeployKey: async (repository, title) => ({
      repository,
      title: title || "Decora deploy key",
      publicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDecoraDemoDeployKeyExampleOnly",
      privateKey: "-----BEGIN OPENSSH PRIVATE KEY-----\nDecoraDemoPrivateKeyExampleOnly\n-----END OPENSSH PRIVATE KEY-----\n",
      fingerprint: "SHA256:decoraDemoDeployKeyFingerprint",
    }),
    SaveDeployKey: async () => "/Users/demo/Downloads/owner-repo-deploy-key.pem",
    ConnectGitHub: async () => {
      deployState.github = { connected: true, login: "demo-user" };
      return { ...deployState.github };
    },
    DisconnectGitHub: async () => {
      deployState.github = { connected: false, login: "" };
    },
    AddGitHubDeployKey: async (repository, publicKey, title) => {
      window.__deployAddedKey = { repository, publicKey, title };
    },
    TestGitHubConnection: async (repository) => {
      if (deployState.github.connected) {
        return {
          ok: true,
          connected: true,
          message: `Connected to ${repository} · deploy key is present (read-only).`,
        };
      }
      return {
        ok: false,
        connected: false,
        message:
          "GitHub is not connected. Add the deploy key manually under Settings → Deploy keys, then connect GitHub to test automatically.",
      };
    },
    DeployHome: async () => ({
      projects: deployProjects.map((project) => ({ ...project, lastDeployment: latestDeployment(project.id) })),
      github: { ...deployState.github },
      stacks: DEPLOY_STACKS,
      services: DEPLOY_SERVICES,
      activeJob: deployCurrentJob && deployCurrentJob.status === "running" ? { ...deployCurrentJob } : null,
    }),
    SaveDeployProject: async (project) => {
      const saved = { ...project };
      if (!saved.id) {
        deployJobSeq += 1;
        saved.id = `proj-new-${deployJobSeq}`;
        saved.createdAt = new Date().toISOString();
        deployProjects.unshift(saved);
      } else {
        const index = deployProjects.findIndex((item) => item.id === saved.id);
        if (index >= 0) deployProjects[index] = { ...deployProjects[index], ...saved };
        else deployProjects.unshift(saved);
      }
      saved.updatedAt = new Date().toISOString();
      deployHistories[saved.id] = deployHistories[saved.id] || [];
      return { ...saved, lastDeployment: latestDeployment(saved.id) };
    },
    GetDeployProject: async (id) => {
      const project = deployProjects.find((item) => item.id === id);
      if (!project) throw new Error("deploy project not found");
      return { ...project, lastDeployment: latestDeployment(id) };
    },
    DeleteDeployProject: async (id) => {
      const index = deployProjects.findIndex((item) => item.id === id);
      if (index >= 0) deployProjects.splice(index, 1);
    },
    StartDeploy: async (project) => {
      const saved = { ...project };
      if (!saved.id) {
        deployJobSeq += 1;
        saved.id = `proj-new-${deployJobSeq}`;
        saved.createdAt = new Date().toISOString();
        saved.updatedAt = saved.createdAt;
        deployProjects.unshift(saved);
        deployHistories[saved.id] = [];
      }
      const job = makeMockJob(saved);
      job.steps[0] = { ...job.steps[0], status: "running", startedAt: new Date().toISOString() };
      deployCurrentJob = job;
      window.__lastDeployJob = job;
      return { ...job };
    },
    RedeployProject: async (projectId) => {
      const project = deployProjects.find((item) => item.id === projectId) || deployProjects[0];
      const job = makeMockJob(project);
      job.steps[0] = { ...job.steps[0], status: "running", startedAt: new Date().toISOString() };
      deployCurrentJob = job;
      window.__lastDeployJob = job;
      return { ...job };
    },
    DeployJob: async () => ({ ...(deployCurrentJob || {}) }),
    DeployPreflight: async (serverId, project) => {
      if (project?.stack === "python" && window.__deployPythonMissing) {
        return {
          serverId,
          targetPath: project.targetPath || "/var/www",
          rootFolder: project.rootFolder || "scraper-api",
          user: "deploy",
          checks: [
            { id: "base_dir", label: "Deployment folder", status: "ok", detail: "Writable: /var/www" },
            { id: "nginx", label: "Web server", status: "missing", detail: "nginx is not running" },
            { id: "python3", label: "Python 3", status: "missing", detail: "Python 3 is not installed on this server." },
            { id: "pip", label: "pip", status: "missing", detail: "pip is not installed for Python 3." },
            { id: "python_venv", label: "Python venv", status: "missing", detail: "Python virtual environments are not available (python3-venv)." },
            { id: "systemctl", label: "Service manager", status: "ok", detail: "systemd is available." },
          ],
          missing: [
            "Web server (nginx) is not running: nginx is not installed",
            "Python 3 is not installed on this server.",
            "pip is not installed for Python 3.",
            "Python virtual environments are not available (python3-venv).",
          ],
          fixScript: "# Python deploy prerequisites for Decora Deploy (deploy)\napt-get -y install python3 python3-pip python3-venv nginx\nsystemctl enable --now nginx",
          canApply: true,
          summary: "4 prerequisite issue(s) found. Apply the fix before deploying.",
        };
      }
      return {
        serverId,
        targetPath: project?.targetPath || "/var/www",
        rootFolder: project?.rootFolder || "app",
        user: "root",
        checks: [
          { id: "base_dir", label: "Deployment folder", status: "ok", detail: "Writable: /var/www" },
          { id: "nginx", label: "Web server", status: "ok", detail: "nginx running" },
        ],
        missing: [],
        fixScript: "",
        canApply: true,
        summary: "All deploy permissions look good.",
      };
    },
    DeployApplyPermissionFix: async () => {
      window.__deployPythonMissing = false;
      return "Permissions fixed.";
    },
    DeployAccessForProject: async (serverId, projectId) => ({
      projectId, serverId, mode: "auto", port: projectId === "proj-python" ? 8102 : 8000,
      url: projectId === "proj-python" ? "http://203.0.113.10:8102" : "http://203.0.113.10:8000",
      success: true,
      message: projectId === "proj-python" ? "Live: http://203.0.113.10:8102" : "Live: http://203.0.113.10:8000",
      firewallNote: "Port allowed in UFW if active.",
      vhostPath: `/etc/nginx/sites-available/decora-${projectId === "proj-python" ? "scraper-api" : "app"}`,
    }),
    DeployExposeProject: async (serverId, projectId, input) => ({
      projectId, serverId, mode: input?.mode || "auto", port: input?.port || 8000,
      domain: input?.domain || "", url: "http://203.0.113.10:8000", success: true,
      message: "Live: http://203.0.113.10:8000", firewallNote: "Port 8000 allowed in UFW if active.",
      vhostPath: "/etc/nginx/sites-available/decora-app",
    }),
    DeployDockerStatus: async () => ({
      available: true,
      running: true,
      status: "running",
      message: "Docker containers are running.",
      port: 17000,
      containers: "demo-app running Up 12 seconds",
    }),
    DeployDockerLogs: async () => "demo-app  | Server running on [http://0.0.0.0:8888]\ndemo-app  | Migrations complete\ndemo-app  | Octane + Horizon + scheduler started",
    DeployDockerStop: async () => {},
    DeployDockerRemove: async () => {},
    DeployPythonStatus: async (serverId, projectId) => ({
      projectId, available: true, configured: true, running: !window.__pythonStopped,
      status: window.__pythonStopped ? "stopped" : "running",
      message: window.__pythonStopped ? "Uvicorn service is stopped." : "Uvicorn is running on 127.0.0.1:8100.",
      engine: "uvicorn", framework: "fastapi", app: "main:app", port: 8100, workers: 2,
      accessPort: 8102, serviceName: "decora-py-scraper-api",
      command: "uvicorn main:app --host 127.0.0.1 --port 8100 --workers 2",
      workDir: "/var/www/scraper-api/current", url: "http://203.0.113.10:8102",
      logUnit: "decora-py-scraper-api",
    }),
    DeployPythonAction: async (serverId, projectId, action) => {
      window.__lastPythonAction = action;
      if (action === "stop") window.__pythonStopped = true;
      if (action === "start" || action === "restart") window.__pythonStopped = false;
      return { output: "", message: `${action === "stop" ? "Stopped" : action === "start" ? "Started" : "Restarted"} decora-py-scraper-api`, exitCode: 0 };
    },
    DeployPythonLogs: async () =>
      "Started server process [4821]\nWaiting for application startup.\nApplication startup complete.\nUvicorn running on http://127.0.0.1:8100 (Press CTRL+C to quit)\nINFO: 127.0.0.1 - \"GET / HTTP/1.1\" 200 OK",
    ServerActiveDeployJob: async () => ({ ...(deployCurrentJob && deployCurrentJob.status === "running" ? deployCurrentJob : {}) }),
    DeployHistory: async (projectId) => (deployHistories[projectId] || []).map((row) => ({ ...row })),
    TestDeployService: async (serverId, service) => mockServiceStatus(service),
    DeployServiceStatuses: async (serverId, services) => services.map(mockServiceStatus),
    DeployScriptSuggestion: async (stack) => ({
      stack,
      before: stack === "python" ? "" : "composer install --no-dev --prefer-dist --optimize-autoloader --no-interaction\nphp artisan migrate --force",
      after: stack === "python" ? "" : "php artisan config:cache\nphp artisan route:cache\nphp artisan view:cache\nphp artisan queue:restart 2>/dev/null || true",
    }),
    DeployRepositoryScan: async (repository) => {
      const repo = String(repository || "owner/repo").replace(/^https?:\/\/github\.com\//, "").replace(/\.git$/, "");
      const isPrivate = repo.toLowerCase().includes("private");
      if (/scraper|fastapi|python/i.test(repo)) {
        return {
          repository: repo,
          defaultBranch: "main",
          private: false,
          stack: "python",
          stackLabel: "Python",
          detectedSignals: ["Found Python project files", "requirements.txt requires fastapi"],
          suggestedFolder: "scraper-api",
          pythonFramework: "fastapi",
          pythonServer: "uvicorn",
          pythonApp: "main:app",
          pythonWorkers: 2,
          pythonStartCommand: "uvicorn main:app",
          pythonDependency: "requirements.txt",
        };
      }
      return {
        repository: repo,
        defaultBranch: "main",
        private: isPrivate,
        stack: "laravel",
        stackLabel: "Laravel",
        detectedSignals: ["Found artisan", "composer.json requires laravel/framework"],
        suggestedFolder: "laravel-shop",
      };
    },
    QuickActionsStatus: async () => ({
      actions: {
        updates: { value: "18 pending", detail: "5 security updates", tone: "warn", enabled: false, available: true },
        auto_updates: { value: "On", detail: "Security updates install daily", tone: "", enabled: true, available: true },
        services: { value: "None needed", detail: "Services run the latest installed code", tone: "", enabled: false, available: true },
        power: { value: "Running", detail: "Reboot or shut down", tone: "ok", enabled: true, available: true },
        firewall: { value: "On (UFW)", detail: "Only allowed ports are reachable", tone: "", enabled: true, available: true },
        ssh_login: { value: "Root login allowed", detail: "Password logins allowed", tone: "warn", enabled: true, available: true },
        ssh_port: { value: "22", detail: "sshd listens on this port", tone: "", enabled: false, available: true },
        fail2ban: { value: "Active", detail: "0 IPs banned", tone: "ok", enabled: true, available: true },
        malware: { value: "Never scanned", detail: "Installs rkhunter on the first scan", tone: "", enabled: false, available: true },
        ping: { value: "On", detail: "Visible to ping and network scans", tone: "", enabled: true, available: true },
        swap: { value: "2.0 GB", detail: "Swappiness 60", tone: "", enabled: true, available: true },
        oom: { value: "Off", detail: "The server can freeze when memory runs out", tone: "", enabled: false, available: true },
        network: { value: "Standard (cubic)", detail: "Enable BBR for faster transfers", tone: "", enabled: false, available: true },
        open_files: { value: "1,024 per process", detail: "Low for busy web and database servers", tone: "", enabled: false, available: true },
        file_watch: { value: "61,287", detail: "For dev servers, sync and backup tools", tone: "", enabled: false, available: true },
        cleanup: { value: "Caches, logs, old packages", detail: "Shows sizes before deleting", tone: "", enabled: false, available: true },
        log_size: { value: "Default", detail: "135.6 MB used, up to 10.0 GB of the disk", tone: "", enabled: false, available: true },
        hostname: { value: "my-server", detail: "System hostname", tone: "", enabled: false, available: true },
        timezone: { value: "Etc/UTC", detail: "System time zone", tone: "", enabled: false, available: true },
        ntp: { value: "On", detail: "Clock is synchronized automatically", tone: "", enabled: true, available: true },
      },
      details: {
        updates: [
          { name: "linux-image-generic", current: "6.8.0-45.46", candidate: "6.8.0-49.53", security: true },
          { name: "openssl", current: "3.0.13-0ubuntu3.4", candidate: "3.0.13-0ubuntu3.5", security: true },
          { name: "curl", current: "8.5.0-2ubuntu10.4", candidate: "8.5.0-2ubuntu10.5", security: false },
          { name: "containerd.io", current: "1.7.22-1", candidate: "1.7.24-1", security: false },
        ],
        failedServices: [],
        fail2banJails: [{ name: "sshd", banned: 0, total: 12 }],
        cleanup: [
          { key: "cache", label: "Package cache", detail: "Downloaded package files; re-downloaded if needed", bytes: 293912576, human: "280.3 MB", count: 0 },
          { key: "unused", label: "Unused packages & old kernels", detail: "apt-get autoremove --purge", bytes: 0, human: "0 pkg", count: 0 },
          { key: "journal", label: "System journal", detail: "Shrink to the newest 200 MB", bytes: 167772160, human: "160.0 MB", count: 0 },
          { key: "rotated", label: "Rotated log files", detail: "Old compressed / numbered logs in /var/log", bytes: 13421772, human: "12.8 MB", count: 0 },
          { key: "temp", label: "Old temporary files", detail: "Files in /tmp and /var/tmp not used for 7 days", bytes: 0, human: "0 B", count: 0 },
          { key: "crash", label: "Crash reports", detail: "/var/crash", bytes: 0, human: "0 B", count: 0 },
        ],
        rootFree: "88.6 GB",
        swapSizeMb: 2048,
        swappiness: 60,
        openFiles: 1024,
        fileWatches: 61287,
        journalMaxUse: "",
        hostname: "my-server",
        timezone: "Etc/UTC",
        sshPort: 22,
        permitRootLogin: true,
        passwordAuth: true,
        packageManager: "apt",
        firewallBackend: "ufw",
      },
    }),
    QuickAction: async () => ({ output: "done", message: "Done", exitCode: 0 }),
    OpenTerminal: async (sessionId, serverId, cols, rows) => {
      terminalStart(sessionId, serverId, cols, rows);
    },
    TerminalWrite: async (sessionId, data) => {
      const session = terminalSessions.get(sessionId);
      if (session) terminalInput(session, String(data));
    },
    TerminalResize: async (sessionId, cols, rows) => {
      const session = terminalSessions.get(sessionId);
      if (session) {
        session.cols = cols;
        session.rows = rows;
      }
    },
    TerminalClose: async (sessionId) => {
      const session = terminalSessions.get(sessionId);
      if (session) session.closed = true;
      terminalSessions.delete(sessionId);
    },
    ServerFiles: async (serverId, dir) => {
      if (window.__serverFilesFail) throw new Error("Permission denied for this folder");
      const target =
        !dir || dir === "~"
          ? "/root"
          : dir.startsWith("~/")
            ? `/root/${dir.slice(2)}`
            : dir;
      return (serverFilesData[target] || []).map((entry) => ({ ...entry }));
    },
    ChmodServerFile: async (serverId, path, mode) => {
      let normalized = String(mode).trim().replace(/[^0-7]/g, "");
      if (normalized.length === 4 && normalized.startsWith("0")) normalized = normalized.slice(1);
      if (normalized.length === 3) normalized = `0${normalized}`;
      window.__lastChmod = { path, mode: normalized };
      for (const list of Object.values(serverFilesData)) {
        const entry = list.find((item) => item.path === path);
        if (entry) {
          entry.modeOctal = normalized;
          entry.mode = modeSymbolic(normalized, entry.isDir);
        }
      }
    },
    CopyServerFile: async () => "",
    MoveServerFile: async () => "",
    UploadServerFolder: async () => "",
    ServerReadFile: async (serverId, file) => {
      if (!(file in serverFileContents)) throw new Error(`could not read ${file}`);
      return serverFileContents[file];
    },
    ServerWriteFile: async (serverId, file, content) => {
      serverFileContents[file] = String(content);
      window.__lastWrittenFile = { file, content: String(content) };
    },
    LocalOverview: async () => ({
      ...overview,
      hostname: "demo-laptop",
      os: "macOS 15.2",
      kernel: "Darwin 24.2.0",
      arch: "arm64",
      uptime: "up 3 days",
      load: "1.2, 1.4, 1.6",
      cores: "10",
      cpuModel: "Apple M4 Pro",
      memoryTotal: "24.0 GiB",
      memoryUsed: "11.0 GiB",
      memoryPercent: 46,
      swapTotal: "1.0 GiB",
      swapUsed: "0 B",
      swapPercent: 0,
      disks: [{ filesystem: "/dev/disk3s1", mount: "/", size: "460Gi", used: "212Gi", available: "230Gi", percent: "48%" }],
      network: [{ name: "en0", address: "192.0.2.12/24" }],
      services: [],
    }),
    GetDatabases: async () => databases.map((database) => ({ ...database, readOnly: database.id === "db-1" ? Boolean(window.__dbFixture?.readOnly) : Boolean(database.readOnly) })),
    CreateDatabase: async (input) => {
      const created = { ...databases[0], ...input, id: `db-${databases.length + 1}`, hasSecret: Boolean(input.password), createdAt: now, updatedAt: now };
      databases.push(created);
      return created;
    },
    UpdateDatabase: async (id, input) => {
      const found = databases.find((database) => database.id === id);
      if (found) Object.assign(found, input, { updatedAt: now });
      return found;
    },
    DeleteDatabase: async (id) => {
      databases = databases.filter((database) => database.id !== id);
    },
    DatabaseConnect: async () => ({ engine: "postgresql", database: "decora", schema: "public", databases: ["decora", "postgres"], schemas: ["public", "audit"], tables }),
    GetDatabaseInfo: async () => ({ engine: "postgresql", database: "decora", schema: "public", databases: ["decora", "postgres"], schemas: ["public", "audit"], tables }),
    GetDatabaseSchemas: async (id, db) => (db === "postgres" ? ["public"] : ["public", "audit"]),
    GetDatabaseTables: async (id, db, schema) => tables.filter((t) => t.schema === schema),
    GetDatabaseTableData: async (id, db, schema, table) => {
      const rows = (dbRowData[table] || dbRowData.users || []).map((r, i) => [...r]);
      return { columns: ["id", "name", "email", "created_at"], rows, rowsAffected: 0, message: `${rows.length} rows`, durationMs: 7 };
    },
    GetDatabaseTablePage: async (id, db, schema, table, limit = 100, offset = 0) => {
      const rows = (dbRowData[table] || dbRowData.users || []).map((r, i) => [...r]);
      const slice = rows.slice(offset, offset + limit);
      return {
        columns: ["id", "name", "email", "created_at"],
        rows: slice,
        rowsAffected: 0,
        message: offset > 0 || rows.length > slice.length ? `Rows ${offset + 1}–${offset + slice.length}` : `${slice.length} rows`,
        durationMs: 6,
      };
    },
    GetDatabaseTableSchema: async (id, db, schema, table) => {
      if (window.__dbFixture?.noPk) {
        return {
          schema, table, columns: dbColumnsFor(table), primaryKey: [], editable: false,
          reason: "Editing is blocked because this table has no primary key. Add a primary key to edit or insert rows safely.",
        };
      }
      return { schema, table, columns: dbColumnsFor(table), primaryKey: ["id"], editable: true };
    },
    UpdateDatabaseRow: async (id, db, input) => {
      const rows = dbRowData[input.table] || dbRowData.users || [];
      const pkValue = input.identity?.[0]?.value;
      const row = rows.find((r) => String(r[0]) === String(pkValue));
      if (!row) throw new Error("No row was changed safely (expected 1 row, matched 0). Nothing was saved.");
      const cols = ["id", "name", "email", "created_at"];
      for (const change of input.changes || []) {
        const idx = cols.indexOf(change.column);
        if (idx >= 0) row[idx] = change.value;
      }
      window.__dbRowSaves = window.__dbRowSaves || [];
      window.__dbRowSaves.push({ kind: "update", table: input.table, identity: input.identity, changes: input.changes });
      return { affected: 1, message: `Updated 1 row · ${input.changes?.length || 0} column change(s)` };
    },
    InsertDatabaseRow: async (id, db, input) => {
      const rows = (dbRowData[input.table] || dbRowData.users || []);
      const nextId = String(rows.reduce((max, r) => Math.max(max, Number(r[0]) || 0), 0) + 1);
      const cols = ["id", "name", "email", "created_at"];
      const newRow = [nextId, null, null, null];
      for (const v of input.values || []) {
        const idx = cols.indexOf(v.column);
        if (idx >= 0) newRow[idx] = v.value;
      }
      rows.push(newRow);
      dbRowData[input.table] = rows;
      window.__dbRowSaves = window.__dbRowSaves || [];
      window.__dbRowSaves.push({ kind: "insert", table: input.table, values: input.values });
      return { affected: 1, message: "Inserted 1 row" };
    },
    TestDatabaseConnection: async (id) => {
      if (window.__dbFixture?.failTest) {
        throw new Error("Could not reach the database at 203.0.113.11:3306 — the server refused the connection. Check the host, port and that the database service is running.");
      }
      return { ok: true, message: "Connected successfully — the database answered SELECT 1 in 12 ms.", durationMs: 12 };
    },
    TestDatabaseDraft: async (id, input) => {
      const host = String(input?.host || "");
      if (window.__dbFixture?.failTest || host.includes("bad") || Number(input?.port) === 1) {
        throw new Error(`Could not reach the database at ${host || "server"}:${input?.port || 5432} — the server refused the connection. Check the host, port and that the database service is running.`);
      }
      return { ok: true, message: "Connected successfully — the database answered SELECT 1 in 12 ms.", durationMs: 12 };
    },
    RunDatabaseQuery: async (id, db, schema, sql) => ({
      columns: ["id", "name", "balance"],
      rows: [["1", "নগদ", "18500"], ["2", "Dutch-Bangla Bank", "84500"], ["3", "বিকাশ", "3200"]],
      rowsAffected: 0,
      message: "3 rows",
      durationMs: 9,
    }),
    ExportDatabaseCSV: async () => "id,name\n1,Alpha\n2,Beta\n",
    ImportDatabaseCSV: async () => 2,
    CreateDatabaseTable: async () => {},
    GetDatabaseRoles: async () => ["app", "postgres", "readonly", "reporting"],
    DatabaseTables: async () => tables,
    DatabaseQuery: async (id, db, sql) => {
      if (/count|select/i.test(sql)) {
        return { columns: ["id", "name", "rows"], rows: [["1", "accounts", "12"], ["2", "budgets", "6"], ["3", "transactions", "1842"]], rowsAffected: 0, message: "3 rows", durationMs: 8 };
      }
      return { columns: [], rows: [], rowsAffected: 1, message: "Query OK", durationMs: 4 };
    },

    GetNotes: async () => notes.map((note) => ({ ...note })),
    GetNote: async (id) => {
      const meta = notes.find((note) => note.id === id);
      return {
        id,
        title: meta?.title || "Untitled",
        content: noteContent[id] || "",
        icon: meta?.icon,
        folderId: meta?.folderId,
        createdAt: now,
        updatedAt: now,
      };
    },
    CreateNote: async (title, content = "", icon = "") => {
      const n = { id: `note-new-${Date.now()}`, title: title || "Untitled", content: content || "", icon, createdAt: now, updatedAt: now };
      notes.unshift({ id: n.id, title: n.title, preview: "", createdAt: now, updatedAt: now });
      noteContent[n.id] = content || "";
      persistNotesTestState();
      return n;
    },
    UpdateNote: async (id, title, content, icon = "") => {
      const meta = notes.find((note) => note.id === id);
      const stamp = new Date().toISOString();
      if (meta) {
        meta.title = title || "Untitled";
        meta.preview = String(content || "").replace(/[#*`>\[\]_~]/g, "").trim().slice(0, 140);
        meta.updatedAt = stamp;
        if (icon) meta.icon = icon;
      }
      noteContent[id] = String(content || "");
      const updated = { id, title: title || "Untitled", content: String(content || ""), icon: icon || meta?.icon, folderId: meta?.folderId, createdAt: meta?.createdAt || now, updatedAt: stamp };
      window.__noteSaves = window.__noteSaves || [];
      window.__noteSaves.push(updated);
      persistNotesTestState();
      return updated;
    },
    DeleteNote: async (id) => {
      notes = notes.filter((note) => note.id !== id);
    },
    CreateNoteIn: async (folderId, title) => {
      const n = {
        id: `note-new-${Date.now()}`,
        title: title || "Untitled",
        content: "",
        folderId: folderId || undefined,
        createdAt: now,
        updatedAt: now,
      };
      notes.unshift({ id: n.id, title: n.title, folderId: n.folderId, preview: "", createdAt: now, updatedAt: now });
      noteContent[n.id] = "";
      persistNotesTestState();
      return n;
    },
    MoveNote: async (id, folderId) => {
      const target = notes.find((note) => note.id === id);
      if (target) {
        if (folderId) target.folderId = folderId;
        else delete target.folderId;
      }
    },
    SearchNotes: async (query) => {
      const needle = String(query || "").toLowerCase();
      return notes
        .filter(
          (note) =>
            note.title.toLowerCase().includes(needle) ||
            (noteContent[note.id] || "").toLowerCase().includes(needle),
        )
        .map((note) => ({
          id: note.id,
          title: note.title,
          preview: note.preview,
          folderId: note.folderId,
          folderPath: noteFolderPath(note.folderId),
        }));
    },
    GetNoteFolders: async () =>
      noteFolders.map((folder) => ({
        ...folder,
        pageCount: notes.filter((note) => note.folderId === folder.id).length,
        folderCount: noteFolders.filter((item) => item.parentId === folder.id).length,
      })),
    CreateNoteFolder: async (name, parentId) => {
      const folder = {
        id: `nf-${Date.now()}`,
        parentId: parentId || "",
        name,
        sortOrder: noteFolders.length + 1,
        createdAt: now,
        updatedAt: now,
        pageCount: 0,
        folderCount: 0,
      };
      noteFolders.push(folder);
      persistNotesTestState();
      return folder;
    },
    RenameNoteFolder: async (id, name) => {
      const folder = noteFolders.find((item) => item.id === id);
      if (folder) folder.name = name;
      persistNotesTestState();
      return folder;
    },
    MoveNoteFolder: async (id, parentId) => {
      const folder = noteFolders.find((item) => item.id === id);
      if (folder) folder.parentId = parentId || "";
      persistNotesTestState();
    },
    DeleteNoteFolder: async (id, mode) => {
      const ids = new Set([id]);
      let added = true;
      while (added) {
        added = false;
        for (const folder of noteFolders) {
          if (folder.parentId && ids.has(folder.parentId) && !ids.has(folder.id)) {
            ids.add(folder.id);
            added = true;
          }
        }
      }
      if (mode === "delete") {
        notes = notes.filter((note) => !note.folderId || !ids.has(note.folderId));
      } else {
        const parent = noteFolders.find((item) => item.id === id)?.parentId || undefined;
        notes.forEach((note) => {
          if (note.folderId === id) note.folderId = parent;
        });
        noteFolders.forEach((folder) => {
          if (folder.parentId === id) folder.parentId = parent || "";
        });
      }
      noteFolders = noteFolders.filter((folder) => !ids.has(folder.id));
      persistNotesTestState();
    },

    WebServerStatus: async () => {
      const sudoMissing = Boolean(window.__webSudoMissing);
      const phpMissing = Boolean(window.__webPhpMissing);
      const pythonMissing = Boolean(window.__webPythonMissing);
      const gunicornInstalled = Boolean(window.__webGunicornInstalled);
      const uvicornCfg = window.__uvicornConfig || { port: 8100, workers: 2, app: "main:app", workDir: "/var/www/scraper-api" };
      const installed = [
          {
            name: "nginx",
            label: "Nginx",
            version: "v1.24.0 (Ubuntu)",
            active: true,
            bootEnabled: true,
            bootState: "enabled",
            configDir: "/etc/nginx",
            logAccess: "/var/log/nginx/access.log",
            logError: "/var/log/nginx/error.log",
            description: "High-performance web server and reverse proxy",
          },
          {
            name: "uvicorn",
            label: "Uvicorn",
            version: "v0.30.1",
            active: true,
            bootEnabled: true,
            bootState: "enabled",
            configDir: "/etc/decora",
            logAccess: "",
            logError: "journal",
            description: "ASGI server for FastAPI and Starlette apps",
            kind: "python",
            unit: "/etc/systemd/system/decora-uvicorn.service",
            configured: true,
            port: uvicornCfg.port,
            workers: uvicornCfg.workers,
            app: uvicornCfg.app,
            workDir: uvicornCfg.workDir,
            startCommand: `uvicorn ${uvicornCfg.app} --host 127.0.0.1 --port ${uvicornCfg.port} --workers ${uvicornCfg.workers}`,
            configFile: "/etc/decora/uvicorn.env",
          },
        ];
      if (gunicornInstalled) {
        installed.push({
          name: "gunicorn",
          label: "Gunicorn",
          version: "v23.0.0",
          active: false,
          bootEnabled: false,
          bootState: "disabled",
          configDir: "/etc/decora",
          logAccess: "",
          logError: "journal",
          description: "WSGI server for Flask and Django apps",
          kind: "python",
          unit: "/etc/systemd/system/decora-gunicorn.service",
          configured: false,
          port: 0,
          workers: 0,
          app: "",
          workDir: "",
          startCommand: "",
          configFile: "/etc/decora/gunicorn.env",
        });
      }
      const available = [
          {
            name: "apache2",
            label: "Apache HTTP Server",
            version: "",
            active: false,
            bootEnabled: false,
            bootState: "",
            configDir: "/etc/apache2",
            logAccess: "/var/log/apache2/access.log",
            logError: "/var/log/apache2/error.log",
            description: "The classic, module-rich web server",
            package: "apache2",
            packageStatus: "available",
            packageDetail: "apache2 2.4.58-1ubuntu8.4 is available from configured apt sources.",
          },
          {
            name: "caddy",
            label: "Caddy",
            version: "",
            active: false,
            bootEnabled: false,
            bootState: "",
            configDir: "/etc/caddy",
            logAccess: "",
            logError: "",
            description: "Modern web server with automatic HTTPS",
            package: "caddy",
            packageStatus: "missing",
            packageDetail:
              "caddy is not in configured apt sources. Add the official Caddy repository, then refresh package lists.",
          },
          {
            name: "openlitespeed",
            label: "OpenLiteSpeed",
            version: "",
            active: false,
            bootEnabled: false,
            bootState: "",
            configDir: "/usr/local/lsws/conf",
            logAccess: "",
            logError: "",
            description: "Event-driven server with built-in caching and web admin",
            package: "openlitespeed",
            packageStatus: "missing",
            packageDetail:
              "openlitespeed is not in configured apt sources. Add the LiteSpeed repository, then refresh package lists.",
          },
          {
            name: "lighttpd",
            label: "Lighttpd",
            version: "",
            active: false,
            bootEnabled: false,
            bootState: "",
            configDir: "/etc/lighttpd",
            logAccess: "/var/log/lighttpd/access.log",
            logError: "/var/log/lighttpd/error.log",
            description: "Lightweight server for low-resource machines",
            package: "lighttpd",
            packageStatus: "available",
            packageDetail: "lighttpd 1.4.73-1ubuntu3 is available from configured apt sources.",
          },
        ];
      if (!gunicornInstalled) {
        available.push({
          name: "gunicorn",
          label: "Gunicorn",
          version: "",
          active: false,
          bootEnabled: false,
          bootState: "",
          configDir: "/etc/decora",
          logAccess: "",
          logError: "journal",
          description: "WSGI server for Flask and Django apps",
          package: "gunicorn",
          kind: "python",
          unit: "decora-gunicorn.service",
          configFile: "/etc/decora/gunicorn.env",
          packageStatus: pythonMissing ? "missing" : "available",
          packageDetail: pythonMissing
            ? "Python 3 is required before installing Gunicorn."
            : "Installed with pip using Python 3.",
        });
      }
      return {
        installed,
        sites: [
          {
            name: "default",
            domains: [],
            kind: "static",
            default: true,
            enabled: true,
            folder: "/var/www/html",
            configPath: "/etc/nginx/sites-available/default",
            lines: "1-78",
            proxyTarget: "",
            https: false,
            logAccess: "/var/log/nginx/access.log",
            logError: "/var/log/nginx/error.log",
            sharedLogs: true,
            serverIp: "203.0.113.20",
          },
          {
            name: "demo-shop",
            domains: ["www.demo-shop.com", "demo-shop.com"],
            kind: "proxy",
            default: false,
            enabled: true,
            folder: "/var/www/demo-shop/current/public",
            configPath: "/etc/nginx/sites-available/demo-shop",
            lines: "6-62, 65-77",
            proxyTarget: "http://127.0.0.1:8010",
            https: true,
            certificate: {
              path: "/etc/nginx/ssl/demo-shop.pem",
              subject:
                'C=US, O="CloudFlare, Inc.", OU=CloudFlare Origin SSL Certificate Authority, L=San Francisco, ST=California',
              expires: "Dec 1 23:59:59 2041 GMT",
              days: 5468,
            },
            logAccess: "/var/log/nginx/access.log",
            logError: "/var/log/nginx/error.log",
            sharedLogs: true,
            serverIp: "203.0.113.20",
          },
        ],
        ports: [
          { proto: "tcp", local: "0.0.0.0:443", process: "nginx", raw: 'LISTEN 0      511          0.0.0.0:443      0.0.0.0:*    users:(("nginx",pid=904,fd=10),("nginx",pid=903,fd=10))' },
          { proto: "tcp", local: "0.0.0.0:80", process: "nginx", raw: 'LISTEN 0      511          0.0.0.0:80       0.0.0.0:*    users:(("nginx",pid=904,fd=7),("nginx",pid=903,fd=7))' },
          { proto: "tcp", local: "[::]:443", process: "nginx", raw: 'LISTEN 0      511             [::]:443         [::]:*    users:(("nginx",pid=904,fd=9),("nginx",pid=903,fd=9))' },
          { proto: "tcp", local: "[::]:80", process: "nginx", raw: 'LISTEN 0      511             [::]:80          [::]:*    users:(("nginx",pid=904,fd=8),("nginx",pid=903,fd=8))' },
        ],
        available,
        configFiles: ["/etc/nginx/nginx.conf", "/etc/nginx/sites-available/default", "/etc/nginx/sites-available/demo-shop"],
        serverIp: "203.0.113.20",
        prerequisites: [
          {
            key: "sudo",
            label: "Privileged access",
            status: sudoMissing ? "missing" : "ok",
            detail: sudoMissing
              ? "Root or passwordless sudo is required to install and manage web servers."
              : "Running as root",
          },
          { key: "package_manager", label: "Package manager", status: "ok", detail: "Using apt-get" },
          { key: "service_manager", label: "Service manager", status: "ok", detail: "Using systemd (systemctl)" },
          {
            key: "php_fpm",
            label: "PHP-FPM",
            status: phpMissing ? "missing" : "ok",
            detail: phpMissing
              ? "PHP-FPM is required before adding PHP sites."
              : "PHP-FPM is ready for PHP sites",
          },
          {
            key: "python",
            label: "Python 3",
            status: pythonMissing ? "missing" : "ok",
            detail: pythonMissing
              ? "Python 3 is required to install and configure Uvicorn or Gunicorn."
              : "Python 3.12.3",
          },
          {
            key: "pip",
            label: "pip",
            status: pythonMissing ? "missing" : "ok",
            detail: pythonMissing
              ? "pip is required for Python to install Uvicorn and Gunicorn."
              : "pip 24.0",
          },
        ],
      };
    },
    WebServerAction: async (serverId, action, name) => {
      if (name === "gunicorn") {
        if (action === "install") window.__webGunicornInstalled = true;
        if (action === "uninstall") window.__webGunicornInstalled = false;
      }
      return { output: `${action} ${name}`, message: `${name}: ${action} ok`, exitCode: 0 };
    },
    WebServerConfigure: async (serverId, input) => {
      window.__lastWebConfigure = { ...input };
      if (input.name === "uvicorn") window.__uvicornConfig = { ...input };
      return { output: "", message: `${input.name} configured`, exitCode: 0 };
    },
    WebServerLogs: async () =>
      "2026/12/12 09:14:02 [error] 904#904: *182 upstream timed out (110: Connection timed out) while reading response header\n2026/12/12 09:15:44 [warn] 904#904: *183 an upstream response is buffered to a temporary file",
    AddWebServerSite: async (serverId, input) => ({ output: "", message: `Site ${input.domain} added`, exitCode: 0 }),
    UpdateWebServerSite: async (serverId, name, input) => ({ output: "", message: `Site ${input.domain} updated`, exitCode: 0 }),
    DeleteWebServerSite: async (serverId, name) => ({ output: "", message: `Site ${name} removed`, exitCode: 0 }),
    Pm2Status: async () =>
      window.__pm2Installed === false
        ? { installed: false, version: "", runtime: "", saved: false, processes: [] }
        : ({
      installed: true,
      version: "5.4.2",
      runtime: "bun",
      saved: true,
      processes: [
        {
          id: 0,
          name: "api",
          pid: 4321,
          status: "online",
          cpu: 12.4,
          memory: "142.0 MiB",
          memoryBytes: 148897792,
          uptime: "6d 4h",
          restarts: 2,
          unstableRestarts: 0,
          mode: "cluster",
          interpreter: "bun",
          script: "/var/www/api/server.js",
          cwd: "/var/www/api",
          args: "",
          namespace: "default",
          watch: false,
        },
        {
          id: 1,
          name: "worker",
          pid: 4388,
          status: "online",
          cpu: 1.2,
          memory: "58.4 MiB",
          memoryBytes: 61236838,
          uptime: "2d 11h",
          restarts: 0,
          unstableRestarts: 0,
          mode: "fork",
          interpreter: "node",
          script: "/var/www/worker/index.js",
          cwd: "/var/www/worker",
          args: "",
          namespace: "default",
          watch: false,
        },
      ],
    }),
    Pm2Action: async (serverId, input) => {
      window.__lastPm2Action = input;
      if (input.action === "uninstall") window.__pm2Installed = false;
      if (input.action === "logs") {
        return { output: "api | server ready on port 3000\napi | GET /health 200 12ms\n", message: "", exitCode: 0 };
      }
      return { output: "", message: `PM2 ${input.action} ok`, exitCode: 0 };
    },
    WebServerSitePreview: async (input) =>
      `server {\n    listen 80;\n    listen [::]:80;\n    server_name ${input.domain || "example.com"};\n\n    root ${input.folder || "/var/www/example.com"};\n    index index.html index.htm;\n\n    location / {\n        try_files $uri $uri/ =404;\n    }\n}\n`,

    DatabasesStatus: async (serverId, engine) => {
      const mysqlInstalled = Boolean(mockMysqlVariant);
      const engines = [
        {
          engine: "mysql",
          label: mysqlInstalled ? (mockMysqlVariant === "mariadb" ? "MariaDB" : "MySQL") : "MySQL / MariaDB",
          version: mysqlInstalled ? (mockMysqlVariant === "mariadb" ? "10.11.6" : "8.4.2") : "",
          service: mysqlInstalled ? (mockMysqlVariant === "mariadb" ? "mariadb" : "mysql") : "mariadb",
          package: mockMysqlVariant === "mysql" ? "mysql-server" : "mariadb-server",
          client: "mysql",
          installed: mysqlInstalled,
          active: mysqlInstalled,
          bootEnabled: mysqlInstalled,
          bootState: mysqlInstalled ? "enabled" : "disabled",
        },
        { engine: "postgresql", label: "PostgreSQL", version: "16.16", service: "postgresql", package: "postgresql", client: "psql", installed: true, active: true, bootEnabled: true, bootState: "enabled" },
        { engine: "mongodb", label: "MongoDB", version: mockMongoInstalled ? "8.0.4" : "", service: "mongod", package: "mongodb-org", client: "mongosh", installed: mockMongoInstalled, active: mockMongoInstalled, bootEnabled: mockMongoInstalled, bootState: mockMongoInstalled ? "enabled" : "" },
        { engine: "redis", label: "Redis", version: "7.0.15", service: "redis-server", package: "redis-server", client: "redis-cli", installed: true, active: true, bootEnabled: true, bootState: "enabled" },
      ];
      const pg = engine === "postgresql";
      return {
        engine,
        engines,
        databases: pg
          ? [
              { name: "demo-shop_db", size: "98.7 MB", owner: "deploy", encoding: "UTF8", system: false },
              { name: "postgres", size: "7.5 MB", owner: "postgres", encoding: "UTF8", system: true },
            ]
          : [],
        users: pg
          ? [
              { name: "deploy", role: "login", login: true, system: false },
              { name: "postgres", role: "superuser", login: true, system: true },
            ]
          : [],
        serverIp: "203.0.113.20",
        message: "",
        logPaths: ["/var/log/postgresql/postgresql-16-main.log"],
        configFiles: ["/etc/postgresql/16/main/postgresql.conf", "/etc/postgresql/16/main/pg_hba.conf"],
      };
    },
    DatabaseAction: async (serverId, engine, action) => {
      window.__lastDatabaseAction = { serverId, engine, action };
      const [base, variant] = String(action).split(":");
      if (base === "install") {
        if (engine === "mysql") mockMysqlVariant = variant === "mariadb" ? "mariadb" : "mysql";
        if (engine === "mongodb") mockMongoInstalled = true;
        const labels = { postgresql: "PostgreSQL", mysql: "MySQL", mariadb: "MariaDB", mongodb: "MongoDB", redis: "Redis" };
        return { output: "", message: `${labels[variant] || engine} installed`, exitCode: 0 };
      }
      if (base === "uninstall") {
        if (engine === "mysql") mockMysqlVariant = "";
        if (engine === "mongodb") mockMongoInstalled = false;
        return { output: "", message: `${engine} removed`, exitCode: 0 };
      }
      return { output: `${action} ${engine}`, message: `${engine}: ${action} ok`, exitCode: 0 };
    },
    DatabaseConsole: async (serverId, engine, database, statement) => ({ output: `${engine} ${database}: ${statement}\n(1 row)`, message: "Query executed", exitCode: 0 }),
    DatabaseLogs: async () => "2026-12-12 09:14:02.104 UTC [904] LOG:  database system is ready to accept connections\n2026-12-12 09:16:44.553 UTC [1042] ERROR:  relation \"users\" does not exist",
    DatabaseUserGrants: async (serverId, engine, user) => `Role name | Attributes | Member of\n----------+------------+-----------\n${user}   |            | {}`,
    ReadSystemFile: async (serverId, path) => `# ${path}\n# managed by Decora\nlisten_addresses = 'localhost'\nport = 5432\nmax_connections = 100\n`,
    CreateSystemDatabase: async () => ({ output: "", message: "Database created", exitCode: 0 }),
    DeleteSystemDatabase: async (serverId, engine, name) => ({ output: "", message: `Database ${name} deleted`, exitCode: 0 }),
    CreateDatabaseUser: async () => ({ output: "", message: "User created", exitCode: 0 }),
    DeleteDatabaseUser: async (serverId, engine, name) => ({ output: "", message: `User ${name} deleted`, exitCode: 0 }),
    SetDatabaseUserPassword: async (serverId, engine, user) => ({ output: "", message: `Password updated for ${user}`, exitCode: 0 }),
    RenameDatabaseUser: async (serverId, engine, user, next) => ({ output: "", message: `User renamed to ${next}`, exitCode: 0 }),
    GrantDatabaseUser: async (serverId, input) => ({ output: "", message: `Granted on ${input.database}`, exitCode: 0 }),
    CreateDatabaseAndUser: async (serverId, input) => ({ output: "", message: `Created ${input.database} and ${input.user}`, exitCode: 0 }),

    RuntimesStatus: async () => {
      if (window.__runtimesFail) throw new Error("Could not read runtime versions");
      const runtimes = [
        { runtime: "node", label: "Node.js", installed: true, versions: [
          { version: "24.12.0", source: "managed", path: "/usr/local/lib/nodejs/node-v24.12.0-linux-x64/bin/node", default: false },
          { version: "22.21.0", source: "managed", path: "/usr/local/lib/nodejs/node-v22.21.0-linux-x64/bin/node", default: true },
          { version: "20.18.0", source: "nvm", path: "/root/.nvm/versions/node/v20.18.0/bin/node", default: false },
        ], note: "Official Node.js builds for the server architecture, checked against the published SHA-256 checksums. The first version you install becomes the default." },
        { runtime: "bun", label: "Bun", installed: true, versions: [{ version: "1.1.30", source: "system", path: "/usr/local/bin/bun", default: true }], note: "Installed for the selected user with Bun's official installer." },
        { runtime: "go", label: "Go", installed: true, versions: [{ version: "1.24.0", source: "system", path: "/usr/local/go/bin/go", default: true }], note: "Installed with the system package manager." },
        { runtime: "php", label: "PHP", installed: true, versions: [{ version: "8.3.6", source: "system", path: "/usr/bin/php", default: true }], note: "Installed with the system package manager." },
      ];
      return {
        arch: "x86_64",
        users: ["root", "deploy"],
        runtimes: window.__runtimesEmpty
          ? runtimes.map((entry) => ({ ...entry, installed: false, versions: [] }))
          : runtimes,
      };
    },
    AvailableRuntimeVersions: async (runtime) =>
      runtime === "node"
        ? [
            { version: "26.15.0", label: "26.15.0 (Active LTS)", lts: true },
            { version: "24.12.0", label: "24.12.0 (Maintenance LTS)", lts: true },
            { version: "22.21.0", label: "22.21.0 (Maintenance LTS)", lts: true },
            { version: "27.2.0", label: "27.2.0 (Current)", lts: false },
          ]
        : [],
    InstallRuntimeVersion: async (serverId, input) => {
      window.__lastRuntimeAction = { action: "install", runtime: input.runtime, version: input.version, user: input.user };
      return { output: "", message: `${input.runtime} installed`, exitCode: 0 };
    },
    SetRuntimeDefault: async (serverId, runtime, version) => {
      window.__lastRuntimeAction = { action: "default", runtime, version };
      return { output: "", message: `Default set to ${version}`, exitCode: 0 };
    },
    UninstallRuntimeVersion: async (serverId, runtime, version) => {
      window.__lastRuntimeAction = { action: "uninstall", runtime, version };
      return { output: "", message: `${runtime} ${version} removed`, exitCode: 0 };
    },
    InstallNvm: async (serverId, user) => {
      window.__lastRuntimeAction = { action: "nvm", user };
      return { output: "", message: `nvm installed for ${user}`, exitCode: 0 };
    },

    CronStatus: async (serverId, user) => {
      if (window.__cronFail) throw new Error("Could not read cron jobs");
      const rootRaw = [
        "# m h dom mon dow command",
        "MAILTO=ops@example.com",
        "PATH=/usr/local/bin:/usr/bin:/bin",
        "# Nightly backup",
        "0 3 * * * /usr/local/bin/backup.sh --full",
        "*/15 * * * * php /var/www/shop/artisan schedule:run >> /dev/null 2>&1",
        "# Start queue worker at boot",
        "@reboot /usr/local/bin/start-queue.sh",
        "",
      ].join("\n");
      const deployRaw = [
        "MAILTO=deploy@example.com",
        "# Clean old uploads",
        "30 4 * * * /home/deploy/cleanup.sh",
        "",
      ].join("\n");
      const empty = Boolean(window.__cronEmpty);
      return {
        active: true,
        bootEnabled: true,
        timezone: "+06",
        user,
        users: ["root", "deploy"],
        jobs: empty
          ? []
          : user === "root"
            ? [
                { line: 5, commentLine: 4, schedule: "0 3 * * *", command: "/usr/local/bin/backup.sh --full", comment: "Nightly backup" },
                { line: 6, commentLine: 0, schedule: "*/15 * * * *", command: "php /var/www/shop/artisan schedule:run >> /dev/null 2>&1", comment: "" },
                { line: 8, commentLine: 7, schedule: "@reboot", command: "/usr/local/bin/start-queue.sh", comment: "Start queue worker at boot" },
              ]
            : [
                { line: 3, commentLine: 2, schedule: "30 4 * * *", command: "/home/deploy/cleanup.sh", comment: "Clean old uploads" },
              ],
        variables: empty
          ? []
          : user === "root"
            ? [
                { name: "MAILTO", value: "ops@example.com" },
                { name: "PATH", value: "/usr/local/bin:/usr/bin:/bin" },
              ]
            : [{ name: "MAILTO", value: "deploy@example.com" }],
        raw: empty ? "" : user === "root" ? rootRaw : deployRaw,
        systemFiles: [
          {
            path: "/etc/crontab",
            content: [
              "SHELL=/bin/sh",
              "PATH=/usr/local/sbin:/usr/local/bin:/sbin:/bin:/usr/sbin:/usr/bin",
              "# Run hourly jobs",
              "17 * * * *\troot\tcd / && run-parts --report /etc/cron.hourly",
              "",
            ].join("\n"),
          },
          {
            path: "/etc/cron.d/decora",
            content: [
              "# Decora maintenance",
              "30 2 * * *\troot\t/usr/local/bin/decora-check",
              "",
            ].join("\n"),
          },
        ],
      };
    },
    AddCronJob: async (serverId, user, input) => {
      window.__lastCronAction = { action: "add", user, ...input };
      return { output: "", message: "Cron job added", exitCode: 0 };
    },
    AddCronVariable: async (serverId, user, name, value) => {
      window.__lastCronAction = { action: "variable", user, name, value };
      return { output: "", message: "Variable added", exitCode: 0 };
    },
    DeleteCronJob: async (serverId, user, line, commentLine) => {
      window.__lastCronAction = { action: "delete", user, line, commentLine };
      return { output: "", message: "Cron job deleted", exitCode: 0 };
    },
    SaveCronRaw: async (serverId, user, raw) => {
      window.__lastCronAction = { action: "raw", user, raw };
      return { output: "", message: "Crontab saved", exitCode: 0 };
    },
    CronLogs: async () => "Dec 12 09:00:01 my-server CRON[1204]: (root) CMD (cd / && run-parts --report /etc/cron.hourly)\nDec 12 09:00:01 my-server CRON[1205]: (root) MAIL (mailed 41 bytes of output)",

    ProcessesStatus: async () => {
      if (window.__processesFail) throw new Error("Could not read processes");
      return {
      total: 200,
      load: "0.18 0.13 0.09",
      processes: [
        { pid: 903, user: "root", cpu: 0.0, mem: 0.2, rss: "14.2 MB", uptime: "2d 4h", name: "nginx", command: "nginx: master process /usr/sbin/nginx -g daemon on; master_process on;", kernel: false },
        { pid: 904, user: "www-data", cpu: 0.0, mem: 0.3, rss: "18.4 MB", uptime: "2d 4h", name: "nginx", command: "nginx: worker process", kernel: false },
        { pid: 108434, user: "deploy", cpu: 1.2, mem: 0.8, rss: "69.3 MB", uptime: "2h 13m", name: "php", command: "php /usr/bin/php /var/www/demo-shop/current/artisan octane:start --server=roadrunner", kernel: false },
        { pid: 108514, user: "deploy", cpu: 1.2, mem: 1.3, rss: "102.8 MB", uptime: "2h 13m", name: "php8.3", command: "php8.3 /usr/bin/php8.3 artisan horizon:work redis --name=default --supervisor=adaptive", kernel: false },
        { pid: 112843, user: "deploy", cpu: 0.7, mem: 1.4, rss: "115.9 MB", uptime: "1h 2m", name: "php8.3", command: "php8.3 /usr/bin/php8.3 /var/www/demo-shop/releases/20261212175147/vendor/bin/roadrunner", kernel: false },
        { pid: 119333, user: "root", cpu: 0.7, mem: 0.1, rss: "11.1 MB", uptime: "27s", name: "systemd", command: "/usr/lib/systemd/systemd --user", kernel: false },
        { pid: 845, user: "redis", cpu: 0.4, mem: 0.2, rss: "16.8 MB", uptime: "2d 0h", name: "redis-server", command: "/usr/bin/redis-server 127.0.0.1:6379", kernel: false },
        { pid: 108624, user: "postgres", cpu: 0.4, mem: 0.6, rss: "50.7 MB", uptime: "2h 8m", name: "postgres", command: "postgres: 16/main: deploy demo-shop_db 127.0.0.1(56168) idle", kernel: false },
        { pid: 108450, user: "deploy", cpu: 0.1, mem: 0.8, rss: "66.6 MB", uptime: "2h 13m", name: "rr", command: "/usr/local/bin/rr -c /var/www/demo-shop/releases/20261212175147/.rr.yaml -o version", kernel: false },
        { pid: 108474, user: "deploy", cpu: 0.1, mem: 0.8, rss: "69.5 MB", uptime: "2h 13m", name: "php", command: "php /usr/bin/php /var/www/demo-shop/current/artisan horizon", kernel: false },
        { pid: 5, user: "root", cpu: 0.0, mem: 0.0, rss: "0 KB", uptime: "3d 4h", name: "[kthreadd]", command: "[kthreadd]", kernel: true },
      ],
    };
    },
    ProcessAction: async (serverId, pid, action) => {
      window.__lastProcessAction = { kind: "process", pid, action };
      return { output: "", message: `${action} sent to ${pid}`, exitCode: 0 };
    },
    ProcessDetails: async (serverId, pid) => `PID ${pid}\nPPID 1\nUSER deploy\nSTAT Ssl\nCPU 1.2\nMEM 0.8\nRSS 70964\nVSZ 412344\nELAPSED 02:13:44\nCOMMAND php artisan octane:start`,
    ServicesStatus: async () => {
      if (window.__processesFail) throw new Error("Could not read processes");
      return {
      failed: 1,
      services: [
        { name: "apparmor", unit: "apparmor.service", state: "exited", active: false, failed: false, boot: "enabled", description: "Load AppArmor profiles" },
        { name: "apport", unit: "apport.service", state: "dead", active: false, failed: false, boot: "static", description: "automatic crash report generation" },
        { name: "apt-daily-upgrade", unit: "apt-daily-upgrade.service", state: "dead", active: false, failed: false, boot: "static", description: "Daily apt upgrade and clean activities" },
        { name: "apt-daily", unit: "apt-daily.service", state: "dead", active: false, failed: false, boot: "static", description: "Daily apt download activities" },
        { name: "auditd", unit: "auditd.service", state: "dead", active: false, failed: false, boot: "—", description: "auditd.service" },
        { name: "caddy", unit: "caddy.service", state: "failed", active: false, failed: true, boot: "—", description: "caddy.service" },
        { name: "certbot", unit: "certbot.service", state: "dead", active: false, failed: false, boot: "static", description: "certbot.service" },
        { name: "cloud-init", unit: "cloud-init.service", state: "exited", active: false, failed: false, boot: "enabled", description: "Cloud-init: Network Stage" },
        { name: "console-getty", unit: "console-getty.service", state: "dead", active: false, failed: false, boot: "disabled", description: "console-getty.service" },
        { name: "nginx", unit: "nginx.service", state: "running", active: true, failed: false, boot: "enabled", description: "A high performance web server and a reverse proxy server" },
        { name: "postgresql", unit: "postgresql.service", state: "running", active: true, failed: false, boot: "enabled", description: "PostgreSQL RDBMS" },
      ],
    };
    },
    ServiceAction: async (serverId, name, action) => {
      window.__lastProcessAction = { kind: "service", name, action };
      if (action === "status") return { output: `● ${name}\n   Loaded: loaded\n   Active: active (running)\n   Main PID: 904 (nginx)`, message: `${name}: status ok`, exitCode: 0 };
      if (action === "logs") return { output: `${name}: Dec 12 20:01:02 started\n${name}: ready for connections`, message: `${name}: logs ok`, exitCode: 0 };
      if (action === "unit") return { output: `[Unit]\nDescription=${name} service\nAfter=network.target\n\n[Service]\nExecStart=/usr/sbin/${name}`, message: `${name}: unit ok`, exitCode: 0 };
      return { output: `service ${name}: ${action}`, message: `${name}: ${action} ok`, exitCode: 0 };
    },
    ListeningPorts: async () => {
      if (window.__processesFail) throw new Error("Could not read processes");
      return [
      { proto: "tcp", port: 22, address: "0.0.0.0", process: "sshd", pid: 886 },
      { proto: "tcp", port: 22, address: "[::]", process: "sshd", pid: 886 },
      { proto: "tcp", port: 53, address: "127.0.0.53", process: "systemd-resolve", pid: 766 },
      { proto: "tcp", port: 53, address: "127.0.0.53%lo", process: "systemd-resolve", pid: 766 },
      { proto: "udp", port: 53, address: "127.0.0.53", process: "systemd-resolve", pid: 766 },
      { proto: "udp", port: 53, address: "127.0.0.53%lo", process: "systemd-resolve", pid: 766 },
      { proto: "tcp", port: 80, address: "0.0.0.0", process: "nginx", pid: 904 },
      { proto: "tcp", port: 80, address: "[::]", process: "nginx", pid: 904 },
      { proto: "tcp", port: 443, address: "0.0.0.0", process: "nginx", pid: 904 },
      { proto: "tcp", port: 443, address: "[::]", process: "nginx", pid: 904 },
      { proto: "tcp", port: 5432, address: "127.0.0.1", process: "postgres", pid: 942 },
      { proto: "tcp", port: 6379, address: "127.0.0.1", process: "redis-server", pid: 845 },
      { proto: "tcp", port: 8010, address: "127.0.0.1", process: "rr", pid: 108450 },
      ];
    },

    UsersStatus: async () => {
      if (window.__usersFail) throw new Error("Could not read users");
      const groupSpec = [
        ["root", 0, ["root"]],
        ["adm", 4, ["deploy"]],
        ["audio", 29, []],
        ["lxd", 110, []],
        ["plugdev", 46, []],
        ["sudo", 27, ["deploy"]],
        ["systemd-journal", 1015, []],
        ["users", 100, []],
        ["video", 44, []],
        ["www-data", 33, ["www-data", "deploy"]],
        ["deploy", 1000, ["deploy"]],
        ["ops", 1001, ["ops"]],
        ["_ssh", 103, []],
        ["admin", 1025, ["deploy"]],
        ["backup", 34, []],
        ["bin", 2, []],
        ["caddy", 1026, []],
        ["cdrom", 24, []],
        ["crontab", 1027, []],
        ["daemon", 1, []],
        ["dialout", 20, []],
        ["dip", 30, []],
        ["disk", 6, []],
        ["fax", 21, []],
        ["floppy", 25, []],
        ["fwupd-refresh", 113, []],
        ["games", 60, []],
        ["input", 104, []],
        ["irc", 39, []],
        ["kmem", 9, []],
        ["kvm", 108, []],
        ["landscape", 115, []],
        ["list", 38, []],
        ["lp", 7, []],
        ["mail", 8, []],
        ["man", 12, []],
        ["messagebus", 106, []],
        ["netdev", 109, []],
        ["news", 11, []],
        ["nogroup", 65534, []],
        ["operator", 37, []],
        ["proxy", 13, []],
        ["rdma", 116, []],
        ["radio", 36, []],
        ["postgres", 114, []],
      ];
      return {
        currentUser: "root",
        adminGroup: "sudo",
        users: [
          { name: "root", uid: 0, gid: 0, gecos: "root", home: "/root", shell: "/bin/bash", groups: ["root"], primaryGroup: "root", admin: false, system: false, root: true, current: true, locked: true, lastLogin: "Dec 12, 2026 at 8:01 PM", expires: "" },
          { name: "deploy", uid: 1000, gid: 1000, gecos: "deploy", home: "/home/deploy", shell: "/bin/bash", groups: ["deploy", "sudo", "www-data"], primaryGroup: "deploy", admin: true, system: false, root: false, current: false, locked: false, lastLogin: "Dec 12, 2026 at 6:01 PM", expires: "" },
          { name: "ops", uid: 1001, gid: 1001, gecos: "Ops Bot", home: "/home/ops", shell: "/bin/bash", groups: ["ops", "sudo"], primaryGroup: "ops", admin: true, system: false, root: false, current: false, locked: true, lastLogin: "Never", expires: "" },
          { name: "www-data", uid: 33, gid: 33, gecos: "www-data", home: "/var/www", shell: "/usr/sbin/nologin", groups: ["www-data"], primaryGroup: "www-data", admin: false, system: true, root: false, current: false, locked: true, lastLogin: "Never", expires: "" },
        ],
        groups: groupSpec.map(([name, gid, members]) => ({
          name,
          gid,
          members,
          system: gid < 1000,
          primary: gid === 0 || gid === 1000,
        })),
      };
    },
    SudoRules: async () => `Defaults        env_reset\nDefaults        mail_badpass\nDefaults        secure_path="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"\n\nroot    ALL=(ALL:ALL) ALL\n%sudo   ALL=(ALL:ALL) ALL\n\n#includedir /etc/sudoers.d`,
    UserSessions: async () => [
      { user: "root", tty: "pts/0", login: "2026-12-12 20:01", idle: "00:00", host: "203.0.113.20", pid: 886 },
      { user: "deploy", tty: "pts/1", login: "2026-12-12 18:01", idle: "00:29", host: "203.0.113.21", pid: 1204 },
    ],
    CreateUser: async (serverId, input) => {
      const { password, ...safe } = input;
      window.__lastUserAction = { action: "create", ...safe, hasPassword: Boolean(password) };
      return { output: "", message: `User ${input.name} created`, exitCode: 0 };
    },
    UpdateUser: async (serverId, input) => {
      window.__lastUserAction = { action: "update", ...input };
      return { output: "", message: `User ${input.name} updated`, exitCode: 0 };
    },
    DeleteUser: async (serverId, name, removeHome) => {
      window.__lastUserAction = { action: "delete", name, removeHome: Boolean(removeHome) };
      return { output: "", message: `User ${name} deleted`, exitCode: 0 };
    },
    SetUserPassword: async (serverId, name, password) => {
      window.__lastUserAction = { action: "password", name, hasPassword: String(password).length > 0 };
      return { output: "", message: `Password updated for ${name}`, exitCode: 0 };
    },
    SetUserLocked: async (serverId, name, locked) => {
      window.__lastUserAction = { action: "lock", name, locked };
      return { output: "", message: `User ${name} ${locked ? "locked" : "unlocked"}`, exitCode: 0 };
    },
    CreateGroup: async (serverId, input) => {
      window.__lastUserAction = { action: "create-group", ...input };
      return { output: "", message: `Group ${input.name} created`, exitCode: 0 };
    },
    DeleteGroup: async (serverId, name) => {
      window.__lastUserAction = { action: "delete-group", name };
      return { output: "", message: `Group ${name} deleted`, exitCode: 0 };
    },

    // Settings modal helpers used in later phases.
    FinanceStatus: async () => ({ ...financeStatus }),
    FinanceConfigure: async (clientId, clientSecret, sheetName) => {
      if (!clientId) throw new Error("enter the Google OAuth Client ID");
      if (!clientId.endsWith(".apps.googleusercontent.com")) throw new Error("the Google OAuth Client ID should end with .apps.googleusercontent.com");
      if (!clientSecret && !financeStatus.secretStored) throw new Error("enter the Google OAuth Client secret");
      financeStatus = { ...financeStatus, configured: true, secretStored: true, clientId, sheetName: sheetName || "Decora Finance" };
      settings.google_client_id = clientId;
      settings.google_sheet_name = sheetName || "Decora Finance";
      return { ...financeStatus };
    },
    FinanceConnect: async () => {
      if (!financeStatus.configured) throw new Error("save the Google OAuth Client ID and secret first");
      financeStatus = {
        ...financeStatus,
        mode: "google",
        connected: true,
        email: "owner@example.com",
        sheetId: "sheet-demo",
        sheetUrl: "https://docs.google.com/spreadsheets/d/sheet-demo/edit",
        state: "synced",
        lastSyncedAt: new Date().toISOString(),
        pending: 0,
        error: "",
      };
      settings.finance_storage = "google";
      return { ...financeStatus };
    },
    FinanceDisconnect: async () => {
      financeStatus = {
        ...financeStatus,
        mode: "local",
        connected: false,
        email: "",
        sheetId: "",
        sheetUrl: "",
        state: "local",
        lastSyncedAt: "",
        pending: 0,
        error: "",
      };
      settings.finance_storage = "local";
      return { ...financeStatus };
    },
    FinanceTestConnection: async () => {
      if (!financeStatus.connected) throw new Error("not connected: click Connect to sign in to Google");
      return `Connected as ${financeStatus.email}`;
    },
    FinanceSyncNow: async () => ({ ...financeStatus }),
    FinanceSetStorage: async (mode) => {
      if (mode === "google" && !financeStatus.connected) throw new Error("connect Google Sheets before selecting it as the storage location");
      financeStatus = { ...financeStatus, mode, state: mode === "google" ? (financeStatus.pending ? "pending" : "synced") : "local" };
      settings.finance_storage = mode;
      return { ...financeStatus };
    },
    FinanceSyncLog: async () => [
      { id: 2, at: new Date().toISOString(), level: "info", message: "Connected to Google Sheets and pushed local finance data." },
      { id: 1, at: new Date().toISOString(), level: "info", message: "Backed up the local database." },
    ],
    NotesSyncStatus: async () => ({ ...notesSyncStatus }),
    NotesSyncConfigure: async (clientId, clientSecret, folderName) => {
      if (!clientId) throw new Error("enter the Google OAuth Client ID");
      if (!clientId.endsWith(".apps.googleusercontent.com")) throw new Error("the Google OAuth Client ID should end with .apps.googleusercontent.com");
      if (!clientSecret && !notesSyncStatus.secretStored) throw new Error("enter the Google OAuth Client secret");
      notesSyncStatus = {
        ...notesSyncStatus,
        configured: true,
        secretStored: true,
        clientId,
        folderName: folderName || "Decora Notes",
        state: notesSyncStatus.connected ? notesSyncStatus.state : "disconnected",
      };
      return { ...notesSyncStatus };
    },
    NotesSyncConnect: async () => {
      window.__notesSyncConnectCalls = (window.__notesSyncConnectCalls || 0) + 1;
      if (!notesSyncStatus.configured) throw new Error("save the Google OAuth Client ID and secret first");
      notesSyncStatus = {
        ...notesSyncStatus,
        connected: true,
        folderId: "notes-folder-demo",
        email: "owner@example.com",
        state: notesSyncStatus.lastSyncedAt ? "synced" : "connected",
        error: "",
      };
      return { ...notesSyncStatus };
    },
    NotesSyncDisconnect: async () => {
      notesSyncStatus = {
        ...notesSyncStatus,
        connected: false,
        folderId: "",
        email: "",
        state: notesSyncStatus.configured ? "disconnected" : "not_configured",
        error: "",
      };
      return { ...notesSyncStatus };
    },
    NotesSyncTestConnection: async () => {
      if (!notesSyncStatus.connected) throw new Error("google_not_connected");
      return `Connected to Google Drive as ${notesSyncStatus.email}`;
    },
    NotesSyncNow: async () => {
      if (!notesSyncStatus.connected) throw new Error("google_not_connected");
      notesSyncStatus = {
        ...notesSyncStatus,
        lastSyncedAt: new Date().toISOString(),
        state: "synced",
        error: "",
      };
      return { ...notesSyncStatus };
    },
    BackupNow: async () => ({ name: "Decora-2026-12-10-120000-000.db", path: "/Users/me/Library/Application Support/Decora/data/backups/Decora-2026-12-10-120000-000.db", size: 48210, modTime: new Date().toISOString() }),
    ListBackups: async () => [{ name: "Decora-2026-12-10-090000-000.db", path: "/Users/me/Library/Application Support/Decora/data/backups/Decora-2026-12-10-090000-000.db", size: 48210, modTime: now }],
    DataFolder: async () => "/Users/me/Library/Application Support/Decora/data",
    RevealDataFolder: async () => {},
    SetOpenTabCount: async () => {},
    LogClientError: async () => {},
    QuitApp: async () => {},

    GetDomains: async (filter = {}) => {
      const search = String(filter.search || "").trim().toLowerCase();
      let list = domainRecords.filter((domain) => {
        if (search && ![domain.name, domain.registrar, domain.siteName, domain.notes, domain.serverName]
          .some((value) => String(value || "").toLowerCase().includes(search))) return false;
        if (filter.filter === "expiring_soon") return domain.daysLeft !== undefined && domain.daysLeft >= 0 && domain.daysLeft <= 30;
        if (filter.filter === "expired") return domain.daysLeft !== undefined && domain.daysLeft < 0;
        if (filter.filter === "auto_renew_off") return domain.autoRenew === "off";
        if (filter.filter === "linked_server") return Boolean(domain.serverId);
        return true;
      });
      const sort = filter.sort || "expiry";
      list = [...list].sort((a, b) => {
        if (sort === "name") return a.name.localeCompare(b.name);
        if (sort === "registrar") return (a.registrar || "").localeCompare(b.registrar || "") || a.name.localeCompare(b.name);
        return (a.expiryDate ? 0 : 1) - (b.expiryDate ? 0 : 1) ||
          String(a.expiryDate || "").localeCompare(String(b.expiryDate || "")) ||
          a.name.localeCompare(b.name);
      });
      const total = list.length;
      const limit = filter.limit && filter.limit > 0 ? filter.limit : 200;
      const offset = filter.offset && filter.offset > 0 ? filter.offset : 0;
      return { domains: list.slice(offset, offset + limit).map(cloneDomain), total };
    },
    GetDomain: async (id) => {
      const domain = domainRecords.find((item) => item.id === id);
      if (!domain) throw new Error("domain not found");
      return cloneDomain(domain);
    },
    CreateDomain: async (input) => {
      const check = mockNormalizeName(input.name);
      if (!check.valid) throw new Error(check.error);
      if (domainRecords.some((item) => item.name === check.normalized)) {
        throw new Error("a domain with this name already exists");
      }
      const daysLeft = input.expiryDate ? daysBetweenDates(input.expiryDate) : undefined;
      const created = {
        id: `dom-${Date.now()}`,
        name: check.normalized,
        registrar: input.registrar || "",
        expiryDate: input.expiryDate || undefined,
        autoRenew: input.autoRenew || "unknown",
        serverId: input.serverId || undefined,
        serverName: servers.find((server) => server.id === input.serverId)?.name,
        siteName: input.siteName || undefined,
        notes: input.notes || undefined,
        daysLeft,
        expiryStatus: domainStatusForDays(daysLeft),
        createdAt: new Date().toISOString(),
        updatedAt: new Date().toISOString(),
      };
      domainRecords.push(created);
      return cloneDomain(created);
    },
    UpdateDomain: async (id, input) => {
      const domain = domainRecords.find((item) => item.id === id);
      if (!domain) throw new Error("domain not found");
      const check = mockNormalizeName(input.name);
      if (!check.valid) throw new Error(check.error);
      if (domainRecords.some((item) => item.id !== id && item.name === check.normalized)) {
        throw new Error("a domain with this name already exists");
      }
      Object.assign(domain, {
        name: check.normalized,
        registrar: input.registrar || "",
        expiryDate: input.expiryDate || undefined,
        autoRenew: input.autoRenew || "unknown",
        serverId: input.serverId || undefined,
        serverName: servers.find((server) => server.id === input.serverId)?.name,
        siteName: input.siteName || undefined,
        notes: input.notes || undefined,
        updatedAt: new Date().toISOString(),
      });
      const daysLeft = domain.expiryDate ? daysBetweenDates(domain.expiryDate) : undefined;
      domain.daysLeft = daysLeft;
      domain.expiryStatus = domainStatusForDays(daysLeft);
      return cloneDomain(domain);
    },
    DeleteDomain: async (id) => {
      domainRecords = domainRecords.filter((item) => item.id !== id);
      domainAlerts = domainAlerts.filter((item) => item.domainId !== id);
    },
    CheckDomainName: async (name) => {
      const check = mockNormalizeName(name);
      if (!check.valid) return { normalized: check.normalized, valid: false, validError: check.error, exists: false };
      const existing = domainRecords.find((item) => item.name === check.normalized);
      return {
        normalized: check.normalized,
        valid: true,
        exists: Boolean(existing),
        existingId: existing?.id,
        existingName: existing?.name,
      };
    },
    GetDomainsSummary: async () => mockDomainSummary(),
    ExportDomainsCSV: async () => "domain,registrar,expiry,auto_renew,server,ssl_expiry\ndemo-shop.com,Cloudflare,2027-01-05,on,demo-server,2027-02-25\n",
    SaveDomainsCSV: async () => "/Users/me/Desktop/decora-domains.csv",
    GetDomainDetail: async (id) => mockDomainDetail(id),
    CheckDomainSSL: async (id) => {
      const detail = mockDomainDetail(id);
      const domain = domainRecords.find((item) => item.id === id);
      domain.ssl = {
        ...(detail.ssl || domainSslFor(domain.name)),
        checkedAt: new Date().toISOString(),
      };
      return { ...domain.ssl, sans: [...domain.ssl.sans] };
    },
    LookupDomainRDAP: async (id) => domainRdapFor(domainRecords.find((item) => item.id === id)),
    LookupDomainDNS: async (id) => domainDnsFor(domainRecords.find((item) => item.id === id)),
    CheckDomain: async (id) => mockDomainDetail(id),
    GetDomainAlerts: async () => domainAlerts.map((alert) => ({ ...alert })),
    DismissDomainAlert: async (id) => {
      const alert = domainAlerts.find((item) => item.id === id);
      if (alert) alert.dismissedAt = new Date().toISOString();
    },
    DismissDomainAlerts: async (domainId) => {
      const nowIso = new Date().toISOString();
      for (const alert of domainAlerts) {
        if (alert.domainId === domainId && !alert.dismissedAt) alert.dismissedAt = nowIso;
      }
    },
    PreviewDomainImport: async (text) => previewDomainImport(text),
    ImportDomains: async (text) => {
      const rows = parseDomainImport(text);
      const jobId = `domain-job-${++domainJobSeq}`;
      const startedAt = new Date().toISOString();
      const initial = { id: jobId, kind: "import", status: "running", done: 0, total: rows.length, failed: 0, startedAt };
      const existing = new Set(domainRecords.map((item) => item.name));
      const snapshots = [];
      const invalidRows = [];
      let added = 0;
      let skipped = 0;
      let invalid = 0;
      let done = 0;
      for (const row of rows) {
        if (row.error) {
          invalid += 1;
          invalidRows.push({ row: row.row, value: row.raw, status: "invalid", message: row.error });
        } else if (existing.has(row.name)) {
          skipped += 1;
        } else {
          added += 1;
          existing.add(row.name);
          const daysLeft = row.expiry ? daysBetweenDates(row.expiry) : undefined;
          domainRecords.push({
            id: `dom-new-${Date.now()}-${done}`,
            name: row.name,
            registrar: row.registrar,
            expiryDate: row.expiry || undefined,
            autoRenew: row.autoRenew,
            daysLeft,
            expiryStatus: domainStatusForDays(daysLeft),
            createdAt: new Date().toISOString(),
            updatedAt: new Date().toISOString(),
          });
        }
        done += 1;
        snapshots.push({
          id: jobId, kind: "import", status: "running", done, total: rows.length, failed: 0,
          added, skipped, invalid, invalidRows: invalidRows.map((item) => ({ ...item })), startedAt,
        });
      }
      scheduleDomainJob(initial, snapshots, "done", "Import complete");
      return { ...initial };
    },
    CheckAllDomains: async () => {
      const jobId = `domain-job-${++domainJobSeq}`;
      const startedAt = new Date().toISOString();
      const ids = domainRecords.map((item) => item.id);
      const initial = { id: jobId, kind: "check-all", status: "running", done: 0, total: ids.length, failed: 0, startedAt };
      const snapshots = [];
      let done = 0;
      let failed = 0;
      for (const domain of domainRecords) {
        done += 1;
        if (domain.ssl && !domain.ssl.ok) failed += 1;
        snapshots.push({ id: jobId, kind: "check-all", status: "running", done, total: ids.length, failed, startedAt });
      }
      scheduleDomainJob(initial, snapshots, "done", "Check complete");
      return { ...initial };
    },
    CancelDomainJob: async (jobId) => {
      const job = domainJobs[jobId];
      if (!job) throw new Error("job not found");
      if (job.status === "running") {
        for (const timer of domainJobTimers[jobId] || []) window.clearTimeout(timer);
        const cancelled = {
          ...job,
          status: "cancelled",
          message: job.kind === "import" ? "Import cancelled" : "Check cancelled",
          finishedAt: new Date().toISOString(),
        };
        domainJobs[jobId] = cancelled;
        emitDomainEvent("domains:job", cancelled);
      }
    },
    DomainJob: async (jobId) => {
      if (!domainJobs[jobId]) throw new Error("job not found");
      return { ...domainJobs[jobId] };
    },

    GetBackupJobs: async () => backupJobDefs.map(decorateBackupJob),
    SaveBackupJob: async (input) => {
      const existing = input.id ? backupJobById(input.id) : null;
      if (existing) {
        Object.assign(existing, {
          name: input.name,
          type: input.type,
          serverId: input.serverId,
          databaseRef: input.databaseRef ? { ...input.databaseRef } : undefined,
          sourcePath: input.sourcePath || "",
          excludePatterns: input.excludePatterns ? [...input.excludePatterns] : [],
          scheduleKind: input.scheduleKind || "manual",
          scheduleTime: input.scheduleTime || "02:00",
          scheduleWeekday: input.scheduleWeekday || 0,
          targetLocalDir: input.targetLocalDir || "",
          targetRemoteDir: input.targetRemoteDir || "",
          destination: input.destination || existing.destination || "server",
          s3Endpoint: input.s3Endpoint || "",
          s3Region: input.s3Region || "",
          s3Bucket: input.s3Bucket || "",
          s3Prefix: input.s3Prefix || "",
          gdriveFolderId: input.gdriveFolderId || "",
          s3CredentialsStored: Boolean(input.s3AccessKeyId && input.s3SecretAccessKey) || Boolean(existing.s3CredentialsStored),
          gdriveCredentialsStored: Boolean(input.gdriveServiceAccountJson) || Boolean(existing.gdriveCredentialsStored),
          keepLastN: input.keepLastN || 0,
          keepDays: input.keepDays || 0,
          compression: input.compression !== false,
          enabled: input.enabled !== false,
          nextDue: (input.scheduleKind || "manual") === "manual" ? "" : "2026-12-18T02:00:00Z",
          updatedAt: new Date().toISOString(),
        });
        return decorateBackupJob(existing);
      }
      const id = `bj-new-${++backupJobSeq}`;
      const created = {
        id,
        name: input.name,
        type: input.type,
        serverId: input.serverId,
        databaseRef: input.databaseRef ? { ...input.databaseRef } : undefined,
        sourcePath: input.sourcePath || "",
        excludePatterns: input.excludePatterns ? [...input.excludePatterns] : [],
        scheduleKind: input.scheduleKind || "manual",
        scheduleTime: input.scheduleTime || "02:00",
        scheduleWeekday: input.scheduleWeekday || 0,
        targetLocalDir: input.targetLocalDir || "",
        targetRemoteDir: input.targetRemoteDir || "",
        destination: input.destination || "server",
        s3Endpoint: input.s3Endpoint || "",
        s3Region: input.s3Region || "",
        s3Bucket: input.s3Bucket || "",
        s3Prefix: input.s3Prefix || "",
        gdriveFolderId: input.gdriveFolderId || "",
        s3CredentialsStored: Boolean(input.s3AccessKeyId && input.s3SecretAccessKey),
        gdriveCredentialsStored: Boolean(input.gdriveServiceAccountJson),
        keepLastN: input.keepLastN || 0,
        keepDays: input.keepDays || 0,
        compression: input.compression !== false,
        enabled: input.enabled !== false,
        overdue: false,
        overdueReason: "",
        nextDue: (input.scheduleKind || "manual") === "manual" ? "" : "2026-12-18T02:00:00Z",
        createdAt: new Date().toISOString(),
        updatedAt: new Date().toISOString(),
      };
      backupJobDefs.push(created);
      return decorateBackupJob(created);
    },
    DeleteBackupJob: async (id) => {
      const index = backupJobDefs.findIndex((job) => job.id === id);
      if (index >= 0) backupJobDefs.splice(index, 1);
    },
    SetBackupJobEnabled: async (id, enabled) => {
      const job = backupJobById(id);
      if (!job) throw new Error("backup job not found");
      job.enabled = enabled;
      job.updatedAt = new Date().toISOString();
      return decorateBackupJob(job);
    },
    GetBackupsSummary: async () => backupSummaryMock(),
    GetMissedBackupJobs: async () => backupMissed.map((item) => ({ ...item })),
    GetBackupHistory: async (filter = {}) => {
      const search = String(filter.search || "").trim().toLowerCase();
      const from = filter.from ? String(filter.from).slice(0, 10) : "";
      const to = filter.to ? String(filter.to).slice(0, 10) : "";
      let list = backupRuns.filter((run) => {
        if (run.deletedAt) return false;
        if (filter.jobId && run.jobId !== filter.jobId) return false;
        if (filter.serverId && run.serverId !== filter.serverId) return false;
        if (filter.status && run.status !== filter.status) return false;
        const date = String(run.startedAt).slice(0, 10);
        if (from && date < from) return false;
        if (to && date > to) return false;
        if (search) {
          const haystack = [run.jobName, run.serverName, run.errorMessage, run.localPath, run.remotePath, run.checksumSha256, run.fileName].join(" ").toLowerCase();
          if (!haystack.includes(search)) return false;
        }
        return true;
      });
      list = [...list].sort((a, b) => (a.startedAt < b.startedAt ? 1 : -1));
      const total = list.length;
      const limit = filter.limit > 0 ? filter.limit : 100;
      const offset = filter.offset > 0 ? filter.offset : 0;
      return { runs: list.slice(offset, offset + limit).map(cloneBackupRun), total };
    },
    GetBackupRun: async (id) => {
      const run = backupRuns.find((item) => item.id === id);
      if (!run) throw new Error("backup run not found");
      return cloneBackupRun(run);
    },
    RunBackupJob: async (id) => {
      const job = backupJobById(id);
      if (!job) throw new Error("backup job not found");
      const run = {
        id: `run-live-${++backupRunSeq}`,
        jobId: job.id,
        jobName: job.name,
        serverId: job.serverId,
        serverName: backupServerName(job.serverId),
        trigger: "manual",
        status: "running",
        scheduledFor: "",
        startedAt: new Date().toISOString(),
        finishedAt: "",
        durationMs: 0,
        sizeBytes: 0,
        checksumSha256: "",
        localPath: "",
        remotePath: "",
        fileName: "",
        errorMessage: "",
        errorDetail: "",
        verified: false,
        createdByApp: true,
      };
      backupRuns.unshift(run);
      simulateBackupRun(run);
      return cloneBackupRun(run);
    },
    CancelBackupRun: async (id) => {
      window.clearTimeout(backupRunTimers[id]);
      const run = backupRuns.find((item) => item.id === id);
      if (!run || run.status !== "running") throw new Error("this backup is not running");
      run.status = "cancelled";
      run.finishedAt = new Date().toISOString();
      run.errorMessage = "Backup cancelled";
      emitBackupEvent("backups:progress", {
        runId: run.id, jobId: run.jobId, serverId: run.serverId,
        phase: "cancelled", status: "cancelled", message: "Backup cancelled",
      });
      emitBackupEvent("backups:run", { ...run });
    },
    RunAllDueBackups: async () => {
      const started = [];
      for (const missed of backupMissed) {
        const job = backupJobById(missed.jobId);
        if (!job) continue;
        const run = {
          id: `run-live-${++backupRunSeq}`,
          jobId: job.id,
          jobName: job.name,
          serverId: job.serverId,
          serverName: backupServerName(job.serverId),
          trigger: "missed-catchup",
          status: "running",
          scheduledFor: missed.scheduledFor,
          startedAt: new Date().toISOString(),
          finishedAt: "",
          durationMs: 0,
          sizeBytes: 0,
          checksumSha256: "",
          localPath: "",
          remotePath: "",
          fileName: "",
          errorMessage: "",
          errorDetail: "",
          verified: false,
          createdByApp: true,
        };
        backupRuns.unshift(run);
        simulateBackupRun(run);
        started.push(cloneBackupRun(run));
      }
      backupMissed = [];
      return started;
    },
    TestBackupRun: async (id) => {
      const run = backupRuns.find((item) => item.id === id);
      if (!run) throw new Error("backup run not found");
      if (run.status !== "success") {
        return { ok: false, message: "This backup did not finish successfully." };
      }
      const job = run.jobId ? backupJobById(run.jobId) : null;
      if (job?.type === "files") {
        return {
          ok: true,
          message: "3 entries",
          entries: ["./data.txt", "./uploads/logo.png", "./config/settings.json"],
        };
      }
      const engine = job?.databaseRef?.engine || "postgresql";
      if (engine === "mysql") return { ok: true, message: "MySQL dump header" };
      if (engine === "mongodb") return { ok: true, message: "MongoDB archive header" };
      if (engine === "redis") return { ok: true, message: "Redis RDB header" };
      return { ok: true, message: "PostgreSQL custom dump header" };
    },
    PreviewBackupRetention: async (jobId) => {
      const job = backupJobById(jobId);
      if (!job) throw new Error("backup job not found");
      if (job.keepLastN <= 0 && job.keepDays <= 0) return [];
      const successes = backupRuns
        .filter((run) => run.jobId === jobId && run.status === "success" && !run.deletedAt && !run.prunedAt && (run.localPath || run.remotePath))
        .sort((a, b) => (a.startedAt < b.startedAt ? 1 : -1));
      const surplus = [];
      successes.forEach((run, index) => {
        let keep = job.keepLastN > 0 && index < job.keepLastN;
        if (job.keepDays > 0) {
          const ageDays = (Date.now() - new Date(run.startedAt).getTime()) / 86400000;
          if (ageDays < job.keepDays) keep = true;
        }
        if (!keep) {
          surplus.push({
            runId: run.id, jobId, jobName: run.jobName,
            fileName: run.fileName || "backup.bin",
            localPath: run.localPath || "", remotePath: run.remotePath || "",
            sizeBytes: run.sizeBytes, startedAt: run.startedAt,
            checksumSha256: run.checksumSha256 || "",
          });
        }
      });
      return surplus;
    },
    CleanBackupRetention: async (jobId, runIds) => {
      const preview = await httpGo.PreviewBackupRetention(jobId);
      const byId = new Map(preview.map((item) => [item.runId, item]));
      const removed = [];
      for (const runId of runIds) {
        const item = byId.get(runId);
        if (!item) throw new Error("that backup is no longer eligible for cleanup");
        const run = backupRuns.find((entry) => entry.id === runId);
        if (run) run.prunedAt = new Date().toISOString();
        removed.push(item);
      }
      return { removed, failed: [], kept: preview.length - removed.length };
    },
    TestBackupSource: async (input) => {
      const serverName = backupServerName(input.serverId) || "the server";
      return {
        ok: true,
        message: input.type === "files"
          ? `Folder and tar are ready on ${serverName}.`
          : `Database connection is ready on ${serverName}.`,
      };
    },
    DownloadBackupRun: async (id) => {
      const run = backupRuns.find((item) => item.id === id);
      if (!run) throw new Error("backup run not found");
      if (!run.localPath) {
        run.localPath = `${backupLocalDir}/${run.fileName || `backup-${run.id}.dump`}`;
      }
      return cloneBackupRun(run);
    },
    RevealBackupRun: async () => {},
    DeleteBackupRun: async (id, confirm) => {
      if (!confirm) throw new Error("confirm deleting the backup file");
      const run = backupRuns.find((item) => item.id === id);
      if (!run) throw new Error("backup run not found");
      run.deletedAt = new Date().toISOString();
      return undefined;
    },
    StartBackupRestore: async (runId, input) => {
      const run = backupRuns.find((item) => item.id === runId);
      if (!run) throw new Error("backup run not found");
      const targetDatabase = String(input.targetDatabase || "").trim();
      if (!targetDatabase) throw new Error("type the target database name");
      if (input.production && String(input.confirmName || "").trim() !== targetDatabase) {
        throw new Error(`type the database name "${targetDatabase}" to confirm the restore`);
      }
      const targetServer = servers.find((server) => server.id === input.targetServerId);
      const engine = input.targetEngine || (run.jobId ? backupJobById(run.jobId)?.databaseRef?.engine : "") || "postgresql";
      const id = `restore-${++backupRestoreSeq}`;
      let safetyBackupRunId = "";
      if (input.safetyBackup) {
        const stamp = new Date().toISOString();
        safetyBackupRunId = `run-safety-${backupRestoreSeq}`;
        backupRuns.unshift({
          id: safetyBackupRunId,
          jobId: "",
          jobName: "Safety backup",
          serverId: input.targetServerId,
          serverName: targetServer?.name || "",
          trigger: "restore-safety",
          status: "success",
          scheduledFor: "",
          startedAt: stamp,
          finishedAt: stamp,
          durationMs: 1200,
          sizeBytes: 48234496,
          checksumSha256: checksumOf("7"),
          localPath: `${backupLocalDir}/backup-safety-backup-${safetyBackupRunId}.dump`,
          remotePath: "",
          fileName: `backup-safety-backup-${safetyBackupRunId}.dump`,
          errorMessage: "",
          errorDetail: "",
          verified: true,
          createdByApp: true,
        });
      }
      const restore = {
        id,
        runId: run.id,
        runFileName: run.fileName || "backup",
        jobId: run.jobId || "",
        jobName: run.jobName || "",
        targetServerId: input.targetServerId || "",
        targetServerName: targetServer?.name || "",
        targetDatabase,
        targetEngine: engine,
        safetyBackupRunId,
        status: "running",
        startedAt: new Date().toISOString(),
        finishedAt: "",
        errorMessage: "",
        errorDetail: "",
        message: "",
        verified: false,
      };
      backupRestores.unshift(restore);
      simulateBackupRestore(restore);
      return { ...restore };
    },
    CancelBackupRestore: async (id) => {
      for (const timer of backupRestoreTimers[id] || []) window.clearTimeout(timer);
      const restore = backupRestores.find((item) => item.id === id);
      if (!restore || restore.status !== "running") throw new Error("this restore is not running");
      restore.status = "cancelled";
      restore.finishedAt = new Date().toISOString();
      restore.errorMessage = "Restore cancelled";
      emitBackupEvent("backups:restore", { ...restore });
    },
    GetBackupRestore: async (id) => {
      const restore = backupRestores.find((item) => item.id === id);
      if (!restore) throw new Error("restore record not found");
      return { ...restore };
    },
    ListBackupRestores: async (runId = "") => backupRestores
      .filter((item) => !runId || item.runId === runId)
      .map((item) => ({ ...item })),
    AgentState: async () => {
      if (window.__agentSlow) await new Promise((resolve) => setTimeout(resolve, 650));
      return mockAgentState();
    },
    AgentSaveProvider: async (providerId, apiKey, baseUrl) => {
      const provider = mockAgentProviders.find((p) => p.id === providerId);
      if (!provider) throw new Error("unknown provider");
      if (baseUrl) provider.baseUrl = baseUrl.replace(/\/+$/, "");
      if (apiKey) provider.keyStored = true;
      if (provider.custom && !provider.baseUrl) throw new Error("enter the base URL for the custom provider");
      return mockAgentProvidersPublic();
    },
    AgentDeleteProviderKey: async (providerId) => {
      const provider = mockAgentProviders.find((p) => p.id === providerId);
      if (provider) provider.keyStored = false;
      return mockAgentProvidersPublic();
    },
    AgentListModels: async (providerId) => {
      const provider = mockAgentProviders.find((p) => p.id === providerId);
      if (!provider) throw new Error("unknown provider");
      if (provider.id === "custom" && provider.baseUrl && provider.models.length === 0) {
        provider.models = [{ id: "command-code-v1", label: "Command Code v1", supportsImages: true }];
      }
      return {
        provider: providerId,
        models: provider.models.map((m) => ({ ...m })),
        warning: provider.configured ? "" : "Connect this provider to load live models; showing built-in models.",
      };
    },
    AgentSaveSettings: async (serverId, input) => {
      Object.assign(mockAgentSettings, {
        serverId, provider: input.provider, model: input.model || "", effort: input.effort || "medium",
        tokenCap: Number(input.tokenCap) || 0, costCapUsd: Number(input.costCapUsd) || 0,
        permissions: Object.fromEntries(Object.entries(input.permissions || {}).map(([k, v]) => [k, { ...v }])),
        databaseAllowlist: [...(input.databaseAllowlist || [])],
        sensitiveBlocklist: [...(input.sensitiveBlocklist || [])], updatedAt: new Date().toISOString(),
      });
      return { ...mockAgentSettings, permissions: { ...mockAgentSettings.permissions } };
    },
    AgentGetConversation: async (serverId, conversationId) => mockAgentDetail(conversationId),
    AgentConversations: async (serverId, page = 1, pageSize = 10) => {
      const all = mockAgentConversationSummaries();
      const offset = (Math.max(1, page) - 1) * pageSize;
      const slice = all.slice(offset, offset + pageSize);
      return {
        conversations: slice,
        total: all.length,
        page: Math.max(1, page),
        pageSize,
        hasMore: offset + slice.length < all.length,
      };
    },
    AgentSaveRule: async (serverId, input) => {
      const body = String(input.body || "").trim();
      if (!body) throw new Error("write the rule first");
      const kind = input.kind === "avoid" ? "avoid" : "want";
      const now = new Date().toISOString();
      if (input.id) {
        const existing = mockAgentRules.find((rule) => rule.id === input.id);
        if (!existing) throw new Error("rule not found");
        existing.kind = kind;
        existing.body = body;
        existing.updatedAt = now;
      } else {
        mockAgentRuleSeq += 1;
        mockAgentRules.push({
          id: `rule-${mockAgentRuleSeq}`,
          serverId,
          kind,
          body,
          position: mockAgentRules.length,
          createdAt: now,
          updatedAt: now,
        });
      }
      return mockAgentRules.map((rule) => ({ ...rule }));
    },
    AgentDeleteRule: async (serverId, ruleId) => {
      const before = mockAgentRules.length;
      mockAgentRules = mockAgentRules.filter((rule) => rule.id !== ruleId);
      if (mockAgentRules.length === before) throw new Error("rule not found");
      return mockAgentRules.map((rule) => ({ ...rule }));
    },
    AgentSendMessage: async (serverId, conversationId, text, attachmentList = [], runId = "") => {
      if (!String(text || "").trim() && (!attachmentList || attachmentList.length === 0)) throw new Error("type a message or attach a file");
      const emitStream = (ev) => {
        const payload = { runId, serverId, conversationId: "conv-1", ...ev };
        (window.__events?.["agent:stream"] || []).forEach((handler) => handler(payload));
      };
      if (window.__agentFailOnce) {
        window.__agentFailOnce = false;
        throw new Error("Provider request failed (HTTP 429): rate limit reached. Please retry.");
      }
      if (window.__agentHoldSend) {
        await new Promise((resolve) => {
          window.__agentHoldResolve = resolve;
        });
        if (window.__agentCancelled) {
          window.__agentCancelled = false;
          return mockAgentDetail("conv-1");
        }
      }
      if (window.__simulateAgentEvents) {
        emitStream({ type: "status", stage: "thinking", message: "Thinking…" });
        await new Promise((resolve) => setTimeout(resolve, 180));
        if (/check files|tool task|files/i.test(String(text || ""))) {
          emitStream({ type: "tool", tool: "files_list", toolStatus: "running", stage: "tool", message: "Running files_list…" });
          await new Promise((resolve) => setTimeout(resolve, 260));
          emitStream({ type: "tool", tool: "files_list", toolStatus: "done", stage: "tool", message: "files_list done" });
          await new Promise((resolve) => setTimeout(resolve, 140));
        }
        emitStream({ type: "status", stage: "writing", message: "Writing answer…" });
        emitStream({ type: "delta", text: "Hello " });
        await new Promise((resolve) => setTimeout(resolve, 140));
        emitStream({ type: "delta", text: "from Decora Chat." });
        await new Promise((resolve) => setTimeout(resolve, 160));
      }
      window.__lastAgentSend = { serverId, conversationId, text, attachments: attachmentList || [] };
      const now = new Date().toISOString();
      const names = (attachmentList || []).map((att) => att.name);
      const userContent = String(text || "").trim() + (names.length ? `\n\nAttached: ${names.join(", ")}` : "");
      mockAgentMessages.push({ id: "msg-" + (mockAgentMessages.length + 1), conversationId: "conv-1", role: "user", content: userContent, tokensIn: 0, tokensOut: 0, costUsd: 0, model: "", createdAt: now });
      const simulatedReply = window.__simulateAgentEvents
        ? (/check files|tool task|files/i.test(String(text || ""))
          ? "### Files checked\n\nThe files tool completed successfully.\n\n| Item | Status |\n| --- | --- |\n| `files_list` | **done** |\n| Scope | /var/www/app |\n\n```text\napp/\n  .env (hidden)\n  notes.txt\n```"
          : "Hello from Decora Chat. How can I help with this server?")
        : "I reviewed the request and the attached data.\n\n| Check | Result |\n| --- | --- |\n| Queue worker | **active** |\n| Redis | connected |\n\n```bash\nsystemctl is-active queue-worker\n# active\n```\n\nNo further action is needed unless the worker stops again.";
      mockAgentMessages.push({ id: "msg-" + (mockAgentMessages.length + 1), conversationId: "conv-1", role: "assistant", content: simulatedReply, tokensIn: 320, tokensOut: 48, costUsd: 0.0016, model: mockAgentSettings.model, createdAt: now });
      mockAgentConversations[0].updatedAt = now;
      if (window.__simulateAgentEvents) {
        emitStream({ type: "done", stage: "done", message: "Done" });
      }
      mockAgentPushAudit({ kind: "chat", summary: "Decora Chat reply", decision: "completed", result: "Checked queue worker logs." });
      return mockAgentDetail("conv-1");
    },
    AgentStop: async (serverId, runId) => {
      window.__agentHoldSend = false;
      window.__agentCancelled = true;
      const resolveHold = window.__agentHoldResolve;
      window.__agentHoldResolve = null;
      if (resolveHold) resolveHold();
      await new Promise((resolve) => setTimeout(resolve, 35));
      const stopped = "### Stopped\n\nThe owner stopped this response before it completed.\n\nNo server actions were executed.\n\n_Run stopped by owner._";
      if (!window.__agentStoppedRun || window.__agentStoppedRun !== runId) {
        window.__agentStoppedRun = runId;
        mockAgentMessages.push({ id: "msg-" + (mockAgentMessages.length + 1), conversationId: "conv-1", role: "assistant", content: stopped, tokensIn: 0, tokensOut: 0, costUsd: 0, model: "", createdAt: new Date().toISOString() });
        mockAgentPushAudit({ kind: "chat", summary: "Decora Chat reply stopped", decision: "stopped", result: "Owner stopped the in-flight run." });
      }
      return { stopped: true, runId, conversationId: "conv-1", detail: mockAgentDetail("conv-1") };
    },
    AgentRenameConversation: async (serverId, conversationId, title) => {
      const conv = mockAgentConversations.find((item) => item.id === conversationId);
      if (conv) conv.title = String(title || "").trim() || conv.title;
      return null;
    },
    AgentDeleteConversation: async (serverId, conversationId) => {
      mockAgentConversations = mockAgentConversations.filter((item) => item.id !== conversationId);
      return null;
    },
    AgentSearchConversations: async (serverId, query, page = 1, pageSize = 10) => {
      const all = mockAgentConversationSummaries().filter((item) => item.title.toLowerCase().includes(String(query || "").toLowerCase()));
      const offset = (Math.max(1, page) - 1) * pageSize;
      const slice = all.slice(offset, offset + pageSize);
      return { conversations: slice, total: all.length, page: Math.max(1, page), pageSize, hasMore: offset + slice.length < all.length };
    },
    AgentEditAndResend: async (serverId, conversationId, messageId, text, attachmentList = [], runId = "") => {
      const idx = mockAgentMessages.findIndex((msg) => msg.id === messageId);
      if (idx >= 0) mockAgentMessages.splice(idx);
      const now = new Date().toISOString();
      mockAgentMessages.push({ id: "msg-" + (mockAgentMessages.length + 1), conversationId: "conv-1", role: "user", content: String(text || ""), tokensIn: 0, tokensOut: 0, costUsd: 0, model: "", createdAt: now });
      mockAgentMessages.push({ id: "msg-" + (mockAgentMessages.length + 1), conversationId: "conv-1", role: "assistant", content: "### Edited answer\n\nResent with the corrected prompt and rendered a fresh reply.\n\n| Check | Result |\n| --- | --- |\n| Prompt | **updated** |", tokensIn: 150, tokensOut: 40, costUsd: 0.001, model: mockAgentSettings.model, createdAt: now });
      window.__lastAgentSend = { serverId, conversationId, text, attachments: attachmentList || [], editedMessageId: messageId, runId };
      return mockAgentDetail("conv-1");
    },
    AgentResolveAction: async (serverId, actionId, approve, confirmText) => {
      const action = mockAgentActions.find((a) => a.id === actionId);
      if (!action) throw new Error("action not found");
      if (action.status !== "pending") throw new Error("this action is no longer pending");
      if (!approve) {
        action.status = "denied";
        mockAgentPushAudit({ actionId, kind: "approval", module: action.module, tool: action.tool, summary: action.title, reason: action.reason, decision: "denied", risk: action.risk });
        return mockAgentDetail();
      }
      if (action.destructive && String(confirmText || "").trim().toUpperCase() !== "DELETE") {
        throw new Error("type DELETE to confirm this destructive action");
      }
      action.status = "succeeded";
      action.result = JSON.stringify({ message: action.tool === "files_write" ? "File written" : "File deleted", path: JSON.parse(action.arguments).path, output: "Applied change to the server\nqueue-worker config refreshed", exitCode: 0 });
      action.healthStatus = "healthy · load 0.42 · memory 1.2 GB · CPU 12.5%";
      action.completedAt = new Date().toISOString();
      const resultContent = mockAgentActionResultMarkdown(action, "completed");
      mockAgentMessages.push({ id: "msg-" + (mockAgentMessages.length + 1), conversationId: "conv-1", role: "assistant", content: resultContent, tokensIn: 0, tokensOut: 0, costUsd: 0, model: mockAgentSettings.model, createdAt: action.completedAt });
      window.__lastActionResultMessage = resultContent;
      mockAgentConversations[0].updatedAt = action.completedAt;
      mockAgentPushAudit({ actionId, kind: "approval", module: action.module, tool: action.tool, summary: action.title, reason: action.reason, decision: "accepted", risk: action.risk });
      mockAgentPushAudit({ actionId, kind: "action", module: action.module, tool: action.tool, summary: action.title, reason: action.reason, decision: "succeeded", risk: action.risk, result: action.result, health: action.healthStatus });
      return mockAgentDetail("conv-1");
    },
    AgentRollbackAction: async (serverId, actionId) => {
      const action = mockAgentActions.find((a) => a.id === actionId);
      if (!action) throw new Error("action not found");
      if (!action.rollbackSupported) throw new Error("automatic rollback is not available for this action");
      action.status = "rolled_back";
      action.rolledBackAt = new Date().toISOString();
      const rollbackContent = mockAgentActionResultMarkdown(action, "rolled_back");
      mockAgentMessages.push({ id: "msg-" + (mockAgentMessages.length + 1), conversationId: "conv-1", role: "assistant", content: rollbackContent, tokensIn: 0, tokensOut: 0, costUsd: 0, model: mockAgentSettings.model, createdAt: action.rolledBackAt });
      window.__lastRollbackMessage = rollbackContent;
      mockAgentPushAudit({ actionId, kind: "rollback", module: action.module, tool: action.tool, summary: "Rolled back: " + action.title, reason: "Owner requested rollback", decision: "rolled_back", risk: action.risk });
      return mockAgentDetail("conv-1");
    },
    AgentAudit: async (serverId, limit = 20, offset = 0) => {
      const slice = mockAgentAudit.slice(offset, offset + limit);
      return {
        events: slice.map((e) => ({ ...e })),
        total: mockAgentAudit.length,
        limit,
        offset,
        hasMore: offset + slice.length < mockAgentAudit.length,
      };
    },
    AgentExportAudit: async () => "time,kind,module,tool,summary,reason,decision,risk,actor\n" + mockAgentAudit.map((e) => `${e.createdAt},${e.kind},${e.module || ""},${e.tool || ""},"${e.summary}","${e.reason || ""}",${e.decision || ""},${e.risk || ""},owner`).join("\n"),
    PickBackupFolder: async () => "/Users/me/Decora/backups",
  };

  window.go = { main: { App: httpGo } };
  window.__events = {};
  window.runtime = window.runtime || {};
  window.runtime.WindowSetTitle = () => {};
  window.runtime.EventsOnMultiple = (event, callback) => {
    const handlers = window.__events[event] || (window.__events[event] = []);
    handlers.push(callback);
    return () => {
      window.__events[event] = handlers.filter((handler) => handler !== callback);
    };
  };
  window.runtime.EventsOn = (event, callback) =>
    window.runtime.EventsOnMultiple(event, callback, -1);
  window.runtime.EventsOff = (event) => {
    delete window.__events[event];
  };
  window.runtime.ClipboardGetText = async () => clipboardText;
  window.runtime.ClipboardSetText = async (text) => {
    clipboardText = String(text);
    return true;
  };
  window.runtime.BrowserOpenURL = () => {};
  window.__emitDeployJob = (job) => {
    const handlers = window.__events["deploy:progress"] || [];
    for (const handler of handlers) handler({ ...job });
  };
  window.__terminalSessions = terminalSessions;
  window.__serverFileContents = serverFileContents;
  window.__serverFilesData = serverFilesData;
  try {
    localStorage.setItem("decora.theme", theme);
  } catch {}
}

// ---------------------------------------------------------------------------
// Capture
// ---------------------------------------------------------------------------
const browser = await chromium.launch();
const shots = [];

async function shot(page, name) {
  if (ONLY && !name.includes(ONLY)) return;
  if (ONLY_SHOTS.length && !ONLY_SHOTS.some((want) => name.includes(want))) return;
  await page.waitForTimeout(250);
  const file = join(OUT, `${name}.png`);
  await page.screenshot({ path: file, fullPage: false });
  shots.push(file);
  console.log("captured", file);
}

async function capturePythonShots(page, theme) {
  const clear = async () => {
    try {
      await page.evaluate(() => document.querySelectorAll(".toast-close").forEach((button) => button.click()));
    } catch {}
    await page.waitForTimeout(120);
  };
  await page
    .locator(".service-row")
    .filter({ hasText: "root@203.0.113.10" })
    .getByRole("button", { name: "Connect" })
    .click();
  await page.waitForTimeout(250);
  await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
  const sidebar = page.locator(".service-sidebar");
  await sidebar.getByRole("button", { name: "Web server", exact: true }).click();
  await page.waitForSelector(".wsp-prereq-chip", { timeout: 5000 });
  await page.waitForSelector(".wsp-server-card", { timeout: 5000 });
  await clear();

  const uvicornCard = page.locator(".wsp-server-card").filter({ hasText: "Uvicorn" });
  await uvicornCard.waitFor({ timeout: 4000 });
  if (!(await uvicornCard.locator(".wsp-chip").filter({ hasText: "Configured" }).count())) {
    throw new Error("Uvicorn card did not show the configured state");
  }
  if (!(await uvicornCard.getByRole("button", { name: "Configure", exact: true }).count())) {
    throw new Error("Uvicorn card is missing the Configure button");
  }
  const gunicornAvailable = page.locator(".wsp-available-card").filter({ hasText: "Gunicorn" });
  await gunicornAvailable.waitFor({ timeout: 4000 });
  if (await gunicornAvailable.getByRole("button", { name: "Install", exact: true }).isDisabled()) {
    throw new Error("Gunicorn install should be enabled when Python prerequisites are ready");
  }
  await shot(page, `web-python-servers-${theme}`);
  await uvicornCard.scrollIntoViewIfNeeded();
  await page.waitForTimeout(200);
  await shot(page, `web-python-uvicorn-${theme}`);

  await uvicornCard.getByRole("button", { name: "Configure", exact: true }).click();
  await page.waitForSelector('[role="dialog"][aria-label="Configure Uvicorn"]');
  const dialog = page.locator('[role="dialog"][aria-label="Configure Uvicorn"]');
  const initialApp = await dialog.locator("input").nth(0).inputValue();
  if (initialApp !== "main:app") throw new Error(`Configure dialog app field = ${initialApp}`);
  await page.waitForTimeout(200);
  await shot(page, `web-python-configure-${theme}`);
  await dialog.locator('input[type="number"]').nth(0).fill("8100");
  await dialog.locator('input[type="number"]').nth(1).fill("3");
  await dialog.getByRole("button", { name: /Save & start/ }).click();
  await page.waitForFunction(
    () => window.__lastWebConfigure && window.__lastWebConfigure.port === 8100 && window.__lastWebConfigure.workers === 3,
    null,
    { timeout: 4000 },
  );
  await page.waitForSelector('[role="dialog"]', { state: "detached" });
  await clear();

  await page.evaluate(() => {
    window.__webGunicornInstalled = true;
  });
  await page.locator(".wsp-refresh").click();
  await page.waitForTimeout(450);
  const gunicornCard = page.locator(".wsp-server-card").filter({ hasText: "Gunicorn" });
  await gunicornCard.waitFor({ timeout: 4000 });
  if (!(await gunicornCard.locator(".wsp-chip").filter({ hasText: "Not configured" }).count())) {
    throw new Error("Gunicorn card did not show the not-configured state");
  }
  await gunicornCard.scrollIntoViewIfNeeded();
  await page.waitForTimeout(200);
  await shot(page, `web-python-gunicorn-${theme}`);

  await page.evaluate(() => {
    window.__webGunicornInstalled = false;
    window.__webPythonMissing = true;
  });
  await page.locator(".wsp-refresh").click();
  await page.waitForTimeout(450);
  if ((await page.locator(".wsp-alert.danger").count()) !== 1) {
    throw new Error("Python prerequisite alert did not render");
  }
  const blockedGunicorn = page.locator(".wsp-available-card").filter({ hasText: "Gunicorn" });
  if (!(await blockedGunicorn.getByRole("button", { name: "Install", exact: true }).isDisabled())) {
    throw new Error("Gunicorn install should be disabled when Python 3 or pip is missing");
  }
  await page.locator(".content-scroll").evaluate((el) => {
    el.scrollTop = 0;
  });
  await page.locator(".wsp-hero").scrollIntoViewIfNeeded();
  await page.waitForTimeout(200);
  await shot(page, `web-python-prereq-missing-${theme}`);
  await page.evaluate(() => {
    window.__webPythonMissing = false;
  });

  await sidebar.getByRole("button", { name: "Deploy", exact: true }).click();
  await page.waitForSelector(".dep-page .dep-project-grid", { timeout: 5000 });
  const pythonProjectCard = page.locator(".dep-project-card").filter({ hasText: "scraper-api" });
  await pythonProjectCard.waitFor({ timeout: 4000 });
  await page.waitForTimeout(250);
  await shot(page, `python-deploy-home-${theme}`);
  await pythonProjectCard.click();
  await page.waitForSelector(".dep-python-card", { timeout: 5000 });
  await page.waitForFunction(
    () => document.querySelector(".dep-python-card")?.textContent?.includes("Uvicorn is running"),
    null,
    { timeout: 4000 },
  );
  await page.waitForTimeout(250);
  await shot(page, `python-deploy-project-${theme}`);

  await page.locator(".dep-python-card").getByRole("button", { name: "View logs", exact: true }).click();
  await page.waitForSelector(".dep-docker-logs", { timeout: 4000 });
  await page.waitForTimeout(220);
  await shot(page, `python-deploy-logs-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForTimeout(180);

  await page.locator(".dep-python-card").getByRole("button", { name: "Stop", exact: true }).click();
  await page.waitForFunction(
    () => document.querySelector(".dep-python-card")?.textContent?.includes("Stopped"),
    null,
    { timeout: 4000 },
  );
  if ((await page.evaluate(() => window.__lastPythonAction)) !== "stop") {
    throw new Error("Python stop action did not reach the backend");
  }
  await clear();
  await page.locator(".dep-icon-btn").first().click();
  await page.waitForSelector(".dep-home", { timeout: 4000 });

  await page.locator(".dep-header .dep-primary-btn").click();
  await page.waitForSelector(".dep-source-grid");
  if (!(await page.getByRole("button", { name: /GitHub repository/ }).getAttribute("class"))?.includes("selected")) {
    await page.getByRole("button", { name: /GitHub repository/ }).click();
  }
  await page.getByLabel("GitHub repository").fill("demo-org/scraper-api");
  await page.getByRole("button", { name: "Read repository" }).click();
  await page.waitForSelector(".dep-detected-tag");
  await page.locator(".dep-footer-right").getByRole("button", { name: "Next" }).click();
  await page.waitForSelector(".dep-stack-grid");
  await page.waitForSelector(".dep-python-detect", { timeout: 4000 });
  const detectText = await page.locator(".dep-python-detect").innerText();
  if (!detectText.includes("FastAPI · Uvicorn") || !detectText.includes("main:app")) {
    throw new Error(`Python detection note incomplete: ${detectText}`);
  }
  const quickPanel = page.locator(".dep-python-quick");
  await quickPanel.waitFor({ timeout: 4000 });
  if ((await quickPanel.getByLabel("Python folder path").inputValue()) !== "/var/www") {
    throw new Error("Python folder path default missing");
  }
  if ((await quickPanel.getByLabel("Python folder name").inputValue()) !== "scraper-api") {
    throw new Error("Python folder name was not auto-filled");
  }
  await page.waitForTimeout(220);
  await shot(page, `python-deploy-stack-${theme}`);

  await page.evaluate(() => {
    window.__deployPythonMissing = true;
  });
  await quickPanel.getByRole("button", { name: "Review & deploy", exact: true }).click();
  await page.waitForSelector(".dep-review-list");
  await page.waitForSelector(".dep-preflight-panel", { timeout: 5000 });
  const preflightText = await page.locator(".dep-preflight-panel").innerText();
  if (!preflightText.includes("Python 3 is not installed") || !preflightText.includes("Apply fix")) {
    throw new Error(`Python preflight panel is incomplete: ${preflightText}`);
  }
  await page.waitForTimeout(220);
  await shot(page, `python-deploy-review-prereq-${theme}`);
  await page.locator(".dep-preflight-panel").getByRole("button", { name: /Apply fix & continue/ }).click();
  await page.waitForSelector(".dep-deploying-screen", { timeout: 6000 });
  const stepsText = await page.locator(".dep-step-list-card").innerText();
  if (!stepsText.includes("Starting the Python app")) {
    throw new Error(`Python deploy steps missing serve step: ${stepsText}`);
  }
  await page.waitForTimeout(250);
  await shot(page, `python-deploy-deploying-${theme}`);
  await clear();
}

async function captureDeploy(page, theme) {
  const clearDeployToasts = async () => {
    try {
      await page.evaluate(() => {
        document.querySelectorAll(".toast-close").forEach((button) => button.click());
      });
    } catch {}
    await page.waitForTimeout(120);
  };
  const openServerDeploy = async () => {
    await page
      .locator(".service-row")
      .filter({ hasText: "root@203.0.113.10" })
      .getByRole("button", { name: "Connect" })
      .click();
    await page.waitForTimeout(250);
    await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
    await page.locator(".service-sidebar").getByRole("button", { name: "Deploy", exact: true }).click();
    await page.waitForSelector(".dep-page", { timeout: 4000 });
    await page.waitForTimeout(300);
    await clearDeployToasts();
  };
  const nextStage = async () => {
    await page.locator(".dep-footer-right").getByRole("button", { name: "Next" }).click();
    await page.waitForTimeout(320);
  };

  await openServerDeploy();
  await page.waitForSelector(".dep-project-grid");
  await shot(page, `deploy-home-${theme}`);

  // Project page, history and settings.
  await page.locator(".dep-project-card").filter({ hasText: "laravel-shop" }).click();
  await page.waitForSelector(".dep-project-page");
  await page.waitForTimeout(300);
  await shot(page, `deploy-project-${theme}`);
  await page.locator(".dep-header-actions").getByRole("button", { name: "History" }).click();
  await page.waitForSelector(".dep-history-list");
  await page.waitForTimeout(250);
  await shot(page, `deploy-history-${theme}`);
  const oldSuccess = page.locator(".dep-history-row").filter({ hasText: "20261214-180500-77cd" });
  await oldSuccess.click();
  await page.waitForTimeout(200);
  await page.locator(".dep-history-detail").getByRole("button", { name: /Rollback to this version/ }).click();
  await page.waitForSelector('[role="dialog"]');
  await shot(page, `deploy-rollback-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(200);

  await page.locator(".dep-icon-btn").click();
  await page.waitForSelector(".dep-project-page");
  await page.waitForTimeout(200);
  await page.locator(".dep-header-actions").getByRole("button", { name: "Settings" }).click();
  await page.waitForSelector(".dep-settings-grid");
  await page.waitForTimeout(350);
  await shot(page, `deploy-settings-${theme}`);
  await page.locator(".dep-icon-btn").click();
  await page.waitForTimeout(200);
  await page.locator(".dep-icon-btn").first().click().catch(() => undefined);
  await page.waitForSelector(".dep-home");

  await page.locator(".dep-project-card").filter({ hasText: "demo-app-docker" }).click();
  await page.waitForSelector(".dep-docker-card");
  await page.waitForTimeout(300);
  await shot(page, `deploy-docker-project-${theme}`);
  await page.locator(".dep-docker-card").getByRole("button", { name: "View logs" }).click();
  await page.waitForSelector(".dep-docker-logs");
  await page.waitForTimeout(200);
  await shot(page, `deploy-docker-logs-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForTimeout(150);
  await page.locator(".dep-icon-btn").first().click().catch(() => undefined);
  await page.waitForSelector(".dep-home");

  // New deployment: GitHub full stage walk.
  await page.locator(".dep-header .dep-primary-btn").click();
  await page.waitForSelector(".dep-source-grid");
  if ((await page.locator(".dep-progress-step").count()) !== 8) {
    throw new Error("Deploy walk did not render all 8 stages");
  }
  await page.getByRole("button", { name: /GitHub repository/ }).click();
  await page.getByLabel("GitHub repository").fill("demo-org/decora-shop");
  await page.getByRole("button", { name: "Read repository" }).click();
  await page.waitForSelector(".dep-detected-tag");
  await page.waitForTimeout(250);
  await shot(page, `deploy-stage1-github-${theme}`);

  await nextStage();
  await page.waitForSelector(".dep-stack-grid");
  await page.waitForTimeout(200);
  await shot(page, `deploy-stage2-stack-${theme}`);
  await page.locator(".dep-stack-tile").filter({ hasText: "Docker" }).click();
  await page.waitForSelector(".dep-docker-note");
  await page.waitForTimeout(200);
  await shot(page, `deploy-stage2-docker-${theme}`);
  await page.locator(".dep-stack-tile").filter({ hasText: "Laravel" }).click();
  await page.waitForTimeout(200);

  await nextStage();
  await page.waitForSelector(".dep-service-grid");
  await page.waitForTimeout(350);
  await page.getByRole("button", { name: "Configure Database" }).click();
  await page.waitForSelector(".dep-service-config");
  await page.waitForSelector(".dep-service-config .dep-status-pill.ready", { timeout: 4000 });
  await page.locator(".dep-service-config").getByRole("button", { name: "Test connection" }).click();
  await page.waitForTimeout(300);
  await clearDeployToasts();
  await shot(page, `deploy-stage3-services-${theme}`);
  const stage3Layout = await page.evaluate(() => {
    const grid = document.querySelector(".dep-service-grid");
    const stage = document.querySelector(".dep-stage-services");
    const detail = document.querySelector(".dep-service-detail");
    const card = document.querySelector(".dep-stage-card");
    const footer = document.querySelector(".dep-stage-footer");
    if (!grid || !stage || !detail || !card || !footer) return null;
    const gridRect = grid.getBoundingClientRect();
    const detailRect = detail.getBoundingClientRect();
    const cardRect = card.getBoundingClientRect();
    const footerRect = footer.getBoundingClientRect();
    const tiles = [...grid.querySelectorAll(".dep-service-tile")];
    const tileRects = tiles.map((tile) => tile.getBoundingClientRect());
    const rows = new Set(tileRects.map((rect) => Math.round(rect.top)));
    const columns = getComputedStyle(grid).gridTemplateColumns.split(" ").filter(Boolean).length;
    const tileOverflow = tiles.some((tile) => tile.scrollWidth > tile.clientWidth + 1);
    const chipCramped = tiles.some((tile) => {
      const chip = tile.querySelector(".dep-detected-chip");
      if (!chip) return false;
      const tr = tile.getBoundingClientRect();
      const cr = chip.getBoundingClientRect();
      return cr.left < tr.left - 1 || cr.right > tr.right + 1 || chip.scrollWidth > chip.clientWidth + 1;
    });
    return {
      columns,
      tileRows: rows.size,
      gridHeight: gridRect.height,
      detailBelowGrid: detailRect.top >= gridRect.bottom - 1,
      detailFullWidth: detailRect.width >= gridRect.width - 2,
      footerGap: footerRect.top - cardRect.bottom,
      tileOverflow,
      chipCramped,
    };
  });
  if (!stage3Layout) throw new Error("Deploy Stage 3 layout elements missing");
  if (stage3Layout.tileRows < 2) {
    throw new Error(`Stage 3 service tiles are squeezed into one row: ${JSON.stringify(stage3Layout)}`);
  }
  if (stage3Layout.columns > 3) {
    throw new Error(`Stage 3 service grid has too many columns: ${JSON.stringify(stage3Layout)}`);
  }
  if (!stage3Layout.detailBelowGrid || !stage3Layout.detailFullWidth) {
    throw new Error(`Stage 3 service config is not a full-width panel below the tiles: ${JSON.stringify(stage3Layout)}`);
  }
  if (stage3Layout.tileOverflow || stage3Layout.chipCramped) {
    throw new Error(`Stage 3 tile content is cramped: ${JSON.stringify(stage3Layout)}`);
  }
  if (stage3Layout.gridHeight > stage3Layout.tileRows * 64 + 20) {
    throw new Error(`Stage 3 service grid row stretched by config: ${JSON.stringify(stage3Layout)}`);
  }
  if (stage3Layout.footerGap > 28) {
    throw new Error(`Stage 3 Next footer is too far from content: ${JSON.stringify(stage3Layout)}`);
  }
  await page.locator(".dep-service-config").getByRole("button", { name: "Create new" }).click();
  await page.waitForTimeout(250);
  await shot(page, `deploy-stage3-create-confirm-${theme}`);
  await page.locator(".dep-service-config").getByRole("button", { name: "Use existing" }).click();
  await page.waitForTimeout(350);

  await nextStage();
  await page.waitForSelector(".dep-mode-grid");
  await page.waitForTimeout(200);
  await shot(page, `deploy-stage4-folder-${theme}`);
  await page.locator(".dep-mode-tile").filter({ hasText: "Simple" }).click();
  await page.waitForTimeout(150);
  await shot(page, `deploy-stage4-simple-${theme}`);
  await page.locator(".dep-mode-tile").filter({ hasText: "Managed" }).click();
  await page.waitForTimeout(150);

  await nextStage();
  await page.waitForSelector(".dep-code-editor");
  await page.waitForTimeout(250);
  const useSuggested = page.getByRole("button", { name: /Use suggested/ });
  if ((await useSuggested.count()) >= 2) {
    await useSuggested.nth(0).click();
    await useSuggested.nth(1).click();
    await page.waitForTimeout(200);
  }
  await shot(page, `deploy-stage5-scripts-${theme}`);

  await nextStage();
  await page.getByLabel("Health check URL").fill("https://shop.example.com/health");
  await page.waitForTimeout(200);
  await shot(page, `deploy-stage6-checks-${theme}`);

  await nextStage();
  await page.waitForSelector(".dep-template-grid");
  await page.locator(".dep-template-tile").filter({ hasText: "Deploy on push" }).click();
  await page.getByRole("button", { name: "View template" }).click();
  await page.waitForSelector(".dep-template-peek");
  await page.waitForTimeout(250);
  await shot(page, `deploy-stage7-templates-${theme}`);

  await nextStage();
  await page.waitForSelector(".dep-review-list");
  await page.waitForTimeout(250);
  await shot(page, `deploy-final-review-${theme}`);

  await page.locator(".dep-footer-right").getByRole("button", { name: "Deployment" }).click();
  await page.waitForSelector(".dep-deploying-screen");
  await page.waitForTimeout(250);
  const baseJob = await page.evaluate(() => JSON.parse(JSON.stringify(window.__lastDeployJob)));
  const nowIso = new Date().toISOString();
  const runningSteps = baseJob.steps.map((step, index) => ({
    ...step,
    status: index === 0 ? "done" : index === 1 ? "running" : "waiting",
    startedAt: index <= 1 ? nowIso : "",
    durationMs: index === 0 ? 4200 : 0,
    log: index === 0 ? "Cloning demo-org/decora-shop (main)…\nPrepared /var/www/laravel-shop/releases/new\n" : "",
  }));
  const runningJob = {
    ...baseJob,
    projectName: "laravel-shop",
    sourceDetail: "demo-org/decora-shop@main · 8f2a1c4",
    status: "running",
    message: "Preparing the new version…",
    steps: runningSteps,
    log: "Cloning demo-org/decora-shop (main)…\nReceiving objects: 100% (128/128), done.\nPrepared /var/www/laravel-shop/releases/20261217-021000-aa\n==> Building\nInstalling dependencies…\n",
    startedAt: nowIso,
    durationMs: 0,
  };
  await page.evaluate((job) => window.__emitDeployJob(job), runningJob);
  await page.waitForTimeout(300);
  await shot(page, `deploy-running-${theme}`);
  await page.getByRole("button", { name: "Show log" }).click();
  await page.waitForSelector(".dep-log-view");
  await page.waitForTimeout(200);
  await shot(page, `deploy-running-log-${theme}`);

  const buildIndex = Math.max(0, baseJob.steps.findIndex((step) => step.id === "build"));
  const failedSteps = baseJob.steps.map((step, index) => ({
    ...step,
    status: index < buildIndex ? "done" : index === buildIndex ? "failed" : "skipped",
    startedAt: index <= buildIndex ? nowIso : "",
    durationMs: index === buildIndex ? 8400 : index < buildIndex ? 1500 : 0,
    message: index === buildIndex ? "The build failed. The log shows the exact error." : index > buildIndex ? "Not run because an earlier step failed." : "",
    log: index === buildIndex ? "npm ERR! Missing script: build\n" : "",
  }));
  const failedJob = {
    ...runningJob,
    status: "failed",
    message: "The build failed. The log shows the exact error.",
    steps: failedSteps,
    log: `${runningJob.log}npm ERR! Missing script: build\nERROR: The build failed. The log shows the exact error.`,
    durationMs: 14300,
  };
  await page.evaluate((job) => window.__emitDeployJob(job), failedJob);
  await page.waitForSelector(".dep-failure-card");
  await page.waitForTimeout(250);
  await shot(page, `deploy-failure-${theme}`);
  const hideLog = page.getByRole("button", { name: "Hide log" });
  if (await hideLog.count()) {
    await hideLog.click();
    await page.waitForTimeout(150);
  }

  const successSteps = baseJob.steps.map((step, index) => ({
    ...step,
    status: "done",
    startedAt: nowIso,
    durationMs: [4200, 1800, 1200, 18400, 3900, 8200, 900][index] ?? 1000,
    message: "",
    log: "",
  }));
  const successJob = {
    ...runningJob,
    status: "success",
    message: "Deployed release 20261217-021000-aa to /var/www/laravel-shop/current",
    release: "20261217-021000-aa",
    siteUrl: "https://shop.example.com",
    steps: successSteps,
    log: `${runningJob.log}Build complete.\nConfiguration cached successfully.\nHealth check ok.\nRelease 20261217-021000-aa is live at /var/www/laravel-shop/current`,
    durationMs: 38600,
  };
  await page.evaluate((job) => window.__emitDeployJob(job), successJob);
  await page.waitForSelector(".dep-success-card");
  await page.waitForTimeout(300);
  await shot(page, `deploy-success-${theme}`);
  await page.locator(".dep-success-actions").getByRole("button", { name: "Done" }).click();
  await page.waitForSelector(".dep-home");
  await page.waitForTimeout(250);
  await shot(page, `deploy-home-after-${theme}`);

  // Zip Stage 1 variant.
  await page.locator(".dep-header .dep-primary-btn").click();
  await page.waitForSelector(".dep-source-grid");
  await page.getByRole("button", { name: /Local zip/ }).click();
  await page.waitForSelector(".dep-drop-zone");
  await page.locator(".dep-drop-zone").click();
  await page.waitForSelector(".dep-zip-card");
  await clearDeployToasts();
  await page.waitForTimeout(250);
  await shot(page, `deploy-stage1-zip-${theme}`);
  await page.locator(".dep-flow-head-left .dep-icon-btn").click();
  await page.waitForSelector(".dep-home");

  // Fast lane: New deployment -> GitHub -> Next -> Skip to Deployment -> Review.
  await page.locator(".dep-header .dep-primary-btn").click();
  await page.waitForSelector(".dep-source-grid");
  if (!(await page.getByRole("button", { name: /GitHub repository/ }).getAttribute("class"))?.includes("selected")) {
    await page.getByRole("button", { name: /GitHub repository/ }).click();
  }
  await page.getByLabel("GitHub repository").fill("demo-org/decora-shop");
  await page.getByRole("button", { name: "Read repository" }).click();
  await page.waitForSelector(".dep-detected-tag");
  await nextStage();
  await page.waitForSelector(".dep-stack-grid");
  await page.getByRole("button", { name: /Skip to Deployment/ }).click();
  await page.waitForSelector(".dep-review-list");
  if ((await page.getByRole("button", { name: "Deployment", exact: true }).count()) !== 1) {
    throw new Error("fast lane did not reach the Deployment button");
  }
  await page.waitForTimeout(200);
  await shot(page, `deploy-fast-lane-${theme}`);
  await page.locator(".dep-flow-head-left .dep-icon-btn").click();
  await page.waitForSelector(".dep-home");

  // Empty state.
  await page.evaluate(() => {
    try {
      localStorage.setItem("__deployEmpty", "1");
    } catch {}
  });
  await page.reload({ waitUntil: "networkidle" });
  await page.waitForSelector(".topbar", { timeout: 5000 });
  await page.waitForTimeout(250);
  await openServerDeploy();
  await page.waitForSelector(".dep-empty-home");
  await page.waitForTimeout(200);
  await shot(page, `deploy-empty-${theme}`);
  await page.evaluate(() => {
    try {
      localStorage.removeItem("__deployEmpty");
    } catch {}
  });
}

async function captureDesign(page, theme) {
  const clearToasts = async () => {
    try {
      await page.evaluate(() => {
        document.querySelectorAll(".toast-close").forEach((button) => button.click());
      });
    } catch {}
    await page.waitForTimeout(120);
  };
  const home = async () => {
    await page.locator(".topbar-grid").click();
    await page.waitForSelector(".service-hub-card", { timeout: 5000 });
    await page.waitForTimeout(300);
  };
  const capture = async (name) => {
    await clearToasts();
    await page.waitForTimeout(180);
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth + 1,
    );
    if (overflow) throw new Error(`Design page ${name} has horizontal overflow`);
    await shot(page, `design-${name}-${theme}`);
  };
  const serverNav = page.locator(".service-sidebar");
  const openServerPage = async (label, ready) => {
    await serverNav.getByRole("button", { name: label, exact: true }).click();
    if (ready) await page.waitForSelector(ready, { timeout: 5000 });
    await page.waitForTimeout(350);
  };

  await capture("home");

  await page
    .locator(".service-row")
    .filter({ hasText: "root@203.0.113.10" })
    .getByRole("button", { name: "Connect" })
    .click();
  await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
  await page.waitForSelector(".srv-dash", { timeout: 5000 });
  await capture("overview");

  await openServerPage("Decora Chat", ".agent-layout");
  await capture("decora-chat");
  if (await page.locator(".service-shell.is-sidebar-collapsed").count()) {
    await page.getByRole("button", { name: "Toggle sidebar", exact: true }).click();
    await page.waitForTimeout(220);
  }

  await openServerPage("Quick actions", ".qa-hero");
  await capture("quick-actions");

  await openServerPage("Terminal", ".terminal .xterm");
  await page.waitForTimeout(450);
  await capture("terminal");

  await openServerPage("SSH keys", ".key-server-panel");
  await page.locator(".svc-page").evaluate((el) => {
    el.scrollTop = 0;
  });
  await capture("ssh-keys");

  await openServerPage("Files", ".fm-table tbody tr");
  await capture("files");

  await openServerPage("Docker", ".docker-tabs");
  await capture("docker");

  await openServerPage("Web server", ".wsp-prereq-chip");
  await capture("web-server");

  await openServerPage("Deploy", ".dep-page .dep-project-grid");
  await capture("deploy");

  await openServerPage("Databases", ".svc-subbar");
  await page.waitForSelector(".ws-loading", { state: "detached" }).catch(() => undefined);
  await capture("databases");

  await openServerPage("Runtimes", ".svc-row");
  await capture("runtimes");

  await openServerPage("PM2", ".pm2-table tbody tr");
  await capture("pm2");

  await openServerPage("Cron jobs", ".svc-subbar");
  await page.waitForSelector(".svc-row", { timeout: 5000 });
  await capture("cron-jobs");

  await openServerPage("Processes", ".processes-table tbody tr");
  await capture("processes");

  await openServerPage("Users", ".users-table tbody tr");
  await capture("users");

  await openServerPage("Firewall", ".fw-table tbody tr");
  await capture("firewall");

  await openServerPage("Backups", ".server-backups-embedded .bkp-job-list");
  await capture("backups");

  await home();
  await page.locator(".service-hub-card").filter({ hasText: "Notes" }).click();
  await page.waitForSelector(".notes-shell", { timeout: 5000 });
  await page.waitForTimeout(350);
  await capture("notes");
}

async function captureFirewall(page, theme) {
  const clearToasts = async () => {
    try {
      await page.evaluate(() => {
        document.querySelectorAll(".toast-close").forEach((button) => button.click());
      });
    } catch {}
    await page.waitForTimeout(150);
  };
  const expectAction = async (label, expected) => {
    const action = await page.evaluate(() => window.__lastFirewallAction || null);
    for (const [key, value] of Object.entries(expected)) {
      if (!action || action[key] !== value) {
        throw new Error(`${label}: expected ${key}=${value}, got ${JSON.stringify(action)}`);
      }
    }
    return action;
  };
  const clickSidebar = async (name) => {
    await page.locator(".service-sidebar").getByRole("button", { name, exact: true }).click();
    await page.waitForTimeout(300);
  };
  const openFromHub = async () => {
    await page
      .locator(".service-row")
      .filter({ hasText: "root@203.0.113.10" })
      .getByRole("button", { name: "Connect" })
      .click();
    await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
    await clickSidebar("Firewall");
    await page.waitForSelector(".fw-page", { timeout: 5000 });
    await page.waitForTimeout(350);
  };
  const remount = async () => {
    await clickSidebar("Overview");
    await clickSidebar("Firewall");
    await page.waitForSelector(".fw-page", { timeout: 5000 });
    await page.waitForTimeout(300);
  };

  await openFromHub();
  await page.waitForSelector(".fw-table tbody tr");
  if ((await page.locator(".fw-table tbody tr").count()) !== 8) {
    throw new Error("Firewall UFW table did not render 8 rules");
  }
  const statusRow = page.locator(".fw-status");
  if (!(await statusRow.innerText()).includes("UFW is active")) {
    throw new Error("UFW active status missing");
  }
  if (!(await statusRow.innerText()).includes("Logging: on (low)")) {
    throw new Error("UFW logging status missing");
  }
  await shot(page, `firewall-ufw-${theme}`);

  // Quick-add confirmation + action.
  await page.locator(".fw-rules-actions").getByRole("button", { name: "SSH", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  const quickText = await page.locator('[role="dialog"]').innerText();
  for (const required of ["Allow SSH?", "incoming allow rule for TCP port 22", "from anywhere", "UFW"]) {
    if (!quickText.includes(required)) {
      throw new Error(`Quick add confirm missing "${required}": ${quickText}`);
    }
  }
  await shot(page, `firewall-quick-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Add rule", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Quick add SSH", { action: "add", rule: "allow", direction: "in", port: "22", protocol: "tcp" });
  await clearToasts();

  // Add rule form.
  await page.locator(".fw-rules-actions").getByRole("button", { name: "Add rule", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  const addRule = page.locator('[role="dialog"]');
  await addRule.getByLabel("Action").selectOption("limit");
  await addRule.getByLabel("Port").fill("8999");
  await addRule.getByLabel("From").fill("203.0.113.0/24");
  await addRule.getByLabel("Comment").fill("Admin staging");
  await page.waitForTimeout(180);
  await shot(page, `firewall-add-rule-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Add rule", exact: true }).click();
  await page.waitForTimeout(350);
  const addPayload = await expectAction("Add firewall rule", {
    action: "add",
    rule: "limit",
    direction: "in",
    port: "8999",
    protocol: "tcp",
    from: "203.0.113.0/24",
    comment: "Admin staging",
  });
  if (addPayload.port !== "8999" || addPayload.rule !== "limit") {
    throw new Error(`Firewall add payload mismatch: ${JSON.stringify(addPayload)}`);
  }
  await clearToasts();

  // Validation error in add form.
  await page.locator(".fw-rules-actions").getByRole("button", { name: "Add rule", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.locator('[role="dialog"]').getByLabel("Port").fill("not-a-port");
  await page.locator(".modal-footer").getByRole("button", { name: "Add rule", exact: true }).click();
  await page.waitForSelector('[role="dialog"] .form-error');
  if (!(await page.locator('[role="dialog"] .form-error').innerText()).includes("Use a single port")) {
    throw new Error("Firewall add-rule validation message missing");
  }
  await shot(page, `firewall-add-error-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  // Delete rule confirmation.
  await page.locator('button[title="Delete rule 4"]').click();
  await page.waitForSelector('[role="dialog"]');
  const deleteText = await page.locator('[role="dialog"]').innerText();
  for (const required of [
    "Delete this rule?",
    "Delete rule 4: ALLOW OUT 5432/tcp from Anywhere?",
    "removed from UFW immediately",
  ]) {
    if (!deleteText.includes(required)) {
      throw new Error(`Firewall delete confirm missing "${required}": ${deleteText}`);
    }
  }
  await shot(page, `firewall-delete-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  // Default policies + allow-incoming warning.
  await statusRow.getByRole("button", { name: "Default policies", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  const policyDialog = page.locator('[role="dialog"]');
  await policyDialog.getByLabel("Incoming").selectOption("allow");
  await page.waitForSelector('[role="dialog"] .confirm-warning');
  if (!(await page.locator('[role="dialog"] .confirm-warning').innerText()).includes("Allow incoming by default")) {
    throw new Error("Default policy allow-incoming warning missing");
  }
  await page.waitForTimeout(150);
  await shot(page, `firewall-defaults-warning-${theme}`);
  await policyDialog.getByLabel("Incoming").selectOption("deny");
  await page.locator(".modal-footer").getByRole("button", { name: "Save policies", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Save firewall defaults", { action: "defaults", incoming: "deny", outgoing: "allow", routed: "deny" });
  await clearToasts();

  // Disable confirmation.
  await statusRow.getByRole("button", { name: "Disable", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  const disableText = await page.locator('[role="dialog"]').innerText();
  if (!disableText.includes("Disable the firewall?") || !disableText.includes("Every port will be reachable")) {
    throw new Error(`Disable firewall confirm missing details: ${disableText}`);
  }
  await shot(page, `firewall-disable-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  // Inactive state + enable confirmation.
  await page.evaluate(() => {
    window.__firewallActive = false;
  });
  await remount();
  await page.getByText("UFW is inactive").waitFor({ state: "visible", timeout: 4000 });
  await shot(page, `firewall-inactive-${theme}`);
  await page.locator(".fw-status").getByRole("button", { name: "Enable", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  const enableText = await page.locator('[role="dialog"]').innerText();
  if (!enableText.includes("Enable the firewall?") || !enableText.includes("If SSH is not allowed, this connection can drop")) {
    throw new Error(`Enable firewall confirm missing details: ${enableText}`);
  }
  await shot(page, `firewall-enable-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  // iptables read-only backend.
  await page.evaluate(() => {
    window.__firewallActive = true;
  });
  await remount();
  await page.getByRole("group", { name: "Firewall engine" }).getByRole("button", { name: "iptables", exact: true }).click();
  await page.waitForTimeout(350);
  if (!(await page.locator(".fw-status").innerText()).includes("iptables is active")) {
    throw new Error("iptables backend status missing");
  }
  if (!(await page.locator(".fw-rules-actions").innerText()).includes("Read-only view")) {
    throw new Error("iptables backend should be read-only");
  }
  if ((await page.locator(".fw-row-actions button").count()) !== 0) {
    throw new Error("iptables read-only view should not show delete actions");
  }
  await shot(page, `firewall-iptables-${theme}`);
  await page.getByRole("group", { name: "Firewall engine" }).getByRole("button", { name: "ufw", exact: true }).click();
  await page.waitForTimeout(300);

  // Not-installed state.
  await page.evaluate(() => {
    window.__firewallInstalled = false;
  });
  await remount();
  await page.getByText("UFW is not installed").waitFor({ state: "visible", timeout: 4000 });
  if (!(await page.locator(".fw-rules-actions").innerText()).includes("Not available")) {
    throw new Error("Not-installed firewall should say Not available");
  }
  await shot(page, `firewall-not-installed-${theme}`);
  await page.evaluate(() => {
    window.__firewallInstalled = true;
  });

  // Empty rules state.
  await page.evaluate(() => {
    window.__firewallEmpty = true;
  });
  await remount();
  await page.getByText("No rules yet").waitFor({ state: "visible", timeout: 4000 });
  await shot(page, `firewall-empty-${theme}`);
  await page.evaluate(() => {
    window.__firewallEmpty = false;
  });

  // Initial error state + Try again recovery.
  await page.reload({ waitUntil: "networkidle" });
  await page.waitForSelector(".topbar", { timeout: 8000 });
  await page.evaluate(() => {
    window.__firewallFail = true;
  });
  await openFromHub();
  await page.getByRole("button", { name: "Try again", exact: true }).waitFor({ state: "visible", timeout: 5000 });
  const errorText = await page.locator(".fw-page").innerText();
  if (!errorText.includes("Could not read firewall rules") || !errorText.includes("Could not read firewall status")) {
    throw new Error(`Firewall error state missing title/message: ${errorText}`);
  }
  await shot(page, `firewall-error-${theme}`);
  await page.evaluate(() => {
    window.__firewallFail = false;
  });
  await page.getByRole("button", { name: "Try again", exact: true }).click();
  await page.waitForSelector(".fw-table tbody tr", { timeout: 4000 });
  await page.waitForTimeout(200);
}

async function captureUsers(page, theme) {
  const clearToasts = async () => {
    try {
      await page.evaluate(() => {
        document.querySelectorAll(".toast-close").forEach((button) => button.click());
      });
    } catch {}
    await page.waitForTimeout(150);
  };
  const expectAction = async (label, expected) => {
    const action = await page.evaluate(() => window.__lastUserAction || null);
    for (const [key, value] of Object.entries(expected)) {
      if (!action || action[key] !== value) {
        throw new Error(`${label}: expected ${key}=${value}, got ${JSON.stringify(action)}`);
      }
    }
  };
  const clickSidebar = async (name) => {
    await page.locator(".service-sidebar").getByRole("button", { name, exact: true }).click();
    await page.waitForTimeout(300);
  };
  const openFromHub = async () => {
    await page
      .locator(".service-row")
      .filter({ hasText: "root@203.0.113.10" })
      .getByRole("button", { name: "Connect" })
      .click();
    await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
    await clickSidebar("Users");
    await page.waitForSelector(".svc-page", { timeout: 5000 });
    await page.waitForTimeout(350);
  };
  const userRow = (name) =>
    page.locator(".users-table tbody tr").filter({ has: page.locator(".user-name", { hasText: new RegExp(`^${name}$`) }) });

  await openFromHub();
  await page.waitForSelector(".users-table tbody tr");
  if ((await page.locator(".users-table tbody tr").count()) !== 3) {
    throw new Error("Users table did not show the 3 non-system accounts");
  }
  if (!(await page.locator(".user-badge.locked").count())) {
    throw new Error("Locked user badge missing for the locked account");
  }
  if (!(await page.locator(".user-badge.admin").count())) {
    throw new Error("Admin user badge missing");
  }
  await shot(page, `users-list-${theme}`);

  const filter = page.locator(".user-filter input");
  await filter.fill("deploy");
  await page.waitForTimeout(180);
  if ((await page.locator(".users-table tbody tr").count()) !== 1) {
    throw new Error("Users filter did not narrow to deploy");
  }
  await shot(page, `users-filter-${theme}`);
  await filter.fill("zzz-nothing");
  await page.waitForTimeout(180);
  if (!(await page.locator(".users-table .table-empty").innerText()).includes("No matching users")) {
    throw new Error("Users no-match state missing");
  }
  await shot(page, `users-no-match-${theme}`);
  await filter.fill("");
  await page.getByLabel("Show system accounts").check();
  await page.waitForTimeout(180);
  if ((await page.locator(".users-table tbody tr").count()) !== 4) {
    throw new Error("Show system accounts did not reveal www-data");
  }
  await shot(page, `users-system-${theme}`);
  await page.getByLabel("Show system accounts").uncheck();
  await page.waitForTimeout(150);

  // sudo rules viewer.
  await page.getByRole("button", { name: "sudo rules", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForSelector('[role="dialog"] .ws-log');
  await page.waitForTimeout(180);
  const sudoText = await page.locator('[role="dialog"]').innerText();
  if (!sudoText.includes("Defaults") || !sudoText.includes("%sudo")) {
    throw new Error(`Sudo rules viewer missing content: ${sudoText}`);
  }
  await shot(page, `users-sudo-rules-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForTimeout(180);

  // Create user.
  await page.getByRole("button", { name: "Create user", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  const createDialog = page.locator('[role="dialog"]');
  await createDialog.getByLabel("User name").fill("qa");
  await createDialog.getByLabel("Full name (optional)").fill("QA Bot");
  await createDialog.getByRole("button", { name: "Generate", exact: true }).click();
  const generated = await createDialog.locator(".user-password-row input").inputValue();
  if (generated.length < 8) throw new Error("Generate did not fill a password");
  await createDialog.getByRole("button", { name: "www-data", exact: true }).click();
  await page.waitForTimeout(200);
  await shot(page, `users-create-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Create user", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Create user", { action: "create", name: "qa", fullName: "QA Bot", hasPassword: true, systemAccount: false });
  const createdAction = await page.evaluate(() => window.__lastUserAction || null);
  if (!createdAction || !createdAction.groups.includes("www-data")) {
    throw new Error(`Create user groups missing www-data: ${JSON.stringify(createdAction)}`);
  }
  await clearToasts();

  // Edit user.
  await userRow("deploy").locator('button[title="Edit user"]').click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForTimeout(200);
  await shot(page, `users-edit-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Save changes", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Update user", { action: "update", name: "deploy" });
  await clearToasts();

  // Change password.
  await userRow("deploy").locator('button[title="Change password"]').click();
  await page.waitForSelector('[role="dialog"]');
  await page.locator('[role="dialog"]').getByRole("button", { name: "Generate", exact: true }).click();
  await page.waitForTimeout(180);
  await shot(page, `users-password-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Update password", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Set password", { action: "password", name: "deploy", hasPassword: true });
  await clearToasts();

  // Manage: lock confirmation + delete dialog.
  await userRow("deploy").locator('button[title="More actions"]').click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForTimeout(180);
  await shot(page, `users-manage-${theme}`);
  await page.locator('[role="dialog"]').getByRole("button", { name: /Lock account/ }).click();
  await page.waitForSelector('[role="dialog"]');
  const lockText = await page.locator('[role="dialog"]').innerText();
  for (const required of ["Lock deploy's account?", "cannot sign in with their password", "until unlocked"]) {
    if (!lockText.includes(required)) {
      throw new Error(`Lock confirm missing "${required}": ${lockText}`);
    }
  }
  await shot(page, `users-lock-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Lock account", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Lock user", { action: "lock", name: "deploy", locked: true });
  await clearToasts();

  await userRow("deploy").locator('button[title="More actions"]').click();
  await page.waitForSelector('[role="dialog"]');
  await page.locator('[role="dialog"]').getByRole("button", { name: /Delete user/ }).click();
  await page.waitForSelector('[role="dialog"]');
  const deleteText = await page.locator('[role="dialog"]').innerText();
  for (const required of ["Delete deploy", "permanently removes the account", "cannot be undone", "/home/deploy"]) {
    if (!deleteText.includes(required)) {
      throw new Error(`Delete user dialog missing "${required}": ${deleteText}`);
    }
  }
  await shot(page, `users-delete-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  // Groups tab.
  await page.locator(".svc-subbar .segmented").getByRole("button", { name: /Groups/ }).click();
  await page.waitForSelector(".groups-table tbody tr");
  if ((await page.locator(".groups-table tbody tr").count()) !== 7) {
    throw new Error("Groups tab did not show the 7 non-system groups");
  }
  await shot(page, `users-groups-${theme}`);
  await page.getByLabel("Show system accounts").check();
  await page.waitForTimeout(180);
  if ((await page.locator(".groups-table tbody tr").count()) !== 45) {
    throw new Error("Show system accounts did not reveal all 45 groups");
  }
  await filter.fill("sudo");
  await page.waitForTimeout(180);
  if ((await page.locator(".groups-table tbody tr").count()) !== 1) {
    throw new Error("Groups filter did not narrow to sudo");
  }
  await filter.fill("");
  await page.getByLabel("Show system accounts").uncheck();
  await page.waitForTimeout(150);

  await page.getByRole("button", { name: "Create group", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.locator('[role="dialog"]').getByLabel("Group name").fill("qa-team");
  await page.locator('[role="dialog"]').getByLabel("Group ID (optional)").fill("1500");
  await page.waitForTimeout(180);
  await shot(page, `users-create-group-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Create group", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Create group", { action: "create-group", name: "qa-team", gid: 1500 });
  await clearToasts();

  await page.locator(".groups-table tbody tr").filter({ hasText: "admin" }).first().locator('button[title="Delete admin"]').click();
  await page.waitForSelector('[role="dialog"]');
  const groupDeleteText = await page.locator('[role="dialog"]').innerText();
  if (!groupDeleteText.includes("Delete group admin") || !groupDeleteText.includes("permanently removes the group")) {
    throw new Error(`Delete group confirm missing details: ${groupDeleteText}`);
  }
  await shot(page, `users-delete-group-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  // Sessions tab.
  await page.locator(".svc-subbar .segmented").getByRole("button", { name: /Sessions/ }).click();
  await page.waitForSelector(".sessions-table tbody tr");
  if ((await page.locator(".sessions-table tbody tr").count()) !== 2) {
    throw new Error("Sessions tab did not show 2 active sessions");
  }
  await shot(page, `users-sessions-${theme}`);
  await filter.fill("deploy");
  await page.waitForTimeout(180);
  if ((await page.locator(".sessions-table tbody tr").count()) !== 1) {
    throw new Error("Sessions filter did not narrow to deploy");
  }
  await filter.fill("");

  // Initial error state + Try again recovery.
  await page.reload({ waitUntil: "networkidle" });
  await page.waitForSelector(".topbar", { timeout: 8000 });
  await page.evaluate(() => {
    window.__usersFail = true;
  });
  await openFromHub();
  await page.getByRole("button", { name: "Try again", exact: true }).waitFor({ state: "visible", timeout: 5000 });
  if (!(await page.locator(".svc-page").innerText()).includes("Could not read users")) {
    throw new Error("Users error state missing backend message");
  }
  await shot(page, `users-error-${theme}`);
  await page.evaluate(() => {
    window.__usersFail = false;
  });
  await page.getByRole("button", { name: "Try again", exact: true }).click();
  await page.waitForSelector(".users-table tbody tr", { timeout: 4000 });
  await page.waitForTimeout(200);
}

async function captureProcesses(page, theme) {
  const clearToasts = async () => {
    try {
      await page.evaluate(() => {
        document.querySelectorAll(".toast-close").forEach((button) => button.click());
      });
    } catch {}
    await page.waitForTimeout(150);
  };
  const expectAction = async (label, expected) => {
    const action = await page.evaluate(() => window.__lastProcessAction || null);
    for (const [key, value] of Object.entries(expected)) {
      if (!action || action[key] !== value) {
        throw new Error(`${label}: expected ${key}=${value}, got ${JSON.stringify(action)}`);
      }
    }
  };
  const clickSidebar = async (name) => {
    await page.locator(".service-sidebar").getByRole("button", { name, exact: true }).click();
    await page.waitForTimeout(300);
  };
  const openFromHub = async () => {
    await page
      .locator(".service-row")
      .filter({ hasText: "root@203.0.113.10" })
      .getByRole("button", { name: "Connect" })
      .click();
    await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
    await clickSidebar("Processes");
    await page.waitForSelector(".svc-page", { timeout: 5000 });
    await page.waitForTimeout(350);
  };

  await openFromHub();
  await page.waitForSelector(".processes-table tbody tr");
  if ((await page.locator(".processes-table tbody tr").count()) !== 8) {
    throw new Error("Processes did not hide the kernel thread by default");
  }
  if (!(await page.locator(".proc-summary").innerText()).includes("200 processes")) {
    throw new Error("Processes summary missing total/load");
  }
  await shot(page, `processes-list-${theme}`);

  const procFilter = page.locator(".proc-filter input");
  await procFilter.fill("php");
  await page.waitForTimeout(180);
  if ((await page.locator(".processes-table tbody tr").count()) !== 4) {
    throw new Error("Processes filter did not narrow to the 4 php processes");
  }
  await shot(page, `processes-filter-${theme}`);
  await procFilter.fill("zzz-nothing");
  await page.waitForTimeout(180);
  if (!(await page.locator(".processes-table .table-empty").innerText()).includes("No matching processes")) {
    throw new Error("Processes no-match empty state missing");
  }
  await shot(page, `processes-no-match-${theme}`);
  await procFilter.fill("");

  const kernelToggle = page.getByLabel("Hide kernel threads");
  await kernelToggle.uncheck();
  await page.waitForTimeout(150);
  if ((await page.locator(".processes-table tbody tr").count()) !== 9) {
    throw new Error("Unchecking Hide kernel threads did not show kernel threads");
  }
  if (!(await page.locator(".processes-table").innerText()).includes("[kthreadd]")) {
    throw new Error("Kernel thread row missing");
  }
  await shot(page, `processes-kernel-${theme}`);
  await kernelToggle.check();
  await page.waitForTimeout(150);

  const phpRow = () => page.locator(".processes-table tbody tr").filter({ hasText: "108434" });
  await phpRow().locator('button[title="Process details"]').click();
  await page.waitForSelector('[role="dialog"] .proc-detail-grid');
  await page.waitForTimeout(180);
  if ((await page.locator(".proc-detail-row").count()) < 9) {
    throw new Error("Process details did not render structured key/value rows");
  }
  if ((await page.locator('[role="dialog"] pre').count()) !== 0) {
    throw new Error("Process details should not use raw <pre>");
  }
  const detailText = await page.locator('[role="dialog"]').innerText();
  if (!detailText.includes("PID") || !detailText.includes("108434") || !detailText.includes("COMMAND")) {
    throw new Error(`Process details missing values: ${detailText}`);
  }
  await shot(page, `processes-details-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForTimeout(180);

  await phpRow().locator('button[title="Suspend process"]').click();
  await page.waitForSelector('[role="dialog"]');
  const suspendText = await page.locator('[role="dialog"]').innerText();
  for (const required of ["Suspend process", "SIGSTOP", "php (PID 108434)", "pauses until you resume it"]) {
    if (!suspendText.includes(required)) {
      throw new Error(`Suspend confirm missing "${required}": ${suspendText}`);
    }
  }
  await shot(page, `processes-suspend-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Suspend process", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Suspend process", { kind: "process", pid: 108434, action: "stop" });
  await clearToasts();
  await phpRow().locator('button[title="Resume process"]').waitFor({ state: "visible" });
  await shot(page, `processes-suspended-${theme}`);
  await phpRow().locator('button[title="Resume process"]').click();
  await page.waitForSelector('[role="dialog"]');
  const resumeText = await page.locator('[role="dialog"]').innerText();
  if (!resumeText.includes("SIGCONT") || !resumeText.includes("continues where it paused")) {
    throw new Error(`Resume confirm missing details: ${resumeText}`);
  }
  await page.locator(".modal-footer").getByRole("button", { name: "Resume process", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Resume process", { kind: "process", pid: 108434, action: "cont" });
  await clearToasts();
  await phpRow().locator('button[title="Suspend process"]').waitFor({ state: "visible" });

  await phpRow().locator('button[title="Stop process (SIGTERM)"]').click();
  await page.waitForSelector('[role="dialog"]');
  const termText = await page.locator('[role="dialog"]').innerText();
  if (!termText.includes("SIGTERM") || !termText.includes("php (PID 108434)") || !termText.includes("clean up")) {
    throw new Error(`Stop process confirm missing details: ${termText}`);
  }
  await shot(page, `processes-stop-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  await phpRow().locator('button[title="Kill process (SIGKILL)"]').click();
  await page.waitForSelector('[role="dialog"]');
  const killText = await page.locator('[role="dialog"]').innerText();
  if (!killText.includes("SIGKILL") || !killText.includes("cannot clean up")) {
    throw new Error(`Kill process confirm missing details: ${killText}`);
  }
  await shot(page, `processes-kill-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  // Services tab.
  await page.locator(".svc-subbar .segmented").getByRole("button", { name: /Services/ }).click();
  await page.waitForSelector(".services-table tbody tr");
  if ((await page.locator(".services-table tbody tr").count()) !== 11) {
    throw new Error("Services table did not render all 11 services");
  }
  if (!(await page.locator(".svc-subbar").innerText()).includes("1 failed")) {
    throw new Error("Services failed badge missing");
  }
  await shot(page, `processes-services-${theme}`);
  await page.locator(".proc-filter input").fill("nginx");
  await page.waitForTimeout(180);
  if ((await page.locator(".services-table tbody tr").count()) !== 1) {
    throw new Error("Services filter did not narrow to nginx");
  }
  await page.locator(".proc-filter input").fill("");
  await page.locator(".proc-state-select").selectOption("failed");
  await page.waitForTimeout(180);
  if ((await page.locator(".services-table tbody tr").count()) !== 1) {
    throw new Error("Services Failed filter did not narrow to caddy");
  }
  await shot(page, `processes-services-failed-${theme}`);
  await page.locator(".proc-state-select").selectOption("all");
  await page.waitForTimeout(150);

  const serviceRow = (name) => page.locator(".services-table tbody tr").filter({ hasText: name }).first();
  await serviceRow("apparmor").locator('button[title="Start service"]').click();
  await page.waitForTimeout(320);
  await expectAction("Start service", { kind: "service", name: "apparmor.service", action: "start" });
  await clearToasts();

  await serviceRow("nginx").getByRole("button", { name: "Disable", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  const disableText = await page.locator('[role="dialog"]').innerText();
  if (
    !disableText.includes("Disable nginx at boot") ||
    !disableText.includes("nginx.service") ||
    !disableText.includes("will not start automatically after a reboot")
  ) {
    throw new Error(`Disable service confirm missing details: ${disableText}`);
  }
  await shot(page, `processes-disable-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  await serviceRow("postgresql").locator('button[title="Stop service"]').click();
  await page.waitForSelector('[role="dialog"]');
  const stopServiceText = await page.locator('[role="dialog"]').innerText();
  if (
    !stopServiceText.includes("Stop postgresql") ||
    !stopServiceText.includes("postgresql.service") ||
    !stopServiceText.includes("stays stopped until it is started again")
  ) {
    throw new Error(`Stop service confirm missing details: ${stopServiceText}`);
  }
  await shot(page, `processes-service-stop-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  await serviceRow("nginx").getByRole("button", { name: "Status", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForTimeout(180);
  if (!(await page.locator('[role="dialog"]').innerText()).includes("Active: active (running)")) {
    throw new Error("Service status output missing");
  }
  await shot(page, `processes-service-status-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForTimeout(160);
  await serviceRow("nginx").getByRole("button", { name: "Logs", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForTimeout(180);
  if (!(await page.locator('[role="dialog"]').innerText()).includes("ready for connections")) {
    throw new Error("Service log output missing");
  }
  await shot(page, `processes-service-logs-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForTimeout(160);

  // Listening ports tab.
  await page.locator(".svc-subbar .segmented").getByRole("button", { name: /Listening ports/ }).click();
  await page.waitForSelector(".ports-table tbody tr");
  if ((await page.locator(".ports-table tbody tr").count()) !== 13) {
    throw new Error("Listening ports did not render all 13 entries");
  }
  await shot(page, `processes-ports-${theme}`);
  await page.locator(".proc-filter input").fill("nginx");
  await page.waitForTimeout(180);
  if ((await page.locator(".ports-table tbody tr").count()) !== 4) {
    throw new Error("Ports filter did not narrow to the 4 nginx entries");
  }
  await shot(page, `processes-ports-filter-${theme}`);
  await page.locator(".proc-filter input").fill("zzz-nothing");
  await page.waitForTimeout(180);
  if (!(await page.locator(".ports-table .table-empty").innerText()).includes("No matching listening ports")) {
    throw new Error("Ports no-match empty state missing");
  }
  await page.locator(".proc-filter input").fill("");

  // Initial error state + Try again recovery.
  await page.reload({ waitUntil: "networkidle" });
  await page.waitForSelector(".topbar", { timeout: 8000 });
  await page.evaluate(() => {
    window.__processesFail = true;
  });
  await openFromHub();
  await page.getByRole("button", { name: "Try again", exact: true }).waitFor({ state: "visible", timeout: 5000 });
  if (!(await page.locator(".svc-page").innerText()).includes("Could not read processes")) {
    throw new Error("Processes error state missing backend message");
  }
  await shot(page, `processes-error-${theme}`);
  await page.evaluate(() => {
    window.__processesFail = false;
  });
  await page.getByRole("button", { name: "Try again", exact: true }).click();
  await page.waitForSelector(".processes-table tbody tr", { timeout: 4000 });
  await page.waitForTimeout(200);
}

async function captureCron(page, theme) {
  const clearToasts = async () => {
    try {
      await page.evaluate(() => {
        document.querySelectorAll(".toast-close").forEach((button) => button.click());
      });
    } catch {}
    await page.waitForTimeout(150);
  };
  const expectAction = async (label, expected) => {
    const action = await page.evaluate(() => window.__lastCronAction || null);
    for (const [key, value] of Object.entries(expected)) {
      if (!action || action[key] !== value) {
        throw new Error(`${label}: expected ${key}=${value}, got ${JSON.stringify(action)}`);
      }
    }
  };
  const clickSidebar = async (name) => {
    await page.locator(".service-sidebar").getByRole("button", { name, exact: true }).click();
    await page.waitForTimeout(250);
  };
  const openFromHub = async () => {
    await page
      .locator(".service-row")
      .filter({ hasText: "root@203.0.113.10" })
      .getByRole("button", { name: "Connect" })
      .click();
    await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
    await clickSidebar("Cron jobs");
    await page.waitForSelector(".svc-page", { timeout: 5000 });
    await page.waitForTimeout(300);
  };

  await openFromHub();
  await page.waitForSelector(".svc-row");
  if ((await page.locator(".svc-row").count()) !== 5) {
    throw new Error("Cron user crontab did not render 2 variables + 3 jobs");
  }
  if (!(await page.locator(".svc-page").innerText()).includes("Nightly backup")) {
    throw new Error("Cron job comment missing from list");
  }
  await shot(page, `cron-user-${theme}`);

  // Add job.
  await page.locator(".svc-rowbar").getByRole("button", { name: "Add job", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  const addDialog = page.locator('[role="dialog"]');
  if (!(await addDialog.innerText()).includes("Add cron job for root")) {
    throw new Error("Add cron dialog title missing user");
  }
  await addDialog.getByLabel("Cron expression").fill("*/5 * * * *");
  await addDialog.getByLabel("Command").fill("/usr/local/bin/healthcheck.sh");
  await addDialog.getByLabel("Comment (optional)").fill("Health check");
  await page.waitForTimeout(200);
  await shot(page, `cron-add-job-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Add job", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Add cron job", {
    action: "add",
    user: "root",
    schedule: "*/5 * * * *",
    command: "/usr/local/bin/healthcheck.sh",
    comment: "Health check",
  });
  await clearToasts();

  // Variable.
  await page.locator(".svc-rowbar").getByRole("button", { name: "Variable", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.locator('[role="dialog"]').getByLabel("Name").fill("TZ");
  await page.locator('[role="dialog"]').getByLabel("Value").fill("Asia/Dhaka");
  await page.waitForTimeout(200);
  await shot(page, `cron-variable-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Add variable", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Add cron variable", { action: "variable", user: "root", name: "TZ", value: "Asia/Dhaka" });
  await clearToasts();

  // Raw crontab editor.
  await page.locator(".svc-rowbar").getByRole("button", { name: "Edit raw", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  const rawInput = page.locator(".svc-raw-input");
  const initialRaw = await rawInput.inputValue();
  if (!initialRaw.includes("backup.sh --full") || !initialRaw.includes("MAILTO=ops@example.com")) {
    throw new Error("Raw crontab editor does not show existing crontab content");
  }
  await page.waitForTimeout(200);
  await shot(page, `cron-raw-${theme}`);
  await rawInput.fill(`${initialRaw}\n# reviewed\n`);
  await page.locator(".modal-footer").getByRole("button", { name: "Save crontab", exact: true }).click();
  await page.waitForTimeout(350);
  const rawAction = await page.evaluate(() => window.__lastCronAction || null);
  if (!rawAction || rawAction.action !== "raw" || rawAction.user !== "root" || !String(rawAction.raw).includes("# reviewed")) {
    throw new Error(`Save cron raw failed: ${JSON.stringify(rawAction)}`);
  }
  await clearToasts();

  // Log viewer.
  await page.locator(".svc-subbar").getByRole("button", { name: "Log", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForSelector(".ws-log");
  await page.waitForTimeout(200);
  if (!(await page.locator('[role="dialog"]').innerText()).includes("CRON[1204]")) {
    throw new Error("Cron log dialog missing log output");
  }
  await shot(page, `cron-log-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForTimeout(180);

  // Delete confirm names schedule, command and user.
  const backupRow = page.locator(".svc-row").filter({ hasText: "Nightly backup" });
  await backupRow.locator('button[title="Delete job"]').click();
  await page.waitForSelector('[role="dialog"]');
  const deleteText = await page.locator('[role="dialog"]').innerText();
  for (const required of ["Delete cron job", "0 3 * * *", "/usr/local/bin/backup.sh --full", "root's crontab"]) {
    if (!deleteText.includes(required)) {
      throw new Error(`Cron delete confirm missing "${required}": ${deleteText}`);
    }
  }
  await shot(page, `cron-delete-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  // Switch user.
  await page.locator(".svc-rowbar select").selectOption("deploy");
  await page.locator(".svc-row").filter({ hasText: "/home/deploy/cleanup.sh" }).waitFor({ timeout: 4000 });
  await page.waitForTimeout(180);
  await shot(page, `cron-user-deploy-${theme}`);

  // System cron: structured cards, not raw <pre>.
  await page.locator(".svc-subbar .segmented").getByRole("button", { name: "System cron", exact: true }).click();
  await page.waitForSelector(".svc-card");
  await page.waitForTimeout(200);
  if ((await page.locator(".svc-page pre").count()) !== 0) {
    throw new Error("System cron still renders raw <pre> content");
  }
  const systemText = await page.locator(".svc-page").innerText();
  for (const required of [
    "/etc/crontab",
    "/etc/cron.d/decora",
    "17 * * * *",
    "run-parts --report /etc/cron.hourly",
    "30 2 * * *",
    "/usr/local/bin/decora-check",
  ]) {
    if (!systemText.includes(required)) {
      throw new Error(`Structured system cron missing "${required}": ${systemText}`);
    }
  }
  if ((await page.locator(".svc-page .svc-row").count()) !== 6) {
    throw new Error("Structured system cron did not render 6 parsed rows");
  }
  await shot(page, `cron-system-${theme}`);

  // Empty state.
  await page.locator(".svc-subbar .segmented").getByRole("button", { name: "User crontabs", exact: true }).click();
  await page.evaluate(() => {
    window.__cronEmpty = true;
  });
  await clickSidebar("Overview");
  await clickSidebar("Cron jobs");
  await page.getByText("No cron jobs for root", { exact: true }).waitFor({ timeout: 4000 });
  await shot(page, `cron-empty-${theme}`);

  // Initial-load error state + Try again recovery.
  await page.reload({ waitUntil: "networkidle" });
  await page.waitForSelector(".topbar", { timeout: 8000 });
  await page.evaluate(() => {
    window.__cronFail = true;
    window.__cronEmpty = false;
  });
  await openFromHub();
  await page.getByRole("button", { name: "Try again", exact: true }).waitFor({ state: "visible", timeout: 5000 });
  if (!(await page.locator(".svc-page").innerText()).includes("Could not read cron jobs")) {
    throw new Error("Cron error state missing backend message");
  }
  await shot(page, `cron-error-${theme}`);
  await page.evaluate(() => {
    window.__cronFail = false;
  });
  await page.getByRole("button", { name: "Try again", exact: true }).click();
  await page.waitForSelector(".svc-row", { timeout: 4000 });
  await page.waitForTimeout(200);
}

async function captureRuntimes(page, theme) {
  const clearToasts = async () => {
    try {
      await page.evaluate(() => {
        document.querySelectorAll(".toast-close").forEach((button) => button.click());
      });
    } catch {}
    await page.waitForTimeout(150);
  };
  const expectAction = async (label, expected) => {
    const action = await page.evaluate(() => window.__lastRuntimeAction || null);
    for (const [key, value] of Object.entries(expected)) {
      if (!action || action[key] !== value) {
        throw new Error(`${label}: expected ${key}=${value}, got ${JSON.stringify(action)}`);
      }
    }
  };
  const openFromHub = async () => {
    await page
      .locator(".service-row")
      .filter({ hasText: "root@203.0.113.10" })
      .getByRole("button", { name: "Connect" })
      .click();
    await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
    await page.locator(".service-sidebar").getByRole("button", { name: "Runtimes", exact: true }).click();
    await page.waitForSelector(".svc-page", { timeout: 5000 });
    await page.waitForTimeout(300);
  };
  const remount = async () => {
    await page.locator(".service-sidebar").getByRole("button", { name: "Overview", exact: true }).click();
    await page.waitForTimeout(200);
    await page.locator(".service-sidebar").getByRole("button", { name: "Runtimes", exact: true }).click();
    await page.waitForSelector(".svc-page", { timeout: 5000 });
    await page.waitForTimeout(300);
  };

  await openFromHub();
  await page.waitForSelector(".svc-row");
  if ((await page.locator(".svc-subbar .segmented button").count()) !== 4) {
    throw new Error("Runtimes did not render all 4 runtime tabs");
  }
  if ((await page.locator(".svc-row").count()) !== 3) {
    throw new Error("Runtimes Node.js tab did not render 3 installed versions");
  }
  await shot(page, `runtimes-node-${theme}`);

  const row24 = () => page.locator(".svc-row").filter({ hasText: "24.12.0" });
  await row24().getByRole("button", { name: "Set default", exact: true }).click();
  await page.waitForTimeout(300);
  await expectAction("Runtime set default", { action: "default", runtime: "node", version: "24.12.0" });
  await clearToasts();
  await row24().locator('button[title="Uninstall 24.12.0"]').click();
  await page.waitForSelector('[role="dialog"]');
  const uninstallText = await page.locator('[role="dialog"]').innerText();
  if (
    !uninstallText.includes("Uninstall Node.js 24.12.0") ||
    !uninstallText.includes("Other versions are not touched.")
  ) {
    throw new Error(`Runtimes uninstall confirm missing details: ${uninstallText}`);
  }
  await shot(page, `runtimes-uninstall-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  await page.locator(".svc-page .svc-install select").first().selectOption("26.15.0");
  await page.getByRole("button", { name: "Install", exact: true }).click();
  await page.waitForTimeout(300);
  await expectAction("Node install", { action: "install", runtime: "node", version: "26.15.0", user: "root" });
  await clearToasts();

  await page.locator(".svc-inline-field select").selectOption("deploy");
  await page.getByRole("button", { name: "Install nvm", exact: true }).click();
  await page.waitForTimeout(300);
  await expectAction("Install nvm", { action: "nvm", user: "deploy" });
  await clearToasts();

  await page.locator(".svc-subbar .segmented").getByRole("button", { name: /Bun/ }).click();
  await page.waitForTimeout(180);
  if (!(await page.locator(".svc-page").innerText()).includes("1.1.30")) {
    throw new Error("Runtimes Bun tab missing installed version");
  }
  await shot(page, `runtimes-bun-${theme}`);
  await page.locator(".svc-page .svc-install select").selectOption("deploy");
  await page.getByRole("button", { name: "Install Bun", exact: true }).click();
  await page.waitForTimeout(300);
  await expectAction("Bun install", { action: "install", runtime: "bun", user: "deploy" });
  await clearToasts();

  await page.locator(".svc-subbar .segmented").getByRole("button", { name: /Go/ }).click();
  await page.waitForTimeout(180);
  if (!(await page.locator(".svc-page").innerText()).includes("1.24.0")) {
    throw new Error("Runtimes Go tab missing installed version");
  }
  await shot(page, `runtimes-go-${theme}`);
  await page.getByRole("button", { name: "Install Go", exact: true }).click();
  await page.waitForTimeout(300);
  await expectAction("Go install", { action: "install", runtime: "go" });
  await clearToasts();

  await page.locator(".svc-subbar .segmented").getByRole("button", { name: /PHP/ }).click();
  await page.waitForTimeout(180);
  if (!(await page.locator(".svc-page").innerText()).includes("8.3.6")) {
    throw new Error("Runtimes PHP tab missing installed version");
  }
  await shot(page, `runtimes-php-${theme}`);
  await page.getByRole("button", { name: "Install PHP", exact: true }).click();
  await page.waitForTimeout(300);
  await expectAction("PHP install", { action: "install", runtime: "php" });
  await clearToasts();

  // Empty state for every runtime (no installed versions).
  await page.evaluate(() => {
    window.__runtimesEmpty = true;
  });
  await remount();
  await page.getByText("No Node.js version installed yet", { exact: true }).waitFor({ timeout: 4000 });
  await shot(page, `runtimes-empty-${theme}`);

  // Initial-load error state + Try again recovery.
  await page.reload({ waitUntil: "networkidle" });
  await page.waitForSelector(".topbar", { timeout: 8000 });
  await page.evaluate(() => {
    window.__runtimesFail = true;
    window.__runtimesEmpty = false;
  });
  await openFromHub();
  await page.getByRole("button", { name: "Try again", exact: true }).waitFor({ state: "visible", timeout: 5000 });
  if (!(await page.locator(".svc-page").innerText()).includes("Could not read runtime versions")) {
    throw new Error("Runtimes error state missing backend message");
  }
  await shot(page, `runtimes-error-${theme}`);
  await page.evaluate(() => {
    window.__runtimesFail = false;
  });
  await page.getByRole("button", { name: "Try again", exact: true }).click();
  await page.waitForSelector(".svc-row", { timeout: 4000 });
  await page.waitForTimeout(200);
}

async function captureDocker(page, theme) {
  const clearToasts = async () => {
    try {
      await page.evaluate(() => {
        document.querySelectorAll(".toast-close").forEach((button) => button.click());
      });
    } catch {}
    await page.waitForTimeout(150);
  };
  const openDocker = async () => {
    await page
      .locator(".service-sidebar")
      .getByRole("button", { name: "Docker", exact: true })
      .click();
    await page.waitForSelector(".docker-page", { timeout: 5000 });
    await page.waitForTimeout(300);
  };
  const remountDocker = async () => {
    await page.locator(".service-sidebar").getByRole("button", { name: "Overview", exact: true }).click();
    await page.waitForTimeout(250);
    await openDocker();
  };
  const lastAction = () => page.evaluate(() => window.__lastDockerAction || null);
  const expectAction = async (label, expected) => {
    const action = await lastAction();
    for (const [key, value] of Object.entries(expected)) {
      if (!action || action[key] !== value) {
        throw new Error(`${label}: expected ${key}=${value}, got ${JSON.stringify(action)}`);
      }
    }
  };

  await page
    .locator(".service-row")
    .filter({ hasText: "root@203.0.113.10" })
    .getByRole("button", { name: "Connect" })
    .click();
  await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
  await openDocker();
  await clearToasts();

  // Containers tab.
  await page.waitForSelector(".docker-tabs", { timeout: 6000 });
  await page.waitForTimeout(250);
  if ((await page.locator(".docker-tab").count()) !== 6) {
    throw new Error("Docker page did not render all 6 tabs");
  }
  if ((await page.locator(".docker-table tbody tr").count()) !== 2) {
    throw new Error("Docker containers did not render 2 rows");
  }
  await shot(page, `docker-containers-${theme}`);

  const filter = page.locator(".docker-filter input");
  await filter.fill("web");
  await page.waitForTimeout(150);
  if ((await page.locator(".docker-table tbody tr").count()) !== 1) {
    throw new Error("Docker container filter did not narrow to web-1");
  }
  await filter.fill("zzz");
  await page.waitForTimeout(150);
  if (!(await page.locator(".docker-panel-empty").innerText()).includes("No matching containers")) {
    throw new Error("Docker no-match empty state missing");
  }
  await shot(page, `docker-no-match-${theme}`);
  await filter.fill("");
  await page.waitForTimeout(150);

  const webRow = page.locator(".docker-table tbody tr").filter({ hasText: "web-1" });
  await webRow.locator('button[title="Container logs"]').click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForTimeout(200);
  await shot(page, `docker-logs-${theme}`);
  if (!(await page.locator('[role="dialog"]').innerText()).includes("ready for requests")) {
    throw new Error("Docker log viewer did not show log output");
  }
  await page.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForTimeout(200);

  await webRow.locator('button[title="Remove container"]').click();
  await page.waitForSelector('[role="dialog"]');
  const removeText = await page.locator('[role="dialog"]').innerText();
  if (!removeText.includes("Remove “web-1”?") || !removeText.includes("container is stopped and deleted")) {
    throw new Error(`Docker remove confirm missing details: ${removeText}`);
  }
  await shot(page, `docker-remove-container-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  // Run container modal + action.
  await page.getByRole("button", { name: "Run container", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForTimeout(200);
  await shot(page, `docker-run-modal-${theme}`);
  const runDialog = page.locator('[role="dialog"]');
  await runDialog.getByLabel("Container name").fill("demo-web");
  await runDialog.getByLabel("Ports").fill("8080:80");
  await runDialog.getByLabel("Environment").fill("APP_ENV=production");
  await page.locator(".modal-footer").getByRole("button", { name: "Run container", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Docker run", { action: "run", image: "nginx:latest", name: "demo-web", ports: "8080:80", env: "APP_ENV=production" });
  await clearToasts();

  // Pull image modal + action.
  await page.getByRole("button", { name: "Pull", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForTimeout(200);
  await shot(page, `docker-pull-modal-${theme}`);
  await page.locator('[role="dialog"]').getByLabel("Image").fill("redis:7-alpine");
  await page.locator(".modal-footer").getByRole("button", { name: "Pull image", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Docker pull", { action: "pull", image: "redis:7-alpine" });
  await clearToasts();

  // Apps tab.
  await page.getByRole("tab", { name: "Apps" }).click();
  await page.waitForSelector(".docker-app-grid");
  if ((await page.locator(".docker-app-card").count()) < 20) {
    throw new Error("Docker app catalog did not render");
  }
  if ((await page.locator(".docker-app-badge.running").count()) !== 1) {
    throw new Error("Docker installed app badge missing");
  }
  await page.waitForTimeout(200);
  await shot(page, `docker-apps-${theme}`);
  await page.locator(".docker-app-card").filter({ hasText: "n8n" }).first().click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForTimeout(200);
  await shot(page, `docker-app-install-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Install n8n", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Docker app install", { action: "apps-install", app: "n8n", port: 5678 });
  await clearToasts();
  await page.locator(".docker-app-card").filter({ hasText: "Uptime Kuma" }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForTimeout(200);
  const appDetailText = await page.locator('[role="dialog"]').innerText();
  if (!appDetailText.includes("Running") || !appDetailText.includes("127.0.0.1:3001")) {
    throw new Error(`Docker installed app detail missing state/address: ${appDetailText}`);
  }
  await shot(page, `docker-app-detail-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Logs", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForTimeout(220);
  const appLogsText = await page.locator('[role="dialog"]').innerText();
  if (!appLogsText.includes("Logs · Uptime Kuma") || !appLogsText.includes("monitor started")) {
    throw new Error(`Docker app logs modal did not replace app detail: ${appLogsText}`);
  }
  await expectAction("Docker app logs", { action: "apps-logs", app: "uptime-kuma" });
  await shot(page, `docker-app-logs-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForTimeout(200);

  // Images tab.
  await page.getByRole("tab", { name: "Images" }).click();
  await page.waitForSelector(".docker-table");
  await page.waitForTimeout(180);
  await shot(page, `docker-images-${theme}`);
  await page.locator(".docker-table tbody tr").first().locator('button[title="Remove image"]').click();
  await page.waitForSelector('[role="dialog"]');
  const imageRemove = await page.locator('[role="dialog"]').innerText();
  if (!imageRemove.includes("ghcr.io/acme/web:2")) {
    throw new Error(`Docker image confirm missing image name: ${imageRemove}`);
  }
  await shot(page, `docker-remove-image-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  // Volumes tab.
  await page.getByRole("tab", { name: "Volumes" }).click();
  await page.waitForTimeout(200);
  await shot(page, `docker-volumes-${theme}`);
  await page.locator(".docker-table tbody tr").filter({ hasText: "pgdata" }).locator('button[title="Remove volume"]').click();
  await page.waitForSelector('[role="dialog"]');
  const volumeRemove = await page.locator('[role="dialog"]').innerText();
  if (!volumeRemove.includes("pgdata") || !volumeRemove.includes("deleted permanently")) {
    throw new Error(`Docker volume confirm missing data warning: ${volumeRemove}`);
  }
  await shot(page, `docker-remove-volume-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(180);

  // Networks tab.
  await page.getByRole("tab", { name: "Networks" }).click();
  await page.waitForTimeout(200);
  await shot(page, `docker-networks-${theme}`);
  await page.locator(".docker-table tbody tr").filter({ hasText: "bridge" }).getByRole("button", { name: "Inspect" }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForTimeout(220);
  await shot(page, `docker-network-inspect-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForTimeout(180);
  await page.getByRole("button", { name: "Create network", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForTimeout(200);
  await page.locator('[role="dialog"]').getByLabel("Name").fill("apps");
  await shot(page, `docker-network-create-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Create network", exact: true }).click();
  await page.waitForTimeout(350);
  await expectAction("Docker create network", { action: "network-create", name: "apps", driver: "bridge" });
  await clearToasts();

  // System & prune.
  await page.getByRole("tab", { name: "System & Prune" }).click();
  await page.waitForSelector(".docker-prune-grid");
  await page.waitForTimeout(200);
  if ((await page.locator(".docker-prune-grid .docker-prune-card").count()) !== 8) {
    throw new Error("Docker prune cards did not render all 8 options");
  }
  await shot(page, `docker-system-${theme}`);
  await page
    .locator(".docker-prune-card")
    .filter({ has: page.locator(".docker-prune-title", { hasText: /^Stopped containers$/ }) })
    .getByRole("button", { name: "Prune", exact: true })
    .click();
  await page.waitForSelector('[role="dialog"]');
  await shot(page, `docker-prune-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Prune", exact: true }).click();
  await page.waitForSelector('[role="dialog"]');
  await page.waitForTimeout(250);
  await expectAction("Docker prune", { action: "prune", prune: "containers" });
  await shot(page, `docker-prune-result-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForTimeout(200);
  await clearToasts();

  // Daemon menu + stop confirm (cancelled).
  await page.locator(".docker-version").click();
  await page.waitForSelector(".docker-daemon-menu");
  await page.waitForTimeout(150);
  await shot(page, `docker-daemon-menu-${theme}`);
  await page.getByRole("menuitem", { name: "Stop Docker" }).click();
  await page.waitForSelector('[role="dialog"]');
  const stopText = await page.locator('[role="dialog"]').innerText();
  if (!stopText.includes("Every running container stops")) {
    throw new Error(`Docker stop confirm missing consequence: ${stopText}`);
  }
  await shot(page, `docker-stop-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(200);

  // Stopped daemon state.
  await page.evaluate(() => {
    window.__dockerActive = false;
  });
  await remountDocker();
  await page.waitForSelector(".docker-daemon-banner");
  await shot(page, `docker-daemon-stopped-${theme}`);
  await page.evaluate(() => {
    window.__dockerActive = true;
  });
  await remountDocker();
  await page.waitForSelector(".docker-tabs");

  // Not-installed state.
  await page.evaluate(() => {
    window.__dockerInstalled = false;
  });
  await remountDocker();
  await page.waitForSelector(".docker-empty");
  if (!(await page.locator(".docker-empty").innerText()).includes("Docker is not installed")) {
    throw new Error("Docker not-installed state missing");
  }
  await shot(page, `docker-not-installed-${theme}`);
  await page.evaluate(() => {
    window.__dockerInstalled = true;
  });
  await remountDocker();
  await page.waitForSelector(".docker-tabs");

  // Error state + retry recovery.
  await page.evaluate(() => {
    window.__dockerFail = true;
  });
  await remountDocker();
  await page.waitForSelector(".docker-page .form-error");
  if (!(await page.locator(".docker-page .form-error").innerText()).includes("Docker daemon is not reachable")) {
    throw new Error("Docker error state missing the backend message");
  }
  await shot(page, `docker-error-${theme}`);
  await page.evaluate(() => {
    window.__dockerFail = false;
  });
  await page.locator('.docker-toolbar button[title="Refresh"]').click();
  await page.waitForFunction(() => !document.querySelector(".docker-page .form-error"), null, { timeout: 4000 });
  await page.waitForTimeout(200);
  if ((await page.locator(".docker-table tbody tr").count()) !== 2) {
    throw new Error("Docker did not recover after refresh cleared the error");
  }
}

async function captureAgent(page, theme) {
  const clearToasts = async () => {
    try {
      await page.evaluate(() => {
        document.querySelectorAll(".toast-close").forEach((button) => button.click());
      });
    } catch {}
    await page.waitForTimeout(160);
  };
  const assertNoOverflow = async (label) => {
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth + 1,
    );
    if (overflow) throw new Error(`${label} has horizontal overflow`);
  };
  const boxesOverlap = (a, b) =>
    !(a.x + a.width <= b.x + 0.5 || b.x + b.width <= a.x + 0.5 || a.y + a.height <= b.y + 0.5 || b.y + b.height <= a.y + 0.5);

  await page
    .locator(".service-row")
    .filter({ hasText: "root@203.0.113.10" })
    .getByRole("button", { name: "Connect" })
    .click();
  await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
  const sidebar = page.locator(".tab-host:not(.is-hidden) .service-sidebar");

  // Start from another page, then click Decora Chat: main sidebar must collapse
  // immediately and the clean loader must render with no overlapping icons.
  await sidebar.getByRole("button", { name: "Quick actions", exact: true }).click();
  await page.waitForSelector(".qa-hero", { timeout: 5000 });
  await page.evaluate(() => {
    window.__agentSlow = true;
  });
  await sidebar.getByRole("button", { name: "Decora Chat", exact: true }).click();
  await page.waitForSelector(".service-shell.is-sidebar-collapsed", { timeout: 2000 });
  await page.waitForSelector(".agent-loading-shell", { timeout: 3000 });
  if ((await page.locator(".agent-loader svg").count()) !== 1) {
    throw new Error("Decora Chat loader must show exactly one spinner icon");
  }
  if ((await page.locator(".agent-loader .icon").count()) !== 0) {
    throw new Error("Decora Chat loader overlaps another icon");
  }
  const spinnerBox = await page.locator(".agent-loader-spinner").boundingBox();
  const loaderCopyBox = await page.locator(".agent-loader-copy").boundingBox();
  if (!spinnerBox || !loaderCopyBox) throw new Error("Decora Chat loader boxes unavailable");
  if (boxesOverlap(spinnerBox, loaderCopyBox)) {
    throw new Error("Decora Chat loader spinner overlaps its label");
  }
  await shot(page, `agent-loader-${theme}`);
  await page.waitForSelector(".agent-layout", { timeout: 6000 });
  await page.evaluate(() => {
    window.__agentSlow = false;
  });
  await page.waitForSelector(".agent-thread", { timeout: 5000 });
  await page.waitForTimeout(260);
  if ((await page.locator(".service-shell.is-sidebar-collapsed").count()) !== 1) {
    throw new Error("Decora Chat did not collapse the main server sidebar");
  }
  const sidebarWidth = (await sidebar.boundingBox())?.width ?? 999;
  if (sidebarWidth > 90) {
    throw new Error(`main sidebar stayed wide after opening Decora Chat: ${sidebarWidth}px`);
  }
  const agentText = await page.locator(".agent-page").innerText();
  if (agentText.includes("Agent Connect")) {
    throw new Error("visible Agent Connect text remains in Decora Chat");
  }
  if ((await page.getByText("Agent Connect", { exact: false }).count()) !== 0) {
    throw new Error("visible Agent Connect label remains in the app");
  }
  const placeholder = await page.locator(".agent-composer-input").getAttribute("placeholder");
  if (placeholder !== "Message Decora Chat...") {
    throw new Error(`composer placeholder mismatch: ${placeholder}`);
  }
  if ((await page.locator(".agent-main-title").innerText()) !== "Decora Chat") {
    throw new Error("Decora Chat header title mismatch");
  }
  if (!(await page.locator(".agent-side-brand").innerText()).includes("Decora Chat")) {
    throw new Error("Decora Chat sidebar brand mismatch");
  }

  // Exactly one settings entry, bottom-left, renamed; no top-right button.
  if ((await page.locator(".agent-side-usage").count()) !== 0) {
    throw new Error("context usage meter must not be shown");
  }
  const settingsButtons = page.locator(".agent-page").getByRole("button", { name: /Decora AI Settings/ });
  if ((await settingsButtons.count()) !== 1) {
    throw new Error(`expected exactly one Decora AI Settings entry, got ${await settingsButtons.count()}`);
  }
  if ((await page.locator(".agent-side-foot .agent-settings-btn").count()) !== 1) {
    throw new Error("Decora AI Settings must sit bottom-left below chat history");
  }
  if ((await page.locator(".agent-main-head").getByRole("button", { name: /Settings/ }).count()) !== 0) {
    throw new Error("top-right settings button must be removed");
  }
  if ((await page.locator(".agent-side-foot .agent-settings-btn").innerText()).trim() !== "Decora AI Settings") {
    throw new Error("settings entry is not renamed to Decora AI Settings");
  }

  // Claude-like composer: no voice, plus attach, send icon.
  if ((await page.locator(".agent-composer-shell").count()) !== 1) throw new Error("Composer missing");
  if ((await page.locator(".agent-send-btn").count()) !== 1) throw new Error("Send icon button missing");
  if ((await page.locator(".agent-attach-btn").count()) !== 1) throw new Error("Attach plus button missing for vision model");
  if (
    (await page
      .locator('[aria-label*="voice" i], [title*="voice" i], [aria-label*="microphone" i], [title*="microphone" i]')
      .count()) !== 0
  ) {
    throw new Error("Voice button must not exist");
  }

  // Rendered markdown/tables/code, user right + assistant left, copy response.
  if ((await page.locator(".agent-msg-row.user").count()) < 1) throw new Error("User message row missing");
  if ((await page.locator(".agent-msg-row.assistant").count()) < 1) throw new Error("Assistant message row missing");
  if ((await page.locator(".agent-markdown table").count()) < 1) throw new Error("Markdown table did not render");
  if ((await page.locator(".agent-markdown pre code").count()) < 1) throw new Error("Markdown code block did not render");
  const renderedText = await page.locator(".agent-markdown").first().innerText();
  if (renderedText.includes("```") || renderedText.includes("| --- |")) {
    throw new Error("Raw markdown syntax leaked into rendered assistant output");
  }
  const userBox = await page.locator(".agent-msg-row.user").first().boundingBox();
  const assistantBox = await page.locator(".agent-msg-row.assistant").first().boundingBox();
  if (!userBox || !assistantBox) throw new Error("Could not measure message alignment");
  if (userBox.x < assistantBox.x) throw new Error("User message should be aligned right of agent output");
  await page.locator(".agent-copy-btn").first().click();
  await page.waitForSelector(".toast", { timeout: 3000 });
  const copiedResponse = await page.evaluate(() => window.runtime.ClipboardGetText());
  if (typeof copiedResponse !== "string" || !copiedResponse.includes("Queue worker check")) {
    throw new Error("Copy response did not copy assistant markdown text");
  }
  await clearToasts();
  await assertNoOverflow("Decora Chat");
  await page.locator(".agent-conversation").evaluate((el) => {
    el.scrollTop = 0;
  });
  await page.waitForTimeout(180);
  await shot(page, `agent-chat-${theme}`);
  await page.locator(".agent-conversation").evaluate((el) => {
    el.scrollTop = el.scrollHeight;
  });
  await page.waitForTimeout(120);

  // Recent actions are compact chips, collapsed by default; clicking a chip
  // opens its detail modal with rendered result (no raw JSON/markdown).
  if ((await page.locator(".agent-action-card.status-succeeded").count()) !== 0) {
    throw new Error("completed actions must be collapsed into chips, not full cards");
  }
  if ((await page.locator(".agent-action-card").count()) !== 3) {
    throw new Error(`expected only 3 pending approval cards, got ${await page.locator(".agent-action-card").count()}`);
  }
  const chipsInitial = await page.locator(".agent-recent-row .agent-action-chip").count();
  if (chipsInitial < 1) throw new Error("recent action chips row missing");
  await shot(page, `agent-recent-chips-${theme}`);
  await page.getByRole("button", { name: "View action details: Restart queue worker" }).click();
  await page.waitForSelector(".agent-action-modal", { timeout: 3000 });
  const chipModal = page.locator(".agent-action-modal");
  const chipModalText = await chipModal.innerText();
  if (
    !chipModalText.includes("Restart queue worker") ||
    chipModalText.includes('{"') ||
    chipModalText.includes("\\n") ||
    chipModalText.includes("| --- |") ||
    (await chipModal.locator(".agent-action-result-md table").count()) < 1
  ) {
    throw new Error(`recent action detail modal did not render clean markdown: ${chipModalText.slice(0, 300)}`);
  }
  await shot(page, `agent-action-detail-${theme}`);
  await chipModal.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForSelector(".agent-action-modal", { state: "detached", timeout: 3000 });

  const envCard = page.locator(".agent-action-card.pending").filter({ hasText: "Update .env queue config" });
  await envCard.locator("details summary").click();
  await page.waitForTimeout(150);
  const envText = (await envCard.innerText()).toLowerCase();
  for (const want of ["why needed", "exact action", "redis_queue=default"]) {
    if (!envText.includes(want)) throw new Error(`approval card missing ${want}: ${envText.slice(0, 400)}`);
  }
  await shot(page, `agent-approval-card-${theme}`);

  const destructive = page.locator(".agent-action-card.pending").filter({ hasText: "Delete old queue log" });
  const destructiveApprove = destructive.getByRole("button", { name: "Approve destructive action" });
  if (!(await destructiveApprove.isDisabled())) {
    throw new Error("destructive approval must wait for typed DELETE confirmation");
  }
  const confirmInput = destructive.getByLabel("Confirm destructive action Delete old queue log");
  await confirmInput.fill("DELETE");
  await page.waitForTimeout(100);
  if (await destructiveApprove.isDisabled()) {
    throw new Error("destructive approval stayed disabled after typing DELETE");
  }
  await confirmInput.fill("");
  await page.waitForTimeout(100);
  await shot(page, `agent-destructive-confirm-${theme}`);

  // Database write approval: no-rollback warning, affected-row estimate and typed confirm.
  const dbCard = page.locator(".agent-action-card.pending").filter({ hasText: "Update user roles in appdb" });
  const dbCardText = await dbCard.innerText();
  for (const want of ["No rollback snapshot/backup is available", "Estimated affected rows", "no WHERE clause"]) {
    if (!dbCardText.includes(want)) {
      throw new Error(`database approval card missing ${want}: ${dbCardText.slice(0, 400)}`);
    }
  }
  if ((await dbCard.locator(".agent-no-rollback-warning").count()) !== 1) {
    throw new Error("database approval card missing no-rollback warning banner");
  }
  if (!(await dbCard.getByRole("button", { name: "Approve destructive action" }).isDisabled())) {
    throw new Error("database UPDATE without WHERE must require typed DELETE before approval");
  }
  await dbCard.evaluate((el) => el.scrollIntoView({ block: "center" }));
  await page.waitForTimeout(140);
  await shot(page, `agent-db-approval-warning-${theme}`);
  await envCard.evaluate((el) => el.scrollIntoView({ block: "center" }));
  await page.waitForTimeout(100);

  // Approve action: result streams into the chat as a rendered markdown message.
  const userCountBeforeAction = await page.locator(".agent-msg-row.user").count();
  await envCard.getByRole("button", { name: "Approve", exact: true }).click();
  await page.waitForSelector(".agent-markdown.is-streaming", { timeout: 4000 });
  const streamStart = (await page.locator(".agent-markdown.is-streaming").innerText()).length;
  await page.waitForTimeout(180);
  const streamNext = (await page.locator(".agent-markdown.is-streaming").innerText()).length;
  if (streamNext <= streamStart) {
    throw new Error("streaming action result did not grow progressively");
  }
  await page.waitForSelector(".agent-markdown.is-streaming", { state: "detached", timeout: 8000 });
  if ((await page.locator(".agent-msg-row.user").count()) !== userCountBeforeAction) {
    throw new Error("action result must be an assistant output message, not a user message");
  }
  const assistantMarkdowns = page.locator(".agent-msg-row.assistant .agent-markdown");
  const lastResult = assistantMarkdowns.last();
  const resultText = await lastResult.innerText();
  if (
    !resultText.includes("Action completed") ||
    !resultText.includes("Update .env queue config") ||
    !resultText.includes("File written") ||
    (await lastResult.locator("table").count()) < 1 ||
    (await lastResult.locator(".md-code-block").count()) < 1 ||
    resultText.includes("| --- |") ||
    resultText.includes('{"') ||
    resultText.includes("\\n") ||
    resultText.includes("**")
  ) {
    throw new Error(`action result chat message not clean markdown: ${resultText.slice(0, 400)}`);
  }
  await clearToasts();
  await lastResult.evaluate((el) => el.scrollIntoView({ block: "start" }));
  await page.waitForTimeout(180);
  await shot(page, `agent-result-message-${theme}`);

  // Rollback through the chip modal, result message streams into chat too.
  const chipsAfterAction = await page.locator(".agent-recent-row .agent-action-chip").count();
  if (chipsAfterAction <= chipsInitial) {
    throw new Error("recent action chips did not add the executed action");
  }
  await page.getByRole("button", { name: "View action details: Update .env queue config" }).click();
  await page.waitForSelector(".agent-action-modal", { timeout: 3000 });
  const rollbackModal = page.locator(".agent-action-modal");
  await rollbackModal.getByRole("button", { name: "Rollback", exact: true }).click();
  await page.waitForSelector(".agent-markdown.is-streaming", { timeout: 4000 });
  await page.waitForSelector(".agent-markdown.is-streaming", { state: "detached", timeout: 8000 });
  if ((await rollbackModal.locator(".agent-action-result-md").innerText()).toLowerCase().indexOf("rolled back") < 0) {
    throw new Error("rollback result missing in action detail modal");
  }
  const afterRollbackText = await page.locator(".agent-msg-row.assistant .agent-markdown").last().innerText();
  if (!afterRollbackText.includes("Action rolled back") || !afterRollbackText.includes("Update .env queue config")) {
    throw new Error(`rollback chat output missing: ${afterRollbackText.slice(0, 300)}`);
  }
  await clearToasts();
  await shot(page, `agent-action-rolled-back-${theme}`);
  await rollbackModal.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForSelector(".agent-action-modal", { state: "detached", timeout: 3000 });

  // Model + effort popover: searchable list + effort slider.
  await page.locator(".agent-model-trigger").click();
  await page.waitForSelector(".agent-model-popover", { timeout: 3000 });
  if ((await page.locator(".agent-model-option").count()) < 2) {
    throw new Error("Model picker did not list models");
  }
  const search = page.getByLabel("Search models");
  await search.fill("opus");
  await page.waitForTimeout(150);
  if ((await page.locator(".agent-model-option").count()) !== 1) {
    throw new Error("Model search did not narrow the list");
  }
  const slider = page.getByLabel("Effort slider");
  await slider.focus();
  await page.keyboard.press("ArrowRight");
  await page.waitForFunction(
    () => document.querySelector(".agent-effort-head strong")?.textContent === "High",
    null,
    { timeout: 3000 },
  );
  await page.waitForTimeout(180);
  await shot(page, `agent-model-popover-${theme}`);
  await page.locator(".agent-model-option").filter({ hasText: "Claude Opus 4.1" }).click();
  await page.waitForSelector(".agent-model-popover", { state: "detached", timeout: 3000 });
  await page.waitForFunction(
    () => document.querySelector(".agent-main-sub")?.textContent?.includes("Claude Opus 4.1"),
    null,
    { timeout: 4000 },
  );

  // Attachment plus + Enter to send + streaming reply.
  const fileInput = page.locator('.agent-composer-shell input[type="file"]');
  await fileInput.setInputFiles([
    {
      name: "notes.txt",
      mimeType: "text/plain",
      buffer: Buffer.from("queue worker log excerpt"),
    },
    {
      name: "screen.png",
      mimeType: "image/png",
      buffer: Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    },
  ]);
  await page.waitForSelector(".agent-attachment-chip", { timeout: 3000 });
  const attachmentText = await page.locator(".agent-attachment-row").innerText();
  if (!attachmentText.includes("notes.txt") || !attachmentText.includes("screen.png")) {
    throw new Error(`Attachment chips missing file/image: ${attachmentText}`);
  }
  await page.waitForTimeout(150);
  await shot(page, `agent-attachment-${theme}`);

  const composer = page.locator(".agent-composer-input");
  const beforeUserCount = await page.locator(".agent-msg-row.user").count();
  await composer.fill("Check the queue worker with this note");
  if (await page.locator(".agent-send-btn").isDisabled()) {
    throw new Error("Send icon button should be enabled with text");
  }
  const responseCountBefore = await page.locator(".agent-msg-row.assistant .agent-markdown").count();
  await composer.press("Enter");
  await page.waitForSelector(".agent-markdown.is-streaming", { timeout: 4000 });
  const replyStart = (await page.locator(".agent-markdown.is-streaming").innerText()).length;
  await page.waitForTimeout(180);
  const replyNext = (await page.locator(".agent-markdown.is-streaming").innerText()).length;
  if (replyNext <= replyStart) throw new Error("reply streaming did not grow progressively");
  await page.waitForFunction(
    () => window.__lastAgentSend && window.__lastAgentSend.attachments?.length === 2,
    null,
    { timeout: 5000 },
  );
  await page.waitForSelector(".agent-markdown.is-streaming", { state: "detached", timeout: 8000 });
  await page.waitForFunction(
    (count) => document.querySelectorAll(".agent-msg-row.user").length > count,
    beforeUserCount,
    { timeout: 5000 },
  );
  if ((await page.locator(".agent-msg-row.assistant .agent-markdown").count()) <= responseCountBefore) {
    throw new Error("streamed reply message did not remain in chat");
  }
  const sentPayload = await page.evaluate(() => window.__lastAgentSend);
  if (
    !sentPayload ||
    sentPayload.text !== "Check the queue worker with this note" ||
    sentPayload.attachments[0].name !== "notes.txt" ||
    sentPayload.attachments[0].kind !== "file" ||
    sentPayload.attachments[1].name !== "screen.png" ||
    sentPayload.attachments[1].kind !== "image"
  ) {
    throw new Error(`Enter-send payload mismatch: ${JSON.stringify(sentPayload).slice(0, 300)}`);
  }
  if ((await page.locator(".agent-attachment-chip").count()) !== 0) {
    throw new Error("Composer attachment chips were not cleared after send");
  }
  const replyText = await page.locator(".agent-msg-row.assistant .agent-markdown").last().innerText();
  if (!replyText.includes("Queue worker") || replyText.includes("| --- |") || replyText.includes("```")) {
    throw new Error("streamed reply did not finish as rendered markdown");
  }
  await clearToasts();
  await shot(page, `agent-chat-reply-${theme}`);

  // Non-vision model: plus stays visible; .md file attaches and sends; image gets a clear message.
  await page.locator(".agent-model-trigger").click();
  await page.waitForSelector(".agent-model-popover", { timeout: 3000 });
  await page.getByLabel("Provider").selectOption("deepseek");
  await page.waitForFunction(
    () => [...document.querySelectorAll(".agent-model-option")].some((el) => el.textContent?.includes("DeepSeek Chat")),
    null,
    { timeout: 4000 },
  );
  await page.locator(".agent-model-option").filter({ hasText: "DeepSeek Chat" }).click();
  await page.waitForSelector(".agent-model-popover", { state: "detached", timeout: 3000 });
  await page.waitForFunction(
    () => document.querySelector(".agent-main-sub")?.textContent?.includes("DeepSeek Chat"),
    null,
    { timeout: 4000 },
  );
  if ((await page.locator(".agent-attach-btn").count()) !== 1) {
    throw new Error("plus attach button must stay visible on non-vision models");
  }
  const nonVisionInput = page.locator('.agent-composer-shell input[type="file"]');
  await nonVisionInput.setInputFiles({
    name: "photo.png",
    mimeType: "image/png",
    buffer: Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
  });
  await page.waitForSelector(".toast", { timeout: 3000 });
  const visionToast = (await page.locator(".toast").innerText()).toLowerCase();
  if (!visionToast.includes("does not support images") || !visionToast.includes("text file")) {
    throw new Error(`non-vision image rejection message unclear: ${visionToast}`);
  }
  if ((await page.locator(".agent-attachment-row").innerText().catch(() => "")).includes("photo.png")) {
    throw new Error("non-vision image should not be added as an attachment chip");
  }
  await clearToasts();
  await nonVisionInput.setInputFiles({
    name: "readme.md",
    mimeType: "text/markdown",
    buffer: Buffer.from("# Deployment notes\npassword=topsecret\nsafe markdown line"),
  });
  await page.waitForSelector(".agent-attachment-chip", { timeout: 3000 });
  if (!(await page.locator(".agent-attachment-row").innerText()).includes("readme.md")) {
    throw new Error("non-vision model did not attach the .md text file");
  }
  await page.waitForTimeout(150);
  await shot(page, `agent-nonvision-file-${theme}`);
  const nonVisionBefore = await page.locator(".agent-msg-row.user").count();
  await composer.fill("Read the attached markdown file");
  await composer.press("Enter");
  await page.waitForSelector(".agent-markdown.is-streaming", { timeout: 4000 });
  await page.waitForFunction(
    () => window.__lastAgentSend && window.__lastAgentSend.attachments?.length === 1,
    null,
    { timeout: 5000 },
  );
  await page.waitForSelector(".agent-markdown.is-streaming", { state: "detached", timeout: 8000 });
  await page.waitForFunction(
    (count) => document.querySelectorAll(".agent-msg-row.user").length > count,
    nonVisionBefore,
    { timeout: 5000 },
  );
  const nonVisionPayload = await page.evaluate(() => window.__lastAgentSend);
  if (
    !nonVisionPayload ||
    nonVisionPayload.attachments[0].name !== "readme.md" ||
    nonVisionPayload.attachments[0].kind !== "file"
  ) {
    throw new Error(`non-vision text attachment send mismatch: ${JSON.stringify(nonVisionPayload).slice(0, 300)}`);
  }
  await clearToasts();

  // New chat centered empty state.
  await page.locator(".agent-new-btn").click();
  await page.waitForSelector(".agent-empty-state", { timeout: 3000 });
  if (!(await page.locator(".agent-empty-state").innerText()).includes("How can I help with this server?")) {
    throw new Error("Centered empty state copy missing");
  }
  await shot(page, `agent-empty-${theme}`);

  // Chat history pagination: never render all 18 chats at once.
  if ((await page.locator(".agent-history-item").count()) !== 10) {
    throw new Error(`chat history page 1 should render 10 items, got ${await page.locator(".agent-history-item").count()}`);
  }
  if (!(await page.locator(".agent-history-pager").innerText()).includes("1 / 2")) {
    throw new Error("chat history pager missing page 1 / 2");
  }
  await page.getByRole("button", { name: "Next chat page" }).click();
  await page.waitForFunction(
    () => document.querySelector(".agent-history-pager")?.textContent?.includes("2 / 2"),
    null,
    { timeout: 3000 },
  );
  await page.waitForFunction(
    () => document.querySelectorAll(".agent-history-item").length === 8,
    null,
    { timeout: 3000 },
  );
  await shot(page, `agent-history-page2-${theme}`);
  await page.getByRole("button", { name: "Previous chat page" }).click();
  await page.waitForFunction(
    () => document.querySelector(".agent-history-pager")?.textContent?.includes("1 / 2"),
    null,
    { timeout: 3000 },
  );
  await page.locator(".agent-history-item").filter({ hasText: "Queue worker fix" }).click();
  await page.waitForSelector(".agent-thread", { timeout: 4000 });

  // Decora AI Settings: permissions presets + full module coverage.
  await page.locator(".agent-side-foot .agent-settings-btn").click();
  await page.waitForSelector(".agent-settings-view", { timeout: 4000 });
  await page.waitForSelector(".agent-perm-grid", { timeout: 4000 });
  if ((await page.locator(".agent-settings-view .agent-main-title").innerText()) !== "Decora AI Settings") {
    throw new Error("settings title mismatch");
  }
  for (const tab of ["Permissions", "Rules", "Providers", "Audit"]) {
    if ((await page.locator(".agent-settings-tabs").getByRole("tab", { name: tab }).count()) !== 1) {
      throw new Error(`settings tab missing: ${tab}`);
    }
  }
  if ((await page.locator(".agent-perm-card").count()) !== 17) {
    throw new Error(`expected 17 module permission cards, got ${await page.locator(".agent-perm-card").count()}`);
  }
  if ((await page.locator(".agent-perm-grid input[type=checkbox]").count()) !== 68) {
    throw new Error("expected read/write/deploy/delete toggles for every module");
  }
  const presetRow = page.locator(".agent-preset-row");
  for (const label of ["Read only", "Read+Write", "Read+Delete", "Read+Deploy", "All"]) {
    if ((await presetRow.getByRole("button", { name: label, exact: true }).count()) !== 1) {
      throw new Error(`Permission preset missing: ${label}`);
    }
  }
  await presetRow.getByRole("button", { name: "Read only", exact: true }).click();
  if (
    !(await page.getByLabel("Files Read").isChecked()) ||
    (await page.getByLabel("Files Write").isChecked()) ||
    (await page.getByLabel("Files Delete").isChecked()) ||
    (await page.getByLabel("Files Deploy").isChecked())
  ) {
    throw new Error("Read only preset must enable read only");
  }
  await presetRow.getByRole("button", { name: "Read+Write", exact: true }).click();
  if (
    !(await page.getByLabel("Files Write").isChecked()) ||
    (await page.getByLabel("Files Delete").isChecked()) ||
    (await page.getByLabel("Files Deploy").isChecked())
  ) {
    throw new Error("Read+Write preset did not set read/write only");
  }
  await presetRow.getByRole("button", { name: "Read+Delete", exact: true }).click();
  if (!(await page.getByLabel("Files Delete").isChecked()) || (await page.getByLabel("Files Write").isChecked())) {
    throw new Error("Read+Delete preset mismatch");
  }
  await presetRow.getByRole("button", { name: "Read+Deploy", exact: true }).click();
  if (!(await page.getByLabel("Files Deploy").isChecked()) || (await page.getByLabel("Files Delete").isChecked())) {
    throw new Error("Read+Deploy preset mismatch");
  }
  await presetRow.getByRole("button", { name: "All", exact: true }).click();
  if (
    !(await page.getByLabel("Files Read").isChecked()) ||
    !(await page.getByLabel("Files Write").isChecked()) ||
    !(await page.getByLabel("Files Deploy").isChecked()) ||
    !(await page.getByLabel("Files Delete").isChecked()) ||
    !(await page.getByLabel("Decora Chat Write").isChecked()) ||
    !(await page.getByLabel("Firewall Delete").isChecked())
  ) {
    throw new Error("All preset should enable every permission across all modules");
  }
  const allWarning = page.locator(".agent-preset-warning");
  await allWarning.waitFor({ timeout: 3000 });
  const allWarningText = await allWarning.innerText();
  for (const want of ["Terminal + Files + Databases", "run shell commands", "read/edit files", "query opted-in databases"]) {
    if (!allWarningText.includes(want)) {
      throw new Error(`All preset warning missing ${want}: ${allWarningText}`);
    }
  }
  await page.locator(".agent-settings-content").evaluate((el) => {
    el.scrollTop = 0;
  });
  await page.waitForTimeout(150);
  await shot(page, `agent-all-warning-${theme}`);
  await presetRow.getByRole("button", { name: "Read+Write", exact: true }).click();
  if ((await page.locator(".agent-preset-warning").count()) !== 0) {
    throw new Error("All warning should clear when leaving the All preset");
  }
  if (!(await page.getByLabel("Allow Decora Chat database Prod PG").isChecked())) {
    throw new Error("database opt-in should show the allowlisted database checked");
  }
  const blocklistInput = page.getByLabel("Sensitive table and column blocklist");
  await blocklistInput.waitFor({ timeout: 3000 });
  if (!(await blocklistInput.inputValue()).includes("users.password")) {
    throw new Error("sensitive blocklist did not load saved entries");
  }
  await blocklistInput.fill("users.password\nsecrets_table\nsessions.token");
  await blocklistInput.evaluate((el) => el.scrollIntoView({ block: "center" }));
  await page.waitForTimeout(160);
  await shot(page, `agent-sensitive-blocklist-${theme}`);
  await page.getByRole("button", { name: "Save permissions" }).click();
  await page.waitForSelector(".toast", { timeout: 4000 });
  await clearToasts();
  const savedBlocklist = await page.evaluate(() => window.go.main.App.AgentState("srv-1")).then((state) => state.settings.sensitiveBlocklist);
  for (const entry of ["users.password", "secrets_table", "sessions.token"]) {
    if (!savedBlocklist.includes(entry)) {
      throw new Error(`sensitive blocklist entry was not saved: ${JSON.stringify(savedBlocklist)}`);
    }
  }
  await page.locator(".agent-settings-content").evaluate((el) => {
    el.scrollTop = 0;
  });
  await page.waitForTimeout(120);
  await assertNoOverflow("Decora Chat permissions");
  await shot(page, `agent-permissions-${theme}`);

  // Rules: add, edit, delete; saved list shown.
  await page.locator(".agent-settings-tabs").getByRole("tab", { name: "Rules" }).click();
  await page.waitForSelector(".agent-rules-pane", { timeout: 4000 });
  if ((await page.locator(".agent-rule-row").count()) !== 2) {
    throw new Error(`expected 2 seeded rules, got ${await page.locator(".agent-rule-row").count()}`);
  }
  await page.getByLabel("Rule type").selectOption("avoid");
  await page.getByLabel("Rule text").fill("Never delete backups without approval");
  await page.getByRole("button", { name: "Add rule", exact: true }).click();
  await page.waitForSelector(".toast", { timeout: 4000 });
  await page.waitForFunction(
    () => document.querySelectorAll(".agent-rule-row").length === 3,
    null,
    { timeout: 3000 },
  );
  await clearToasts();
  await page.getByRole("button", { name: "Edit rule Do not delete logs or backups without explicit approval." }).click();
  const editBox = page.getByLabel("Rule text");
  if ((await editBox.inputValue()) !== "Do not delete logs or backups without explicit approval.") {
    throw new Error("editing a rule did not load its text");
  }
  await editBox.fill("Never delete backups or logs without explicit approval.");
  await page.getByRole("button", { name: "Save rule", exact: true }).click();
  await page.waitForSelector(".toast", { timeout: 4000 });
  await page.waitForFunction(
    () => document.querySelector(".agent-rules-pane")?.textContent?.includes("Never delete backups or logs without explicit approval."),
    null,
    { timeout: 3000 },
  );
  await clearToasts();
  await shot(page, `agent-rules-${theme}`);
  await page.getByRole("button", { name: "Delete rule Never delete backups without approval" }).click();
  await page.waitForSelector(".toast", { timeout: 4000 });
  await page.waitForFunction(
    () => document.querySelectorAll(".agent-rule-row").length === 2,
    null,
    { timeout: 3000 },
  );
  await clearToasts();

  await page.locator(".agent-settings-tabs").getByRole("tab", { name: "Providers" }).click();
  await page.waitForSelector(".agent-provider-list", { timeout: 5000 });
  await page.waitForTimeout(200);
  if ((await page.locator(".agent-provider-card").count()) !== 10) {
    throw new Error(`expected 10 provider cards, got ${await page.locator(".agent-provider-card").count()}`);
  }
  await page.locator(".agent-provider-card").filter({ hasText: "Custom OpenAI-compatible" }).click();
  await page.getByLabel("Provider base URL").waitFor({ timeout: 3000 });
  await page.getByLabel("Provider base URL").fill("https://api.commandcode.ai/v1");
  await page.getByLabel("Provider API key").fill("sk-test-command-code-1234567890");
  await page.getByRole("button", { name: "Save connection" }).click();
  await page.waitForTimeout(400);
  await clearToasts();
  if ((await page.getByLabel("Provider API key").inputValue()) !== "") {
    throw new Error("saved API key must not remain visible in the input");
  }
  if (!(await page.locator(".agent-provider-config").innerText()).includes("Key in OS keychain")) {
    throw new Error("provider panel did not show keychain storage state");
  }
  await page.getByRole("button", { name: "Load models" }).click();
  await page.waitForSelector(".agent-model-chip", { timeout: 3000 });
  if (!(await page.locator(".agent-model-chips").innerText()).includes("Command Code v1")) {
    throw new Error("custom provider models did not load");
  }
  await clearToasts();
  await assertNoOverflow("Decora Chat providers");
  await shot(page, `agent-providers-${theme}`);

  // Audit pagination: 10 events per page, never render all at once.
  await page.locator(".agent-settings-tabs").getByRole("tab", { name: "Audit" }).click();
  await page.waitForSelector(".agent-audit-pagination", { timeout: 5000 });
  await page.waitForFunction(
    () => document.querySelectorAll(".agent-audit-row").length === 10,
    null,
    { timeout: 5000 },
  );
  const page1Info = await page.locator(".agent-audit-page-info").innerText();
  if (!page1Info.includes("Page 1 of") || (await page.locator(".agent-audit-row").count()) !== 10) {
    throw new Error(`audit page 1 mismatch: ${page1Info}`);
  }
  await assertNoOverflow("Decora Chat audit");
  await shot(page, `agent-audit-${theme}`);
  await page.getByRole("button", { name: "Next audit page" }).click();
  await page.waitForFunction(
    () => document.querySelector(".agent-audit-page-info")?.textContent?.includes("Page 2 of"),
    null,
    { timeout: 4000 },
  );
  await page.waitForFunction(
    () => document.querySelectorAll(".agent-audit-row").length === 10,
    null,
    { timeout: 4000 },
  );
  await shot(page, `agent-audit-page2-${theme}`);
  const downloadPromise = page.waitForEvent("download", { timeout: 4000 });
  await page.getByRole("button", { name: "Export CSV" }).click();
  const download = await downloadPromise;
  if (!download.suggestedFilename().endsWith(".csv")) {
    throw new Error(`audit export filename = ${download.suggestedFilename()}`);
  }
  await page.waitForTimeout(200);
  await clearToasts();
}

async function captureDatabasesFix(page, theme) {
  const goHome = async () => {
    await page.locator(".topbar-grid").click();
    await page.waitForTimeout(200);
  };
  const openConnection = async () => {
    await goHome();
    const row = page.locator(".service-row").filter({ hasText: "Prod PostgreSQL" }).first();
    await row.getByRole("button", { name: "Connect", exact: true }).click();
    await page.waitForSelector(".db-refresh", { timeout: 5000 });
    await page.waitForTimeout(300);
  };
  const openUsers = async () => {
    await page.locator(".db-table-item").filter({ hasText: "users" }).first().click();
    await page.waitForSelector(".db-grid", { timeout: 5000 });
    await page.waitForTimeout(200);
  };
  await page.evaluate(() => {
    window.__dbFixture = { noPk: false, readOnly: false, failTest: false };
    window.__dbRowSaves = [];
  });

  // Connection form: failed draft test must be truthful, then correct succeeds.
  await goHome();
  const dbRow = page.locator(".service-row").filter({ hasText: "Prod PostgreSQL" }).first();
  await dbRow.getByRole("button", { name: "Edit Prod PostgreSQL" }).click();
  await page.waitForSelector("#database-form", { timeout: 4000 });
  await page.locator("#database-form input").nth(1).fill("bad-host");
  await page.getByRole("button", { name: "Test connection", exact: true }).click();
  await page.waitForSelector(".db-test-result.error", { timeout: 4000 });
  const failText = await page.locator(".db-test-result.error").innerText();
  if (!failText.includes("refused the connection")) throw new Error(`unclear connection failure: ${failText}`);
  await shot(page, `db-connection-error-${theme}`);
  await page.locator("#database-form input").nth(1).fill("127.0.0.1");
  await page.getByRole("button", { name: "Test connection", exact: true }).click();
  await page.waitForSelector(".db-test-result.ok", { timeout: 4000 });
  if (!(await page.locator(".db-test-result.ok").innerText()).includes("SELECT 1")) {
    throw new Error("successful test message missing SELECT 1 proof");
  }
  await shot(page, `db-connection-tested-${theme}`);
  await page.locator(".modal").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(200);

  await openConnection();
  const status = await page.locator(".db-status-chip").innerText();
  if (!status.includes("Connected")) throw new Error(`connection status not connected: ${status}`);
  await openUsers();
  await shot(page, `db-grid-${theme}`);

  // Inline edit -> marked pending -> confirm dialog -> save -> reconnect persists.
  const nameCell = page.locator(".db-grid td.editable").filter({ hasText: /^Alex$/ }).first();
  await nameCell.click();
  await page.waitForSelector(".db-cell-input", { timeout: 3000 });
  await page.locator(".db-cell-input").fill("Alex Rivera");
  await page.locator(".db-cell-input").press("Enter");
  await page.waitForSelector(".db-pending-bar", { timeout: 3000 });
  if (!(await page.locator(".db-cell.changed").first().innerText()).includes("Alex Rivera")) {
    throw new Error("changed cell was not marked with the new value");
  }
  await page.getByRole("button", { name: "Review & save" }).click();
  await page.waitForSelector(".db-confirm", { timeout: 3000 });
  const confirmText = await page.locator(".db-confirm").innerText();
  if (!/Table:.*public\.users/.test(confirmText) || !confirmText.includes("id = 1") || !confirmText.includes("Alex Rivera") || !confirmText.includes("Alex")) {
    throw new Error(`update confirm missing details: ${confirmText}`);
  }
  await shot(page, `db-confirm-update-${theme}`);
  await page.locator(".modal").getByRole("button", { name: "Save changes", exact: true }).click();
  await page.waitForFunction(() => !document.querySelector(".mb-confirm, .modal"), null, { timeout: 5000 }).catch(() => undefined);
  await page.waitForFunction(
    () => [...document.querySelectorAll(".db-grid td")].some((td) => td.textContent?.includes("Alex Rivera")),
    null,
    { timeout: 5000 },
  );
  const saves = await page.evaluate(() => window.__dbRowSaves || []);
  if (!saves.some((s) => s.kind === "update" && s.changes?.some((c) => c.column === "name" && c.value === "Alex Rivera"))) {
    throw new Error("update was not sent to backend");
  }

  // Discard leaves data unchanged.
  const rafiqCell = page.locator(".db-grid td.editable").filter({ hasText: /^Sam$/ }).first();
  await rafiqCell.click();
  await page.waitForSelector(".db-cell-input", { timeout: 3000 });
  await page.locator(".db-cell-input").fill("Discard me");
  await page.locator(".db-cell-input").press("Enter");
  await page.waitForSelector(".db-pending-bar", { timeout: 3000 });
  await page.getByRole("button", { name: "Discard", exact: true }).click();
  await page.waitForTimeout(150);
  if (await page.locator(".db-grid td").filter({ hasText: "Discard me" }).count()) {
    throw new Error("discarded edit remained visible");
  }
  if (!(await page.locator(".db-grid").innerText()).includes("Sam")) throw new Error("discard changed original row");

  // Insert row -> confirm -> visible after reconnect.
  await page.getByRole("button", { name: "Insert row", exact: true }).click();
  await page.waitForSelector("#insert-row-form", { timeout: 3000 });
  const insertInputs = page.locator("#insert-row-form input");
  await insertInputs.nth(0).fill("Taylor");
  await insertInputs.nth(1).fill("taylor@example.com");
  await page.getByRole("button", { name: "Review row", exact: true }).click();
  await page.waitForSelector(".db-confirm", { timeout: 3000 });
  const insertConfirm = await page.locator(".db-confirm").innerText();
  if (!insertConfirm.includes("public.users") || !insertConfirm.includes("Taylor") || !insertConfirm.includes("taylor@example.com")) {
    throw new Error(`insert confirm missing row: ${insertConfirm}`);
  }
  await shot(page, `db-confirm-insert-${theme}`);
  await page.locator(".modal").getByRole("button", { name: "Insert row", exact: true }).click();
  await page.waitForFunction(
    () => [...document.querySelectorAll(".db-grid td")].some((td) => td.textContent?.includes("Taylor")),
    null,
    { timeout: 5000 },
  );

  // Refresh / reconnect: updated and inserted values persist.
  await page.getByTitle("Reconnect").click();
  await page.waitForTimeout(300);
  await openUsers();
  const afterReconnect = await page.locator(".db-grid").innerText();
  if (!afterReconnect.includes("Alex Rivera") || !afterReconnect.includes("Taylor")) {
    throw new Error("updated/inserted values did not persist after reconnect");
  }
  await shot(page, `db-after-save-${theme}`);

  // No primary key: editing and insert blocked.
  await page.evaluate(() => {
    window.__dbFixture.noPk = true;
  });
  await page.getByTitle("Reconnect").click();
  await page.waitForTimeout(300);
  await openUsers();
  await page.waitForSelector(".db-note.warning", { timeout: 3000 });
  if (!(await page.locator(".db-note.warning").innerText()).includes("no primary key")) {
    throw new Error("no-PK warning missing");
  }
  if (await page.locator(".db-grid td.editable").count()) throw new Error("no-PK table still offers editable cells");
  if (await page.locator(".db-pagination").getByRole("button", { name: "Insert row" }).count()) throw new Error("no-PK table still offers insert");
  await shot(page, `db-no-pk-${theme}`);
  await page.evaluate(() => {
    window.__dbFixture.noPk = false;
    window.__dbFixture.readOnly = true;
  });

  // Read-only connection: save it as read-only from the edit form, then verify no edit/insert.
  await goHome();
  await page.evaluate(() => {
    window.__dbFixture = { noPk: false, readOnly: true, failTest: false };
  });
  const editRoRow = page.locator(".service-row").filter({ hasText: "Prod PostgreSQL" }).first();
  await editRoRow.getByRole("button", { name: "Edit Prod PostgreSQL" }).click();
  await page.waitForSelector("#database-form", { timeout: 4000 });
  await page.locator("#database-form input[type=checkbox]").check();
  await page.getByRole("button", { name: "Save changes", exact: true }).click();
  await page.waitForSelector("#database-form", { state: "detached", timeout: 5000 });
  await page.waitForTimeout(300);
  await openConnection();
  await openUsers();
  await page.waitForSelector(".db-note", { timeout: 3000 });
  if (!(await page.locator(".db-note").innerText()).includes("Read-only connection")) {
    throw new Error("read-only notice missing");
  }
  if (await page.locator(".db-grid td.editable").count()) throw new Error("read-only table offers editable cells");
  if (await page.locator(".db-pagination").getByRole("button", { name: "Insert row" }).count()) throw new Error("read-only connection offers insert");
  await shot(page, `db-readonly-${theme}`);
  await page.evaluate(() => {
    window.__dbFixture = { noPk: false, readOnly: false, failTest: false };
  });
}

async function captureNotesFix(page, theme) {
  const clear = async () => {
    try {
      await page.evaluate(() => document.querySelectorAll(".toast-close").forEach((b) => b.click()));
    } catch {}
    await page.waitForTimeout(120);
  };
  const openNotes = async () => {
    await page.locator(".topbar-grid").click();
    await page.waitForTimeout(150);
    await page.locator(".service-hub-card").filter({ hasText: "Notes" }).click();
    await page.waitForSelector(".notes-shell", { timeout: 5000 });
    await page.waitForTimeout(250);
  };
  await page.evaluate(() => {
    localStorage.removeItem("decora.test.notesState");
  });
  await openNotes();

  // Existing nested folder and page must remain intact.
  const workRow = page.locator(".notes-tree-row.folder").filter({ hasText: "Work" }).first();
  const workChev = workRow.locator(".notes-tree-chevron");
  if ((await workChev.getAttribute("aria-label")) === "Expand folder") await workChev.click();
  await page.waitForSelector(".notes-tree-row.folder", { timeout: 3000 });
  const projectsRow = page.locator(".notes-tree-row.folder").filter({ hasText: "Projects" }).first();
  const projectsChev = projectsRow.locator(".notes-tree-chevron");
  if ((await projectsChev.getAttribute("aria-label")) === "Expand folder") await projectsChev.click();
  await page.locator(".notes-tree-row.page").filter({ hasText: "Runbook — demo-server" }).first().click();
  await page.waitForSelector(".note-textarea", { timeout: 4000 });
  if (!(await page.locator(".note-textarea").inputValue()).includes("Runbook — demo-server")) {
    throw new Error("existing nested folder/page content did not open");
  }

  // Existing note opens and can be edited + autosaved.
  await page.locator(".notes-tree-row.page").filter({ hasText: "Reading list" }).first().click();
  await page.waitForSelector(".note-textarea", { timeout: 4000 });
  const existing = await page.locator(".note-textarea").inputValue();
  if (!existing.includes("Reading list")) throw new Error("existing note content did not open");
  await page.locator(".note-textarea").click();
  await page.keyboard.press("End");
  await page.locator(".note-textarea").fill(existing + "\n- Existing note edit verified");
  await page.waitForFunction(
    () => document.querySelector(".note-save-state")?.textContent?.includes("Saved"),
    null,
    { timeout: 4000 },
  );
  const savesExisting = await page.evaluate(() => window.__noteSaves || []);
  if (!savesExisting.some((item) => String(item.content).includes("Existing note edit verified"))) {
    throw new Error("existing note edit was not saved");
  }
  await clear();
  await shot(page, `notes-existing-edit-${theme}`);

  // Empty state: New folder must actually open inline folder input and create.
  await page.evaluate(() => {
    window.__clearNotes();
    window.__notesTestPersist = true;
    window.__noteSaves = [];
  });
  await page.reload();
  await page.waitForSelector(".app-shell", { timeout: 6000 });
  await page.evaluate(() => {
    window.__notesTestPersist = true;
    window.__noteSaves = [];
  });
  await openNotes();
  await page.getByText("No folders or pages yet").waitFor({ timeout: 4000 });
  await page.locator(".notes-list-head").getByRole("button", { name: "New folder" }).click();
  await page.waitForSelector(".notes-tree-row.creating .notes-tree-input", { timeout: 3000 });
  await page.locator(".notes-tree-row.creating .notes-tree-input").fill("Clients");
  await page.locator(".notes-tree-row.creating .notes-tree-input").press("Enter");
  await page.waitForFunction(
    () => [...document.querySelectorAll(".notes-tree-row.folder")].some((row) => row.textContent?.includes("Clients")),
    null,
    { timeout: 4000 },
  );
  await clear();
  await shot(page, `notes-folder-created-${theme}`);

  // Nested folder creation inside Clients.
  const clientsRow = page.locator(".notes-tree-row.folder").filter({ hasText: "Clients" }).first();
  await clientsRow.hover();
  await clientsRow.getByRole("button", { name: "Actions for Clients" }).click();
  await page.locator(".notes-tree-menu").getByRole("button", { name: "New subfolder" }).click();
  await page.waitForSelector(".notes-tree-row.creating .notes-tree-input", { timeout: 3000 });
  await page.locator(".notes-tree-row.creating .notes-tree-input").fill("Acme");
  await page.locator(".notes-tree-row.creating .notes-tree-input").press("Enter");
  await page.waitForFunction(
    () => [...document.querySelectorAll(".notes-tree-row.folder")].some((row) => row.textContent?.includes("Acme")),
    null,
    { timeout: 4000 },
  );

  // Create page in Acme, edit, autosave.
  const acmeRow = page.locator(".notes-tree-row.folder").filter({ hasText: "Acme" }).first();
  await acmeRow.hover();
  await page.getByRole("button", { name: "New page in Acme" }).click();
  await page.waitForSelector(".note-title-input", { timeout: 4000 });
  await page.locator(".note-title-input").fill("Acme kickoff");
  await page.locator(".note-textarea").fill("# Agenda\n\n- intro\n- **budget**\n- [ ] confirm owner\n\n```bash\necho ready\n```");
  await page.waitForSelector(".note-save-state", { timeout: 3000 });
  await page.waitForFunction(
    () => document.querySelector(".note-save-state")?.textContent?.includes("Saved"),
    null,
    { timeout: 4000 },
  );
  const stateText = await page.locator(".note-editor-head").innerText();
  const titleValue = await page.locator(".note-title-input").inputValue();
  if (!stateText.includes("Saved") || titleValue !== "Acme kickoff") {
    throw new Error(`save state/title not visible after edit: ${stateText} / ${titleValue}`);
  }
  const saves = await page.evaluate(() => window.__noteSaves || []);
  const lastSave = saves[saves.length - 1];
  if (!lastSave || lastSave.title !== "Acme kickoff" || !String(lastSave.content).includes("**budget**")) {
    throw new Error(`page edit was not saved: ${JSON.stringify(lastSave)}`);
  }
  await clear();
  await shot(page, `notes-editor-v2-${theme}`);

  // Preview rendering.
  await page.locator(".note-editor-head .segmented").getByRole("button", { name: "Preview" }).click();
  await page.waitForSelector(".note-preview h1", { timeout: 3000 });
  if (!(await page.locator(".note-preview").innerText()).includes("Agenda")) {
    throw new Error("note preview did not render markdown");
  }
  await shot(page, `notes-preview-v2-${theme}`);
  await page.locator(".note-editor-head .segmented").getByRole("button", { name: "Write" }).click();

  // Reopen app: persisted folder/page/content must come back from stored state.
  await page.reload();
  await page.waitForSelector(".app-shell", { timeout: 6000 });
  await openNotes();
  await page.waitForSelector(".notes-tree-row.folder", { timeout: 4000 });
  const clientsAfterReload = page.locator(".notes-tree-row.folder").filter({ hasText: "Clients" }).first();
  const clientsChevron = clientsAfterReload.locator(".notes-tree-chevron");
  if ((await clientsChevron.getAttribute("aria-label")) === "Expand folder") await clientsChevron.click();
  await page.waitForFunction(
    () => [...document.querySelectorAll(".notes-tree-row.folder")].some((row) => row.textContent?.includes("Acme")),
    null,
    { timeout: 5000 },
  );
  const reopenedAcme = page.locator(".notes-tree-row.folder").filter({ hasText: "Acme" }).first();
  // ensure expanded then open page
  const chevron = reopenedAcme.locator(".notes-tree-chevron");
  if ((await chevron.getAttribute("aria-label")) === "Expand folder") await chevron.click();
  await page.waitForSelector(".notes-tree-row.page", { timeout: 3000 });
  await page.locator(".notes-tree-row.page").filter({ hasText: "Acme kickoff" }).click();
  await page.waitForSelector(".note-textarea", { timeout: 4000 });
  const reopenedContent = await page.locator(".note-textarea").inputValue();
  if (!reopenedContent.includes("**budget**") || !reopenedContent.includes("confirm owner")) {
    throw new Error("note content did not persist after reopen");
  }
  await clear();
  await shot(page, `notes-reopened-${theme}`);
  await page.evaluate(() => {
    window.__notesTestPersist = false;
    localStorage.removeItem("decora.test.notesState");
    localStorage.removeItem("decora.test.notesCleared");
  });
}

async function captureChatAdvanced(page, theme) {
  const clear = async () => {
    try {
      await page.evaluate(() => document.querySelectorAll(".toast-close").forEach((b) => b.click()));
    } catch {}
    await page.waitForTimeout(120);
  };
  await page
    .locator(".service-row")
    .filter({ hasText: "root@203.0.113.10" })
    .getByRole("button", { name: "Connect" })
    .click();
  await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
  const sidebar = page.locator(".tab-host:not(.is-hidden) .service-sidebar");
  await sidebar.getByRole("button", { name: "Decora Chat", exact: true }).click();
  await page.waitForSelector(".agent-layout", { timeout: 6000 });
  await page.waitForSelector(".agent-thread", { timeout: 5000 });
  await page.evaluate(() => {
    window.__simulateAgentEvents = true;
  });
  const composer = page.locator(".agent-composer-input");

  // Simple "hi": instant bubble, live status, real delta streaming.
  await page.locator(".agent-new-btn").click();
  await page.waitForSelector(".agent-empty-state", { timeout: 3000 });
  await composer.fill("hi");
  await composer.press("Enter");
  await page.waitForSelector(".agent-optimistic-row", { timeout: 1000 });
  if ((await page.locator(".agent-optimistic-row").innerText()).includes("Sending") === false) {
    throw new Error("optimistic user bubble did not appear immediately");
  }
  await page.waitForSelector(".agent-live-status", { timeout: 2000 });
  const firstStatus = await page.locator(".agent-live-status").innerText();
  if (!firstStatus.includes("Thinking")) {
    throw new Error(`expected Thinking status, got ${firstStatus}`);
  }
  await shot(page, `advanced-hi-thinking-${theme}`);
  await page.waitForSelector(".agent-live-message .agent-markdown.is-streaming", { timeout: 3000 });
  await page.waitForFunction(
    () => document.querySelector(".agent-live-message")?.textContent?.includes("Hello"),
    null,
    { timeout: 3000 },
  );
  await shot(page, `advanced-hi-streaming-${theme}`);
  await page.waitForSelector(".agent-live-status", { state: "detached", timeout: 5000 });
  await page.waitForSelector(".agent-typing-row", { state: "detached", timeout: 1000 });
  const hiReply = await page.locator(".agent-msg-row.assistant .agent-markdown").last().innerText();
  if (!hiReply.includes("Hello from Decora Chat")) {
    throw new Error(`hi reply missing: ${hiReply}`);
  }
  await clear();
  await shot(page, `advanced-hi-reply-${theme}`);

  // Tool task: live status + clickable tool tag.
  await composer.fill("Check files for me");
  await composer.press("Enter");
  await page.waitForSelector(".agent-tool-tag", { timeout: 3000 });
  const toolTag = page.locator(".agent-tool-tag").filter({ hasText: "files_list" }).first();
  await toolTag.click();
  await page.waitForSelector(".agent-tool-detail", { timeout: 2000 });
  await shot(page, `advanced-tool-tag-${theme}`);
  await page.waitForSelector(".agent-tool-tag", { state: "detached", timeout: 6000 });
  const toolReply = await page.locator(".agent-msg-row.assistant .agent-markdown").last().innerText();
  if (!toolReply.includes("Files checked")) {
    throw new Error("tool task reply missing");
  }
  await shot(page, `advanced-tool-reply-${theme}`);

  // Slash command menu.
  await composer.fill("/");
  await page.waitForSelector(".agent-slash-menu", { timeout: 2000 });
  if ((await page.locator(".agent-slash-menu [role=menuitem]").count()) !== 4) {
    throw new Error("slash menu should show 4 commands");
  }
  await shot(page, `advanced-slash-${theme}`);
  await page.locator(".agent-slash-menu [role=menuitem]").filter({ hasText: "/clear" }).click();
  await page.waitForSelector(".agent-empty-state", { timeout: 3000 });

  // Auto-scroll pause + jump-to-bottom.
  await page.locator(".agent-history-item").filter({ hasText: "Queue worker fix" }).click();
  await page.waitForSelector(".agent-thread", { timeout: 4000 });
  await page.locator(".agent-conversation").evaluate((el) => {
    el.scrollTop = 0;
    el.dispatchEvent(new Event("scroll", { bubbles: true }));
  });
  await page.waitForSelector(".agent-jump-bottom", { timeout: 2000 });
  await shot(page, `advanced-jump-bottom-${theme}`);
  await page.locator(".agent-jump-bottom").click();
  await page.waitForSelector(".agent-jump-bottom", { state: "detached", timeout: 2000 });

  // Stop during thinking + queued next message sends after stop.
  await page.evaluate(() => {
    window.__agentHoldSend = true;
  });
  await composer.fill("Long running task");
  await composer.press("Enter");
  await page.waitForSelector(".agent-stop-btn", { timeout: 2000 });
  await composer.fill("Follow up after stop");
  await composer.press("Enter");
  await page.waitForSelector(".agent-queued-row", { timeout: 2000 });
  await shot(page, `advanced-stop-queued-${theme}`);
  await page.locator(".agent-stop-btn").click();
  await page.waitForSelector(".agent-queued-row", { state: "detached", timeout: 3000 });
  const stoppedCount = await page.locator(".agent-msg-row.assistant .agent-markdown").filter({ hasText: "Run stopped by owner" }).count();
  if (stoppedCount < 1) {
    throw new Error("stopped message missing");
  }
  await page.waitForFunction(
    () => [...document.querySelectorAll(".agent-msg-row.user")].some((row) => row.textContent?.includes("Follow up after stop")),
    null,
    { timeout: 5000 },
  );
  await page.waitForSelector(".agent-stop-btn", { state: "detached", timeout: 6000 });
  if ((await page.locator(".agent-stop-btn").count()) !== 0) {
    throw new Error("stop button did not return to ready after queued follow-up");
  }
  await clear();
  await shot(page, `advanced-stopped-${theme}`);

  // Esc also stops an in-flight request.
  await page.evaluate(() => {
    window.__agentHoldSend = true;
  });
  await composer.fill("Stop with escape");
  await composer.press("Enter");
  await page.waitForSelector(".agent-stop-btn", { timeout: 2000 });
  const stoppedBefore = await page.locator(".agent-msg-row.assistant .agent-markdown").filter({ hasText: "Run stopped by owner" }).count();
  await page.keyboard.press("Escape");
  await page.waitForFunction(
    (before) => document.querySelectorAll(".agent-msg-row.assistant .agent-markdown").length > before,
    stoppedBefore,
    { timeout: 4000 },
  );

  // Failure + retry.
  await page.evaluate(() => {
    window.__agentFailOnce = true;
  });
  await composer.fill("Trigger one failure");
  await composer.press("Enter");
  await page.waitForSelector(".agent-error-banner", { timeout: 3000 });
  await page.waitForSelector(".agent-error-banner button", { timeout: 2000 });
  await shot(page, `advanced-error-retry-${theme}`);
  await clear();
  await page.locator(".agent-error-banner").getByRole("button", { name: "Retry" }).click();
  await page.waitForSelector(".agent-error-banner", { state: "detached", timeout: 4000 });
  await page.waitForSelector(".agent-live-status", { state: "detached", timeout: 6000 });

  // Copy code block + rename/search chats + edit-and-resend.
  const codeButton = page.locator(".md-copy-code").first();
  if (await codeButton.count()) {
    await codeButton.click();
    await page.waitForSelector(".toast", { timeout: 3000 });
    const copied = await page.evaluate(() => window.runtime.ClipboardGetText());
    if (!copied) throw new Error("code copy produced empty clipboard");
    await clear();
  }
  const historyItem = page.locator(".agent-history-row").filter({ hasText: "Queue worker fix" }).first();
  await historyItem.hover();
  await historyItem.locator(".agent-history-actions button").first().click();
  await page.locator('input[aria-label="Rename chat"]').fill("Queue worker fix renamed");
  await page.getByRole("button", { name: "Save chat name" }).click();
  await page.waitForFunction(
    () => document.querySelector(".agent-history-list")?.textContent?.includes("Queue worker fix renamed"),
    null,
    { timeout: 3000 },
  );
  await page.getByLabel("Search chats").fill("renamed");
  await page.waitForFunction(
    () => document.querySelectorAll(".agent-history-item").length === 1,
    null,
    { timeout: 3000 },
  );
  await shot(page, `advanced-chat-search-${theme}`);
  await page.getByLabel("Search chats").fill("");
  await page.waitForFunction(
    () => document.querySelectorAll(".agent-history-item").length >= 8,
    null,
    { timeout: 3000 },
  );
  await page.locator(".agent-edit-msg-btn").last().click();
  await page.waitForSelector(".agent-editing-row", { timeout: 2000 });
  await composer.fill("Edited prompt for fresh answer");
  await composer.press("Enter");
  await page.waitForSelector(".agent-editing-row", { state: "detached", timeout: 5000 });
  await page.waitForSelector(".agent-live-status", { state: "detached", timeout: 6000 });
  const edited = await page.locator(".agent-msg-row.assistant .agent-markdown").last().innerText();
  if (!edited.includes("Edited answer")) {
    throw new Error(`edit-and-resend reply missing: ${edited}`);
  }
  await clear();
  await page.evaluate(() => {
    window.__simulateAgentEvents = false;
    window.__agentHoldSend = false;
    window.__agentCancelled = false;
  });
}

async function captureOverviewShots(page, theme) {
  const clear = async () => {
    try {
      await page.evaluate(() => document.querySelectorAll(".toast-close").forEach((b) => b.click()));
    } catch {}
    await page.waitForTimeout(120);
  };
  await page
    .locator(".service-row")
    .filter({ hasText: "root@203.0.113.10" })
    .getByRole("button", { name: "Connect" })
    .click();
  await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
  await page.waitForSelector(".srv-nginx-block", { timeout: 6000 });
  await page.waitForSelector(".srv-disk-button", { timeout: 6000 });
  await page.waitForTimeout(200);
  await shot(page, `overview-${theme}`);

  // Every Overview card must navigate to its module page.
  const sidebar = page.locator(".tab-host:not(.is-hidden) .service-sidebar");
  const returnOverview = async () => {
    await sidebar.getByRole("button", { name: "Overview", exact: true }).click();
    await page.waitForSelector(".srv-modules-panel", { timeout: 5000 });
    await page.waitForSelector(".srv-metric-button", { timeout: 5000 });
  };
  await page.waitForSelector(".srv-modules-panel", { timeout: 5000 });
  if ((await page.locator(".srv-module-card").count()) !== 15) {
    throw new Error(`expected 15 Overview module cards, got ${await page.locator(".srv-module-card").count()}`);
  }
  await page.locator(".srv-modules-panel").evaluate((el) => el.scrollIntoView({ block: "center" }));
  await page.waitForTimeout(180);
  await shot(page, `overview-modules-${theme}`);
  await page.locator(".srv-dash").evaluate((el) => {
    const scroll = el.closest(".content-scroll");
    if (scroll) scroll.scrollTop = 0;
  });
  await page.waitForTimeout(120);

  const serviceTargets = [
    ["Web server", ".wsp-prereq-chip"],
    ["Database", ".svc-subbar"],
    ["Docker", ".docker-tabs"],
    ["Firewall", ".fw-table tbody tr"],
  ];
  for (const [label, ready] of serviceTargets) {
    await page.getByRole("button", { name: `Open ${label}`, exact: true }).click();
    await page.waitForSelector(ready, { timeout: 6000 });
    await returnOverview();
  }
  if ((await page.locator(".srv-daemon-button").count()) !== 2) {
    throw new Error(`expected SSH and Cron overview daemon buttons, got ${await page.locator(".srv-daemon-button").count()}`);
  }
  await page.getByRole("button", { name: "Open SSH keys", exact: true }).click();
  await page.waitForSelector(".key-server-panel", { timeout: 6000 });
  await returnOverview();
  await page.getByRole("button", { name: "Open Cron jobs", exact: true }).click();
  await page.waitForSelector(".svc-subbar", { timeout: 6000 });
  await returnOverview();

  const moduleTargets = [
    ["Quick actions", ".qa-hero"],
    ["Terminal", ".terminal .xterm"],
    ["SSH keys", ".key-server-panel"],
    ["Files", ".fm-table tbody tr"],
    ["Docker", ".docker-tabs"],
    ["Web server", ".wsp-prereq-chip"],
    ["Deploy", ".dep-page .dep-project-grid"],
    ["Backups", ".server-backups-embedded .bkp-job-list"],
    ["Databases", ".svc-subbar"],
    ["Runtimes", ".svc-row"],
    ["PM2", ".pm2-table tbody tr"],
    ["Cron jobs", ".svc-subbar"],
    ["Processes", ".processes-table tbody tr"],
    ["Users", ".users-table tbody tr"],
    ["Firewall", ".fw-table tbody tr"],
  ];
  for (const [label, ready] of moduleTargets) {
    await page.getByRole("button", { name: `Open ${label} module`, exact: true }).click();
    await page.waitForSelector(ready, { timeout: 7000 });
    await returnOverview();
  }

  const openHealth = async (kind, text) => {
    await page.locator(".srv-metric-button").filter({ hasText: text }).click();
    await page.waitForSelector(".health-modal", { timeout: 5000 });
    await page.waitForSelector(".health-hero-number strong", { timeout: 5000 });
    await page.waitForTimeout(220);
    await shot(page, `overview-health-${kind}-${theme}`);
    await page.locator(".health-modal .modal-footer").getByRole("button", { name: "Close", exact: true }).click();
    await page.waitForSelector(".health-modal", { state: "detached", timeout: 3000 });
  };
  await openHealth("cpu", "CPU usage");
  await openHealth("memory", "Memory");
  await openHealth("swap", "Swap");

  await page.locator(".srv-panel-actions").getByRole("button", { name: "Root map" }).click();
  await page.waitForSelector(".storage-modal", { timeout: 5000 });
  await page.waitForSelector(".storage-map-seg", { timeout: 5000 });
  await page.locator(".storage-row-name.folder").filter({ hasText: /^var/ }).click();
  await page.waitForFunction(
    () => document.querySelector(".storage-crumb.current")?.textContent?.trim() === "var",
    null,
    { timeout: 4000 },
  );
  await page.waitForTimeout(220);
  await shot(page, `overview-storage-${theme}`);
  await page.locator(".storage-modal .modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForSelector(".storage-modal", { state: "detached", timeout: 3000 });

  await page.locator(".service-sidebar").getByRole("button", { name: "Quick actions", exact: true }).click();
  await page.waitForSelector(".qa-hero", { timeout: 5000 });
  await page
    .locator(".qa-row")
    .filter({ hasText: "Storage detail" })
    .getByRole("button", { name: "Open" })
    .click();
  await page.waitForSelector(".storage-map-seg", { timeout: 5000 });
  await page.waitForTimeout(220);
  await shot(page, `overview-quick-storage-${theme}`);
  await page.locator(".storage-modal .modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForSelector(".storage-modal", { state: "detached", timeout: 3000 });
  await clear();
}

async function captureDatabases(page, theme) {
  const clearToasts = async () => {
    try {
      await page.evaluate(() => {
        document.querySelectorAll(".toast-close").forEach((button) => button.click());
      });
    } catch {}
    await page.waitForTimeout(140);
  };
  const assertNoOverflow = async (label) => {
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth + 1,
    );
    if (overflow) throw new Error(`${label} has horizontal overflow`);
  };
  await page
    .locator(".service-row")
    .filter({ hasText: "root@203.0.113.10" })
    .getByRole("button", { name: "Connect" })
    .click();
  await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
  await page.locator(".service-sidebar").getByRole("button", { name: "Databases", exact: true }).click();
  await page.waitForSelector(".db-installer-grid", { timeout: 5000 });
  await page.waitForSelector(".db-installer-option", { timeout: 5000 });
  await page.waitForSelector(".ws-server", { timeout: 5000 });
  await page.waitForTimeout(350);

  const options = page.locator(".db-installer-option");
  if ((await options.count()) !== 6) {
    throw new Error(`expected 6 database installer options, got ${await options.count()}`);
  }
  const labels = await page.locator(".db-installer-main strong").allInnerTexts();
  for (const want of ["PostgreSQL", "MySQL", "MariaDB", "MongoDB", "Redis", "SQLite"]) {
    if (!labels.includes(want)) throw new Error(`database installer missing ${want}: ${labels}`);
  }
  const sqliteOption = options.filter({ hasText: "SQLite" });
  const sqliteText = await sqliteOption.innerText();
  if (!sqliteText.includes("Embedded") || !sqliteText.includes("no installer needed")) {
    throw new Error(`SQLite option missing embedded/no-installer copy: ${sqliteText}`);
  }
  if ((await sqliteOption.getByRole("button", { name: "Install", exact: true }).count()) !== 0) {
    throw new Error("SQLite should not offer an installer button");
  }
  if ((await sqliteOption.getByRole("button", { name: "Open", exact: true }).count()) !== 1) {
    throw new Error("SQLite option should offer Open");
  }
  const mysqlOption = options.nth(1);
  if ((await mysqlOption.getByRole("button", { name: "Install MySQL", exact: true }).count()) !== 1) {
    throw new Error("MySQL installer option missing Install MySQL");
  }
  const mariaOption = options.nth(2);
  if ((await mariaOption.getByRole("button", { name: "Install MariaDB", exact: true }).count()) !== 1) {
    throw new Error("MariaDB installer option missing Install MariaDB");
  }
  const mongoOption = options.nth(3);
  if ((await mongoOption.getByRole("button", { name: "Install MongoDB", exact: true }).count()) !== 1) {
    throw new Error("MongoDB installer option missing Install MongoDB");
  }
  const layout = await page.evaluate(() => {
    const grid = document.querySelector(".db-installer-grid");
    if (!grid) return null;
    const gridRect = grid.getBoundingClientRect();
    const cols = getComputedStyle(grid).gridTemplateColumns.split(" ").filter(Boolean).length;
    const cards = [...grid.querySelectorAll(".db-installer-option")];
    const clipped = cards.some((card) => {
      const rect = card.getBoundingClientRect();
      const overflow = card.scrollWidth > card.clientWidth + 1;
      const outside = rect.right > gridRect.right + 1 || rect.left < gridRect.left - 1;
      const textClip = [...card.querySelectorAll("strong, .db-installer-status, .db-installer-meta")].some(
        (node) => node.scrollWidth > node.clientWidth + 1,
      );
      return overflow || outside || textClip;
    });
    const rows = new Set(cards.map((card) => Math.round(card.getBoundingClientRect().top))).size;
    return { cols, rows, clipped };
  });
  if (!layout || layout.cols > 3 || layout.rows < 2 || layout.clipped) {
    throw new Error(`database installer strip layout issue: ${JSON.stringify(layout)}`);
  }
  await assertNoOverflow("Databases installers");
  await shot(page, `databases-installers-${theme}`);

  // SQLite tab: clearly embedded, no installer.
  await page.locator(".svc-subbar .segmented").getByRole("button", { name: "SQLite", exact: true }).click();
  await page.waitForSelector(".db-sqlite-panel", { timeout: 4000 });
  await page.waitForTimeout(250);
  const sqlitePanel = await page.locator(".db-sqlite-panel").innerText();
  if (!sqlitePanel.includes("SQLite") || !sqlitePanel.includes("Embedded database") || !sqlitePanel.includes("No installer needed")) {
    throw new Error(`SQLite panel missing embedded copy: ${sqlitePanel}`);
  }
  if ((await page.locator(".db-sqlite-panel").getByRole("button", { name: /^Install/ }).count()) !== 0) {
    throw new Error("SQLite panel should not show an installer button");
  }
  await shot(page, `databases-sqlite-${theme}`);

  // MySQL/MariaDB tab offers both installers.
  await page.locator(".svc-subbar .segmented").getByRole("button", { name: "MySQL / MariaDB", exact: true }).click();
  await page.waitForSelector(".db-install-choices", { timeout: 4000 });
  const choices = page.locator(".db-install-choices");
  if ((await choices.getByRole("button", { name: "Install MySQL", exact: true }).count()) !== 1) {
    throw new Error("MySQL/MariaDB empty state missing Install MySQL");
  }
  if ((await choices.getByRole("button", { name: "Install MariaDB", exact: true }).count()) !== 1) {
    throw new Error("MySQL/MariaDB empty state missing Install MariaDB");
  }
  await page.waitForTimeout(200);
  await shot(page, `databases-mysql-options-${theme}`);

  await choices.getByRole("button", { name: "Install MariaDB", exact: true }).click();
  await page.waitForSelector(".ws-server-name", { timeout: 5000 });
  await page.waitForFunction(
    () => document.querySelector(".ws-server-name")?.textContent === "MariaDB",
    null,
    { timeout: 5000 },
  );
  const installAction = await page.evaluate(() => window.__lastDatabaseAction || null);
  if (!installAction || installAction.engine !== "mysql" || installAction.action !== "install:mariadb") {
    throw new Error(`MariaDB install action mismatch: ${JSON.stringify(installAction)}`);
  }
  if (!(await options.nth(1).innerText()).includes("MariaDB installed on this server")) {
    throw new Error("MySQL option should show MariaDB conflict state");
  }
  await clearToasts();
  await page.waitForTimeout(250);
  await shot(page, `databases-mariadb-installed-${theme}`);

  // MongoDB installer option works too.
  await page.locator(".svc-subbar .segmented").getByRole("button", { name: "MongoDB", exact: true }).click();
  await page.waitForSelector(".db-install-choices", { timeout: 4000 });
  await page.locator(".db-install-choices").getByRole("button", { name: "Install MongoDB", exact: true }).click();
  await page.waitForFunction(
    () => document.querySelector(".ws-server-name")?.textContent === "MongoDB",
    null,
    { timeout: 5000 },
  );
  const mongoAction = await page.evaluate(() => window.__lastDatabaseAction || null);
  if (!mongoAction || mongoAction.engine !== "mongodb" || mongoAction.action !== "install:mongodb") {
    throw new Error(`MongoDB install action mismatch: ${JSON.stringify(mongoAction)}`);
  }
  await clearToasts();
  await page.locator(".svc-subbar .segmented").getByRole("button", { name: "PostgreSQL", exact: true }).click();
  await page.waitForSelector(".ws-server", { timeout: 4000 });
  await page.waitForTimeout(250);
  await shot(page, `databases-postgresql-${theme}`);
}

async function captureBackups(page, theme) {
  const clearToasts = async () => {
    try {
      await page.evaluate(() => {
        document.querySelectorAll(".toast-close").forEach((button) => button.click());
      });
    } catch {}
    await page.waitForTimeout(140);
  };
  const assertNoOverflow = async (label) => {
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth + 1,
    );
    if (overflow) throw new Error(`${label} has horizontal overflow`);
  };
  const openServerBackups = async (ready = ".server-backups-embedded .bkp-job-list", rowText = "root@203.0.113.10") => {
    await page
      .locator(".service-row")
      .filter({ hasText: rowText })
      .getByRole("button", { name: "Connect" })
      .click();
    const active = page.locator(".tab-host:not(.is-hidden)");
    await active.locator(".connection-pill.ok").waitFor({ timeout: 4000 });
    await active.locator(".service-sidebar").getByRole("button", { name: "Backups", exact: true }).click();
    await active.locator(ready).waitFor({ timeout: 5000 });
    if (ready.includes("bkp-job-list")) {
      await active.locator(".bkp-job-card").first().waitFor({ timeout: 5000 });
    }
    await page.waitForTimeout(350);
  };

  // Domains and standalone Backups must be gone from the service hub and Settings.
  if ((await page.locator(".service-hub-card").filter({ hasText: "Domains" }).count()) !== 0) {
    throw new Error("Domains service card is still visible on Home");
  }
  if ((await page.locator(".service-hub-card").filter({ hasText: "Backups" }).count()) !== 0) {
    throw new Error("Standalone Backups service card is still visible on Home");
  }
  await shot(page, `home-no-domains-backups-${theme}`);

  await page.locator(".topbar-actions").getByRole("button", { name: "Settings" }).click();
  const settingsNav = page.locator(".settings-nav");
  await settingsNav.waitFor({ timeout: 4000 });
  if ((await settingsNav.getByRole("button", { name: "Backups", exact: true }).count()) !== 0) {
    throw new Error("Duplicate Backups entry is still present in Settings");
  }
  if ((await settingsNav.getByRole("button", { name: "Backup", exact: true }).count()) !== 1) {
    throw new Error("Local Backup section missing from Settings");
  }
  await settingsNav.getByRole("button", { name: "Services", exact: true }).click();
  await page.waitForTimeout(250);
  if ((await page.locator(".service-settings-row").filter({ hasText: "Domains" }).count()) !== 0) {
    throw new Error("Domains toggle is still present in Settings → Services");
  }
  if ((await page.locator(".service-settings-row").filter({ hasText: "Backups" }).count()) !== 0) {
    throw new Error("Backups service toggle is still present in Settings → Services");
  }
  await shot(page, `settings-services-no-domains-backups-${theme}`);
  await page.keyboard.press("Escape");
  await page.waitForTimeout(250);

  // Each connected server has its own Backups list (demo-staging has 1 job).
  await openServerBackups(".server-backups-embedded .bkp-job-list", "deploy@203.0.113.11");
  if ((await page.locator(".server-backups-embedded .bkp-job-card").count()) !== 1) {
    throw new Error("demo-staging server Backups did not filter to its 1 job");
  }
  const stagingText = await page.locator(".bkp-job-list").innerText();
  if (!stagingText.includes("demo-staging DB dump") || stagingText.includes("PostgreSQL nightly")) {
    throw new Error(`demo-staging Backups isolation failed: ${stagingText}`);
  }
  await shot(page, `backups-staging-${theme}`);
  await page.locator('.tab[title="demo-staging"] .tab-close').click();
  await page.waitForSelector(".service-hub-card", { timeout: 5000 });
  await page.waitForTimeout(250);

  // Backups lives inside the connected server.
  await openServerBackups();
  if (await page.locator(".server-backups-embedded .bkp-hero").isVisible().catch(() => false)) {
    throw new Error("Embedded Backups still renders the standalone hero");
  }
  if ((await page.locator(".bkp-job-card").count()) !== 4) {
    throw new Error("Server Backups did not render all 4 jobs");
  }
  const jobsText = await page.locator(".bkp-job-list").innerText();
  for (const expected of [
    "Same server folder",
    "Local download",
    "S3 · decora-backups/production",
    "Google Drive",
  ]) {
    if (!jobsText.includes(expected)) {
      throw new Error(`Server Backups list missing destination "${expected}": ${jobsText}`);
    }
  }
  if ((await page.locator(".bkp-alert-banner.missed").count()) !== 1) {
    throw new Error("Missed-backup banner did not render");
  }
  if ((await page.locator(".bkp-alert-banner.danger").count()) !== 1) {
    throw new Error("Overdue/failed banner did not render");
  }
  await assertNoOverflow("Server Backups jobs");
  for (const selector of [".bkp-list-head", ".bkp-job-card"]) {
    const clipped = await page
      .locator(selector)
      .evaluateAll((els) => els.some((el) => el.scrollWidth > el.clientWidth + 1));
    if (clipped) throw new Error(`${selector} overflows horizontally`);
  }
  await shot(page, `backups-list-${theme}`);

  // Running state with progress near the Run now button.
  const pgCard = page.locator(".bkp-job-card").filter({ hasText: "PostgreSQL nightly" });
  await pgCard.getByRole("button", { name: "Run now" }).click();
  await pgCard.locator(".bkp-running-pill").waitFor({ timeout: 3000 });
  await page.waitForTimeout(220);
  await shot(page, `backups-running-${theme}`);
  await pgCard.locator(".bkp-running-pill").waitFor({ state: "detached", timeout: 7000 });
  await page.waitForTimeout(350);
  await clearToasts();

  // New job form with destination choices and keychain-only credential fields.
  await page.locator(".bkp-list-head").getByRole("button", { name: "New backup job" }).click();
  const formDialog = page.locator('[role="dialog"][aria-label="New backup job"]');
  await formDialog.waitFor({ timeout: 4000 });
  const lockedServer = await formDialog.getByLabel("Server", { exact: true }).inputValue();
  if (!lockedServer.includes("demo-server")) {
    throw new Error(`New backup job should be locked to the server, got "${lockedServer}"`);
  }
  await formDialog.getByLabel("Job name").fill("Database nightly");
  await formDialog.getByLabel("Saved database connection").selectOption("db-1");
  await formDialog.locator(".bkp-schedule-toggle").getByRole("button", { name: "Daily" }).click();
  await formDialog.locator(".modal-body").evaluate((el) => {
    el.scrollTop = 0;
  });
  await page.waitForTimeout(250);
  await shot(page, `backups-job-form-${theme}`);
  for (const label of ["Same server folder", "Local download", "S3", "Google Drive"]) {
    if ((await formDialog.locator(".bkp-storage-toggle").getByRole("button", { name: label }).count()) !== 1) {
      throw new Error(`Destination choice missing: ${label}`);
    }
  }
  await formDialog.locator(".bkp-storage-toggle").getByRole("button", { name: "S3", exact: true }).click();
  await formDialog.getByLabel("S3 endpoint URL").waitFor({ timeout: 3000 });
  await formDialog.getByLabel("S3 access key ID").fill("AKIA-TEST");
  await formDialog.getByLabel("S3 secret access key").fill("super-secret");
  await formDialog.locator(".bkp-form-section").last().scrollIntoViewIfNeeded();
  await page.waitForTimeout(150);
  await shot(page, `backups-job-form-s3-${theme}`);
  await formDialog.locator(".bkp-storage-toggle").getByRole("button", { name: "Google Drive", exact: true }).click();
  await formDialog.getByLabel("Google Drive folder ID").waitFor({ timeout: 3000 });
  await formDialog.locator(".bkp-form-section").last().scrollIntoViewIfNeeded();
  await page.waitForTimeout(150);
  await shot(page, `backups-job-form-drive-${theme}`);
  await formDialog.locator(".bkp-storage-toggle").getByRole("button", { name: "Local download", exact: true }).click();
  await formDialog.getByRole("button", { name: "Check source" }).click();
  await formDialog.locator(".bkp-source-result.ok").waitFor({ timeout: 3000 });
  await formDialog.locator(".bkp-source-result").scrollIntoViewIfNeeded();
  await page.waitForTimeout(150);
  await shot(page, `backups-job-form-source-${theme}`);
  await formDialog.locator(".modal-footer").getByRole("button", { name: "Cancel" }).click();
  await page.waitForTimeout(250);

  // History list, failed row and expanded success row.
  await page.locator(".bkp-list-head").getByRole("button", { name: "History", exact: true }).click();
  await page.waitForSelector(".server-backups-embedded .bkp-table", { timeout: 5000 });
  await page.waitForTimeout(350);
  if ((await page.locator(".bkp-row").count()) < 7) {
    throw new Error("Backup history did not render seeded runs");
  }
  await assertNoOverflow("Backup history");
  const tableClip = await page
    .locator(".bkp-table-wrap")
    .evaluate((el) => el.scrollWidth > el.clientWidth + 1);
  if (tableClip) throw new Error("Backup history table overflows horizontally");
  await shot(page, `backups-history-${theme}`);
  await page.locator(".bkp-row").filter({ hasText: "MySQL analytics" }).first().click();
  await page.waitForSelector(".bkp-detail-row");
  await page.waitForTimeout(200);
  const failedText = await page.locator(".bkp-detail-row").innerText();
  if (!failedText.includes("Database password was refused.") || !failedText.includes("Show details")) {
    throw new Error(`Failed detail missing error details: ${failedText}`);
  }
  await shot(page, `backups-history-failed-${theme}`);
  await page.locator(".bkp-row").filter({ hasText: "PostgreSQL nightly" }).first().click();
  await page.waitForTimeout(250);
  const detailText = await page.locator(".bkp-detail-row").innerText();
  if (!detailText.includes("Restore") || !detailText.includes("Test open")) {
    throw new Error(`Success detail missing actions: ${detailText}`);
  }
  await page.locator(".bkp-detail-actions").getByRole("button", { name: "Test open" }).click();
  await page.waitForSelector(".bkp-test-result.ok", { timeout: 3000 });
  await page.waitForTimeout(150);
  await shot(page, `backups-history-expanded-${theme}`);

  // Cloud-backed run shows destination and can be downloaded from history.
  await page.locator(".bkp-row").filter({ hasText: "Shop storage files" }).filter({ hasText: "Decora" }).first().click().catch(async () => {
    await page.locator(".bkp-row").filter({ hasText: "Shop storage files" }).first().click();
  });
  await page.waitForTimeout(250);
  const cloudText = await page.locator(".bkp-detail-row").innerText();
  if (!cloudText.toLowerCase().includes("destination") || !cloudText.includes("s3://decora-backups/production/")) {
    throw new Error(`Cloud destination detail missing: ${cloudText}`);
  }
  await page.locator(".bkp-detail-actions").getByRole("button", { name: "Download" }).click();
  const downloadToast = page.locator(".toast").filter({ hasText: "Downloaded to" }).first();
  await downloadToast.waitFor({ timeout: 3000 });
  await page.waitForTimeout(150);
  await shot(page, `backups-history-cloud-download-${theme}`);
  await clearToasts();
  await page.locator(".bkp-row").filter({ hasText: "PostgreSQL nightly" }).first().click();
  await page.waitForTimeout(250);

  // Restore dialog: production typed confirmation, progress, result.
  await page.locator(".bkp-detail-actions").getByRole("button", { name: "Restore" }).click();
  const restoreDialog = page.locator('[role="dialog"][aria-label="Restore backup"]');
  await restoreDialog.waitFor({ timeout: 4000 });
  await page.waitForTimeout(250);
  const productionToggle = restoreDialog.getByRole("checkbox", { name: "Production target" });
  if (!(await productionToggle.isChecked())) {
    const productionRow = restoreDialog.locator(".bkp-toggle-row").filter({ hasText: "Production target" });
    await productionRow.scrollIntoViewIfNeeded();
    await productionRow.locator("label.switch").click();
    await page.waitForTimeout(150);
  }
  const startBtn = restoreDialog.locator(".modal-footer").getByRole("button", { name: "Restore backup" });
  if (!(await startBtn.isDisabled())) {
    throw new Error("Restore should wait for the typed production confirmation");
  }
  await restoreDialog.locator(".bkp-confirm-field input").fill("decora");
  await page.waitForTimeout(150);
  if (await startBtn.isDisabled()) throw new Error("Restore button stayed disabled after typing the name");
  await shot(page, `backups-restore-confirm-${theme}`);
  await startBtn.click();
  await restoreDialog.locator(".bkp-restore-status.running").waitFor({ timeout: 3000 });
  await page.waitForTimeout(150);
  await shot(page, `backups-restore-running-${theme}`);
  await restoreDialog.locator(".bkp-restore-status.ok").waitFor({ timeout: 7000 });
  await page.waitForTimeout(200);
  await shot(page, `backups-restore-result-${theme}`);
  await restoreDialog.locator(".modal-footer").getByRole("button", { name: "Close" }).click();
  await page.waitForTimeout(500);
  await clearToasts();

  // Restores tab, then back to jobs via the embedded subbar.
  await page.getByRole("tab", { name: /Restores/ }).click();
  await page.waitForTimeout(300);
  if ((await page.locator(".bkp-row").count()) !== 1) {
    throw new Error("Restore history row missing after restore");
  }
  await shot(page, `backups-restores-${theme}`);
  await page.locator(".server-backups-bar").getByRole("button", { name: "Jobs", exact: true }).click();
  await page.waitForSelector(".server-backups-embedded .bkp-job-list", { timeout: 5000 });
  await page.waitForTimeout(250);

  // Retention clean dialog preview.
  const filesCard = page.locator(".bkp-job-card").filter({ hasText: "Shop storage files" });
  await filesCard.getByRole("button", { name: "Clean now" }).click();
  const retentionDialog = page.locator('[role="dialog"][aria-label^="Clean old backups"]');
  await retentionDialog.waitFor({ timeout: 4000 });
  await retentionDialog.locator(".bkp-retention-row").first().waitFor({ timeout: 4000 });
  if ((await retentionDialog.locator(".bkp-retention-row").count()) !== 1) {
    throw new Error("Retention preview did not list the one surplus file");
  }
  await page.waitForTimeout(150);
  await shot(page, `backups-retention-${theme}`);
  await retentionDialog.locator(".modal-footer").getByRole("button", { name: "Cancel" }).click();
  await page.waitForTimeout(200);

  // Empty state inside the server.
  await page.evaluate(() => {
    try {
      localStorage.setItem("__backupsEmpty", "1");
    } catch {}
  });
  await page.reload({ waitUntil: "networkidle" });
  await page.waitForSelector(".topbar", { timeout: 6000 });
  await page.waitForTimeout(300);
  await openServerBackups(".server-backups-embedded .bkp-empty-card");
  await page.waitForTimeout(200);
  const emptyText = await page.locator(".server-backups-embedded .bkp-empty-card").innerText();
  if (!emptyText.includes("Add your first backup job")) {
    throw new Error(`Backups empty state missing action: ${emptyText}`);
  }
  await shot(page, `backups-empty-${theme}`);
  await page.evaluate(() => {
    try {
      localStorage.removeItem("__backupsEmpty");
    } catch {}
  });
}

async function captureDocs(page, theme) {
  const clearToasts = async () => {
    try {
      await page.evaluate(() => {
        document.querySelectorAll(".toast-close").forEach((button) => button.click());
      });
    } catch {}
    await page.waitForTimeout(120);
  };
  const capture = async (name) => {
    await clearToasts();
    await page.waitForTimeout(220);
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth + 1,
    );
    if (overflow) throw new Error(`Docs page ${name} has horizontal overflow`);
    await shot(page, `${name}-${theme}`);
  };
  const openSection = async (label, ready) => {
    await page.locator(".service-sidebar").getByRole("button", { name: label, exact: true }).click();
    if (ready) await page.waitForSelector(ready, { timeout: 6000 });
    await page.waitForTimeout(350);
  };
  const home = async () => {
    await page.locator(".topbar-grid").click();
    await page.waitForSelector(".service-hub-card", { timeout: 5000 });
    await page.waitForTimeout(300);
  };

  await capture("home");

  await page
    .locator(".service-row")
    .filter({ hasText: "root@203.0.113.10" })
    .getByRole("button", { name: "Connect" })
    .click();
  await page.waitForSelector(".connection-pill.ok", { timeout: 4000 });
  await page.waitForSelector(".srv-dash", { timeout: 5000 });
  await page.waitForTimeout(450);
  if (await page.locator(".service-shell.is-sidebar-collapsed").count()) {
    await page.getByRole("button", { name: "Toggle sidebar", exact: true }).click();
    await page.waitForTimeout(220);
  }
  if (theme === "dark") await capture("server-overview");

  await openSection("Quick actions", ".qa-hero");
  if (theme === "dark") await capture("quick-actions");

  await openSection("Terminal", ".terminal .xterm");
  await page.waitForTimeout(300);
  const docsXterm = page.locator(".terminal-pane.active .xterm");
  await docsXterm.click();
  for (const command of ["hostname", "uptime", "df -h", "docker ps"]) {
    await page.keyboard.type(command);
    await page.keyboard.press("Enter");
    await page.waitForTimeout(140);
  }
  await page.waitForTimeout(350);
  if (theme === "dark") await capture("terminal");

  await openSection("Files", ".fm-table tbody tr");
  await page.locator(".fm-crumbs").dblclick();
  const remotePath = page.getByLabel("Remote path");
  await remotePath.fill("/root/Documents");
  await remotePath.press("Enter");
  await page.waitForSelector(".fm-row", { timeout: 4000 });
  await page.waitForTimeout(300);
  if (theme === "dark") await capture("files-sftp");

  await openSection("Docker", ".docker-tabs");
  if (theme === "dark") await capture("docker");

  await page.evaluate(() => {
    window.__webGunicornInstalled = true;
  });
  await openSection("Web server", ".wsp-prereq-chip");
  await page.waitForSelector(".wsp-server-card", { timeout: 5000 });
  await page.waitForTimeout(300);
  if (theme === "dark") await capture("web-server");

  await openSection("Deploy", ".dep-page .dep-project-grid");
  await page.waitForTimeout(250);
  await page.locator(".dep-header .dep-primary-btn").click();
  await page.waitForSelector(".dep-source-grid", { timeout: 5000 });
  await page.getByRole("button", { name: /GitHub repository/ }).click();
  await page.getByLabel("GitHub repository").fill("demo-org/decora-shop");
  await page.getByRole("button", { name: "Read repository" }).click();
  await page.waitForSelector(".dep-detected-tag", { timeout: 5000 });
  await page.locator(".dep-footer-right").getByRole("button", { name: "Next" }).click();
  await page.waitForSelector(".dep-stack-grid", { timeout: 5000 });
  await page.waitForTimeout(250);
  if (theme === "dark") await capture("deploy");

  await openSection("Databases", ".svc-subbar");
  await page.waitForSelector(".ws-loading", { state: "detached" }).catch(() => undefined);
  await page.waitForTimeout(300);
  if (theme === "dark") await capture("databases");

  await openSection("Cron jobs", ".svc-row");
  await page.waitForTimeout(250);
  if (theme === "dark") await capture("cron");

  await openSection("Backups", ".server-backups-embedded .bkp-job-list");
  await page.waitForSelector(".bkp-job-card", { timeout: 5000 });
  await page.waitForTimeout(250);
  if (theme === "dark") await capture("backups");

  if (theme === "dark") {
    await clearToasts();
    await page.locator(".topbar-actions").getByRole("button", { name: "Settings" }).click();
    await page.waitForSelector(".settings-nav", { timeout: 4000 });
    await page.locator(".settings-nav").getByRole("button", { name: "General", exact: true }).click();
    await page.waitForTimeout(300);
    await shot(page, `settings-${theme}`);
    await page.keyboard.press("Escape");
    await page.waitForTimeout(250);
  }

  await home();
  await page.locator(".service-hub-card").filter({ hasText: "Notes" }).click();
  await page.waitForSelector(".notes-shell", { timeout: 5000 });
  await page.waitForTimeout(300);
  const expandFolder = async (label) => {
    const row = page.locator(".notes-tree-row.folder").filter({ hasText: label }).first();
    const chevron = row.locator(".notes-tree-chevron");
    if ((await chevron.getAttribute("aria-label")) === "Expand folder") await chevron.click();
    await page.waitForTimeout(180);
  };
  await expandFolder("Work");
  await expandFolder("Projects");
  await page
    .locator(".notes-tree-row.page")
    .filter({ hasText: "Runbook — demo-server" })
    .first()
    .click();
  await page.waitForSelector(".note-textarea", { timeout: 4000 });
  await page.locator(".note-editor-head .segmented").getByRole("button", { name: "Preview" }).click();
  await page.waitForSelector(".note-preview h1", { timeout: 3000 });
  await page.waitForTimeout(300);
  if (theme === "dark") await capture("notes");
}

async function run(theme) {
  const context = await browser.newContext({
    viewport: { width: VIEW_W, height: VIEW_H },
    deviceScaleFactor: 1,
    colorScheme: theme,
  });
  const page = await context.newPage();
  const errors = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  page.on("console", (m) => {
    if (m.type() === "error") errors.push(m.text());
  });
  await page.addInitScript(mockBackend, { theme, brandName: BRAND_NAME, edition: EDITION });
  await page.goto(`http://127.0.0.1:${PORT}/`, { waitUntil: "networkidle" });
  await page.waitForSelector(".topbar", { timeout: 8000 });
  await page.waitForTimeout(300);
  const pageTitle = await page.title();
  if (pageTitle !== "Decora") {
    console.log(`[${theme}] unexpected page title: ${pageTitle}`);
  }

  if (DOCS_SHOTS) {
    await captureDocs(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (PYTHON_SHOTS) {
    await capturePythonShots(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (DEPLOY_SHOTS) {
    await captureDeploy(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (DOCKER_SHOTS) {
    await captureDocker(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (RUNTIMES_SHOTS) {
    await captureRuntimes(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (CRON_SHOTS) {
    await captureCron(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (PROCESSES_SHOTS) {
    await captureProcesses(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (USERS_SHOTS) {
    await captureUsers(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (FIREWALL_SHOTS) {
    await captureFirewall(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (DESIGN_SHOTS) {
    await captureDesign(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (DATABASES_FIX_SHOTS) {
    await captureDatabasesFix(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (NOTES_FIX_SHOTS) {
    await captureNotesFix(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (CHAT_ADVANCED_SHOTS) {
    await captureChatAdvanced(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (OVERVIEW_SHOTS) {
    await captureOverviewShots(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (AGENT_SHOTS) {
    await captureAgent(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (DATABASES_SHOTS) {
    await captureDatabases(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  if (BACKUPS_SHOTS) {
    await captureBackups(page, theme);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }

  await shot(page, `home-${theme}`);
  if (RENAME_SHOTS) {
    await page.locator(".topbar-actions").getByRole("button", { name: "Settings" }).click();
    await page.getByRole("button", { name: "Services", exact: true }).click();
    await page.waitForTimeout(300);
    await shot(page, `settings-services-${theme}`);
    await page.locator(".settings-nav").getByRole("button", { name: "General" }).click();
    await page.waitForTimeout(250);
    await page.locator(".settings-content").evaluate((el) => {
      const label = [...el.querySelectorAll(".setting-label")].find(
        (node) => node.textContent === "About",
      );
      if (label) label.scrollIntoView({ block: "start" });
    });
    await page.waitForTimeout(250);
    await shot(page, `settings-about-${theme}`);
    if (errors.length) {
      console.log(`[${theme}] console errors:`, errors.slice(0, 8));
    }
    await context.close();
    return;
  }
  const serverFilterBox = await page.locator("#home-servers .filter-search").boundingBox();
  const addServerBox = await page.getByRole("button", { name: "Add server" }).boundingBox();
  if (
    !serverFilterBox ||
    !addServerBox ||
    Math.abs(serverFilterBox.y + serverFilterBox.height / 2 - (addServerBox.y + addServerBox.height / 2)) > 6
  ) {
    throw new Error("Add server is not on the Servers heading row");
  }
  const databaseTitleBox = await page.locator("#home-databases .home-section-title").boundingBox();
  const addDatabaseBox = await page.getByRole("button", { name: "Add database" }).boundingBox();
  if (
    !databaseTitleBox ||
    !addDatabaseBox ||
    Math.abs(databaseTitleBox.y - addDatabaseBox.y) > 12
  ) {
    throw new Error("Add database is not on the Databases heading row");
  }
  const overflowX = await page.evaluate(
    () => document.documentElement.scrollWidth > window.innerWidth + 1,
  );
  if (overflowX) {
    throw new Error("Home has horizontal overflow");
  }
  await page
    .locator(".topbar-actions")
    .screenshot({ path: join(OUT, `topbar-actions-${theme}.png`) });
  if ((await page.getByRole("button", { name: "Upgrade", exact: true }).count()) > 0) {
    throw new Error("Upgrade button should be removed from the header");
  }
  if (STOP_AFTER_HOME) {
    await context.close();
    return;
  }

  // Create a throwaway server through the UI, verify row/button affordances,
  // cancel once, then delete it for real. Existing mock servers stay intact.
  await page.getByRole("button", { name: "Add server" }).click();
  await page.waitForTimeout(200);
  {
    const form = page.locator("#server-form");
    await form.getByLabel("Name", { exact: true }).fill("DELETE-TEST");
    await form.getByLabel("Group", { exact: true }).fill("Test");
    await form.getByLabel("Host", { exact: true }).fill("127.0.0.1");
    await form.getByLabel("Username", { exact: true }).fill("test");
    await page.locator(".modal-footer").getByRole("button", { name: "Add server" }).click();
  }
  const throwaway = page.locator(".service-row").filter({ hasText: "DELETE-TEST" });
  await throwaway.waitFor({ state: "visible", timeout: 5000 });
  await throwaway.scrollIntoViewIfNeeded();
  await throwaway.screenshot({ path: join(OUT, `server-row-rest-${theme}.png`) });
  await throwaway.getByRole("button", { name: "Connect", exact: true }).hover();
  await page.waitForTimeout(200);
  await throwaway.screenshot({ path: join(OUT, `server-row-connect-hover-${theme}.png`) });
  await throwaway.getByRole("button", { name: "Delete DELETE-TEST" }).hover();
  await page.waitForTimeout(200);
  await throwaway.screenshot({ path: join(OUT, `server-row-delete-hover-${theme}.png`) });

  await throwaway.getByRole("button", { name: "Delete DELETE-TEST" }).click();
  await page.waitForTimeout(300);
  await shot(page, `server-delete-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel" }).click();
  await page.waitForTimeout(300);
  if ((await page.locator(".service-row").filter({ hasText: "DELETE-TEST" }).count()) !== 1) {
    throw new Error("Cancel removed the server row");
  }

  await throwaway.getByRole("button", { name: "Delete DELETE-TEST" }).click();
  await page.waitForTimeout(300);
  await page.locator(".modal-footer").getByRole("button", { name: "Delete server" }).click();
  await page.waitForTimeout(600);
  await shot(page, `server-list-after-delete-${theme}`);
  if ((await page.locator(".service-row").filter({ hasText: "DELETE-TEST" }).count()) !== 0) {
    throw new Error("Server row still present after delete");
  }
  const deleteToast = page.locator(".toast-close").first();
  if (await deleteToast.count()) {
    await deleteToast.click();
    await page.waitForTimeout(200);
  }

  // Same delete contract for a throwaway database.
  await page.locator(".scroll-page").evaluate((el) => {
    el.scrollTop = 0;
  });
  await page.getByRole("button", { name: "Add database" }).click();
  await page.waitForTimeout(400);
  {
    const form = page.locator("#database-form");
    await form.getByLabel("Name", { exact: true }).fill("DELETE-DB-TEST");
    await form.locator("select").first().selectOption("sqlite");
    await form.getByLabel("Database file path", { exact: true }).fill("/tmp/delete-test.db");
    await page.locator(".modal-footer").getByRole("button", { name: "Add database" }).click();
  }
  const throwawayDb = page.locator(".service-row").filter({ hasText: "DELETE-DB-TEST" });
  await throwawayDb.waitFor({ state: "visible", timeout: 5000 });
  await throwawayDb.getByRole("button", { name: "Delete DELETE-DB-TEST" }).click();
  await page.waitForTimeout(300);
  await shot(page, `database-delete-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Delete database" }).click();
  await page.waitForTimeout(600);
  if ((await page.locator(".service-row").filter({ hasText: "DELETE-DB-TEST" }).count()) !== 0) {
    throw new Error("Database row still present after delete");
  }
  await page.locator(".scroll-page").evaluate((el) => {
    el.scrollTop = 0;
  });
  const dbToast = page.locator(".toast-close").first();
  if (await dbToast.count()) {
    await dbToast.click();
    await page.waitForTimeout(200);
  }

  // Service toggles: Home only shows enabled services; Finance must remain on.
  await page.locator(".topbar-actions").getByRole("button", { name: "Settings" }).click();
  await page.getByRole("button", { name: "Services", exact: true }).click();
  await page.waitForTimeout(300);
  await shot(page, `settings-services-${theme}`);
  for (const label of ["Servers", "Databases", "Notes"]) {
    await page
      .locator(".service-settings-row")
      .filter({ hasText: label })
      .locator(".switch span")
      .click();
    await page.waitForTimeout(200);
  }
  await shot(page, `settings-services-finance-only-${theme}`);
  if (!(await page.getByRole("checkbox", { name: "Enable Finance" }).isDisabled())) {
    throw new Error("Finance toggle should be disabled when it is the last service");
  }
  await page.keyboard.press("Escape");
  await page.waitForTimeout(300);
  await shot(page, `home-finance-only-${theme}`);
  const financeTabs = await page.getByRole("tab", { name: "Finance", exact: true }).count();
  if (financeTabs !== 0) {
    throw new Error("Finance tab should not exist before it is opened");
  }
  await page.locator(".topbar-actions").getByRole("button", { name: "Settings" }).click();
  await page.getByRole("button", { name: "Services", exact: true }).click();
  for (const label of ["Servers", "Databases", "Notes"]) {
    await page
      .locator(".service-settings-row")
      .filter({ hasText: label })
      .locator(".switch span")
      .click();
    await page.waitForTimeout(200);
  }
  await page.keyboard.press("Escape");
  await page.waitForTimeout(300);
  await shot(page, `home-all-enabled-${theme}`);
  await page.getByRole("button", { name: "Toggle Servers" }).click();
  await page.waitForTimeout(250);
  await shot(page, `home-servers-collapsed-${theme}`);
  await page.getByRole("button", { name: "Toggle Servers" }).click();
  await page.waitForTimeout(200);
  await page
    .locator(".topbar-actions")
    .screenshot({ path: join(OUT, `topbar-saved-${theme}.png`) });

  // Recovery UI: an uncaught runtime error should never blank the app.
  await page.evaluate(() => {
    window.dispatchEvent(
      new ErrorEvent("error", {
        message: "Simulated page crash",
        error: new Error("Simulated page crash"),
      }),
    );
  });
  await page.waitForTimeout(350);
  await shot(page, `recovery-${theme}`);
  const dismissRecovery = page.getByRole("button", { name: "Dismiss" });
  if (await dismissRecovery.count()) {
    await dismissRecovery.click();
    await page.waitForTimeout(250);
  }

  await page.getByRole("button", { name: "Add server" }).click();
  await page.waitForTimeout(200);
  await shot(page, `add-server-${theme}`);
  await page.locator("label").filter({ hasText: "Authentication" }).locator("select").selectOption("agent");
  await page.waitForTimeout(150);
  await shot(page, `server-auth-agent-${theme}`);
  await page.keyboard.press("Escape");

  await page.getByRole("button", { name: "Add database" }).click();
  await page.waitForTimeout(200);
  await shot(page, `add-database-${theme}`);
  await page.keyboard.press("Escape");

  const homeTab = async () => {
    await page.locator(".topbar-grid").click();
    await page.waitForTimeout(150);
  };

  await page
    .locator(".service-row")
    .filter({ hasText: "root@203.0.113.10" })
    .getByRole("button", { name: "Connect" })
    .click();
  await page.waitForTimeout(250);
  await page.waitForSelector(".connection-pill.ok", { timeout: 2000 });
  const connectionText = (await page.locator(".connection-pill").first().textContent()) ?? "";
  if (!connectionText.includes("Connected")) {
    throw new Error(`server connection pill did not report connected: ${connectionText}`);
  }
  if ((await page.locator(".service-card").count()) !== 4) {
    throw new Error("server overview did not render the four service cards");
  }
  const cpuText = (await page.locator(".metric").first().textContent()) ?? "";
  if (!cpuText.includes("%")) {
    throw new Error(`server overview CPU card is missing a percentage: ${cpuText}`);
  }
  await page.waitForSelector(".srv-nginx-block", { timeout: 6000 });
  const nginxCardText = await page.locator(".srv-nginx-block").innerText();
  if (!nginxCardText.includes("80") || !nginxCardText.includes("443") || !/process/i.test(nginxCardText)) {
    throw new Error(`Web Server overview card is missing nginx ports/processes: ${nginxCardText}`);
  }
  await shot(page, `server-tab-${theme}`);

  const serverNav = page.locator(".service-sidebar");
  const terminalState = () =>
    page.evaluate(() => {
      const sessions = [...window.__terminalSessions.values()];
      const session = sessions[sessions.length - 1];
      return session
        ? { user: session.user, host: session.host, cwd: session.cwd, line: session.line }
        : null;
    });

  const clearToasts = async () => {
    await page.evaluate(() => {
      document.querySelectorAll(".toast-close").forEach((button) => button.click());
    });
    await page.waitForTimeout(300);
  };

  // Overview detail flows: Quick Actions storage view, clickable Web Server
  // card, storage root-map drilldown + guarded delete, and live health dialogs.
  await serverNav.getByRole("button", { name: "Quick actions", exact: true }).click();
  await page.waitForSelector(".qa-hero", { timeout: 5000 });
  if (!(await page.locator(".qa-row").filter({ hasText: "Storage detail" }).count())) {
    throw new Error("Quick Actions storage detail row missing");
  }
  await page
    .locator(".qa-row")
    .filter({ hasText: "Storage detail" })
    .getByRole("button", { name: "Open" })
    .click();
  await page.waitForSelector(".storage-modal", { timeout: 5000 });
  await page.waitForSelector(".storage-map-seg", { timeout: 5000 });
  await shot(page, `quick-storage-detail-${theme}`);
  const qaStorageText = await page.locator(".storage-dialog").innerText();
  if (!qaStorageText.includes("var") || !qaStorageText.includes("Logs")) {
    throw new Error(`Quick Actions storage detail did not show the root map with sizes and reasons: ${qaStorageText.slice(0, 500)}`);
  }
  await page.locator(".storage-modal .modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForSelector(".storage-modal", { state: "detached", timeout: 3000 });

  await serverNav.getByRole("button", { name: "Overview", exact: true }).click();
  await page.waitForSelector(".srv-dash", { timeout: 5000 });
  await page.waitForSelector(".srv-service-button", { timeout: 5000 });
  await page.getByRole("button", { name: "Open Web server", exact: true }).click();
  await page.waitForSelector(".wsp-prereq-chip", { timeout: 5000 });
  await serverNav.getByRole("button", { name: "Overview", exact: true }).click();
  await page.waitForSelector(".srv-dash", { timeout: 5000 });
  await page.waitForSelector(".srv-disk-button", { timeout: 5000 });

  // Storage root map drilldown, selection and deletion.
  await page.locator(".srv-disk-button").first().click();
  await page.waitForSelector(".storage-modal", { timeout: 5000 });
  await page.waitForSelector(".storage-map-seg", { timeout: 5000 });
  if ((await page.locator(".storage-row").count()) < 4) {
    throw new Error("storage root map did not list entries");
  }
  const rootStorageText = (await page.locator(".storage-dialog").innerText()).toLowerCase();
  for (const expected of ["root map", "var", "logs", "system configuration", "protected"]) {
    if (!rootStorageText.includes(expected)) {
      throw new Error(`storage root map missing ${expected}`);
    }
  }
  const protectedRow = page.locator(".storage-row").filter({ hasText: "usr" }).first();
  if (!(await protectedRow.locator('input[type="checkbox"]').isDisabled())) {
    throw new Error("protected system entry should not be selectable for deletion");
  }
  await shot(page, `storage-map-root-${theme}`);

  await page.locator(".storage-row-name.folder").filter({ hasText: /^var/ }).click();
  await page.waitForFunction(
    () => document.querySelector(".storage-crumb.current")?.textContent?.trim() === "var",
    null,
    { timeout: 4000 },
  );
  await page.waitForTimeout(250);
  await shot(page, `storage-map-var-${theme}`);
  await page.locator(".storage-row-name.folder").filter({ hasText: /^log/ }).click();
  await page.waitForFunction(
    () => document.querySelector(".storage-crumb.current")?.textContent?.trim() === "log",
    null,
    { timeout: 4000 },
  );
  await page.waitForTimeout(250);
  const oldLogRow = page.locator(".storage-row").filter({ hasText: "old.log" });
  await oldLogRow.locator('input[type="checkbox"]').check();
  if (!(await page.locator(".storage-selected-count").innerText()).includes("1 selected")) {
    throw new Error("storage selection count did not update");
  }
  await shot(page, `storage-selected-${theme}`);
  await page.getByRole("button", { name: "Delete selected" }).click();
  await page.waitForSelector(".storage-confirm", { timeout: 3000 });
  const confirmText = await page.locator(".storage-confirm").innerText();
  if (!confirmText.includes("Permanently delete") || !confirmText.includes("/var/log/old.log")) {
    throw new Error(`storage delete confirmation missing paths: ${confirmText}`);
  }
  await shot(page, `storage-confirm-${theme}`);
  await page.getByRole("button", { name: "Delete permanently" }).click();
  await page.waitForSelector(".toast", { timeout: 4000 });
  await page.waitForFunction(
    () => ![...document.querySelectorAll(".storage-row")].some((row) => row.textContent?.includes("old.log")),
    null,
    { timeout: 5000 },
  );
  const storageDeletePayload = await page.evaluate(() => window.__lastStorageDelete);
  if (
    !storageDeletePayload ||
    storageDeletePayload.mount !== "/" ||
    storageDeletePayload.paths.length !== 1 ||
    storageDeletePayload.paths[0] !== "/var/log/old.log"
  ) {
    throw new Error(`storage delete payload mismatch: ${JSON.stringify(storageDeletePayload)}`);
  }
  await clearToasts();
  await shot(page, `storage-after-delete-${theme}`);
  await page.locator(".storage-modal .modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForSelector(".storage-modal", { state: "detached", timeout: 3000 });

  // Live CPU health dialog: polling changes the displayed value.
  await page.locator(".srv-metric-button").filter({ hasText: "CPU usage" }).click();
  await page.waitForSelector(".health-modal", { timeout: 5000 });
  await page.waitForSelector(".health-hero-number strong", { timeout: 5000 });
  if (!(await page.locator(".health-modal").innerText()).includes("CPU health — live")) {
    throw new Error("live CPU health dialog title missing");
  }
  if (!(await page.locator(".health-live-pill").innerText()).toLowerCase().includes("live")) {
    throw new Error("live health indicator missing");
  }
  const cpuFirst = await page.locator(".health-hero-number strong").innerText();
  await page.waitForFunction(() => (window.__healthCalls || 0) >= 2, null, { timeout: 6000 });
  await page.waitForFunction(
    (previous) => document.querySelector(".health-hero-number strong")?.textContent !== previous,
    cpuFirst,
    { timeout: 4000 },
  );
  if ((await page.locator(".health-spark-line").count()) !== 1) {
    throw new Error("live health trend line missing");
  }
  if (!(await page.locator(".health-process-table").innerText()).includes("nginx")) {
    throw new Error("CPU health dialog missing top processes");
  }
  if (!(await page.locator(".health-live-row").innerText()).includes("2 samples")) {
    throw new Error("live health dialog did not show multiple samples");
  }
  await shot(page, `health-cpu-live-${theme}`);
  await page.locator(".health-modal .modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForSelector(".health-modal", { state: "detached", timeout: 3000 });

  await page.locator(".srv-metric-button").filter({ hasText: "Memory" }).click();
  await page.waitForSelector(".health-modal", { timeout: 5000 });
  await page.waitForSelector(".health-hero-number strong", { timeout: 5000 });
  if (!(await page.locator(".health-modal").innerText()).includes("Memory health — live")) {
    throw new Error("live Memory health dialog title missing");
  }
  if (!(await page.locator(".health-process-table").innerText()).includes("php")) {
    throw new Error("memory health dialog missing top memory processes");
  }
  await shot(page, `health-memory-live-${theme}`);
  await page.locator(".health-modal .modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForSelector(".health-modal", { state: "detached", timeout: 3000 });

  await page.locator(".srv-metric-button").filter({ hasText: "Swap" }).click();
  await page.waitForSelector(".health-modal", { timeout: 5000 });
  await page.waitForSelector(".health-hero-number strong", { timeout: 5000 });
  const swapText = (await page.locator(".health-modal").innerText()).toLowerCase();
  if (!swapText.includes("swap health — live") || !swapText.includes("swappiness")) {
    throw new Error("live Swap health dialog missing title or swappiness detail");
  }
  await shot(page, `health-swap-live-${theme}`);
  await page.locator(".health-modal .modal-footer").getByRole("button", { name: "Close", exact: true }).click();
  await page.waitForSelector(".health-modal", { state: "detached", timeout: 3000 });

  // SSH keys manager: list, create, import, detail, reveal gate, delete,
  // install flow, plus the animated sidebar collapse.
  await serverNav.getByRole("button", { name: "SSH keys" }).click();
  await page.waitForTimeout(350);
  await shot(page, `ssh-keys-list-${theme}`);
  await page.locator(".key-server-panel").scrollIntoViewIfNeeded();
  await page.waitForTimeout(250);
  await shot(page, `ssh-keys-server-source-${theme}`);
  if ((await page.locator(".key-server-list .key-server-row").count()) === 0) {
    throw new Error("SSH keys were not discovered from the saved source folder");
  }
  const sourceUserInput = page.locator(".key-source-form").getByLabel("Server user");
  const sourceFolderInput = page.locator(".key-source-form").getByLabel("SSH folder on server");
  const sourceScan = async () => {
    await page.locator(".key-source-actions").getByRole("button", { name: "Scan", exact: true }).click();
    await page.waitForTimeout(350);
  };
  await sourceUserInput.fill("root");
  await sourceFolderInput.fill("/root/.ssh");
  await sourceScan();
  if (!(await page.locator(".key-local-empty").innerText()).includes("/root/.ssh")) {
    throw new Error("SSH folder scan did not show the empty state for /root/.ssh");
  }
  await shot(page, `ssh-keys-folder-empty-${theme}`);
  await sourceUserInput.fill("deploy");
  await sourceFolderInput.fill("/home/deploy/.ssh");
  await page.locator(".key-source-actions").getByRole("button", { name: "Save folder", exact: true }).click();
  await page.waitForTimeout(450);
  const savedSource = await page.evaluate(() => window.__lastSshSource || null);
  if (!savedSource || savedSource.username !== "deploy" || savedSource.folder !== "/home/deploy/.ssh") {
    throw new Error(`SSH folder save did not persist the user folder: ${JSON.stringify(savedSource)}`);
  }
  const scannedSource = await page.evaluate(() => window.__lastSshScan || null);
  if (!scannedSource || scannedSource.folder !== "/home/deploy/.ssh") {
    throw new Error(`SSH folder scan did not use the user folder: ${JSON.stringify(scannedSource)}`);
  }
  if ((await page.locator(".key-server-list .key-server-row").count()) === 0) {
    throw new Error("SSH keys were not discovered after saving /home/deploy/.ssh");
  }
  if ((await page.locator(".key-source-chip.active").count()) === 0) {
    throw new Error("Saved SSH folder chip was not highlighted");
  }
  await page.waitForTimeout(200);
  await clearToasts();
  await shot(page, `ssh-keys-folder-found-${theme}`);
  await page.locator(".svc-page").evaluate((el) => {
    el.scrollTop = 0;
  });
  if ((await page.getByText("Laptop deploy").count()) === 0) {
    throw new Error("SSH key list did not render");
  }

  await page.getByRole("button", { name: "New key", exact: true }).click();
  await page.waitForTimeout(200);
  await shot(page, `ssh-keys-create-${theme}`);
  await page.keyboard.press("Escape");
  await page.waitForTimeout(150);

  await page.getByRole("button", { name: "Import", exact: true }).click();
  await page.waitForTimeout(200);
  await shot(page, `ssh-keys-import-${theme}`);
  await page.getByRole("button", { name: "Public key only", exact: true }).click();
  await page.waitForTimeout(150);
  await shot(page, `ssh-keys-import-public-${theme}`);
  await page.keyboard.press("Escape");
  await page.waitForTimeout(150);

  await page.locator(".key-name-button").filter({ hasText: "Laptop deploy" }).click();
  await page.waitForTimeout(250);
  await shot(page, `ssh-keys-detail-${theme}`);
  await page.getByRole("button", { name: "Reveal private key" }).click();
  await page.waitForTimeout(200);
  await shot(page, `ssh-keys-reveal-warning-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Reveal", exact: true }).click();
  await page.waitForTimeout(350);
  await shot(page, `ssh-keys-reveal-visible-${theme}`);
  await page.keyboard.press("Escape");
  await page.waitForTimeout(200);

  const deployRow = page.locator("tr").filter({ hasText: "Laptop deploy" });
  await deployRow.locator('button[title="Delete key"]').click();
  await page.waitForTimeout(200);
  await shot(page, `ssh-keys-delete-${theme}`);
  await page.keyboard.press("Escape");
  await page.waitForTimeout(200);

  await deployRow.locator('button[title="Install on servers"]').click();
  await page.waitForTimeout(300);
  await shot(page, `ssh-keys-install-${theme}`);
  const installChecks = page.locator(".key-server-list input[type=checkbox]");
  if ((await installChecks.count()) > 1) await installChecks.nth(1).check();
  await page.locator(".modal-footer").getByRole("button", { name: /^Install on/ }).click();
  await page.waitForTimeout(500);
  await shot(page, `ssh-keys-install-results-${theme}`);
  await page.keyboard.press("Escape");
  await page.waitForTimeout(200);

  await page.evaluate(() => window.__clearSshKeys?.());
  await serverNav.getByRole("button", { name: "Terminal" }).click();
  await page.waitForTimeout(150);
  await serverNav.getByRole("button", { name: "SSH keys" }).click();
  await page.waitForTimeout(700);
  await shot(page, `ssh-keys-empty-${theme}`);

  await page.locator(".topbar-actions").getByRole("button", { name: "Toggle sidebar" }).click();
  await page.waitForTimeout(300);
  await shot(page, `server-sidebar-collapsed-${theme}`);
  await page.locator(".topbar-actions").getByRole("button", { name: "Toggle sidebar" }).click();
  await page.waitForTimeout(250);

  await serverNav.getByRole("button", { name: "Terminal" }).click();
  await page.waitForTimeout(450);
  const xterm = page.locator(".terminal-pane.active .xterm");
  await xterm.click();
  await page.keyboard.type("pwd");
  await page.keyboard.press("Enter");
  await page.keyboard.type("whoami");
  await page.keyboard.press("Enter");
  await page.keyboard.type("ls -la");
  await page.keyboard.press("Enter");
  await page.waitForTimeout(400);
  await shot(page, `server-terminal-${theme}`);

  await page.keyboard.type("sudo su - deploy");
  await page.keyboard.press("Enter");
  await page.waitForTimeout(350);
  await page.keyboard.type("whoami");
  await page.keyboard.press("Enter");
  await page.waitForTimeout(300);
  let terminal = await terminalState();
  if (!terminal || terminal.user !== "deploy") {
    throw new Error(`su did not switch to deploy: ${JSON.stringify(terminal)}`);
  }
  const activeTabTitle = (await page.locator(".term-tab.active .term-tab-select").getAttribute("title")) || "";
  if (!activeTabTitle.includes("deploy@demo-server")) {
    throw new Error(`sudo/su prompt did not update the terminal tab: ${activeTabTitle}`);
  }
  await shot(page, `server-terminal-deploy-${theme}`);

  await page.keyboard.type("exit");
  await page.keyboard.press("Enter");
  await page.waitForTimeout(300);
  terminal = await terminalState();
  if (!terminal || terminal.user !== "root") {
    throw new Error(`exit did not return to root: ${JSON.stringify(terminal)}`);
  }
  await shot(page, `server-terminal-back-${theme}`);

  await page.keyboard.type("cd Doc");
  await page.keyboard.press("Tab");
  await page.waitForTimeout(200);
  terminal = await terminalState();
  if (!terminal || terminal.line !== "cd Documents/") {
    throw new Error(`Tab completion failed: ${JSON.stringify(terminal)}`);
  }
  await shot(page, `server-terminal-tab-${theme}`);
  await page.keyboard.press("Enter");
  await page.waitForTimeout(250);
  await shot(page, `server-terminal-cd-${theme}`);

  await page.evaluate(() => window.runtime.ClipboardSetText("free -h"));
  await page.keyboard.press("Meta+v");
  await page.waitForTimeout(250);
  terminal = await terminalState();
  if (!terminal || terminal.line !== "free -h") {
    throw new Error(`paste did not reach the shell: ${JSON.stringify(terminal)}`);
  }
  await shot(page, `server-terminal-paste-${theme}`);
  await page.keyboard.press("Enter");
  await page.waitForTimeout(250);
  await shot(page, `server-terminal-paste-run-${theme}`);

  await page.keyboard.press("ArrowUp");
  await page.waitForTimeout(150);
  terminal = await terminalState();
  if (!terminal || terminal.line !== "free -h") {
    throw new Error(`ArrowUp history failed: ${JSON.stringify(terminal)}`);
  }
  await page.keyboard.press("ArrowDown");
  await page.waitForTimeout(150);
  terminal = await terminalState();
  if (!terminal || terminal.line !== "") {
    throw new Error(`ArrowDown history failed: ${JSON.stringify(terminal)}`);
  }

  await page.getByRole("button", { name: "Commands", exact: true }).click();
  await page.waitForSelector(".terminal-library");
  await page.locator(".terminal-library-search").fill("docker");
  await page.waitForTimeout(250);
  await shot(page, `server-terminal-commands-${theme}`);

  await page.getByRole("button", { name: "New command", exact: true }).click();
  const commandForm = page.locator(".terminal-library-form");
  await commandForm.locator("input").nth(0).fill("Service memory");
  await commandForm.locator("input").nth(1).fill("systemctl show <service> -p MemoryCurrent");
  await commandForm.locator("input").nth(2).fill("Memory used by a service.");
  await page.waitForTimeout(150);
  await shot(page, `server-terminal-commands-new-${theme}`);
  await page.getByRole("button", { name: "Add command", exact: true }).click();
  await page.locator(".terminal-library-search").fill("Service memory");
  const customRow = page.locator(".terminal-snippet").filter({ hasText: "Service memory" });
  await customRow.waitFor({ state: "visible", timeout: 2000 });
  await customRow.getByRole("button", { name: "Edit Service memory" }).click();
  await page.locator(".terminal-library-form").locator("input").nth(0).fill("Service memory (edited)");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  const editedRow = page.locator(".terminal-snippet").filter({ hasText: "Service memory (edited)" });
  await editedRow.waitFor({ state: "visible", timeout: 2000 });
  await editedRow.getByRole("button", { name: "Delete Service memory (edited)" }).click();
  await editedRow.getByRole("button", { name: "Delete Service memory (edited)" }).click();
  if ((await page.locator(".terminal-snippet").filter({ hasText: "Service memory (edited)" }).count()) !== 0) {
    throw new Error("custom command was not deleted");
  }
  await page.locator(".terminal-library-search").fill("docker");

  await page.locator(".terminal-snippet-main").filter({ hasText: "Docker logs" }).click();
  await page.waitForTimeout(250);
  terminal = await terminalState();
  if (!terminal || !terminal.line.includes("docker logs")) {
    throw new Error(`snippet was not inserted: ${JSON.stringify(terminal)}`);
  }
  await shot(page, `server-terminal-insert-${theme}`);
  await page.keyboard.press("Control+c");
  await page.waitForTimeout(200);

  const highlightButton = page
    .locator(".terminal-actions")
    .getByRole("button", { name: "Highlight output", exact: true });
  await highlightButton.click();
  await page.waitForTimeout(250);
  if ((await highlightButton.getAttribute("aria-pressed")) !== "true") {
    throw new Error("Highlight output button did not become active");
  }
  if ((await page.locator(".terminal-pane.active .xterm-selection > div").count()) === 0) {
    throw new Error("Highlight output did not select the terminal output");
  }
  await shot(page, `server-terminal-highlight-${theme}`);
  await highlightButton.click();
  await page.waitForTimeout(200);
  if ((await highlightButton.getAttribute("aria-pressed")) !== "false") {
    throw new Error("Highlight output button did not toggle off");
  }
  if ((await page.locator(".terminal-pane.active .xterm-selection > div").count()) !== 0) {
    throw new Error("Highlight output toggle-off did not clear the selection");
  }
  await highlightButton.click();
  await page.waitForTimeout(200);
  const copyButton = page
    .locator(".terminal-actions")
    .getByRole("button", { name: "Copy terminal output", exact: true });
  await copyButton.click();
  await page.waitForTimeout(300);
  const copied = await page.evaluate(() => window.runtime.ClipboardGetText());
  if (typeof copied !== "string" || !copied.includes("README.md") || !copied.includes("whoami")) {
    throw new Error(`Copy button did not copy terminal output: ${String(copied).slice(0, 160)}`);
  }
  if ((await page.locator(".terminal-pane.active .xterm-selection > div").count()) !== 0) {
    throw new Error("terminal selection stayed stuck after copying");
  }
  if ((await highlightButton.getAttribute("aria-pressed")) !== "false") {
    throw new Error("Highlight output state stayed active after copying");
  }
  await shot(page, `server-terminal-copy-${theme}`);
  await clearToasts();

  await page.locator(".terminal-actions").getByRole("button", { name: "Files", exact: true }).click();
  await page.waitForSelector(".terminal-files");
  await page.waitForTimeout(250);
  await shot(page, `server-terminal-files-${theme}`);
  let filesPanel = page.locator(".terminal-files");
  await filesPanel.getByRole("textbox", { name: "Folder path" }).fill("/var/www");
  await filesPanel.getByRole("button", { name: "Go to folder", exact: true }).click();
  await filesPanel.locator(".tf-row").filter({ hasText: "html" }).waitFor();
  await filesPanel.locator(".tf-row").filter({ hasText: "html" }).click();
  await filesPanel.locator(".tf-row").filter({ hasText: "index.html" }).waitFor();
  await page.waitForTimeout(200);
  if ((await filesPanel.locator(".tf-kind-icon").count()) < 3) {
    throw new Error("file/folder icons missing from terminal file list");
  }
  await shot(page, `server-terminal-folder-switch-${theme}`);
  await filesPanel.getByRole("button", { name: "cd here", exact: true }).click();
  await page.waitForTimeout(450);
  terminal = await terminalState();
  if (!terminal || terminal.cwd !== "/var/www/html") {
    throw new Error(`cd here did not switch terminal folder: ${JSON.stringify(terminal)}`);
  }
  await shot(page, `server-terminal-folder-cd-${theme}`);

  await page.locator(".terminal-actions").getByRole("button", { name: "Files", exact: true }).click();
  await page.waitForSelector(".terminal-files");
  filesPanel = page.locator(".terminal-files");
  await filesPanel.locator(".tf-row").filter({ hasText: "index.html" }).waitFor();
  await filesPanel.locator(".tf-row").filter({ hasText: "index.html" }).click();
  await page.waitForTimeout(150);
  await shot(page, `server-terminal-file-selected-${theme}`);

  await filesPanel.getByRole("button", { name: "Permissions", exact: true }).click();
  await page.waitForSelector('[role="dialog"][aria-label^="Permissions"]');
  const permsDialog = page.locator('[role="dialog"][aria-label^="Permissions"]');
  await permsDialog.getByRole("checkbox", { name: "Group Execute" }).check({ force: true });
  await page.waitForTimeout(250);
  const permMode = await permsDialog.locator('[aria-label="Numeric permission mode"]').textContent();
  if (permMode !== "0654") {
    throw new Error(`permission dialog showed unexpected mode: ${permMode}`);
  }
  await shot(page, `server-terminal-permissions-${theme}`);
  await permsDialog.getByRole("button", { name: "Review permissions", exact: true }).click();
  await page.waitForTimeout(150);
  await shot(page, `server-terminal-permissions-confirm-${theme}`);
  await permsDialog.getByRole("button", { name: "Apply permissions", exact: true }).click();
  await page.waitForTimeout(400);
  const chmod = await page.evaluate(() => window.__lastChmod);
  if (!chmod || chmod.path !== "/var/www/html/index.html" || chmod.mode !== "0654") {
    throw new Error(`permissions were not applied: ${JSON.stringify(chmod)}`);
  }

  await filesPanel.locator(".tf-row").filter({ hasText: "index.html" }).click();
  await filesPanel.getByRole("button", { name: "Edit file", exact: true }).click();
  await page.waitForSelector('[role="dialog"][aria-label^="Edit"]');
  await page.locator(".tf-editor-area").waitFor();
  await page.waitForTimeout(200);
  await shot(page, `server-terminal-editor-${theme}`);
  const editor = page.locator(".tf-editor-area");
  const initialContent = await editor.inputValue();
  if (!initialContent.includes("Production is healthy")) {
    throw new Error(`editor did not load selected file: ${initialContent.slice(0, 80)}`);
  }
  await editor.fill(`${initialContent}\n<!-- edited from the Decora terminal -->\n`);
  await shot(page, `server-terminal-editor-dirty-${theme}`);
  await page.getByRole("button", { name: "Save changes", exact: true }).click();
  await page.waitForTimeout(400);
  const savedFile = await page.evaluate(() => window.__lastWrittenFile);
  if (
    !savedFile ||
    savedFile.file !== "/var/www/html/index.html" ||
    !savedFile.content.includes("edited from the Decora terminal")
  ) {
    throw new Error(`editor did not save back: ${JSON.stringify(savedFile).slice(0, 200)}`);
  }
  await shot(page, `server-terminal-editor-saved-${theme}`);
  await page
    .locator(".tf-editor-modal .modal-footer")
    .getByRole("button", { name: "Close", exact: true })
    .click();
  await page.waitForTimeout(300);
  await filesPanel.getByRole("button", { name: "Close terminal files", exact: true }).click();
  await page.waitForTimeout(250);
  await clearToasts();

  await serverNav.getByRole("button", { name: "Files" }).click();
  await page.waitForTimeout(350);
  await shot(page, `server-files-${theme}`);
  const fileGoPath = async (dir) => {
    await page.locator(".fm-crumbs").dblclick();
    const input = page.getByLabel("Remote path");
    await input.fill(dir);
    await input.press("Enter");
    await page.waitForTimeout(350);
  };
  await fileGoPath("/var/www/html");
  await page.locator(".fm-row").filter({ hasText: ".env" }).waitFor({ state: "visible", timeout: 5000 });
  for (const tone of ["folder", "code", "config"]) {
    if ((await page.locator(`.fm-file-icon.ft-${tone}`).count()) === 0) {
      throw new Error(`Files type icon ft-${tone} missing in /var/www/html`);
    }
  }
  await shot(page, `server-files-types-${theme}`);
  await page.getByLabel("Filter entries").fill("index");
  await page.waitForTimeout(200);
  if ((await page.locator(".fm-row").count()) !== 1) {
    throw new Error("Files filter did not narrow to index.html");
  }
  await page.getByLabel("Filter entries").fill("zzz-nothing");
  await page.waitForTimeout(250);
  if (!(await page.locator(".fm-empty").innerText()).includes("No matching entries")) {
    throw new Error("Files no-match empty state missing");
  }
  await shot(page, `server-files-no-match-${theme}`);
  await page.getByLabel("Filter entries").fill("");
  await fileGoPath("/var/www/empty");
  await page.waitForSelector(".fm-empty");
  if (!(await page.locator(".fm-empty").innerText()).includes("This folder is empty")) {
    throw new Error("Files empty-folder state missing");
  }
  await shot(page, `server-files-empty-${theme}`);
  await page.evaluate(() => {
    window.__serverFilesFail = true;
  });
  await fileGoPath("/var/www/private");
  await page.getByRole("button", { name: "Try again", exact: true }).waitFor({ state: "visible" });
  if (!(await page.locator(".fm-empty").innerText()).includes("Permission denied")) {
    throw new Error("Files error state did not show the backend message");
  }
  if (await page.locator(".fm-empty .empty-state-title").innerText() !== "Could not read this folder") {
    throw new Error("Files error state title mismatch");
  }
  await shot(page, `server-files-error-${theme}`);
  await page.evaluate(() => {
    window.__serverFilesFail = false;
  });
  await page.getByRole("button", { name: "Try again", exact: true }).click();
  await page.waitForTimeout(300);
  if (await page.locator(".fm-loading").count()) {
    await page.waitForSelector(".fm-loading", { state: "detached" });
  }
  if ((await page.locator(".fm-empty .empty-state-title").innerText()) !== "This folder is empty") {
    throw new Error("Files Try again did not recover to the empty folder state");
  }
  await fileGoPath("/var/www");
  await page.locator(".fm-row").filter({ hasText: "README.md" }).waitFor({ state: "visible" });
  await page.locator(".fm-row").filter({ hasText: "README.md" }).click();
  await page.locator(".fm-tool.danger").click();
  await page.waitForSelector('[role="dialog"]');
  const deleteDialogText = await page.locator('[role="dialog"]').innerText();
  if (!deleteDialogText.includes("/var/www/README.md") || !deleteDialogText.includes("cannot be undone")) {
    throw new Error(`Files delete confirm does not name the path: ${deleteDialogText}`);
  }
  await shot(page, `server-files-delete-confirm-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
  await page.waitForTimeout(200);
  await page.getByRole("button", { name: "Home directory" }).click();
  await page.waitForTimeout(350);
  await page
    .locator(".data-table tr")
    .filter({ hasText: ".bashrc" })
    .first()
    .waitFor({ state: "visible", timeout: 5000 });
  const hiddenToggle = page.getByRole("button", { name: /Hidden/ });
  if ((await hiddenToggle.getAttribute("aria-pressed")) !== "true") {
    await hiddenToggle.click();
    await page.waitForTimeout(150);
  }
  if ((await page.locator(".data-table tr").filter({ hasText: ".bashrc" }).count()) !== 1) {
    throw new Error("hidden file was not visible with Hidden enabled");
  }
  await hiddenToggle.click();
  await page.waitForTimeout(150);
  if ((await page.locator(".data-table tr").filter({ hasText: ".bashrc" }).count()) !== 0) {
    throw new Error("hidden file stayed visible after disabling Hidden");
  }
  await page.getByRole("button", { name: "New folder" }).click();
  await page.waitForSelector('[role="dialog"]');
  await shot(page, `server-file-new-folder-${theme}`);
  await page.getByRole("button", { name: "Cancel" }).click();
  await hiddenToggle.click();
  await page.waitForTimeout(150);
  if ((await page.locator(".data-table tr").filter({ hasText: ".bashrc" }).count()) !== 1) {
    throw new Error("hidden file did not appear after enabling Hidden");
  }
  await shot(page, `server-files-hidden-${theme}`);
  await page.locator(".data-table tr").filter({ hasText: ".bashrc" }).first().dblclick();
  await page.waitForTimeout(250);
  await shot(page, `server-file-editor-${theme}`);
  await page.keyboard.press("Escape");
  await page.waitForTimeout(300);

  await page.locator(".fm-table tr").filter({ hasText: ".bashrc" }).first().click();
  await page.locator(".fm-tool").filter({ hasText: "Permissions" }).click();
  await page.waitForSelector('[role="dialog"][aria-label^="Permissions"]');
  const filePerms = page.locator('[role="dialog"][aria-label^="Permissions"]');
  await page.waitForTimeout(300);
  await shot(page, `server-files-permissions-${theme}`);
  await filePerms.getByRole("checkbox", { name: "Group Read" }).uncheck({ force: true });
  await filePerms.getByRole("button", { name: "Review permissions", exact: true }).click();
  await page.waitForTimeout(150);
  await shot(page, `server-files-permissions-confirm-${theme}`);
  await filePerms.getByRole("button", { name: "Apply permissions", exact: true }).click();
  await page.waitForTimeout(400);
  const fileChmod = await page.evaluate(() => window.__lastChmod);
  if (!fileChmod || fileChmod.path !== "/root/.bashrc" || fileChmod.mode !== "0604") {
    throw new Error(`Files page chmod failed: ${JSON.stringify(fileChmod)}`);
  }

  await clearToasts();
  await serverNav.getByRole("button", { name: "Quick actions" }).click();
  await page.waitForTimeout(300);
  if ((await page.locator(".qa-group").count()) !== 5) {
    throw new Error("quick actions did not render all five groups");
  }
  await shot(page, `server-quick-actions-${theme}`);
  await page.locator(".qa-row").filter({ hasText: "Package updates" }).getByRole("button", { name: "Review" }).click();
  await page.waitForSelector('[role="dialog"]');
  await shot(page, `server-quick-updates-${theme}`);
  await page.keyboard.press("Escape");
  await page.waitForTimeout(200);
  await page.locator(".qa-row").filter({ hasText: "Swap" }).getByRole("button", { name: "Configure" }).click();
  await page.waitForSelector('[role="dialog"]');
  await shot(page, `server-quick-swap-${theme}`);
  await page.keyboard.press("Escape");
  await page.waitForTimeout(200);
  await page.locator(".qa-row").filter({ hasText: "Disk cleanup" }).getByRole("button", { name: "Scan…" }).click();
  await page.waitForSelector('[role="dialog"]');
  await shot(page, `server-quick-cleanup-${theme}`);
  await page.keyboard.press("Escape");
  await page.waitForTimeout(200);

  for (const [label, slug] of [
    ["Docker", "docker"],
    ["Web server", "web"],
    ["Deploy", "deploy"],
    ["Databases", "databases"],
    ["Runtimes", "runtimes"],
    ["PM2", "pm2"],
    ["Cron jobs", "cron"],
    ["Processes", "processes"],
    ["Users", "users"],
    ["Firewall", "firewall"],
  ]) {
    await serverNav.getByRole("button", { name: label, exact: true }).click();
    await page.waitForTimeout(300);
    if (label === "Web server" || label === "Deploy") {
      await clearToasts();
      await page.locator(".content-scroll").evaluate((el) => {
        el.scrollTop = 0;
      });
      await page.waitForTimeout(150);
    }
    await shot(page, `server-${slug}-${theme}`);
    if (label === "Web server") {
      if ((await page.locator(".pm2-table, .ws-pm2-panel").count()) !== 0) {
        throw new Error("PM2 should not be embedded inside Web server");
      }
      if ((await serverNav.getByRole("button", { name: "PM2", exact: true }).count()) !== 1) {
        throw new Error("PM2 should have its own sidebar page");
      }
      if ((await page.locator(".wsp-prereq-chip").count()) < 4) {
        throw new Error("Web server prerequisite strip did not render all checks");
      }
      const caddyCard = page.locator(".wsp-available-card").filter({ hasText: "Caddy" });
      await caddyCard.waitFor();
      if (!(await caddyCard.getByRole("button", { name: "Install", exact: true }).isDisabled())) {
        throw new Error("Caddy install should be disabled when its package prerequisite is missing");
      }
      if (!(await caddyCard.locator(".wsp-chip").filter({ hasText: "Prerequisite missing" }).count())) {
        throw new Error("Caddy card did not show the missing prerequisite chip");
      }
      const apacheCard = page.locator(".wsp-available-card").filter({ hasText: "Apache HTTP Server" });
      if (await apacheCard.getByRole("button", { name: "Install", exact: true }).isDisabled()) {
        throw new Error("Apache install should be enabled when its package is available");
      }
      await page.locator(".wsp-available-grid").scrollIntoViewIfNeeded();
      await page.waitForTimeout(250);
      await shot(page, `server-web-available-${theme}`);
      await page.getByRole("tab", { name: /Sites/ }).click();
      await page.locator(".ws-site-list").waitFor();
      await page.waitForTimeout(250);
      await shot(page, `server-web-sites-${theme}`);
      await page.getByRole("tab", { name: /Ports/ }).click();
      await page.locator(".wsp-port-list").waitFor();
      await page.waitForTimeout(250);
      await shot(page, `server-web-ports-${theme}`);
      await page.getByRole("tab", { name: /Servers/ }).click();
      await page.waitForTimeout(200);

      await page.evaluate(() => {
        window.__webSudoMissing = true;
      });
      await page.locator(".wsp-refresh").click();
      await page.waitForTimeout(400);
      if ((await page.locator(".wsp-alert.danger").count()) !== 1) {
        throw new Error("missing prerequisite alert did not render");
      }
      if (!(await page.locator(".wsp-server-card").filter({ hasText: "Nginx" }).getByRole("button", { name: "Stop", exact: true }).isDisabled())) {
        throw new Error("Stop should be disabled when privileged access is missing");
      }
      if (!(await apacheCard.getByRole("button", { name: "Install", exact: true }).isDisabled())) {
        throw new Error("Install should be disabled when privileged access is missing");
      }
      await page.locator(".content-scroll").evaluate((el) => {
        el.scrollTop = 0;
      });
      await page.locator(".wsp-hero").scrollIntoViewIfNeeded();
      await page.waitForTimeout(200);
      await shot(page, `server-web-prereq-missing-${theme}`);
      await page.locator(".wsp-available-grid").scrollIntoViewIfNeeded();
      await page.waitForTimeout(200);
      await shot(page, `server-web-prereq-missing-available-${theme}`);
      await page.evaluate(() => {
        window.__webSudoMissing = false;
        window.__webPhpMissing = true;
      });
      await page.locator(".wsp-refresh").click();
      await page.waitForTimeout(400);
      await page.locator(".content-scroll").evaluate((el) => {
        el.scrollTop = 0;
      });
      await page.getByRole("tab", { name: /Sites/ }).click();
      await page.getByRole("button", { name: "Add site", exact: true }).click();
      await page.waitForSelector('[role="dialog"]');
      const phpOption = page.locator(".ws-kind-option").filter({ hasText: "PHP" });
      if (!(await phpOption.isDisabled())) {
        throw new Error("PHP site option should be disabled when PHP-FPM is missing");
      }
      await page.getByRole("button", { name: /Show the configuration/ }).click();
      await page.waitForTimeout(200);
      await shot(page, `server-web-add-site-php-missing-${theme}`);
      await page.getByRole("button", { name: "Cancel" }).click();
      await page.waitForTimeout(200);
      await page.evaluate(() => {
        window.__webPhpMissing = false;
      });
      await page.getByRole("tab", { name: /Servers/ }).click();
      await page.locator(".wsp-refresh").click();
      await page.waitForTimeout(350);
      await page.getByRole("tab", { name: /Sites/ }).click();
      await page.getByRole("button", { name: "Add site", exact: true }).click();
      await page.waitForSelector('[role="dialog"]');
      await page.getByRole("button", { name: /Show the configuration/ }).click();
      await page.waitForTimeout(200);
      await shot(page, `server-web-add-site-${theme}`);
      await page.getByRole("button", { name: "Cancel" }).click();
      await page.waitForTimeout(200);
    }
    if (label === "Deploy") {
      // Deploy has its own full stage capture flow (DEPLOY_SHOTS=1).
    }
    if (label === "PM2") {
      await page.locator(".pm2-table").scrollIntoViewIfNeeded();
      await page.waitForTimeout(200);
      if ((await page.locator(".wsp-page").count()) !== 0) {
        throw new Error("PM2 opened inside the Web server page");
      }
      await shot(page, `server-pm2-list-${theme}`);
      const pm2Filter = page.locator(".proc-filter input");
      await pm2Filter.fill("api");
      await page.waitForTimeout(180);
      if ((await page.locator(".pm2-table tbody tr").count()) !== 1) {
        throw new Error("PM2 filter did not narrow to api");
      }
      await pm2Filter.fill("");
      await page.locator(".pm2-table tbody tr").filter({ hasText: "api" }).first().locator('button[title="View logs"]').click();
      await page.waitForSelector('[role="dialog"]');
      await page.waitForTimeout(180);
      if (!(await page.locator('[role="dialog"]').innerText()).includes("server ready on port 3000")) {
        throw new Error("PM2 log viewer did not show process logs");
      }
      await shot(page, `server-pm2-logs-${theme}`);
      await page.locator(".modal-footer").getByRole("button", { name: "Close", exact: true }).click();
      await page.waitForTimeout(160);
      await page.locator(".pm2-table tbody tr").filter({ hasText: "api" }).first().locator('button[title="Restart process"]').click();
      await page.waitForTimeout(300);
      let pm2Action = await page.evaluate(() => window.__lastPm2Action || null);
      if (!pm2Action || pm2Action.action !== "restart" || pm2Action.name !== "api") {
        throw new Error(`PM2 restart action mismatch: ${JSON.stringify(pm2Action)}`);
      }
      await clearToasts();
      await page.getByRole("button", { name: "Start process", exact: true }).click();
      await page.waitForSelector('[role="dialog"]');
      if ((await page.locator('[role="dialog"] .ws-runner-grid button').count()) !== 4) {
        throw new Error("PM2 start dialog did not show all 4 runner choices");
      }
      await page.locator('[role="dialog"]').getByLabel("Script file").fill("/var/www/api/server.js");
      await page.locator('[role="dialog"]').getByLabel("Process name (optional)").fill("demo-api");
      await page.locator('[role="dialog"]').getByLabel("Working directory (optional)").fill("/var/www/api");
      await page.waitForTimeout(150);
      await shot(page, `server-pm2-start-${theme}`);
      await page.locator(".modal-footer").getByRole("button", { name: "Start process", exact: true }).click();
      await page.waitForTimeout(320);
      pm2Action = await page.evaluate(() => window.__lastPm2Action || null);
      if (
        !pm2Action ||
        pm2Action.action !== "start-new" ||
        pm2Action.runner !== "node" ||
        pm2Action.name !== "demo-api" ||
        pm2Action.script !== "/var/www/api/server.js"
      ) {
        throw new Error(`PM2 start action mismatch: ${JSON.stringify(pm2Action)}`);
      }
      await clearToasts();
      await page.locator(".pm2-table tbody tr").filter({ hasText: "worker" }).first().locator('button[title="Delete process"]').click();
      await page.waitForSelector('[role="dialog"]');
      const pm2DeleteText = await page.locator('[role="dialog"]').innerText();
      if (!pm2DeleteText.includes("Delete worker?") || !pm2DeleteText.includes("Files on disk are not touched")) {
        throw new Error(`PM2 delete confirm missing details: ${pm2DeleteText}`);
      }
      await shot(page, `server-pm2-delete-${theme}`);
      await page.locator(".modal-footer").getByRole("button", { name: "Cancel", exact: true }).click();
      await page.waitForTimeout(180);
      await page.getByRole("button", { name: "Uninstall PM2", exact: true }).click();
      await page.waitForSelector('[role="dialog"]');
      const uninstallWarning = await page.locator(".confirm-warning").textContent();
      if (!uninstallWarning || !uninstallWarning.includes("running PM2 process")) {
        throw new Error(`expected running-process warning in uninstall dialog, got: ${uninstallWarning}`);
      }
      if (!(await page.locator('[role="dialog"]').innerText()).includes("Installed with")) {
        throw new Error("PM2 uninstall summary missing runtime");
      }
      await shot(page, `server-pm2-uninstall-${theme}`);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(250);
      await page.evaluate(() => {
        window.__pm2Installed = false;
      });
      await page
        .locator(".toolbar")
        .getByRole("button", { name: "Refresh and test connection" })
        .click();
      await page.waitForTimeout(450);
      await page.locator(".pm2-install-choices").scrollIntoViewIfNeeded();
      await page.waitForTimeout(200);
      if ((await page.getByRole("button", { name: "Install with Bun", exact: true }).count()) !== 1) {
        throw new Error("PM2 install did not offer Bun");
      }
      if ((await page.getByRole("button", { name: "Install with Node.js", exact: true }).count()) !== 1) {
        throw new Error("PM2 install did not offer Node.js");
      }
      await shot(page, `server-pm2-install-${theme}`);
      await page.getByRole("button", { name: "Install with Node.js", exact: true }).click();
      await page.waitForTimeout(300);
      pm2Action = await page.evaluate(() => window.__lastPm2Action || null);
      if (!pm2Action || pm2Action.action !== "install" || pm2Action.runner !== "node") {
        throw new Error(`PM2 install choice mismatch: ${JSON.stringify(pm2Action)}`);
      }
      await clearToasts();
      await page.evaluate(() => {
        window.__pm2Installed = true;
      });
      await page
        .locator(".toolbar")
        .getByRole("button", { name: "Refresh and test connection" })
        .click();
      await page.waitForTimeout(300);
    }
    if (label === "Databases") {
      await page.getByRole("button", { name: /Database \+ user/ }).click();
      await page.waitForSelector('[role="dialog"]');
      await shot(page, `server-databases-create-${theme}`);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(200);
    }
    if (label === "Cron jobs") {
      await page.getByRole("button", { name: "Add job", exact: true }).first().click();
      await page.waitForSelector('[role="dialog"]');
      await shot(page, `server-cron-add-${theme}`);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(200);
    }
    if (label === "Processes") {
      const procTabs = page.locator(".svc-subbar .segmented");
      await procTabs.getByRole("button", { name: /Services/ }).click();
      await page.waitForTimeout(350);
      await shot(page, `server-services-${theme}`);
      await procTabs.getByRole("button", { name: /Listening ports/ }).click();
      await page.waitForTimeout(350);
      await shot(page, `server-listening-ports-${theme}`);
      await procTabs.getByRole("button", { name: /^Processes$/ }).click();
      await page.waitForTimeout(200);
    }
    if (label === "Users") {
      await page.getByRole("button", { name: "Create user" }).click();
      await page.waitForSelector('[role="dialog"]');
      await shot(page, `server-users-create-${theme}`);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(200);
      const userTabs = page.locator(".svc-subbar .segmented");
      await userTabs.getByRole("button", { name: /Groups/ }).click();
      await page.waitForTimeout(300);
      await shot(page, `server-groups-${theme}`);
      await userTabs.getByRole("button", { name: /Sessions/ }).click();
      await page.waitForTimeout(300);
      await shot(page, `server-sessions-${theme}`);
      await userTabs.getByRole("button", { name: /^Users/ }).click();
      await page.waitForTimeout(200);
    }
  }

  await homeTab();

  await page.getByRole("button", { name: "Local terminal", exact: true }).click();
  await page.waitForTimeout(400);
  await shot(page, `local-terminal-overview-${theme}`);
  await page.locator(".service-sidebar").getByRole("button", { name: "Terminal" }).click();
  await page.waitForTimeout(450);
  await page.locator(".terminal-pane.active .xterm").click();
  await page.keyboard.type("pwd");
  await page.keyboard.press("Enter");
  await page.waitForTimeout(300);
  await shot(page, `local-terminal-${theme}`);
  await homeTab();

  await page
    .locator(".service-row")
    .filter({ hasText: "app@127.0.0.1:5432" })
    .getByRole("button", { name: "Connect" })
    .click();
  await page.waitForTimeout(250);
  await shot(page, `database-tab-${theme}`);

  await page.locator(".db-table-item").first().click();
  await page.waitForTimeout(350);
  await shot(page, `database-table-${theme}`);

  await page.getByRole("button", { name: "New SQL query" }).click();
  await page.waitForTimeout(150);
  await page.locator(".db-query textarea").fill("SELECT id, name, balance FROM accounts LIMIT 5;");
  await page.getByRole("button", { name: "Run query" }).click();
  await page.waitForTimeout(350);
  await shot(page, `database-sql-${theme}`);

  await page.locator(".toolbar").getByRole("button", { name: "Roles" }).click();
  await page.waitForTimeout(250);
  await shot(page, `database-roles-${theme}`);

  await page.getByRole("button", { name: "New table" }).click();
  await page.waitForTimeout(200);
  await shot(page, `database-new-table-${theme}`);
  await page.keyboard.press("Escape");
  await homeTab();

  await page
    .locator(".home-section")
    .filter({ hasText: "Notes" })
    .getByRole("button", { name: "Open" })
    .first()
    .click();
  await page.waitForTimeout(300);
  await shot(page, `notes-editor-${theme}`);
  await shot(page, `notes-tree-${theme}`);

  const workNode = page.locator(".notes-tree-row.folder").filter({ hasText: "Work" }).first();
  await workNode.hover();
  await page.waitForTimeout(150);
  await workNode.getByRole("button", { name: "Actions for Work" }).click();
  await page.waitForTimeout(200);
  await shot(page, `notes-folder-menu-${theme}`);
  await page.locator(".notes-list-head").click();
  await page.waitForTimeout(150);

  await page.getByRole("button", { name: "New folder" }).click();
  const folderInput = page.locator(".notes-tree-row.creating .notes-tree-input");
  await folderInput.waitFor({ state: "visible", timeout: 3000 });
  await folderInput.fill("Personal");
  await page.waitForTimeout(150);
  await shot(page, `notes-folder-create-${theme}`);
  await folderInput.press("Enter");
  await page.waitForTimeout(350);
  await shot(page, `notes-tree-after-create-${theme}`);

  await workNode.hover();
  await page.waitForTimeout(150);
  await workNode.getByRole("button", { name: "Actions for Work" }).click();
  await page.locator(".notes-tree-menu").getByRole("button", { name: "Move to…" }).click();
  await page.waitForTimeout(200);
  await shot(page, `notes-move-folder-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel" }).click();
  await page.waitForTimeout(200);

  await workNode.hover();
  await page.waitForTimeout(150);
  await workNode.getByRole("button", { name: "Actions for Work" }).click();
  await page.locator(".notes-tree-menu").getByRole("button", { name: "Delete folder" }).click();
  await page.waitForTimeout(200);
  await shot(page, `notes-folder-delete-${theme}`);
  await page.locator(".modal-footer").getByRole("button", { name: "Cancel" }).click();
  await page.waitForTimeout(200);

  await page.locator(".notes-list-head .filter-search input").fill("health");
  await page.waitForTimeout(500);
  await shot(page, `notes-search-${theme}`);
  await page.locator(".notes-search-result").first().click();
  await page.waitForTimeout(300);
  await shot(page, `notes-search-open-${theme}`);

  await page.locator(".note-editor-head").getByRole("button", { name: "Preview" }).click();
  await page.waitForTimeout(200);
  await shot(page, `notes-preview-${theme}`);
  await page.locator(".tab.active .tab-close").click();
  await page.waitForTimeout(150);
  await page.getByRole("button", { name: "New tab", exact: true }).click();
  await page.getByRole("menuitem", { name: "Notes" }).click();
  await page.waitForTimeout(250);
  await shot(page, `notes-empty-${theme}`);
  await homeTab();

  // Open Finance through the "+" menu.
  await page.getByRole("button", { name: "New tab", exact: true }).click();
  await page.getByRole("menuitem", { name: "Finance" }).click();
  await page.waitForTimeout(400);
  await shot(page, `finance-dashboard-${theme}`);

  const dashboardToolbar = page.locator(".dashboard-toolbar");
  await dashboardToolbar.getByRole("button", { name: "Today", exact: true }).click();
  await page.waitForTimeout(350);
  await shot(page, `finance-dashboard-today-${theme}`);
  await dashboardToolbar.getByRole("button", { name: "All time", exact: true }).click();
  await page.waitForTimeout(350);
  await shot(page, `finance-dashboard-all-${theme}`);
  await page.locator(".dashboard-month").fill("2026-11");
  await page.waitForTimeout(350);
  await shot(page, `finance-dashboard-month-${theme}`);
  await dashboardToolbar.getByRole("button", { name: "This month", exact: true }).click();
  await page.waitForTimeout(350);
  const overviewRows = page
    .locator(".card")
    .filter({ hasText: "Account overview" })
    .locator(".data-table tbody tr");
  if ((await overviewRows.count()) < 2) {
    throw new Error("account overview did not render the accounts");
  }
  await page.locator(".category-row").first().click();
  await page.waitForTimeout(300);
  await shot(page, `finance-dashboard-drilldown-${theme}`);
  await page.locator(".finance-sidebar").getByRole("button", { name: "Dashboard" }).click();
  await page.waitForTimeout(300);

  await page.locator(".dashboard-search").click();
  await page.waitForTimeout(200);
  await page.locator(".palette input").fill("ban");
  await page.waitForTimeout(400);
  await shot(page, `command-palette-${theme}`);
  await page.keyboard.press("Escape");
  await page.waitForTimeout(150);

  for (const [label, name] of [
    ["Transactions", "finance-transactions"],
    ["Trash", "finance-trash"],
    ["Accounts", "finance-accounts"],
    ["Categories", "finance-categories"],
    ["Given & taken", "finance-loans"],
    ["Budgets", "finance-budgets"],
    ["Bills", "finance-bills"],
    ["Goals", "finance-goals"],
    ["Reports", "finance-reports"],
  ]) {
    await page.locator(".finance-sidebar").getByRole("button", { name: label }).click();
    await page.waitForTimeout(350);
    await shot(page, `${name}-${theme}`);

    if (label === "Transactions") {
      await page.locator(".filter-search input").fill("বাজার");
      await page.waitForTimeout(450);
      await shot(page, `transactions-filtered-${theme}`);
      await page.getByRole("button", { name: "Clear filters" }).click();
      await page.waitForTimeout(350);

      await page.getByRole("button", { name: "New entry" }).click();
      await page.waitForTimeout(300);
      await shot(page, `entry-form-${theme}`);
      await page.locator(".entry-form .combobox input").click();
      await page.locator(".entry-form .combobox input").fill("বাজ");
      await page.waitForTimeout(250);
      await shot(page, `category-search-${theme}`);
      await page.locator(".entry-form .combobox input").fill("ছাতা");
      await page.waitForTimeout(250);
      await shot(page, `category-create-${theme}`);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(150);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(300);

      // Edit mode reuses the same form with values prefilled.
      await page.locator(".tx-row").first().getByRole("button", { name: /Edit/ }).click();
      await page.waitForTimeout(350);
      await shot(page, `entry-edit-${theme}`);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(300);

      // Reproduce the owner's delete path: row action → in-app confirm → Trash.
      await page.locator(".tx-row").first().locator(".icon-button.danger").click();
      await page.waitForTimeout(300);
      await shot(page, `transaction-delete-confirm-${theme}`);
      await page.locator(".modal-footer").getByRole("button", { name: "Delete", exact: true }).click();
      await page.waitForTimeout(500);
      await shot(page, `transaction-deleted-toast-${theme}`);
    }

    if (label === "Trash") {
      const all = page.locator(".trash-toolbar input[type=checkbox]");
      if (await all.count()) {
        await all.check();
        await page.waitForTimeout(200);
        await page.locator(".trash-toolbar").getByRole("button", { name: "Delete forever" }).click();
        await page.waitForTimeout(300);
        await shot(page, `trash-purge-confirm-${theme}`);
        await page.locator(".modal-footer").getByRole("button", { name: "Cancel" }).click();
        await page.waitForTimeout(300);
      }
    }

    if (label === "Accounts") {
      const card = page.locator(".account-card").filter({ hasText: "Dutch-Bangla Bank" });
      await card.getByRole("button", { name: "Archive" }).click();
      await page.waitForTimeout(300);
      await shot(page, `account-archive-confirm-${theme}`);
      await page.locator(".modal-footer").getByRole("button", { name: "Cancel" }).click();
      await page.waitForTimeout(300);
    }

    if (label === "Categories") {
      const rows = page.locator(".category-list-row");
      const rowCount = await rows.count();
      if (rowCount === 0) throw new Error("categories page has no rows");
      for (let i = 0; i < rowCount; i += 1) {
        const row = rows.nth(i);
        const box = await row.boundingBox();
        const main = await row.locator(".category-list-main").boundingBox();
        const side = await row.locator(".category-list-side").boundingBox();
        if (!box || !main || !side) throw new Error("category row has no layout box");
        if (main.x > box.x + 60) {
          throw new Error(`category name is not left-aligned in row ${i}`);
        }
        if (side.x < box.x + box.width / 2) {
          throw new Error(`category actions are not right-aligned in row ${i}`);
        }
        if (side.x + side.width > box.x + box.width + 1) {
          throw new Error(`category actions overflow the row ${i}`);
        }
        if (box.height > 56) {
          throw new Error(`category row ${i} is too tall: ${box.height}px`);
        }
        const overflow = await row.evaluate((el) => el.scrollWidth > el.clientWidth + 1);
        if (overflow) throw new Error(`category row ${i} overflows horizontally`);
      }
      if ((await page.locator(".category-reason").count()) === 0) {
        throw new Error("categories page has no disabled delete reason");
      }
      const unused = page.locator(".category-list-row").filter({ hasText: "Unused category" });
      if (await unused.getByRole("button", { name: /Delete/ }).isDisabled()) {
        throw new Error("unused category delete should be enabled");
      }
      await page.getByRole("button", { name: "New category" }).click();
      await page.waitForTimeout(250);
      await shot(page, `category-new-${theme}`);
      await page.locator(".modal-footer").getByRole("button", { name: "Cancel" }).click();
      await page.waitForTimeout(200);
      await unused.getByRole("button", { name: /Delete/ }).click();
      await page.waitForTimeout(250);
      await shot(page, `category-delete-confirm-${theme}`);
      await page.locator(".modal-footer").getByRole("button", { name: "Delete", exact: true }).click();
      await page.waitForTimeout(400);
      if ((await page.locator(".category-list-row").filter({ hasText: "Unused category" }).count()) !== 0) {
        throw new Error("unused category remained after delete");
      }
      await shot(page, `finance-categories-deleted-${theme}`);
    }

    if (label === "Given & taken") {
      const loanText = await page.locator(".finance-main").innerText();
      for (const old of ["Owed to me", "I owe", "I lent", "I borrowed", "Repayment"]) {
        if (loanText.includes(old)) {
          throw new Error(`old loan wording still visible: ${old}`);
        }
      }
      if (!loanText.includes("Money I will get back") || !loanText.includes("Money I have to pay back")) {
        throw new Error("new loan totals are missing");
      }
      if (!loanText.includes("will pay me")) {
        throw new Error("per-person receivable wording is missing");
      }
      await page.getByRole("button", { name: "New record" }).click();
      await page.waitForTimeout(300);
      const formText = await page.locator('[role="dialog"]').innerText();
      if (!formText.includes("I gave money") || !formText.includes("I took money")) {
        throw new Error("loan form direction labels are missing");
      }
      await shot(page, `loan-form-${theme}`);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(250);
      await page.locator(".loan-card").first().getByRole("button", { name: /Record money back/ }).click();
      await page.waitForTimeout(300);
      const repayText = await page.locator('[role="dialog"]').innerText();
      if (!repayText.includes("Got money back?")) {
        throw new Error("receivable payment wording is missing");
      }
      await shot(page, `loan-repay-${theme}`);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(300);
      await page.locator(".loan-card").first().getByRole("button", { name: "Edit", exact: true }).click();
      await page.waitForTimeout(250);
      await shot(page, `loan-edit-${theme}`);
      await page.locator('[role="dialog"]').getByLabel(/Note/).fill("Edited note");
      await page.keyboard.press("Escape");
      await page.waitForTimeout(200);
      await shot(page, `loan-edit-discard-${theme}`);
      await page.getByRole("button", { name: "Discard", exact: true }).click();
      await page.waitForTimeout(250);
    }

    if (label === "Budgets") {
      await page.getByRole("button", { name: "New budget" }).click();
      await page.waitForTimeout(250);
      await shot(page, `budget-form-${theme}`);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(300);
      await page
        .locator(".budget-list .card")
        .first()
        .getByRole("button", { name: /Edit/ })
        .click();
      await page.waitForTimeout(300);
      await shot(page, `budget-edit-${theme}`);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(300);
    }

    if (label === "Bills") {
      await page.getByRole("button", { name: "New bill" }).click();
      await page.waitForTimeout(300);
      await shot(page, `bill-form-${theme}`);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(300);
      await page
        .locator(".bill-card")
        .filter({ hasText: "Electricity" })
        .getByRole("button", { name: "Mark paid" })
        .click();
      await page.waitForTimeout(500);
      await shot(page, `bill-paid-${theme}`);
      const toastClose = page.locator(".toast-close").first();
      if (await toastClose.count()) {
        await toastClose.click();
        await page.waitForTimeout(250);
      }
    }

    if (label === "Goals") {
      await page.getByRole("button", { name: "New goal" }).click();
      await page.waitForTimeout(300);
      await shot(page, `goal-form-${theme}`);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(300);
      const firstGoal = page.locator(".goal-card").first();
      await firstGoal.getByRole("button", { name: "Add money" }).click();
      await page.waitForTimeout(300);
      await shot(page, `goal-money-${theme}`);
      await page.keyboard.press("Escape");
      await page.waitForTimeout(300);
      await firstGoal
        .locator(".goal-history-row")
        .first()
        .getByRole("button", { name: "Withdraw" })
        .click();
      await page.waitForTimeout(300);
      await shot(page, `goal-withdraw-confirm-${theme}`);
      await page.locator(".modal-footer").getByRole("button", { name: "Cancel" }).click();
      await page.waitForTimeout(300);
    }
  }

  // Home is a singleton: clicking the Home menu item focuses the existing tab.
  for (let i = 0; i < 3; i += 1) {
    await page.getByRole("button", { name: "New tab", exact: true }).click();
    await page.getByRole("menuitem", { name: "Home", exact: true }).click();
    await page.waitForTimeout(150);
  }
  await page.waitForTimeout(250);
  const homeTabCount = await page
    .locator(".tab-list .tab")
    .filter({ hasText: "Home" })
    .count();
  const homeGridActive = await page.locator(".topbar-grid.active").count();
  if (homeTabCount !== 0 || homeGridActive !== 1) {
    throw new Error(
      `Home singleton failed: ${homeTabCount} Home pills, grid active ${homeGridActive}`,
    );
  }
  await shot(page, `home-singleton-${theme}`);
  await page.getByRole("tab", { name: "Finance" }).click();
  await page.waitForTimeout(300);

  await page.locator(".finance-sidebar").getByRole("button", { name: "Dashboard" }).click();
  await page.waitForTimeout(250);
  await clearToasts();
  await page.locator(".topbar-actions").getByRole("button", { name: "Settings" }).click();
  await page.waitForTimeout(250);
  await shot(page, `settings-general-${theme}`);
  await page.locator(".settings-content").evaluate((el) => {
    el.scrollTop = el.scrollHeight;
  });
  await page.waitForTimeout(250);
  await shot(page, `settings-saving-${theme}`);
  await page.locator(".settings-content").evaluate((el) => {
    el.scrollTop = 0;
  });

  await page.locator(".settings-nav").getByRole("button", { name: "Connection" }).click();
  await page.waitForTimeout(300);
  await shot(page, `settings-connection-${theme}`);
  await page.getByRole("button", { name: "Connect", exact: true }).click();
  await page.waitForTimeout(250);
  await shot(page, `settings-connection-error-${theme}`);
  const connectionFields = page.locator(".settings-content .field");
  await connectionFields
    .filter({ hasText: "Google OAuth Client ID" })
    .locator("input")
    .fill("demo-client.apps.googleusercontent.com");
  await connectionFields
    .filter({ hasText: "Google OAuth Client secret" })
    .locator("input")
    .fill("demo-secret");
  await page.getByRole("button", { name: "Save config", exact: true }).click();
  await page.waitForTimeout(350);
  await page.getByRole("button", { name: "Connect", exact: true }).click();
  await page.waitForTimeout(500);
  await shot(page, `settings-connection-connected-${theme}`);

  // Notes Google sync: owner-config only, explicit connect, manual sync.
  const notesConnection = page.locator(".settings-content");
  if (!(await notesConnection.innerText()).includes("Needs config")) {
    throw new Error("Notes Google sync should start unconfigured");
  }
  if ((await page.evaluate(() => window.__notesSyncConnectCalls || 0)) !== 0) {
    throw new Error("Notes Google sync must not auto-connect");
  }
  const notesFields = page.locator(".settings-content .field");
  await notesFields
    .filter({ hasText: "Notes Google Client ID" })
    .locator("input")
    .fill("notes-client.apps.googleusercontent.com");
  await notesFields
    .filter({ hasText: "Notes Google Client secret" })
    .locator("input")
    .fill("notes-secret");
  await page.getByRole("button", { name: "Save notes config", exact: true }).click();
  await page.waitForTimeout(350);
  if ((await page.evaluate(() => window.__notesSyncConnectCalls || 0)) !== 0) {
    throw new Error("Saving Notes Google config must not connect automatically");
  }
  await page.getByRole("button", { name: "Connect notes", exact: true }).click();
  await page.waitForTimeout(450);
  if ((await page.evaluate(() => window.__notesSyncConnectCalls || 0)) !== 1) {
    throw new Error("Connect notes did not trigger an explicit connection");
  }
  const notesConnectedText = await notesConnection.innerText();
  if (!notesConnectedText.includes("Connected") || !notesConnectedText.includes("owner@example.com")) {
    throw new Error("Notes Google sync did not show connected status");
  }
  await notesConnection.evaluate((el) => {
    el.scrollTop = el.scrollHeight;
  });
  await page.waitForTimeout(200);
  await shot(page, `settings-connection-notes-connected-${theme}`);
  await page.getByRole("button", { name: "Sync notes now", exact: true }).click();
  await page.waitForTimeout(350);
  if (!(await page.locator(".settings-content").innerText()).includes("Synced")) {
    throw new Error("Notes Google sync did not report Synced");
  }
  await shot(page, `settings-connection-notes-synced-${theme}`);
  await page.getByRole("button", { name: "Disconnect notes", exact: true }).click();
  const notesDisconnectDialog = page.getByRole("dialog", { name: "Disconnect Notes Google sync" });
  await notesDisconnectDialog.waitFor();
  await shot(page, `settings-connection-notes-disconnect-${theme}`);
  await notesDisconnectDialog
    .locator(".modal-footer")
    .getByRole("button", { name: "Cancel", exact: true })
    .click();
  await page.waitForTimeout(200);
  await notesConnection.evaluate((el) => {
    el.scrollTop = 0;
  });
  await page.waitForTimeout(150);

  for (const [label, name] of [
    ["Security", "settings-security"],
    ["Updates", "settings-updates"],
    ["Backup", "settings-backup"],
  ]) {
    await page.locator(".settings-nav").getByRole("button", { name: label, exact: true }).click();
    await page.waitForTimeout(250);
    await shot(page, `${name}-${theme}`);
    if (label === "Backup") {
      await page.getByRole("button", { name: "Backup now" }).click();
      await page.waitForTimeout(300);
      await shot(page, `backup-created-${theme}`);
    }
  }
  await page.locator(".settings-nav").getByRole("button", { name: "General" }).click();
  await page.waitForTimeout(200);
  const brandInput = page.locator(".brand-row input").first();
  await brandInput.fill("Muse Studio");
  await brandInput.press("Enter");
  await page.waitForTimeout(350);
  await shot(page, `settings-branding-${theme}`);
  await page.keyboard.press("Escape");
  await homeTab();
  await page.waitForTimeout(250);
  await shot(page, `home-branded-${theme}`);

  await page.evaluate(() => {
    const events = window.__events || {};
    const handlers = events["confirm-quit"];
    for (const handler of Array.isArray(handlers) ? handlers : handlers ? [handlers] : []) {
      handler();
    }
  });
  await page.waitForTimeout(250);
  await shot(page, `quit-confirm-${theme}`);
  await page.getByRole("button", { name: "Keep working" }).click();

  if (errors.length) {
    console.log(`[${theme}] console errors:`, errors.slice(0, 8));
  }
  await context.close();
}

for (const theme of ["light", "dark"]) {
  await run(theme);
}

await browser.close();
server.close();
console.log(`\n${shots.length} screenshots in ${OUT}`);

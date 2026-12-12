export type AccountType = "cash" | "mobile" | "bank" | "card" | "other";

export interface Account {
  id: string;
  name: string;
  type: AccountType;
  provider?: string;
  identifier?: string;
  openingBalance: number;
  currency: string;
  isArchived: boolean;
  sortOrder: number;
  createdAt: string;
  updatedAt: string;
}

export interface AccountView {
  id: string;
  name: string;
  type: AccountType;
  provider?: string;
  identifier?: string;
  openingBalance: number;
  sortOrder: number;
  isArchived: boolean;
  balance: number;
}

export interface AccountInput {
  name: string;
  type: AccountType;
  provider?: string;
  identifier?: string;
  openingBalance: number;
  sortOrder?: number;
}

export type CategoryKind = "income" | "expense" | "transfer";

export interface Category {
  id: string;
  name: string;
  kind: CategoryKind;
  icon: string;
  color: string;
  isSystem: boolean;
  isArchived: boolean;
  sortOrder: number;
  transactionCount: number;
  budgetCount: number;
  billCount: number;
  canDelete: boolean;
  deleteBlockedReason?: string;
}

export type TransactionKind =
  | "income"
  | "expense"
  | "transfer"
  | "adjustment"
  | "loan_out"
  | "loan_in"
  | "loan_repayment_in"
  | "loan_repayment_out";

export interface Transaction {
  id: string;
  kind: TransactionKind;
  direction?: "in" | "out";
  amount: number;
  date: string;
  accountId: string;
  toAccountId?: string;
  categoryId?: string;
  personId?: string;
  loanId?: string;
  billId?: string;
  note?: string;
  createdAt: string;
  updatedAt: string;
  deletedAt?: string;
}

export interface TransactionInput {
  kind: TransactionKind;
  direction?: "in" | "out";
  amount: number;
  date: string;
  accountId: string;
  toAccountId?: string;
  categoryId?: string;
  personId?: string;
  loanId?: string;
  note?: string;
}

export interface TransactionFilter {
  from?: string;
  to?: string;
  accountId?: string;
  categoryId?: string;
  kinds?: TransactionKind[];
  search?: string;
  limit?: number;
  offset?: number;
  trash?: boolean;
}

export interface Summary {
  start: string;
  end: string;
  income: number;
  expense: number;
  savings: number;
  savingsRate: number;
  expenseByCategory: Record<string, number>;
  incomeByCategory: Record<string, number>;
}

export interface Dashboard {
  totalBalance: number;
  monthIncome: number;
  monthExpense: number;
  monthSavings: number;
  prevIncome: number;
  prevExpense: number;
  receivable: number;
  payable: number;
  receivablePeople: number;
  payablePeople: number;
  accounts: AccountView[];
  recent: Transaction[];
  expenseByCategory: Record<string, number>;
}

export interface CashFlowPoint {
  month: string;
  label: string;
  income: number;
  expense: number;
}

export interface AccountSummary {
  accountId: string;
  name: string;
  income: number;
  expense: number;
  net: number;
}

export interface BudgetProgress {
  id: string;
  name: string;
  categoryId?: string;
  categoryName?: string;
  period: string;
  limit: number;
  spent: number;
  percent: number;
  startDate: string;
  endDate?: string;
  periodStart: string;
  periodEnd: string;
  isActive: boolean;
}

export interface BudgetInput {
  name: string;
  categoryId?: string;
  period: string;
  limit: number;
  startDate: string;
  endDate?: string;
}

export interface LoanView {
  id: string;
  personId: string;
  personName: string;
  direction: "receivable" | "payable";
  principal: number;
  paid: number;
  remaining: number;
  status: string;
  date: string;
  accountId: string;
  dueDate?: string;
  note?: string;
  createdAt: string;
}

export interface Person {
  id: string;
  name: string;
  phone?: string;
  note?: string;
  createdAt: string;
}

export interface LoanPayment {
  id: string;
  loanId: string;
  amount: number;
  date: string;
  accountId: string;
  note?: string;
  createdAt: string;
}

export interface LoanDetail extends LoanView {
  payments: LoanPayment[];
  installments: {
    id: string;
    loanId: string;
    seq: number;
    dueDate: string;
    amount: number;
  }[];
}

export interface LoanInput {
  personId?: string;
  personName?: string;
  phone?: string;
  direction: "receivable" | "payable";
  principal: number;
  date: string;
  accountId: string;
  dueDate?: string;
  note?: string;
}

export interface LoanPaymentInput {
  loanId: string;
  amount: number;
  date: string;
  accountId: string;
  note?: string;
}

export interface Task {
  id: string;
  title: string;
  done: boolean;
  sortOrder: number;
  createdAt: string;
  updatedAt: string;
}

export type BillStatus = "overdue" | "due_soon" | "upcoming" | "paid";
export type BillRecurrence = "monthly" | "weekly" | "once";

export interface Bill {
  id: string;
  name: string;
  amount: number;
  accountId: string;
  accountName: string;
  categoryId?: string;
  categoryName?: string;
  recurrence: BillRecurrence;
  dueDate: string;
  reminderDays: number;
  isActive: boolean;
  lastPaidAt?: string;
  nextDue?: string;
  status: BillStatus;
  createdAt: string;
  updatedAt: string;
}

export interface BillInput {
  name: string;
  amount: number;
  accountId: string;
  categoryId?: string;
  recurrence: BillRecurrence;
  dueDate: string;
  reminderDays: number;
}

export interface GoalContribution {
  id: string;
  goalId: string;
  amount: number;
  date: string;
  accountId: string;
  accountName: string;
  note?: string;
  createdAt: string;
}

export interface Goal {
  id: string;
  name: string;
  targetAmount: number;
  targetDate?: string;
  accountId?: string;
  accountName?: string;
  monthlyContribution: number;
  isArchived: boolean;
  saved: number;
  progress: number;
  contributions: GoalContribution[];
  createdAt: string;
  updatedAt: string;
}

export interface GoalInput {
  name: string;
  targetAmount: number;
  targetDate?: string;
  accountId?: string;
  monthlyContribution: number;
}

export interface GoalContributionInput {
  goalId: string;
  amount: number;
  date: string;
  accountId: string;
  note?: string;
}

export interface BackupInfo {
  name: string;
  path: string;
  size: number;
  modTime: string;
}

export type SettingsMap = Record<string, string>;

/* ---------------- Shell tabs ---------------- */

export type TabKind = "home" | "finance" | "server" | "database" | "notes";

export interface ShellTab {
  id: string;
  kind: TabKind;
  refId?: string;
  title: string;
}

export type FinanceRoute =
  | "dashboard"
  | "transactions"
  | "trash"
  | "accounts"
  | "categories"
  | "loans"
  | "budgets"
  | "bills"
  | "goals"
  | "reports"
  | "tasks";

/* ---------------- Servers ---------------- */

export type ServerAuthType = "password" | "key";

export interface ServerProbe {
  hostname: string;
  os: string;
  kernel: string;
  latencyMs: number;
}

export interface ServerRecord {
  id: string;
  name: string;
  host: string;
  port: number;
  username: string;
  authType: ServerAuthType;
  keyPath?: string;
  useAgent: boolean;
  groupName?: string;
  sortOrder: number;
  hasSecret: boolean;
  hostKeyFingerprint?: string;
  createdAt: string;
  updatedAt: string;
}

export interface ServerInput {
  name: string;
  host: string;
  port?: number;
  username: string;
  authType: ServerAuthType;
  password?: string;
  keyPath?: string;
  keyPassphrase?: string;
  useAgent?: boolean;
  groupName?: string;
}

export interface DiskInfo {
  filesystem: string;
  mount: string;
  size: string;
  used: string;
  available: string;
  percent: string;
}

export interface NetInfo {
  name: string;
  address: string;
}

export interface ServiceInfo {
  name: string;
  active: boolean;
}

export interface ServerOverview {
  hostname: string;
  os: string;
  kernel: string;
  arch: string;
  uptime: string;
  load: string;
  cores: string;
  cpuModel: string;
  cpuPercent: number;
  memoryTotal: string;
  memoryUsed: string;
  memoryPercent: number;
  swapTotal: string;
  swapUsed: string;
  swapPercent: number;
  disks: DiskInfo[];
  network: NetInfo[];
  services: ServiceInfo[];
}

export interface TerminalResult {
  output: string;
  cwd: string;
  exitCode: number;
}

export interface TerminalDataEvent {
  sessionId: string;
  data: string;
}

export interface TerminalExitEvent {
  sessionId: string;
  code: number;
  error?: string;
}

export interface QuickActionState {
  value: string;
  detail: string;
  tone: string;
  enabled: boolean;
  available: boolean;
}

export interface PackageUpdate {
  name: string;
  current: string;
  candidate: string;
  security: boolean;
}

export interface Fail2banJail {
  name: string;
  banned: number;
  total: number;
}

export interface CleanupItem {
  key: string;
  label: string;
  detail: string;
  bytes: number;
  human: string;
  count: number;
}

export interface QuickActionDetails {
  updates: PackageUpdate[];
  failedServices: string[];
  fail2banJails: Fail2banJail[];
  cleanup: CleanupItem[];
  rootFree: string;
  swapSizeMb: number;
  swappiness: number;
  openFiles: number;
  fileWatches: number;
  journalMaxUse: string;
  hostname: string;
  timezone: string;
  sshPort: number;
  permitRootLogin: boolean;
  passwordAuth: boolean;
  packageManager: string;
  firewallBackend: string;
}

export interface QuickActionsStatus {
  actions: Record<string, QuickActionState>;
  details: QuickActionDetails;
}

export interface QuickActionResult {
  output: string;
  message: string;
  exitCode: number;
}

export interface FileEntry {
  name: string;
  path: string;
  isDir: boolean;
  size: number;
  modTime: string;
  mode: string;
  modeOctal: string;
  owner: string;
  group: string;
}

/* ---------------- Databases ---------------- */

export type DatabaseEngine = "postgresql" | "mysql" | "sqlite";

export interface DatabaseRecord {
  id: string;
  name: string;
  engine: DatabaseEngine;
  host: string;
  port: number;
  username: string;
  databaseName: string;
  filePath?: string;
  serverId?: string;
  sortOrder: number;
  hasSecret: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface DatabaseInput {
  name: string;
  engine: DatabaseEngine;
  host?: string;
  port?: number;
  username?: string;
  password?: string;
  databaseName?: string;
  filePath?: string;
  serverId?: string;
}

export interface TableInfo {
  schema: string;
  name: string;
  rows: number;
}

export interface DatabaseInfo {
  engine: string;
  database: string;
  schema: string;
  databases: string[];
  schemas: string[];
  tables: TableInfo[];
}

export interface QueryResult {
  columns: string[];
  rows: (string | null)[][];
  rowsAffected: number;
  message: string;
  durationMs: number;
}

/* ---------------- Notes ---------------- */

export interface NoteMeta {
  id: string;
  title: string;
  icon?: string;
  parentId?: string;
  preview: string;
  createdAt: string;
  updatedAt: string;
}

export interface Note {
  id: string;
  title: string;
  content: string;
  icon?: string;
  parentId?: string;
  createdAt: string;
  updatedAt: string;
}

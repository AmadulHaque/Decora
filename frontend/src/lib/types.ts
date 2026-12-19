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

export type DashboardPeriod = "today" | "month" | "all";

export interface FinanceDashboardInput {
  period: DashboardPeriod;
  month?: string;
}

export interface AccountOverview {
  id: string;
  name: string;
  type: string;
  balance: number;
  income: number;
  expense: number;
}

export interface PeriodDashboard {
  period: DashboardPeriod;
  label: string;
  from?: string;
  to?: string;
  income: number;
  expense: number;
  savings: number;
  totalBalance: number;
  accountCount: number;
  accounts: AccountOverview[];
  expenseByCategory: Record<string, number>;
  receivable: number;
  payable: number;
  overdueCount: number;
}

export interface TransactionPreset {
  nonce: number;
  from?: string;
  to?: string;
  accountId?: string;
  categoryId?: string;
  kind?: TransactionKind;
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
  | "reports";

/* ---------------- Servers ---------------- */

export type ServerAuthType = "password" | "key";

export interface ServerProbe {
  hostname: string;
  os: string;
  kernel: string;
  latencyMs: number;
}

export interface ServerTestResult {
  hostname: string;
  os: string;
  kernel: string;
  latencyMs: number;
  hostKeyFingerprint: string;
}

export interface ServerRecord {
  id: string;
  name: string;
  host: string;
  port: number;
  username: string;
  authType: ServerAuthType;
  keyPath?: string;
  sshKeyId?: string;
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
  sshKeyId?: string;
  keyPassphrase?: string;
  useAgent?: boolean;
  groupName?: string;
}

export interface SshKeyInstall {
  id: string;
  keyId: string;
  serverId: string;
  serverName?: string;
  remoteUser: string;
  installedAt: string;
  lastVerifiedAt?: string;
}

export interface SshKeyInfo {
  id: string;
  name: string;
  type: string;
  fingerprint: string;
  publicKey: string;
  comment?: string;
  hasPrivate: boolean;
  passphraseProtected: boolean;
  createdAt: string;
  lastUsedAt?: string;
  installs: SshKeyInstall[];
}

export interface CreateSshKeyInput {
  name: string;
  type: string;
  comment?: string;
  passphrase?: string;
}

export interface ImportSshKeyInput {
  name: string;
  privateKey: string;
  passphrase?: string;
  comment?: string;
}

export interface ImportSshPublicKeyInput {
  name: string;
  publicKey: string;
  comment?: string;
}

export interface LocalSshKey {
  name: string;
  path: string;
  type: string;
  kind: "private" | "public" | string;
}

export interface SshKeySource {
  serverId: string;
  username: string;
  folder: string;
  updatedAt: string;
}

export interface ServerSshKey {
  name: string;
  path: string;
  type: string;
  kind: "private" | "public" | string;
  fingerprint: string;
  publicKey: string;
  comment: string;
  passphraseProtected: boolean;
}

export interface SshKeyTarget {
  serverId: string;
  remoteUser: string;
}

export interface SshKeyInstallResult {
  serverId: string;
  serverName?: string;
  remoteUser: string;
  installed: boolean;
  removed: boolean;
  verified: boolean;
  error?: string;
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

export interface StorageEntry {
  name: string;
  path: string;
  kind: "folder" | "file" | "link" | string;
  sizeBytes: number;
  human: string;
  percent: number;
  reason: string;
  protected: boolean;
  deletable: boolean;
}

export interface StorageCrumb {
  name: string;
  path: string;
}

export interface StorageDetail {
  mount: string;
  path: string;
  parent: string;
  crumbs: StorageCrumb[];
  entries: StorageEntry[];
  totalBytes: number;
  totalHuman: string;
  filesystem: string;
  mountSize: string;
  mountUsed: string;
  mountAvailable: string;
  mountPercent: string;
  scannedAt: string;
  warning: string;
}

export interface StorageDeleteResult {
  deleted: string[];
  failed: string[];
  message: string;
}

export interface HealthProcess {
  pid: number;
  user: string;
  cpu: number;
  mem: number;
  rss: string;
  name: string;
  command: string;
}

export interface HealthAlert {
  resource: string;
  severity: string;
  title: string;
  detail: string;
}

export interface HealthDetail {
  sampledAt: string;
  uptime: string;
  cores: string;
  cpuModel: string;
  load: string;
  cpuPercent: number;
  memoryTotal: string;
  memoryUsed: string;
  memoryAvailable: string;
  memoryPercent: number;
  swapTotal: string;
  swapUsed: string;
  swapPercent: number;
  swappiness: number;
  processCount: number;
  topCpu: HealthProcess[];
  topMemory: HealthProcess[];
  alerts: HealthAlert[];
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
  readOnly?: boolean;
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
  readOnly?: boolean;
}

export interface TableColumnMeta {
  name: string;
  type: string;
  nullable: boolean;
  default?: string;
  hasDefault: boolean;
  primaryKey: boolean;
  autoIncrement: boolean;
}

export interface DatabaseTableSchema {
  schema: string;
  table: string;
  columns: TableColumnMeta[];
  primaryKey: string[];
  editable: boolean;
  reason?: string;
}

export interface DatabaseCellValue {
  column: string;
  value: string | null;
}

export interface DatabaseRowUpdateInput {
  schema: string;
  table: string;
  identity: DatabaseCellValue[];
  changes: DatabaseCellValue[];
}

export interface DatabaseRowInsertInput {
  schema: string;
  table: string;
  values: DatabaseCellValue[];
}

export interface DatabaseWriteResult {
  affected: number;
  message: string;
}

export interface DatabaseTestResult {
  ok: boolean;
  message: string;
  durationMs: number;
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
  folderId?: string;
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
  folderId?: string;
  createdAt: string;
  updatedAt: string;
}

export interface NoteFolder {
  id: string;
  parentId?: string;
  name: string;
  sortOrder: number;
  createdAt: string;
  updatedAt: string;
  pageCount: number;
  folderCount: number;
}

export interface NoteSearchResult {
  id: string;
  title: string;
  preview: string;
  folderId?: string;
  folderPath: string;
}

/* ---------------- Web server ---------------- */

export interface WebServerInfo {
  name: string;
  label: string;
  version: string;
  active: boolean;
  bootEnabled: boolean;
  bootState: string;
  configDir: string;
  logAccess: string;
  logError: string;
  description: string;
  package?: string;
  packageStatus?: "available" | "missing" | "unknown" | string;
  packageDetail?: string;
  kind?: string;
  unit?: string;
  configured?: boolean;
  port?: number;
  workers?: number;
  app?: string;
  workDir?: string;
  startCommand?: string;
  configFile?: string;
}

export interface WebServerConfigureInput {
  name: string;
  port: number;
  workers: number;
  app: string;
  workDir: string;
}

export interface WebServerPrerequisite {
  key: string;
  label: string;
  status: "ok" | "warning" | "missing" | string;
  detail: string;
}

export interface WebServerCertificate {
  path: string;
  subject: string;
  expires: string;
  days: number;
}

export interface WebServerSite {
  name: string;
  domains: string[];
  kind: "static" | "php" | "proxy" | string;
  default: boolean;
  enabled: boolean;
  folder: string;
  configPath: string;
  lines: string;
  proxyTarget: string;
  https: boolean;
  certificate?: WebServerCertificate;
  logAccess: string;
  logError: string;
  sharedLogs: boolean;
  serverIp: string;
}

export interface WebServerPort {
  proto: string;
  local: string;
  process: string;
  raw: string;
}

export interface WebServerStatus {
  installed: WebServerInfo[];
  sites: WebServerSite[];
  ports: WebServerPort[];
  available: WebServerInfo[];
  configFiles: string[];
  serverIp: string;
  prerequisites: WebServerPrerequisite[];
}

export interface WebServerActionResult {
  output: string;
  message: string;
  exitCode: number;
}

export interface WebServerAddSiteInput {
  domain: string;
  kind: "static" | "php" | "proxy";
  folder: string;
  target: string;
}

/* ---------------- Docker ---------------- */

export interface DockerContainer {
  id: string;
  name: string;
  image: string;
  state: string;
  status: string;
  ports: string;
  cpu: string;
  mem: string;
  createdAt: string;
}

export interface DockerImage {
  id: string;
  repository: string;
  tag: string;
  size: string;
  created: string;
}

export interface DockerVolume {
  name: string;
  driver: string;
  mountpoint: string;
}

export interface DockerNetwork {
  id: string;
  name: string;
  driver: string;
  scope: string;
}

export interface DockerDiskUsage {
  type: string;
  total: string;
  active: string;
  size: string;
  reclaimable: string;
}

export interface DockerInstalledApp {
  id: string;
  port: number;
  state: string;
}

export interface DockerApp {
  id: string;
  name: string;
  category: string;
  description: string;
  icon: string;
  color: string;
  port: number;
}

export interface DockerStatus {
  installed: boolean;
  version: string;
  active: boolean;
  compose: boolean;
  containers: DockerContainer[];
  images: DockerImage[];
  volumes: DockerVolume[];
  networks: DockerNetwork[];
  diskUsage: DockerDiskUsage[];
  apps: DockerInstalledApp[];
}

export interface DockerActionInput {
  action: string;
  id?: string;
  image?: string;
  name?: string;
  ports?: string;
  env?: string;
  command?: string;
  restart?: string;
  app?: string;
  port?: number;
  prune?: string;
  driver?: string;
}

/* ---------------- Firewall ---------------- */

export interface FirewallRule {
  index: number;
  to: string;
  action: string;
  from: string;
  comment: string;
  direction: string;
  proto: string;
  port: string;
  v6: boolean;
}

export interface FirewallBackend {
  name: string;
  label: string;
  installed: boolean;
  active: boolean;
  defaultIncoming: string;
  defaultOutgoing: string;
  defaultRouted: string;
  logging: string;
  rules: FirewallRule[];
}

export interface FirewallStatus {
  backend: string;
  ufw: FirewallBackend;
  iptables: FirewallBackend;
}

export interface FirewallActionInput {
  action: string;
  index?: number;
  rule?: string;
  direction?: string;
  port?: string;
  protocol?: string;
  from?: string;
  comment?: string;
  incoming?: string;
  outgoing?: string;
  routed?: string;
}

/* ---------------- System databases ---------------- */

export interface SystemActionResult {
  output: string;
  message: string;
  exitCode: number;
}

export interface DatabaseEngineInfo {
  engine: string;
  label: string;
  version: string;
  service: string;
  package: string;
  client: string;
  installed: boolean;
  active: boolean;
  bootEnabled: boolean;
  bootState: string;
}

export interface DatabaseEntry {
  name: string;
  size: string;
  owner: string;
  encoding: string;
  system: boolean;
}

export interface DatabaseUser {
  name: string;
  role: string;
  login: boolean;
  system: boolean;
}

export interface DatabasesStatus {
  engine: string;
  engines: DatabaseEngineInfo[];
  databases: DatabaseEntry[];
  users: DatabaseUser[];
  serverIp: string;
  message: string;
  logPaths: string[];
  configFiles: string[];
}

export interface CreateDatabaseInput {
  engine: string;
  name: string;
  owner: string;
  encoding: string;
}

export interface CreateDatabaseUserInput {
  engine: string;
  name: string;
  password: string;
  role: string;
}

export interface GrantDatabaseInput {
  engine: string;
  database: string;
  user: string;
  privileges: string;
}

export interface CreateDatabaseAndUserInput {
  engine: string;
  database: string;
  user: string;
  password: string;
  owner: string;
  encoding: string;
}

/* ---------------- Runtimes ---------------- */

export interface RuntimeVersion {
  version: string;
  source: string;
  path: string;
  default: boolean;
}

export interface RuntimeInfo {
  runtime: string;
  label: string;
  installed: boolean;
  versions: RuntimeVersion[];
  note: string;
}

export interface RuntimesStatus {
  arch: string;
  users: string[];
  runtimes: RuntimeInfo[];
}

export interface RuntimeVersionOption {
  version: string;
  label: string;
  lts: boolean;
}

export interface InstallRuntimeInput {
  runtime: string;
  version: string;
  user: string;
}

/* ---------------- Cron ---------------- */

export interface CronJob {
  line: number;
  commentLine: number;
  schedule: string;
  command: string;
  comment: string;
}

export interface CronVariable {
  name: string;
  value: string;
}

export interface CronSystemFile {
  path: string;
  content: string;
}

export interface CronStatus {
  active: boolean;
  bootEnabled: boolean;
  timezone: string;
  user: string;
  users: string[];
  jobs: CronJob[];
  variables: CronVariable[];
  raw: string;
  systemFiles: CronSystemFile[];
}

export interface CronJobInput {
  schedule: string;
  command: string;
  comment: string;
}

/* ---------------- Processes & services ---------------- */

export interface ProcessInfo {
  pid: number;
  user: string;
  cpu: number;
  mem: number;
  rss: string;
  uptime: string;
  name: string;
  command: string;
  kernel: boolean;
}

export interface ProcessesStatus {
  processes: ProcessInfo[];
  total: number;
  load: string;
}

export interface SystemService {
  name: string;
  unit: string;
  state: string;
  active: boolean;
  failed: boolean;
  boot: string;
  description: string;
}

export interface ServicesStatus {
  services: SystemService[];
  failed: number;
}

export interface ListeningPortInfo {
  proto: string;
  port: number;
  address: string;
  process: string;
  pid: number;
}

/* ---------------- PM2 ---------------- */

export interface Pm2Process {
  id: number;
  name: string;
  pid: number;
  status: string;
  cpu: number;
  memory: string;
  memoryBytes: number;
  uptime: string;
  restarts: number;
  unstableRestarts: number;
  mode: string;
  interpreter: string;
  script: string;
  cwd: string;
  args: string;
  namespace: string;
  watch: boolean;
}

export interface Pm2Status {
  installed: boolean;
  version: string;
  runtime: string;
  saved: boolean;
  processes: Pm2Process[];
}

export interface Pm2ActionInput {
  action: string;
  name?: string;
  runner?: string;
  script?: string;
  args?: string;
  cwd?: string;
}

/* ---------------- Users & groups ---------------- */

export interface SystemUser {
  name: string;
  uid: number;
  gid: number;
  gecos: string;
  home: string;
  shell: string;
  groups: string[];
  primaryGroup: string;
  admin: boolean;
  system: boolean;
  root: boolean;
  current: boolean;
  locked: boolean;
  lastLogin: string;
  expires: string;
}

export interface SystemGroup {
  name: string;
  gid: number;
  members: string[];
  system: boolean;
  primary: boolean;
}

export interface UsersStatus {
  users: SystemUser[];
  groups: SystemGroup[];
  adminGroup: string;
  currentUser: string;
}

export interface SessionInfo {
  user: string;
  tty: string;
  login: string;
  idle: string;
  host: string;
  pid: number;
}

export interface CreateUserInput {
  name: string;
  fullName: string;
  password: string;
  shell: string;
  primaryGroup: string;
  home: string;
  createHome: boolean;
  groups: string[];
  admin: boolean;
  expires: string;
  forcePasswordChange: boolean;
  systemAccount: boolean;
  sshKey: string;
}

export interface UpdateUserInput {
  name: string;
  fullName: string;
  shell: string;
  groups: string[];
  admin: boolean;
  expires: string;
  forcePasswordChange: boolean;
}

export interface CreateGroupInput {
  name: string;
  gid: number;
}

/* ---------------- Finance storage ---------------- */

export interface FinanceSyncStatus {
  mode: string;
  configured: boolean;
  connected: boolean;
  secretStored: boolean;
  clientId: string;
  sheetName: string;
  sheetId: string;
  sheetUrl: string;
  email: string;
  lastSyncedAt: string;
  pending: number;
  state: string;
  schemaVersion: string;
  error?: string;
  initError?: string;
}

export interface NotesSyncStatus {
  configured: boolean;
  connected: boolean;
  secretStored: boolean;
  clientId: string;
  folderName: string;
  folderId: string;
  email: string;
  lastSyncedAt: string;
  state: string;
  error?: string;
}

export interface FinanceSyncLogEntry {
  id: number;
  at: string;
  level: string;
  message: string;
}

/* ---------------- Deploy ---------------- */

export interface DeployStack {
  id: string;
  label: string;
  description: string;
  icon: string;
}

export interface DeployRelease {
  id: string;
  serverId: string;
  targetPath: string;
  rootFolder: string;
  release: string;
  active: boolean;
  createdAt: string;
}

export interface GitHubStatus {
  connected: boolean;
  login: string;
}

export interface DeployStep {
  id: string;
  name: string;
  status: "waiting" | "running" | "done" | "failed" | "skipped" | string;
  startedAt: string;
  durationMs: number;
  message: string;
  log: string;
}

export interface DeployServiceConfig {
  id: string;
  engine?: string;
  mode?: "existing" | "create" | "skip" | string;
  name?: string;
  domain?: string;
  confirmed?: boolean;
}

export interface DeployServiceEngine {
  id: string;
  label: string;
}

export interface DeployServiceSpec {
  id: string;
  label: string;
  description: string;
  engines: DeployServiceEngine[];
}

export interface DeployServiceStatus {
  id: string;
  engine: string;
  mode: string;
  name: string;
  status: "ready" | "needs_setup" | "missing" | string;
  message: string;
  installed: boolean;
  existing: boolean;
  active: boolean;
}

export interface DeployRecord {
  id: string;
  serverId: string;
  projectId: string;
  source: string;
  sourceDetail: string;
  trigger: string;
  stack: string;
  mode: string;
  targetPath: string;
  rootFolder: string;
  repository: string;
  branch: string;
  beforeScript: string;
  afterScript: string;
  healthCheckUrl: string;
  keepReleases: number;
  environment: string;
  status: string;
  message: string;
  release: string;
  siteUrl: string;
  output: string;
  steps: DeployStep[];
  durationMs: number;
  createdAt: string;
  updatedAt: string;
}

export interface DeployProject {
  id: string;
  serverId: string;
  name: string;
  source: "github" | "zip" | string;
  stack: string;
  repository: string;
  branch: string;
  zipPath: string;
  zipName: string;
  zipSize: number;
  private: boolean;
  mode: "simple" | "managed" | string;
  targetPath: string;
  rootFolder: string;
  beforeScript: string;
  afterScript: string;
  healthCheckUrl: string;
  keepReleases: number;
  environment: string;
  timeoutSecs: number;
  services: DeployServiceConfig[];
  template: string;
  autoDeploy: boolean;
  notifyFailure: boolean;
  createdAt: string;
  updatedAt: string;
  lastDeployment?: DeployRecord | null;
}

export interface DeployJob {
  id: string;
  projectId: string;
  projectName: string;
  serverId: string;
  stack: string;
  sourceDetail?: string;
  status: "running" | "success" | "failed" | "interrupted" | string;
  message: string;
  release: string;
  siteUrl: string;
  steps: DeployStep[];
  log: string;
  startedAt: string;
  durationMs: number;
  alreadyRunning?: boolean;
}

export interface DeployPermissionCheck {
  id: string;
  label: string;
  status: "ok" | "missing" | "warning" | string;
  detail: string;
}

export interface DeployPreflight {
  serverId: string;
  targetPath: string;
  rootFolder: string;
  user: string;
  checks: DeployPermissionCheck[];
  missing: string[];
  fixScript: string;
  canApply: boolean;
  summary: string;
}

export interface DeployHome {
  projects: DeployProject[];
  github: GitHubStatus;
  stacks: DeployStack[];
  services: DeployServiceSpec[];
  activeJob?: DeployJob | null;
}

export interface DeployScriptSuggestion {
  stack: string;
  before: string;
  after: string;
}

export interface DeployStatus {
  deployments: DeployRecord[];
  releases: DeployRelease[];
  github: GitHubStatus;
  stacks: DeployStack[];
}

export interface DeployZipScan {
  path: string;
  name: string;
  size: number;
  fileCount: number;
  stack: string;
  stackLabel: string;
  detectedSignals: string[];
  archiveRoot: string;
  suggestedFolder: string;
  pythonFramework?: string;
  pythonServer?: string;
  pythonApp?: string;
  pythonWorkers?: number;
  pythonStartCommand?: string;
  pythonDependency?: string;
}

export interface DeployZipInput {
  sourcePath: string;
  targetPath: string;
  rootFolder: string;
  stack: string;
  mode: "simple" | "managed" | string;
  beforeScript: string;
  afterScript: string;
  healthCheckUrl: string;
  keepReleases: number;
}

export interface DeployResult {
  success: boolean;
  message: string;
  output: string;
  exitCode: number;
  release: string;
  deployment?: DeployRecord;
}

export interface DeployTemplateInput {
  stack: string;
  mode: "simple" | "managed" | string;
  repository: string;
  branch: string;
  trigger?: "push" | "tag" | "manual" | string;
  targetPath: string;
  rootFolder: string;
  beforeScript: string;
  afterScript: string;
  healthCheckUrl: string;
  keepReleases: number;
}

export interface DeployTemplateResult {
  workflowPath: string;
  workflow: string;
  scriptPath: string;
  script: string;
}

export interface DeployKeyResult {
  repository: string;
  title: string;
  publicKey: string;
  privateKey: string;
  fingerprint: string;
}

export interface GitHubTestResult {
  ok: boolean;
  connected: boolean;
  message: string;
}

export interface DeployRepoScan {
  repository: string;
  defaultBranch: string;
  private: boolean;
  stack: string;
  stackLabel: string;
  detectedSignals: string[];
  suggestedFolder: string;
  pythonFramework?: string;
  pythonServer?: string;
  pythonApp?: string;
  pythonWorkers?: number;
  pythonStartCommand?: string;
  pythonDependency?: string;
}

export interface DeployPythonStatus {
  projectId: string;
  available: boolean;
  configured: boolean;
  running: boolean;
  status: "running" | "stopped" | "not-deployed" | string;
  message: string;
  engine: string;
  framework: string;
  app: string;
  port: number;
  workers: number;
  accessPort: number;
  serviceName: string;
  command: string;
  workDir: string;
  url: string;
  logUnit: string;
}

/* ---------------- Domains ---------------- */

export type DomainAutoRenew = "on" | "off" | "unknown";
export type DomainKind = "domain" | "ssl";

export interface DomainSSLSummary {
  checkedAt: string;
  ok: boolean;
  issuer?: string;
  notBefore?: string;
  notAfter?: string;
  sans: string[];
  errorMessage?: string;
  daysLeft?: number;
  status: string;
}

export interface DomainRecord {
  id: string;
  name: string;
  registrar: string;
  expiryDate?: string;
  autoRenew: DomainAutoRenew;
  serverId?: string;
  serverName?: string;
  siteName?: string;
  notes?: string;
  daysLeft?: number;
  expiryStatus: string;
  ssl?: DomainSSLSummary;
  createdAt: string;
  updatedAt: string;
}

export interface DomainInput {
  name: string;
  registrar?: string;
  expiryDate?: string;
  autoRenew?: DomainAutoRenew;
  serverId?: string;
  siteName?: string;
  notes?: string;
}

export interface DomainFilter {
  search?: string;
  filter?: string;
  sort?: string;
  limit?: number;
  offset?: number;
}

export interface DomainListResult {
  domains: DomainRecord[];
  total: number;
}

export interface DomainSummary {
  total: number;
  expiringSoon: number;
  expired: number;
  sslExpiringSoon: number;
  sslExpired: number;
  autoRenewOff: number;
  activeAlerts: number;
}

export interface DomainNameCheck {
  normalized: string;
  valid: boolean;
  validError?: string;
  exists: boolean;
  existingId?: string;
  existingName?: string;
}

export interface DomainAlert {
  id: string;
  domainId: string;
  domainName: string;
  kind: DomainKind;
  thresholdDays: number;
  expiryDate: string;
  firedAt: string;
  dismissedAt?: string;
}

export interface DomainRDAPResult {
  checkedAt: string;
  ok: boolean;
  source?: string;
  registrar?: string;
  createdDate?: string;
  expiryDate?: string;
  status: string[];
  nameServers: string[];
  errorMessage?: string;
  cached?: boolean;
}

export interface DomainDNSResult {
  checkedAt: string;
  ok: boolean;
  records: Record<string, string[]>;
  errorMessage?: string;
  cached?: boolean;
}

export interface DomainDetail {
  domain: DomainRecord;
  ssl?: DomainSSLSummary;
  rdap?: DomainRDAPResult;
  dns?: DomainDNSResult;
  alerts: DomainAlert[];
}

export interface DomainImportRowResult {
  row: number;
  value: string;
  status: string;
  message?: string;
}

export interface DomainImportPreview {
  total: number;
  new: number;
  duplicates: number;
  invalid: number;
  invalidRows: DomainImportRowResult[];
}

export interface DomainJobStatus {
  id: string;
  kind: string;
  status: string;
  done: number;
  total: number;
  failed: number;
  added?: number;
  skipped?: number;
  invalid?: number;
  invalidRows?: DomainImportRowResult[];
  message?: string;
  startedAt: string;
  finishedAt?: string;
}

/* ---------------- Backups ---------------- */

export type BackupJobType = "database" | "files";
export type BackupScheduleKind = "manual" | "daily" | "weekly";

export interface BackupDatabaseRef {
  databaseId?: string;
  engine: string;
  database: string;
  host?: string;
  port?: number;
  username?: string;
}

export interface BackupJob {
  id: string;
  name: string;
  type: BackupJobType;
  serverId: string;
  serverName?: string;
  databaseRef?: BackupDatabaseRef;
  sourcePath?: string;
  excludePatterns?: string[];
  scheduleKind: BackupScheduleKind;
  scheduleTime: string;
  scheduleWeekday: number;
  targetLocalDir?: string;
  targetRemoteDir?: string;
  destination?: string;
  s3Endpoint?: string;
  s3Region?: string;
  s3Bucket?: string;
  s3Prefix?: string;
  gdriveFolderId?: string;
  s3CredentialsStored?: boolean;
  gdriveCredentialsStored?: boolean;
  keepLastN: number;
  keepDays: number;
  compression: boolean;
  enabled: boolean;
  lastRun?: BackupRun;
  nextDue?: string;
  overdue: boolean;
  overdueReason?: string;
  lastFailed: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface BackupJobInput {
  id?: string;
  name: string;
  type: BackupJobType;
  serverId: string;
  databaseRef?: BackupDatabaseRef;
  sourcePath?: string;
  excludePatterns?: string[];
  scheduleKind?: BackupScheduleKind;
  scheduleTime?: string;
  scheduleWeekday?: number;
  targetLocalDir?: string;
  targetRemoteDir?: string;
  destination?: string;
  s3Endpoint?: string;
  s3Region?: string;
  s3Bucket?: string;
  s3Prefix?: string;
  gdriveFolderId?: string;
  s3AccessKeyId?: string;
  s3SecretAccessKey?: string;
  gdriveServiceAccountJson?: string;
  keepLastN?: number;
  keepDays?: number;
  compression?: boolean;
  enabled?: boolean;
}

export interface BackupRun {
  id: string;
  jobId?: string;
  jobName?: string;
  serverId?: string;
  serverName?: string;
  trigger: string;
  status: string;
  scheduledFor?: string;
  startedAt: string;
  finishedAt?: string;
  durationMs: number;
  sizeBytes: number;
  checksumSha256?: string;
  localPath?: string;
  remotePath?: string;
  destination?: string;
  destinationDetail?: string;
  fileName?: string;
  errorMessage?: string;
  errorDetail?: string;
  verified: boolean;
  createdByApp: boolean;
  prunedAt?: string;
  pruneError?: string;
  deletedAt?: string;
}

export interface BackupHistoryFilter {
  jobId?: string;
  serverId?: string;
  status?: string;
  search?: string;
  from?: string;
  to?: string;
  limit?: number;
  offset?: number;
}

export interface BackupHistoryResult {
  runs: BackupRun[];
  total: number;
}

export interface BackupsSummary {
  totalJobs: number;
  runningJobs: number;
  failedLastJobs: number;
  overdueJobs: number;
  missedDue: number;
  lastSuccessAt?: string;
  lastSuccessJob?: string;
  lastSuccessRunId?: string;
}

export interface BackupMissedDue {
  jobId: string;
  jobName: string;
  serverId: string;
  serverName?: string;
  scheduledFor: string;
  scheduleKind: string;
  scheduleTime: string;
  scheduleWeekday: number;
}

export interface BackupProgress {
  runId?: string;
  restoreId?: string;
  jobId?: string;
  serverId?: string;
  phase: string;
  status?: string;
  bytesDone?: number;
  bytesTotal?: number;
  done?: number;
  total?: number;
  message?: string;
}

export interface BackupRetentionItem {
  runId: string;
  jobId: string;
  jobName: string;
  fileName: string;
  localPath?: string;
  remotePath?: string;
  destination?: string;
  destinationDetail?: string;
  sizeBytes: number;
  startedAt: string;
  checksumSha256?: string;
}

export interface BackupRetentionFailure {
  runId: string;
  fileName: string;
  error: string;
}

export interface BackupRetentionResult {
  removed: BackupRetentionItem[];
  failed: BackupRetentionFailure[];
  kept: number;
}

export interface BackupRestore {
  id: string;
  runId: string;
  runFileName?: string;
  jobId?: string;
  jobName?: string;
  targetServerId?: string;
  targetServerName?: string;
  targetDatabase: string;
  targetEngine?: string;
  safetyBackupRunId?: string;
  status: string;
  startedAt: string;
  finishedAt?: string;
  errorMessage?: string;
  errorDetail?: string;
  message?: string;
  verified: boolean;
}

export interface BackupRestoreInput {
  targetServerId?: string;
  targetDatabaseId?: string;
  targetDatabase?: string;
  targetEngine?: string;
  safetyBackup: boolean;
  production: boolean;
  confirmName?: string;
}

export interface BackupSourceCheck {
  ok: boolean;
  message: string;
  detail?: string;
}

export interface BackupArchiveTestResult {
  ok: boolean;
  message: string;
  entries?: string[];
}

/* ---------------- Agent Connect ---------------- */

export interface AgentModuleInfo {
  id: string;
  label: string;
  description: string;
}

export interface AgentPermission {
  read: boolean;
  write: boolean;
  deploy: boolean;
  delete: boolean;
}

export type AgentPermissions = Record<string, AgentPermission>;

export interface AgentModelOption {
  id: string;
  label: string;
  inputPerMillion?: number;
  outputPerMillion?: number;
  supportsImages: boolean;
}

export interface AgentAttachmentInput {
  kind: "image" | "file";
  name: string;
  mime?: string;
  data: string;
}

export interface AgentProviderStatus {
  id: string;
  label: string;
  kind: string;
  description: string;
  configured: boolean;
  keyStored: boolean;
  custom: boolean;
  requiresKey: boolean;
  baseUrl: string;
  defaultBaseUrl: string;
  defaultModels: AgentModelOption[];
}

export interface AgentModelsResult {
  provider: string;
  models: AgentModelOption[];
  warning?: string;
}

export interface AgentServerSettings {
  serverId: string;
  provider: string;
  model: string;
  effort: "low" | "medium" | "high" | string;
  tokenCap: number;
  costCapUsd: number;
  permissions: AgentPermissions;
  databaseAllowlist: string[];
  sensitiveBlocklist: string[];
  updatedAt?: string;
}

export interface AgentServerSettingsInput {
  provider: string;
  model: string;
  effort: string;
  tokenCap: number;
  costCapUsd: number;
  permissions: AgentPermissions;
  databaseAllowlist: string[];
  sensitiveBlocklist: string[];
}

export interface AgentDatabaseChoice {
  id: string;
  name: string;
  engine: string;
  databaseName: string;
  serverId?: string;
}

export interface AgentUsageSummary {
  monthTokens: number;
  monthCostUsd: number;
  tokenCap: number;
  costCapUsd: number;
  exhausted: boolean;
}

export interface AgentRule {
  id: string;
  serverId: string;
  kind: "want" | "avoid" | string;
  body: string;
  position: number;
  createdAt: string;
  updatedAt: string;
}

export interface AgentRuleInput {
  id?: string;
  kind: string;
  body: string;
}

export interface AgentStopResult {
  stopped: boolean;
  runId?: string;
  conversationId?: string;
  detail?: AgentConversationDetail;
  stoppedRuns?: number;
}

export interface AgentStreamEvent {
  runId: string;
  serverId: string;
  conversationId: string;
  type: "status" | "delta" | "tool" | "done" | "stopped" | "error" | string;
  stage?: string;
  message?: string;
  text?: string;
  tool?: string;
  toolStatus?: string;
}

export interface AgentConversationPage {
  conversations: AgentConversationSummary[];
  total: number;
  page: number;
  pageSize: number;
  hasMore: boolean;
}

export interface AgentConversationSummary {
  id: string;
  serverId: string;
  title: string;
  createdAt: string;
  updatedAt: string;
  messageCount: number;
  pendingCount: number;
}

export interface AgentChatMessage {
  id: string;
  conversationId: string;
  role: "user" | "assistant" | string;
  content: string;
  tokensIn: number;
  tokensOut: number;
  costUsd: number;
  model: string;
  createdAt: string;
}

export interface AgentActionView {
  id: string;
  conversationId?: string;
  serverId: string;
  tool: string;
  module: string;
  access: string;
  title: string;
  reason: string;
  arguments: string;
  preview: string;
  diff?: string;
  risk: string;
  destructive: boolean;
  beforeState?: string;
  afterState?: string;
  result?: string;
  healthStatus?: string;
  status: "pending" | "denied" | "executing" | "succeeded" | "failed" | "rolled_back" | string;
  error?: string;
  rollbackSupported: boolean;
  createdAt: string;
  decidedAt?: string;
  completedAt?: string;
  rolledBackAt?: string;
}

export interface AgentConversationDetail {
  conversation: AgentConversationSummary;
  messages: AgentChatMessage[];
  actions: AgentActionView[];
}

export interface AgentAuditEvent {
  id: string;
  serverId: string;
  conversationId?: string;
  actionId?: string;
  kind: string;
  module?: string;
  tool?: string;
  summary: string;
  reason?: string;
  decision?: string;
  risk?: string;
  beforeData?: string;
  afterData?: string;
  result?: string;
  error?: string;
  health?: string;
  statement?: string;
  rows?: number;
  durationMs?: number;
  createdAt: string;
}

export interface AgentAuditPage {
  events: AgentAuditEvent[];
  total: number;
  limit: number;
  offset: number;
  hasMore: boolean;
}

export interface AgentState {
  serverId: string;
  providers: AgentProviderStatus[];
  settings: AgentServerSettings;
  modules: AgentModuleInfo[];
  databases: AgentDatabaseChoice[];
  conversations: AgentConversationSummary[];
  conversationsTotal: number;
  rules: AgentRule[];
  active?: AgentConversationDetail;
  usage: AgentUsageSummary;
  pendingActions: number;
}

export interface UserFolderAccess {
  path: string;
  owner: string;
  group: string;
  mode: string;
  access: string;
  reason: string;
}

export interface UserFolderPermissions {
  user: string;
  groups: string[];
  sudo: boolean;
  sudoRules?: string;
  home?: string;
  shell?: string;
  folders: UserFolderAccess[];
  writablePaths: string[];
}

export interface FolderPermissionResult {
  user: string;
  folder: string;
  access: string;
  revoke: boolean;
  applied: boolean;
  commands: string[];
  script: string;
  output?: string;
  error?: string;
}

export interface DockerDeployStatus {
  available: boolean;
  running: boolean;
  status: string;
  message: string;
  port: number;
  containers: string;
}

export interface DeployAccess {
  projectId: string;
  serverId: string;
  mode: "auto" | "port" | "domain" | string;
  port: number;
  domain?: string;
  url?: string;
  firewallNote?: string;
  success: boolean;
  message?: string;
  error?: string;
  vhostPath?: string;
  updatedAt?: string;
}

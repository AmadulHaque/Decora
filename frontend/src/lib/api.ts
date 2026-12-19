import type {
  Account,
  AccountInput,
  AccountSummary,
  AccountView,
  BackupInfo,
  Bill,
  BillInput,
  BudgetInput,
  BudgetProgress,
  CashFlowPoint,
  Category,
  Dashboard,
  DatabaseInput,
  DatabaseInfo,
  DatabaseRecord,
  DatabaseRowInsertInput,
  DatabaseRowUpdateInput,
  DatabaseTableSchema,
  DatabaseTestResult,
  DatabaseWriteResult,
  DockerActionInput,
  DockerApp,
  DockerStatus,
  FileEntry,
  FolderPermissionResult,
  UserFolderPermissions,
  FinanceDashboardInput,
  PeriodDashboard,
  FirewallActionInput,
  FirewallStatus,
  Goal,
  GoalContributionInput,
  GoalInput,
  LoanDetail,
  LoanInput,
  LoanPaymentInput,
  LoanView,
  Note,
  NoteFolder,
  NoteMeta,
  NoteSearchResult,
  NotesSyncStatus,
  Person,
  Pm2ActionInput,
  Pm2Status,
  QueryResult,
  QuickActionResult,
  QuickActionsStatus,
  ServerInput,
  ServerOverview,
  StorageDetail,
  StorageDeleteResult,
  HealthDetail,
  ServerProbe,
  ServerRecord,
  ServerTestResult,
  SettingsMap,
  AgentState,
  AgentProviderStatus,
  AgentModelsResult,
  AgentServerSettings,
  AgentServerSettingsInput,
  AgentConversationDetail,
  AgentAttachmentInput,
  AgentAuditPage,
  AgentConversationPage,
  AgentStopResult,
  AgentRule,
  AgentRuleInput,
  SshKeyInfo,
  SshKeyInstallResult,
  SshKeySource,
  SshKeyTarget,
  ServerSshKey,
  CreateSshKeyInput,
  ImportSshKeyInput,
  ImportSshPublicKeyInput,
  LocalSshKey,
  Summary,
  TableInfo,
  Task,
  TerminalResult,
  Transaction,
  TransactionFilter,
  TransactionInput,
  CreateDatabaseAndUserInput,
  CreateDatabaseInput,
  CreateDatabaseUserInput,
  CreateGroupInput,
  CreateUserInput,
  CronJobInput,
  CronStatus,
  DatabasesStatus,
  FinanceSyncLogEntry,
  FinanceSyncStatus,
  GrantDatabaseInput,
  InstallRuntimeInput,
  ListeningPortInfo,
  ProcessesStatus,
  RuntimesStatus,
  RuntimeVersionOption,
  ServicesStatus,
  SessionInfo,
  SystemActionResult,
  UpdateUserInput,
  UsersStatus,
  WebServerActionResult,
  WebServerAddSiteInput,
  WebServerConfigureInput,
  WebServerStatus,
  DeployStatus,
  DeployPythonStatus,
  DeployZipScan,
  DeployZipInput,
  DockerDeployStatus,
  DeployResult,
  DeployTemplateInput,
  DeployTemplateResult,
  DeployKeyResult,
  DeployHome,
  DeployPreflight,
  DeployAccess,
  DeployProject,
  DeployJob,
  DeployRecord,
  DeployServiceConfig,
  DeployServiceStatus,
  DeployScriptSuggestion,
  DeployRepoScan,
  GitHubStatus,
  GitHubTestResult,
  DomainAlert,
  DomainDetail,
  DomainDNSResult,
  DomainFilter,
  DomainImportPreview,
  DomainInput,
  DomainJobStatus,
  DomainListResult,
  DomainNameCheck,
  DomainRDAPResult,
  DomainRecord,
  DomainSSLSummary,
  DomainSummary,
  BackupArchiveTestResult,
  BackupHistoryFilter,
  BackupHistoryResult,
  BackupJob,
  BackupJobInput,
  BackupMissedDue,
  BackupRestore,
  BackupRestoreInput,
  BackupRetentionItem,
  BackupRetentionResult,
  BackupRun,
  BackupsSummary,
  BackupSourceCheck,
} from "./types";

import { noteSaved } from "./saved";

declare global {
  interface Window {
    go?: {
      main?: {
        App?: Record<string, (...args: unknown[]) => Promise<unknown>>;
      };
    };
  }
}

const WRITE_METHODS = new Set([
  "CreateAccount",
  "UpdateAccount",
  "SetAccountArchived",
  "DeleteAccount",
  "CreateCategory",
  "DeleteCategory",
  "ArchiveCategory",
  "CreateTransaction",
  "UpdateTransaction",
  "DeleteTransaction",
  "DeleteTransactions",
  "RestoreTransaction",
  "RestoreTransactions",
  "PurgeTransaction",
  "PurgeTransactions",
  "CreateBudget",
  "UpdateBudget",
  "DeleteBudget",
  "RestoreBudget",
  "CreateBill",
  "UpdateBill",
  "DeleteBill",
  "PayBill",
  "CreateGoal",
  "UpdateGoal",
  "DeleteGoal",
  "AddGoalContribution",
  "WithdrawGoalContribution",
  "CreatePerson",
  "CreateLoan",
  "UpdateLoan",
  "AddLoanPayment",
  "WriteOffLoan",
  "DeleteLoan",
  "CreateTask",
  "SetTaskDone",
  "DeleteTask",
  "SetSetting",
  "CreateServer",
  "UpdateServer",
  "DeleteServer",
  "ReorderServers",
  "ResetHostKey",
  "FirewallAction",
  "ServerWriteFile",
  "QuickAction",
  "CreateDatabase",
  "UpdateDatabase",
  "DeleteDatabase",
  "UpdateDatabaseRow",
  "InsertDatabaseRow",
  "CreateDomain",
  "UpdateDomain",
  "DeleteDomain",
  "CheckDomainSSL",
  "LookupDomainRDAP",
  "LookupDomainDNS",
  "CheckDomain",
  "DismissDomainAlert",
  "DismissDomainAlerts",
  "ImportDomains",
  "CheckAllDomains",
  "CancelDomainJob",
  "SaveBackupJob",
  "DeleteBackupJob",
  "SetBackupJobEnabled",
  "RunBackupJob",
  "CancelBackupRun",
  "RunAllDueBackups",
  "CleanBackupRetention",
  "DownloadBackupRun",
  "DeleteBackupRun",
  "StartBackupRestore",
  "CancelBackupRestore",
  "ImportDatabaseCSV",
  "CreateDatabaseTable",
  "CreateNote",
  "UpdateNote",
  "DeleteNote",
  "CreateNoteIn",
  "MoveNote",
  "CreateNoteFolder",
  "RenameNoteFolder",
  "MoveNoteFolder",
  "DeleteNoteFolder",
  "CreateSshKey",
  "ImportSshKey",
  "ImportSshPublicKey",
  "RenameSshKey",
  "DeleteSshKey",
  "UnlockSshKey",
  "InstallSshKey",
  "RemoveSshKeyInstall",
  "InstallSshKeyBulk",
  "SaveSshKeySource",
  "BackupNow",
  "DeployZip",
  "DeployRollback",
  "WebServerAction",
  "WebServerConfigure",
  "DeployPythonAction",
  "SaveDeployProject",
  "DeleteDeployProject",
  "StartDeploy",
  "DeployDockerStop",
  "DeployDockerRemove",
  "RedeployProject",
  "ConnectGitHub",
  "DisconnectGitHub",
  "AddGitHubDeployKey",
]);

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const app = window.go?.main?.App;
  if (!app || typeof app[method] !== "function") {
    throw new Error("backend_unavailable");
  }
  const result = (await app[method](...args)) as T;
  if (WRITE_METHODS.has(method)) noteSaved();
  return result;
}

export const api = {
  getVersion: () => call<string>("GetVersion"),
  getAccountViews: (includeArchived = false) =>
    call<AccountView[]>("GetAccountViews", includeArchived),
  getAccounts: (includeArchived = false) =>
    call<Account[]>("GetAccounts", includeArchived),
  createAccount: (input: AccountInput) =>
    call<Account>("CreateAccount", input),
  updateAccount: (id: string, input: AccountInput) =>
    call<Account>("UpdateAccount", id, input),
  setAccountArchived: (id: string, archived: boolean) =>
    call<void>("SetAccountArchived", id, archived),
  deleteAccount: (id: string) => call<void>("DeleteAccount", id),

  getCategories: (kind = "") => call<Category[]>("GetCategories", kind),
  createCategory: (input: Pick<Category, "name" | "kind" | "icon" | "color">) =>
    call<Category>("CreateCategory", input),
  deleteCategory: (id: string) => call<void>("DeleteCategory", id),
  archiveCategory: (id: string) => call<void>("ArchiveCategory", id),

  getTransactions: (filter: TransactionFilter = {}) =>
    call<Transaction[]>("GetTransactions", filter),
  createTransaction: (input: TransactionInput) =>
    call<Transaction>("CreateTransaction", input),
  updateTransaction: (id: string, input: TransactionInput) =>
    call<Transaction>("UpdateTransaction", id, input),
  deleteTransaction: (id: string) => call<void>("DeleteTransaction", id),
  deleteTransactions: (ids: string[]) => call<void>("DeleteTransactions", ids),
  restoreTransaction: (id: string) => call<void>("RestoreTransaction", id),
  restoreTransactions: (ids: string[]) => call<void>("RestoreTransactions", ids),
  purgeTransaction: (id: string) => call<void>("PurgeTransaction", id),
  purgeTransactions: (ids: string[]) => call<void>("PurgeTransactions", ids),

  getDashboard: () => call<Dashboard>("GetDashboard"),
  financeDashboard: (input: FinanceDashboardInput) =>
    call<PeriodDashboard>("FinanceDashboard", input),
  financeToday: () => call<string>("FinanceToday"),
  getCashFlow: (months = 6) => call<CashFlowPoint[]>("GetCashFlow", months),
  getMonthlySummary: (year: number, month: number) =>
    call<Summary>("GetMonthlySummary", year, month),
  getAccountSummary: (year: number, month: number) =>
    call<AccountSummary[]>("GetAccountSummary", year, month),
  getLoans: () => call<LoanView[]>("GetLoans"),
  getLoan: (id: string) => call<LoanDetail>("GetLoan", id),
  getPeople: (search = "") => call<Person[]>("GetPeople", search),
  createPerson: (name: string, phone = "", note = "") =>
    call<Person>("CreatePerson", name, phone, note),
  createLoan: (input: LoanInput) => call<LoanView>("CreateLoan", input),
  updateLoan: (id: string, input: LoanInput) => call<LoanView>("UpdateLoan", id, input),
  addLoanPayment: (input: LoanPaymentInput) =>
    call<LoanView>("AddLoanPayment", input),
  writeOffLoan: (id: string, reason = "") =>
    call<void>("WriteOffLoan", id, reason),
  deleteLoan: (id: string) => call<void>("DeleteLoan", id),
  getBudgets: () => call<BudgetProgress[]>("GetBudgets"),
  createBudget: (input: BudgetInput) => call<BudgetProgress>("CreateBudget", input),
  updateBudget: (id: string, input: BudgetInput) =>
    call<BudgetProgress>("UpdateBudget", id, input),
  deleteBudget: (id: string) => call<void>("DeleteBudget", id),
  restoreBudget: (id: string) => call<void>("RestoreBudget", id),

  getBills: () => call<Bill[]>("GetBills"),
  createBill: (input: BillInput) => call<Bill>("CreateBill", input),
  updateBill: (id: string, input: BillInput) =>
    call<Bill>("UpdateBill", id, input),
  deleteBill: (id: string) => call<void>("DeleteBill", id),
  payBill: (id: string) => call<Bill>("PayBill", id),

  getGoals: () => call<Goal[]>("GetGoals"),
  getGoal: (id: string) => call<Goal>("GetGoal", id),
  createGoal: (input: GoalInput) => call<Goal>("CreateGoal", input),
  updateGoal: (id: string, input: GoalInput) =>
    call<Goal>("UpdateGoal", id, input),
  deleteGoal: (id: string) => call<void>("DeleteGoal", id),
  addGoalContribution: (input: GoalContributionInput) =>
    call<Goal>("AddGoalContribution", input),
  withdrawGoalContribution: (id: string) =>
    call<Goal>("WithdrawGoalContribution", id),
  getTasks: () => call<Task[]>("GetTasks"),
  createTask: (title: string) => call<Task>("CreateTask", title),
  setTaskDone: (id: string, done: boolean) => call<void>("SetTaskDone", id, done),
  deleteTask: (id: string) => call<void>("DeleteTask", id),

  getSettings: () => call<SettingsMap>("GetSettings"),
  setSetting: (key: string, value: string) =>
    call<void>("SetSetting", key, value),

  getServers: () => call<ServerRecord[]>("GetServers"),
  createServer: (input: ServerInput) => call<ServerRecord>("CreateServer", input),
  updateServer: (id: string, input: ServerInput) =>
    call<ServerRecord>("UpdateServer", id, input),
  deleteServer: (id: string) => call<void>("DeleteServer", id),
  reorderServers: (ids: string[]) => call<void>("ReorderServers", ids),
  resetHostKey: (id: string) => call<void>("ResetHostKey", id),
  getSshKeys: () => call<SshKeyInfo[]>("GetSshKeys"),
  getSshKey: (id: string) => call<SshKeyInfo>("GetSshKey", id),
  createSshKey: (input: CreateSshKeyInput) =>
    call<SshKeyInfo>("CreateSshKey", input),
  importSshKey: (input: ImportSshKeyInput) =>
    call<SshKeyInfo>("ImportSshKey", input),
  importSshPublicKey: (input: ImportSshPublicKeyInput) =>
    call<SshKeyInfo>("ImportSshPublicKey", input),
  renameSshKey: (id: string, name: string, comment: string) =>
    call<SshKeyInfo>("RenameSshKey", id, name, comment),
  deleteSshKey: (id: string) => call<void>("DeleteSshKey", id),
  revealSshKey: (id: string) => call<string>("RevealSshKey", id),
  unlockSshKey: (id: string, passphrase: string) =>
    call<void>("UnlockSshKey", id, passphrase),
  lockSshKey: (id: string) => call<void>("LockSshKey", id),
  installSshKey: (keyId: string, serverId: string, remoteUser: string) =>
    call<SshKeyInstallResult>("InstallSshKey", keyId, serverId, remoteUser),
  removeSshKeyInstall: (keyId: string, serverId: string, remoteUser: string) =>
    call<SshKeyInstallResult>("RemoveSshKeyInstall", keyId, serverId, remoteUser),
  installSshKeyBulk: (keyId: string, targets: SshKeyTarget[]) =>
    call<SshKeyInstallResult[]>("InstallSshKeyBulk", keyId, targets),
  pickSshKeyFile: () => call<string>("PickSshKeyFile"),
  pickSshKeyFolder: () => call<string>("PickSshKeyFolder"),
  listLocalSshKeys: (folder = "") => call<LocalSshKey[]>("ListLocalSshKeys", folder),
  readLocalSshKey: (path: string) => call<string>("ReadLocalSshKey", path),
  getSshKeySources: (serverId: string) =>
    call<SshKeySource[]>("GetSshKeySources", serverId),
  saveSshKeySource: (serverId: string, username: string, folder: string) =>
    call<SshKeySource>("SaveSshKeySource", serverId, username, folder),
  listServerSshKeys: (serverId: string, username: string, folder: string) =>
    call<ServerSshKey[]>("ListServerSshKeys", serverId, username, folder),
  readServerSshKey: (serverId: string, path: string) =>
    call<string>("ReadServerSshKey", serverId, path),
  exportSshPublicKey: (id: string) => call<string>("ExportSshPublicKey", id),
  serverTest: (id: string) => call<string>("ServerTest", id),
  testServerConnection: (input: ServerInput, existingId = "") =>
    call<ServerTestResult>("TestServerConnection", input, existingId),
  serverProbe: (id: string) => call<ServerProbe>("ServerProbe", id),
  serverOverview: (id: string) => call<ServerOverview>("ServerOverview", id),
  localOverview: () => call<ServerOverview>("LocalOverview"),
  serverStorageDetail: (serverId: string | undefined, mount: string, path: string) =>
    call<StorageDetail>("ServerStorageDetail", serverId ?? "", mount, path),
  serverStorageDelete: (serverId: string | undefined, mount: string, paths: string[]) =>
    call<StorageDeleteResult>("ServerStorageDelete", serverId ?? "", mount, paths),
  serverHealthDetail: (serverId?: string) =>
    call<HealthDetail>("ServerHealthDetail", serverId ?? ""),
  serverSection: (id: string, section: string) =>
    call<string>("ServerSection", id, section),
  serverExec: (id: string, command: string) =>
    call<TerminalResult>("ServerExec", id, command),
  quickActionsStatus: (serverId = "") =>
    call<QuickActionsStatus>("QuickActionsStatus", serverId),
  quickAction: (serverId: string, action: string, params: Record<string, string> = {}) =>
    call<QuickActionResult>("QuickAction", serverId, action, params),
  dockerStatus: (serverId: string) =>
    call<DockerStatus>("DockerStatus", serverId),
  dockerApps: () => call<DockerApp[]>("DockerApps"),
  dockerAction: (serverId: string, input: DockerActionInput) =>
    call<SystemActionResult>("DockerAction", serverId, input),
  firewallStatus: (serverId: string) =>
    call<FirewallStatus>("FirewallStatus", serverId),
  firewallAction: (serverId: string, input: FirewallActionInput) =>
    call<SystemActionResult>("FirewallAction", serverId, input),
  webServerStatus: (serverId: string) =>
    call<WebServerStatus>("WebServerStatus", serverId),
  webServerAction: (serverId: string, action: string, name: string) =>
    call<WebServerActionResult>("WebServerAction", serverId, action, name),
  webServerConfigure: (serverId: string, input: WebServerConfigureInput) =>
    call<WebServerActionResult>("WebServerConfigure", serverId, input),
  webServerLogs: (serverId: string, name: string, kind: "access" | "error") =>
    call<string>("WebServerLogs", serverId, name, kind),
  addWebServerSite: (serverId: string, input: WebServerAddSiteInput) =>
    call<WebServerActionResult>("AddWebServerSite", serverId, input),
  updateWebServerSite: (serverId: string, name: string, input: WebServerAddSiteInput) =>
    call<WebServerActionResult>("UpdateWebServerSite", serverId, name, input),
  deleteWebServerSite: (serverId: string, name: string) =>
    call<WebServerActionResult>("DeleteWebServerSite", serverId, name),
  webServerSitePreview: (input: WebServerAddSiteInput) =>
    call<string>("WebServerSitePreview", input),

  databasesStatus: (serverId: string, engine: string) =>
    call<DatabasesStatus>("DatabasesStatus", serverId, engine),
  databaseAction: (serverId: string, engine: string, action: string) =>
    call<SystemActionResult>("DatabaseAction", serverId, engine, action),
  databaseConsole: (serverId: string, engine: string, database: string, statement: string) =>
    call<SystemActionResult>("DatabaseConsole", serverId, engine, database, statement),
  databaseLogs: (serverId: string, engine: string) =>
    call<string>("DatabaseLogs", serverId, engine),
  databaseUserGrants: (serverId: string, engine: string, user: string) =>
    call<string>("DatabaseUserGrants", serverId, engine, user),
  readSystemFile: (serverId: string, path: string) =>
    call<string>("ReadSystemFile", serverId, path),
  createSystemDatabase: (serverId: string, input: CreateDatabaseInput) =>
    call<SystemActionResult>("CreateSystemDatabase", serverId, input),
  deleteSystemDatabase: (serverId: string, engine: string, name: string) =>
    call<SystemActionResult>("DeleteSystemDatabase", serverId, engine, name),
  createDatabaseUser: (serverId: string, input: CreateDatabaseUserInput) =>
    call<SystemActionResult>("CreateDatabaseUser", serverId, input),
  deleteDatabaseUser: (serverId: string, engine: string, name: string) =>
    call<SystemActionResult>("DeleteDatabaseUser", serverId, engine, name),
  setDatabaseUserPassword: (serverId: string, engine: string, user: string, password: string) =>
    call<SystemActionResult>("SetDatabaseUserPassword", serverId, engine, user, password),
  renameDatabaseUser: (serverId: string, engine: string, user: string, newName: string) =>
    call<SystemActionResult>("RenameDatabaseUser", serverId, engine, user, newName),
  grantDatabaseUser: (serverId: string, input: GrantDatabaseInput) =>
    call<SystemActionResult>("GrantDatabaseUser", serverId, input),
  createDatabaseAndUser: (serverId: string, input: CreateDatabaseAndUserInput) =>
    call<SystemActionResult>("CreateDatabaseAndUser", serverId, input),

  runtimesStatus: (serverId: string) =>
    call<RuntimesStatus>("RuntimesStatus", serverId),
  availableRuntimeVersions: (runtime: string) =>
    call<RuntimeVersionOption[]>("AvailableRuntimeVersions", runtime),
  installRuntimeVersion: (serverId: string, input: InstallRuntimeInput) =>
    call<SystemActionResult>("InstallRuntimeVersion", serverId, input),
  setRuntimeDefault: (serverId: string, runtime: string, version: string) =>
    call<SystemActionResult>("SetRuntimeDefault", serverId, runtime, version),
  uninstallRuntimeVersion: (serverId: string, runtime: string, version: string) =>
    call<SystemActionResult>("UninstallRuntimeVersion", serverId, runtime, version),
  installNvm: (serverId: string, user: string) =>
    call<SystemActionResult>("InstallNvm", serverId, user),

  cronStatus: (serverId: string, user: string) =>
    call<CronStatus>("CronStatus", serverId, user),
  addCronJob: (serverId: string, user: string, input: CronJobInput) =>
    call<SystemActionResult>("AddCronJob", serverId, user, input),
  addCronVariable: (serverId: string, user: string, name: string, value: string) =>
    call<SystemActionResult>("AddCronVariable", serverId, user, name, value),
  deleteCronJob: (serverId: string, user: string, line: number, commentLine: number) =>
    call<SystemActionResult>("DeleteCronJob", serverId, user, line, commentLine),
  saveCronRaw: (serverId: string, user: string, raw: string) =>
    call<SystemActionResult>("SaveCronRaw", serverId, user, raw),
  cronLogs: (serverId: string) =>
    call<string>("CronLogs", serverId),

  processesStatus: (serverId: string) =>
    call<ProcessesStatus>("ProcessesStatus", serverId),
  processAction: (serverId: string, pid: number, action: string) =>
    call<SystemActionResult>("ProcessAction", serverId, pid, action),
  processDetails: (serverId: string, pid: number) =>
    call<string>("ProcessDetails", serverId, pid),
  servicesStatus: (serverId: string) =>
    call<ServicesStatus>("ServicesStatus", serverId),
  serviceAction: (serverId: string, name: string, action: string) =>
    call<SystemActionResult>("ServiceAction", serverId, name, action),
  listeningPorts: (serverId: string) =>
    call<ListeningPortInfo[]>("ListeningPorts", serverId),
  pm2Status: (serverId: string) => call<Pm2Status>("Pm2Status", serverId),
  pm2Action: (serverId: string, input: Pm2ActionInput) =>
    call<SystemActionResult>("Pm2Action", serverId, input),

  usersStatus: (serverId: string) =>
    call<UsersStatus>("UsersStatus", serverId),
  sudoRules: (serverId: string) =>
    call<string>("SudoRules", serverId),
  userFolderPermissions: (serverId: string, user: string) =>
    call<UserFolderPermissions>("UserFolderPermissions", serverId, user),
  applyUserFolderPermission: (serverId: string, user: string, folder: string, access: string, revoke: boolean, confirm: boolean) =>
    call<FolderPermissionResult>("ApplyUserFolderPermission", serverId, user, folder, access, revoke, confirm),
  userSessions: (serverId: string) =>
    call<SessionInfo[]>("UserSessions", serverId),
  createUser: (serverId: string, input: CreateUserInput) =>
    call<SystemActionResult>("CreateUser", serverId, input),
  updateUser: (serverId: string, input: UpdateUserInput) =>
    call<SystemActionResult>("UpdateUser", serverId, input),
  deleteUser: (serverId: string, name: string, removeHome: boolean) =>
    call<SystemActionResult>("DeleteUser", serverId, name, removeHome),
  setUserPassword: (serverId: string, name: string, password: string) =>
    call<SystemActionResult>("SetUserPassword", serverId, name, password),
  setUserLocked: (serverId: string, name: string, locked: boolean) =>
    call<SystemActionResult>("SetUserLocked", serverId, name, locked),
  createGroup: (serverId: string, input: CreateGroupInput) =>
    call<SystemActionResult>("CreateGroup", serverId, input),
  deleteGroup: (serverId: string, name: string) =>
    call<SystemActionResult>("DeleteGroup", serverId, name),

  financeStatus: () => call<FinanceSyncStatus>("FinanceStatus"),
  financeConfigure: (clientId: string, clientSecret: string, sheetName: string) =>
    call<FinanceSyncStatus>("FinanceConfigure", clientId, clientSecret, sheetName),
  financeConnect: () => call<FinanceSyncStatus>("FinanceConnect"),
  financeDisconnect: () => call<FinanceSyncStatus>("FinanceDisconnect"),
  financeTestConnection: () => call<string>("FinanceTestConnection"),
  financeSyncNow: () => call<FinanceSyncStatus>("FinanceSyncNow"),
  financeSetStorage: (mode: string) => call<FinanceSyncStatus>("FinanceSetStorage", mode),
  financeSyncLog: () => call<FinanceSyncLogEntry[]>("FinanceSyncLog"),
  notesSyncStatus: () => call<NotesSyncStatus>("NotesSyncStatus"),
  notesSyncConfigure: (clientId: string, clientSecret: string, folderName: string) =>
    call<NotesSyncStatus>("NotesSyncConfigure", clientId, clientSecret, folderName),
  notesSyncConnect: () => call<NotesSyncStatus>("NotesSyncConnect"),
  notesSyncDisconnect: () => call<NotesSyncStatus>("NotesSyncDisconnect"),
  notesSyncTestConnection: () => call<string>("NotesSyncTestConnection"),
  notesSyncNow: () => call<NotesSyncStatus>("NotesSyncNow"),
  openTerminal: (sessionId: string, serverId: string, cols: number, rows: number) =>
    call<void>("OpenTerminal", sessionId, serverId, cols, rows),
  terminalWrite: (sessionId: string, data: string) =>
    call<void>("TerminalWrite", sessionId, data),
  terminalResize: (sessionId: string, cols: number, rows: number) =>
    call<void>("TerminalResize", sessionId, cols, rows),
  terminalClose: (sessionId: string) =>
    call<void>("TerminalClose", sessionId),
  serverFiles: (id: string, dir: string) =>
    call<FileEntry[]>("ServerFiles", id, dir),
  serverReadFile: (id: string, file: string) =>
    call<string>("ServerReadFile", id, file),
  serverWriteFile: (id: string, file: string, content: string) =>
    call<void>("ServerWriteFile", id, file, content),
  createServerFolder: (id: string, dir: string, name: string) =>
    call<string>("CreateServerFolder", id, dir, name),
  createServerFile: (id: string, dir: string, name: string) =>
    call<string>("CreateServerFile", id, dir, name),
  renameServerFile: (id: string, oldPath: string, newPath: string) =>
    call<void>("RenameServerFile", id, oldPath, newPath),
  deleteServerFile: (id: string, path: string) =>
    call<void>("DeleteServerFile", id, path),
  chmodServerFile: (id: string, path: string, mode: string) =>
    call<void>("ChmodServerFile", id, path, mode),
  uploadServerFile: (id: string, dir: string) =>
    call<string>("UploadServerFile", id, dir),
  uploadServerFolder: (id: string, dir: string) =>
    call<string>("UploadServerFolder", id, dir),
  copyServerFile: (id: string, source: string, destDir: string) =>
    call<string>("CopyServerFile", id, source, destDir),
  moveServerFile: (id: string, source: string, destDir: string) =>
    call<string>("MoveServerFile", id, source, destDir),
  downloadServerFile: (id: string, file: string) =>
    call<string>("DownloadServerFile", id, file),

  getDatabases: () => call<DatabaseRecord[]>("GetDatabases"),
  createDatabase: (input: DatabaseInput) =>
    call<DatabaseRecord>("CreateDatabase", input),
  updateDatabase: (id: string, input: DatabaseInput) =>
    call<DatabaseRecord>("UpdateDatabase", id, input),
  deleteDatabase: (id: string) => call<void>("DeleteDatabase", id),
  getDatabaseInfo: (id: string) => call<DatabaseInfo>("GetDatabaseInfo", id),
  getDatabaseSchemas: (id: string, database: string) =>
    call<string[]>("GetDatabaseSchemas", id, database),
  getDatabaseTables: (id: string, database: string, schema: string) =>
    call<TableInfo[]>("GetDatabaseTables", id, database, schema),
  runDatabaseQuery: (id: string, database: string, schema: string, statement: string) =>
    call<QueryResult>("RunDatabaseQuery", id, database, schema, statement),
  getDatabaseTableData: (
    id: string,
    database: string,
    schema: string,
    table: string,
    limit = 200,
  ) => call<QueryResult>("GetDatabaseTableData", id, database, schema, table, limit),
  getDatabaseTablePage: (
    id: string,
    database: string,
    schema: string,
    table: string,
    limit = 100,
    offset = 0,
  ) => call<QueryResult>("GetDatabaseTablePage", id, database, schema, table, limit, offset),
  getDatabaseTableSchema: (id: string, database: string, schema: string, table: string) =>
    call<DatabaseTableSchema>("GetDatabaseTableSchema", id, database, schema, table),
  updateDatabaseRow: (
    id: string,
    database: string,
    input: DatabaseRowUpdateInput,
  ) => call<DatabaseWriteResult>("UpdateDatabaseRow", id, database, input),
  insertDatabaseRow: (
    id: string,
    database: string,
    input: DatabaseRowInsertInput,
  ) => call<DatabaseWriteResult>("InsertDatabaseRow", id, database, input),
  testDatabaseConnection: (id: string) =>
    call<DatabaseTestResult>("TestDatabaseConnection", id),
  testDatabaseDraft: (id: string, input: DatabaseInput) =>
    call<DatabaseTestResult>("TestDatabaseDraft", id, input),
  exportDatabaseCSV: (id: string, database: string, schema: string, table: string) =>
    call<string>("ExportDatabaseCSV", id, database, schema, table),
  importDatabaseCSV: (
    id: string,
    database: string,
    schema: string,
    table: string,
    content: string,
  ) => call<number>("ImportDatabaseCSV", id, database, schema, table, content),
  createDatabaseTable: (
    id: string,
    database: string,
    schema: string,
    name: string,
    columns: { name: string; type: string }[],
  ) => call<void>("CreateDatabaseTable", id, database, schema, name, columns),
  getDatabaseRoles: (id: string, database: string) =>
    call<string[]>("GetDatabaseRoles", id, database),

  getDomains: (filter: DomainFilter = {}) =>
    call<DomainListResult>("GetDomains", filter),
  getDomain: (id: string) => call<DomainRecord>("GetDomain", id),
  createDomain: (input: DomainInput) => call<DomainRecord>("CreateDomain", input),
  updateDomain: (id: string, input: DomainInput) =>
    call<DomainRecord>("UpdateDomain", id, input),
  deleteDomain: (id: string) => call<void>("DeleteDomain", id),
  checkDomainName: (name: string) =>
    call<DomainNameCheck>("CheckDomainName", name),
  getDomainsSummary: () => call<DomainSummary>("GetDomainsSummary"),
  exportDomainsCSV: () => call<string>("ExportDomainsCSV"),
  saveDomainsCSV: () => call<string>("SaveDomainsCSV"),
  getDomainDetail: (id: string) => call<DomainDetail>("GetDomainDetail", id),
  checkDomainSSL: (id: string) => call<DomainSSLSummary>("CheckDomainSSL", id),
  lookupDomainRDAP: (id: string) => call<DomainRDAPResult>("LookupDomainRDAP", id),
  lookupDomainDNS: (id: string) => call<DomainDNSResult>("LookupDomainDNS", id),
  checkDomain: (id: string) => call<DomainDetail>("CheckDomain", id),
  getDomainAlerts: () => call<DomainAlert[]>("GetDomainAlerts"),
  dismissDomainAlert: (id: string) => call<void>("DismissDomainAlert", id),
  dismissDomainAlerts: (domainId: string) =>
    call<void>("DismissDomainAlerts", domainId),
  previewDomainImport: (text: string) =>
    call<DomainImportPreview>("PreviewDomainImport", text),
  importDomains: (text: string) => call<DomainJobStatus>("ImportDomains", text),
  checkAllDomains: () => call<DomainJobStatus>("CheckAllDomains"),
  cancelDomainJob: (jobId: string) => call<void>("CancelDomainJob", jobId),
  domainJob: (jobId: string) => call<DomainJobStatus>("DomainJob", jobId),

  getBackupJobs: () => call<BackupJob[]>("GetBackupJobs"),
  saveBackupJob: (input: BackupJobInput) => call<BackupJob>("SaveBackupJob", input),
  deleteBackupJob: (id: string) => call<void>("DeleteBackupJob", id),
  setBackupJobEnabled: (id: string, enabled: boolean) =>
    call<BackupJob>("SetBackupJobEnabled", id, enabled),
  getBackupsSummary: () => call<BackupsSummary>("GetBackupsSummary"),
  getBackupHistory: (filter: BackupHistoryFilter = {}) =>
    call<BackupHistoryResult>("GetBackupHistory", filter),
  getBackupRun: (id: string) => call<BackupRun>("GetBackupRun", id),
  runBackupJob: (id: string) => call<BackupRun>("RunBackupJob", id),
  cancelBackupRun: (id: string) => call<void>("CancelBackupRun", id),
  testBackupRun: (id: string) => call<BackupArchiveTestResult>("TestBackupRun", id),
  getMissedBackupJobs: () => call<BackupMissedDue[]>("GetMissedBackupJobs"),
  runAllDueBackups: () => call<BackupRun[]>("RunAllDueBackups"),
  previewBackupRetention: (jobId: string) =>
    call<BackupRetentionItem[]>("PreviewBackupRetention", jobId),
  cleanBackupRetention: (jobId: string, runIds: string[]) =>
    call<BackupRetentionResult>("CleanBackupRetention", jobId, runIds),
  testBackupSource: (input: BackupJobInput) =>
    call<BackupSourceCheck>("TestBackupSource", input),
  downloadBackupRun: (id: string) => call<BackupRun>("DownloadBackupRun", id),
  revealBackupRun: (id: string) => call<void>("RevealBackupRun", id),
  deleteBackupRun: (id: string, confirm: boolean) =>
    call<void>("DeleteBackupRun", id, confirm),
  startBackupRestore: (runId: string, input: BackupRestoreInput) =>
    call<BackupRestore>("StartBackupRestore", runId, input),
  cancelBackupRestore: (id: string) => call<void>("CancelBackupRestore", id),
  getBackupRestore: (id: string) => call<BackupRestore>("GetBackupRestore", id),
  listBackupRestores: (runId = "") => call<BackupRestore[]>("ListBackupRestores", runId),
  pickBackupFolder: () => call<string>("PickBackupFolder"),

  getNotes: () => call<NoteMeta[]>("GetNotes"),
  getNote: (id: string) => call<Note>("GetNote", id),
  createNote: (title = "", content = "", icon = "") =>
    call<Note>("CreateNote", title, content, icon),
  updateNote: (id: string, title: string, content: string, icon = "") =>
    call<Note>("UpdateNote", id, title, content, icon),
  deleteNote: (id: string) => call<void>("DeleteNote", id),
  createNoteIn: (folderId: string, title = "Untitled", content = "", icon = "notes") =>
    call<Note>("CreateNoteIn", folderId, title, content, icon),
  moveNote: (id: string, folderId: string) => call<void>("MoveNote", id, folderId),
  searchNotes: (query: string) => call<NoteSearchResult[]>("SearchNotes", query),
  getNoteFolders: () => call<NoteFolder[]>("GetNoteFolders"),
  createNoteFolder: (name: string, parentId = "") =>
    call<NoteFolder>("CreateNoteFolder", name, parentId),
  renameNoteFolder: (id: string, name: string) =>
    call<NoteFolder>("RenameNoteFolder", id, name),
  moveNoteFolder: (id: string, parentId: string) =>
    call<void>("MoveNoteFolder", id, parentId),
  deleteNoteFolder: (id: string, mode: "move" | "delete") =>
    call<void>("DeleteNoteFolder", id, mode),

  deployStatus: (serverId: string) => call<DeployStatus>("DeployStatus", serverId),
  deployHome: (serverId: string) => call<DeployHome>("DeployHome", serverId),
  deployAccessForProject: (serverId: string, projectId: string) =>
    call<DeployAccess>("DeployAccessForProject", serverId, projectId),
  deployExposeProject: (serverId: string, projectId: string, input: { mode: string; port?: number; domain?: string; appPort?: number; disablePort?: boolean }) =>
    call<DeployAccess>("DeployExposeProject", serverId, projectId, input),
  deployPreflight: (serverId: string, project: DeployProject) =>
    call<DeployPreflight>("DeployPreflight", serverId, project),
  deployDockerStatus: (serverId: string, projectId: string) =>
    call<DockerDeployStatus>("DeployDockerStatus", serverId, projectId),
  deployDockerLogs: (serverId: string, projectId: string, tail = 200) =>
    call<string>("DeployDockerLogs", serverId, projectId, tail),
  deployDockerStop: (serverId: string, projectId: string) =>
    call<void>("DeployDockerStop", serverId, projectId),
  deployDockerRemove: (serverId: string, projectId: string) =>
    call<void>("DeployDockerRemove", serverId, projectId),
  deployPythonStatus: (serverId: string, projectId: string) =>
    call<DeployPythonStatus>("DeployPythonStatus", serverId, projectId),
  deployPythonAction: (serverId: string, projectId: string, action: string) =>
    call<SystemActionResult>("DeployPythonAction", serverId, projectId, action),
  deployPythonLogs: (serverId: string, projectId: string, tail = 200) =>
    call<string>("DeployPythonLogs", serverId, projectId, tail),
  deployApplyPermissionFix: (serverId: string, project: DeployProject) =>
    call<string>("DeployApplyPermissionFix", serverId, project),

  deployRepositoryScan: (repository: string, branch = "") =>
    call<DeployRepoScan>("DeployRepositoryScan", repository, branch),
  saveDeployProject: (project: DeployProject) =>
    call<DeployProject>("SaveDeployProject", project),
  getDeployProject: (id: string) => call<DeployProject>("GetDeployProject", id),
  deleteDeployProject: (id: string, deleteServerFiles = false) =>
    call<void>("DeleteDeployProject", id, deleteServerFiles),
  startDeploy: (project: DeployProject) => call<DeployJob>("StartDeploy", project),
  redeployProject: (projectId: string) =>
    call<DeployJob>("RedeployProject", projectId),
  deployJob: (jobId: string) => call<DeployJob>("DeployJob", jobId),
  serverActiveDeployJob: (serverId: string) =>
    call<DeployJob>("ServerActiveDeployJob", serverId),
  deployHistory: (projectId: string, limit = 50, offset = 0) =>
    call<DeployRecord[]>("DeployHistory", projectId, limit, offset),
  testDeployService: (serverId: string, service: DeployServiceConfig) =>
    call<DeployServiceStatus>("TestDeployService", serverId, service),
  deployServiceStatuses: (serverId: string, services: DeployServiceConfig[]) =>
    call<DeployServiceStatus[]>("DeployServiceStatuses", serverId, services),
  deployScriptSuggestion: (stack: string) =>
    call<DeployScriptSuggestion>("DeployScriptSuggestion", stack),
  pickDeployZip: () => call<DeployZipScan>("PickDeployZip"),
  scanDeployZip: (path: string) => call<DeployZipScan>("ScanDeployZip", path),
  deployZip: (serverId: string, input: DeployZipInput) =>
    call<DeployResult>("DeployZip", serverId, input),
  deployRollback: (serverId: string, targetPath: string, rootFolder: string, release: string) =>
    call<DeployResult>("DeployRollback", serverId, targetPath, rootFolder, release),
  deployTemplate: (input: DeployTemplateInput) =>
    call<DeployTemplateResult>("DeployTemplate", input),
  generateDeployKey: (repository: string, title: string) =>
    call<DeployKeyResult>("GenerateDeployKey", repository, title),
  saveDeployKey: (privateKey: string, repository: string) =>
    call<string>("SaveDeployKey", privateKey, repository),
  connectGitHub: (token: string) => call<GitHubStatus>("ConnectGitHub", token),
  disconnectGitHub: () => call<void>("DisconnectGitHub"),
  addGitHubDeployKey: (repository: string, publicKey: string, title: string) =>
    call<void>("AddGitHubDeployKey", repository, publicKey, title),
  testGitHubConnection: (repository: string, publicKey: string) =>
    call<GitHubTestResult>("TestGitHubConnection", repository, publicKey),

  setOpenTabCount: (count: number) => call<void>("SetOpenTabCount", count),
  logClientError: (message: string, stack = "") =>
    call<void>("LogClientError", message, stack),
  quitApp: () => call<void>("QuitApp"),
  backupNow: () => call<BackupInfo>("BackupNow"),
  listBackups: () => call<BackupInfo[]>("ListBackups"),
  dataFolder: () => call<string>("DataFolder"),
  revealDataFolder: () => call<void>("RevealDataFolder"),

  agentState: (serverId: string) => call<AgentState>("AgentState", serverId),
  agentSaveProvider: (providerId: string, apiKey: string, baseUrl: string) =>
    call<AgentProviderStatus[]>("AgentSaveProvider", providerId, apiKey, baseUrl),
  agentDeleteProviderKey: (providerId: string) =>
    call<AgentProviderStatus[]>("AgentDeleteProviderKey", providerId),
  agentListModels: (providerId: string) =>
    call<AgentModelsResult>("AgentListModels", providerId),
  agentSaveSettings: (serverId: string, input: AgentServerSettingsInput) =>
    call<AgentServerSettings>("AgentSaveSettings", serverId, input),
  agentGetConversation: (serverId: string, conversationId: string) =>
    call<AgentConversationDetail>("AgentGetConversation", serverId, conversationId),
  agentSendMessage: (
    serverId: string,
    conversationId: string,
    text: string,
    attachments: AgentAttachmentInput[] = [],
    runId = "",
  ) => call<AgentConversationDetail>("AgentSendMessage", serverId, conversationId, text, attachments, runId),
  agentStop: (serverId: string, runId: string) => call<AgentStopResult>("AgentStop", serverId, runId),
  agentRenameConversation: (serverId: string, conversationId: string, title: string) =>
    call<void>("AgentRenameConversation", serverId, conversationId, title),
  agentDeleteConversation: (serverId: string, conversationId: string) =>
    call<void>("AgentDeleteConversation", serverId, conversationId),
  agentSearchConversations: (serverId: string, query: string, page = 1, pageSize = 10) =>
    call<AgentConversationPage>("AgentSearchConversations", serverId, query, page, pageSize),
  agentEditAndResend: (
    serverId: string,
    conversationId: string,
    messageId: string,
    text: string,
    attachments: AgentAttachmentInput[] = [],
    runId = "",
  ) => call<AgentConversationDetail>("AgentEditAndResend", serverId, conversationId, messageId, text, attachments, runId),
  agentResolveAction: (serverId: string, actionId: string, approve: boolean, confirmText: string) =>
    call<AgentConversationDetail>("AgentResolveAction", serverId, actionId, approve, confirmText),
  agentRollbackAction: (serverId: string, actionId: string) =>
    call<AgentConversationDetail>("AgentRollbackAction", serverId, actionId),
  agentAudit: (serverId: string, limit = 20, offset = 0) =>
    call<AgentAuditPage>("AgentAudit", serverId, limit, offset),
  agentExportAudit: (serverId: string) => call<string>("AgentExportAudit", serverId),
  agentConversations: (serverId: string, page = 1, pageSize = 10) =>
    call<AgentConversationPage>("AgentConversations", serverId, page, pageSize),
  agentSaveRule: (serverId: string, input: AgentRuleInput) =>
    call<AgentRule[]>("AgentSaveRule", serverId, input),
  agentDeleteRule: (serverId: string, ruleId: string) =>
    call<AgentRule[]>("AgentDeleteRule", serverId, ruleId),
};


export function errorMessage(e: unknown): string {
  if (e instanceof Error) {
    if (e.message === "backend_unavailable") return "backend_unavailable";
    return e.message.replace(/^Error:\s*/, "");
  }
  return String(e);
}

package agent

const (
	AccessRead   = "read"
	AccessWrite  = "write"
	AccessDeploy = "deploy"
	AccessDelete = "delete"

	RiskLow      = "low"
	RiskMedium   = "medium"
	RiskHigh     = "high"
	RiskCritical = "critical"

	ActionPending    = "pending"
	ActionDenied     = "denied"
	ActionExecuting  = "executing"
	ActionSucceeded  = "succeeded"
	ActionFailed     = "failed"
	ActionRolledBack = "rolled_back"

	KeychainService = "decora.agent.providers"
)

type ModuleInfo struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

var Modules = []ModuleInfo{
	{ID: "overview", Label: "Overview", Description: "Server health, load, disks and system details."},
	{ID: "quick_actions", Label: "Quick actions", Description: "Package updates, services, power, SSH, firewall and system tuning."},
	{ID: "pm2", Label: "PM2", Description: "PM2 processes: list, start, stop, restart, delete and install."},
	{ID: "runtimes", Label: "Runtimes", Description: "Node.js, Bun, Go and PHP versions."},
	{ID: "processes", Label: "Processes & services", Description: "Processes, systemd services and listening ports."},
	{ID: "terminal", Label: "Terminal", Description: "Run shell commands on the server."},
	{ID: "ssh_keys", Label: "SSH keys", Description: "List server SSH keys and install/remove Decora keys."},
	{ID: "files", Label: "Files", Description: "Browse, read, edit, rename, chmod and delete files."},
	{ID: "docker", Label: "Docker", Description: "Containers, images, volumes, networks, apps and prune."},
	{ID: "web_server", Label: "Web server", Description: "Nginx/Apache/Caddy services and sites."},
	{ID: "deploy", Label: "Deploy", Description: "Deploy projects, start/redeploy, rollback and manage sites."},
	{ID: "backups", Label: "Backups", Description: "Backup jobs, runs, retention and restores."},
	{ID: "databases", Label: "Databases", Description: "Opt-in saved database connections and SQL."},
	{ID: "cron", Label: "Cron jobs", Description: "User cron jobs and variables."},
	{ID: "users", Label: "Users", Description: "Users, groups and account locking."},
	{ID: "firewall", Label: "Firewall", Description: "UFW rules, defaults and firewall state."},
	{ID: "chat", Label: "Decora Chat", Description: "Conversation history, model selection, owner rules and settings."},
}

func validModule(id string) bool {
	for _, m := range Modules {
		if m.ID == id {
			return true
		}
	}
	return false
}

type Permission struct {
	Read   bool `json:"read"`
	Write  bool `json:"write"`
	Deploy bool `json:"deploy"`
	Delete bool `json:"delete"`
}

type Permissions map[string]Permission

type ModelOption struct {
	ID               string  `json:"id"`
	Label            string  `json:"label"`
	InputPerMillion  float64 `json:"inputPerMillion,omitempty"`
	OutputPerMillion float64 `json:"outputPerMillion,omitempty"`
	SupportsImages   bool    `json:"supportsImages"`
}

type AttachmentInput struct {
	Kind string `json:"kind"` // image or file
	Name string `json:"name"`
	Mime string `json:"mime,omitempty"`
	Data string `json:"data"` // base64 for images, redacted text for files
}

type ProviderStatus struct {
	ID             string        `json:"id"`
	Label          string        `json:"label"`
	Kind           string        `json:"kind"`
	Description    string        `json:"description"`
	Configured     bool          `json:"configured"`
	KeyStored      bool          `json:"keyStored"`
	Custom         bool          `json:"custom"`
	RequiresKey    bool          `json:"requiresKey"`
	BaseURL        string        `json:"baseUrl"`
	DefaultBaseURL string        `json:"defaultBaseUrl"`
	DefaultModels  []ModelOption `json:"defaultModels"`
}

type ModelsResult struct {
	Provider string        `json:"provider"`
	Models   []ModelOption `json:"models"`
	Warning  string        `json:"warning,omitempty"`
}

type ServerSettings struct {
	ServerID           string      `json:"serverId"`
	Provider           string      `json:"provider"`
	Model              string      `json:"model"`
	Effort             string      `json:"effort"`
	TokenCap           int         `json:"tokenCap"`
	CostCapUSD         float64     `json:"costCapUsd"`
	Permissions        Permissions `json:"permissions"`
	DatabaseAllowlist  []string    `json:"databaseAllowlist"`
	SensitiveBlocklist []string    `json:"sensitiveBlocklist"`
	UpdatedAt          string      `json:"updatedAt,omitempty"`
}

type ServerSettingsInput struct {
	Provider           string      `json:"provider"`
	Model              string      `json:"model"`
	Effort             string      `json:"effort"`
	TokenCap           int         `json:"tokenCap"`
	CostCapUSD         float64     `json:"costCapUsd"`
	Permissions        Permissions `json:"permissions"`
	DatabaseAllowlist  []string    `json:"databaseAllowlist"`
	SensitiveBlocklist []string    `json:"sensitiveBlocklist"`
}

type DatabaseChoice struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Engine       string `json:"engine"`
	DatabaseName string `json:"databaseName"`
	ServerID     string `json:"serverId,omitempty"`
}

type UsageSummary struct {
	MonthTokens int     `json:"monthTokens"`
	MonthCost   float64 `json:"monthCostUsd"`
	TokenCap    int     `json:"tokenCap"`
	CostCapUSD  float64 `json:"costCapUsd"`
	Exhausted   bool    `json:"exhausted"`
}

type Rule struct {
	ID        string `json:"id"`
	ServerID  string `json:"serverId"`
	Kind      string `json:"kind"` // want or avoid
	Body      string `json:"body"`
	Position  int    `json:"position"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type RuleInput struct {
	ID   string `json:"id,omitempty"`
	Kind string `json:"kind"`
	Body string `json:"body"`
}

type ConversationPage struct {
	Conversations []ConversationSummary `json:"conversations"`
	Total         int                   `json:"total"`
	Page          int                   `json:"page"`
	PageSize      int                   `json:"pageSize"`
	HasMore       bool                  `json:"hasMore"`
}

type ConversationSummary struct {
	ID           string `json:"id"`
	ServerID     string `json:"serverId"`
	Title        string `json:"title"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
	MessageCount int    `json:"messageCount"`
	PendingCount int    `json:"pendingCount"`
}

type ChatMessageView struct {
	ID             string  `json:"id"`
	ConversationID string  `json:"conversationId"`
	Role           string  `json:"role"`
	Content        string  `json:"content"`
	TokensIn       int     `json:"tokensIn"`
	TokensOut      int     `json:"tokensOut"`
	CostUSD        float64 `json:"costUsd"`
	Model          string  `json:"model"`
	CreatedAt      string  `json:"createdAt"`
}

type ActionView struct {
	ID              string `json:"id"`
	ConversationID  string `json:"conversationId,omitempty"`
	ServerID        string `json:"serverId"`
	Tool            string `json:"tool"`
	Module          string `json:"module"`
	Access          string `json:"access"`
	Title           string `json:"title"`
	Reason          string `json:"reason"`
	Arguments       string `json:"arguments"`
	Preview         string `json:"preview"`
	Diff            string `json:"diff,omitempty"`
	Risk            string `json:"risk"`
	Destructive     bool   `json:"destructive"`
	BeforeState     string `json:"beforeState,omitempty"`
	AfterState      string `json:"afterState,omitempty"`
	Result          string `json:"result,omitempty"`
	HealthStatus    string `json:"healthStatus,omitempty"`
	Status          string `json:"status"`
	Error           string `json:"error,omitempty"`
	RollbackSupport bool   `json:"rollbackSupported"`
	CreatedAt       string `json:"createdAt"`
	DecidedAt       string `json:"decidedAt,omitempty"`
	CompletedAt     string `json:"completedAt,omitempty"`
	RolledBackAt    string `json:"rolledBackAt,omitempty"`
}

type ConversationDetail struct {
	Conversation ConversationSummary `json:"conversation"`
	Messages     []ChatMessageView   `json:"messages"`
	Actions      []ActionView        `json:"actions"`
}

type AuditEvent struct {
	ID             string `json:"id"`
	ServerID       string `json:"serverId"`
	ConversationID string `json:"conversationId,omitempty"`
	ActionID       string `json:"actionId,omitempty"`
	Kind           string `json:"kind"`
	Module         string `json:"module,omitempty"`
	Tool           string `json:"tool,omitempty"`
	Summary        string `json:"summary"`
	Reason         string `json:"reason,omitempty"`
	Decision       string `json:"decision,omitempty"`
	Risk           string `json:"risk,omitempty"`
	BeforeData     string `json:"beforeData,omitempty"`
	AfterData      string `json:"afterData,omitempty"`
	Result         string `json:"result,omitempty"`
	Error          string `json:"error,omitempty"`
	Health         string `json:"health,omitempty"`
	Statement      string `json:"statement,omitempty"`
	Rows           int    `json:"rows"`
	DurationMs     int64  `json:"durationMs"`
	CreatedAt      string `json:"createdAt"`
}

type AuditPage struct {
	Events  []AuditEvent `json:"events"`
	Total   int          `json:"total"`
	Limit   int          `json:"limit"`
	Offset  int          `json:"offset"`
	HasMore bool         `json:"hasMore"`
}

type State struct {
	ServerID           string                `json:"serverId"`
	Providers          []ProviderStatus      `json:"providers"`
	Settings           ServerSettings        `json:"settings"`
	Modules            []ModuleInfo          `json:"modules"`
	Databases          []DatabaseChoice      `json:"databases"`
	Conversations      []ConversationSummary `json:"conversations"`
	ConversationsTotal int                   `json:"conversationsTotal"`
	Rules              []Rule                `json:"rules"`
	Active             *ConversationDetail   `json:"active,omitempty"`
	Usage              UsageSummary          `json:"usage"`
	PendingActions     int                   `json:"pendingActions"`
}

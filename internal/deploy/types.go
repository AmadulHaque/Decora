package deploy

type StackSpec struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
}

var Stacks = []StackSpec{
	{ID: "laravel", Label: "Laravel", Description: "PHP framework with Artisan, queues and migrations.", Icon: "layers"},
	{ID: "nextjs", Label: "Next.js", Description: "React framework with server rendering or static export.", Icon: "globe"},
	{ID: "wordpress", Label: "WordPress", Description: "PHP content sites, themes and plugins.", Icon: "edit"},
	{ID: "go", Label: "Go", Description: "Compiled Go binary or web service.", Icon: "terminal"},
	{ID: "rust", Label: "Rust", Description: "Compiled Cargo binary or web service.", Icon: "gear"},
	{ID: "rails", Label: "Ruby on Rails", Description: "Ruby web app with migrations and assets.", Icon: "notes"},
	{ID: "spring", Label: "Spring Boot", Description: "Java or Kotlin service built with Maven or Gradle.", Icon: "bolt"},
	{ID: "dotnet", Label: ".NET", Description: "ASP.NET Core app published with dotnet.", Icon: "code"},
	{ID: "node", Label: "Node.js", Description: "JavaScript or TypeScript server and npm scripts.", Icon: "package"},
	{ID: "python", Label: "Python", Description: "Django, Flask, FastAPI or other WSGI apps.", Icon: "activity"},
	{ID: "php", Label: "PHP", Description: "Plain PHP apps and Composer projects.", Icon: "code"},
	{ID: "static", Label: "Static site", Description: "Prebuilt HTML, CSS and browser assets.", Icon: "file"},
}

type Deployment struct {
	ID             string `json:"id"`
	ServerID       string `json:"serverId"`
	Source         string `json:"source"`
	Stack          string `json:"stack"`
	Mode           string `json:"mode"`
	TargetPath     string `json:"targetPath"`
	RootFolder     string `json:"rootFolder"`
	Repository     string `json:"repository"`
	Branch         string `json:"branch"`
	BeforeScript   string `json:"beforeScript"`
	AfterScript    string `json:"afterScript"`
	HealthCheckURL string `json:"healthCheckUrl"`
	KeepReleases   int    `json:"keepReleases"`
	Environment    string `json:"environment"`
	Status         string `json:"status"`
	Message        string `json:"message"`
	Release        string `json:"release"`
	Output         string `json:"output"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

type DeployRelease struct {
	ID         string `json:"id"`
	ServerID   string `json:"serverId"`
	TargetPath string `json:"targetPath"`
	RootFolder string `json:"rootFolder"`
	Release    string `json:"release"`
	Active     bool   `json:"active"`
	CreatedAt  string `json:"createdAt"`
}

type GitHubStatus struct {
	Connected bool   `json:"connected"`
	Login     string `json:"login"`
}

type DeployStatus struct {
	Deployments []Deployment    `json:"deployments"`
	Releases    []DeployRelease `json:"releases"`
	GitHub      GitHubStatus    `json:"github"`
	Stacks      []StackSpec     `json:"stacks"`
}

type DeployZipScan struct {
	Path            string   `json:"path"`
	Name            string   `json:"name"`
	Size            int64    `json:"size"`
	FileCount       int      `json:"fileCount"`
	Stack           string   `json:"stack"`
	StackLabel      string   `json:"stackLabel"`
	DetectedSignals []string `json:"detectedSignals"`
	ArchiveRoot     string   `json:"archiveRoot"`
	SuggestedFolder string   `json:"suggestedFolder"`
}

type DeployZipInput struct {
	SourcePath     string `json:"sourcePath"`
	TargetPath     string `json:"targetPath"`
	RootFolder     string `json:"rootFolder"`
	Stack          string `json:"stack"`
	Mode           string `json:"mode"`
	BeforeScript   string `json:"beforeScript"`
	AfterScript    string `json:"afterScript"`
	HealthCheckURL string `json:"healthCheckUrl"`
	KeepReleases   int    `json:"keepReleases"`
}

type DeployResult struct {
	Success    bool        `json:"success"`
	Message    string      `json:"message"`
	Output     string      `json:"output"`
	ExitCode   int         `json:"exitCode"`
	Release    string      `json:"release"`
	Deployment *Deployment `json:"deployment,omitempty"`
}

type DeployTemplateInput struct {
	Stack          string `json:"stack"`
	Mode           string `json:"mode"`
	Repository     string `json:"repository"`
	Branch         string `json:"branch"`
	TargetPath     string `json:"targetPath"`
	RootFolder     string `json:"rootFolder"`
	BeforeScript   string `json:"beforeScript"`
	AfterScript    string `json:"afterScript"`
	HealthCheckURL string `json:"healthCheckUrl"`
	KeepReleases   int    `json:"keepReleases"`
}

type DeployTemplateResult struct {
	WorkflowPath string `json:"workflowPath"`
	Workflow     string `json:"workflow"`
	ScriptPath   string `json:"scriptPath"`
	Script       string `json:"script"`
}

type DeployKeyResult struct {
	Repository  string `json:"repository"`
	Title       string `json:"title"`
	PublicKey   string `json:"publicKey"`
	PrivateKey  string `json:"privateKey"`
	Fingerprint string `json:"fingerprint"`
}

type GitHubTestResult struct {
	OK        bool   `json:"ok"`
	Connected bool   `json:"connected"`
	Message   string `json:"message"`
}

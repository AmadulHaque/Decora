package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"

	"decora/internal/backups"
	"decora/internal/databases"
	"decora/internal/dbstudio"
	"decora/internal/deploy"
	"decora/internal/remote"
	"decora/internal/sshkeys"
)

type OverviewAPI interface {
	Overview(ctx context.Context, serverID string) (remote.Overview, error)
}

type QuickAPI interface {
	QuickActionsStatus(ctx context.Context, serverID string) (remote.QuickActionsStatus, error)
	QuickAction(ctx context.Context, serverID, action string, params map[string]string) (remote.QuickActionResult, error)
}

type Pm2API interface {
	Pm2Status(ctx context.Context, serverID string) (remote.Pm2Status, error)
	Pm2Action(ctx context.Context, serverID string, in remote.Pm2ActionInput) (remote.SystemActionResult, error)
}

type RuntimesAPI interface {
	RuntimesStatus(ctx context.Context, serverID string) (remote.RuntimesStatus, error)
	InstallRuntimeVersion(ctx context.Context, serverID string, in remote.InstallRuntimeInput) (remote.SystemActionResult, error)
	SetRuntimeDefault(ctx context.Context, serverID, runtime, version string) (remote.SystemActionResult, error)
	UninstallRuntimeVersion(ctx context.Context, serverID, runtime, version string) (remote.SystemActionResult, error)
}

type ProcessesAPI interface {
	ProcessesStatus(ctx context.Context, serverID string) (remote.ProcessesStatus, error)
	ProcessDetails(ctx context.Context, serverID string, pid int) (string, error)
	ProcessAction(ctx context.Context, serverID string, pid int, action string) (remote.SystemActionResult, error)
	ServicesStatus(ctx context.Context, serverID string) (remote.ServicesStatus, error)
	ServiceAction(ctx context.Context, serverID, name, action string) (remote.SystemActionResult, error)
	ListeningPorts(ctx context.Context, serverID string) ([]remote.ListeningPortInfo, error)
}

type TerminalAPI interface {
	Section(ctx context.Context, serverID, section string) (string, error)
	Exec(ctx context.Context, serverID, command string) (remote.TerminalResult, error)
}

type SSHServerAPI interface {
	ListSSHKeys(ctx context.Context, serverID, folder string) ([]remote.RemoteSSHKey, error)
	ReadSSHKey(ctx context.Context, serverID, path string) (string, error)
}

type SSHKeysAPI interface {
	List(ctx context.Context) ([]sshkeys.Key, error)
	Get(ctx context.Context, id string) (sshkeys.Key, error)
	Install(ctx context.Context, keyID, serverID, remoteUser string) (sshkeys.InstallResult, error)
	Remove(ctx context.Context, keyID, serverID, remoteUser string) (sshkeys.InstallResult, error)
}

type FilesAPI interface {
	Files(ctx context.Context, serverID, dir string) ([]remote.FileEntry, error)
	ReadFile(ctx context.Context, serverID, file string) (string, error)
	WriteFile(ctx context.Context, serverID, file, content string) error
	CreateFolder(ctx context.Context, serverID, dir, name string) (string, error)
	DeleteFile(ctx context.Context, serverID, targetPath string) error
	RenameFile(ctx context.Context, serverID, oldPath, newPath string) error
	ChmodFile(ctx context.Context, serverID, targetPath, mode string) error
	DownloadFile(ctx context.Context, serverID, file string) ([]byte, error)
}

type DockerAPI interface {
	DockerStatus(ctx context.Context, serverID string) (remote.DockerStatus, error)
	DockerAction(ctx context.Context, serverID string, in remote.DockerActionInput) (remote.SystemActionResult, error)
}

type WebAPI interface {
	WebServerStatus(ctx context.Context, serverID string) (remote.WebServerStatus, error)
	WebServerAction(ctx context.Context, serverID, action, name string) (remote.WebServerActionResult, error)
	AddWebServerSite(ctx context.Context, serverID string, in remote.WebServerAddSiteInput) (remote.WebServerActionResult, error)
	DeleteWebServerSite(ctx context.Context, serverID, name string) (remote.WebServerActionResult, error)
	PreviewWebServerSite(in remote.WebServerAddSiteInput) (string, error)
}

type DeployAPI interface {
	DeployStatus(ctx context.Context, serverID string) (deploy.DeployStatus, error)
	ListDeployProjects(ctx context.Context, serverID string) ([]deploy.DeployProject, error)
	GetDeployProject(ctx context.Context, id string) (deploy.DeployProject, error)
	StartDeploy(ctx context.Context, project deploy.DeployProject) (deploy.DeployJob, error)
	RedeployProject(ctx context.Context, projectID string) (deploy.DeployJob, error)
	DeployRollback(ctx context.Context, serverID, targetPath, rootFolder, release string) (deploy.DeployResult, error)
	DeleteDeployProject(ctx context.Context, id string, deleteServerFiles bool) error
}

type BackupsAPI interface {
	ListJobs(ctx context.Context) ([]backups.Job, error)
	History(ctx context.Context, filter backups.HistoryFilter) (backups.HistoryResult, error)
	RunNow(ctx context.Context, jobID string) (backups.Run, error)
	SetJobEnabled(ctx context.Context, id string, enabled bool) (backups.Job, error)
	DeleteJob(ctx context.Context, id string) error
	StartRestore(ctx context.Context, runID string, input backups.RestoreInput) (backups.Restore, error)
	ListRestores(ctx context.Context, runID string) ([]backups.Restore, error)
}

type SavedDatabasesAPI interface {
	List(ctx context.Context) ([]databases.Database, error)
}

type DatabaseStudioAPI interface {
	Query(ctx context.Context, id, database, schema, statement string) (dbstudio.QueryResult, error)
	QueryReadOnly(ctx context.Context, id, database, schema, statement string) (dbstudio.QueryResult, error)
	Info(ctx context.Context, id string) (dbstudio.Info, error)
	Tables(ctx context.Context, id, database, schema string) ([]dbstudio.TableInfo, error)
}

type DatabaseEnginesAPI interface {
	DatabasesStatus(ctx context.Context, serverID, engine string) (remote.DatabasesStatus, error)
	DatabaseAction(ctx context.Context, serverID, engine, action string) (remote.SystemActionResult, error)
}

type CronAPI interface {
	CronStatus(ctx context.Context, serverID, user string) (remote.CronStatus, error)
	AddCronJob(ctx context.Context, serverID, user string, in remote.CronJobInput) (remote.SystemActionResult, error)
	DeleteCronJob(ctx context.Context, serverID, user string, line, commentLine int) (remote.SystemActionResult, error)
}

type UsersAPI interface {
	UsersStatus(ctx context.Context, serverID string) (remote.UsersStatus, error)
	SudoRules(ctx context.Context, serverID string) (string, error)
	UserSessions(ctx context.Context, serverID string) ([]remote.SessionInfo, error)
	CreateUser(ctx context.Context, serverID string, in remote.CreateUserInput) (remote.SystemActionResult, error)
	UpdateUser(ctx context.Context, serverID string, in remote.UpdateUserInput) (remote.SystemActionResult, error)
	DeleteUser(ctx context.Context, serverID, name string, removeHome bool) (remote.SystemActionResult, error)
	SetUserLocked(ctx context.Context, serverID, name string, locked bool) (remote.SystemActionResult, error)
	CreateGroup(ctx context.Context, serverID string, in remote.CreateGroupInput) (remote.SystemActionResult, error)
	DeleteGroup(ctx context.Context, serverID, name string) (remote.SystemActionResult, error)
}

type FirewallAPI interface {
	FirewallStatus(ctx context.Context, serverID string) (remote.FirewallStatus, error)
	FirewallAction(ctx context.Context, serverID string, in remote.FirewallActionInput) (remote.SystemActionResult, error)
}

type Deps struct {
	Overview  OverviewAPI
	Quick     QuickAPI
	Pm2       Pm2API
	Runtimes  RuntimesAPI
	Processes ProcessesAPI
	Terminal  TerminalAPI
	SSHServer SSHServerAPI
	SSHKeys   SSHKeysAPI
	Files     FilesAPI
	Docker    DockerAPI
	Web       WebAPI
	Deploy    DeployAPI
	Backups   BackupsAPI
	Databases SavedDatabasesAPI
	Studio    DatabaseStudioAPI
	DBEngines DatabaseEnginesAPI
	Cron      CronAPI
	Users     UsersAPI
	Firewall  FirewallAPI
}

type Preview struct {
	Title       string `json:"title"`
	Summary     string `json:"summary"`
	Risk        string `json:"risk"`
	Destructive bool   `json:"destructive"`
	Diff        string `json:"diff,omitempty"`
	Before      string `json:"-"`
}

type Tool struct {
	Name          string
	Module        string
	Access        string
	Description   string
	Params        map[string]any
	Mutating      bool
	Preview       func(ctx context.Context, serverID string, args map[string]any) (Preview, error)
	Execute       func(ctx context.Context, serverID string, args map[string]any) (any, error)
	Rollback      func(ctx context.Context, serverID string, args map[string]any, before string) error
	DynamicAccess func(args map[string]any) (access string, destructive bool)
}

func objectSchema(properties map[string]any, required ...string) map[string]any {
	schema := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func strProp(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}
func intProp(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func boolProp(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func strArrayProp(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}

func argString(args map[string]any, key string) string {
	value, _ := args[key]
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case float64:
		return fmt.Sprintf("%.0f", typed)
	case int:
		return fmt.Sprintf("%d", typed)
	}
	return ""
}

func argRawString(args map[string]any, key string) string {
	value, _ := args[key]
	if typed, ok := value.(string); ok {
		return typed
	}
	return argString(args, key)
}

func argInt(args map[string]any, key string) int {
	value, _ := args[key]
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	case json.Number:
		n, _ := typed.Int64()
		return int(n)
	case string:
		var n int
		_, _ = fmt.Sscanf(typed, "%d", &n)
		return n
	}
	return 0
}

func argBool(args map[string]any, key string) bool {
	value, _ := args[key]
	typed, _ := value.(bool)
	return typed
}

func argStringSlice(args map[string]any, key string) []string {
	value, _ := args[key]
	list, _ := value.([]any)
	out := []string{}
	for _, item := range list {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	if raw, ok := value.([]string); ok {
		out = append(out, raw...)
	}
	return out
}

func argMap(args map[string]any, key string) map[string]string {
	out := map[string]string{}
	value, _ := args[key]
	if m, ok := value.(map[string]any); ok {
		for k, v := range m {
			if s, ok := v.(string); ok {
				out[k] = s
			} else {
				out[k] = fmt.Sprintf("%v", v)
			}
		}
	}
	return out
}

func simplePreview(title, summary, risk string, destructive bool) Preview {
	return Preview{Title: title, Summary: summary, Risk: risk, Destructive: destructive}
}

func mutating(t *Tool, access, risk string, destructive bool, preview func(context.Context, string, map[string]any) (Preview, error), execute func(context.Context, string, map[string]any) (any, error), rollback ...func(context.Context, string, map[string]any, string) error) *Tool {
	t.Access = access
	t.Mutating = true
	t.Preview = preview
	t.Execute = execute
	if len(rollback) > 0 {
		t.Rollback = rollback[0]
	}
	return t
}

func (s *Service) buildTools() map[string]*Tool {
	tools := map[string]*Tool{}
	add := func(t *Tool) { tools[t.Name] = t }

	add(&Tool{
		Name: "overview_get", Module: "overview", Access: AccessRead,
		Description: "Read server overview: hostname, OS, load, CPU, memory, disks, network and service states.",
		Params:      objectSchema(map[string]any{}),
		Execute: func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			if s.deps.Overview == nil {
				return nil, errors.New("overview service is unavailable")
			}
			return s.deps.Overview.Overview(ctx, serverID)
		},
	})

	add(&Tool{
		Name: "quick_actions_status", Module: "quick_actions", Access: AccessRead,
		Description: "List quick actions with current values and availability.",
		Params:      objectSchema(map[string]any{}),
		Execute: func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			if s.deps.Quick == nil {
				return nil, errors.New("quick actions service is unavailable")
			}
			return s.deps.Quick.QuickActionsStatus(ctx, serverID)
		},
	})
	if s.deps.Quick != nil {
		add(mutating(&Tool{
			Name: "quick_action_run", Module: "quick_actions",
			Description: "Run a quick action by id (for example updates, restart_service, reboot, firewall, swap).",
			Params: objectSchema(map[string]any{
				"action": strProp("Quick action id from quick_actions_status"),
				"params": map[string]any{"type": "object", "description": "Action parameters", "additionalProperties": map[string]any{"type": "string"}},
			}, "action"),
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				action := argString(args, "action")
				if action == "" {
					return Preview{}, errors.New("action is required")
				}
				risk, destructive := quickActionRisk(action)
				return simplePreview("Quick action: "+action, "Run quick action "+action+" with the supplied parameters.", risk, destructive), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Quick.QuickAction(ctx, serverID, argString(args, "action"), argMap(args, "params"))
			},
		))
	}

	add(&Tool{
		Name: "pm2_list", Module: "pm2", Access: AccessRead,
		Description: "List PM2 processes, runtime, installed state and saved state.",
		Params:      objectSchema(map[string]any{}),
		Execute: func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			if s.deps.Pm2 == nil {
				return nil, errors.New("PM2 service is unavailable")
			}
			return s.deps.Pm2.Pm2Status(ctx, serverID)
		},
	})
	if s.deps.Pm2 != nil {
		add(mutating(&Tool{
			Name: "pm2_action", Module: "pm2",
			Description: "Manage PM2: install, uninstall, restart, start, stop, delete, start-new, logs.",
			Params: objectSchema(map[string]any{
				"action": strProp("PM2 action: install, uninstall, restart, start, stop, delete, start-new, logs"),
				"name":   strProp("Process name"),
				"runner": strProp("Runner for start-new: node or bun"),
				"script": strProp("Script file for start-new"),
				"args":   strProp("Arguments"),
				"cwd":    strProp("Working directory"),
			}, "action"),
			DynamicAccess: func(args map[string]any) (string, bool) {
				action := strings.ToLower(argString(args, "action"))
				switch action {
				case "delete", "uninstall":
					return AccessDelete, true
				case "stop":
					return AccessWrite, false
				}
				return AccessWrite, false
			},
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				action := strings.ToLower(argString(args, "action"))
				name := argString(args, "name")
				destructive := action == "delete" || action == "uninstall"
				risk := RiskMedium
				if destructive {
					risk = RiskHigh
				}
				return simplePreview("PM2 "+action+" "+(name), "PM2 action "+action+" on "+firstNonEmpty(name, "server PM2"), risk, destructive), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Pm2.Pm2Action(ctx, serverID, remote.Pm2ActionInput{
					Action: argString(args, "action"), Name: argString(args, "name"), Runner: argString(args, "runner"),
					Script: argString(args, "script"), Args: argString(args, "args"), Cwd: argString(args, "cwd"),
				})
			},
		))
	}

	add(&Tool{
		Name: "runtimes_list", Module: "runtimes", Access: AccessRead,
		Description: "List runtimes and installed versions (Node.js, Bun, Go, PHP).",
		Params:      objectSchema(map[string]any{}),
		Execute: func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			if s.deps.Runtimes == nil {
				return nil, errors.New("runtimes service is unavailable")
			}
			return s.deps.Runtimes.RuntimesStatus(ctx, serverID)
		},
	})
	if s.deps.Runtimes != nil {
		add(mutating(&Tool{
			Name: "runtime_install", Module: "runtimes",
			Description: "Install a runtime version (node, bun, go, php).",
			Params: objectSchema(map[string]any{
				"runtime": strProp("node, bun, go or php"), "version": strProp("Version to install"), "user": strProp("User for bun"),
			}, "runtime", "version"),
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Install "+argString(args, "runtime")+" "+argString(args, "version"),
					"Install runtime "+argString(args, "runtime")+" version "+argString(args, "version")+" on the server.", RiskMedium, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Runtimes.InstallRuntimeVersion(ctx, serverID, remote.InstallRuntimeInput{
					Runtime: argString(args, "runtime"), Version: argString(args, "version"), User: argString(args, "user"),
				})
			},
		))
		add(mutating(&Tool{
			Name: "runtime_set_default", Module: "runtimes",
			Description: "Set the default version of a runtime.",
			Params:      objectSchema(map[string]any{"runtime": strProp("Runtime id"), "version": strProp("Version")}, "runtime", "version"),
		}, AccessWrite, RiskLow, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Set "+argString(args, "runtime")+" default", "Make version "+argString(args, "version")+" the default for "+argString(args, "runtime")+".", RiskLow, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Runtimes.SetRuntimeDefault(ctx, serverID, argString(args, "runtime"), argString(args, "version"))
			},
		))
		add(mutating(&Tool{
			Name: "runtime_uninstall", Module: "runtimes",
			Description: "Uninstall a runtime version.",
			Params:      objectSchema(map[string]any{"runtime": strProp("Runtime id"), "version": strProp("Version")}, "runtime", "version"),
		}, AccessDelete, RiskHigh, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Uninstall "+argString(args, "runtime")+" "+argString(args, "version"),
					"Remove runtime "+argString(args, "runtime")+" version "+argString(args, "version")+" from the server.", RiskHigh, true), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Runtimes.UninstallRuntimeVersion(ctx, serverID, argString(args, "runtime"), argString(args, "version"))
			},
		))
	}

	addRead := func(name, module, description string, params map[string]any, exec func(context.Context, string, map[string]any) (any, error)) {
		add(&Tool{Name: name, Module: module, Access: AccessRead, Description: description, Params: params, Execute: exec})
	}
	if s.deps.Processes != nil {
		addRead("processes_list", "processes", "List processes sorted by CPU.", objectSchema(map[string]any{}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Processes.ProcessesStatus(ctx, serverID)
		})
		addRead("services_list", "processes", "List systemd services.", objectSchema(map[string]any{}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Processes.ServicesStatus(ctx, serverID)
		})
		addRead("ports_list", "processes", "List listening ports.", objectSchema(map[string]any{}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Processes.ListeningPorts(ctx, serverID)
		})
		addRead("service_status", "processes", "Show status for a systemd service.", objectSchema(map[string]any{"name": strProp("Service name")}, "name"), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Processes.ServiceAction(ctx, serverID, argString(args, "name"), "status")
		})
		add(mutating(&Tool{
			Name: "process_action", Module: "processes",
			Description: "Send a signal to a process: term, kill, stop, cont.",
			Params:      objectSchema(map[string]any{"pid": intProp("Process id"), "action": strProp("term, kill, stop or cont")}, "pid", "action"),
			DynamicAccess: func(args map[string]any) (string, bool) {
				action := strings.ToLower(argString(args, "action"))
				if action == "kill" || action == "term" {
					return AccessDelete, true
				}
				return AccessWrite, false
			},
		}, AccessWrite, RiskHigh, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				action := strings.ToLower(argString(args, "action"))
				destructive := action == "kill" || action == "term"
				risk := RiskMedium
				if destructive {
					risk = RiskHigh
				}
				return simplePreview("Process "+action, fmt.Sprintf("Send %s to PID %d.", action, argInt(args, "pid")), risk, destructive), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Processes.ProcessAction(ctx, serverID, argInt(args, "pid"), argString(args, "action"))
			},
		))
		add(mutating(&Tool{
			Name: "service_action", Module: "processes",
			Description: "Control a systemd service: start, stop, restart, reload, enable, disable.",
			Params:      objectSchema(map[string]any{"name": strProp("Service name"), "action": strProp("Action")}, "name", "action"),
			DynamicAccess: func(args map[string]any) (string, bool) {
				action := strings.ToLower(argString(args, "action"))
				if action == "disable" {
					return AccessDelete, false
				}
				return AccessWrite, false
			},
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				action := strings.ToLower(argString(args, "action"))
				risk := RiskMedium
				if action == "stop" || action == "disable" {
					risk = RiskHigh
				}
				return simplePreview(action+" "+argString(args, "name"), "Run systemctl "+action+" for "+argString(args, "name")+".", risk, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Processes.ServiceAction(ctx, serverID, argString(args, "name"), argString(args, "action"))
			},
		))
	} else {
		// Keep the read tool names visible in schemas even if a dependency is omitted in tests.
		for _, name := range []string{"processes_list", "services_list", "ports_list", "service_status"} {
			addRead(name, "processes", "Read processes/services/ports.", objectSchema(map[string]any{}), func(context.Context, string, map[string]any) (any, error) {
				return nil, errors.New("processes service is unavailable")
			})
		}
	}

	if s.deps.Terminal != nil {
		addRead("terminal_section", "terminal", "Read a predefined terminal section (system, disk, network, etc.).", objectSchema(map[string]any{"section": strProp("Section id")}, "section"), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Terminal.Section(ctx, serverID, argString(args, "section"))
		})
		add(mutating(&Tool{
			Name: "terminal_exec", Module: "terminal",
			Description: "Execute a shell command on the server. Use dry_run first for risky commands.",
			Params:      objectSchema(map[string]any{"command": strProp("Exact shell command to run")}, "command"),
		}, AccessWrite, RiskHigh, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				command := argString(args, "command")
				if command == "" {
					return Preview{}, errors.New("command is required")
				}
				if err := validateTerminalCredentialCommand(command); err != nil {
					return Preview{}, err
				}
				risk, destructive := commandRisk(command)
				return simplePreview("Run command", "```sh\n"+command+"\n```", risk, destructive), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				command := argString(args, "command")
				if err := validateTerminalCredentialCommand(command); err != nil {
					return nil, err
				}
				return s.deps.Terminal.Exec(ctx, serverID, command)
			},
		))
	}

	if s.deps.SSHServer != nil {
		addRead("ssh_keys_list", "ssh_keys", "List keys in an SSH folder on the server (default /root/.ssh).", objectSchema(map[string]any{"folder": strProp("Absolute SSH folder")}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			folder := argString(args, "folder")
			if folder == "" {
				folder = "/root/.ssh"
			}
			return s.deps.SSHServer.ListSSHKeys(ctx, serverID, folder)
		})
		addRead("ssh_keys_read", "ssh_keys", "Read SSH key metadata; private key material is never returned to AI.", objectSchema(map[string]any{"path": strProp("Absolute key path")}, "path"), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			content, err := s.deps.SSHServer.ReadSSHKey(ctx, serverID, argString(args, "path"))
			if err != nil {
				return nil, err
			}
			if strings.Contains(content, "PRIVATE KEY") {
				return map[string]any{"path": argString(args, "path"), "privateKey": "[withheld — private keys are never sent to AI]", "publicKey": strings.TrimSpace(strings.Split(content, "\n")[0])}, nil
			}
			return map[string]any{"path": argString(args, "path"), "content": content}, nil
		})
	}
	if s.deps.SSHKeys != nil {
		add(mutating(&Tool{
			Name: "ssh_keys_install", Module: "ssh_keys",
			Description: "Install a saved Decora SSH key on the server for a user (merges into authorized_keys).",
			Params:      objectSchema(map[string]any{"key_id": strProp("Saved SSH key id"), "remote_user": strProp("Remote user")}, "key_id", "remote_user"),
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				key, err := s.deps.SSHKeys.Get(ctx, argString(args, "key_id"))
				if err != nil {
					return Preview{}, err
				}
				return simplePreview("Install SSH key "+key.Name, "Install saved key "+key.Name+" into /home/"+argString(args, "remote_user")+"/.ssh/authorized_keys.", RiskMedium, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				res, err := s.deps.SSHKeys.Install(ctx, argString(args, "key_id"), serverID, argString(args, "remote_user"))
				if err != nil {
					return nil, err
				}
				if res.Error != "" {
					return nil, errors.New(res.Error)
				}
				return res, nil
			},
		))
		add(mutating(&Tool{
			Name: "ssh_keys_remove", Module: "ssh_keys",
			Description: "Remove an installed Decora SSH key from a server user's authorized_keys.",
			Params:      objectSchema(map[string]any{"key_id": strProp("Saved SSH key id"), "remote_user": strProp("Remote user")}, "key_id", "remote_user"),
		}, AccessDelete, RiskHigh, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Remove SSH key", "Remove saved key "+argString(args, "key_id")+" from "+argString(args, "remote_user")+" on this server.", RiskHigh, true), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				res, err := s.deps.SSHKeys.Remove(ctx, argString(args, "key_id"), serverID, argString(args, "remote_user"))
				if err != nil {
					return nil, err
				}
				if res.Error != "" {
					return nil, errors.New(res.Error)
				}
				return res, nil
			},
		))
	}

	if s.deps.Files != nil {
		addRead("files_list", "files", "List folder contents on the server (credential files are hidden).", objectSchema(map[string]any{"dir": strProp("Absolute folder path")}, "dir"), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			entries, err := s.deps.Files.Files(ctx, serverID, argString(args, "dir"))
			if err != nil {
				return nil, err
			}
			out := make([]remote.FileEntry, 0, len(entries))
			for _, entry := range entries {
				if isSensitiveCredentialPath(entry.Path) || isSensitiveCredentialPath(entry.Name) {
					continue
				}
				out = append(out, entry)
			}
			return out, nil
		})
		addRead("files_read", "files", "Read a text file from the server (secrets are redacted; .env and database credential files are blocked).", objectSchema(map[string]any{"path": strProp("Absolute file path")}, "path"), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			filePath := argString(args, "path")
			if isSensitiveCredentialPath(filePath) {
				return nil, errors.New("reading .env, database credential files and private keys is blocked for Decora Chat. Ask the owner to review the file in Files or use the opt-in Database module")
			}
			return s.deps.Files.ReadFile(ctx, serverID, filePath)
		})
		add(mutating(&Tool{
			Name: "files_write", Module: "files",
			Description: "Write or create a text file on the server. Snapshots the previous content for rollback.",
			Params:      objectSchema(map[string]any{"path": strProp("Absolute file path"), "content": strProp("Full new file content")}, "path", "content"),
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				filePath := argString(args, "path")
				if !strings.HasPrefix(filePath, "/") {
					return Preview{}, errors.New("path must be absolute")
				}
				before, existed, oldContent, err := s.snapshotFile(ctx, serverID, filePath)
				if err != nil {
					return Preview{}, err
				}
				content := argRawString(args, "content")
				diff := lineDiff(oldContent, content)
				summary := "Write " + filePath + " (" + fmt.Sprintf("%d", len(content)) + " bytes)."
				if existed {
					summary += " Existing file will be replaced; previous content is snapshotted for rollback."
				}
				return Preview{Title: "Write file", Summary: summary, Risk: RiskMedium, Diff: diff, Before: before}, nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				if err := s.deps.Files.WriteFile(ctx, serverID, argString(args, "path"), argRawString(args, "content")); err != nil {
					return nil, err
				}
				return map[string]any{"path": argString(args, "path"), "message": "File written"}, nil
			},
			func(ctx context.Context, serverID string, args map[string]any, before string) error {
				var snap struct {
					Path    string `json:"path"`
					Existed bool   `json:"existed"`
					B64     string `json:"b64"`
				}
				if err := json.Unmarshal([]byte(before), &snap); err != nil {
					return err
				}
				if !snap.Existed {
					return s.deps.Files.DeleteFile(ctx, serverID, snap.Path)
				}
				raw, err := base64.StdEncoding.DecodeString(snap.B64)
				if err != nil {
					return err
				}
				return s.deps.Files.WriteFile(ctx, serverID, snap.Path, string(raw))
			},
		))
		add(mutating(&Tool{
			Name: "files_delete", Module: "files",
			Description: "Delete a file on the server. Captures its content before deletion for rollback.",
			Params:      objectSchema(map[string]any{"path": strProp("Absolute file path")}, "path"),
		}, AccessDelete, RiskHigh, true,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				filePath := argString(args, "path")
				if !strings.HasPrefix(filePath, "/") {
					return Preview{}, errors.New("path must be absolute")
				}
				before, existed, _, err := s.snapshotFile(ctx, serverID, filePath)
				if err != nil {
					return Preview{}, err
				}
				if !existed {
					return Preview{}, errors.New("file does not exist or is not a readable regular file; use the Files module for directories")
				}
				return Preview{Title: "Delete file", Summary: "Permanently remove " + filePath + ". Snapshot captured for rollback.", Risk: RiskHigh, Destructive: true, Before: before}, nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				if err := s.deps.Files.DeleteFile(ctx, serverID, argString(args, "path")); err != nil {
					return nil, err
				}
				return map[string]any{"path": argString(args, "path"), "message": "File deleted"}, nil
			},
			func(ctx context.Context, serverID string, args map[string]any, before string) error {
				var snap struct {
					Path string `json:"path"`
					B64  string `json:"b64"`
				}
				if err := json.Unmarshal([]byte(before), &snap); err != nil {
					return err
				}
				raw, err := base64.StdEncoding.DecodeString(snap.B64)
				if err != nil {
					return err
				}
				return s.deps.Files.WriteFile(ctx, serverID, snap.Path, string(raw))
			},
		))
		add(mutating(&Tool{
			Name: "files_mkdir", Module: "files",
			Description: "Create a folder on the server.",
			Params:      objectSchema(map[string]any{"dir": strProp("Parent absolute folder"), "name": strProp("New folder name")}, "dir", "name"),
		}, AccessWrite, RiskLow, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Create folder", "Create folder "+argString(args, "name")+" inside "+argString(args, "dir")+".", RiskLow, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Files.CreateFolder(ctx, serverID, argString(args, "dir"), argString(args, "name"))
			},
		))
		add(mutating(&Tool{
			Name: "files_rename", Module: "files",
			Description: "Rename or move a file/folder on the server. Rollback moves it back.",
			Params:      objectSchema(map[string]any{"old_path": strProp("Current absolute path"), "new_path": strProp("New absolute path")}, "old_path", "new_path"),
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				if isSensitiveCredentialPath(argString(args, "old_path")) {
					return Preview{}, errors.New("renaming .env, database credential files or private keys is blocked for Decora Chat")
				}
				before, _ := json.Marshal(map[string]any{"old": argString(args, "old_path"), "new": argString(args, "new_path")})
				return Preview{Title: "Rename file", Summary: "Move " + argString(args, "old_path") + " to " + argString(args, "new_path") + ".", Risk: RiskMedium, Before: string(before)}, nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				if isSensitiveCredentialPath(argString(args, "old_path")) {
					return nil, errors.New("renaming .env, database credential files or private keys is blocked for Decora Chat")
				}
				if err := s.deps.Files.RenameFile(ctx, serverID, argString(args, "old_path"), argString(args, "new_path")); err != nil {
					return nil, err
				}
				return map[string]any{"from": argString(args, "old_path"), "to": argString(args, "new_path"), "message": "Renamed"}, nil
			},
			func(ctx context.Context, serverID string, args map[string]any, before string) error {
				var snap struct{ Old, New string }
				_ = json.Unmarshal([]byte(before), &snap)
				return s.deps.Files.RenameFile(ctx, serverID, firstNonEmpty(snap.New, argString(args, "new_path")), firstNonEmpty(snap.Old, argString(args, "old_path")))
			},
		))
		add(mutating(&Tool{
			Name: "files_chmod", Module: "files",
			Description: "Change file permissions on the server.",
			Params:      objectSchema(map[string]any{"path": strProp("Absolute path"), "mode": strProp("Octal mode, e.g. 0644")}, "path", "mode"),
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				before := ""
				filePath := argString(args, "path")
				if entries, err := s.deps.Files.Files(ctx, serverID, path.Dir(filePath)); err == nil {
					for _, entry := range entries {
						if entry.Path == filePath {
							raw, _ := json.Marshal(map[string]any{"path": filePath, "mode": entry.ModeOctal})
							before = string(raw)
						}
					}
				}
				return Preview{Title: "Change permissions", Summary: "Set mode " + argString(args, "mode") + " on " + filePath + ".", Risk: RiskMedium, Before: before}, nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				if err := s.deps.Files.ChmodFile(ctx, serverID, argString(args, "path"), argString(args, "mode")); err != nil {
					return nil, err
				}
				return map[string]any{"path": argString(args, "path"), "mode": argString(args, "mode"), "message": "Permissions changed"}, nil
			},
			func(ctx context.Context, serverID string, args map[string]any, before string) error {
				var snap struct {
					Path string `json:"path"`
					Mode string `json:"mode"`
				}
				if err := json.Unmarshal([]byte(before), &snap); err != nil || snap.Mode == "" {
					return errors.New("no previous mode snapshot was available")
				}
				return s.deps.Files.ChmodFile(ctx, serverID, firstNonEmpty(snap.Path, argString(args, "path")), snap.Mode)
			},
		))
	}

	if s.deps.Docker != nil {
		addRead("docker_status", "docker", "Read Docker status: daemon, containers, images, volumes, networks, apps and disk usage.", objectSchema(map[string]any{}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Docker.DockerStatus(ctx, serverID)
		})
		add(mutating(&Tool{
			Name: "docker_action", Module: "docker",
			Description: "Manage Docker: start/stop/restart/remove container, run, pull, remove image/volume, create network, prune, install/uninstall Docker, apps-install/remove.",
			Params: objectSchema(map[string]any{
				"action": strProp("Docker action"), "id": strProp("Container/image id"), "image": strProp("Image"),
				"name": strProp("Name"), "ports": strProp("Ports"), "env": strProp("Environment"),
				"command": strProp("Command"), "restart": strProp("Restart policy"), "app": strProp("App id"),
				"port": intProp("Port"), "prune": strProp("Prune target"), "driver": strProp("Network driver"),
			}, "action"),
			DynamicAccess: func(args map[string]any) (string, bool) {
				action := strings.ToLower(argString(args, "action"))
				if strings.Contains(action, "remove") || strings.Contains(action, "uninstall") || strings.Contains(action, "prune") || strings.Contains(action, "delete") {
					return AccessDelete, true
				}
				return AccessWrite, false
			},
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				action := strings.ToLower(argString(args, "action"))
				destructive := strings.Contains(action, "remove") || strings.Contains(action, "uninstall") || strings.Contains(action, "prune") || strings.Contains(action, "delete")
				risk := RiskMedium
				if destructive {
					risk = RiskHigh
				}
				target := firstNonEmpty(argString(args, "name"), argString(args, "id"), argString(args, "image"), argString(args, "app"))
				return simplePreview("Docker "+action, "Run Docker action "+action+" on "+firstNonEmpty(target, "server Docker")+".", risk, destructive), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Docker.DockerAction(ctx, serverID, remote.DockerActionInput{
					Action: argString(args, "action"), ID: argString(args, "id"), Image: argString(args, "image"),
					Name: argString(args, "name"), Ports: argString(args, "ports"), Env: argString(args, "env"),
					Command: argString(args, "command"), Restart: argString(args, "restart"), App: argString(args, "app"),
					Port: argInt(args, "port"), Prune: argString(args, "prune"), Driver: argString(args, "driver"),
				})
			},
		))
	}

	if s.deps.Web != nil {
		addRead("web_server_status", "web_server", "Read web server status: installed servers, sites, ports and prerequisites.", objectSchema(map[string]any{}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Web.WebServerStatus(ctx, serverID)
		})
		add(mutating(&Tool{
			Name: "web_server_action", Module: "web_server",
			Description: "Control a web server: install, uninstall, start, stop, restart, reload.",
			Params:      objectSchema(map[string]any{"action": strProp("Action"), "name": strProp("Server package name, e.g. nginx")}, "action", "name"),
			DynamicAccess: func(args map[string]any) (string, bool) {
				action := strings.ToLower(argString(args, "action"))
				if action == "uninstall" || action == "remove" {
					return AccessDelete, true
				}
				return AccessWrite, false
			},
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				action := strings.ToLower(argString(args, "action"))
				destructive := action == "uninstall" || action == "remove"
				return simplePreview("Web server "+action, action+" web server "+argString(args, "name")+".", map[bool]string{true: RiskHigh, false: RiskMedium}[destructive], destructive), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Web.WebServerAction(ctx, serverID, argString(args, "action"), argString(args, "name"))
			},
		))
		add(mutating(&Tool{
			Name: "web_site_add", Module: "web_server",
			Description: "Add a web site reverse proxy/static/PHP configuration.",
			Params: objectSchema(map[string]any{
				"domain": strProp("Domain"), "kind": strProp("static, php, proxy, etc."), "folder": strProp("Folder"), "target": strProp("Proxy target"),
			}, "domain", "kind"),
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				in := remote.WebServerAddSiteInput{Domain: argString(args, "domain"), Kind: argString(args, "kind"), Folder: argString(args, "folder"), Target: argString(args, "target")}
				diff, _ := s.deps.Web.PreviewWebServerSite(in)
				return Preview{Title: "Add web site", Summary: "Add " + in.Kind + " site for " + in.Domain + ".", Risk: RiskMedium, Diff: diff}, nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Web.AddWebServerSite(ctx, serverID, remote.WebServerAddSiteInput{
					Domain: argString(args, "domain"), Kind: argString(args, "kind"), Folder: argString(args, "folder"), Target: argString(args, "target"),
				})
			},
		))
		add(mutating(&Tool{
			Name: "web_site_delete", Module: "web_server",
			Description: "Delete a web site configuration.",
			Params:      objectSchema(map[string]any{"name": strProp("Site name")}, "name"),
		}, AccessDelete, RiskHigh, true,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Delete web site", "Delete web site "+argString(args, "name")+".", RiskHigh, true), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Web.DeleteWebServerSite(ctx, serverID, argString(args, "name"))
			},
		))
	}

	if s.deps.Deploy != nil {
		addRead("deploy_status", "deploy", "Read deployment status, releases and GitHub connection.", objectSchema(map[string]any{}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Deploy.DeployStatus(ctx, serverID)
		})
		addRead("deploy_projects_list", "deploy", "List deploy projects for this server.", objectSchema(map[string]any{}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Deploy.ListDeployProjects(ctx, serverID)
		})
		addRead("deploy_project_get", "deploy", "Get a deploy project by id.", objectSchema(map[string]any{"project_id": strProp("Project id")}, "project_id"), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Deploy.GetDeployProject(ctx, argString(args, "project_id"))
		})
		add(mutating(&Tool{
			Name: "deploy_start", Module: "deploy",
			Description: "Start deploying a saved deploy project on this server.",
			Params:      objectSchema(map[string]any{"project_id": strProp("Deploy project id")}, "project_id"),
		}, AccessDeploy, RiskHigh, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				project, err := s.deps.Deploy.GetDeployProject(ctx, argString(args, "project_id"))
				if err != nil {
					return Preview{}, err
				}
				return simplePreview("Deploy "+project.Name, "Deploy project "+project.Name+" ("+project.Stack+") to "+project.TargetPath+"/"+project.RootFolder+".", RiskHigh, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				project, err := s.deps.Deploy.GetDeployProject(ctx, argString(args, "project_id"))
				if err != nil {
					return nil, err
				}
				return s.deps.Deploy.StartDeploy(ctx, project)
			},
		))
		add(mutating(&Tool{
			Name: "deploy_redeploy", Module: "deploy",
			Description: "Redeploy an existing deploy project.",
			Params:      objectSchema(map[string]any{"project_id": strProp("Deploy project id")}, "project_id"),
		}, AccessDeploy, RiskHigh, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				project, err := s.deps.Deploy.GetDeployProject(ctx, argString(args, "project_id"))
				if err != nil {
					return Preview{}, err
				}
				return simplePreview("Redeploy "+project.Name, "Redeploy project "+project.Name+" using the latest saved configuration.", RiskHigh, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Deploy.RedeployProject(ctx, argString(args, "project_id"))
			},
		))
		add(mutating(&Tool{
			Name: "deploy_rollback", Module: "deploy",
			Description: "Rollback a deployment to a previous release.",
			Params: objectSchema(map[string]any{
				"target_path": strProp("Target path"), "root_folder": strProp("Root folder"), "release": strProp("Release name to activate"),
			}, "target_path", "root_folder", "release"),
		}, AccessDeploy, RiskHigh, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Rollback deploy", "Activate release "+argString(args, "release")+" in "+argString(args, "target_path")+"/"+argString(args, "root_folder")+".", RiskHigh, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Deploy.DeployRollback(ctx, serverID, argString(args, "target_path"), argString(args, "root_folder"), argString(args, "release"))
			},
		))
		add(mutating(&Tool{
			Name: "deploy_delete_project", Module: "deploy",
			Description: "Delete a deploy project, optionally removing server files.",
			Params:      objectSchema(map[string]any{"project_id": strProp("Project id"), "delete_server_files": boolProp("Also delete deployed files on the server")}, "project_id"),
		}, AccessDelete, RiskHigh, true,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				project, err := s.deps.Deploy.GetDeployProject(ctx, argString(args, "project_id"))
				if err != nil {
					return Preview{}, err
				}
				summary := "Delete deploy project " + project.Name + "."
				if argBool(args, "delete_server_files") {
					summary += " Also delete its files at " + project.TargetPath + "/" + project.RootFolder + "."
				}
				return simplePreview("Delete deploy project", summary, RiskHigh, true), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				if err := s.deps.Deploy.DeleteDeployProject(ctx, argString(args, "project_id"), argBool(args, "delete_server_files")); err != nil {
					return nil, err
				}
				return map[string]any{"message": "Deploy project deleted"}, nil
			},
		))
	}

	if s.deps.Backups != nil {
		addRead("backups_list_jobs", "backups", "List backup jobs for this server.", objectSchema(map[string]any{}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			jobs, err := s.deps.Backups.ListJobs(ctx)
			if err != nil {
				return nil, err
			}
			out := []backups.Job{}
			for _, job := range jobs {
				if job.ServerID == serverID {
					out = append(out, job)
				}
			}
			return out, nil
		})
		addRead("backups_history", "backups", "List backup history for this server.", objectSchema(map[string]any{"job_id": strProp("Optional job id"), "limit": intProp("Limit")}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			limit := argInt(args, "limit")
			if limit <= 0 || limit > 100 {
				limit = 30
			}
			return s.deps.Backups.History(ctx, backups.HistoryFilter{JobID: argString(args, "job_id"), ServerID: serverID, Limit: limit})
		})
		addRead("backups_list_restores", "backups", "List restores for a backup run.", objectSchema(map[string]any{"run_id": strProp("Run id")}, "run_id"), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Backups.ListRestores(ctx, argString(args, "run_id"))
		})
		add(mutating(&Tool{
			Name: "backups_run_job", Module: "backups",
			Description: "Run a backup job now.",
			Params:      objectSchema(map[string]any{"job_id": strProp("Backup job id")}, "job_id"),
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Run backup job", "Start backup job "+argString(args, "job_id")+" now.", RiskMedium, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Backups.RunNow(ctx, argString(args, "job_id"))
			},
		))
		add(mutating(&Tool{
			Name: "backups_set_enabled", Module: "backups",
			Description: "Enable or pause a backup job schedule.",
			Params:      objectSchema(map[string]any{"job_id": strProp("Backup job id"), "enabled": boolProp("Enabled")}, "job_id", "enabled"),
		}, AccessWrite, RiskLow, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				state := "pause"
				if argBool(args, "enabled") {
					state = "enable"
				}
				return simplePreview("Backup job "+state, state+" backup job "+argString(args, "job_id")+".", RiskLow, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Backups.SetJobEnabled(ctx, argString(args, "job_id"), argBool(args, "enabled"))
			},
		))
		add(mutating(&Tool{
			Name: "backups_delete_job", Module: "backups",
			Description: "Delete a backup job. Existing backup files are not removed.",
			Params:      objectSchema(map[string]any{"job_id": strProp("Backup job id")}, "job_id"),
		}, AccessDelete, RiskHigh, true,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Delete backup job", "Delete backup job "+argString(args, "job_id")+". Backups already created remain on disk.", RiskHigh, true), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				if err := s.deps.Backups.DeleteJob(ctx, argString(args, "job_id")); err != nil {
					return nil, err
				}
				return map[string]any{"message": "Backup job deleted"}, nil
			},
		))
		add(mutating(&Tool{
			Name: "backups_restore", Module: "backups",
			Description: "Restore a backup run into a target database.",
			Params: objectSchema(map[string]any{
				"run_id": strProp("Backup run id"), "target_server_id": strProp("Target server id"),
				"target_database": strProp("Target database name"), "target_engine": strProp("Engine"),
				"safety_backup": boolProp("Take a safety backup first"), "production": boolProp("Production confirmation"),
				"confirm_name": strProp("Typed confirmation name"),
			}, "run_id", "target_database"),
		}, AccessDelete, RiskCritical, true,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Restore backup", "Restore backup run "+argString(args, "run_id")+" into database "+argString(args, "target_database")+" on server "+firstNonEmpty(argString(args, "target_server_id"), serverID)+".", RiskCritical, true), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				targetServer := firstNonEmpty(argString(args, "target_server_id"), serverID)
				return s.deps.Backups.StartRestore(ctx, argString(args, "run_id"), backups.RestoreInput{
					TargetServerID: targetServer, TargetDatabase: argString(args, "target_database"),
					TargetEngine: argString(args, "target_engine"), SafetyBackup: argBool(args, "safety_backup"),
					Production: argBool(args, "production"), ConfirmName: argString(args, "confirm_name"),
				})
			},
		))
	}

	if s.deps.DBEngines != nil {
		addRead("database_engines_status", "databases", "Read database engine status on this server.", objectSchema(map[string]any{"engine": strProp("postgresql, mysql, mongodb or redis")}, "engine"), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.DBEngines.DatabasesStatus(ctx, serverID, argString(args, "engine"))
		})
		add(mutating(&Tool{
			Name: "database_engine_action", Module: "databases",
			Description: "Install/uninstall/start/stop/restart a database server engine.",
			Params:      objectSchema(map[string]any{"engine": strProp("Engine"), "action": strProp("Action")}, "engine", "action"),
			DynamicAccess: func(args map[string]any) (string, bool) {
				action := strings.ToLower(argString(args, "action"))
				if strings.HasPrefix(action, "uninstall") {
					return AccessDelete, true
				}
				return AccessWrite, false
			},
		}, AccessWrite, RiskHigh, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				action := strings.ToLower(argString(args, "action"))
				destructive := strings.HasPrefix(action, "uninstall")
				risk := RiskHigh
				return simplePreview("Database engine "+action, action+" "+argString(args, "engine")+" on this server.", risk, destructive), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.DBEngines.DatabaseAction(ctx, serverID, argString(args, "engine"), argString(args, "action"))
			},
		))
	}

	if s.deps.Databases != nil && s.deps.Studio != nil {
		addRead("databases_available", "databases", "List opt-in saved databases available to the agent.", objectSchema(map[string]any{}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			settings, err := s.Settings(ctx, serverID)
			if err != nil {
				return nil, err
			}
			choices, err := s.databasesForServer(ctx, serverID)
			if err != nil {
				return nil, err
			}
			allowed := map[string]bool{}
			for _, id := range settings.DatabaseAllowlist {
				allowed[id] = true
			}
			out := []DatabaseChoice{}
			for _, choice := range choices {
				if allowed[choice.ID] || allowed[choice.Name] {
					out = append(out, choice)
				}
			}
			return map[string]any{"databases": out, "note": "Only databases explicitly opted in by the owner are accessible."}, nil
		})
		addRead("database_tables", "databases", "List tables for an opted-in saved database. The database override field is not accepted.", objectSchema(map[string]any{"database": strProp("Saved database id"), "schema": strProp("Schema")}, "database"), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			if err := validateNoDatabaseOverride(args); err != nil {
				return nil, err
			}
			db, err := s.allowedDatabase(ctx, serverID, argString(args, "database"))
			if err != nil {
				return nil, err
			}
			settings, err := s.Settings(ctx, serverID)
			if err != nil {
				return nil, err
			}
			tables, err := s.deps.Studio.Tables(ctx, db.ID, db.DatabaseName, argString(args, "schema"))
			if err != nil {
				return nil, err
			}
			out := make([]dbstudio.TableInfo, 0, len(tables))
			for _, table := range tables {
				if tableReferencedByBlocklist(settings.SensitiveBlocklist, table.Schema, table.Name) {
					continue
				}
				out = append(out, table)
			}
			return out, nil
		})
		addRead("database_query", "databases", "Run a validated read-only SQL query on an opted-in saved database. Only the saved database is accessible.", objectSchema(map[string]any{
			"database": strProp("Saved database id"), "schema": strProp("Optional schema"), "statement": strProp("Read-only SQL"),
		}, "database", "statement"), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			if err := validateNoDatabaseOverride(args); err != nil {
				return nil, err
			}
			statement := argString(args, "statement")
			if err := validateReadOnlySQL(statement); err != nil {
				return nil, fmt.Errorf("database_query only accepts validated read-only SQL: %w", err)
			}
			db, err := s.allowedDatabase(ctx, serverID, argString(args, "database"))
			if err != nil {
				return nil, err
			}
			settings, err := s.Settings(ctx, serverID)
			if err != nil {
				return nil, err
			}
			if err := validateSensitiveSQL(statement, settings.SensitiveBlocklist); err != nil {
				return nil, err
			}
			return s.deps.Studio.QueryReadOnly(ctx, db.ID, db.DatabaseName, argString(args, "schema"), statement)
		})
		add(mutating(&Tool{
			Name: "database_execute", Module: "databases",
			Description: "Execute a single non-read SQL statement on an opted-in saved database. Requires approval, write/delete permission and typed DELETE confirmation for destructive statements.",
			Params: objectSchema(map[string]any{
				"database": strProp("Saved database id"), "schema": strProp("Optional schema"), "statement": strProp("Single SQL write statement"),
			}, "database", "statement"),
			DynamicAccess: func(args map[string]any) (string, bool) {
				analysis := analyzeWriteSQL(argString(args, "statement"))
				access := AccessWrite
				if analysis.DeletePerm {
					access = AccessDelete
				}
				return access, analysis.Destructive
			},
		}, AccessWrite, RiskHigh, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				if err := validateNoDatabaseOverride(args); err != nil {
					return Preview{}, err
				}
				db, err := s.allowedDatabase(ctx, serverID, argString(args, "database"))
				if err != nil {
					return Preview{}, err
				}
				statement := argString(args, "statement")
				if statement == "" {
					return Preview{}, errors.New("statement is required")
				}
				if err := validateSingleStatement(statement); err != nil {
					return Preview{}, err
				}
				if validateReadOnlySQL(statement) == nil {
					return Preview{}, errors.New("read-only statements should use database_query")
				}
				settings, err := s.Settings(ctx, serverID)
				if err != nil {
					return Preview{}, err
				}
				if err := validateSensitiveSQL(statement, settings.SensitiveBlocklist); err != nil {
					return Preview{}, err
				}
				analysis := analyzeWriteSQL(statement)
				estimate, estimated := s.estimateAffectedRows(ctx, db, argString(args, "schema"), statement)
				backupJob := s.findDatabaseBackupJob(ctx, serverID, db)
				summary := "Execute SQL on **" + db.Name + "** (database `" + db.DatabaseName + "`):\n\n```sql\n" + statement + "\n```"
				if estimated {
					summary += fmt.Sprintf("\n\nEstimated affected rows: **~%d**.", estimate)
				}
				if backupJob != nil {
					summary += "\n\nPre-write backup job **" + backupJob.Name + "** will be triggered before execution."
				} else {
					summary += "\n\n**No rollback snapshot/backup is available for database writes.** Review carefully before approving."
				}
				if analysis.Destructive && (analysis.Kind == "UPDATE" || analysis.Kind == "DELETE") {
					summary += "\n\nThis " + analysis.Kind + " has no WHERE clause, so it may affect every row. Typing DELETE is required to approve."
				}
				risk := analysis.Risk
				if risk == "" {
					risk = RiskHigh
				}
				beforeJSON, _ := json.Marshal(map[string]any{
					"database": db.ID, "databaseName": db.DatabaseName, "statement": statement,
					"estimatedRows": estimate, "estimated": estimated, "backupJob": backupJob,
				})
				return Preview{Title: "Execute SQL on " + db.Name, Summary: summary, Risk: risk, Destructive: analysis.Destructive, Before: string(beforeJSON)}, nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				if err := validateNoDatabaseOverride(args); err != nil {
					return nil, err
				}
				db, err := s.allowedDatabase(ctx, serverID, argString(args, "database"))
				if err != nil {
					return nil, err
				}
				statement := argString(args, "statement")
				if err := validateSingleStatement(statement); err != nil {
					return nil, err
				}
				if validateReadOnlySQL(statement) == nil {
					return nil, errors.New("read-only statements should use database_query")
				}
				settings, err := s.Settings(ctx, serverID)
				if err != nil {
					return nil, err
				}
				if err := validateSensitiveSQL(statement, settings.SensitiveBlocklist); err != nil {
					return nil, err
				}
				backupNote := ""
				if job := s.findDatabaseBackupJob(ctx, serverID, db); job != nil && s.deps.Backups != nil {
					run, backupErr := s.deps.Backups.RunNow(ctx, job.ID)
					if backupErr != nil {
						return nil, fmt.Errorf("pre-write backup could not start; write aborted: %w", backupErr)
					}
					backupNote = " Pre-write backup started (job " + job.Name + ", run " + run.ID + ")."
				}
				result, err := s.deps.Studio.Query(ctx, db.ID, db.DatabaseName, argString(args, "schema"), statement)
				if err != nil {
					return nil, err
				}
				if backupNote != "" {
					result.Message = strings.TrimSpace(result.Message + backupNote)
				}
				return result, nil
			},
		))
	}

	if s.deps.Cron != nil {
		addRead("cron_status", "cron", "Read cron status and jobs for a user (default root).", objectSchema(map[string]any{"user": strProp("User")}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Cron.CronStatus(ctx, serverID, firstNonEmpty(argString(args, "user"), "root"))
		})
		add(mutating(&Tool{
			Name: "cron_add", Module: "cron",
			Description: "Add a cron job for a user.",
			Params:      objectSchema(map[string]any{"user": strProp("User"), "schedule": strProp("Cron schedule"), "command": strProp("Command"), "comment": strProp("Comment")}, "schedule", "command"),
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Add cron job", "Add cron for "+firstNonEmpty(argString(args, "user"), "root")+": "+argString(args, "schedule")+" "+argString(args, "command"), RiskMedium, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Cron.AddCronJob(ctx, serverID, firstNonEmpty(argString(args, "user"), "root"), remote.CronJobInput{
					Schedule: argString(args, "schedule"), Command: argString(args, "command"), Comment: argString(args, "comment"),
				})
			},
		))
		add(mutating(&Tool{
			Name: "cron_delete", Module: "cron",
			Description: "Delete a cron job by line number.",
			Params:      objectSchema(map[string]any{"user": strProp("User"), "line": intProp("Job line"), "comment_line": intProp("Comment line")}, "line"),
		}, AccessDelete, RiskHigh, true,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Delete cron job", fmt.Sprintf("Delete cron job line %d for %s.", argInt(args, "line"), firstNonEmpty(argString(args, "user"), "root")), RiskHigh, true), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Cron.DeleteCronJob(ctx, serverID, firstNonEmpty(argString(args, "user"), "root"), argInt(args, "line"), argInt(args, "comment_line"))
			},
		))
	}

	if s.deps.Users != nil {
		addRead("users_status", "users", "List users, groups and lock state on the server.", objectSchema(map[string]any{}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Users.UsersStatus(ctx, serverID)
		})
		addRead("users_sudo_rules", "users", "Read sudo rules on the server.", objectSchema(map[string]any{}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Users.SudoRules(ctx, serverID)
		})
		addRead("users_sessions", "users", "List active user sessions.", objectSchema(map[string]any{}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Users.UserSessions(ctx, serverID)
		})
		add(mutating(&Tool{
			Name: "user_create", Module: "users",
			Description: "Create a Linux user. Password and SSH key fields are intentionally not accepted by the agent.",
			Params: objectSchema(map[string]any{
				"name": strProp("Username"), "full_name": strProp("Full name"), "shell": strProp("Shell"),
				"home": strProp("Home directory"), "create_home": boolProp("Create home"), "groups": strArrayProp("Extra groups"),
				"admin": boolProp("Add to admin group"), "system_account": boolProp("System account"), "expires": strProp("Expiry date YYYY-MM-DD"),
			}, "name"),
		}, AccessWrite, RiskHigh, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				summary := "Create user " + argString(args, "name") + "."
				if argBool(args, "admin") {
					summary += " Grant admin (sudo) group membership."
				}
				return simplePreview("Create user", summary, RiskHigh, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Users.CreateUser(ctx, serverID, remote.CreateUserInput{
					Name: argString(args, "name"), FullName: argString(args, "full_name"), Shell: argString(args, "shell"),
					Home: argString(args, "home"), CreateHome: argBool(args, "create_home"), Groups: argStringSlice(args, "groups"),
					Admin: argBool(args, "admin"), SystemAccount: argBool(args, "system_account"), Expires: argString(args, "expires"),
				})
			},
		))
		add(mutating(&Tool{
			Name: "user_update", Module: "users",
			Description: "Update user details and group membership.",
			Params: objectSchema(map[string]any{
				"name": strProp("Username"), "full_name": strProp("Full name"), "shell": strProp("Shell"),
				"groups": strArrayProp("Groups"), "admin": boolProp("Admin"), "expires": strProp("Expires"),
			}, "name"),
		}, AccessWrite, RiskHigh, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Update user "+argString(args, "name"), "Update account details or groups for "+argString(args, "name")+".", RiskHigh, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Users.UpdateUser(ctx, serverID, remote.UpdateUserInput{
					Name: argString(args, "name"), FullName: argString(args, "full_name"), Shell: argString(args, "shell"),
					Groups: argStringSlice(args, "groups"), Admin: argBool(args, "admin"), Expires: argString(args, "expires"),
				})
			},
		))
		add(mutating(&Tool{
			Name: "user_lock", Module: "users",
			Description: "Lock or unlock a user account.",
			Params:      objectSchema(map[string]any{"name": strProp("Username"), "locked": boolProp("Locked")}, "name", "locked"),
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				verb := "Unlock"
				if argBool(args, "locked") {
					verb = "Lock"
				}
				return simplePreview(verb+" user "+argString(args, "name"), verb+" user account "+argString(args, "name")+".", RiskMedium, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Users.SetUserLocked(ctx, serverID, argString(args, "name"), argBool(args, "locked"))
			},
		))
		add(mutating(&Tool{
			Name: "user_delete", Module: "users",
			Description: "Delete a Linux user, optionally removing the home directory.",
			Params:      objectSchema(map[string]any{"name": strProp("Username"), "remove_home": boolProp("Remove home directory")}, "name"),
		}, AccessDelete, RiskCritical, true,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				summary := "Delete user " + argString(args, "name") + "."
				if argBool(args, "remove_home") {
					summary += " Their home directory will also be deleted."
				}
				return simplePreview("Delete user", summary, RiskCritical, true), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Users.DeleteUser(ctx, serverID, argString(args, "name"), argBool(args, "remove_home"))
			},
		))
		add(mutating(&Tool{
			Name: "group_create", Module: "users",
			Description: "Create a Linux group.",
			Params:      objectSchema(map[string]any{"name": strProp("Group name"), "gid": intProp("Optional GID")}, "name"),
		}, AccessWrite, RiskMedium, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Create group "+argString(args, "name"), "Create group "+argString(args, "name")+".", RiskMedium, false), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Users.CreateGroup(ctx, serverID, remote.CreateGroupInput{Name: argString(args, "name"), GID: argInt(args, "gid")})
			},
		))
		add(mutating(&Tool{
			Name: "group_delete", Module: "users",
			Description: "Delete a Linux group.",
			Params:      objectSchema(map[string]any{"name": strProp("Group name")}, "name"),
		}, AccessDelete, RiskHigh, true,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				return simplePreview("Delete group "+argString(args, "name"), "Delete group "+argString(args, "name")+".", RiskHigh, true), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Users.DeleteGroup(ctx, serverID, argString(args, "name"))
			},
		))
	}

	if s.deps.Firewall != nil {
		addRead("firewall_status", "firewall", "Read firewall status (UFW rules/defaults and iptables).", objectSchema(map[string]any{}), func(ctx context.Context, serverID string, args map[string]any) (any, error) {
			return s.deps.Firewall.FirewallStatus(ctx, serverID)
		})
		add(mutating(&Tool{
			Name: "firewall_action", Module: "firewall",
			Description: "Manage UFW: add/delete rule, enable/disable, change default policies.",
			Params: objectSchema(map[string]any{
				"action": strProp("add, delete, enable, disable or defaults"), "index": intProp("Rule index for delete"),
				"rule": strProp("allow/deny/reject/limit"), "direction": strProp("in/out"), "port": strProp("Port"),
				"protocol": strProp("tcp/udp"), "from": strProp("Source"), "comment": strProp("Comment"),
				"incoming": strProp("Incoming policy"), "outgoing": strProp("Outgoing policy"), "routed": strProp("Routed policy"),
			}, "action"),
			DynamicAccess: func(args map[string]any) (string, bool) {
				action := strings.ToLower(argString(args, "action"))
				if action == "delete" || action == "disable" || action == "defaults" {
					return AccessDelete, action == "delete" || action == "disable"
				}
				return AccessWrite, false
			},
		}, AccessWrite, RiskHigh, false,
			func(ctx context.Context, serverID string, args map[string]any) (Preview, error) {
				action := strings.ToLower(argString(args, "action"))
				destructive := action == "delete" || action == "disable"
				summary := "Firewall action " + action
				if action == "delete" {
					summary += fmt.Sprintf(" rule #%d", argInt(args, "index"))
				} else if action == "add" {
					summary += " " + strings.ToUpper(argString(args, "rule")) + " " + argString(args, "port")
				}
				return simplePreview("Firewall "+action, summary+".", RiskHigh, destructive), nil
			},
			func(ctx context.Context, serverID string, args map[string]any) (any, error) {
				return s.deps.Firewall.FirewallAction(ctx, serverID, remote.FirewallActionInput{
					Action: argString(args, "action"), Index: argInt(args, "index"), Rule: argString(args, "rule"),
					Direction: argString(args, "direction"), Port: argString(args, "port"), Protocol: argString(args, "protocol"),
					From: argString(args, "from"), Comment: argString(args, "comment"), Incoming: argString(args, "incoming"),
					Outgoing: argString(args, "outgoing"), Routed: argString(args, "routed"),
				})
			},
		))
	}

	return tools
}

func (s *Service) snapshotFile(ctx context.Context, serverID, filePath string) (string, bool, string, error) {
	entries, err := s.deps.Files.Files(ctx, serverID, path.Dir(filePath))
	if err != nil {
		return "", false, "", err
	}
	existed := false
	for _, entry := range entries {
		if entry.Path == filePath && !entry.IsDir {
			existed = true
			break
		}
	}
	if !existed {
		snap, _ := json.Marshal(map[string]any{"path": filePath, "existed": false})
		return string(snap), false, "", nil
	}
	raw, err := s.deps.Files.DownloadFile(ctx, serverID, filePath)
	if err != nil {
		return "", false, "", fmt.Errorf("could not snapshot existing file: %w", err)
	}
	snap, _ := json.Marshal(map[string]any{
		"path": filePath, "existed": true, "b64": base64.StdEncoding.EncodeToString(raw),
	})
	return string(snap), true, string(raw), nil
}

func lineDiff(before, after string) string {
	if before == after {
		return "(no content change)"
	}
	oldLines := strings.Split(before, "\n")
	newLines := strings.Split(after, "\n")
	var b strings.Builder
	fmt.Fprintf(&b, "--- before (%d lines)\n+++ after (%d lines)\n", len(oldLines), len(newLines))
	maxOld := len(oldLines)
	if maxOld > 24 {
		maxOld = 24
	}
	for i := 0; i < maxOld; i++ {
		fmt.Fprintf(&b, "- %s\n", oldLines[i])
	}
	maxNew := len(newLines)
	if maxNew > 24 {
		maxNew = 24
	}
	for i := 0; i < maxNew; i++ {
		fmt.Fprintf(&b, "+ %s\n", newLines[i])
	}
	if len(oldLines) > maxOld || len(newLines) > maxNew {
		b.WriteString("… diff preview truncated")
	}
	return b.String()
}

func quickActionRisk(action string) (string, bool) {
	a := strings.ToLower(action)
	if strings.Contains(a, "reboot") || strings.Contains(a, "power") || strings.Contains(a, "cleanup") || strings.Contains(a, "reset") {
		return RiskHigh, true
	}
	if strings.Contains(a, "firewall") || strings.Contains(a, "ssh") || strings.Contains(a, "fail2ban") || strings.Contains(a, "kernel") || strings.Contains(a, "bbr") || strings.Contains(a, "swap") {
		return RiskHigh, false
	}
	return RiskMedium, false
}

func commandRisk(command string) (string, bool) {
	c := strings.ToLower(command)
	danger := []string{"rm -rf", "mkfs", "dd if=", "shutdown", "reboot", "poweroff", "halt", "kill -9", "chmod -r 777", "chown -r", "> /etc/", "truncate", "wipefs"}
	for _, pattern := range danger {
		if strings.Contains(c, pattern) {
			return RiskCritical, true
		}
	}
	if strings.Contains(c, "systemctl stop") || strings.Contains(c, "service ") && strings.Contains(c, " stop") || strings.Contains(c, "iptables -f") || strings.Contains(c, "ufw disable") {
		return RiskHigh, true
	}
	if strings.HasPrefix(c, "rm ") || strings.Contains(c, " mv ") || strings.Contains(c, "chmod") || strings.Contains(c, "chown") {
		return RiskHigh, true
	}
	return RiskHigh, false
}

func isReadOnlySQL(statement string) bool {
	return validateReadOnlySQL(statement) == nil
}

func sqlWriteRisk(statement string) (string, bool) {
	analysis := analyzeWriteSQL(statement)
	return analysis.Risk, analysis.Destructive
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

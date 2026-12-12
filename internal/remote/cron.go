package remote

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type CronJob struct {
	Line        int    `json:"line"`
	CommentLine int    `json:"commentLine"`
	Schedule    string `json:"schedule"`
	Command     string `json:"command"`
	Comment     string `json:"comment"`
}

type CronVariable struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type CronSystemFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type CronStatus struct {
	Active      bool             `json:"active"`
	BootEnabled bool             `json:"bootEnabled"`
	Timezone    string           `json:"timezone"`
	User        string           `json:"user"`
	Users       []string         `json:"users"`
	Jobs        []CronJob        `json:"jobs"`
	Variables   []CronVariable   `json:"variables"`
	Raw         string           `json:"raw"`
	SystemFiles []CronSystemFile `json:"systemFiles"`
}

type CronJobInput struct {
	Schedule string `json:"schedule"`
	Command  string `json:"command"`
	Comment  string `json:"comment"`
}

var (
	safeCronUser  = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)
	safeCronVar   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	cronVarRe     = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$`)
	cronSpecialRe = regexp.MustCompile(`^@[a-zA-Z]+$`)
)

func cronStatusScript(user string) string {
	if strings.TrimSpace(user) == "" {
		user = "root"
	}
	return `printf 'TZ\t%s\n' "$(date +%z 2>/dev/null)"
if systemctl is-active cron >/dev/null 2>&1 || systemctl is-active crond >/dev/null 2>&1; then printf 'ACTIVE\t1\n'; else printf 'ACTIVE\t0\n'; fi
if systemctl is-enabled cron >/dev/null 2>&1 || systemctl is-enabled crond >/dev/null 2>&1; then printf 'ENABLED\t1\n'; else printf 'ENABLED\t0\n'; fi
printf 'USERS\t%s\n' "$(awk -F: '$3>=1000 && $3<65534 {print $1}' /etc/passwd 2>/dev/null | paste -sd, -)"
printf 'CRON\t%s\n' "$(crontab -l -u ` + quote(user) + ` 2>/dev/null | base64 | tr -d '\n')"
for f in /etc/crontab /etc/cron.d/*; do
  [ -f "$f" ] || continue
  printf 'SYSFILE\t%s\t%s\n' "$f" "$(base64 "$f" 2>/dev/null | tr -d '\n')"
done
`
}

func (s *Service) CronStatus(ctx context.Context, serverID, user string) (CronStatus, error) {
	user = strings.TrimSpace(user)
	if user == "" {
		user = "root"
	}
	if !safeCronUser.MatchString(user) {
		return CronStatus{}, fmt.Errorf("invalid user %q", user)
	}
	out, _, err := s.run(ctx, serverID, cronStatusScript(user))
	if err != nil {
		return CronStatus{}, err
	}
	return parseCronStatus(out, user), nil
}

func parseCronStatus(out, user string) CronStatus {
	status := CronStatus{
		User:        user,
		Users:       []string{},
		Jobs:        []CronJob{},
		Variables:   []CronVariable{},
		SystemFiles: []CronSystemFile{},
	}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		switch {
		case strings.HasPrefix(line, "TZ\t"):
			status.Timezone = formatCronTimezone(strings.TrimSpace(strings.TrimPrefix(line, "TZ\t")))
		case strings.HasPrefix(line, "ACTIVE\t"):
			status.Active = strings.TrimSpace(strings.TrimPrefix(line, "ACTIVE\t")) == "1"
		case strings.HasPrefix(line, "ENABLED\t"):
			status.BootEnabled = strings.TrimSpace(strings.TrimPrefix(line, "ENABLED\t")) == "1"
		case strings.HasPrefix(line, "USERS\t"):
			for _, user := range strings.Split(strings.TrimPrefix(line, "USERS\t"), ",") {
				user = strings.TrimSpace(user)
				if user != "" {
					status.Users = append(status.Users, user)
				}
			}
		case strings.HasPrefix(line, "CRON\t"):
			status.Raw = decodeBase64(strings.TrimSpace(strings.TrimPrefix(line, "CRON\t")))
		case strings.HasPrefix(line, "SYSFILE\t"):
			fields := strings.SplitN(line, "\t", 3)
			if len(fields) == 3 {
				status.SystemFiles = append(status.SystemFiles, CronSystemFile{
					Path:    fields[1],
					Content: decodeBase64(fields[2]),
				})
			}
		}
	}
	if !containsString(status.Users, "root") {
		status.Users = append([]string{"root"}, status.Users...)
	}
	status.Jobs, status.Variables = parseCrontab(status.Raw)
	if len(status.Jobs) == 0 {
		status.Jobs = []CronJob{}
	}
	if len(status.Variables) == 0 {
		status.Variables = []CronVariable{}
	}
	return status
}

func decodeBase64(value string) string {
	if value == "" {
		return ""
	}
	decoded, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return ""
	}
	return string(decoded)
}

func formatCronTimezone(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 3 && (value[0] == '+' || value[0] == '-') {
		return value[:3]
	}
	return value
}

func parseCrontab(raw string) ([]CronJob, []CronVariable) {
	jobs := []CronJob{}
	variables := []CronVariable{}
	lastComment := ""
	lastCommentLine := 0
	for i, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(strings.TrimRight(line, "\r"))
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			lastComment = strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
			lastCommentLine = i + 1
			continue
		}
		if match := cronVarRe.FindStringSubmatch(trimmed); len(match) == 3 {
			variables = append(variables, CronVariable{Name: match[1], Value: match[2]})
			lastComment = ""
			lastCommentLine = 0
			continue
		}
		schedule, command, ok := splitCronLine(trimmed)
		if !ok {
			continue
		}
		job := CronJob{Line: i + 1, Schedule: schedule, Command: command}
		if lastComment != "" {
			job.Comment = lastComment
			job.CommentLine = lastCommentLine
		}
		jobs = append(jobs, job)
		lastComment = ""
		lastCommentLine = 0
	}
	return jobs, variables
}

func splitCronLine(line string) (string, string, bool) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", "", false
	}
	if cronSpecialRe.MatchString(fields[0]) {
		return fields[0], strings.Join(fields[1:], " "), true
	}
	if len(fields) < 6 {
		return "", "", false
	}
	return strings.Join(fields[:5], " "), strings.Join(fields[5:], " "), true
}

func validateCronSchedule(schedule string) error {
	schedule = strings.TrimSpace(schedule)
	if schedule == "" {
		return errors.New("enter a schedule")
	}
	if cronSpecialRe.MatchString(schedule) {
		return nil
	}
	if len(strings.Fields(schedule)) != 5 {
		return errors.New("a cron schedule needs five fields, for example 0 3 * * *")
	}
	return nil
}

func validateCronCommand(command string) error {
	if strings.TrimSpace(command) == "" {
		return errors.New("enter a command")
	}
	if strings.ContainsAny(command, "\r\n") {
		return errors.New("the command cannot contain newlines")
	}
	return nil
}

func ensureTrailingNewline(value string) string {
	if value == "" {
		return ""
	}
	if !strings.HasSuffix(value, "\n") {
		return value + "\n"
	}
	return value
}

func (s *Service) readUserCron(ctx context.Context, serverID, user string) (string, error) {
	script := sudoMaybePreamble + "crontab -l -u " + quote(user) + " 2>/dev/null"
	out, code, err := s.run(ctx, serverID, script)
	if err != nil {
		return "", err
	}
	if code != 0 && strings.TrimSpace(out) == "" {
		return "", nil
	}
	return out, nil
}

func (s *Service) writeUserCron(ctx context.Context, serverID, user, raw string) (SystemActionResult, error) {
	script := sudoPreamble + "printf '%s' " + quote(ensureTrailingNewline(raw)) + " | crontab -u " + quote(user) + " -"
	return s.runSystemAction(ctx, serverID, script, "Crontab saved for "+user)
}

func (s *Service) SaveCronRaw(ctx context.Context, serverID, user, raw string) (SystemActionResult, error) {
	user = strings.TrimSpace(user)
	if !safeCronUser.MatchString(user) {
		return SystemActionResult{}, errors.New("choose a valid user")
	}
	if len(raw) > 200000 {
		return SystemActionResult{}, errors.New("the crontab is too large")
	}
	if strings.ContainsRune(raw, '\x00') {
		return SystemActionResult{}, errors.New("the crontab contains an invalid character")
	}
	return s.writeUserCron(ctx, serverID, user, raw)
}

func (s *Service) AddCronJob(ctx context.Context, serverID, user string, in CronJobInput) (SystemActionResult, error) {
	user = strings.TrimSpace(user)
	if !safeCronUser.MatchString(user) {
		return SystemActionResult{}, errors.New("choose a valid user")
	}
	schedule := strings.TrimSpace(in.Schedule)
	if err := validateCronSchedule(schedule); err != nil {
		return SystemActionResult{}, err
	}
	if err := validateCronCommand(in.Command); err != nil {
		return SystemActionResult{}, err
	}
	comment := strings.TrimSpace(in.Comment)
	if strings.ContainsAny(comment, "\r\n") {
		return SystemActionResult{}, errors.New("the comment cannot contain newlines")
	}
	raw, err := s.readUserCron(ctx, serverID, user)
	if err != nil {
		return SystemActionResult{}, err
	}
	if raw != "" && !strings.HasSuffix(raw, "\n") {
		raw += "\n"
	}
	if comment != "" {
		raw += "# " + comment + "\n"
	}
	raw += schedule + " " + strings.TrimSpace(in.Command) + "\n"
	return s.writeUserCron(ctx, serverID, user, raw)
}

func (s *Service) AddCronVariable(ctx context.Context, serverID, user, name, value string) (SystemActionResult, error) {
	user = strings.TrimSpace(user)
	if !safeCronUser.MatchString(user) {
		return SystemActionResult{}, errors.New("choose a valid user")
	}
	name = strings.TrimSpace(name)
	if !safeCronVar.MatchString(name) {
		return SystemActionResult{}, errors.New("enter a valid variable name")
	}
	if strings.ContainsAny(value, "\r\n") {
		return SystemActionResult{}, errors.New("the value cannot contain newlines")
	}
	raw, err := s.readUserCron(ctx, serverID, user)
	if err != nil {
		return SystemActionResult{}, err
	}
	if raw != "" && !strings.HasSuffix(raw, "\n") {
		raw += "\n"
	}
	raw += name + "=" + value + "\n"
	return s.writeUserCron(ctx, serverID, user, raw)
}

func (s *Service) DeleteCronJob(ctx context.Context, serverID, user string, line, commentLine int) (SystemActionResult, error) {
	user = strings.TrimSpace(user)
	if !safeCronUser.MatchString(user) {
		return SystemActionResult{}, errors.New("choose a valid user")
	}
	if line <= 0 {
		return SystemActionResult{}, errors.New("invalid job")
	}
	raw, err := s.readUserCron(ctx, serverID, user)
	if err != nil {
		return SystemActionResult{}, err
	}
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	remove := map[int]bool{line: true}
	if commentLine > 0 {
		remove[commentLine] = true
	}
	kept := make([]string, 0, len(lines))
	for i, value := range lines {
		if remove[i+1] {
			continue
		}
		kept = append(kept, value)
	}
	return s.writeUserCron(ctx, serverID, user, strings.Join(kept, "\n"))
}

func (s *Service) CronLogs(ctx context.Context, serverID string) (string, error) {
	script := sudoMaybePreamble + `if command -v journalctl >/dev/null 2>&1; then
  journalctl -u cron -u crond -n 300 --no-pager 2>/dev/null | tail -n 300
fi
if [ -z "$(journalctl -u cron -n 1 --no-pager 2>/dev/null)" ] && [ -f /var/log/syslog ]; then
  $SUDO grep CRON /var/log/syslog 2>/dev/null | tail -n 300
fi`
	out, _, err := s.run(ctx, serverID, script)
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "No cron log output yet.", nil
	}
	return out, nil
}

package remote

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type SystemUser struct {
	Name         string   `json:"name"`
	UID          int      `json:"uid"`
	GID          int      `json:"gid"`
	Gecos        string   `json:"gecos"`
	Home         string   `json:"home"`
	Shell        string   `json:"shell"`
	Groups       []string `json:"groups"`
	PrimaryGroup string   `json:"primaryGroup"`
	Admin        bool     `json:"admin"`
	System       bool     `json:"system"`
	Root         bool     `json:"root"`
	Current      bool     `json:"current"`
	Locked       bool     `json:"locked"`
	LastLogin    string   `json:"lastLogin"`
	Expires      string   `json:"expires"`
}

type SystemGroup struct {
	Name    string   `json:"name"`
	GID     int      `json:"gid"`
	Members []string `json:"members"`
	System  bool     `json:"system"`
	Primary bool     `json:"primary"`
}

type UsersStatus struct {
	Users       []SystemUser  `json:"users"`
	Groups      []SystemGroup `json:"groups"`
	AdminGroup  string        `json:"adminGroup"`
	CurrentUser string        `json:"currentUser"`
}

type SessionInfo struct {
	User  string `json:"user"`
	TTY   string `json:"tty"`
	Login string `json:"login"`
	Idle  string `json:"idle"`
	Host  string `json:"host"`
	PID   int    `json:"pid"`
}

type CreateUserInput struct {
	Name                string   `json:"name"`
	FullName            string   `json:"fullName"`
	Password            string   `json:"password"`
	Shell               string   `json:"shell"`
	PrimaryGroup        string   `json:"primaryGroup"`
	Home                string   `json:"home"`
	CreateHome          bool     `json:"createHome"`
	Groups              []string `json:"groups"`
	Admin               bool     `json:"admin"`
	Expires             string   `json:"expires"`
	ForcePasswordChange bool     `json:"forcePasswordChange"`
	SystemAccount       bool     `json:"systemAccount"`
	SSHKey              string   `json:"sshKey"`
}

type UpdateUserInput struct {
	Name                string   `json:"name"`
	FullName            string   `json:"fullName"`
	Shell               string   `json:"shell"`
	Groups              []string `json:"groups"`
	Admin               bool     `json:"admin"`
	Expires             string   `json:"expires"`
	ForcePasswordChange bool     `json:"forcePasswordChange"`
}

type CreateGroupInput struct {
	Name string `json:"name"`
	GID  int    `json:"gid"`
}

var (
	safeUnixName = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	safeUnixPath = regexp.MustCompile(`^/[A-Za-z0-9._/-]*$`)
	safeExpiry   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

const usersStatusScript = `
printf 'CURRENT\t%s\n' "$(id -un 2>/dev/null)"
if getent group sudo >/dev/null 2>&1; then printf 'ADMINGROUP\tsudo\n'; elif getent group wheel >/dev/null 2>&1; then printf 'ADMINGROUP\twheel\n'; else printf 'ADMINGROUP\t\n'; fi
while IFS=: read -r name _ uid gid gecos home shell; do
  printf 'USER\t%s\t%s\t%s\t%s\t%s\t%s\n' "$name" "$uid" "$gid" "$gecos" "$home" "$shell"
done < /etc/passwd
while IFS=: read -r gname _ gid members; do
  printf 'GROUP\t%s\t%s\t%s\n' "$gname" "$gid" "$members"
done < /etc/group
` + sudoMaybePreamble + `if [ -r /etc/shadow ]; then
  awk -F: '{print "LOCK\t"$1"\t"substr($2,1,1)"\t"$8}' /etc/shadow 2>/dev/null
elif [ -n "$SUDO" ]; then
  $SUDO awk -F: '{print "LOCK\t"$1"\t"substr($2,1,1)"\t"$8}' /etc/shadow 2>/dev/null
fi
if command -v last >/dev/null 2>&1; then
  last --time-format iso -n 500 2>/dev/null | while IFS= read -r line; do printf 'LAST\t%s\n' "$line"; done
fi
`

func (s *Service) UsersStatus(ctx context.Context, serverID string) (UsersStatus, error) {
	out, _, err := s.run(ctx, serverID, usersStatusScript)
	if err != nil {
		return UsersStatus{}, err
	}
	return parseUsersStatus(out), nil
}

func parseUsersStatus(out string) UsersStatus {
	status := UsersStatus{Users: []SystemUser{}, Groups: []SystemGroup{}}
	type userDraft struct {
		name, uid, gid, gecos, home, shell string
	}
	drafts := map[string]userDraft{}
	order := []string{}
	groupGID := map[string]int{}
	groupExplicit := map[string][]string{}
	gidToName := map[int]string{}
	locked := map[string]bool{}
	expiry := map[string]string{}
	last := map[string]string{}

	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		switch {
		case strings.HasPrefix(line, "CURRENT\t"):
			status.CurrentUser = strings.TrimSpace(strings.TrimPrefix(line, "CURRENT\t"))
		case strings.HasPrefix(line, "ADMINGROUP\t"):
			status.AdminGroup = strings.TrimSpace(strings.TrimPrefix(line, "ADMINGROUP\t"))
		case strings.HasPrefix(line, "USER\t"):
			fields := strings.SplitN(line, "\t", 7)
			if len(fields) < 7 {
				continue
			}
			name := fields[1]
			drafts[name] = userDraft{name: name, uid: fields[2], gid: fields[3], gecos: fields[4], home: fields[5], shell: fields[6]}
			order = append(order, name)
		case strings.HasPrefix(line, "GROUP\t"):
			fields := strings.SplitN(line, "\t", 4)
			if len(fields) < 4 {
				continue
			}
			gid, _ := strconv.Atoi(strings.TrimSpace(fields[2]))
			name := fields[1]
			groupGID[name] = gid
			gidToName[gid] = name
			for _, member := range strings.Split(fields[3], ",") {
				member = strings.TrimSpace(member)
				if member != "" {
					groupExplicit[name] = append(groupExplicit[name], member)
				}
			}
		case strings.HasPrefix(line, "LOCK\t"):
			fields := strings.Split(line, "\t")
			if len(fields) >= 3 {
				locked[fields[1]] = fields[2] == "!" || fields[2] == "*"
			}
			if len(fields) >= 4 {
				if days, err := strconv.Atoi(strings.TrimSpace(fields[3])); err == nil && days > 0 {
					expiry[fields[1]] = time.Unix(int64(days)*86400, 0).UTC().Format("2006-01-02")
				}
			}
		case strings.HasPrefix(line, "LAST\t"):
			value := strings.TrimPrefix(line, "LAST\t")
			fields := strings.Fields(value)
			if len(fields) < 2 {
				continue
			}
			name := fields[0]
			if name == "reboot" || name == "shutdown" || strings.HasPrefix(name, "wtmp") {
				continue
			}
			if _, exists := last[name]; exists {
				continue
			}
			for _, field := range fields[1:] {
				if parsed, err := time.Parse(time.RFC3339, field); err == nil {
					last[name] = parsed.Format("Jan 2, 2006 at 3:04 PM")
					break
				}
			}
		}
	}

	groupsByUser := map[string]map[string]bool{}
	for name := range drafts {
		groupsByUser[name] = map[string]bool{}
	}
	for group, members := range groupExplicit {
		for _, member := range members {
			if groupsByUser[member] != nil {
				groupsByUser[member][group] = true
			}
		}
	}
	for _, name := range order {
		draft := drafts[name]
		gid, _ := strconv.Atoi(draft.gid)
		primary := gidToName[gid]
		if primary != "" {
			groupsByUser[name][primary] = true
		}
	}
	for _, name := range order {
		draft := drafts[name]
		uid, _ := strconv.Atoi(draft.uid)
		gid, _ := strconv.Atoi(draft.gid)
		primary := gidToName[gid]
		groups := []string{}
		if primary != "" {
			groups = append(groups, primary)
		}
		others := []string{}
		for group := range groupsByUser[name] {
			if group != primary {
				others = append(others, group)
			}
		}
		sort.Strings(others)
		groups = append(groups, others...)
		entry := SystemUser{
			Name:         name,
			UID:          uid,
			GID:          gid,
			Gecos:        draft.gecos,
			Home:         draft.home,
			Shell:        draft.shell,
			Groups:       groups,
			PrimaryGroup: primary,
			System:       uid != 0 && (uid < 1000 || uid >= 65534),
			Root:         uid == 0,
			Current:      name == status.CurrentUser,
			Locked:       locked[name],
			LastLogin:    "Never",
			Expires:      expiry[name],
		}
		if status.AdminGroup != "" && containsString(groups, status.AdminGroup) {
			entry.Admin = true
		}
		if value, ok := last[name]; ok {
			entry.LastLogin = value
		}
		status.Users = append(status.Users, entry)
	}
	sort.SliceStable(status.Users, func(i, j int) bool {
		return status.Users[i].UID < status.Users[j].UID
	})

	primaryGroup := map[string]bool{}
	for _, user := range status.Users {
		if user.PrimaryGroup != "" {
			primaryGroup[user.PrimaryGroup] = true
		}
	}
	for name, gid := range groupGID {
		members := map[string]bool{}
		for _, member := range groupExplicit[name] {
			members[member] = true
		}
		for _, user := range status.Users {
			if user.GID == gid {
				members[user.Name] = true
			}
		}
		list := make([]string, 0, len(members))
		for member := range members {
			list = append(list, member)
		}
		sort.Strings(list)
		status.Groups = append(status.Groups, SystemGroup{
			Name:    name,
			GID:     gid,
			Members: list,
			System:  gid < 1000,
			Primary: primaryGroup[name],
		})
	}
	sort.SliceStable(status.Groups, func(i, j int) bool {
		return status.Groups[i].Name < status.Groups[j].Name
	})
	return status
}

func (s *Service) SudoRules(ctx context.Context, serverID string) (string, error) {
	script := sudoMaybePreamble + `if [ -r /etc/sudoers ]; then cat /etc/sudoers; else $SUDO cat /etc/sudoers 2>/dev/null; fi
for f in /etc/sudoers.d/*; do
  [ -f "$f" ] || continue
  echo
  echo "# --- $f ---"
  if [ -r "$f" ]; then cat "$f"; else $SUDO cat "$f" 2>/dev/null; fi
done`
	out, _, err := s.run(ctx, serverID, script)
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "No sudo rules found.", nil
	}
	return out, nil
}

func (s *Service) UserSessions(ctx context.Context, serverID string) ([]SessionInfo, error) {
	script := `if command -v who >/dev/null 2>&1; then who -u 2>/dev/null | while IFS= read -r line; do printf 'WHO\t%s\n' "$line"; done; fi`
	out, _, err := s.run(ctx, serverID, script)
	if err != nil {
		return nil, err
	}
	sessions := []SessionInfo{}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		if !strings.HasPrefix(line, "WHO\t") {
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(line, "WHO\t"))
		if len(fields) < 3 {
			continue
		}
		session := SessionInfo{User: fields[0], TTY: fields[1]}
		switch {
		case len(fields) >= 7 && regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(fields[2]):
			session.Login = fields[2] + " " + fields[3]
			session.Idle = fields[4]
			session.PID, _ = strconv.Atoi(fields[5])
			session.Host = strings.Trim(fields[6], "()")
		case len(fields) >= 5:
			session.Login = fields[2]
			session.Idle = fields[3]
			session.PID, _ = strconv.Atoi(fields[4])
			if len(fields) > 5 {
				session.Host = strings.Trim(fields[len(fields)-1], "()")
			}
		}
		sessions = append(sessions, session)
	}
	return sessions, nil
}

func validateAccountName(name string) error {
	if !safeUnixName.MatchString(name) {
		return errors.New("use lowercase letters, digits, underscores or dashes for the user name")
	}
	return nil
}

func validateShell(shell string) error {
	if !safeUnixPath.MatchString(shell) || strings.Contains(shell, "..") {
		return errors.New("enter a valid login shell path")
	}
	return nil
}

func validateHome(home string) error {
	if !safeUnixPath.MatchString(home) || strings.Contains(home, "..") {
		return errors.New("enter a valid home directory path")
	}
	return nil
}

func validateGroupNames(groups []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(groups))
	for _, group := range groups {
		group = strings.TrimSpace(group)
		if group == "" || seen[group] {
			continue
		}
		if !safeUnixName.MatchString(group) {
			return nil, fmt.Errorf("invalid group name %q", group)
		}
		seen[group] = true
		out = append(out, group)
	}
	return out, nil
}

func validateExpiry(expires string) (string, error) {
	expires = strings.TrimSpace(expires)
	if expires == "" {
		return "", nil
	}
	if !safeExpiry.MatchString(expires) {
		return "", errors.New("enter the expiry date as YYYY-MM-DD")
	}
	if _, err := time.Parse("2006-01-02", expires); err != nil {
		return "", errors.New("enter a valid expiry date")
	}
	return expires, nil
}

func validateSSHKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	for _, line := range strings.Split(key, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		valid := strings.HasPrefix(line, "ssh-") || strings.HasPrefix(line, "ecdsa-") || strings.HasPrefix(line, "sk-ssh-") || strings.HasPrefix(line, "sk-ecdsa-")
		if !valid {
			return errors.New("the SSH key must be an authorized_keys line")
		}
	}
	return nil
}

func (s *Service) CreateUser(ctx context.Context, serverID string, in CreateUserInput) (SystemActionResult, error) {
	in.Name = strings.TrimSpace(in.Name)
	if err := validateAccountName(in.Name); err != nil {
		return SystemActionResult{}, err
	}
	in.FullName = strings.TrimSpace(in.FullName)
	if strings.ContainsAny(in.FullName, "\r\n") {
		return SystemActionResult{}, errors.New("the full name cannot contain newlines")
	}
	in.Shell = strings.TrimSpace(in.Shell)
	if in.Shell == "" {
		in.Shell = "/bin/bash"
	}
	if err := validateShell(in.Shell); err != nil {
		return SystemActionResult{}, err
	}
	in.Home = strings.TrimSpace(in.Home)
	if in.Home == "" {
		in.Home = "/home/" + in.Name
	}
	if err := validateHome(in.Home); err != nil {
		return SystemActionResult{}, err
	}
	in.PrimaryGroup = strings.TrimSpace(in.PrimaryGroup)
	if in.PrimaryGroup == "" {
		in.PrimaryGroup = "__new__"
	}
	if in.PrimaryGroup != "__new__" && !safeUnixName.MatchString(in.PrimaryGroup) {
		return SystemActionResult{}, errors.New("enter a valid primary group")
	}
	groups, err := validateGroupNames(in.Groups)
	if err != nil {
		return SystemActionResult{}, err
	}
	if in.PrimaryGroup != "__new__" {
		filtered := groups[:0]
		for _, group := range groups {
			if group != in.PrimaryGroup {
				filtered = append(filtered, group)
			}
		}
		groups = filtered
	}
	expires, err := validateExpiry(in.Expires)
	if err != nil {
		return SystemActionResult{}, err
	}
	if len(in.Password) > 256 || strings.ContainsAny(in.Password, "\r\n\x00") {
		return SystemActionResult{}, errors.New("the password is not valid")
	}
	if err := validateSSHKey(in.SSHKey); err != nil {
		return SystemActionResult{}, err
	}
	return s.runSystemAction(ctx, serverID, createUserScript(in, groups, expires), "User "+in.Name+" created")
}

func createUserScript(in CreateUserInput, groups []string, expires string) string {
	boolFlag := func(value bool) string {
		if value {
			return "1"
		}
		return "0"
	}
	script := sudoPreamble + `if id -u ` + quote(in.Name) + ` >/dev/null 2>&1; then echo "User ` + in.Name + ` already exists." >&2; exit 1; fi
SYSOPT=""
[ "` + boolFlag(in.SystemAccount) + `" = "1" ] && SYSOPT="--system"
HOMEFLAG="-m"
[ "` + boolFlag(in.CreateHome) + `" = "0" ] && HOMEFLAG="-M"
if [ ` + quote(in.PrimaryGroup) + ` = "__new__" ]; then
  GROUPOPT="-U"
  GROUPNAME=""
else
  getent group ` + quote(in.PrimaryGroup) + ` >/dev/null 2>&1 || { echo "Primary group ` + in.PrimaryGroup + ` not found." >&2; exit 1; }
  GROUPOPT="-g"
  GROUPNAME=` + in.PrimaryGroup + `
fi
EXPIRY=""
[ -n ` + quote(expires) + ` ] && EXPIRY="-e ` + expires + `"
$SUDO useradd $SYSOPT $HOMEFLAG $GROUPOPT $GROUPNAME -d ` + quote(in.Home) + ` -s ` + quote(in.Shell) + ` -c ` + quote(in.FullName) + ` $EXPIRY ` + quote(in.Name) + `
`
	script += `GROUPS_CSV=` + quote(strings.Join(groups, ",")) + `
ADMIN_GROUP=""
if getent group sudo >/dev/null 2>&1; then ADMIN_GROUP=sudo; elif getent group wheel >/dev/null 2>&1; then ADMIN_GROUP=wheel; fi
if [ "` + boolFlag(in.Admin) + `" = "1" ] && [ -n "$ADMIN_GROUP" ]; then
  if [ -n "$GROUPS_CSV" ]; then GROUPS_CSV="$GROUPS_CSV,$ADMIN_GROUP"; else GROUPS_CSV="$ADMIN_GROUP"; fi
fi
if [ -n "$GROUPS_CSV" ]; then $SUDO usermod -aG "$GROUPS_CSV" ` + quote(in.Name) + `; fi
`
	script += `if [ -n ` + quote(in.Password) + ` ]; then
  printf '%s\n' ` + quote(in.Name+":"+in.Password) + ` | $SUDO chpasswd
else
  $SUDO passwd -l ` + quote(in.Name) + ` >/dev/null 2>&1 || true
fi
`
	if in.ForcePasswordChange {
		script += `$SUDO chage -d 0 ` + quote(in.Name) + "\n"
	}
	if strings.TrimSpace(in.SSHKey) != "" {
		script += `$SUDO mkdir -p ` + quote(in.Home+"/.ssh") + `
printf '%s\n' ` + quote(in.SSHKey) + ` | $SUDO tee ` + quote(in.Home+"/.ssh/authorized_keys") + ` >/dev/null
$SUDO chmod 700 ` + quote(in.Home+"/.ssh") + `
$SUDO chmod 600 ` + quote(in.Home+"/.ssh/authorized_keys") + `
$SUDO chown -R ` + quote(in.Name+":") + ` ` + quote(in.Home+"/.ssh") + ` 2>/dev/null || true
`
	}
	script += `echo ` + quote("User "+in.Name+" created.")
	return script
}

func (s *Service) UpdateUser(ctx context.Context, serverID string, in UpdateUserInput) (SystemActionResult, error) {
	in.Name = strings.TrimSpace(in.Name)
	if !safeUnixName.MatchString(in.Name) {
		return SystemActionResult{}, errors.New("invalid user name")
	}
	in.FullName = strings.TrimSpace(in.FullName)
	if strings.ContainsAny(in.FullName, "\r\n") {
		return SystemActionResult{}, errors.New("the full name cannot contain newlines")
	}
	in.Shell = strings.TrimSpace(in.Shell)
	if err := validateShell(in.Shell); err != nil {
		return SystemActionResult{}, err
	}
	groups, err := validateGroupNames(in.Groups)
	if err != nil {
		return SystemActionResult{}, err
	}
	expires, err := validateExpiry(in.Expires)
	if err != nil {
		return SystemActionResult{}, err
	}
	boolFlag := "0"
	if in.Admin {
		boolFlag = "1"
	}
	force := "0"
	if in.ForcePasswordChange {
		force = "1"
	}
	script := sudoPreamble + `id -u ` + quote(in.Name) + ` >/dev/null 2>&1 || { echo "User ` + in.Name + ` not found." >&2; exit 1; }
$SUDO usermod -c ` + quote(in.FullName) + ` -s ` + quote(in.Shell) + ` ` + quote(in.Name) + `
GROUPS_CSV=` + quote(strings.Join(groups, ",")) + `
ADMIN_GROUP=""
if getent group sudo >/dev/null 2>&1; then ADMIN_GROUP=sudo; elif getent group wheel >/dev/null 2>&1; then ADMIN_GROUP=wheel; fi
if [ "` + boolFlag + `" = "1" ] && [ -n "$ADMIN_GROUP" ]; then
  if [ -n "$GROUPS_CSV" ]; then GROUPS_CSV="$GROUPS_CSV,$ADMIN_GROUP"; else GROUPS_CSV="$ADMIN_GROUP"; fi
fi
if [ -n "$GROUPS_CSV" ]; then $SUDO usermod -G "$GROUPS_CSV" ` + quote(in.Name) + `; else $SUDO usermod -G "" ` + quote(in.Name) + `; fi
if [ -n ` + quote(expires) + ` ]; then $SUDO usermod -e ` + quote(expires) + ` ` + quote(in.Name) + `; else $SUDO usermod -e "" ` + quote(in.Name) + `; fi
if [ "` + force + `" = "1" ]; then $SUDO chage -d 0 ` + quote(in.Name) + `; fi
echo ` + quote("User "+in.Name+" updated.")
	return s.runSystemAction(ctx, serverID, script, "User "+in.Name+" updated")
}

func (s *Service) DeleteUser(ctx context.Context, serverID, name string, removeHome bool) (SystemActionResult, error) {
	name = strings.TrimSpace(name)
	if !safeUnixName.MatchString(name) {
		return SystemActionResult{}, errors.New("invalid user name")
	}
	flag := ""
	if removeHome {
		flag = "-r"
	}
	script := sudoPreamble + `if [ ` + quote(name) + ` = "root" ] || [ ` + quote(name) + ` = "$(id -un)" ]; then echo "Refusing to delete root or the current user." >&2; exit 1; fi
id -u ` + quote(name) + ` >/dev/null 2>&1 || { echo "User ` + name + ` not found." >&2; exit 1; }
$SUDO userdel ` + flag + ` ` + quote(name) + `
echo ` + quote("User "+name+" deleted.")
	return s.runSystemAction(ctx, serverID, script, "User "+name+" deleted")
}

func (s *Service) SetUserPassword(ctx context.Context, serverID, name, password string) (SystemActionResult, error) {
	name = strings.TrimSpace(name)
	if !safeUnixName.MatchString(name) {
		return SystemActionResult{}, errors.New("invalid user name")
	}
	if len(password) > 256 || strings.ContainsAny(password, "\r\n\x00") {
		return SystemActionResult{}, errors.New("the password is not valid")
	}
	if password == "" {
		return SystemActionResult{}, errors.New("enter a password")
	}
	script := sudoPreamble + `id -u ` + quote(name) + ` >/dev/null 2>&1 || { echo "User ` + name + ` not found." >&2; exit 1; }
printf '%s\n' ` + quote(name+":"+password) + ` | $SUDO chpasswd
echo ` + quote("Password updated for "+name+".")
	return s.runSystemAction(ctx, serverID, script, "Password updated for "+name)
}

func (s *Service) SetUserLocked(ctx context.Context, serverID, name string, locked bool) (SystemActionResult, error) {
	name = strings.TrimSpace(name)
	if !safeUnixName.MatchString(name) {
		return SystemActionResult{}, errors.New("invalid user name")
	}
	if name == "root" {
		return SystemActionResult{}, errors.New("refusing to lock or unlock root")
	}
	action := "unlock"
	command := `$SUDO usermod -U ` + quote(name) + `
$SUDO passwd -u ` + quote(name) + ` >/dev/null 2>&1 || true`
	message := "User " + name + " unlocked"
	if locked {
		action = "lock"
		command = `$SUDO usermod -L ` + quote(name) + `
$SUDO passwd -l ` + quote(name) + ` >/dev/null 2>&1 || true`
		message = "User " + name + " locked"
	}
	script := sudoPreamble + `id -u ` + quote(name) + ` >/dev/null 2>&1 || { echo "User ` + name + ` not found." >&2; exit 1; }
` + command + `
echo ` + quote(message+".")
	return s.runSystemAction(ctx, serverID, script, message+" ("+action+")")
}

func (s *Service) CreateGroup(ctx context.Context, serverID string, in CreateGroupInput) (SystemActionResult, error) {
	in.Name = strings.TrimSpace(in.Name)
	if !safeUnixName.MatchString(in.Name) {
		return SystemActionResult{}, errors.New("use lowercase letters, digits, underscores or dashes for the group name")
	}
	if in.GID < 0 || in.GID > 65534 {
		return SystemActionResult{}, errors.New("enter a valid group id")
	}
	gidFlag := ""
	if in.GID > 0 {
		if in.GID < 1000 {
			return SystemActionResult{}, errors.New("use a group id of 1000 or higher")
		}
		gidFlag = "-g " + strconv.Itoa(in.GID)
	}
	script := sudoPreamble + `getent group ` + quote(in.Name) + ` >/dev/null 2>&1 && { echo "Group ` + in.Name + ` already exists." >&2; exit 1; }
$SUDO groupadd ` + gidFlag + ` ` + quote(in.Name) + `
echo ` + quote("Group "+in.Name+" created.")
	return s.runSystemAction(ctx, serverID, script, "Group "+in.Name+" created")
}

func (s *Service) DeleteGroup(ctx context.Context, serverID, name string) (SystemActionResult, error) {
	name = strings.TrimSpace(name)
	if !safeUnixName.MatchString(name) {
		return SystemActionResult{}, errors.New("invalid group name")
	}
	script := sudoPreamble + `gid=$(getent group ` + quote(name) + ` | cut -d: -f3)
[ -n "$gid" ] || { echo "Group ` + name + ` not found." >&2; exit 1; }
if [ "$gid" -lt 1000 ]; then echo "Refusing to delete a system group." >&2; exit 1; fi
if getent passwd | awk -F: -v g="$gid" '$4==g {found=1} END {exit !found}'; then echo "Refusing to delete a user's primary group." >&2; exit 1; fi
$SUDO groupdel ` + quote(name) + `
echo ` + quote("Group "+name+" deleted.")
	return s.runSystemAction(ctx, serverID, script, "Group "+name+" deleted")
}

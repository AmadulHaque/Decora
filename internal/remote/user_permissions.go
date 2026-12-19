package remote

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type UserFolderAccess struct {
	Path   string `json:"path"`
	Owner  string `json:"owner"`
	Group  string `json:"group"`
	Mode   string `json:"mode"`
	Access string `json:"access"` // owner, write, read
	Reason string `json:"reason"`
}

type UserFolderPermissions struct {
	User          string             `json:"user"`
	Groups        []string           `json:"groups"`
	Sudo          bool               `json:"sudo"`
	SudoRules     string             `json:"sudoRules,omitempty"`
	Home          string             `json:"home,omitempty"`
	Shell         string             `json:"shell,omitempty"`
	Folders       []UserFolderAccess `json:"folders"`
	WritablePaths []string           `json:"writablePaths"`
}

type FolderPermissionResult struct {
	User     string   `json:"user"`
	Folder   string   `json:"folder"`
	Access   string   `json:"access"`
	Revoke   bool     `json:"revoke"`
	Applied  bool     `json:"applied"`
	Commands []string `json:"commands"`
	Script   string   `json:"script"`
	Output   string   `json:"output,omitempty"`
	Error    string   `json:"error,omitempty"`
}

var safeFolderPath = regexp.MustCompile(`^/[A-Za-z0-9._/@+-]*$`)

func normalizeFolderPath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.Contains(raw, "..") || !safeFolderPath.MatchString(raw) {
		return "", errors.New("folder must be an absolute path without spaces or '..'")
	}
	cleaned := strings.TrimRight(raw, "/")
	if cleaned == "" {
		cleaned = "/"
	}
	if cleaned == "/" {
		return "", errors.New("choose a folder inside the server, not the filesystem root")
	}
	return cleaned, nil
}

// BuildFolderPermissionCommands returns the exact chown/chmod commands for a
// grant or revoke. It is pure so the preview and tests show exactly what runs.
func BuildFolderPermissionCommands(user, folder, access string, revoke bool, webGroup string) ([]string, error) {
	user = strings.TrimSpace(user)
	if user == "" || strings.ContainsAny(user, " \t\n'\"`$;") || strings.HasPrefix(user, "-") {
		return nil, errors.New("invalid user name")
	}
	clean, err := normalizeFolderPath(folder)
	if err != nil {
		return nil, err
	}
	access = strings.ToLower(strings.TrimSpace(access))
	if access != "read" && access != "write" && access != "owner" {
		return nil, errors.New("access must be read, write or owner")
	}
	if strings.TrimSpace(webGroup) == "" {
		webGroup = "www-data"
	}
	q := func(value string) string { return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'" }
	ownerSpec := q(user + ":" + webGroup)
	folderQ := q(clean)
	var cmds []string
	if revoke {
		switch access {
		case "owner":
			cmds = []string{
				"chown -R root:" + q(webGroup) + " " + folderQ,
				"chmod -R u+rwX,g+rX,o-rwx " + folderQ,
			}
		case "write":
			cmds = []string{"chmod -R g-w,o-w " + folderQ}
		case "read":
			cmds = []string{"chmod -R o-rwx " + folderQ}
		}
		return cmds, nil
	}
	switch access {
	case "read":
		cmds = []string{"chmod -R u+rwX,g+rX,o+rX " + folderQ}
	case "write":
		cmds = []string{
			"chown -R " + ownerSpec + " " + folderQ,
			"chmod -R u+rwX,g+rwX,o+rX " + folderQ,
		}
	case "owner":
		cmds = []string{
			"chown -R " + ownerSpec + " " + folderQ,
			"chmod -R u+rwX,g+rX,o-rwx " + folderQ,
		}
	}
	return cmds, nil
}

func accessForFolder(owner, group, mode, user string, groups []string) string {
	if owner == user {
		return "owner"
	}
	isGroup := false
	for _, g := range groups {
		if g == group {
			isGroup = true
			break
		}
	}
	digits := mode
	if len(digits) > 3 {
		digits = digits[len(digits)-3:]
	}
	if len(digits) == 3 {
		groupDigit := int(digits[1] - '0')
		otherDigit := int(digits[2] - '0')
		groupWrite := groupDigit&2 != 0
		otherWrite := otherDigit&2 != 0
		groupRead := groupDigit&4 != 0
		otherRead := otherDigit&4 != 0
		if (isGroup && groupWrite) || otherWrite {
			return "write"
		}
		if (isGroup && groupRead) || otherRead || owner == user {
			return "read"
		}
	}
	return "none"
}

func parseUserFolderPermissions(out, user string) UserFolderPermissions {
	result := UserFolderPermissions{User: user, Groups: []string{}, Folders: []UserFolderAccess{}, WritablePaths: []string{}}
	sudoRuleLines := []string{}
	seenPaths := map[string]bool{}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		fields := strings.Split(line, "\t")
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "HOME":
			if len(fields) > 1 {
				result.Home = fields[1]
			}
		case "SHELL":
			if len(fields) > 1 {
				result.Shell = fields[1]
			}
		case "GROUP":
			if len(fields) > 1 && strings.TrimSpace(fields[1]) != "" {
				result.Groups = append(result.Groups, fields[1])
			}
		case "SUDO":
			if len(fields) > 1 && fields[1] == "1" {
				result.Sudo = true
			}
		case "SUDORULE":
			if len(fields) > 1 {
				sudoRuleLines = append(sudoRuleLines, fields[1])
			}
		case "FOLDER":
			if len(fields) < 5 {
				continue
			}
			folder := fields[1]
			if seenPaths[folder] {
				continue
			}
			seenPaths[folder] = true
			access := accessForFolder(fields[2], fields[3], fields[4], user, result.Groups)
			reason := "Owned by " + fields[2] + ":" + fields[3] + " (" + fields[4] + ")"
			if access == "owner" {
				reason = "Owned by " + user
			} else if access == "write" {
				reason = "Writable through group " + fields[3] + " or other permission (" + fields[4] + ")"
			} else if access == "read" {
				reason = "Readable (" + fields[4] + ")"
			}
			if fields[2] == user || access == "write" || access == "read" {
				result.Folders = append(result.Folders, UserFolderAccess{Path: folder, Owner: fields[2], Group: fields[3], Mode: fields[4], Access: access, Reason: reason})
				if access == "owner" || access == "write" {
					result.WritablePaths = append(result.WritablePaths, folder)
				}
			}
		}
	}
	sort.Strings(result.Groups)
	result.SudoRules = strings.Join(sudoRuleLines, "\n")
	return result
}

const userFolderPermissionsScript = sudoMaybePreamble + `USER_NAME=__USER__
if ! id "$USER_NAME" >/dev/null 2>&1; then echo "ERROR	user not found"; exit 0; fi
printf 'HOME\t%s\n' "$(getent passwd "$USER_NAME" | cut -d: -f6)"
printf 'SHELL\t%s\n' "$(getent passwd "$USER_NAME" | cut -d: -f7)"
id -nG "$USER_NAME" 2>/dev/null | tr ' ' '\n' | while IFS= read -r g; do [ -n "$g" ] && printf 'GROUP\t%s\n' "$g"; done
SUDO_OK=0
if [ "$USER_NAME" = "root" ]; then SUDO_OK=1; fi
for admin in sudo wheel admin; do
  if getent group "$admin" >/dev/null 2>&1 && id -nG "$USER_NAME" 2>/dev/null | tr ' ' '\n' | grep -qx "$admin"; then SUDO_OK=1; fi
done
if [ -r /etc/sudoers ] && grep -Eq "^[[:space:]]*$USER_NAME[[:space:]]" /etc/sudoers 2>/dev/null; then SUDO_OK=1; fi
if [ -d /etc/sudoers.d ]; then
  for f in /etc/sudoers.d/*; do
    [ -f "$f" ] || continue
    if grep -Eq "^[[:space:]]*$USER_NAME[[:space:]]" "$f" 2>/dev/null; then SUDO_OK=1; echo "SUDORULE	$(basename "$f")"; fi
  done
fi
printf 'SUDO\t%s\n' "$SUDO_OK"
for base in /var/www /srv /opt /home /var/lib; do
  [ -d "$base" ] || continue
  find "$base" -maxdepth 3 -type d -print 2>/dev/null | head -n 120 | while IFS= read -r p; do
    stat -c 'FOLDER	%n	%U	%G	%a' -- "$p" 2>/dev/null || true
  done
done
`

func (s *Service) UserFolderPermissions(ctx context.Context, serverID, user string) (UserFolderPermissions, error) {
	user = strings.TrimSpace(user)
	if user == "" || strings.ContainsAny(user, " \t\n'\"`$;") || strings.HasPrefix(user, "-") {
		return UserFolderPermissions{}, errors.New("invalid user name")
	}
	script := strings.ReplaceAll(userFolderPermissionsScript, "__USER__", quote(user))
	out, _, err := s.run(ctx, serverID, script)
	if err != nil {
		return UserFolderPermissions{}, err
	}
	if strings.Contains(out, "ERROR\tuser not found") {
		return UserFolderPermissions{}, fmt.Errorf("user %q was not found on this server", user)
	}
	return parseUserFolderPermissions(out, user), nil
}

func (s *Service) ApplyUserFolderPermission(ctx context.Context, serverID, user, folder, access string, revoke, confirm bool) (FolderPermissionResult, error) {
	commands, err := BuildFolderPermissionCommands(user, folder, access, revoke, "www-data")
	if err != nil {
		return FolderPermissionResult{}, err
	}
	clean, _ := normalizeFolderPath(folder)
	result := FolderPermissionResult{User: user, Folder: clean, Access: strings.ToLower(access), Revoke: revoke, Commands: commands}
	result.Script = "set -e\n" + sudoMaybePreamble + strings.Join(commands, "\n") + "\n"
	if !confirm {
		return result, nil
	}
	script := "set -e\n" + sudoMaybePreamble + "if [ \"$(id -u)\" != \"0\" ] && ! command -v sudo >/dev/null 2>&1; then echo 'Administrator rights required to change folder ownership/permissions.' >&2; exit 1; fi\n" +
		"if [ \"$(id -u)\" != \"0\" ] && ! sudo -n true 2>/dev/null; then echo 'Administrator rights required (passwordless sudo unavailable). Copy the exact commands and run them as root.' >&2; exit 1; fi\n"
	for _, cmd := range commands {
		script += "$SUDO " + cmd + "\n"
	}
	out, _, runErr := s.run(ctx, serverID, script)
	if runErr != nil {
		result.Error = RedactSecretsForDeploy(runErr.Error())
		return result, runErr
	}
	result.Applied = true
	result.Output = strings.TrimSpace(out)
	return result, nil
}

func RedactSecretsForDeploy(value string) string {
	return strings.TrimSpace(value)
}

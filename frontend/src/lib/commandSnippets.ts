export interface CommandSnippet {
  id: string;
  name: string;
  command: string;
  description: string;
  category: string;
  custom?: boolean;
}

export const DEFAULT_SNIPPETS: CommandSnippet[] = [
  {
    id: "default-system-info",
    name: "System info",
    command: "uname -a && uptime",
    description: "Kernel, hostname and load average.",
    category: "System",
  },
  {
    id: "default-disk-usage",
    name: "Disk usage",
    command: "df -h",
    description: "Free space on every mounted filesystem.",
    category: "Disk & memory",
  },
  {
    id: "default-dir-sizes",
    name: "Directory sizes",
    command: "du -sh * | sort -h",
    description: "Largest items in the current directory.",
    category: "Disk & memory",
  },
  {
    id: "default-large-files",
    name: "Find large files",
    command: "find /var -xdev -type f -size +100M -exec ls -lh {} \\; 2>/dev/null | sort -k5 -h",
    description: "Files over 100 MB under /var, largest last.",
    category: "Disk & memory",
  },
  {
    id: "default-inodes",
    name: "Inode usage",
    command: "df -i",
    description: "Check whether inodes are exhausted.",
    category: "Disk & memory",
  },
  {
    id: "default-memory",
    name: "Memory and swap",
    command: "free -h",
    description: "RAM and swap usage at a glance.",
    category: "Disk & memory",
  },
  {
    id: "default-top-memory",
    name: "Top memory processes",
    command: "ps aux --sort=-%mem | head -15",
    description: "Processes using the most memory.",
    category: "Processes",
  },
  {
    id: "default-top-cpu",
    name: "Top CPU processes",
    command: "ps aux --sort=-%cpu | head -15",
    description: "Processes using the most CPU.",
    category: "Processes",
  },
  {
    id: "default-running-services",
    name: "Running services",
    command: "systemctl list-units --type=service --state=running --no-pager",
    description: "Every running systemd service.",
    category: "Services & logs",
  },
  {
    id: "default-failed-services",
    name: "Failed services",
    command: "systemctl --failed --no-pager",
    description: "Services that failed to start.",
    category: "Services & logs",
  },
  {
    id: "default-service-status",
    name: "Service status",
    command: "systemctl status <service> --no-pager -l",
    description: "Status and recent logs for one service.",
    category: "Services & logs",
  },
  {
    id: "default-restart-service",
    name: "Restart service",
    command: "sudo systemctl restart <service>",
    description: "Restart a systemd service.",
    category: "Services & logs",
  },
  {
    id: "default-journal-errors",
    name: "Journal errors",
    command: "sudo journalctl -p err -n 100 --no-pager",
    description: "Last 100 error-level journal lines.",
    category: "Services & logs",
  },
  {
    id: "default-follow-journal",
    name: "Follow service log",
    command: "sudo journalctl -u <service> -f",
    description: "Stream logs for one service.",
    category: "Services & logs",
  },
  {
    id: "default-ssh-logins",
    name: "SSH login activity",
    command: "sudo journalctl -u ssh -n 50 --no-pager",
    description: "Recent SSH logins and failures.",
    category: "Services & logs",
  },
  {
    id: "default-nginx-test",
    name: "Test nginx config",
    command: "sudo nginx -t",
    description: "Validate nginx configuration before reloading.",
    category: "Nginx",
  },
  {
    id: "default-nginx-reload",
    name: "Reload nginx",
    command: "sudo systemctl reload nginx",
    description: "Reload nginx without dropping connections.",
    category: "Nginx",
  },
  {
    id: "default-nginx-error-log",
    name: "Follow nginx errors",
    command: "sudo tail -f /var/log/nginx/error.log",
    description: "Stream the nginx error log.",
    category: "Nginx",
  },
  {
    id: "default-nginx-sites",
    name: "Enabled sites",
    command: "ls -l /etc/nginx/sites-enabled/",
    description: "List enabled nginx site configs.",
    category: "Nginx",
  },
  {
    id: "default-docker-ps",
    name: "Docker containers",
    command: "docker ps -a --format 'table {{.Names}}\\t{{.Image}}\\t{{.Status}}\\t{{.Ports}}'",
    description: "All containers with status and ports.",
    category: "Docker",
  },
  {
    id: "default-docker-logs",
    name: "Docker logs",
    command: "docker logs -f --tail 100 <container>",
    description: "Follow a container's logs.",
    category: "Docker",
  },
  {
    id: "default-docker-stats",
    name: "Docker stats",
    command: "docker stats --no-stream",
    description: "CPU, memory and network per container.",
    category: "Docker",
  },
  {
    id: "default-docker-disk",
    name: "Docker disk usage",
    command: "docker system df",
    description: "Space used by images, containers and volumes.",
    category: "Docker",
  },
  {
    id: "default-docker-compose",
    name: "Compose status",
    command: "docker compose ps",
    description: "Status of services in this compose project.",
    category: "Docker",
  },
  {
    id: "default-logged-users",
    name: "Logged-in users",
    command: "who; w",
    description: "Who is logged in and what they are running.",
    category: "Users & permissions",
  },
  {
    id: "default-user-list",
    name: "User list",
    command: "cut -d: -f1,3,7 /etc/passwd | sort",
    description: "Local accounts with UID and shell.",
    category: "Users & permissions",
  },
  {
    id: "default-permissions",
    name: "Permissions",
    command: "ls -la",
    description: "Detailed listing including hidden files.",
    category: "Users & permissions",
  },
  {
    id: "default-fix-ownership",
    name: "Fix ownership",
    command: "sudo chown -R www-data:www-data <path>",
    description: "Set web ownership recursively.",
    category: "Users & permissions",
  },
  {
    id: "default-world-writable",
    name: "World-writable files",
    command: "find <path> -type f -perm -o+w -print",
    description: "Find files anyone can write to.",
    category: "Users & permissions",
  },
  {
    id: "default-open-ports",
    name: "Open ports",
    command: "sudo ss -tulpn",
    description: "Listening TCP/UDP ports and processes.",
    category: "Network & security",
  },
  {
    id: "default-firewall",
    name: "Firewall rules",
    command: "sudo ufw status verbose",
    description: "UFW rules and default policy.",
    category: "Network & security",
  },
  {
    id: "default-sshd-test",
    name: "Test sshd config",
    command: "sudo sshd -t",
    description: "Validate sshd configuration before reloading.",
    category: "Network & security",
  },
  {
    id: "default-hostname",
    name: "Hostname and IPs",
    command: "hostname && hostname -I",
    description: "Hostname and local addresses.",
    category: "Network & security",
  },
  {
    id: "default-apt-updates",
    name: "Package updates",
    command: "sudo apt update && apt list --upgradable",
    description: "Refresh and list available updates.",
    category: "Packages",
  },
  {
    id: "default-reboot-required",
    name: "Reboot required?",
    command:
      "[ -f /var/run/reboot-required ] && cat /var/run/reboot-required || echo 'No reboot required'",
    description: "Check whether the server needs a reboot.",
    category: "Packages",
  },
  {
    id: "default-cron",
    name: "Cron jobs",
    command: "crontab -l",
    description: "Current user's scheduled jobs.",
    category: "System",
  },
  {
    id: "default-systemd-timers",
    name: "Systemd timers",
    command: "systemctl list-timers --all --no-pager",
    description: "Scheduled cron-like timers and when they run next.",
    category: "Services & logs",
  },
  {
    id: "default-process-tree",
    name: "Process tree",
    command: "ps -eo pid,ppid,user,cmd --forest | head -40",
    description: "Parent and child processes in a readable tree.",
    category: "Processes",
  },
  {
    id: "default-pm2-list",
    name: "PM2 processes",
    command: "pm2 list",
    description: "PM2 process status, restarts, CPU and memory.",
    category: "Processes",
  },
  {
    id: "default-root-folders",
    name: "Largest root folders",
    command: "sudo du -xh --max-depth=1 / 2>/dev/null | sort -h",
    description: "Find which top-level folders use the most disk.",
    category: "Disk & memory",
  },
  {
    id: "default-recent-files",
    name: "Recently modified files",
    command: "find <path> -xdev -type f -mmin -60 -ls 2>/dev/null | head -50",
    description: "Files changed in the last hour under a path.",
    category: "Files & search",
  },
  {
    id: "default-search-text",
    name: "Search text in files",
    command: "grep -RIn --exclude-dir=.git --exclude-dir=node_modules -- '<text>' <path>",
    description: "Recursive text search with line numbers.",
    category: "Files & search",
  },
  {
    id: "default-ssl-dates",
    name: "SSL certificate dates",
    command: "openssl s_client -connect <domain>:443 -servername <domain> </dev/null 2>/dev/null | openssl x509 -noout -subject -dates",
    description: "Check a site certificate's subject and expiry dates.",
    category: "Network & security",
  },
  {
    id: "default-http-headers",
    name: "HTTP response headers",
    command: "curl -sSIL --max-time 10 <url>",
    description: "Follow redirects and show status and headers.",
    category: "Network & security",
  },
];

const STORAGE_KEY = "daystack.terminal.snippets.v1";

export function loadCustomSnippets(): CommandSnippet[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as CommandSnippet[];
    if (!Array.isArray(parsed)) return [];
    return parsed
      .filter(
        (item) =>
          item &&
          typeof item.id === "string" &&
          typeof item.name === "string" &&
          typeof item.command === "string",
      )
      .map((item) => ({
        id: item.id,
        name: item.name,
        command: item.command,
        description: typeof item.description === "string" ? item.description : "",
        category:
          typeof item.category === "string" && item.category ? item.category : "My commands",
        custom: true,
      }));
  } catch {
    return [];
  }
}

export function saveCustomSnippets(snippets: CommandSnippet[]): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(snippets));
  } catch {
    // Storage may be unavailable; the library still works for this session.
  }
}

export function newSnippetId(): string {
  return `custom-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
}

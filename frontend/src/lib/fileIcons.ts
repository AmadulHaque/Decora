export interface FileKind {
  icon: string;
  tone: string;
  label: string;
}

const CODE_EXT = new Set([
  "js",
  "mjs",
  "cjs",
  "jsx",
  "ts",
  "tsx",
  "vue",
  "svelte",
  "py",
  "rb",
  "go",
  "rs",
  "java",
  "c",
  "h",
  "cpp",
  "hpp",
  "cc",
  "cs",
  "php",
  "swift",
  "kt",
  "kts",
  "lua",
  "sql",
  "html",
  "htm",
  "css",
  "scss",
  "sass",
  "less",
]);

const CONFIG_EXT = new Set([
  "json",
  "jsonc",
  "yaml",
  "yml",
  "toml",
  "ini",
  "conf",
  "cfg",
  "properties",
  "env",
  "xml",
]);

const SCRIPT_EXT = new Set(["sh", "bash", "zsh", "fish", "bat", "cmd", "ps1"]);

const DOC_EXT = new Set(["md", "mdx", "txt", "rst", "adoc", "pdf"]);

const DATA_EXT = new Set(["csv", "tsv"]);

const IMAGE_EXT = new Set(["png", "jpg", "jpeg", "gif", "webp", "svg", "bmp", "ico", "avif"]);

const ARCHIVE_EXT = new Set(["zip", "tar", "gz", "tgz", "bz2", "xz", "7z", "rar", "zst"]);

const KEY_EXT = new Set(["pem", "key", "crt", "cer", "pub", "ppk"]);

function extensionOf(name: string): string {
  const lower = name.toLowerCase();
  const dot = lower.lastIndexOf(".");
  if (dot <= 0 || dot === lower.length - 1) return "";
  if (lower.startsWith(".") && lower.indexOf(".", 1) === -1) return "";
  return lower.slice(dot + 1);
}

export function fileKind(name: string, isDir: boolean): FileKind {
  if (isDir) return { icon: "folder", tone: "folder", label: "Folder" };

  const lower = name.toLowerCase();
  const ext = extensionOf(name);

  if (lower.startsWith("dockerfile") || lower.startsWith("docker-compose") || ext === "dockerfile") {
    return { icon: "docker", tone: "docker", label: "Docker file" };
  }
  if (SCRIPT_EXT.has(ext) || lower === ".bashrc" || lower === ".zshrc" || lower === ".profile") {
    return { icon: "terminal", tone: "script", label: "Script" };
  }
  if (
    CONFIG_EXT.has(ext) ||
    lower.startsWith(".env") ||
    lower === ".gitignore" ||
    lower === ".editorconfig" ||
    lower === "nginx.conf" ||
    lower === "caddyfile"
  ) {
    return { icon: "gear", tone: "config", label: "Config file" };
  }
  if (CODE_EXT.has(ext)) {
    const label = ext === "html" || ext === "htm" ? "Web page" : ext === "css" || ext === "scss" ? "Stylesheet" : "Code";
    return { icon: "code", tone: "code", label };
  }
  if (KEY_EXT.has(ext)) return { icon: "key", tone: "key", label: "Key or certificate" };
  if (IMAGE_EXT.has(ext)) return { icon: "eye", tone: "image", label: "Image" };
  if (ARCHIVE_EXT.has(ext)) return { icon: "box", tone: "archive", label: "Archive" };
  if (DATA_EXT.has(ext)) return { icon: "table", tone: "data", label: "Data file" };
  if (DOC_EXT.has(ext)) return { icon: "notes", tone: "doc", label: ext === "md" || ext === "mdx" ? "Markdown" : "Document" };
  if (ext === "log") return { icon: "notes", tone: "log", label: "Log file" };

  return { icon: "file", tone: "file", label: "File" };
}

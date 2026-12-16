import { describe, expect, it } from "vitest";
import { fileKind } from "./fileIcons";

describe("fileKind", () => {
  it("uses the folder icon for directories", () => {
    expect(fileKind("var", true)).toMatchObject({ icon: "folder", tone: "folder" });
  });

  it("maps common server file types to distinct icons", () => {
    expect(fileKind("index.html", false).icon).toBe("code");
    expect(fileKind("styles.css", false).icon).toBe("code");
    expect(fileKind("app.js", false).icon).toBe("code");
    expect(fileKind("deploy.sh", false).icon).toBe("terminal");
    expect(fileKind(".env", false).icon).toBe("gear");
    expect(fileKind("docker-compose.yml", false).icon).toBe("docker");
    expect(fileKind("README.md", false).icon).toBe("notes");
    expect(fileKind("backup.tar.gz", false).icon).toBe("box");
    expect(fileKind("logo.png", false).icon).toBe("eye");
    expect(fileKind("server.pem", false).icon).toBe("key");
    expect(fileKind("data.csv", false).icon).toBe("table");
    expect(fileKind("mystery.bin", false).icon).toBe("file");
  });
});

import { describe, expect, it } from "vitest";
import { actionResultMarkdown, prettyJSON } from "./agentMarkdown";
import { renderMarkdown } from "./markdown";

describe("agent action result markdown", () => {
  it("formats JSON results as real tables and code blocks without literal escapes", () => {
    const markdown = actionResultMarkdown({
      title: "Update .env queue config",
      module: "files",
      moduleLabel: "Files",
      status: "succeeded",
      result: JSON.stringify({
        message: "File written",
        path: "/var/www/app/.env",
        output: "Applied change\nqueue refreshed",
        exitCode: 0,
      }),
      healthStatus: "healthy · load 0.42",
    });
    expect(markdown).toContain("### Action completed — Update .env queue config");
    expect(markdown).toContain("| Status | **Completed** |");
    expect(markdown).toContain("| Path | /var/www/app/.env |");
    expect(markdown).toContain("```text\nApplied change\nqueue refreshed\n```");
    expect(markdown).not.toContain("\\n");
    expect(markdown).not.toContain('{"');
    const html = renderMarkdown(markdown, { agent: true });
    expect(html).toContain("<table>");
    expect(html).toContain('class="md-code-block"');
    expect(html).toContain("<strong>Completed</strong>");
    expect(html).not.toContain("| --- |");
  });

  it("formats failures and rollbacks with readable headings", () => {
    const failed = actionResultMarkdown({
      title: "Delete old log",
      module: "files",
      moduleLabel: "Files",
      status: "failed",
      error: "permission denied\nsecond line",
    });
    expect(failed).toContain("### Action failed — Delete old log");
    expect(failed).toContain("What went wrong");
    expect(failed).toContain("```text\npermission denied\nsecond line\n```");
    const rolled = actionResultMarkdown({
      title: "Update .env queue config",
      module: "files",
      moduleLabel: "Files",
      status: "rolled_back",
      result: JSON.stringify({ message: "File written" }),
    });
    expect(rolled).toContain("### Action rolled back — Update .env queue config");
    expect(rolled).toContain("| Status | **Rolled back** |");
    expect(prettyJSON('{"a":1}')).toBe('{\n  "a": 1\n}');
    expect(prettyJSON("not-json\\nnext")).toBe("not-json\nnext");
  });
});

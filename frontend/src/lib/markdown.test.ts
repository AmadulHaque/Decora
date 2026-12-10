import { describe, expect, it } from "vitest";
import { renderMarkdown } from "./markdown";

describe("renderMarkdown", () => {
  it("escapes raw HTML", () => {
    const html = renderMarkdown('<script>alert("x")</script>');
    expect(html).not.toContain("<script>");
    expect(html).toContain("&lt;script&gt;");
  });

  it("renders headings, lists and inline formatting", () => {
    const html = renderMarkdown("# Title\n\n- one\n- **two**\n\nSome `code` and *italics*.");
    expect(html).toContain("<h1>Title</h1>");
    expect(html).toContain("<li>one</li>");
    expect(html).toContain("<strong>two</strong>");
    expect(html).toContain("<code>code</code>");
    expect(html).toContain("<em>italics</em>");
  });

  it("renders task list checkboxes", () => {
    const html = renderMarkdown("- [ ] todo\n- [x] done\n");
    expect(html).toContain('class="md-task"');
    expect(html).toContain("checked");
    expect(html).toContain("todo");
    expect(html).toContain("done");
  });

  it("renders blockquotes after HTML escaping", () => {
    const html = renderMarkdown("> Keep a backup.\n");
    expect(html).toContain("<blockquote>Keep a backup.</blockquote>");
    expect(html).not.toContain("&gt; Keep");
  });

  it("renders fenced code without interpreting markdown", () => {
    const html = renderMarkdown("```bash\n# not a heading\n```");
    expect(html).toContain('<pre><code class="language-bash"># not a heading</code></pre>');
    expect(html).not.toContain("<h1>");
  });

  it("only allows safe link schemes", () => {
    const safe = renderMarkdown("[site](https://example.com)");
    expect(safe).toContain('href="https://example.com"');
    const unsafe = renderMarkdown("[x](javascript:alert(1))");
    expect(unsafe).not.toContain("javascript:");
    expect(unsafe).toContain('href="#"');
  });
});

// A deliberately small, safe markdown renderer for note previews.
// Raw HTML is escaped before any formatting so user content can never inject
// markup or scripts.

function escapeHtml(input: string): string {
  return input
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

function inline(text: string): string {
  let out = text;
  out = out.replace(/`([^`]+)`/g, (_m, code) => `<code>${code}</code>`);
  out = out.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
  out = out.replace(/(^|[^*])\*([^*\n]+)\*/g, "$1<em>$2</em>");
  out = out.replace(/~~([^~]+)~~/g, "<del>$1</del>");
  out = out.replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (_m, label, href) => {
    const safe = /^(https?:|mailto:)/i.test(href) ? href : "#";
    return `<a href="${safe}" target="_blank" rel="noreferrer">${label}</a>`;
  });
  return out;
}

export function renderMarkdown(markdown: string): string {
  const lines = escapeHtml(markdown).replace(/\r\n?/g, "\n").split("\n");
  const html: string[] = [];
  let i = 0;

  const flushList = (tag: "ul" | "ol", items: string[]) => {
    if (!items.length) return;
    const rendered = items.map((item) => {
      if (tag === "ul") {
        const task = /^\[([ xX])\]\s+(.*)$/.exec(item);
        if (task) {
          const checked = task[1].toLowerCase() === "x";
          return `<li class="md-task"><input type="checkbox" disabled${
            checked ? " checked" : ""
          } /> <span>${inline(task[2])}</span></li>`;
        }
      }
      return `<li>${inline(item)}</li>`;
    });
    html.push(`<${tag}>${rendered.join("")}</${tag}>`);
  };

  while (i < lines.length) {
    const line = lines[i];

    if (line.startsWith("```")) {
      const lang = line.slice(3).trim();
      const code: string[] = [];
      i++;
      while (i < lines.length && !lines[i].startsWith("```")) {
        code.push(lines[i]);
        i++;
      }
      i++;
      html.push(
        `<pre><code${lang ? ` class="language-${lang}"` : ""}>${code.join("\n")}</code></pre>`,
      );
      continue;
    }

    const heading = /^(#{1,6})\s+(.*)$/.exec(line);
    if (heading) {
      const level = heading[1].length;
      html.push(`<h${level}>${inline(heading[2])}</h${level}>`);
      i++;
      continue;
    }

    if (/^\s*(---|\*\*\*|___)\s*$/.test(line)) {
      html.push("<hr />");
      i++;
      continue;
    }

    if (/^\s*(?:>|&gt;)\s?/.test(line)) {
      const quote: string[] = [];
      while (i < lines.length && /^\s*(?:>|&gt;)\s?/.test(lines[i])) {
        quote.push(lines[i].replace(/^\s*(?:>|&gt;)\s?/, ""));
        i++;
      }
      html.push(`<blockquote>${inline(quote.join(" "))}</blockquote>`);
      continue;
    }

    if (/^\s*[-*+]\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*[-*+]\s+/.test(lines[i])) {
        items.push(lines[i].replace(/^\s*[-*+]\s+/, ""));
        i++;
      }
      flushList("ul", items);
      continue;
    }

    if (/^\s*\d+\.\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*\d+\.\s+/.test(lines[i])) {
        items.push(lines[i].replace(/^\s*\d+\.\s+/, ""));
        i++;
      }
      flushList("ol", items);
      continue;
    }

    if (line.trim() === "") {
      i++;
      continue;
    }

    const paragraph: string[] = [line];
    i++;
    while (
      i < lines.length &&
      lines[i].trim() !== "" &&
      !/^(#{1,6})\s+/.test(lines[i]) &&
      !/^\s*([-*+]|\d+\.)\s+/.test(lines[i]) &&
      !lines[i].startsWith("```") &&
      !/^\s*(?:>|&gt;)\s?/.test(lines[i])
    ) {
      paragraph.push(lines[i]);
      i++;
    }
    html.push(`<p>${inline(paragraph.join(" "))}</p>`);
  }

  return html.join("\n");
}

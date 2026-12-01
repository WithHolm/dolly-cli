// A small markdown renderer for the documentation files. It makes HTML for {@html}, so it escapes every
// character of the text first: a file cannot add a tag. It knows what the files use:
// paragraphs, lists, tables, code blocks, headings from level 4, and in a line: `code`, **bold**, *italic*, and
// [links](https://…). A link must be http, https, an address in this page (#…), a page of the reference (/api/…),
// or a relative path to a file of the repository (it goes to GitHub).

const escapes: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };
const escape = (s: string) => s.replace(/[&<>"']/g, (c) => escapes[c]);

const safeLink = (url: string) => /^(https?:\/\/|#)/i.test(url);

// The files are in graph/docs of the repository. A link to another file of it goes to that file on GitHub, so it
// works in the portal and on the static reference. /api/... is a page of the reference.
const REPO = "https://github.com/WithHolm/dolly-cli/blob/main/";
const DOCS_DIR = ["graph", "docs"];

/**
 * fillDates puts a date in {future-date}: two days from now, to the hour. A date in a file would pass, and the example
 * would then fail (a subscription must end in the future), so the page makes it when it shows the text.
 */
export function fillDates(text: string, now = new Date()): string {
  if (!text.includes("{future-date}")) return text;
  const d = new Date(now.getTime() + 2 * 24 * 3600 * 1000);
  d.setUTCMinutes(0, 0, 0);
  return text.replaceAll("{future-date}", d.toISOString().replace(".000Z", "Z"));
}

/** resolve gives the address of a link of a documentation file: as it is, a page of the reference, or a file on GitHub. */
export function resolveLink(url: string): string {
  if (/^(https?:\/\/|#)/i.test(url)) return url;
  if (url.startsWith("/api/")) return "#" + url;
  if (/^[a-z][a-z0-9+.-]*:/i.test(url) || url.startsWith("/")) return url; // another scheme or an absolute path: refused below
  const path = [...DOCS_DIR];
  for (const p of url.split("/")) {
    if (p === "..") path.pop();
    else if (p !== "." && p !== "") path.push(p);
  }
  return REPO + path.join("/");
}

/** inline renders the parts of one line of text. */
function inline(text: string): string {
  const code: string[] = [];
  // code first: nothing inside `…` is changed, and its text must not meet the rules below
  let s = escape(text).replace(/`([^`]+)`/g, (_, c: string) => `\u0000${code.push(c) - 1}\u0000`);
  s = s
    .replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (m, label: string, url: string) => {
      const href = resolveLink(url.replace(/&amp;/g, "&"));
      if (!safeLink(href)) return m;
      const external = /^https?:/i.test(href);
      return `<a href="${escape(href)}"${external ? ' target="_blank" rel="noopener noreferrer"' : ""}>${label}</a>`;
    })
    .replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>")
    .replace(/(^|[^*\w])\*([^*\s][^*]*)\*(?![*\w])/g, "$1<em>$2</em>");
  return s.replace(/\u0000(\d+)\u0000/g, (_, i: string) => `<code>${code[Number(i)]}</code>`);
}

/** cells splits a row of a table. A | in `code` or after a backslash is text. */
function cells(row: string): string[] {
  const out: string[] = [];
  let cur = "";
  let inCode = false;
  for (let i = 0; i < row.length; i++) {
    const c = row[i];
    if (c === "\\" && row[i + 1] === "|") {
      cur += "|";
      i++;
    } else if (c === "`") {
      inCode = !inCode;
      cur += c;
    } else if (c === "|" && !inCode) {
      out.push(cur.trim());
      cur = "";
    } else cur += c;
  }
  out.push(cur.trim());
  // the | at the start and at the end of a row make an empty part: not a cell
  if (row.trim().startsWith("|")) out.shift();
  if (row.trim().endsWith("|") && !row.trim().endsWith("\\|")) out.pop();
  return out;
}

const isDashes = (line: string | undefined) => !!line && /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/.test(line) && line.includes("|");

/** render turns markdown into HTML. */
export function render(md: string): string {
  const lines = md.replace(/\r\n/g, "\n").split("\n");
  const out: string[] = [];
  let para: string[] = [];
  let list: { tag: "ul" | "ol"; items: string[] } | null = null;

  const endPara = () => {
    if (para.length) out.push(`<p>${inline(para.join(" "))}</p>`);
    para = [];
  };
  const endList = () => {
    if (list) out.push(`<${list.tag}>${list.items.map((i) => `<li>${inline(i)}</li>`).join("")}</${list.tag}>`);
    list = null;
  };

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    if (line.trim().startsWith("```")) {
      endPara();
      endList();
      const body: string[] = [];
      for (i++; i < lines.length && !lines[i].trim().startsWith("```"); i++) body.push(lines[i]);
      out.push(`<pre><code>${escape(body.join("\n"))}</code></pre>`);
      continue;
    }
    // a table: a row with a |, and under it a line of dashes
    if (line.includes("|") && isDashes(lines[i + 1])) {
      endPara();
      endList();
      const row = (tag: "th" | "td", cs: string[]) => `<tr>${cs.map((c) => `<${tag}>${inline(c)}</${tag}>`).join("")}</tr>`;
      const head = cells(line);
      const body: string[] = [];
      for (i += 2; i < lines.length && lines[i].trim() && lines[i].includes("|"); i++) body.push(row("td", cells(lines[i])));
      i--; // the line after the table is read by the loop
      out.push(`<table><thead>${row("th", head)}</thead><tbody>${body.join("")}</tbody></table>`);
      continue;
    }
    const item = /^\s*(?:([-*])|(\d+)\.)\s+(.*)$/.exec(line);
    if (item) {
      endPara();
      const tag = item[1] ? "ul" : "ol";
      if (list && list.tag !== tag) endList();
      (list ??= { tag, items: [] }).items.push(item[3]);
      continue;
    }
    // a line that goes on after an item, with an indent, belongs to the item
    if (list && /^\s+\S/.test(line)) {
      list.items[list.items.length - 1] += " " + line.trim();
      continue;
    }
    const heading = /^(#{4,6})\s+(.*)$/.exec(line);
    if (heading) {
      endPara();
      endList();
      out.push(`<h${heading[1].length}>${inline(heading[2])}</h${heading[1].length}>`);
      continue;
    }
    if (!line.trim()) {
      endPara();
      endList();
      continue;
    }
    endList();
    para.push(line.trim());
  }
  endPara();
  endList();
  return out.join("\n");
}

function escapeHtml(value: string) {
  return value.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/\"/g, "&quot;").replace(/'/g, "&#39;");
}

function safeUrl(url: string) {
  try {
    const u = new URL(url, "https://pbl.npanhbao.dev");
    if (u.protocol === "http:" || u.protocol === "https:") return u.href;
  } catch { /* ignore */ }
  return "";
}

export function renderMarkdownSafe(markdown: string): string {
  const escaped = escapeHtml(markdown ?? "");
  const withImages = escaped.replace(/!\[([^\]]*)\]\(([^)]+)\)/g, (_m, alt, src) => {
    const url = safeUrl(src.trim());
    if (!url) return alt;
    return `<img src="${escapeHtml(url)}" alt="${alt}" style="max-width:100%;height:auto;border-radius:6px;margin:16px 0;display:block" loading="lazy" />`;
  });
  const withLinks = withImages.replace(/\[([^\]]+)\]\(([^)]+)\)/g, (_m, label, href) => {
    const url = safeUrl(href.trim());
    if (!url) return label;
    return `<a href="${escapeHtml(url)}" target="_blank" rel="noopener noreferrer" style="color:#8a5a3a">${label}</a>`;
  });
  return withLinks
    .replace(/^### (.+)$/gm, "<h3>$1</h3>")
    .replace(/^## (.+)$/gm, "<h2>$1</h2>")
    .replace(/^# (.+)$/gm, "<h1>$1</h1>")
    .replace(/\*\*(.+?)\*\*/g, "<strong>$1</strong>")
    .replace(/\*(.+?)\*/g, "<em>$1</em>")
    .replace(/`(.+?)`/g, "<code>$1</code>")
    .replace(/\n\n+/g, "</p><p>")
    .replace(/\n/g, "<br/>");
}

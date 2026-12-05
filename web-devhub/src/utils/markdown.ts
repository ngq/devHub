import MarkdownIt from 'markdown-it';
import hljs from 'highlight.js/lib/core';
import go from 'highlight.js/lib/languages/go';
import typescript from 'highlight.js/lib/languages/typescript';
import javascript from 'highlight.js/lib/languages/javascript';
import json from 'highlight.js/lib/languages/json';
import sql from 'highlight.js/lib/languages/sql';
import bash from 'highlight.js/lib/languages/bash';
import yaml from 'highlight.js/lib/languages/yaml';
import xml from 'highlight.js/lib/languages/xml';

hljs.registerLanguage('go', go);
hljs.registerLanguage('ts', typescript);
hljs.registerLanguage('typescript', typescript);
hljs.registerLanguage('js', javascript);
hljs.registerLanguage('javascript', javascript);
hljs.registerLanguage('json', json);
hljs.registerLanguage('sql', sql);
hljs.registerLanguage('bash', bash);
hljs.registerLanguage('sh', bash);
hljs.registerLanguage('yaml', yaml);
hljs.registerLanguage('yml', yaml);
hljs.registerLanguage('html', xml);
hljs.registerLanguage('vue', xml);

const md = new MarkdownIt({
  html: false,
  linkify: true,
  breaks: true,
  highlight(str: string, lang: string): string {
    if (lang && hljs.getLanguage(lang)) {
      try {
        return `<pre class="hljs"><code>${hljs.highlight(str, { language: lang, ignoreIllegals: true }).value}</code></pre>`;
      } catch {
        // fallback
      }
    }
    return `<pre class="hljs"><code>${md.utils.escapeHtml(str)}</code></pre>`;
  },
});

export function renderMarkdown(source?: string): string {
  if (!source) return '';
  return md.render(source);
}

/**
 * 从澄清条目的 body_md 中解析候选方案（如 "方案 A：..." / "A. ..." / "- 选项1：..."），
 * 方便用户在澄清工作台一键点击采纳，无需手敲大段文字。
 */
export function extractCandidateOptions(body?: string): Array<{ label: string; text: string }> {
  if (!body) return [];
  const results: Array<{ label: string; text: string }> = [];
  const lines = body.split('\n');
  for (const raw of lines) {
    const line = raw.trim();
    const m = line.match(/^(?:[-*]\s*)?(?:\*\*)?(方案\s*[A-Z0-9一二三四]|选项\s*[A-Z0-9一二三四]|[A-D][.、:])(?:\*\*)?\s*[:：]?\s*(.+)$/);
    if (m && m[2]) {
      const cleanText = m[2].replace(/\*\*/g, '').trim();
      if (cleanText.length >= 2) {
        results.push({ label: m[1].replace(/[.、:]$/, '').trim(), text: cleanText });
      }
    }
  }
  return results.slice(0, 6);
}

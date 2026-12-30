import MarkdownIt from 'markdown-it';
import { enableLineBreaks } from './markdownBreaks';
import { documentFile } from '@/components/docs/documentAssets';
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

enableLineBreaks(md);

// Authenticated document URLs are not public requirement assets. Keep the
// stable path as data until the viewer resolves it with a bearer token.
const renderImage = md.renderer.rules.image!;
md.renderer.rules.image = (tokens, idx, options, env, renderer) => {
  const token = tokens[idx];
  const src = token.attrGet('src') || '';
  if (documentFile(src)) token.attrs![token.attrIndex('src')][0] = 'data-document-src';
  return renderImage(tokens, idx, options, env, renderer);
};

export function resolveReqAssetUrl(rawSrc: string, reqId?: string): string {
  const src = (rawSrc || '').trim().replace(/^<|>$/g, '');
  if (!src) return '';
  if (documentFile(src) || /^(?:https?:|data:|blob:|\/api\/)/i.test(src)) return src;
  if (!reqId) return src;
  const cleaned = src.replace(/\\/g, '/').replace(/^\.\//, '').replace(/^\/+/, '');
  const encoded = cleaned
    .split('/')
    .map((seg) => {
      try {
        return encodeURIComponent(decodeURIComponent(seg));
      } catch {
        return encodeURIComponent(seg);
      }
    })
    .join('/');
  return `/api/v1/devhub/reqs/${encodeURIComponent(reqId)}/assets/${encoded}`;
}

export function rewriteMarkdownAssetUrls(source: string, reqId?: string): string {
  if (!source || !reqId) return source || '';
  return source.replace(/!\[([^\]]*)\]\(([^)\n]+)\)/g, (_all, alt: string, rawTarget: string) => {
    const trimmed = rawTarget.trim();
    // 支持可选 title 如 `path "title"`
    const parts = trimmed.match(/^([^\s"]+)(?:\s+(".*"))?$/);
    const urlPart = parts ? parts[1] : trimmed;
    const titlePart = parts?.[2] ? ` ${parts[2]}` : '';
    const resolved = resolveReqAssetUrl(urlPart, reqId);
    return `![${alt}](${resolved}${titlePart})`;
  });
}

export function extractLineImages(
  lineText: string,
  reqId?: string,
): Array<{ alt: string; url: string; rawPath: string }> {
  if (!lineText) return [];
  const out: Array<{ alt: string; url: string; rawPath: string }> = [];
  const re = /!\[([^\]]*)\]\(([^)\n]+)\)/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(lineText)) !== null) {
    const alt = (m[1] || '').replace(/\\([._-])/g, '$1').trim() || '图片';
    const rawTarget = (m[2] || '').trim().split(/\s+"/)[0];
    const url = resolveReqAssetUrl(rawTarget, reqId);
    if (url) out.push({ alt, url, rawPath: rawTarget });
  }
  return out;
}

export function renderMarkdown(source?: string, reqId?: string): string {
  if (!source) return '';
  return md.render(rewriteMarkdownAssetUrls(source, reqId));
}

export interface CandidateOption {
  label: string;
  text: string;
  recommended?: boolean;
}

export interface ParsedEntrySuggestions {
  options: CandidateOption[];
  bodyWithoutSuggestions: string;
}

function splitInlineNumberedOptions(raw: string): CandidateOption[] {
  const text = raw.trim();
  if (!text) return [];
  // 匹配 "1) ...；2) ..." / "1）...；2）..." / "(1) ... (2) ..." / "① ... ② ..."
  const markerRe = /(?:^|[\s；;])((?:\d+[)）]|\(\d+\)|[①②③④⑤⑥]))\s*/g;
  const hits: Array<{ label: string; start: number; contentStart: number }> = [];
  let m: RegExpExecArray | null;
  while ((m = markerRe.exec(text)) !== null) {
    hits.push({
      label: m[1].trim(),
      start: m.index,
      contentStart: m.index + m[0].length,
    });
  }
  if (hits.length < 2) return [];
  const out: CandidateOption[] = [];
  for (let i = 0; i < hits.length; i++) {
    const end = i + 1 < hits.length ? hits[i + 1].start : text.length;
    const body = text
      .slice(hits[i].contentStart, end)
      .replace(/[；;。\s]+$/, '')
      .replace(/\*\*/g, '')
      .trim();
    if (body.length >= 2) {
      out.push({
        label: hits[i].label,
        text: body,
        recommended: /推荐|建议采用/.test(body),
      });
    }
  }
  return out;
}

/**
 * 解析澄清条目正文中的「建议」区块与候选方案：
 * 1) 支持 spec-clarify 风格的 `**建议**：1) ...（推荐）；2) ...`（单行或多行列表）
 * 2) 兼容 `方案 A：...` / `选项 1：...` / `A. ...` 写法
 * 若识别出独立的「建议」行/区块，会同时返回去除该区块后的正文，避免页面重复展示。
 */
export function parseEntrySuggestions(body?: string): ParsedEntrySuggestions {
  if (!body) return { options: [], bodyWithoutSuggestions: '' };

  const lines = body.split('\n');
  const results: CandidateOption[] = [];
  const consumedLineIdx = new Set<number>();

  // 1. 优先识别显式的「建议」行或区块（如 `**建议**：1) ...；2) ...` 或 `- 建议：...`）
  for (let i = 0; i < lines.length; i++) {
    const trimmed = lines[i].trim();
    const sugMatch = trimmed.match(/^(?:[-*]\s*)?(?:\*\*)?建议(?:\*\*)?\s*[:：]\s*(.*)$/);
    if (!sugMatch) continue;

    const inlinePart = (sugMatch[1] || '').trim();
    const inlineOpts = splitInlineNumberedOptions(inlinePart);
    if (inlineOpts.length >= 2) {
      results.push(...inlineOpts);
      consumedLineIdx.add(i);
      break;
    }

    // 多行列表形式：`**建议**：\n1. ...\n2. ...` 或 `- 方案 A：...`
    const blockOpts: CandidateOption[] = [];
    const blockIdx = [i];
    let j = i + 1;
    while (j < lines.length) {
      const nextLine = lines[j].trim();
      if (nextLine === '') {
        if (blockOpts.length > 0) break;
        blockIdx.push(j);
        j++;
        continue;
      }
      const lm = nextLine.match(
        /^(?:[-*]\s*)?(?:\*\*)?(\d+[.)）、]|方案\s*[A-Z0-9一二三四]|选项\s*[A-Z0-9一二三四]|[A-D][.、:])(?:\*\*)?\s*[:：]?\s*(.+)$/,
      );
      if (!lm) break;
      const clean = lm[2].replace(/\*\*/g, '').replace(/[；;]+$/, '').trim();
      if (clean.length >= 2) {
        blockOpts.push({
          label: lm[1].replace(/[.:：、]$/, '').trim(),
          text: clean,
          recommended: /推荐|建议采用/.test(clean),
        });
        blockIdx.push(j);
      }
      j++;
    }
    if (blockOpts.length >= 1) {
      results.push(...blockOpts);
      blockIdx.forEach((idx) => consumedLineIdx.add(idx));
      break;
    }
  }

  // 2. 兜底扫描正文中的 `方案 A：...` / `选项 1：...` / `A. ...`
  if (results.length === 0) {
    for (const raw of lines) {
      const line = raw.trim();
      const m = line.match(
        /^(?:[-*]\s*)?(?:\*\*)?(方案\s*[A-Z0-9一二三四]|选项\s*[A-Z0-9一二三四]|[A-D][.、:])(?:\*\*)?\s*[:：]?\s*(.+)$/,
      );
      if (m && m[2]) {
        const cleanText = m[2].replace(/\*\*/g, '').trim();
        if (cleanText.length >= 2) {
          results.push({
            label: m[1].replace(/[.、:]$/, '').trim(),
            text: cleanText,
            recommended: /推荐|建议采用/.test(cleanText),
          });
        }
      }
    }
  }

  const bodyWithoutSuggestions =
    consumedLineIdx.size > 0
      ? lines
          .filter((_, idx) => !consumedLineIdx.has(idx))
          .join('\n')
          .replace(/^\n+/, '')
      : body;

  return {
    options: results.slice(0, 6),
    bodyWithoutSuggestions,
  };
}

/**
 * 从澄清条目的 body_md 中解析候选方案（兼容旧调用）。
 */
export function extractCandidateOptions(body?: string): CandidateOption[] {
  return parseEntrySuggestions(body).options;
}

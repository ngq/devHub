export interface PrdExcerptLine {
  num: number;
  text: string;
  highlighted: boolean;
}

export interface PrdExcerptHunk {
  kind: 'hunk';
  id: string;
  startLine: number;
  endLine: number;
  lines: PrdExcerptLine[];
}

export interface PrdExcerptGap {
  kind: 'gap';
  id: string;
  from: number;
  to: number;
  count: number;
}

export type PrdExcerptItem = PrdExcerptHunk | PrdExcerptGap;

export interface PrdExcerptResult {
  totalLines: number;
  hitLines: number[];
  matchedBy: 'line' | 'section' | 'search' | 'none';
  items: PrdExcerptItem[];
}

/**
 * 清除正文里的代码片段与末尾代码参考括注，防止源码行号（如 `src/a.ts:220`）被误认为 PRD 原文行号。
 */
function stripCodeReferences(raw: string): string {
  return raw
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/[（(]\s*(?:参考代码|源码|代码|source)[^）)]*[）)]/gi, ' ')
    .replace(/`[^`]*`/g, ' ');
}

/**
 * 从澄清条目正文中提取引用的 PRD 物理行号（如 :76、:113、:12-20、:12、15、20–22、第76行、L76）
 * 以及章节编号线索（如 §三.2、§八、第 8 节、4.4.1）。
 */
export function extractPrdReferences(bodyMd?: string, sourceRef?: string): {
  lines: number[];
  sections: string[];
} {
  const cleaned = stripCodeReferences(bodyMd || '');
  const lineSet = new Set<number>();

  const addRange = (start: number, end?: number) => {
    if (!Number.isFinite(start) || start <= 0) return;
    const s = Math.floor(start);
    const e = end && Number.isFinite(end) && end >= s ? Math.min(Math.floor(end), s + 30) : s;
    for (let n = s; n <= e; n++) lineSet.add(n);
  };

  // 1. 匹配 spec-clarify 风格行号引用：`:76` / `:12-20` / `:12–20` / `:12、15、20-22` / `prd.md:76`
  // 注意排除时间格式如 `23:55`、`2:11`（前面不能是数字）以及 URL
  const colonRe = /(?:^|[^\dA-Za-z_/@.-]|\.md):(\d+(?:[-–]\d+)?(?:、\d+(?:[-–]\d+)?)*)/g;
  let m: RegExpExecArray | null;
  while ((m = colonRe.exec(cleaned)) !== null) {
    const parts = m[1].split('、');
    for (const part of parts) {
      const rm = part.match(/^(\d+)(?:[-–](\d+))?$/);
      if (rm) addRange(Number(rm[1]), rm[2] ? Number(rm[2]) : undefined);
    }
  }

  // 2. 匹配中文“第 76 行” / “第76-80行” / `L76`
  const zhLineRe = /第\s*(\d+)(?:\s*[-–~至]\s*(\d+))?\s*行/g;
  while ((m = zhLineRe.exec(cleaned)) !== null) {
    addRange(Number(m[1]), m[2] ? Number(m[2]) : undefined);
  }

  // 3. 若 source_ref 指向 .md 文件带行号（如 `prd.md:76-80`），也纳入
  if (sourceRef && /\.md[:#]L?\d+/i.test(sourceRef)) {
    const sm = sourceRef.match(/[:#]L?(\d+)(?:[-–]L?(\d+))?/i);
    if (sm) addRange(Number(sm[1]), sm[2] ? Number(sm[2]) : undefined);
  }

  // 4. 提取章节编号线索（如 `§三.2`、`§八`、`§四.4.1`、`第 8 节`、`第3章`）供无行号条目回退定位
  const sectionSet = new Set<string>();
  const secRe = /(?:§\s*([一二三四五六七八九十\d]+(?:\.\d+)*)|第\s*([一二三四五六七八九十\d]+)\s*[章节])/g;
  while ((m = secRe.exec(cleaned)) !== null) {
    const token = (m[1] || m[2] || '').trim();
    if (token) sectionSet.add(token);
  }

  return {
    lines: Array.from(lineSet).sort((a, b) => a - b),
    sections: Array.from(sectionSet),
  };
}

const ZH_NUM_TO_ARABIC: Record<string, string> = {
  一: '1',
  二: '2',
  三: '3',
  四: '4',
  五: '5',
  六: '6',
  七: '7',
  八: '8',
  九: '9',
  十: '10',
};

function matchSectionLines(allLines: string[], sections: string[]): number[] {
  if (!sections.length) return [];
  const hits = new Set<number>();
  for (const sec of sections) {
    const arabic = sec.replace(/[一二三四五六七八九十]/g, (c) => ZH_NUM_TO_ARABIC[c] || c);
    const patterns = new Set<string>([sec, arabic]);
    for (let i = 0; i < allLines.length; i++) {
      const line = allLines[i].trim();
      if (!line) continue;
      const isHeadingLike = /^#{1,6}\s+/.test(line) || /^(?:第[一二三四五六七八九十\d]+[章节]|[一二三四五六七八九十]+[、.]|\d+(?:\.\d+)*[、.\s])/.test(line);
      if (!isHeadingLike) continue;
      for (const pat of patterns) {
        const escaped = pat.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
        const re = new RegExp(`(?:^|[\\s#第])${escaped}(?:[\\s、.．章节:：]|$)`);
        if (re.test(line)) {
          hits.add(i + 1);
          break;
        }
      }
    }
  }
  return Array.from(hits).sort((a, b) => a - b).slice(0, 6);
}

/**
 * 基于 PRD 全文与条目引用构造「原文对照」上下文窗口（默认命中行上下各 3 行，支持展开中间省略段）。
 */
export function buildPrdExcerptBlocks(
  prdText: string,
  bodyMd?: string,
  sourceRef?: string,
  opts?: {
    expandedGaps?: Set<string>;
    manualQuery?: string;
    contextLines?: number;
  },
): PrdExcerptResult {
  const allLines = prdText ? prdText.replace(/\r\n/g, '\n').split('\n') : [];
  const totalLines = allLines.length;
  if (!totalLines) {
    return { totalLines: 0, hitLines: [], matchedBy: 'none', items: [] };
  }

  const ctx = opts?.contextLines ?? 3;
  const expandedGaps = opts?.expandedGaps ?? new Set<string>();
  const manual = (opts?.manualQuery || '').trim();

  let hitLines: number[] = [];
  let matchedBy: PrdExcerptResult['matchedBy'] = 'none';

  if (manual) {
    const numMatch = manual.match(/^:?L?(\d+)(?:[-–]L?(\d+))?$/i);
    if (numMatch) {
      const s = Math.max(1, Math.min(totalLines, Number(numMatch[1])));
      const e = numMatch[2] ? Math.max(s, Math.min(totalLines, Number(numMatch[2]))) : s;
      for (let n = s; n <= Math.min(e, s + 30); n++) hitLines.push(n);
      matchedBy = 'search';
    } else {
      const q = manual.toLowerCase();
      for (let i = 0; i < allLines.length; i++) {
        if (allLines[i].toLowerCase().includes(q)) {
          hitLines.push(i + 1);
          if (hitLines.length >= 6) break;
        }
      }
      if (hitLines.length) matchedBy = 'search';
    }
  } else {
    const refs = extractPrdReferences(bodyMd, sourceRef);
    const validLines = refs.lines.filter((n) => n >= 1 && n <= totalLines);
    if (validLines.length) {
      hitLines = validLines;
      matchedBy = 'line';
    } else if (refs.sections.length) {
      const secHits = matchSectionLines(allLines, refs.sections);
      if (secHits.length) {
        hitLines = secHits;
        matchedBy = 'section';
      }
    }
  }

  if (!hitLines.length) {
    return { totalLines, hitLines: [], matchedBy: 'none', items: [] };
  }

  const hitSet = new Set(hitLines);
  // 构建合并后的窗口区间
  const windows: Array<{ start: number; end: number }> = [];
  for (const line of hitLines) {
    const start = Math.max(1, line - ctx);
    const end = Math.min(totalLines, line + ctx);
    const prev = windows[windows.length - 1];
    if (prev && start <= prev.end + 1) {
      prev.end = Math.max(prev.end, end);
    } else {
      windows.push({ start, end });
    }
  }

  const makeHunk = (start: number, end: number): PrdExcerptHunk => {
    const lines: PrdExcerptLine[] = [];
    for (let n = start; n <= end; n++) {
      lines.push({
        num: n,
        text: allLines[n - 1] ?? '',
        highlighted: hitSet.has(n),
      });
    }
    return { kind: 'hunk', id: `h-${start}-${end}`, startLine: start, endLine: end, lines };
  };

  const items: PrdExcerptItem[] = [];
  for (let i = 0; i < windows.length; i++) {
    const cur = windows[i];
    if (i > 0) {
      const prev = windows[i - 1];
      const gapFrom = prev.end + 1;
      const gapTo = cur.start - 1;
      if (gapFrom <= gapTo) {
        const gapId = `${gapFrom}-${gapTo}`;
        if (expandedGaps.has(gapId)) {
          items.push(makeHunk(gapFrom, gapTo));
        } else {
          items.push({
            kind: 'gap',
            id: gapId,
            from: gapFrom,
            to: gapTo,
            count: gapTo - gapFrom + 1,
          });
        }
      }
    }
    items.push(makeHunk(cur.start, cur.end));
  }

  return { totalLines, hitLines, matchedBy, items };
}

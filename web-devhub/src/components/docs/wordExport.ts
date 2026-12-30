import {
  Document,
  ExternalHyperlink,
  HeadingLevel,
  ImageRun,
  Packer,
  Paragraph,
  Table,
  TableCell,
  TableRow,
  TextRun,
  WidthType,
  type ParagraphChild,
} from 'docx';
import { inlinePicture } from './documentAssets';

const headings = [
  HeadingLevel.HEADING_1,
  HeadingLevel.HEADING_2,
  HeadingLevel.HEADING_3,
  HeadingLevel.HEADING_4,
  HeadingLevel.HEADING_5,
  HeadingLevel.HEADING_6,
];

async function inline(node: Node): Promise<ParagraphChild[]> {
  const el = node.parentElement;
  if (node.nodeType === Node.TEXT_NODE) {
    return (node.textContent || '').split('\n').map(
      (text, i) =>
        new TextRun({
          text,
          break: i ? 1 : 0,
          bold: !!el?.closest('b,strong,th'),
          italics: !!el?.closest('i,em'),
          strike: !!el?.closest('s,del'),
          underline: el?.closest('u') ? {} : undefined,
        }),
    );
  }
  if (!(node instanceof HTMLElement) || node.hidden) return [];
  if (node instanceof HTMLBRElement) return [new TextRun({ break: 1 })];
  if (node instanceof HTMLImageElement) {
    const url = new URL(node.src, location.origin);
    if (
      inlinePicture.test(node.src) ||
      (url.origin === location.origin && url.pathname.startsWith('/api/v1/devhub/reqs/'))
    ) {
      const native = /^data:image\/(jpeg|png|gif);base64,/i.exec(node.src);
      if (native) {
        // Keep the uploaded bytes (including GIF animation); only decode when
        // the editor did not already provide the displayed dimensions.
        if (!node.width || !node.height) await node.decode();
        const width = node.width || node.naturalWidth, height = node.height || node.naturalHeight;
        const ratio = Math.min(1, 580 / Math.max(width, height));
        const format = native[1].toLowerCase();
        return [new ImageRun({
          type: format === 'jpeg' ? 'jpg' : format === 'gif' ? 'gif' : 'png',
          data: node.src,
          transformation: { width: width * ratio, height: height * ratio },
        })];
      }
      await node.decode();
      const canvas = document.createElement('canvas');
      const scale = Math.min(1, 1200 / Math.max(node.naturalWidth, node.naturalHeight));
      canvas.width = Math.max(1, node.naturalWidth * scale);
      canvas.height = Math.max(1, node.naturalHeight * scale);
      canvas.getContext('2d')!.drawImage(node, 0, 0, canvas.width, canvas.height);
      const ratio = Math.min(1, 580 / Math.max(canvas.width, canvas.height));
      return [
        new ImageRun({
          type: 'png',
          data: canvas.toDataURL(),
          transformation: { width: canvas.width * ratio, height: canvas.height * ratio },
        }),
      ];
    }
    return [new TextRun({ text: `${node.alt} ${node.src}` })];
  }
  const children: ParagraphChild[] = [];
  for (const child of node.childNodes) children.push(...(await inline(child)));
  if (node instanceof HTMLAnchorElement && /^(https?:|mailto:)/.test(node.protocol))
    return [new ExternalHyperlink({ link: node.href, children })];
  if (node instanceof HTMLInputElement && node.type === 'checkbox')
    return [new TextRun(node.checked ? '[x] ' : '[ ] ')];
  return children;
}

async function blocks(root: Element): Promise<(Paragraph | Table)[]> {
  const out: (Paragraph | Table)[] = [];
  for (const el of root.children) {
    if (el.hasAttribute('hidden')) continue;
    if (el instanceof HTMLTableElement) {
      const rows: TableRow[] = [];
      for (const row of el.rows) {
        const cells: TableCell[] = [];
        for (const cell of row.cells) {
          const children = await blocks(cell);
          cells.push(
            new TableCell({
              children: children.length ? children : [new Paragraph({ children: await inline(cell) })],
              columnSpan: cell.colSpan,
              rowSpan: cell.rowSpan,
            }),
          );
        }
        rows.push(new TableRow({ children: cells }));
      }
      out.push(new Table({ rows, width: { type: WidthType.PERCENTAGE, size: 100 } }));
    } else if (['SECTION', 'DIV', 'BLOCKQUOTE', 'UL', 'OL'].includes(el.tagName)) out.push(...(await blocks(el)));
    else {
      const level = /^H[1-6]$/.test(el.tagName) ? headings[Number(el.tagName[1]) - 1] : undefined;
      out.push(
        new Paragraph({
          heading: level,
          children: await inline(el),
          bullet: el.tagName === 'LI' ? { level: 0 } : undefined,
        }),
      );
    }
  }
  return out;
}

export async function makeWord(root: Element) {
  return Packer.toBlob(new Document({ sections: [{ children: await blocks(root) }] }));
}

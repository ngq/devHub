import DOMPurify from 'dompurify';
import MarkdownIt from 'markdown-it';
import mammoth from 'mammoth';
import { unzipSync, strFromU8 } from 'fflate';
import { makeWord } from './wordExport';
import { docsApi, type DocBridge } from '@/api/documents';
import { documentFile, documentFileUrl, embeddedFile, inlinePicture, pictureSource, rasterType } from './documentAssets';

const maxBytes = 8 * 1024 * 1024;
const markdown = new MarkdownIt({ html: false });

// Treat the imported document as inert markup, never as serialized editor
// nodes. Resolve embedded bytes before handing anything to ProseMirror.
async function cleanImport(value: string, docId: string, archive?: { files: Record<string, Uint8Array>; root: URL }) {
  const root = DOMPurify.sanitize(value, {
    RETURN_DOM: true,
    USE_PROFILES: { html: true },
    FORBID_TAGS: ['style', 'form', 'video', 'audio', 'source'],
    ALLOW_DATA_ATTR: false,
    FORBID_ATTR: ['style', 'srcset', 'id', 'name'],
  });
  if (!root) throw new Error('无法解析文档内容');
  const uploaded = new Map<string, string>();
  for (const image of root.querySelectorAll('img')) {
    const src = image.getAttribute('src')?.trim() || '';
    if (!src || /^blob:/i.test(src)) throw new Error('图片没有可导入的地址，请上传原图');
    if (documentFile(src) || /^(?:https?:|\/\/|\/api\/)/i.test(src)) continue;
    let path = src;
    if (archive && !/^data:/i.test(src)) {
      const url = new URL(src, archive.root);
      if (url.origin !== archive.root.origin) throw new Error('不支持的压缩包图片地址');
      path = decodeURIComponent(url.pathname.slice(1));
    }
    let saved = uploaded.get(path);
    if (!saved) {
      let file: File;
      if (/^data:/i.test(src)) file = embeddedFile(src);
      else if (archive) {
        const bytes = archive.files[path];
        if (!bytes || !/\.(gif|png|jpe?g|webp)$/i.test(path)) throw new Error(`压缩包缺少可用图片：${path}`);
        const type = path.split('.').pop()!.toLowerCase().replace('jpg', 'jpeg');
        file = new File([bytes as Uint8Array<ArrayBuffer>], path.split('/').pop()!, { type: `image/${type}` });
      } else continue;
      saved = (await docsApi.upload(docId, file)).url;
      uploaded.set(path, saved);
    }
    image.setAttribute('src', saved);
  }
  return root.innerHTML;
}

async function unpack(file: File, docId: string): Promise<{ html: string }> {
  const word = /\.docx$/i.test(file.name);
  const compressed = new Uint8Array(await file.arrayBuffer());
  let total = 0, count = 0;
  const files = unzipSync(compressed, {
    filter: (f) => {
      total += f.originalSize;
      if (total > 40 * 1024 * 1024 || ++count > 1000) throw new Error('压缩包解压后限 40 MiB、1000 个文件');
      return !word && /\.(md|markdown|gif|png|jpe?g|webp)$/i.test(f.name);
    },
  });
  if (word) {
    const result = await mammoth.convertToHtml({ arrayBuffer: compressed.buffer }, {
      externalFileAccess: false,
      convertImage: mammoth.images.imgElement(async (image) => {
        const type = image.contentType.toLowerCase().replace('image/jpg', 'image/jpeg');
        if (!rasterType.test(type)) throw new Error('Word 插图仅支持 PNG、JPG、WebP 或 GIF');
        const imageFile = new File([await image.readAsArrayBuffer()], `image.${type.slice(6)}`, { type });
        return { src: (await docsApi.upload(docId, imageFile)).url };
      }),
    });
    // Mammoth converts image callback failures into messages. Do not silently
    // insert a partially converted document if the upload failed.
    const failure = result.messages.find((m) => m.type === 'error');
    if (failure) throw new Error(failure.message || 'Word 图片导入失败');
    return { html: await cleanImport(result.value, docId) };
  }
  const main = Object.keys(files)
    .filter((n) => /\.m(?:d|arkdown)$/i.test(n))
    .sort((a, b) => files[b].length - files[a].length)[0];
  if (!main) throw new Error('ZIP 中未找到 Markdown 文件');
  const root = new URL(main.split('/').map(encodeURIComponent).join('/'), 'https://archive.invalid/');
  // Some exporters omit angle brackets around paths containing spaces.
  const text = strFromU8(files[main]).replace(/(!\[[^\]\n]*\]\()([^<>"\n)]+\s[^<>"\n)]+)\)/g,
    (_, start, target) => `${start}<${target.trim()}>)`);
  return { html: await cleanImport(markdown.render(text), docId, { files, root }) };
}

export async function importDoc(file: File, bridge: Pick<DocBridge, 'markdown' | 'insertHTML' | 'insertMarkdown'>, docId: string) {
  if (file.size > maxBytes) throw new Error('导入文件限 8 MiB');
  let data: { markdown?: string; html?: string };
  if (/\.(zip|docx)$/i.test(file.name)) data = await unpack(file, docId);
  else if (/\.html?$/i.test(file.name)) data = { html: await cleanImport(await file.text(), docId) };
  else if (/\.(md|markdown|txt)$/i.test(file.name)) {
    const text = await file.text();
    data = /(?:data:image\/|blob:)/i.test(text)
      ? { html: await cleanImport(markdown.render(text), docId) }
      : { markdown: text };
  } else throw new Error('请选择 Markdown、TXT、HTML、Word (.docx) 或 ZIP');
  const value = data.html || data.markdown;
  if (!value?.trim()) throw new Error('没有可导入的正文');
  if (new Blob([bridge.markdown(), value]).size > maxBytes) throw new Error('添加后正文过长，请拆分文档');
  if (data.html) bridge.insertHTML(value);
  else bridge.insertMarkdown(value);
}

function save(name: string, file: Blob) {
  const link = document.createElement('a');
  link.download = name;
  link.href = URL.createObjectURL(file);
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 60000);
}

function absoluteLink(href: string) {
  return new URL(href, location.origin).href;
}

// Resolve each image at most once per export. No user-specific bytes are
// cached across documents, accounts or permission changes.
export async function exportContent(bridge: Pick<DocBridge, 'html'>, docId: string, fileSources?: string[]) {
  const root = document.createElement('article');
  const content = DOMPurify.sanitize(bridge.html(), { RETURN_DOM_FRAGMENT: true, USE_PROFILES: { html: true } });
  if (!content) throw new Error('无法生成安全的导出内容');
  root.append(content);
  for (const values of root.querySelectorAll('[data-express-values]')) values.remove();
  for (const link of root.querySelectorAll('a[href^="/"]')) {
    const target = documentFileUrl(link.getAttribute('href')!, docId, fileSources);
    link.setAttribute('href', absoluteLink(target));
  }
  const images = new Map<string, string>();
  for (const image of root.querySelectorAll('img')) {
    const src = documentFileUrl(image.getAttribute('src') || '', docId, fileSources);
    if (documentFile(src)) {
      const data = images.get(src) ?? await pictureSource(src);
      images.set(src, data);
      image.setAttribute('src', data);
    } else if (src.startsWith('/')) image.setAttribute('src', absoluteLink(src));
  }
  return root;
}

// Tiptap emits inline destinations, including for annotated pictures. Avoid
// dereferencing literal examples in code spans and fenced blocks.
export async function exportMarkdown(bridge: Pick<DocBridge, 'html' | 'markdown'>, docId: string, fileSources?: string[]) {
  const source = bridge.markdown();
  const images = new Map<string, string>();
  const lines = source.split('\n');
  const destinations = new Set<number>();
  for (const token of markdown.parse(source, {})) {
    if (token.type !== 'inline' || !token.map || !token.children) continue;
    for (const child of token.children) {
      if (child.type !== 'image' && child.type !== 'link_open') continue;
      const src = child.attrGet(child.type === 'image' ? 'src' : 'href') || '';
      if (!documentFile(src)) continue;
      for (let n = token.map[0]; n < token.map[1]; n++) destinations.add(n);
      const path = documentFileUrl(src, docId, fileSources);
      if (child.type === 'image' && !images.has(path)) images.set(path, await pictureSource(path));
    }
  }
  for (const n of destinations) {
    lines[n] = lines[n].replace(/(`+)(.*?)\1|(!?\[(?:\\.|[^\]\\])*\]\()([^\s)]+)/g,
      (all, code, _text, label, src) => {
        if (code || !documentFile(src)) return all;
        const path = documentFileUrl(src, docId, fileSources);
        return label + (label.startsWith('!') ? images.get(path) || src : absoluteLink(path));
      });
  }
  if (source.includes('- 文档内嵌图片')) {
    const root = document.createElement('template');
    root.innerHTML = bridge.html();
    const legacy = [...root.content.querySelectorAll('section[data-express-kind] img')]
      .map(img => img.getAttribute('src') || '').filter(src => inlinePicture.test(src));
    let i = 0;
    return lines.join('\n').replace(/^- 文档内嵌图片$/gm, (text) => legacy[i] ? `![标注底图](${legacy[i++]})` : text);
  }
  return lines.join('\n');
}

export async function exportDoc(title: string, bridge: DocBridge, format: 'md' | 'html' | 'docx' | 'pdf', docId: string, fileSources?: string[]) {
  if (format === 'md') {
    const text = await exportMarkdown(bridge, docId, fileSources);
    return save(`${title}.md`, new Blob([`# ${title}\n\n`, text], { type: 'text/markdown;charset=utf-8' }));
  }
  const root = await exportContent(bridge, docId, fileSources);
  const h = document.createElement('h1');
  h.textContent = title;
  root.prepend(h);
  if (format === 'docx') return save(`${title}.docx`, await makeWord(root));
  const html = `<!doctype html><html lang="zh"><meta charset="utf-8"><style>
  body{font:15px/1.75 system-ui,sans-serif;margin:32px auto;max-width:820px;padding:0 16px;overflow-wrap:anywhere}
  table{border-collapse:collapse;width:100%}th,td{padding:5px;border:1px solid #ccc}img{max-width:100%;height:auto}pre{white-space:pre-wrap}
  </style><body>${root.outerHTML}</body></html>`;
  if (format === 'html') return save(`${title}.html`, new Blob([html], { type: 'text/html;charset=utf-8' }));
  const frame = document.createElement('iframe');
  frame.style.cssText = 'position:fixed;width:0;height:0;border:none';
  frame.onload = () => {
    frame.contentWindow!.addEventListener('afterprint', () => frame.remove(), { once: true });
    frame.contentWindow!.print();
    setTimeout(() => frame.remove(), 60000);
  };
  frame.srcdoc = html;
  document.body.append(frame);
}

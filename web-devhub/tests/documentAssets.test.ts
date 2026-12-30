import { File as NodeFile } from 'node:buffer';
import { once } from 'node:events';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Editor, type JSONContent } from '@tiptap/core';
import { prosemirrorToYXmlFragment } from '@tiptap/y-tiptap';
import { Document, ImageRun, Packer, Paragraph } from 'docx';
import { strToU8, unzipSync, zipSync } from 'fflate';
import * as Y from 'yjs';
import { docsApi } from '@/api/documents';
import { contentExtensions, importHTML, projectMarkdown } from '@/components/docs/editorContent';
import { exportContent, exportMarkdown, importDoc } from '@/components/docs/documentIO';
import { makeWord } from '@/components/docs/wordExport';
import { renderMarkdown } from '@/utils/markdown';

// Vitest resolves mammoth's Node entry point, which only supports filesystem
// and Buffer inputs. Exercise its actual browser distribution as Vite does.
vi.mock('mammoth', () => vi.importActual('mammoth/mammoth.browser.js'));

// JSZip checks instanceof ArrayBuffer. A Node Buffer's backing store comes
// from a different realm than the browser distribution in jsdom.
class InputFile extends NodeFile {
  override async arrayBuffer() {
    const source = await super.arrayBuffer();
    const bytes = new Uint8Array(new ArrayBuffer(source.byteLength));
    bytes.set(new Uint8Array(source));
    return bytes.buffer;
  }
}

const content = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=';
const data = `data:image/png;base64,${content}`;
const original = '/docs/source/files/file_pic';
const copied = '/docs/copy/files/file_pic';
const editors: Editor[] = [];
afterEach(() => {
  for (const editor of editors.splice(0)) editor.destroy();
});

function open(content: string | JSONContent, mount = true) {
  const editor = new Editor({
    element: mount ? document.createElement('div') : null,
    extensions: contentExtensions('copy', ['file_pic', 'file_pdf']),
    content,
  });
  editors.push(editor);
  const bridge = {
    html: () => editor.getHTML(),
    markdown: () => projectMarkdown(editor),
    insertHTML: (html: string) => importHTML(editor, html),
    insertMarkdown: (text: string) => editor.commands.insertContent(text),
  };
  return { editor, bridge };
}

function readGrantedPicture() {
  return vi.spyOn(docsApi, 'file').mockImplementation(async (docId, id) => {
    if (docId !== 'copy' || id !== 'file_pic') throw new Error('无权访问原文档');
    return { id, content_type: 'image/png', name: '图.png', content };
  });
}

describe('document file grants', () => {
  it('renders the copy with bearer-authorized bytes but never writes them or rebased URLs to Yjs', async () => {
    readGrantedPicture();
    const { editor, bridge } = open(`![底图](${original})\n\n[合同](/docs/source/files/file_pdf) [引用](/docs/other/files/external)`);
    const image = editor.view.dom.querySelector('img')!;
    await vi.waitFor(() => expect(image.getAttribute('src')).toBe(data));
    expect(editor.view.dom.querySelector('a')?.getAttribute('href')).toBe('/docs/copy/files/file_pdf');
    expect(bridge.html()).toContain(copied);
    expect(bridge.html()).not.toContain('base64,');
    expect(bridge.markdown()).toContain(`![底图](${copied})`);
    expect(bridge.markdown()).toContain('[合同](/docs/copy/files/file_pdf)');
    expect(bridge.markdown()).toContain('](/docs/other/files/external)');
    const doc = new Y.Doc();
    try {
      const fragment = doc.getXmlFragment('default');
      prosemirrorToYXmlFragment(editor.state.doc, fragment);
      expect(fragment.toString()).toContain(original);
      expect(fragment.toString()).not.toMatch(/base64,|blob:|\/docs\/copy\//);
    } finally { doc.destroy(); }
  });

  it.each(['image', 'prototype'])('exports the %s base image, not hidden field values or the live editor URL', async (kind) => {
    readGrantedPicture();
    const fields = { title: '设计稿', url: original, 'pin:a': '提交按钮', 'pos:a': '25,40' };
    const { bridge } = open({ type: 'doc', content: [{
      type: 'expressBlock', attrs: { kind },
      content: Object.entries(fields).map(([name, value]) => ({
        type: 'expressField', attrs: { name }, content: [{ type: 'expressA', attrs: { value } }],
      })),
    }] }, false);
    expect(bridge.markdown()).toContain(`![设计稿](${copied})`);
    expect(bridge.markdown()).not.toContain('base64,');
    const exported = await exportContent(bridge, 'copy');
    expect(exported.querySelector('img')?.src).toBe(data);
    expect(exported.querySelector('[data-express-values]')).toBeNull();
    expect(exported.textContent).toContain('提交按钮');
    expect(await exportMarkdown(bridge, 'copy')).toContain(`![设计稿](${data})`);
  });

  it('writes the original authorized bytes inside Word instead of a login URL', async () => {
    readGrantedPicture();
    const { bridge } = open({ type: 'doc', content: [
      { type: 'image', attrs: { src: original, width: 20, height: 20 } },
    ] }, false);
    const root = await exportContent(bridge, 'copy');
    const word = await makeWord(root);
    const reader = new FileReader();
    reader.readAsArrayBuffer(word);
    await once(reader, 'load');
    const files = unzipSync(new Uint8Array(reader.result as ArrayBuffer));
    const image = Object.keys(files).find(path => /^word\/media\/.+\.png$/.test(path));
    expect(image).toBeDefined();
    expect(files[image!]).toEqual(Uint8Array.from(atob(content), c => c.charCodeAt(0)));
  });

  it('keeps the old PRD viewer off the public assets route and preserves legacy inline images', () => {
    const markup = renderMarkdown(`![授权图片](${copied})\n\n![旧版](${data})\n\n![附件](images/icon.png)`, 'req_1');
    const dom = new DOMParser().parseFromString(markup, 'text/html');
    const [protectedImage, legacy, publicImage] = dom.images;
    expect(protectedImage.hasAttribute('src')).toBe(false);
    expect(protectedImage.dataset.documentSrc).toBe(copied);
    expect(legacy.src).toBe(data);
    expect(publicImage.getAttribute('src')).toBe('/api/v1/devhub/reqs/req_1/assets/images/icon.png');
  });

  it('does not dereference an image in an example or export a broken image after access is revoked', async () => {
    const read = readGrantedPicture();
    const { bridge } = open('```md\n![示例](/docs/other/files/example)\n```\n\n![无权](/docs/other/files/private)', false);
    await expect(exportMarkdown(bridge, 'copy')).rejects.toThrow('无权访问原文档');
    expect(read.mock.calls).toEqual([['other', 'private']]);
  });
});

describe('embedded image imports', () => {
  it('uploads a picture in a mixed HTML clipboard slice without losing surrounding formatting', async () => {
    readGrantedPicture();
    vi.spyOn(docsApi, 'attach').mockResolvedValue({ id: 'file_pic', name: '图.png', content_type: 'image/png' });
    const { editor, bridge } = open('');
    const paste = new Event('paste') as ClipboardEvent;
    editor.view.pasteHTML(`<p><strong>说明</strong></p><img alt="图" src="${data}"><p>结尾</p>`, paste);
    await vi.waitFor(() => expect(bridge.markdown()).toContain(copied));
    expect(bridge.html()).toContain('<strong>说明</strong>');
    expect(bridge.html()).toContain('结尾');
    expect(JSON.stringify(editor.getJSON())).not.toMatch(/data:image|blob:/);
  });
  it.each(['html', 'md', 'zip', 'docx'])('imports %s image bytes once into the document store before editing', async (ext) => {
    readGrantedPicture();
    const upload = vi.spyOn(docsApi, 'attach').mockImplementation(async (docId, file) => {
      if (docId !== 'copy' || file.type !== 'image/png' || file.size !== atob(content).length) throw new Error('上传的文件或归属有误');
      return { id: 'file_pic', name: file.name, content_type: 'image/png' };
    });
    const image = Uint8Array.from(atob(content), c => c.charCodeAt(0));
    let input: Uint8Array | string;
    if (ext === 'docx') {
      input = await Packer.toBuffer(new Document({ sections: [{ children: [new Paragraph({ children: [
        new ImageRun({ type: 'png', data: image, transformation: { width: 1, height: 1 } }),
      ] })] }] }));
    } else if (ext === 'zip') {
      input = zipSync({ 'docs/index.md': strToU8('![图](../assets/logo%201.png)\n\n![图2](../assets/logo%201.png)'), 'assets/logo 1.png': image });
    } else if (ext === 'md') input = `![图](${data})`;
    else input = `<p><img src="${data}" onerror="alert(1)"></p><script>alert(1)</script>`;
    const { bridge } = open('');
    await importDoc(new InputFile([input], `import.${ext}`) as unknown as File, bridge, 'copy');
    expect(bridge.markdown()).toContain(copied);
    expect(bridge.html()).not.toMatch(/data:image|blob:|onerror|<script/);
    expect(upload).toHaveBeenCalledTimes(1);
  });

  it('fails without inserting any partial content if the storage service is unavailable', async () => {
    vi.spyOn(docsApi, 'attach').mockRejectedValue(new Error('文件存储失败'));
    const { bridge } = open('原文');
    const file = new InputFile([`<p>标题</p><img src="${data}">`], 'source.html');
    await expect(importDoc(file as unknown as File, bridge, 'copy')).rejects.toThrow('文件存储失败');
    expect(bridge.markdown()).toBe('原文');
  });
});

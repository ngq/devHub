import { docsApi } from '@/api/documents';

export interface DocumentScope {
  docId?: string;
  fileSources?: string[];
}

export const rasterType = /^image\/(?:png|jpeg|gif|webp)$/i;
export const inlinePicture = /^data:image\/(?:png|jpeg|gif|webp);base64,/i;

export function documentFile(src: string) {
  if (!src) return null;
  const path = src.startsWith(location.origin + '/') ? src.slice(location.origin.length) : src;
  const match = /^\/docs\/([\w-]+)\/files\/([\w-]+)$/.exec(path);
  return match && { docId: match[1], fileId: match[2] };
}

// A copied Yjs node still contains its original URL. Rebind only IDs for which
// this document received a grant: normal cross-document links retain their ACL.
export function documentFileUrl(src: string, docId?: string, fileSources?: string[]) {
  const file = documentFile(src);
  if (!file) return src;
  const owner = docId && fileSources?.includes(file.fileId) ? docId : file.docId;
  return `/docs/${owner}/files/${file.fileId}`;
}

export async function pictureSource(src: string) {
  const file = documentFile(src);
  if (!file) return src;
  const item = await docsApi.file(file.docId, file.fileId);
  if (!rasterType.test(item.content_type)) throw new Error('附件不是支持的图片格式');
  return `data:${item.content_type};base64,${item.content}`;
}

// Only the display DOM receives the authenticated bytes. ProseMirror's schema,
// clipboard, Markdown and Yjs keep the original resource URL.
export function displayPicture(img: HTMLImageElement, src: string) {
  if (!documentFile(src)) {
    if (src && !/^blob:/i.test(src)) img.src = src;
    return;
  }
  img.dataset.documentSrc = src;
  img.setAttribute('aria-busy', 'true');
  void pictureSource(src).then(
    (url) => {
      if (img.dataset.documentSrc !== src) return;
      img.src = url;
      img.removeAttribute('aria-busy');
    },
    (error) => {
      if (img.dataset.documentSrc !== src) return;
      img.removeAttribute('aria-busy');
      img.alt = [img.alt, '图片不可用（请检查文档权限）'].filter(Boolean).join(' · ');
      img.title = error.message;
    },
  );
}

export function embeddedFile(src: string): File {
  if (!inlinePicture.test(src)) throw new Error('仅支持 PNG、JPG、WebP 或 GIF 内嵌图片');
  const type = src.slice(5, src.indexOf(';')).toLowerCase();
  const data = atob(src.slice(src.indexOf(',') + 1));
  const bytes = new Uint8Array(data.length);
  for (let i = 0; i < data.length; i++) bytes[i] = data.charCodeAt(i);
  return new File([bytes], `image.${type.slice(6)}`, { type });
}

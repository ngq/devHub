import type { DocDetail } from '@/api/documents';
import type { DeliveryOverview, Publication, PublicationCommand, PublicationSource } from './delivery';

export interface PublicationReview {
  docId: string;
  command: PublicationCommand;
}

const changed = '文档、来源或发布目标已变更，请刷新后重新预览。';

// Capture only immutable values. Neither an editor flush nor an overview
// response may substitute a newer revision into the approved command.
export function capturePublication(doc: DocDetail, form: Publication, target: DeliveryOverview | undefined, dirty: boolean): PublicationReview {
  if (dirty) throw new Error('文档有未保存的修改，请等待保存完成后重新预览。');
  if ((doc.req_id || '') !== (target?.req.id ?? '') || target?.locked ||
    (target && (doc.source_rev !== target.source_rev || (!target.raw_rev && !!target.source_rev)))) throw new Error(changed);
  const req = target?.req;
  return {
    docId: doc.id,
    command: {
      expect_rev: doc.rev, source_rev: doc.source_rev, doc_title: doc.title,
      req_id: req?.id ?? '', version: req?.version,
      key: req?.key ?? form.key, title: req?.title ?? form.title,
      risk_level: req ? req.risk_level ?? 'standard' : form.risk_level,
      reconcile_rev: target && target.raw_rev !== target.source_rev ? target.raw_rev : undefined,
    },
  };
}

export function checkPublication(review: PublicationReview, doc: DocDetail, form: Publication, source: PublicationSource, dirty: boolean) {
  const pinned = review.command;
  const current = capturePublication(doc, form, source.req ? source : undefined, dirty);
  if (review.docId !== current.docId || source.rev !== pinned.expect_rev || source.doc_title !== pinned.doc_title ||
    source.source_rev !== pinned.source_rev || (Object.keys(pinned) as (keyof PublicationCommand)[]).some(
      key => pinned[key] !== current.command[key],
    )) throw new Error(changed);
}

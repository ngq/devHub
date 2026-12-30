package document

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"github.com/ngq/admin-platform/internal/middleware"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
	"gorm.io/gorm"
)

// Offsets describe the original revision only. The epoch fences off restores,
// which can bring back the same Yjs item and block IDs in a different history.
type docReviewAnchor struct {
	BlockID      string `json:"blockId"`
	StartBlockID string `json:"startBlockId"`
	EndBlockID   string `json:"endBlockId"`
	StartRel     string `json:"startRel"`
	EndRel       string `json:"endRel"`
	Prefix       string `json:"prefix"`
	Suffix       string `json:"suffix"`
	Epoch        int    `json:"epoch"`
	Text         string `json:"text"`
	From         int    `json:"from"`
	To           int    `json:"to"`
}

// Yjs relative positions inside textblocks refer to an item (0) or a nested
// type (2), followed by its client/clock and the editor's association (0/-1).
func validReviewPosition(encoded string) bool {
	if len(encoded) > 32 || strings.ContainsAny(encoded, "\r\n") {
		return false
	}
	var buf [24]byte
	n, err := base64.StdEncoding.Strict().Decode(buf[:], []byte(encoded))
	if err != nil || n < 4 || (buf[0] != 0 && buf[0] != 2) || (buf[n-1] != 0 && buf[n-1] != 0x41) {
		return false
	}
	data := buf[1 : n-1]
	for range 2 {
		v, size := binary.Uvarint(data)
		if size <= 0 || v >= 1<<53 {
			return false
		}
		data = data[size:]
	}
	return len(data) == 0
}

func (a *docReviewAnchor) valid() bool {
	if a == nil || a.Epoch < 0 || a.From < 1 || a.From >= a.To || !validReviewPosition(a.StartRel) || !validReviewPosition(a.EndRel) {
		return false
	}
	for _, id := range []string{a.StartBlockID, a.EndBlockID} {
		if strings.TrimSpace(id) == "" || len(id) > 160 || strings.ContainsRune(id, 0) {
			return false
		}
	}
	for _, context := range []string{a.Prefix, a.Suffix} {
		if utf8.RuneCountInString(context) > 32 || strings.ContainsRune(context, 0) {
			return false
		}
	}
	if strings.TrimSpace(a.Text) == "" || utf8.RuneCountInString(a.Text) > 12000 || strings.ContainsRune(a.Text, 0) {
		return false
	}
	if a.StartBlockID != a.EndBlockID {
		return a.BlockID == ""
	}
	// In a single textblock ProseMirror counts UTF-16 code units, not runes.
	units := 0
	for _, r := range a.Text {
		units += utf16.RuneLen(r)
	}
	return a.BlockID == a.StartBlockID && a.To-a.From == units
}

type docReview struct {
	ID        string             `json:"id"`
	DocID     string             `json:"-"`
	Kind      string             `json:"kind"`
	Anchor    *docReviewAnchor   `json:"anchor,omitempty" gorm:"serializer:json;type:jsonb"`
	BaseRev   int                `json:"base_rev"`
	Proposal  string             `json:"proposal"`
	State     string             `json:"state"`
	DecidedBy string             `json:"decided_by"`
	ChangeID  int64              `json:"change_id"`
	CreatedAt time.Time          `json:"created_at"`
	UpdatedAt time.Time          `json:"updated_at"`
	Messages  []docReviewMessage `json:"messages" gorm:"foreignKey:ReviewID"`
}

func (docReview) TableName() string { return "dh_doc_review" }

type docReviewMessage struct {
	ID        int64     `json:"id"`
	ReviewID  string    `json:"-"`
	ActorID   string    `json:"actor_id"`
	Body      string    `json:"body"`
	Mentions  []string  `json:"mentions" gorm:"serializer:json;type:jsonb"`
	CreatedAt time.Time `json:"created_at"`
}

func (docReviewMessage) TableName() string { return "dh_doc_review_message" }

type docReviewPost struct {
	Body     string   `json:"body"`
	Mentions []string `json:"mentions"`
}

func (p docReviewPost) save(tx *gorm.DB, id, actor string, optional bool) error {
	body := strings.TrimSpace(p.Body)
	if (!optional && body == "") || utf8.RuneCountInString(body) > 4000 || strings.ContainsRune(body, 0) {
		return pkgerr.BadRequest("请输入有效的评论，最多 4000 字")
	}
	if len(p.Mentions) > 20 {
		return pkgerr.BadRequest("每条消息最多提及 20 人")
	}
	if len(p.Mentions) > 0 {
		people, err := documentPeople(tx)
		if err != nil {
			return err
		}
		active := make(map[string]bool, len(people))
		for _, person := range people {
			active[person.ID] = true
		}
		for _, user := range p.Mentions {
			if !active[user] {
				return pkgerr.BadRequest("提及的用户不存在、已停用或重复，请重新选择")
			}
			delete(active, user)
		}
	} else {
		p.Mentions = []string{}
	}
	return tx.Create(&docReviewMessage{ReviewID: id, ActorID: actor, Body: body, Mentions: p.Mentions}).Error
}

// Writers take the Record lock before consuming a change ID. A later ID for
// this Record therefore cannot become visible before an earlier one commits.
func (h *Handler) ListDocReviews(ctx gorp.Context) {
	var since int64
	if s := ctx.Query("since"); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 0 {
			httpx.Error(ctx, pkgerr.BadRequest("无效的评论游标"))
			return
		}
		since = n
	}
	db := h.store.data.DB(ctx.Context())
	actor := middleware.ActorID(ctx)
	d, err := Read(db, ctx.Param("doc_id"), actor, "viewer", false, false)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	if d.Kind == "folder" {
		httpx.Error(ctx, pkgerr.BadRequest("文件夹不能发起评审"))
		return
	}
	const pageSize = 100
	var items []docReview
	err = db.Where("doc_id = ? AND change_id > ?", d.ID, since).Order("change_id").Limit(pageSize).
		Preload("Messages", func(q *gorm.DB) *gorm.DB { return q.Order("id") }).Find(&items).Error
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": items, "me": actor, "more": len(items) == pageSize})
}

func (h *Handler) mutateDocReview(ctx gorp.Context, id, role string, apply func(*gorm.DB, *Record, string) error) {
	actor := middleware.ActorID(ctx)
	err := h.store.data.DB(ctx.Context()).Transaction(func(tx *gorm.DB) error {
		d, err := Read(tx, ctx.Param("doc_id"), actor, role, true, false)
		if err != nil {
			return err
		}
		if d.Kind == "folder" {
			return pkgerr.BadRequest("文件夹不能发起评审")
		}
		return apply(tx, d, actor)
	})
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]string{"id": id})
}

type docReviewInput struct {
	docReviewPost
	Kind     string           `json:"kind"`
	Anchor   *docReviewAnchor `json:"anchor"`
	BaseRev  int              `json:"base_rev"`
	Proposal *string          `json:"proposal"`
}

func (in docReviewInput) validate() error {
	if a := in.Anchor; a != nil && (!a.valid() || (in.Kind == "suggestion" && a.BlockID == "")) {
		return pkgerr.BadRequest("选区无效，请重新选择 1 至 12000 字。修订仅支持同一段落")
	}
	switch in.Kind {
	case "comment":
		if in.Proposal != nil {
			return pkgerr.BadRequest("评论不能包含修订内容")
		}
	case "suggestion":
		if in.Anchor == nil || in.Proposal == nil || *in.Proposal == in.Anchor.Text ||
			utf8.RuneCountInString(*in.Proposal) > 12000 || strings.ContainsRune(*in.Proposal, 0) {
			return pkgerr.BadRequest("请选中原文并提交不同的修订内容，最多 12000 字")
		}
	default:
		return pkgerr.BadRequest("无效的评审类型")
	}
	return nil
}

func (h *Handler) CreateDocReview(ctx gorp.Context) {
	var in docReviewInput
	if !bindDoc(ctx, &in) {
		return
	}
	if err := in.validate(); err != nil {
		httpx.Error(ctx, err)
		return
	}
	id := newID("review")
	h.mutateDocReview(ctx, id, "commenter", func(tx *gorm.DB, d *Record, actor string) error {
		if in.Anchor != nil && (in.BaseRev != d.Rev || in.Anchor.Epoch != d.Epoch) {
			return pkgerr.Conflict("文档已更新，请核对选区后重新提交")
		}
		r := docReview{ID: id, DocID: d.ID, BaseRev: d.Rev, Kind: in.Kind, Anchor: in.Anchor, State: "open"}
		if in.Proposal != nil {
			r.Proposal = *in.Proposal
		}
		if err := tx.Omit("ChangeID").Create(&r).Error; err != nil {
			return err
		}
		return in.docReviewPost.save(tx, id, actor, in.Kind == "suggestion")
	})
}

// Require the expected previous state in the write itself. Only a successful
// Record save may transition a suggestion to accepted.
func changeDocReview(tx *gorm.DB, docID, id, kind, from, to, actor string) error {
	q := tx.Model(&docReview{}).Where("doc_id = ? AND id = ? AND state = ?", docID, id, from)
	updates := map[string]any{"change_id": gorm.Expr("nextval('dh_doc_review_change_id_seq')")}
	if kind != "" {
		q = q.Where("kind = ?", kind)
		updates["state"], updates["decided_by"] = to, actor
	}
	res := q.Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return pkgerr.Conflict("评审不存在或状态已变更，请查看最新讨论")
	}
	return nil
}

func (h *Handler) ReplyDocReview(ctx gorp.Context) {
	var post docReviewPost
	if !bindDoc(ctx, &post) {
		return
	}
	id := ctx.Param("review_id")
	h.mutateDocReview(ctx, id, "commenter", func(tx *gorm.DB, d *Record, actor string) error {
		if err := changeDocReview(tx, d.ID, id, "", "open", "", actor); err != nil {
			return err
		}
		return post.save(tx, id, actor, false)
	})
}

func (h *Handler) DecideDocReview(ctx gorp.Context) {
	var in struct {
		Action string `json:"action"`
	}
	if !bindDoc(ctx, &in) {
		return
	}
	role, kind, from, to := "commenter", "comment", "open", "resolved"
	switch in.Action {
	case "resolve":
	case "reopen":
		from, to = "resolved", "open"
	case "reject":
		role, kind, to = "editor", "suggestion", "rejected"
	default:
		httpx.Error(ctx, pkgerr.BadRequest("无效的评审操作"))
		return
	}
	id := ctx.Param("review_id")
	h.mutateDocReview(ctx, id, role, func(tx *gorm.DB, d *Record, actor string) error {
		return changeDocReview(tx, d.ID, id, kind, from, to, actor)
	})
}

// A change must be precisely one replacement; a matching quote elsewhere in
// the Record does not authorize unrelated edits. The common suffix bounds
// where to search even when a short quote occurs many times.
func reviewReplacement(before, after, quote, proposal string) bool {
	if quote == "" || quote == proposal || len(before)-len(quote) != len(after)-len(proposal) {
		return false
	}
	start := len(before) - len(quote)
	for start > 0 && before[start+len(quote)-1] == after[start+len(proposal)-1] {
		start--
	}
	if start < 0 || before[:start] != after[:start] {
		return false
	}
	// A deletion or insertion in repeated text can have more than one valid
	// boundary. Search the longer side so an empty proposal is also supported.
	if len(proposal) > len(quote) {
		before, after, quote, proposal = after, before, proposal, quote
	}
	i := strings.Index(before[start:], quote)
	return i >= 0 && before[start:start+i] == after[start:start+i] && strings.HasPrefix(after[start+i:], proposal)
}

// The editor checks Yjs identity. When the original context is still visible
// in Markdown, independently reject a replacement of another occurrence.
func reviewContextMatches(before, after, quote, proposal, prefix, suffix string) bool {
	if (prefix == "" && suffix == "") || strings.Index(before, quote) == strings.LastIndex(before, quote) {
		return true
	}
	window := prefix + quote + suffix
	if strings.Contains(before, window) {
		return reviewReplacement(before, after, window, prefix+proposal+suffix)
	}
	// A concurrent edit may have changed one side of the live Yjs range.
	return (prefix != "" && reviewReplacement(before, after, prefix+quote, prefix+proposal)) ||
		(suffix != "" && reviewReplacement(before, after, quote+suffix, proposal+suffix))
}

func reviewChangeMatches(before, after string, anchor *docReviewAnchor, proposal string) bool {
	quote := anchor.Text
	if reviewReplacement(before, after, quote, proposal) && reviewContextMatches(before, after, quote, proposal, anchor.Prefix, anchor.Suffix) {
		return true
	}
	plain := func(text string) string {
		return strings.Map(func(r rune) rune {
			switch r {
			case '*', '_', '~', '`', '\\':
				return -1
			}
			return r
		}, text)
	}
	deleting := proposal == ""
	before, after, quote, proposal = plain(before), plain(after), plain(quote), plain(proposal)
	if quote == "" || (proposal == "" && !deleting) {
		return false
	}
	if reviewReplacement(before, after, quote, proposal) {
		return reviewContextMatches(before, after, quote, proposal, plain(anchor.Prefix), plain(anchor.Suffix))
	}
	// Empty paragraphs are omitted by the Markdown serializer.
	return deleting && anchor.Prefix == "" && anchor.Suffix == "" && (reviewReplacement(before, after, quote+"\n\n", "") ||
		reviewReplacement(before, after, "\n\n"+quote, ""))
}

func (r *docReview) validateAcceptance(d *Record, markdown string) error {
	if !r.Anchor.valid() || r.Anchor.BlockID == "" || r.Anchor.Epoch != d.Epoch {
		return pkgerr.Conflict("原选区已失效，请核对版本后重新提出修订")
	}
	if !reviewChangeMatches(d.Markdown, markdown, r.Anchor, r.Proposal) {
		return pkgerr.Conflict("正文改动与修订不符，未接受。请核对原文及格式后重新提出修订")
	}
	return nil
}

// The caller has locked the Record and checked the save's expected revision.
func acceptDocSuggestion(tx *gorm.DB, d *Record, actor, id, markdown string) error {
	var r docReview
	err := tx.Where("doc_id = ? AND id = ? AND kind = 'suggestion' AND state = 'open'", d.ID, id).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return pkgerr.Conflict("修订不存在或已处理")
	}
	if err != nil {
		return err
	}
	if err = r.validateAcceptance(d, markdown); err != nil {
		return err
	}
	return changeDocReview(tx, d.ID, id, "suggestion", "open", "accepted", actor)
}

// An identical sync retry is only a success for the actor who committed it.
func checkAcceptedSuggestion(tx *gorm.DB, d *Record, actor, id string) error {
	var matched bool
	err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM dh_doc_review WHERE doc_id = ? AND id = ?
		AND kind = 'suggestion' AND state = 'accepted' AND decided_by = ? AND anchor->>'epoch' = ?)`,
		d.ID, id, actor, strconv.Itoa(d.Epoch)).Scan(&matched).Error
	if err != nil {
		return err
	}
	if !matched {
		return pkgerr.Conflict("此次修订未成功应用，请查看最新讨论")
	}
	return nil
}

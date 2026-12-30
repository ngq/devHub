package document

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/reearth/ygo/crdt"
	"gorm.io/gorm"
)

const (
	maxDocMarkdown = 8 << 20
	maxYState      = 16 << 20
	recentUpdates  = 32
)

// Prefix and suffix lengths count Unicode code points, not JS UTF-16 units.
// A projection patch is always relative to the same CAS revision as the Yjs delta.
type markdownPatch struct {
	Prefix int    `json:"prefix"`
	Suffix int    `json:"suffix"`
	Text   string `json:"text"`
}

func (p markdownPatch) apply(base string) (string, error) {
	invalid := pkgerr.BadRequest("无效的正文增量")
	if p.Prefix < 0 || p.Suffix < 0 || p.Prefix > len(base) || p.Suffix > len(base) || strings.ContainsRune(p.Text, 0) {
		return "", invalid
	}
	start, end := 0, len(base)
	for range p.Prefix {
		if start >= end {
			return "", invalid
		}
		_, size := utf8.DecodeRuneInString(base[start:])
		start += size
	}
	for range p.Suffix {
		if end <= start {
			return "", invalid
		}
		_, size := utf8.DecodeLastRuneInString(base[:end])
		end -= size
	}
	if len(base)-end+start+len(p.Text) > maxDocMarkdown {
		return "", pkgerr.BadRequest("正文超过 8 MiB，请拆分文档")
	}
	if start == end && p.Text == "" {
		return base, nil
	}
	return base[:start] + p.Text + base[end:], nil
}

type docSyncInput struct {
	Rev        int            `json:"rev"`
	Epoch      int            `json:"epoch"`
	Client     string         `json:"client"`
	Awareness  string         `json:"awareness"`
	Delta      string         `json:"delta"`
	Patch      *markdownPatch `json:"patch"`
	DecisionID string         `json:"decision_id"`
}

type docDelta struct {
	Rev   int           `json:"rev"`
	Delta string        `json:"delta"`
	Patch markdownPatch `json:"patch" gorm:"serializer:json"`
}

type docSyncResult struct {
	Saved        bool       `json:"saved"`
	Rev          int        `json:"rev"`
	Epoch        int        `json:"epoch"`
	UpdatedAt    time.Time  `json:"updated_at"`
	Role         string     `json:"role"`
	Title        string     `json:"title"`
	ReqID        *string    `json:"req_id,omitempty"`
	SourceRev    int        `json:"source_rev"`
	PublishedRev int        `json:"published_rev"`
	Head         *Record    `json:"head,omitempty"`
	Updates      []docDelta `json:"updates,omitempty"`
	Peers        []string   `json:"peers"`
}

func (out *docSyncResult) describe(d *Record) {
	out.Rev, out.Epoch, out.UpdatedAt = d.Rev, d.Epoch, d.UpdatedAt
	out.Role, out.Title = d.Role, d.Title
	out.ReqID, out.SourceRev, out.PublishedRev = d.ReqID, d.SourceRev, d.PublishedRev
}

func (out *docSyncResult) catchUp(db *gorm.DB, d *Record, actor string, in docSyncInput) error {
	out.describe(d)
	if in.Epoch == d.Epoch {
		if in.Rev == d.Rev {
			return nil
		}
		if in.Rev < d.Rev && d.Rev-in.Rev <= recentUpdates {
			err := db.Table("dh_doc_update").Where("doc_id=? AND rev>? AND rev<=?", d.ID, in.Rev, d.Rev).Order("rev").Find(&out.Updates).Error
			if err != nil {
				return err
			}
			if len(out.Updates) == d.Rev-in.Rev {
				return nil
			}
			out.Updates = nil
		}
	}
	// Never merge CRDT operations across a restore boundary.
	head, err := Load(db, d.ID, actor, "viewer", false)
	if err != nil {
		return err
	}
	out.describe(head)
	out.Head = head
	return nil
}

func mergeState(previous, delta string, compact bool) (string, error) {
	update, err := base64.StdEncoding.DecodeString(delta)
	if err != nil || len(update) == 0 {
		return "", pkgerr.BadRequest("无效的协作增量")
	}
	var state []byte
	if previous != "" {
		state, err = base64.StdEncoding.DecodeString(previous)
		if err != nil {
			return "", pkgerr.InternalError("协作正文无法解码")
		}
	}
	if compact || previous == "" {
		// Materialize periodically to collect tombstoned content. Most saves
		// merge wire structs directly, without constructing an editor tree.
		doc := crdt.New()
		if len(state) > 0 {
			err = crdt.ApplyUpdateV1(doc, state, nil)
		}
		if err == nil {
			err = crdt.ApplyUpdateV1(doc, update, nil)
		}
		if err == nil {
			state = crdt.EncodeStateAsUpdateV1(doc, nil)
		}
	} else {
		state, err = crdt.MergeUpdatesV1(state, update)
	}
	if err != nil {
		return "", pkgerr.BadRequest("无法合并协作增量，请刷新后重试")
	}
	if base64.StdEncoding.EncodedLen(len(state)) > maxYState {
		return "", pkgerr.BadRequest("协作正文超过 16 MiB，请拆分文档")
	}
	return base64.StdEncoding.EncodeToString(state), nil
}

func (s *Store) syncDocument(ctx context.Context, id, actor string, in docSyncInput) (*docSyncResult, error) {
	write := in.Delta != ""
	if in.Client == "" || len(in.Client) > 100 || len(in.Awareness) > 16384 || in.Rev < 0 || in.Epoch < 0 || write != (in.Patch != nil) || (!write && in.DecisionID != "") || len(in.Delta) > maxYState {
		return nil, pkgerr.BadRequest("无效的协同会话或正文")
	}
	if _, err := io.Copy(io.Discard, base64.NewDecoder(base64.StdEncoding, strings.NewReader(in.Awareness))); err != nil {
		return nil, pkgerr.BadRequest("无效的协作光标")
	}
	out := &docSyncResult{Peers: []string{}}
	db := s.data.DB(ctx)
	if write {
		patch, err := json.Marshal(in.Patch)
		if err != nil {
			return nil, err
		}
		sum := sha256.New()
		io.WriteString(sum, in.Delta)
		sum.Write(patch)
		io.WriteString(sum, in.DecisionID)
		fingerprint := hex.EncodeToString(sum.Sum(nil))
		err = db.Transaction(func(tx *gorm.DB) error {
			d, err := Load(tx, id, actor, "editor", true)
			if err != nil {
				return err
			}
			if d.Kind == "folder" {
				return pkgerr.BadRequest("文件夹不能编辑正文")
			}
			if d.Epoch != in.Epoch || d.Rev != in.Rev {
				if d.Epoch == in.Epoch && d.Rev == in.Rev+1 {
					// Retrying after a dropped HTTP acknowledgement must not apply
					// a text splice or a reviewer decision twice.
					var matches int64
					if err := tx.Table("dh_doc_update").Where("doc_id=? AND rev=? AND fingerprint=?", id, d.Rev, fingerprint).Count(&matches).Error; err != nil {
						return err
					}
					if matches == 1 {
						if in.DecisionID != "" {
							if err = checkAcceptedSuggestion(tx, d, actor, in.DecisionID); err != nil {
								return err
							}
						}
						out.Saved = true
						out.describe(d)
						return nil
					}
				}
				return out.catchUp(tx, d, actor, in)
			}
			md, err := in.Patch.apply(d.Markdown)
			if err != nil {
				return err
			}
			state, err := mergeState(d.YState, in.Delta, (d.Rev+1)%recentUpdates == 0)
			if err != nil {
				return err
			}
			if in.DecisionID != "" {
				if d.Markdown == md {
					return pkgerr.Conflict("正文未发生变更，不能接受修订")
				}
				if err = acceptDocSuggestion(tx, d, actor, in.DecisionID, md); err != nil {
					return err
				}
			}
			d.Rev++
			d.YState, d.Markdown, d.UpdatedAt = state, md, time.Now().UTC()
			if err = tx.Model(d).Select("rev", "y_state", "markdown", "updated_at").UpdateColumns(d).Error; err != nil {
				return err
			}
			if err = tx.Exec(`INSERT INTO dh_doc_update(doc_id,rev,fingerprint,delta,patch) VALUES(?,?,?,?,?)`, id, d.Rev, fingerprint, in.Delta, string(patch)).Error; err != nil {
				return err
			}
			if d.Rev > recentUpdates {
				if err = tx.Exec("DELETE FROM dh_doc_update WHERE doc_id=? AND rev<=?", id, d.Rev-recentUpdates).Error; err != nil {
					return err
				}
			}
			if err = checkpointDocument(tx, d, actor); err != nil {
				return err
			}
			out.Saved = true
			out.describe(d)
			return nil
		})
		if err != nil {
			return nil, err
		}
	} else {
		d, err := Read(db, id, actor, "viewer", false, false)
		if err != nil {
			return nil, err
		}
		if err = out.catchUp(db, d, actor, in); err != nil {
			return nil, err
		}
	}
	if out.Epoch != in.Epoch {
		return out, nil
	}
	now := time.Now().UTC()
	if in.Awareness != "" {
		r := db.Exec(`INSERT INTO dh_doc_presence(doc_id,user_id,client,awareness,updated_at) VALUES(?,?,?,?,?)
        ON CONFLICT(doc_id,user_id,client) DO UPDATE SET awareness=excluded.awareness,updated_at=excluded.updated_at
        WHERE dh_doc_presence.awareness<>excluded.awareness OR dh_doc_presence.updated_at<?`, id, actor, in.Client, in.Awareness, now, now.Add(-5*time.Second))
		if r.Error != nil {
			return nil, r.Error
		}
		if r.RowsAffected > 0 {
			if err := db.Exec("DELETE FROM dh_doc_presence WHERE updated_at<?", now.Add(-time.Minute)).Error; err != nil {
				return nil, err
			}
		}
	}
	err := db.Table("dh_doc_presence").Where("doc_id=? AND (user_id<>? OR client<>?) AND updated_at>?", id, actor, in.Client, now.Add(-15*time.Second)).Limit(100).Pluck("awareness", &out.Peers).Error
	return out, err
}

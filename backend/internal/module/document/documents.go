package document

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ngq/admin-platform/internal/model"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Record struct {
	ID           string     `json:"id"`
	WorkspaceID  string     `json:"workspace_id"`
	ParentID     *string    `json:"parent_id,omitempty"`
	OwnerID      string     `json:"owner_id"`
	Kind         string     `json:"kind"`
	Title        string     `json:"title"`
	ReqID        *string    `json:"req_id,omitempty"`
	SourceRev    int        `json:"source_rev"`
	PublishedRev int        `json:"published_rev"`
	Rev          int        `json:"rev"`
	Markdown     string     `json:"markdown"`
	YState       string     `json:"y_state" gorm:"column:y_state"`
	Epoch        int        `json:"epoch"`
	FileSources  []string   `json:"file_sources,omitempty" gorm:"-"`
	Trashed      bool       `json:"trashed"`
	UpdatedAt    time.Time  `json:"updated_at"`
	Role         string     `json:"role" gorm:"->"`
	Favorite     bool       `json:"favorite" gorm:"->"`
	VisitedAt    *time.Time `json:"visited_at,omitempty" gorm:"->"`
}

func (Record) TableName() string { return "dh_document" }

func docRank(role string) int {
	switch role {
	case "owner":
		return 4
	case "editor":
		return 3
	case "commenter":
		return 2
	case "viewer":
		return 1
	}
	return 0
}

// All nodes on a path have the same owner. The nearest explicit grant wins.
const documentLineage = `WITH RECURSIVE lineage AS (
 SELECT id,parent_id,0 AS depth FROM dh_document WHERE id = ?
 UNION ALL
 SELECT p.id,p.parent_id,l.depth+1 FROM dh_document p JOIN lineage l ON p.id=l.parent_id
) `

func Load(db *gorm.DB, id, actor, minimum string, lock bool) (*Record, error) {
	return Read(db, id, actor, minimum, lock, true)
}

func Read(db *gorm.DB, id, actor, minimum string, lock, body bool) (*Record, error) {
	var d Record
	q := db.Session(&gorm.Session{}).Where("id = ? AND trashed = false", id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if !body {
		q = q.Omit("Markdown", "YState", "Role", "Favorite", "VisitedAt")
	}
	if err := q.Take(&d).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkgerr.NotFound("文档不存在或已在回收站")
		}
		return nil, err
	}
	if actor == d.OwnerID {
		d.Role = "owner"
	} else if err := db.Raw(documentLineage+`SELECT m.role FROM lineage l JOIN dh_doc_member m ON m.doc_id=l.id WHERE m.user_id=? ORDER BY l.depth LIMIT 1`, id, actor).Scan(&d.Role).Error; err != nil {
		return nil, err
	}
	if actor == "" || docRank(minimum) == 0 || docRank(d.Role) < docRank(minimum) {
		return nil, pkgerr.Forbidden("无此文档的操作权限，请联系所有者")
	}
	return &d, nil
}

type newDocument struct {
	WorkspaceID string `json:"workspace_id"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	ParentID    string `json:"parent_id"`
	Markdown    string `json:"markdown"`
	CopyID      string `json:"copy_id"`
	ReqID       string `json:"req_id"`
}

func validDocTitle(v string) bool { return v != "" && utf8.RuneCountInString(v) <= 180 }

// Serialize structural writes per workspace, including concurrent A→B and B→A moves.
func lockDocSpace(tx *gorm.DB, space string) error {
	var w model.Workspace
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id=?", space).Take(&w).Error
}

func setDocumentParent(tx *gorm.DB, d *Record, parent string) error {
	if parent == "" {
		d.ParentID = nil
		return nil
	}
	p, err := Read(tx, parent, d.OwnerID, "owner", false, false)
	if err != nil {
		return err
	}
	if p.WorkspaceID != d.WorkspaceID || p.Kind == "template" {
		return pkgerr.BadRequest("请选择同工作区内的个人文档或文件夹")
	}
	var cycle bool
	if err = tx.Raw(documentLineage+`SELECT EXISTS(SELECT 1 FROM lineage WHERE id=?)`, parent, d.ID).Scan(&cycle).Error; err != nil {
		return err
	}
	if cycle {
		return pkgerr.BadRequest("不能移动到自身或子文档中")
	}
	d.ParentID = &parent
	return nil
}

func (s *Store) createDocument(ctx context.Context, actor string, in newDocument) (*Record, error) {
	d := &Record{ID: newID("doc"), WorkspaceID: in.WorkspaceID, Kind: in.Kind, Title: strings.TrimSpace(in.Title), OwnerID: actor, Role: "owner", Markdown: in.Markdown}
	if actor == "" || !validDocTitle(d.Title) || (d.Kind != "doc" && d.Kind != "template" && d.Kind != "folder") || (d.Kind == "folder" && (in.Markdown != "" || in.CopyID != "")) || (in.ReqID != "" && (d.Kind != "doc" || in.CopyID != "")) {
		return nil, pkgerr.BadRequest("请检查文档类型与标题（1–180 字）")
	}
	err := s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockDocSpace(tx, d.WorkspaceID); err != nil {
			return err
		}
		if err := setDocumentParent(tx, d, in.ParentID); err != nil {
			return err
		}
		switch {
		case in.CopyID != "":
			src, err := Load(tx, in.CopyID, actor, "viewer", false)
			if err != nil {
				return err
			}
			if src.WorkspaceID != d.WorkspaceID || src.Kind == "folder" {
				return pkgerr.BadRequest("不能复制该文档")
			}
			d.Markdown, d.YState = rebaseDocumentFiles(src.Markdown, d.ID, src.ID), src.YState
		case in.ReqID != "":
			var req model.Req
			if err := tx.Where("id=? AND workspace_id=? AND archived_at IS NULL", in.ReqID, d.WorkspaceID).Take(&req).Error; err != nil {
				return pkgerr.NotFound("原需求不存在或已归档")
			}
			var block model.Block
			if err := tx.Raw(`SELECT b.content_md,b.rev FROM dh_block b WHERE b.artifact_id=(SELECT id FROM dh_artifact WHERE req_id=? AND kind='req_spec' ORDER BY id LIMIT 1) AND b.anchor='raw_prd'`, req.ID).Scan(&block).Error; err != nil {
				return err
			}
			d.ReqID, d.Markdown, d.SourceRev = &req.ID, block.ContentMD, block.Rev
		}
		if len(d.Markdown) > maxDocMarkdown {
			return pkgerr.BadRequest("正文超过 8 MiB，请拆分子文档")
		}
		if err := tx.Create(d).Error; err != nil {
			return err
		}
		if in.CopyID == "" {
			return nil
		}
		if err := copyDocumentFiles(tx, in.CopyID, d.ID); err != nil {
			return err
		}
		return LoadFileSources(tx, d)
	})
	return d, err
}

type docAction struct {
	Action   string `json:"action"`
	Value    string `json:"value"`
	Previous string `json:"previous"`
	UserID   string `json:"user_id"`
}

func (s *Store) updateDocument(ctx context.Context, id, actor string, in docAction) error {
	return s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if in.Action == "restore" {
			q := tx.Model(&Record{}).Where("id=? AND owner_id=? AND trashed=true", id, actor).Updates(map[string]any{"trashed": false, "parent_id": nil})
			if q.Error != nil {
				return q.Error
			}
			if q.RowsAffected == 0 {
				return pkgerr.NotFound("回收站中没有此文档")
			}
			return nil
		}
		if in.Action == "move" || in.Action == "trash" {
			var space string
			if err := tx.Model(&Record{}).Where("id=?", id).Pluck("workspace_id", &space).Error; err != nil {
				return err
			}
			if err := lockDocSpace(tx, space); err != nil {
				return err
			}
		}
		role := "owner"
		if in.Action == "rename" {
			role = "editor"
		}
		if in.Action == "favorite" {
			role = "viewer"
		}
		d, err := Read(tx, id, actor, role, true, false)
		if err != nil {
			return err
		}
		switch in.Action {
		case "favorite":
			return tx.Exec(`INSERT INTO dh_doc_preference (doc_id,user_id,favorite) VALUES(?,?,?) ON CONFLICT (doc_id,user_id) DO UPDATE SET favorite=excluded.favorite`, id, actor, in.Value == "true").Error
		case "rename":
			if d.Title != in.Previous {
				return pkgerr.Conflict("标题已变更，请刷新后再修改")
			}
			if in.Value = strings.TrimSpace(in.Value); !validDocTitle(in.Value) {
				return pkgerr.BadRequest("标题长度为 1–180 字")
			}
			return tx.Model(d).Update("title", in.Value).Error
		case "move":
			if err = setDocumentParent(tx, d, in.Value); err != nil {
				return err
			}
			return tx.Model(d).Update("parent_id", d.ParentID).Error
		case "trash":
			var n int64
			if err = tx.Model(&Record{}).Where("parent_id=? AND trashed=false", id).Count(&n).Error; err != nil {
				return err
			}
			if n > 0 {
				return pkgerr.BadRequest("请先移走子文档或清空文件夹")
			}
			return tx.Model(d).Update("trashed", true).Error
		case "share":
			if in.Value == "" {
				return tx.Exec("DELETE FROM dh_doc_member WHERE doc_id=? AND user_id=?", id, in.UserID).Error
			}
			if docRank(in.Value) == 0 || in.Value == "owner" || in.UserID == actor {
				return pkgerr.BadRequest("请选择成员与有效权限")
			}
			res := tx.Exec(`INSERT INTO dh_doc_member(doc_id,user_id,role) SELECT ?,?,? FROM sys_users WHERE status=1 AND deleted_at IS NULL AND 'u:' || id=? ON CONFLICT (doc_id,user_id) DO UPDATE SET role=excluded.role`, id, in.UserID, in.Value, in.UserID)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return pkgerr.NotFound("该账号不可用")
			}
			return nil
		}
		return pkgerr.BadRequest("未知文档操作")
	})
}

type docPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func documentPeople(db *gorm.DB) ([]docPerson, error) {
	var rows []docPerson
	err := db.Raw(`SELECT 'u:' || id AS id, username AS name FROM sys_users WHERE status=1 AND deleted_at IS NULL ORDER BY username`).Scan(&rows).Error
	return rows, err
}

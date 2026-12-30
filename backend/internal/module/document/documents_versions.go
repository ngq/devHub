package document

import (
	"context"
	"strings"
	"time"

	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	"gorm.io/gorm"
)

type docVersion struct {
	ID        string    `json:"id"`
	DocID     string    `json:"doc_id"`
	Rev       int       `json:"rev"`
	Title     string    `json:"title"`
	Name      string    `json:"name"`
	ActorID   string    `json:"actor_id"`
	CreatedAt time.Time `json:"created_at"`
}

func saveSnapshot(tx *gorm.DB, d *Record, actor, name string, automatic bool) (string, error) {
	id := newID("dv")
	return id, tx.Exec(`INSERT INTO dh_doc_version(id,doc_id,rev,name,title,markdown,y_state,actor_id,created_at,epoch,automatic)
        VALUES(?,?,?,?,?,?,?,?,?,?,?)`, id, d.ID, d.Rev, name, d.Title, d.Markdown, d.YState, actor, time.Now().UTC(), d.Epoch, automatic).Error
}

func Pin(tx *gorm.DB, d *Record, actor, name string) (string, error) {
	return saveSnapshot(tx, d, actor, name, false)
}

func Snapshot(tx *gorm.DB, d *Record, actor, name string) error {
	_, err := Pin(tx, d, actor, name)
	return err
}

const retainedCheckpoints = 96

func checkpointDocument(tx *gorm.DB, d *Record, actor string) error {
	var count int64
	if err := tx.Table("dh_doc_version").Where("doc_id=? AND created_at>?", d.ID, d.UpdatedAt.Add(-5*time.Minute)).Count(&count).Error; err != nil {
		return err
	}
	if count != 0 {
		return nil
	}
	if _, err := saveSnapshot(tx, d, actor, "自动保存", true); err != nil {
		return err
	}
	return tx.Exec(`DELETE FROM dh_doc_version WHERE doc_id=? AND automatic AND rev < (
        SELECT rev FROM dh_doc_version WHERE doc_id=? AND automatic ORDER BY rev DESC LIMIT 1 OFFSET ?)`, d.ID, d.ID, retainedCheckpoints-1).Error
}

func (s *Store) nameVersion(ctx context.Context, id, actor, name string, rev int) error {
	name = strings.TrimSpace(name)
	if !validDocTitle(name) {
		return pkgerr.BadRequest("请输入版本名称（1–180 字）")
	}
	return s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		d, err := Load(tx, id, actor, "editor", true)
		if err != nil {
			return err
		}
		if d.Kind == "folder" || d.Rev != rev || d.YState == "" {
			return pkgerr.Conflict("请等待文档同步后重新保存版本")
		}
		return Snapshot(tx, d, actor, name)
	})
}

func VersionContent(db *gorm.DB, id, version string) (*Record, error) {
	var snapshot Record
	res := db.Table("dh_doc_version").Select("doc_id AS id,title,markdown,y_state,rev,epoch,created_at AS updated_at").Where("doc_id=? AND id=?", id, version).Scan(&snapshot)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, pkgerr.NotFound("版本不存在或自动检查点已过期")
	}
	return &snapshot, nil
}

func (s *Store) getDocument(ctx context.Context, id, actor, version string) (*Record, error) {
	db := s.data.DB(ctx)
	d, err := Read(db, id, actor, "viewer", false, version == "")
	if err != nil {
		return nil, err
	}
	if err = LoadFileSources(db, d); err != nil {
		return nil, err
	}
	if version != "" {
		snapshot, err := VersionContent(db, id, version)
		if err != nil {
			return nil, err
		}
		d.Title, d.Markdown, d.YState, d.Rev, d.Epoch, d.UpdatedAt = snapshot.Title, snapshot.Markdown, snapshot.YState, snapshot.Rev, snapshot.Epoch, snapshot.UpdatedAt
		d.Role = "viewer"
		return d, nil
	}
	now := time.Now().UTC()
	d.VisitedAt = &now
	err = db.Raw(`INSERT INTO dh_doc_preference(doc_id,user_id,visited_at) VALUES(?,?,?) ON CONFLICT(doc_id,user_id) DO UPDATE SET visited_at=excluded.visited_at RETURNING favorite`, id, actor, now).Scan(&d.Favorite).Error
	return d, err
}

func (s *Store) restoreVersion(ctx context.Context, id, actor, version string, expected int) (*Record, error) {
	var restored *Record
	err := s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		d, err := Load(tx, id, actor, "editor", true)
		if err != nil {
			return err
		}
		if d.Kind == "folder" || d.Rev != expected {
			return pkgerr.Conflict("预览后文档已变化，请重新核对再恢复")
		}
		historic, err := VersionContent(tx, id, version)
		if err != nil {
			return err
		}
		if err = Snapshot(tx, d, actor, "恢复前自动备份"); err != nil {
			return err
		}
		d.Rev++
		d.Epoch++
		d.UpdatedAt = time.Now().UTC()
		d.Markdown, d.YState = historic.Markdown, historic.YState
		if err = tx.Model(d).Select("rev", "epoch", "y_state", "markdown", "updated_at").UpdateColumns(d).Error; err != nil {
			return err
		}
		if err = tx.Exec("DELETE FROM dh_doc_update WHERE doc_id=?", id).Error; err != nil {
			return err
		}
		if err = tx.Exec("DELETE FROM dh_doc_presence WHERE doc_id=?", id).Error; err != nil {
			return err
		}
		restored = d
		return Snapshot(tx, d, actor, "恢复 · "+historic.Title)
	})
	return restored, err
}

package document

import (
	"context"
	"errors"
	"io"
	"path/filepath"

	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	"gorm.io/gorm"
)

func (s *Store) addDocFile(ctx context.Context, id, actor, name string, file io.Reader) (*File, error) {
	name = filepath.Base(name)
	if !validDocTitle(name) {
		return nil, pkgerr.BadRequest("无效的附件名")
	}
	db := s.data.DB(ctx)
	d, err := Read(db, id, actor, "editor", false, false)
	if err != nil {
		return nil, err
	}
	if d.Kind == "folder" {
		return nil, pkgerr.BadRequest("文件夹不能添加附件")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxSingleAssetBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxSingleAssetBytes {
		return nil, pkgerr.BadRequest("附件为空、读取失败或超过 25 MiB")
	}
	return saveDocumentAsset(db, id, actor, name, data)
}

func (s *Store) File(ctx context.Context, id, actor, fileID string) (*File, error) {
	db := s.data.DB(ctx)
	if _, err := Read(db, id, actor, "viewer", false, false); err != nil {
		return nil, err
	}
	var f File
	if err := documentFileQuery(db, id).Select(assetColumns).Where("f.id=?", fileID).Take(&f).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkgerr.NotFound("附件不存在")
		}
		return nil, err
	}
	if err := f.load(db); err != nil {
		return nil, err
	}
	return &f, nil
}

type docMember struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Source string `json:"source"`
}

func (s *Store) members(ctx context.Context, id, actor string) ([]docMember, error) {
	db := s.data.DB(ctx)
	if _, err := Read(db, id, actor, "owner", false, false); err != nil {
		return nil, err
	}
	rows := make([]docMember, 0)
	err := db.Raw(documentLineage+`SELECT m.user_id AS id,u.username AS name,m.role,m.doc_id AS source FROM lineage l JOIN dh_doc_member m ON m.doc_id=l.id JOIN sys_users u ON m.user_id='u:'||u.id ORDER BY l.depth,u.username`, id).Scan(&rows).Error
	return rows, err
}

func (s *Store) versions(ctx context.Context, id, actor string, limit, offset int) ([]docVersion, error) {
	db := s.data.DB(ctx)
	if _, err := Read(db, id, actor, "viewer", false, false); err != nil {
		return nil, err
	}
	rows := make([]docVersion, 0)
	err := db.Table("dh_doc_version").Select("id,doc_id,rev,name,title,actor_id,created_at").Where("doc_id=?", id).Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, err
}

func (s *Store) people(ctx context.Context) ([]docPerson, error) {
	return documentPeople(s.data.DB(ctx))
}

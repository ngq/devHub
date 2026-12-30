package clarify

import (
	"crypto/sha256"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	docdomain "github.com/ngq/admin-platform/internal/module/document"
	"github.com/ngq/admin-platform/internal/pkg/docstorage"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
)

// A frozen handoff is self-contained. Links to unrelated external sites remain
// links, not instructions to fetch remote content from the application server.
type frozenEditor struct {
	Title       string           `json:"title"`
	Markdown    string           `json:"markdown"`
	YState      string           `json:"y_state"`
	SHA256      string           `json:"sha256"`
	Files       []docdomain.File `json:"files"`
	FileSources []string         `json:"file_sources,omitempty"`
}

var originalPRDImage = regexp.MustCompile(`!\[[^\]\n]*\]\((/api/v1/devhub/reqs/[a-zA-Z0-9_-]+/assets/[^\s)]+)`)

func (s *docDelivery) pinAssets(snapshotID string) error {
	// Published document uploads are immutable, grant-scoped and already
	// content-addressed. Legacy PRD aliases, in contrast, can be overwritten.
	if _, err := docdomain.AssetHeaders(s.db, s.doc.ID, s.doc.Markdown); err != nil {
		return err
	}
	prefix := "/api/v1/devhub/reqs/" + s.req.ID + "/assets/"
	seen := map[string]bool{}
	for _, match := range originalPRDImage.FindAllStringSubmatch(s.doc.Markdown, -1) {
		url := match[1]
		if seen[url] || !strings.HasPrefix(url, prefix) {
			continue
		}
		seen[url] = true
		rel, err := sanitizeRelAssetPath(strings.TrimPrefix(url, prefix))
		if err != nil {
			return err
		}
		var ref reqAsset
		res := s.db.Table("dh_req_asset").Where("req_id=? AND rel_path=?", s.req.ID, rel).Limit(1).Find(&ref)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			if !imageExts[strings.ToLower(filepath.Ext(rel))] {
				return pkgerr.BadRequest("原需求图片类型不支持")
			}
			path, err := safeJoinReqAsset(filepath.Join(AssetsRootDir(), s.req.ID), rel)
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return pkgerr.Conflict("请补齐原需求图片后再冻结：" + rel)
			}
			ref.ContentType = mime.TypeByExtension(filepath.Ext(rel))
			ref.ObjectKey = fmt.Sprintf("requirements/%x", sha256.Sum256(data))
			ref.Driver, err = docstorage.Put(s.ctx, ref.ObjectKey, data, ref.ContentType)
			if err != nil {
				return pkgerr.InternalError("无法固定原需求图片")
			}
		}
		if err := s.db.Exec(`INSERT INTO dh_doc_baseline_file(snapshot_id,url,driver,object_key,content_type) VALUES(?,?,?,?,?)`, snapshotID, url, ref.Driver, ref.ObjectKey, ref.ContentType).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *docDelivery) frozenContent(snapshotID string) (*frozenEditor, error) {
	snap, err := docdomain.VersionContent(s.db, s.doc.ID, snapshotID)
	if err != nil {
		return nil, err
	}
	files, err := docdomain.Assets(s.db, s.doc.ID, snap.Markdown)
	if err != nil {
		return nil, err
	}
	var refs []struct{ URL, Driver, ObjectKey, ContentType string }
	if err := s.db.Table("dh_doc_baseline_file").Where("snapshot_id=?", snapshotID).Order("url").Find(&refs).Error; err != nil {
		return nil, err
	}
	for _, ref := range refs {
		data, err := docstorage.Read(s.ctx, ref.Driver, ref.ObjectKey)
		if err != nil {
			return nil, pkgerr.InternalError("冻结图片读取失败")
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(data))
		if ref.ObjectKey != "requirements/"+digest {
			return nil, pkgerr.InternalError("冻结图片校验失败")
		}
		files = append(files, docdomain.File{ID: ref.URL, Name: filepath.Base(ref.URL), ContentType: ref.ContentType, Size: int64(len(data)), Digest: digest, Content: data})
	}
	if err = docdomain.LoadFileSources(s.db, snap); err != nil {
		return nil, err
	}
	return &frozenEditor{Title: snap.Title, Markdown: snap.Markdown, YState: snap.YState, Files: files, FileSources: snap.FileSources, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(snap.YState)))}, nil
}

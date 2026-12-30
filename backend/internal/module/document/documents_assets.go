package document

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/ngq/admin-platform/internal/pkg/docstorage"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"gorm.io/gorm"
)

type File struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	Digest      string `json:"digest"`
	Content     []byte `json:"content,omitempty"`
	Driver      string `json:"-"`
	ObjectKey   string `json:"-"`
}

func assetDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// The file ID is not its digest: knowing bytes (or a different Record's
// file ID) is never a grant. Blobs deduplicate without sharing names or ACLs.
func saveDocumentAsset(db *gorm.DB, docID, actor, name string, data []byte) (*File, error) {
	driver, err := docstorage.Driver()
	if err != nil {
		return nil, pkgerr.InternalError(err.Error())
	}
	digest := assetDigest(data)
	file := &File{
		ID: newID("file"), Name: name, ContentType: http.DetectContentType(data), Size: int64(len(data)),
		Digest: digest, Driver: driver, ObjectKey: "documents/" + digest[:2] + "/" + digest,
	}
	var exists bool
	if err := db.Raw(`SELECT EXISTS(SELECT 1 FROM dh_doc_asset WHERE driver=? AND digest=?)`, driver, digest).Scan(&exists).Error; err != nil {
		return nil, err
	}
	// Never hold a connection or a Record lock while uploading. A concurrent
	// writer of the same digest may win the insert; both use the same key.
	if !exists {
		stored, err := docstorage.Put(db.Statement.Context, file.ObjectKey, data, file.ContentType)
		if err != nil {
			return nil, pkgerr.InternalError("文件存储失败，请检查存储配置和权限")
		}
		file.Driver = stored
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		if _, err := Read(tx, docID, actor, "editor", true, false); err != nil {
			return err
		}
		if !exists {
			if err := tx.Exec(`INSERT INTO dh_doc_asset(driver,digest,object_key,content_type,size)
				VALUES(?,?,?,?,?) ON CONFLICT(driver,digest) DO NOTHING`, file.Driver, digest, file.ObjectKey, file.ContentType, file.Size).Error; err != nil {
				return err
			}
		}
		if err := tx.Exec(`INSERT INTO dh_doc_file(id,doc_id,name,driver,digest) VALUES(?,?,?,?,?)`, file.ID, docID, name, file.Driver, digest).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO dh_doc_file_grant(doc_id,file_id) VALUES(?,?)`, docID, file.ID).Error
	})
	return file, err
}

var (
	assetMarkdown    = goldmark.New(goldmark.WithExtensions(extension.Table))
	documentFilePath = regexp.MustCompile(`^/docs/([A-Za-z0-9_-]+)/files/([A-Za-z0-9_-]+)$`)
)

// Parse destinations, not substrings: code examples, ordinary text and remote
// URLs containing the same path must not publish or grant access to an upload.
func documentFileIDs(markdown string) []string {
	if !strings.Contains(markdown, "/files/") {
		return nil
	}
	root := assetMarkdown.Parser().Parse(text.NewReader([]byte(markdown)))
	ids := make([]string, 0)
	seen := make(map[string]bool)
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var dest []byte
		switch v := n.(type) {
		case *ast.Image:
			dest = v.Destination
		case *ast.Link:
			dest = v.Destination
		default:
			return ast.WalkContinue, nil
		}
		if path := documentFilePath.FindSubmatch(dest); path != nil && !seen[string(path[2])] {
			id := string(path[2])
			seen[id] = true
			ids = append(ids, id)
		}
		return ast.WalkContinue, nil
	})
	return ids
}

// Only the Markdown projection is rebased. The copied Yjs bytes may retain
// older origins; the editor resolves those by immutable granted file IDs.
func rebaseDocumentFiles(markdown, dstID, srcID string) string {
	prefix := "/docs/" + srcID + "/files/"
	if !strings.Contains(markdown, prefix) {
		return markdown
	}
	source := []byte(markdown)
	root := assetMarkdown.Parser().Parse(text.NewReader(source))
	var offsets []int
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var dest []byte
		switch v := n.(type) {
		case *ast.Image:
			if v.Reference == nil {
				dest = v.Destination
			}
		case *ast.Link:
			if v.Reference == nil {
				dest = v.Destination
			}
		case *ast.LinkReferenceDefinition:
			dest = v.Destination
		}
		if bytes.HasPrefix(dest, []byte(prefix)) && documentFilePath.Match(dest) {
			// Goldmark destinations are slices of the source line. Match the
			// exact span even if the label or alt text contains the same URL.
			for start := n.Pos(); start >= 0; {
				i := bytes.Index(source[start:], dest)
				if i < 0 {
					break
				}
				start += i
				if &source[start] == &dest[0] {
					offsets = append(offsets, start+len("/docs/"))
					break
				}
				start += len(dest)
			}
		}
		return ast.WalkContinue, nil
	})
	if len(offsets) == 0 {
		return markdown
	}
	sort.Ints(offsets)
	var out strings.Builder
	out.Grow(len(markdown))
	last := 0
	for _, pos := range offsets {
		out.WriteString(markdown[last:pos])
		out.WriteString(dstID)
		last = pos + len(srcID)
	}
	out.WriteString(markdown[last:])
	return out.String()
}

func copyDocumentFiles(tx *gorm.DB, src, dst string) error {
	var markdown string
	if err := tx.Table("dh_document").Select("markdown").Where("id=?", dst).Scan(&markdown).Error; err != nil {
		return err
	}
	ids := documentFileIDs(markdown)
	if len(ids) == 0 {
		return nil
	}
	return tx.Exec(`INSERT INTO dh_doc_file_grant(doc_id,file_id)
		SELECT ?,file_id FROM dh_doc_file_grant WHERE doc_id=? AND file_id IN ?`, dst, src, ids).Error
}

func LoadFileSources(db *gorm.DB, d *Record) error {
	return db.Table("dh_doc_file_grant g").Joins("JOIN dh_doc_file f ON f.id=g.file_id").
		Where("g.doc_id=? AND f.doc_id<>g.doc_id", d.ID).Order("g.file_id").Pluck("g.file_id", &d.FileSources).Error
}

func documentFileQuery(db *gorm.DB, docID string) *gorm.DB {
	return db.Table("dh_doc_file_grant g").Joins("JOIN dh_doc_file f ON f.id=g.file_id").
		Joins("JOIN dh_doc_asset a ON a.driver=f.driver AND a.digest=f.digest").Where("g.doc_id=?", docID)
}

const assetColumns = `f.id,f.name,a.driver,a.digest,a.object_key,a.content_type,a.size`

func AssetHeaders(db *gorm.DB, docID, markdown string) ([]File, error) {
	ids := documentFileIDs(markdown)
	files := []File{}
	if len(ids) == 0 {
		return files, nil
	}
	err := documentFileQuery(db, docID).Select(assetColumns).Where("f.id IN ?", ids).Order("f.id").Scan(&files).Error
	return files, err
}

func (file *File) load(db *gorm.DB) error {
	var err error
	if file.Driver == "postgres" {
		err = db.Table("dh_doc_asset").Select("content").Where("driver=? AND digest=?", file.Driver, file.Digest).Row().Scan(&file.Content)
	} else {
		file.Content, err = docstorage.Read(db.Statement.Context, file.Driver, file.ObjectKey)
	}
	if err != nil || int64(len(file.Content)) != file.Size || assetDigest(file.Content) != file.Digest {
		return pkgerr.InternalError("文档资源读取或完整性校验失败")
	}
	if file.Driver == "postgres" {
		file.ContentType = http.DetectContentType(file.Content)
	}
	return nil
}

// The caller must authorize the owning Record/version, not the current
// Record of an arbitrary user-provided path. Grants are append-only.
func Assets(db *gorm.DB, docID, markdown string) ([]File, error) {
	files, err := AssetHeaders(db, docID, markdown)
	if err != nil {
		return nil, err
	}
	loaded := make(map[string][]byte)
	for i := range files {
		f := &files[i]
		if data, ok := loaded[f.Digest]; ok {
			f.Content = data
			f.ContentType = http.DetectContentType(data)
			continue
		}
		if err := f.load(db); err != nil {
			return nil, err
		}
		loaded[f.Digest] = f.Content
	}
	return files, nil
}

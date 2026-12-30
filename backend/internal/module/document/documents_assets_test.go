package document

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"
)

func initFileTables(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, sql := range []string{
		`CREATE TABLE dh_doc_asset(driver TEXT,digest TEXT,object_key TEXT,content_type TEXT,size BIGINT,content BLOB,PRIMARY KEY(driver,digest))`,
		`CREATE TABLE dh_doc_file(id TEXT PRIMARY KEY,doc_id TEXT,name TEXT,driver TEXT,digest TEXT)`,
		`CREATE TABLE dh_doc_file_grant(doc_id TEXT,file_id TEXT,PRIMARY KEY(doc_id,file_id))`,
	} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func TestAssetDestinationsDoNotIncludeExamplesOrRemoteURLs(t *testing.T) {
	const md = "`![不要复制](/docs/src/files/example)`\n\n" +
		"![标注图片](/docs/src/files/img)\n\n[附件](</docs/src/files/att> \"归档\")\n\n" +
		"| 规则 |\n| --- |\n| ![复用](/docs/src/files/img) |\n\n" +
		"[设计图][p]\n\n[p]: /docs/src/files/diagram\n\n" +
		"![外部](https://example.com/docs/src/files/remote)\n\n" +
		"```\n![代码](/docs/src/files/code)\n```\n"
	if got := documentFileIDs(md); !slices.Equal(got, []string{"img", "att", "diagram"}) {
		t.Fatalf("unexpected handoff references: %v", got)
	}
	want := strings.NewReplacer("src/files/img", "copy/files/img", "src/files/att", "copy/files/att", "src/files/diagram", "copy/files/diagram").Replace(md)
	if got := rebaseDocumentFiles(md, "copy", "src"); got != want {
		t.Fatalf("wrong copy projection:\n%s", got)
	}
}

func TestDocumentFileCopyAndImmutableHandoff(t *testing.T) {
	for _, key := range []string{"REGION", "BUCKET", "ACCESS_KEY_ID", "ACCESS_KEY_SECRET", "ENDPOINT", "SECURITY_TOKEN"} {
		t.Setenv("DEVHUB_OSS_"+key, "")
	}
	dir := t.TempDir()
	t.Setenv("DEVHUB_DOC_ASSETS_DIR", dir)
	s, src := docFixture(t)
	ctx := context.Background()
	db := s.data.DB(ctx)
	owner, reader := src.OwnerID, "u:2"
	if err := db.Exec(`INSERT INTO dh_doc_member(doc_id,user_id,role) VALUES(?,?,?)`, src.ID, reader, "viewer").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.addDocFile(ctx, src.ID, reader, "bad.txt", strings.NewReader("blocked")); err == nil {
		t.Fatal("a viewer uploaded a file")
	}
	image := []byte("\x89PNG\r\n\x1a\n\x00\x12")
	first, err := s.addDocFile(ctx, src.ID, owner, "图.png", bytes.NewReader(image))
	if err != nil {
		t.Fatal(err)
	}
	unused, err := s.addDocFile(ctx, src.ID, owner, "草稿.png", bytes.NewReader(image))
	if err != nil {
		t.Fatal(err)
	}
	var blobs, embedded int64
	if err := db.Table("dh_doc_asset").Count(&blobs).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Table("dh_doc_asset").Where("content IS NOT NULL").Count(&embedded).Error; err != nil {
		t.Fatal(err)
	}
	if first.ID == unused.ID || blobs != 1 || embedded != 0 || first.ContentType != "image/png" {
		t.Fatalf("expected two immutable file IDs over one external PNG: %+v %+v", first, unused)
	}
	// Simulate a pre-migration attachment with bytes retained in PostgreSQL.
	legacy := []byte{0, 255, 1}
	if err := db.Exec(`INSERT INTO dh_doc_asset(driver,digest,content_type,size,content) VALUES('postgres',?,'application/octet-stream',?,?)`, assetDigest(legacy), len(legacy), legacy).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO dh_doc_file VALUES('file_old',?,'旧版附件','postgres',?)`, src.ID, assetDigest(legacy)).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO dh_doc_file_grant VALUES(?,'file_old')`, src.ID).Error; err != nil {
		t.Fatal(err)
	}
	md := fmt.Sprintf("**图片标注**\n\n![底图](/docs/%s/files/%s)\n\n[附件](/docs/%s/files/file_old)", src.ID, first.ID, src.ID)
	if err := db.Exec(`UPDATE dh_document SET markdown=?,y_state='AAA=',kind='template' WHERE id=?`, md, src.ID).Error; err != nil {
		t.Fatal(err)
	}
	copy, err := s.createDocument(ctx, reader, newDocument{WorkspaceID: src.WorkspaceID, Kind: "doc", Title: "副本", CopyID: src.ID})
	if err != nil {
		t.Fatal(err)
	}
	if copy.YState != "AAA=" || copy.Markdown != strings.ReplaceAll(md, src.ID, copy.ID) || !slices.Contains(copy.FileSources, first.ID) {
		t.Fatalf("bad projection or Yjs copy: %+v", copy)
	}
	if err := db.Exec(`UPDATE dh_document SET trashed=true WHERE id=?`, src.ID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.File(ctx, src.ID, reader, first.ID); err == nil {
		t.Fatal("trashed source remained readable")
	}
	for _, denied := range [][2]string{{owner, first.ID}, {reader, unused.ID}} {
		if _, err := s.File(ctx, copy.ID, denied[0], denied[1]); err == nil {
			t.Fatalf("shared ungranted bytes with %v", denied)
		}
	}
	for id, want := range map[string][]byte{first.ID: image, "file_old": legacy} {
		f, err := s.File(ctx, copy.ID, reader, id)
		if err != nil || !bytes.Equal(f.Content, want) {
			t.Fatalf("copy read failed for %s: %+v, %v", id, f, err)
		}
	}
	if _, err := s.addDocFile(ctx, copy.ID, reader, "图.png", strings.NewReader("new bytes")); err != nil {
		t.Fatal(err)
	}
	files, err := Assets(db, copy.ID, md)
	if err != nil || len(files) != 2 {
		t.Fatalf("handoff: %+v, %v", files, err)
	}
	for _, f := range files {
		if !bytes.Equal(f.Content, image) && !bytes.Equal(f.Content, legacy) {
			t.Fatalf("current upload leaked into frozen handoff: %s", f.ID)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, first.ObjectKey), bytes.Repeat([]byte{'x'}, len(image)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Assets(db, copy.ID, md); err == nil {
		t.Fatal("handoff silently accepted modified object bytes")
	}
}

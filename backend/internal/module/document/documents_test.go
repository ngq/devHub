package document

import (
	"context"
	"encoding/base64"
	"fmt"
	"github.com/glebarez/sqlite"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"github.com/reearth/ygo/crdt"
	"gorm.io/gorm"
	"testing"
	"time"

	"github.com/ngq/admin-platform/internal/model"
)

func docFixture(t *testing.T) (*Store, *Record) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	store := NewHandler(datainfra.NewData(db)).store
	initFileTables(t, db)
	if err := db.AutoMigrate(&Record{}, &model.Workspace{}); err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		`CREATE TABLE dh_doc_member(doc_id TEXT,user_id TEXT,role TEXT, PRIMARY KEY(doc_id,user_id))`,
		`CREATE TABLE dh_doc_version(id TEXT PRIMARY KEY,doc_id TEXT,rev INTEGER,name TEXT,title TEXT,markdown TEXT,y_state TEXT,actor_id TEXT,created_at DATETIME,epoch INTEGER,automatic BOOLEAN)`,
		`CREATE TABLE dh_doc_update(doc_id TEXT,rev INTEGER,fingerprint TEXT,delta TEXT,patch TEXT,PRIMARY KEY(doc_id,rev))`,
		`CREATE TABLE dh_doc_presence(doc_id TEXT,user_id TEXT,client TEXT,awareness TEXT,updated_at DATETIME,PRIMARY KEY(doc_id,user_id,client))`,
		`CREATE TABLE dh_doc_preference(doc_id TEXT,user_id TEXT,favorite BOOLEAN DEFAULT false,visited_at DATETIME,PRIMARY KEY(doc_id,user_id))`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&model.Workspace{ID: "space", Name: "研发"}).Error; err != nil {
		t.Fatal(err)
	}
	root, err := store.createDocument(context.Background(), "u:1", newDocument{WorkspaceID: "space", Kind: "doc", Title: "退款审批"})
	if err != nil {
		t.Fatal(err)
	}
	return store, root
}

func TestDocumentInheritedPermissionsAndMoves(t *testing.T) {
	s, root := docFixture(t)
	ctx := context.Background()
	db := s.data.DB(ctx)
	child, err := s.createDocument(ctx, root.OwnerID, newDocument{WorkspaceID: "space", Kind: "doc", ParentID: root.ID, Title: "退款时限"})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Exec(`INSERT INTO dh_doc_member VALUES(?,?,?)`, root.ID, "u:2", "editor").Error; err != nil {
		t.Fatal(err)
	}
	list, err := s.listDocuments(ctx, "u:2", "space", documentListParams{})
	if err != nil || len(list.Items) != 2 {
		t.Fatalf("shared tree not visible: %v %v", list, err)
	}
	if _, err = Load(db, child.ID, "u:2", "editor", false); err != nil {
		t.Fatal(err)
	}
	if err = db.Exec(`INSERT INTO dh_doc_member VALUES(?,?,?)`, child.ID, "u:2", "viewer").Error; err != nil {
		t.Fatal(err)
	}
	if _, err = Load(db, child.ID, "u:2", "editor", false); err == nil {
		t.Fatal("explicit viewer inherited edit rights")
	}
	if err = s.updateDocument(ctx, root.ID, root.OwnerID, docAction{Action: "move", Value: child.ID}); err == nil {
		t.Fatal("parent moved into descendant")
	}
	if err = s.updateDocument(ctx, root.ID, root.OwnerID, docAction{Action: "trash"}); err == nil {
		t.Fatal("nonempty Record was trashed")
	}
	if err = s.updateDocument(ctx, child.ID, root.OwnerID, docAction{Action: "share", UserID: "u:2"}); err != nil {
		t.Fatal(err)
	}
	if err = s.updateDocument(ctx, child.ID, root.OwnerID, docAction{Action: "move"}); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(db, child.ID, "u:2", "viewer", false); err == nil {
		t.Fatal("access survived move out of shared tree")
	}
	if err = s.updateDocument(ctx, root.ID, root.OwnerID, docAction{Action: "trash"}); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(db, root.ID, "u:2", "viewer", false); err == nil {
		t.Fatal("trashed Record leaked to former collaborator")
	}
	if err = s.updateDocument(ctx, root.ID, "u:2", docAction{Action: "restore"}); err == nil {
		t.Fatal("editor restored someone else's Record")
	}
}

func TestDocumentCASRetryAndHistory(t *testing.T) {
	s, d := docFixture(t)
	ctx := context.Background()
	first, second := "审批通过", "复核：审批通过"
	client := crdt.New()
	text := client.GetText("default")
	appendText := func(value string) string {
		sv := client.StateVector()
		client.Transact(func(tx *crdt.Transaction) { text.Insert(tx, 0, value, nil) })
		return base64.StdEncoding.EncodeToString(crdt.EncodeStateAsUpdateV1(client, sv))
	}
	sync := func(in docSyncInput) *docSyncResult {
		t.Helper()
		out, err := s.syncDocument(ctx, d.ID, d.OwnerID, in)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	a := docSyncInput{Client: "a", Delta: appendText(first), Patch: &markdownPatch{Text: first}, Awareness: "AQI="}
	if out := sync(a); !out.Saved || out.Rev != 1 || out.Head != nil {
		t.Fatalf("expected metadata-only ack: %+v", out)
	}
	if out := sync(a); !out.Saved || out.Rev != 1 {
		t.Fatal("replayed a committed splice")
	}
	b := docSyncInput{Client: "b", Delta: appendText("复核："), Patch: &markdownPatch{Suffix: 4, Text: "复核："}}
	if out := sync(b); out.Saved || len(out.Updates) != 1 || out.Updates[0].Patch.Text != first || len(out.Peers) != 1 || out.Peers[0] != a.Awareness {
		t.Fatalf("stale writer did not receive catch-up delta: %+v", out)
	}
	b.Rev = 1
	if out := sync(b); !out.Saved || out.Rev != 2 {
		t.Fatal("new revision not saved")
	}
	latest, err := s.getDocument(ctx, d.ID, d.OwnerID, "")
	if err != nil || latest.Markdown != second {
		t.Fatalf("merged projection: %+v %v", latest, err)
	}
	encoded, err := base64.StdEncoding.DecodeString(latest.YState)
	replica := crdt.New()
	body := replica.GetText("default")
	if err != nil || crdt.ApplyUpdateV1(replica, encoded, nil) != nil || body.ToString() != second {
		t.Fatal("a fresh client cannot read the merged Record")
	}
	if err := s.nameVersion(ctx, d.ID, d.OwnerID, "落后版本", 1); err == nil {
		t.Fatal("named stale version")
	}
	versions, err := s.versions(ctx, d.ID, d.OwnerID, 40, 0)
	if err != nil || len(versions) != 1 {
		t.Fatalf("checkpoint count: %v %v", versions, err)
	}
	v, err := s.getDocument(ctx, d.ID, d.OwnerID, versions[0].ID)
	if err != nil || v.ID != d.ID || v.Markdown != first || v.YState == "" || v.Rev != 1 {
		t.Fatalf("history mutated: %+v %v", v, err)
	}
	if _, err = s.syncDocument(ctx, d.ID, "u:2", b); err == nil {
		t.Fatal("unauthorized retry leaked content")
	}
	if _, err = s.restoreVersion(ctx, d.ID, d.OwnerID, versions[0].ID, 1); err == nil {
		t.Fatal("stale preview overwrote another edit")
	}
	restored, err := s.restoreVersion(ctx, d.ID, d.OwnerID, versions[0].ID, 2)
	if err != nil || restored.Epoch != 1 || restored.Rev != 3 || restored.Markdown != first {
		t.Fatalf("restore not committed: %+v %v", restored, err)
	}
	b.Rev = 3
	if out := sync(b); out.Saved || out.Head == nil || out.Head.Markdown != first || len(out.Updates) != 0 {
		t.Fatalf("old collaboration timeline crossed restore boundary: %+v", out)
	}
	backups, err := s.versions(ctx, d.ID, d.OwnerID, 1, 1)
	if err != nil || len(backups) != 1 || backups[0].Rev != 2 {
		t.Fatalf("missing restore backup: %+v %v", backups, err)
	}
}

func TestDocumentCheckpointRetentionDoesNotDropNamedVersions(t *testing.T) {
	s, d := docFixture(t)
	db := s.data.DB(context.Background())
	for i := range retainedCheckpoints + 2 {
		d.Rev = i
		if _, err := saveSnapshot(db, d, d.OwnerID, fmt.Sprint(i), true); err != nil {
			t.Fatal(err)
		}
	}
	if err := Snapshot(db, d, d.OwnerID, "自动保存"); err != nil {
		t.Fatal(err)
	}
	d.Rev++
	d.UpdatedAt = d.UpdatedAt.Add(10 * time.Minute)
	if err := checkpointDocument(db, d, d.OwnerID); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Table("dh_doc_version").Where("automatic").Count(&count).Error; err != nil || count != retainedCheckpoints {
		t.Fatalf("wrong retention %d %v", count, err)
	}
	if err := db.Table("dh_doc_version").Where("NOT automatic").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("named version lost %d %v", count, err)
	}
}

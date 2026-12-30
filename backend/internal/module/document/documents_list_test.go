package document

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestDocumentDirectorySharedRootsAndChildren(t *testing.T) {
	s, root := docFixture(t)
	ctx := context.Background()
	db := s.data.DB(ctx)
	shared := Record{ID: "shared", WorkspaceID: "space", OwnerID: root.OwnerID, Kind: "folder", Title: "可见", ParentID: &root.ID}
	child := Record{ID: "child", WorkspaceID: "space", OwnerID: root.OwnerID, Kind: "doc", Title: "仅查看", ParentID: &shared.ID}
	grandchild := Record{ID: "grandchild", WorkspaceID: "space", OwnerID: root.OwnerID, Kind: "doc", Title: "继承查看", ParentID: &child.ID}
	if err := db.Create(&[]Record{shared, child, grandchild}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO dh_doc_member VALUES(?, 'u:2','editor'), (?, 'u:2','viewer')`, shared.ID, child.ID).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		parent, id, role string
		branch           bool
	}{
		{"", shared.ID, "editor", true},
		{shared.ID, child.ID, "viewer", true},
		{child.ID, grandchild.ID, "viewer", false},
	} {
		page, err := s.listDocuments(ctx, "u:2", "space", documentListParams{View: "tree", ParentID: tc.parent, Limit: 1})
		if err != nil || len(page.Items) != 1 || page.More {
			t.Fatalf("children of %q: %+v %v", tc.parent, page, err)
		}
		row := page.Items[0]
		if row.ID != tc.id || row.Role != tc.role || row.HasChildren != tc.branch ||
			(tc.parent == "" && row.ParentID != nil) || (tc.parent != "" && (row.ParentID == nil || *row.ParentID != tc.parent)) {
			t.Fatalf("wrong visibility below %q: %+v", tc.parent, row)
		}
	}
	if page, err := s.listDocuments(ctx, "u:2", "space", documentListParams{View: "tree", ParentID: root.ID}); err != nil || len(page.Items) != 0 {
		t.Fatalf("inaccessible directory leaked children: %+v %v", page, err)
	}
	if page, err := s.listDocuments(ctx, "u:2", "space", documentListParams{Query: "查看"}); err != nil || len(page.Items) != 2 || page.Items[0].Role != "viewer" || page.Items[1].Role != "viewer" {
		t.Fatalf("flat search lost nearest grant: %+v %v", page, err)
	}
}

func TestDocumentChildPageBoundedByDefault(t *testing.T) {
	s, root := docFixture(t)
	ctx := context.Background()
	rows := make([]Record, 41)
	for i := range rows {
		rows[i] = Record{ID: fmt.Sprintf("child-%02d", i), ParentID: &root.ID, WorkspaceID: "space", OwnerID: root.OwnerID, Kind: "doc", Title: "子文档", UpdatedAt: root.UpdatedAt}
	}
	if err := s.data.DB(ctx).Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	params := documentListParams{View: "tree", ParentID: root.ID}
	first, err := s.listDocuments(ctx, root.OwnerID, "space", params)
	if err != nil || !first.More || len(first.Items) != 40 || first.Items[39].ID != "child-39" {
		t.Fatalf("first child page: %d items, more=%t, err=%v", len(first.Items), first.More, err)
	}
	params.Offset = len(first.Items)
	last, err := s.listDocuments(ctx, root.OwnerID, "space", params)
	if err != nil || last.More || len(last.Items) != 1 || last.Items[0].ID != "child-40" {
		t.Fatalf("last child page: %+v %v", last, err)
	}
}

func TestDocumentSearchLiteralPagingAndViews(t *testing.T) {
	s, root := docFixture(t)
	ctx := context.Background()
	db := s.data.DB(ctx)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	req := "req_1"
	rows := []Record{
		{ID: "a-private", WorkspaceID: "space", OwnerID: "u:2", Kind: "doc", Title: "隐藏费用%_!", ReqID: &req},
		{ID: "b", WorkspaceID: "space", OwnerID: root.OwnerID, Kind: "doc", Title: "费用%_!", ReqID: &req, UpdatedAt: now},
		{ID: "c", WorkspaceID: "space", OwnerID: root.OwnerID, Kind: "template", Title: "说明", Markdown: `# 费用%_! A\B [引用](/docs/doc_1)`, UpdatedAt: now},
		{ID: "d", WorkspaceID: "space", OwnerID: root.OwnerID, Kind: "doc", Title: "费用XX!", Markdown: "[引用](/docs/docX1)"},
		{ID: "e", WorkspaceID: "space", OwnerID: root.OwnerID, Kind: "doc", Title: "旧费用%_!", Trashed: true},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO dh_doc_preference VALUES ('b',?,true,?), ('c',?,false,?), ('a-private',?,true,?)`, root.OwnerID, now, root.OwnerID, now.Add(time.Hour), root.OwnerID, now.Add(2*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		params documentListParams
		id     string
		more   bool
	}{
		{documentListParams{Query: "费用%_!", Limit: 1}, "b", true},
		{documentListParams{Query: "费用%_!", Limit: 1, Offset: 1}, "c", false},
		{documentListParams{Query: `a\b`}, "c", false},
		{documentListParams{Backlink: "doc_1"}, "c", false},
		{documentListParams{ReqID: req, Limit: 1}, "b", false},
		{documentListParams{View: "recent", Limit: 1}, "c", true},
		{documentListParams{View: "recent", Limit: 1, Offset: 1}, "b", false},
		{documentListParams{View: "star"}, "b", false},
		{documentListParams{View: "trash"}, "e", false},
		{documentListParams{Kind: "template"}, "c", false},
		{documentListParams{Kind: "parent", Owned: true, Query: "%_"}, "b", false},
	} {
		page, err := s.listDocuments(ctx, root.OwnerID, "space", tc.params)
		if err != nil || len(page.Items) != 1 || page.Items[0].ID != tc.id || page.More != tc.more {
			t.Fatalf("params %+v: %+v %v", tc.params, page, err)
		}
	}
	for _, params := range []documentListParams{{Limit: 101}, {Limit: -1}, {Offset: -1}} {
		if _, err := s.listDocuments(ctx, root.OwnerID, "space", params); err == nil {
			t.Fatalf("invalid page accepted: %+v", params)
		}
	}
}

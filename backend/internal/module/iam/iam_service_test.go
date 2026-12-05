package iam

import (
	"context"
	"testing"
)

type stubParamReader map[string]string

func (s stubParamReader) GetValueByKey(_ context.Context, key string) (string, error) {
	return s[key], nil
}

func TestValidatePasswordComplexity(t *testing.T) {
	ctx := context.Background()
	reader := stubParamReader{"password_min_length": "8"}

	if err := validatePasswordComplexity(ctx, reader, "abc123"); err == nil {
		t.Fatal("expected error for password shorter than 8")
	}
	if err := validatePasswordComplexity(ctx, reader, "abcdefgh"); err == nil {
		t.Fatal("expected error for password without digits")
	}
	if err := validatePasswordComplexity(ctx, reader, "12345678"); err == nil {
		t.Fatal("expected error for password without letters")
	}
	if err := validatePasswordComplexity(ctx, reader, "admin1234"); err != nil {
		t.Fatalf("expected valid password, got %v", err)
	}
}

func TestWidestDataScope(t *testing.T) {
	if got := widestDataScope(nil); got != DataScopeSelf {
		t.Fatalf("expected DataScopeSelf for empty roles, got %d", got)
	}
	if got := widestDataScope([]*Role{{DataScope: DataScopeSelf}, {DataScope: DataScopeDept}}); got != DataScopeDept {
		t.Fatalf("expected DataScopeDept, got %d", got)
	}
	if got := widestDataScope([]*Role{{DataScope: DataScopeDept}, {DataScope: DataScopeDeptSub}}); got != DataScopeDeptSub {
		t.Fatalf("expected DataScopeDeptSub, got %d", got)
	}
	if got := widestDataScope([]*Role{{DataScope: DataScopeDeptSub}, {DataScope: DataScopeAll}}); got != DataScopeAll {
		t.Fatalf("expected DataScopeAll, got %d", got)
	}
}

func TestBuildTrees(t *testing.T) {
	depts := buildDepartmentTree([]*Department{
		{ID: 1, ParentID: 0, Name: "总部"},
		{ID: 2, ParentID: 1, Name: "研发部"},
	})
	if len(depts) != 1 || len(depts[0].Children) != 1 || depts[0].Children[0].ID != 2 {
		t.Fatalf("unexpected department tree: %+v", depts)
	}

	menus := buildUserMenuTree([]*Menu{
		{ID: 1, ParentID: 0, Name: "系统管理"},
		{ID: 2, ParentID: 1, Name: "用户管理"},
	})
	if len(menus) != 1 || len(menus[0].Children) != 1 || menus[0].Children[0].ID != 2 {
		t.Fatalf("unexpected menu tree: %+v", menus)
	}
}

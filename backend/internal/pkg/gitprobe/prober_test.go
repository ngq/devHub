package gitprobe

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=DevHub",
		"GIT_AUTHOR_EMAIL=devhub@example.com",
		"GIT_COMMITTER_NAME=DevHub",
		"GIT_COMMITTER_EMAIL=devhub@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return string(out)
}

func TestProber_WhitelistAndPathGuards(t *testing.T) {
	dir := t.TempDir()
	p := NewProber(dir)
	ctx := context.Background()

	if _, err := p.run(ctx, DefaultTimeout, "push"); !errors.Is(err, ErrCommandNotAllowed) {
		t.Fatalf("expected ErrCommandNotAllowed for push, got %v", err)
	}
	if _, err := p.run(ctx, DefaultTimeout, "commit", "-m", "x"); !errors.Is(err, ErrCommandNotAllowed) {
		t.Fatalf("expected ErrCommandNotAllowed for commit, got %v", err)
	}
	if _, err := p.ReadFile(ctx, "HEAD", "../etc/passwd"); !errors.Is(err, ErrPathOutsideRepo) {
		t.Fatalf("expected ErrPathOutsideRepo, got %v", err)
	}
}

func TestProber_AndGoASTSymbolDriftPrecision(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.name", "DevHub")
	runGit(t, dir, "config", "user.email", "devhub@example.com")

	goFile := filepath.Join(dir, "export.go")
	v1 := `package order

type ExportQuery struct {
	Status []string
}

func AllowedStatuses() []string {
	return []string{"paid", "completed"}
}
`
	if err := os.WriteFile(goFile, []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "export.go")
	runGit(t, dir, "commit", "-m", "v1")

	p := NewProber(dir)
	ctx := context.Background()
	sha1, err := p.Head(ctx)
	if err != nil {
		t.Fatalf("Head v1: %v", err)
	}

	// v2: 文件顶部加注释导致行号下移，但 AllowedStatuses 函数体未变
	v2 := "// unrelated comment line 1\n// unrelated comment line 2\n" + v1
	if err := os.WriteFile(goFile, []byte(v2), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "export.go")
	runGit(t, dir, "commit", "-m", "v2 comment only")
	sha2, err := p.Head(ctx)
	if err != nil {
		t.Fatalf("Head v2: %v", err)
	}

	// v3: 修改 AllowedStatuses 返回值
	v3 := `package order

type ExportQuery struct {
	Status []string
}

func AllowedStatuses() []string {
	return []string{"paid", "completed", "refunded"}
}
`
	if err := os.WriteFile(goFile, []byte(v3), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "export.go")
	runGit(t, dir, "commit", "-m", "v3 add refunded")
	sha3, err := p.Head(ctx)
	if err != nil {
		t.Fatalf("Head v3: %v", err)
	}

	// 1. file 级 diff 命中
	changed, err := p.DiffFiles(ctx, sha1, sha2)
	if err != nil || len(changed) != 1 || changed[0] != "export.go" {
		t.Fatalf("expected export.go in diff, got %v (err=%v)", changed, err)
	}

	// 2. symbol 级：v1 -> v2 行号变化但证据哈希不变（不误报！）
	src1, err := p.ReadFile(ctx, sha1, "export.go")
	if err != nil {
		t.Fatal(err)
	}
	src2, err := p.ReadFile(ctx, sha2, "export.go")
	if err != nil {
		t.Fatal(err)
	}
	src3, err := p.ReadFile(ctx, sha3, "export.go")
	if err != nil {
		t.Fatal(err)
	}

	sym1, ok := ExtractSymbol("export.go", src1, "AllowedStatuses")
	if !ok {
		t.Fatal("failed to extract AllowedStatuses from v1")
	}
	sym2, ok := ExtractSymbol("export.go", src2, "AllowedStatuses")
	if !ok {
		t.Fatal("failed to extract AllowedStatuses from v2")
	}
	sym3, ok := ExtractSymbol("export.go", src3, "AllowedStatuses")
	if !ok {
		t.Fatal("failed to extract AllowedStatuses from v3")
	}

	if sym1.LineStart == sym2.LineStart {
		t.Fatalf("expected line number shift between v1 (%d) and v2 (%d)", sym1.LineStart, sym2.LineStart)
	}
	if sym1.EvidenceHash != sym2.EvidenceHash {
		t.Fatalf("expected identical evidence hash when only comments shift line numbers: %s != %s", sym1.EvidenceHash, sym2.EvidenceHash)
	}
	if sym1.EvidenceHash == sym3.EvidenceHash {
		t.Fatalf("expected different evidence hash when function body changes")
	}

	// 3. 验证结构体字段提取 ExportQuery.Status
	fieldSym, ok := ExtractSymbol("export.go", src1, "ExportQuery.Status")
	if !ok || fieldSym.Kind != "field" {
		t.Fatalf("expected field symbol ExportQuery.Status, got %+v (ok=%v)", fieldSym, ok)
	}
}

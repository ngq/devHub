package module_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const modulePrefix = "github.com/ngq/admin-platform/"

func backendRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	// 当前文件位于 backend/internal/module/arch_guard_test.go
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func walkGoFiles(t *testing.T, root string, includeTests bool, fn func(relPath string, fset *token.FileSet, file *ast.File)) {
	t.Helper()
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return
	}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		if !includeTests && strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		parsed, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			t.Fatalf("parse %s: %v", path, parseErr)
		}
		rel, _ := filepath.Rel(backendRoot(t), path)
		fn(filepath.ToSlash(rel), fset, parsed)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
}

// 1. 禁止重建历史遗留横向分层目录
func TestArchGuard_NoLegacyDirs(t *testing.T) {
	root := backendRoot(t)
	legacyDirs := []string{
		"app",
		"internal/biz",
		"internal/data",
		"internal/store",
		"internal/service",
		"internal/handler",
		"internal/domain",
	}
	for _, rel := range legacyDirs {
		target := filepath.Join(root, filepath.FromSlash(rel))
		if info, err := os.Stat(target); err == nil && info.IsDir() {
			t.Errorf("legacy directory must not exist: %s", rel)
		}
	}
}

// 2. 禁止 internal/ 非测试代码调用 AutoMigrate
func TestArchGuard_InternalAvoidsRuntimeAutoMigrate(t *testing.T) {
	root := filepath.Join(backendRoot(t), "internal")
	walkGoFiles(t, root, false, func(relPath string, _ *token.FileSet, file *ast.File) {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if ok && sel.Sel.Name == "AutoMigrate" {
				t.Errorf("%s calls AutoMigrate in runtime code; use goose SQL migrations instead", relPath)
			}
			return true
		})
	})
}

// 3. 禁止 internal/ 非测试代码反向导入 cmd/...
func TestArchGuard_InternalAvoidsCmdImports(t *testing.T) {
	root := filepath.Join(backendRoot(t), "internal")
	walkGoFiles(t, root, false, func(relPath string, _ *token.FileSet, file *ast.File) {
		for _, imp := range file.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if strings.HasPrefix(p, modulePrefix+"cmd/") || p == modulePrefix+"cmd" {
				t.Errorf("%s must not import cmd package %q", relPath, p)
			}
		}
	})
}

// 4. 禁止基础层 internal/{pkg,middleware,model} 向上导入 internal/module 或 internal/router
func TestArchGuard_FoundationNoUpwardImports(t *testing.T) {
	base := backendRoot(t)
	foundations := []string{
		filepath.Join(base, "internal", "pkg"),
		filepath.Join(base, "internal", "middleware"),
		filepath.Join(base, "internal", "model"),
	}
	for _, dir := range foundations {
		walkGoFiles(t, dir, false, func(relPath string, _ *token.FileSet, file *ast.File) {
			for _, imp := range file.Imports {
				p := strings.Trim(imp.Path.Value, `"`)
				if strings.HasPrefix(p, modulePrefix+"internal/module") || strings.HasPrefix(p, modulePrefix+"internal/router") {
					t.Errorf("foundation file %s must not upward-import %q", relPath, p)
				}
			}
		})
	}
}

// 5. 禁止 Handler/Controller 直接调用 ctx.JSON / c.JSON
func TestArchGuard_HandlersAvoidRawJSON(t *testing.T) {
	root := filepath.Join(backendRoot(t), "internal", "module")
	walkGoFiles(t, root, false, func(relPath string, _ *token.FileSet, file *ast.File) {
		baseName := strings.ToLower(filepath.Base(relPath))
		if !strings.Contains(baseName, "handler") && !strings.Contains(baseName, "controller") {
			return
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "JSON" {
				return true
			}
			if ident, ok := sel.X.(*ast.Ident); ok && (ident.Name == "ctx" || ident.Name == "c") {
				t.Errorf("%s calls %s.JSON directly; use httpx.Success / httpx.Error instead", relPath, ident.Name)
			}
			return true
		})
	})
}

// 6. 禁止 Handler/Controller 导入 gorm.io/gorm 及子包
func TestArchGuard_HandlersAvoidGorm(t *testing.T) {
	root := filepath.Join(backendRoot(t), "internal", "module")
	walkGoFiles(t, root, false, func(relPath string, _ *token.FileSet, file *ast.File) {
		baseName := strings.ToLower(filepath.Base(relPath))
		if !strings.Contains(baseName, "handler") && !strings.Contains(baseName, "controller") {
			return
		}
		for _, imp := range file.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if p == "gorm.io/gorm" || strings.HasPrefix(p, "gorm.io/gorm/") {
				t.Errorf("handler %s must not import gorm package %q", relPath, p)
			}
		}
	})
}

// 7. 禁止 internal/module/ 存在任何路由文件，且每个业务域在 internal/router/ 必须有对应 <domain>.go
func TestArchGuard_RoutesIsolatedInRouterPackage(t *testing.T) {
	base := backendRoot(t)
	moduleRoot := filepath.Join(base, "internal", "module")
	routerRoot := filepath.Join(base, "internal", "router")

	entries, err := os.ReadDir(moduleRoot)
	if err != nil {
		t.Fatalf("read internal/module: %v", err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		domain := entry.Name()
		domainDir := filepath.Join(moduleRoot, domain)

		// 校验每个业务域在 internal/router/ 存在对应的 <domain>.go
		routerFile := filepath.Join(routerRoot, domain+".go")
		if _, err := os.Stat(routerFile); err != nil {
			t.Errorf("domain %q missing corresponding router file internal/router/%s.go", domain, domain)
		}

		// 禁止业务域目录下存在任何路由文件
		_ = filepath.WalkDir(domainDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return walkErr
			}
			name := strings.ToLower(d.Name())
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			if name == "routes.go" || name == "router.go" ||
				strings.HasSuffix(name, "_routes.go") ||
				strings.HasSuffix(name, "_router.go") ||
				strings.HasPrefix(name, "routes_") {
				rel, _ := filepath.Rel(base, path)
				t.Errorf("route file must not reside in internal/module: %s", filepath.ToSlash(rel))
			}
			return nil
		})
	}
}

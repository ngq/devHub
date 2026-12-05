package gitprobe

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"

	"github.com/ngq/admin-platform/internal/pkg/contenthash"
)

// GoASTExtractor 使用 Go 标准库 go/parser + go/ast 精确提取函数、方法、结构体/类型、结构体字段与常量/变量体，
// 行号上下位移不会影响 EvidenceHash，仅符号源码正文发生变化时哈希才改变。
type GoASTExtractor struct{}

func (e *GoASTExtractor) Supports(filePath string) bool {
	return strings.HasSuffix(strings.ToLower(filePath), ".go")
}

func (e *GoASTExtractor) Extract(filePath string, src []byte, symbol string) (ExtractedSymbol, bool) {
	sym := strings.TrimSpace(symbol)
	if sym == "" {
		return ExtractedSymbol{}, false
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filePath, src, 0)
	if err != nil {
		return ExtractedSymbol{}, false
	}

	// 支持 "Type.Field" 或 "Receiver.Method" 两段式符号
	parts := strings.SplitN(sym, ".", 2)

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				recvName := receiverTypeName(d.Recv.List[0].Type)
				if len(parts) == 2 && parts[0] == recvName && parts[1] == name {
					return buildExtracted(fset, filePath, src, sym, "func", d.Pos(), d.End()), true
				}
			}
			if len(parts) == 1 && name == sym {
				return buildExtracted(fset, filePath, src, sym, "func", d.Pos(), d.End()), true
			}

		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					if len(parts) == 1 && s.Name.Name == sym {
						kind := "type"
						if _, ok := s.Type.(*ast.StructType); ok {
							kind = "struct"
						}
						return buildExtracted(fset, filePath, src, sym, kind, s.Pos(), s.End()), true
					}
					if len(parts) == 2 && s.Name.Name == parts[0] {
						if st, ok := s.Type.(*ast.StructType); ok && st.Fields != nil {
							for _, field := range st.Fields.List {
								for _, fname := range field.Names {
									if fname.Name == parts[1] {
										return buildExtracted(fset, filePath, src, sym, "field", field.Pos(), field.End()), true
									}
								}
							}
						}
					}

				case *ast.ValueSpec:
					if len(parts) == 1 {
						for _, vname := range s.Names {
							if vname.Name == sym {
								kind := "var"
								if d.Tok == token.CONST {
									kind = "const"
								}
								return buildExtracted(fset, filePath, src, sym, kind, s.Pos(), s.End()), true
							}
						}
					}
				}
			}
		}
	}
	return ExtractedSymbol{}, false
}

func receiverTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return receiverTypeName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return receiverTypeName(t.X)
	case *ast.IndexListExpr:
		return receiverTypeName(t.X)
	default:
		return ""
	}
}

func buildExtracted(fset *token.FileSet, filePath string, src []byte, sym, kind string, pos, end token.Pos) ExtractedSymbol {
	startPos := fset.Position(pos)
	endPos := fset.Position(end)
	startOff := max(0, startPos.Offset)
	endOff := min(len(src), endPos.Offset)
	body := ""
	if endOff > startOff {
		body = string(src[startOff:endOff])
	}
	return ExtractedSymbol{
		Symbol:       sym,
		Kind:         kind,
		FilePath:     filepath.ToSlash(filePath),
		LineStart:    startPos.Line,
		LineEnd:      endPos.Line,
		EvidenceHash: contenthash.DigestText(body),
	}
}

package clarify

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
)

var reHeadingNum = regexp.MustCompile(`(?i)^(?:heading|标题|title)\s*([1-6])?$`)

// ImportDocxArchive 解析 Word (.docx) 文档：提取标题、正文、列表、表格与内嵌图片（落盘至 docx_media/），输出标准 Markdown。
func ImportDocxArchive(rootDir, reqID, filename string, docxBytes []byte) (*ImportZipResult, error) {
	safeID, err := sanitizeReqIDForFS(reqID)
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		return nil, pkgerr.BadRequest(fmt.Sprintf("无效的 Word (.docx) 文件: %v", err))
	}

	zipMap := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		zipMap[strings.TrimLeft(strings.ReplaceAll(f.Name, "\\", "/"), "/")] = f
	}

	docFile, ok := zipMap["word/document.xml"]
	if !ok {
		return nil, pkgerr.BadRequest("无效的 .docx 结构：缺少 word/document.xml")
	}

	readEntry := func(f *zip.File) ([]byte, error) {
		rc, oerr := f.Open()
		if oerr != nil {
			return nil, oerr
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, maxSingleAssetBytes+1))
	}

	// 1. 解析 word/_rels/document.xml.rels（rId -> media/image1.png）
	rels := map[string]string{}
	if rf, ok := zipMap["word/_rels/document.xml.rels"]; ok {
		if rdata, rerr := readEntry(rf); rerr == nil {
			parseDocxRels(rdata, rels)
		}
	}

	// 2. 解析 word/styles.xml（styleId -> heading level 1..6，兼容中文 Word / WPS 样式 ID）
	styleHeadings := map[string]int{}
	if sf, ok := zipMap["word/styles.xml"]; ok {
		if sdata, serr := readEntry(sf); serr == nil {
			parseDocxStyles(sdata, styleHeadings)
		}
	}

	docData, err := readEntry(docFile)
	if err != nil {
		return nil, pkgerr.BadRequest(fmt.Sprintf("读取 word/document.xml 失败: %v", err))
	}

	reqDir := filepath.Join(rootDir, safeID)
	savedMedia := map[string]*AssetItem{}
	assetsList := make([]AssetItem, 0)

	extractImageByRID := func(rID string) string {
		target, ok := rels[rID]
		if !ok || target == "" {
			return ""
		}
		normTarget := strings.TrimLeft(path.Clean("word/"+strings.TrimLeft(target, "/")), "/")
		if strings.HasPrefix(target, "/") {
			normTarget = strings.TrimLeft(path.Clean(target), "/")
		}
		if existing, done := savedMedia[normTarget]; done {
			return fmt.Sprintf("![%s](%s)", path.Base(existing.RelPath), existing.RelPath)
		}
		mf, exists := zipMap[normTarget]
		if !exists {
			return ""
		}
		mdata, merr := readEntry(mf)
		if merr != nil || len(mdata) == 0 {
			return ""
		}
		relPath := "docx_media/" + path.Base(normTarget)
		relPath, perr := sanitizeRelAssetPath(relPath)
		if perr != nil {
			return ""
		}
		item, serr := saveAssetBytes(reqDir, safeID, relPath, mdata)
		if serr != nil {
			return ""
		}
		savedMedia[normTarget] = item
		assetsList = append(assetsList, *item)
		return fmt.Sprintf("![%s](%s)", path.Base(item.RelPath), item.RelPath)
	}

	md := convertDocxXMLToMarkdown(docData, styleHeadings, extractImageByRID)
	if strings.TrimSpace(filename) == "" {
		filename = "document.docx"
	}
	return &ImportZipResult{
		Markdown:   md,
		MDFilename: path.Base(filename),
		AssetCount: len(assetsList),
		Assets:     assetsList,
	}, nil
}

func parseDocxRels(data []byte, out map[string]string) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "Relationship" {
			continue
		}
		var id, target string
		for _, a := range se.Attr {
			switch a.Name.Local {
			case "Id":
				id = a.Value
			case "Target":
				target = a.Value
			}
		}
		if id != "" && target != "" {
			out[id] = target
		}
	}
}

func headingLevelFromName(s string) int {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return 0
	}
	if strings.EqualFold(trimmed, "Title") || trimmed == "标题" {
		return 1
	}
	m := reHeadingNum.FindStringSubmatch(trimmed)
	if m != nil {
		if m[1] == "" {
			return 1
		}
		if n, err := strconv.Atoi(m[1]); err == nil && n >= 1 && n <= 6 {
			return n
		}
	}
	return 0
}

func parseDocxStyles(data []byte, out map[string]int) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var curID string
	for {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "style":
				curID = ""
				for _, a := range t.Attr {
					if a.Name.Local == "styleId" {
						curID = a.Value
					}
				}
				if lvl := headingLevelFromName(curID); curID != "" && lvl > 0 {
					out[curID] = lvl
				}
			case "name":
				if curID != "" {
					for _, a := range t.Attr {
						if a.Name.Local == "val" {
							if lvl := headingLevelFromName(a.Value); lvl > 0 {
								out[curID] = lvl
							}
						}
					}
				}
			case "outlineLvl":
				if curID != "" && out[curID] == 0 {
					for _, a := range t.Attr {
						if a.Name.Local == "val" {
							if n, err := strconv.Atoi(a.Value); err == nil && n >= 0 && n <= 5 {
								out[curID] = n + 1
							}
						}
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "style" {
				curID = ""
			}
		}
	}
}

func convertDocxXMLToMarkdown(data []byte, styleHeadings map[string]int, extractImg func(rID string) string) string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var blocks []string

	// 查找 <w:body> 并按顶层子节点顺序处理 <w:p> 和 <w:tbl>
	inBody := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "body" {
				inBody = true
				continue
			}
			if !inBody {
				continue
			}
			switch t.Name.Local {
			case "p":
				if md := parseDocxParagraph(dec, styleHeadings, extractImg, false); md != "" {
					blocks = append(blocks, md)
				}
			case "tbl":
				if md := parseDocxTable(dec, styleHeadings, extractImg); md != "" {
					blocks = append(blocks, md)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "body" {
				inBody = false
			}
		}
	}
	return strings.TrimSpace(strings.Join(blocks, "\n\n")) + "\n"
}

func parseDocxParagraph(dec *xml.Decoder, styleHeadings map[string]int, extractImg func(rID string) string, inCell bool) string {
	headingLevel := 0
	isList := false
	var buf strings.Builder

	inRun := false
	runBold := false
	runStrike := false
	var runText strings.Builder

	flushRun := func() {
		txt := runText.String()
		runText.Reset()
		if txt == "" {
			return
		}
		if headingLevel == 0 && !inCell && strings.TrimSpace(txt) != "" {
			if runStrike {
				txt = "~~" + txt + "~~"
			}
			if runBold {
				txt = "**" + txt + "**"
			}
		}
		buf.WriteString(txt)
	}

	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "pStyle":
				for _, a := range t.Attr {
					if a.Name.Local == "val" {
						if lvl := styleHeadings[a.Value]; lvl > 0 {
							headingLevel = lvl
						} else if lvl := headingLevelFromName(a.Value); lvl > 0 {
							headingLevel = lvl
						}
					}
				}
			case "outlineLvl":
				if headingLevel == 0 {
					for _, a := range t.Attr {
						if a.Name.Local == "val" {
							if n, err := strconv.Atoi(a.Value); err == nil && n >= 0 && n <= 5 {
								headingLevel = n + 1
							}
						}
					}
				}
			case "numPr":
				isList = true
			case "r":
				inRun = true
				runBold = false
				runStrike = false
				runText.Reset()
			case "b":
				if inRun {
					val := attrVal(t.Attr, "val")
					if val == "" || (val != "0" && !strings.EqualFold(val, "false")) {
						runBold = true
					}
				}
			case "strike", "dstrike":
				if inRun {
					val := attrVal(t.Attr, "val")
					if val == "" || (val != "0" && !strings.EqualFold(val, "false")) {
						runStrike = true
					}
				}
			case "br", "cr":
				flushRun()
				if inCell {
					buf.WriteString("<br>")
				} else {
					buf.WriteString("\n")
				}
			case "tab":
				runText.WriteString(" ")
			case "blip":
				if rid := attrVal(t.Attr, "embed"); rid != "" {
					flushRun()
					if imgMD := extractImg(rid); imgMD != "" {
						if buf.Len() > 0 && !strings.HasSuffix(buf.String(), "\n") && !strings.HasSuffix(buf.String(), " ") {
							buf.WriteString(" ")
						}
						buf.WriteString(imgMD)
					}
				}
			case "imagedata":
				if rid := attrVal(t.Attr, "id"); rid != "" {
					flushRun()
					if imgMD := extractImg(rid); imgMD != "" {
						buf.WriteString(imgMD)
					}
				}
			}
		case xml.CharData:
			if inRun {
				runText.Write(t)
			}
		case xml.EndElement:
			depth--
			if t.Name.Local == "r" {
				flushRun()
				inRun = false
			}
		}
	}
	flushRun()

	text := strings.TrimSpace(buf.String())
	if text == "" {
		return ""
	}
	if inCell {
		return text
	}
	if headingLevel >= 1 && headingLevel <= 6 {
		return strings.Repeat("#", headingLevel) + " " + strings.ReplaceAll(text, "\n", " ")
	}
	if isList {
		return "- " + text
	}
	return text
}

func parseDocxTable(dec *xml.Decoder, styleHeadings map[string]int, extractImg func(rID string) string) string {
	var rows [][]string
	var curRow []string
	var curCellParts []string
	inRow := false
	inCell := false

	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "tr":
				inRow = true
				curRow = make([]string, 0)
			case "tc":
				inCell = true
				curCellParts = make([]string, 0)
			case "p":
				if inCell {
					depth-- // parseDocxParagraph consumes matching </w:p>
					if p := parseDocxParagraph(dec, styleHeadings, extractImg, true); p != "" {
						curCellParts = append(curCellParts, p)
					}
				}
			}
		case xml.EndElement:
			depth--
			switch t.Name.Local {
			case "tc":
				if inCell {
					cell := strings.Join(curCellParts, "<br>")
					cell = strings.ReplaceAll(cell, "|", `\|`)
					cell = strings.ReplaceAll(cell, "\n", "<br>")
					curRow = append(curRow, cell)
					inCell = false
				}
			case "tr":
				if inRow {
					if len(curRow) > 0 {
						rows = append(rows, curRow)
					}
					inRow = false
				}
			}
		}
	}

	if len(rows) == 0 {
		return ""
	}
	maxCols := 0
	for _, r := range rows {
		if len(r) > maxCols {
			maxCols = len(r)
		}
	}
	if maxCols == 0 {
		return ""
	}

	var b strings.Builder
	writeRow := func(cells []string) {
		b.WriteString("|")
		for i := 0; i < maxCols; i++ {
			val := ""
			if i < len(cells) {
				val = cells[i]
			}
			b.WriteString(" " + val + " |")
		}
		b.WriteString("\n")
	}

	writeRow(rows[0])
	b.WriteString("|")
	for i := 0; i < maxCols; i++ {
		b.WriteString(" --- |")
	}
	b.WriteString("\n")
	for _, r := range rows[1:] {
		writeRow(r)
	}
	return strings.TrimRight(b.String(), "\n")
}

func attrVal(attrs []xml.Attr, localName string) string {
	for _, a := range attrs {
		if a.Name.Local == localName {
			return a.Value
		}
	}
	return ""
}

package clarify

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/ngq/admin-platform/internal/pkg/docstorage"
	"gorm.io/gorm"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func decodeZipEntryName(f *zip.File) string {
	if f == nil {
		return ""
	}
	name := f.Name
	if f.NonUTF8 || !utf8.ValidString(name) {
		if decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes([]byte(name)); err == nil && utf8.Valid(decoded) {
			return string(decoded)
		}
	}
	return name
}

const (
	maxZipFiles         = 500
	maxZipTotalBytes    = 150 << 20 // 150 MB
	maxSingleAssetBytes = 25 << 20  // 25 MB
)

var allowedAssetExts = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".gif":  true,
	".webp": true,
	".bmp":  true,
	".ico":  true,
	".svg":  true,
	".pdf":  true,
	".txt":  true,
	".csv":  true,
	".json": true,
	".xlsx": true,
	".xls":  true,
	".docx": true,
	".pptx": true,
}

var imageExts = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".gif":  true,
	".webp": true,
	".bmp":  true,
	".svg":  true,
}

type AssetItem struct {
	RelPath     string `json:"rel_path"`
	URL         string `json:"url"`
	Size        int64  `json:"size"`
	ContentType string `json:"content_type,omitempty"`
	IsImage     bool   `json:"is_image"`
}

type ImportZipResult struct {
	Markdown   string      `json:"markdown"`
	MDFilename string      `json:"md_filename"`
	AssetCount int         `json:"asset_count"`
	Assets     []AssetItem `json:"assets"`
}

// AssetsRootDir 返回需求附件的持久化根目录（优先 DEVHUB_ASSETS_DIR，兜底 ./data/assets）。
func AssetsRootDir() string {
	if v := strings.TrimSpace(os.Getenv("DEVHUB_ASSETS_DIR")); v != "" {
		return v
	}
	return filepath.Join(".", "data", "assets")
}

func sanitizeReqIDForFS(reqID string) (string, error) {
	id := strings.TrimSpace(reqID)
	if id == "" || len(id) > 128 {
		return "", pkgerr.BadRequest("无效的需求 ID")
	}
	for _, r := range id {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return "", pkgerr.BadRequest("需求 ID 包含非法字符")
		}
	}
	return id, nil
}

func sanitizeRelAssetPath(raw string) (string, error) {
	s := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	s = strings.TrimLeft(s, "/")
	if s == "" {
		return "", pkgerr.BadRequest("附件路径不能为空")
	}
	// 先做一次 URL 反转义（兼容 image%2016.png）
	if unescaped, err := url.PathUnescape(s); err == nil && strings.TrimSpace(unescaped) != "" {
		s = strings.ReplaceAll(unescaped, "\\", "/")
		s = strings.TrimLeft(s, "/")
	}
	cleaned := path.Clean(s)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return "", pkgerr.BadRequest("非法的附件相对路径")
	}
	for _, seg := range strings.Split(cleaned, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", pkgerr.BadRequest("附件路径含非法段")
		}
		if seg == "__MACOSX" || strings.HasPrefix(seg, "._") || seg == ".DS_Store" {
			return "", pkgerr.BadRequest("忽略系统隐藏元数据文件")
		}
	}
	return cleaned, nil
}

func buildAssetPublicURL(reqID, relPath string) string {
	segs := strings.Split(relPath, "/")
	encoded := make([]string, 0, len(segs))
	for _, seg := range segs {
		encoded = append(encoded, url.PathEscape(seg))
	}
	return fmt.Sprintf("/api/v1/devhub/reqs/%s/assets/%s", url.PathEscape(reqID), strings.Join(encoded, "/"))
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func safeJoinReqAsset(reqDir, relPath string) (string, error) {
	absRoot, err := filepath.Abs(reqDir)
	if err != nil {
		return "", err
	}
	target := filepath.Join(absRoot, filepath.FromSlash(relPath))
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if absTarget != absRoot && !strings.HasPrefix(absTarget, absRoot+string(os.PathSeparator)) {
		return "", pkgerr.BadRequest("路径越界拦截")
	}
	return absTarget, nil
}

// SaveSyncImage stores a validated, content-addressed image in the same transaction as raw_prd.
func SaveSyncImage(ctx context.Context, tx *gorm.DB, reqID, name string, data []byte) error {
	_, err := saveAssetBytes(ctx, tx, reqID, name, data)
	return err
}

func saveAssetBytes(ctx context.Context, db *gorm.DB, reqID, relPath string, data []byte) (*AssetItem, error) {
	if int64(len(data)) > maxSingleAssetBytes {
		return nil, pkgerr.BadRequest(fmt.Sprintf("单个附件 %s 超过 25MB 限制", relPath))
	}
	ext := strings.ToLower(path.Ext(relPath))
	if !allowedAssetExts[ext] {
		return nil, pkgerr.BadRequest(fmt.Sprintf("不支持的附件类型 %q", ext))
	}
	ct := mime.TypeByExtension(ext)
	if ct == "" {
		ct = http.DetectContentType(data)
	}
	key := fmt.Sprintf("requirements/%x", sha256.Sum256(data))
	driver, err := docstorage.Put(ctx, key, data, ct)
	if err != nil {
		return nil, pkgerr.InternalError("附件写入失败，请检查存储配置")
	}
	if err = db.WithContext(ctx).Exec(`INSERT INTO dh_req_asset(req_id,rel_path,driver,object_key,size,content_type) VALUES(?,?,?,?,?,?)
	 ON CONFLICT(req_id,rel_path) DO UPDATE SET driver=excluded.driver,object_key=excluded.object_key,size=excluded.size,content_type=excluded.content_type`, reqID, relPath, driver, key, len(data), ct).Error; err != nil {
		return nil, err
	}
	return &AssetItem{
		RelPath:     relPath,
		URL:         buildAssetPublicURL(reqID, relPath),
		Size:        int64(len(data)),
		ContentType: ct,
		IsImage:     imageExts[ext],
	}, nil
}

func importZipArchive(ctx context.Context, db *gorm.DB, reqID string, zipBytes []byte) (*ImportZipResult, error) {
	safeID, err := sanitizeReqIDForFS(reqID)
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, pkgerr.BadRequest(fmt.Sprintf("无效的 ZIP 压缩包: %v", err))
	}
	if len(zr.File) > maxZipFiles {
		return nil, pkgerr.BadRequest(fmt.Sprintf("ZIP 内文件过多（最多 %d 个）", maxZipFiles))
	}

	type rawEntry struct {
		cleanPath string
		data      []byte
	}
	entries := make([]rawEntry, 0, len(zr.File))
	var totalRead int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		cleanP, perr := sanitizeRelAssetPath(decodeZipEntryName(f))
		if perr != nil {
			continue
		}
		rc, oerr := f.Open()
		if oerr != nil {
			continue
		}
		limited := io.LimitReader(rc, maxSingleAssetBytes+1)
		buf, rerr := io.ReadAll(limited)
		_ = rc.Close()
		if rerr != nil || int64(len(buf)) > maxSingleAssetBytes {
			continue
		}
		totalRead += int64(len(buf))
		if totalRead > maxZipTotalBytes {
			return nil, pkgerr.BadRequest("ZIP 解压总大小超过 150MB 限制")
		}
		entries = append(entries, rawEntry{cleanPath: cleanP, data: buf})
	}

	// 选出体积最大的 .md 文件作为主 PRD，其余附件以该 .md 所在目录为基准计算相对路径
	mdIdx := -1
	for i, e := range entries {
		if strings.EqualFold(path.Ext(e.cleanPath), ".md") {
			if mdIdx == -1 || len(e.data) > len(entries[mdIdx].data) {
				mdIdx = i
			}
		}
	}

	baseDir := ""
	if mdIdx >= 0 {
		d := path.Dir(entries[mdIdx].cleanPath)
		if d != "." {
			baseDir = d + "/"
		}
	} else {
		// 若纯图片包，检测并剥离公共单层顶层目录
		if len(entries) > 0 {
			firstSeg := strings.Split(entries[0].cleanPath, "/")[0]
			if strings.Contains(entries[0].cleanPath, "/") {
				allShare := true
				for _, e := range entries {
					if !strings.HasPrefix(e.cleanPath, firstSeg+"/") {
						allShare = false
						break
					}
				}
				if allShare {
					baseDir = firstSeg + "/"
				}
			}
		}
	}

	res := &ImportZipResult{Assets: make([]AssetItem, 0)}
	if mdIdx >= 0 {
		res.Markdown = string(entries[mdIdx].data)
		res.MDFilename = path.Base(entries[mdIdx].cleanPath)
	}

	for i, e := range entries {
		if i == mdIdx {
			continue
		}
		rel := e.cleanPath
		if baseDir != "" && strings.HasPrefix(rel, baseDir) {
			rel = strings.TrimPrefix(rel, baseDir)
		}
		rel, perr := sanitizeRelAssetPath(rel)
		if perr != nil {
			continue
		}
		ext := strings.ToLower(path.Ext(rel))
		if !allowedAssetExts[ext] {
			continue
		}
		item, serr := saveAssetBytes(ctx, db, safeID, rel, e.data)
		if serr != nil {
			return nil, serr
		}
		res.Assets = append(res.Assets, *item)
	}
	res.AssetCount = len(res.Assets)
	return res, nil
}

// Database references take precedence over files from pre-object-storage installations.
func listReqAssets(ctx context.Context, db *gorm.DB, rootDir, reqID string) ([]AssetItem, error) {
	safeID, err := sanitizeReqIDForFS(reqID)
	if err != nil {
		return nil, err
	}
	reqDir := filepath.Join(rootDir, safeID)
	items := make([]AssetItem, 0)
	if err := db.WithContext(ctx).Table("dh_req_asset").Select("rel_path,size,content_type").Where("req_id=?", safeID).Order("rel_path").Find(&items).Error; err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(items))
	for i := range items {
		item := &items[i]
		item.URL = buildAssetPublicURL(safeID, item.RelPath)
		item.IsImage = imageExts[strings.ToLower(path.Ext(item.RelPath))]
		seen[item.RelPath] = true
	}
	if _, err := os.Stat(reqDir); os.IsNotExist(err) {
		return items, nil
	}
	_ = filepath.WalkDir(reqDir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(reqDir, p)
		if rerr != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if seen[relSlash] {
			return nil
		}
		ext := strings.ToLower(path.Ext(relSlash))
		if !allowedAssetExts[ext] {
			return nil
		}
		info, _ := d.Info()
		var sz int64
		if info != nil {
			sz = info.Size()
		}
		items = append(items, AssetItem{
			RelPath:     relSlash,
			URL:         buildAssetPublicURL(safeID, relSlash),
			Size:        sz,
			ContentType: mime.TypeByExtension(ext),
			IsImage:     imageExts[ext],
		})
		return nil
	})
	sort.Slice(items, func(i, j int) bool { return items[i].RelPath < items[j].RelPath })
	return items, nil
}

// UploadAssets 接收单张截图、多图和目录上传。
func (h *Handler) UploadAssets(ctx gorp.Context) {
	reqID, err := sanitizeReqIDForFS(ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	if _, err := h.svc.GetReq(ctx.Context(), reqID); err != nil {
		httpx.Error(ctx, err)
		return
	}
	req := ctx.Request()
	if err := req.ParseMultipartForm(64 << 20); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest(fmt.Sprintf("解析上传表单失败: %v", err)))
		return
	}
	form := req.MultipartForm
	if form == nil {
		httpx.Error(ctx, pkgerr.BadRequest("缺少上传文件"))
		return
	}
	files := append(form.File["files"], form.File["file"]...)
	if len(files) == 0 {
		httpx.Error(ctx, pkgerr.BadRequest("请至少选择一个图片或附件"))
		return
	}
	relPaths := form.Value["paths"]
	singleRelPath := strings.TrimSpace(req.FormValue("rel_path"))

	saved := make([]AssetItem, 0, len(files))
	for i, fh := range files {
		f, oerr := fh.Open()
		if oerr != nil {
			httpx.Error(ctx, pkgerr.BadRequest(fmt.Sprintf("读取文件 %s 失败", fh.Filename)))
			return
		}
		data, rerr := io.ReadAll(io.LimitReader(f, maxSingleAssetBytes+1))
		_ = f.Close()
		if rerr != nil {
			httpx.Error(ctx, pkgerr.BadRequest(fmt.Sprintf("读取文件 %s 内容失败", fh.Filename)))
			return
		}

		rawRel := ""
		if i < len(relPaths) && strings.TrimSpace(relPaths[i]) != "" {
			rawRel = relPaths[i]
		} else if len(files) == 1 && singleRelPath != "" {
			rawRel = singleRelPath
		}

		var relPath string
		if rawRel != "" {
			relPath, err = sanitizeRelAssetPath(rawRel)
			if err != nil {
				httpx.Error(ctx, err)
				return
			}
		} else {
			ext := strings.ToLower(path.Ext(fh.Filename))
			if ext == "" {
				ext = ".png"
			}
			relPath = fmt.Sprintf("images/%s_%s%s", time.Now().Format("20060102_150405"), randomHex(4), ext)
		}

		item, serr := saveAssetBytes(ctx.Context(), h.svc.store.data.DB(ctx.Context()), reqID, relPath, data)
		if serr != nil {
			httpx.Error(ctx, serr)
			return
		}
		saved = append(saved, *item)
	}
	httpx.Success(ctx, map[string]any{"items": saved})
}

// ImportDoc 统一导入 .zip（含 .md 与图片目录）、Word (.docx 含内嵌图片与表格) 或 .md/.txt 文档。
func (h *Handler) ImportDoc(ctx gorp.Context) {
	reqID, err := sanitizeReqIDForFS(ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	if _, err := h.svc.GetReq(ctx.Context(), reqID); err != nil {
		httpx.Error(ctx, err)
		return
	}
	f, header, err := ctx.FormFile("file")
	if err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请上传文档文件（支持 .md / .zip / .docx）"))
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxZipTotalBytes+1))
	if err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("读取上传文件失败"))
		return
	}
	if int64(len(data)) > maxZipTotalBytes {
		httpx.Error(ctx, pkgerr.BadRequest("上传文件超过 150MB 限制"))
		return
	}

	filename := ""
	if header != nil {
		filename = header.Filename
	}
	ext := strings.ToLower(path.Ext(filename))

	var res *ImportZipResult
	switch ext {
	case ".zip":
		res, err = importZipArchive(ctx.Context(), h.svc.store.data.DB(ctx.Context()), reqID, data)
	case ".docx":
		res, err = importDocxArchive(ctx.Context(), h.svc.store.data.DB(ctx.Context()), reqID, filename, data)
	case ".doc":
		httpx.Error(ctx, pkgerr.BadRequest("暂不支持旧版 .doc 二进制格式，请在 Word/WPS 中「另存为 .docx」后再导入"))
		return
	case ".md", ".markdown", ".txt":
		res = &ImportZipResult{
			Markdown:   string(data),
			MDFilename: path.Base(filename),
			AssetCount: 0,
			Assets:     []AssetItem{},
		}
	default:
		httpx.Error(ctx, pkgerr.BadRequest(fmt.Sprintf("不支持的导入格式 %q（请上传 .md / .zip / .docx）", ext)))
		return
	}
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

// ImportZip 接收飞书/Notion 等导出的 .zip 包（.md + 图片文件夹），提取 PRD 正文并持久化全部图片。
func (h *Handler) ImportZip(ctx gorp.Context) {
	reqID, err := sanitizeReqIDForFS(ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	if _, err := h.svc.GetReq(ctx.Context(), reqID); err != nil {
		httpx.Error(ctx, err)
		return
	}
	f, _, err := ctx.FormFile("file")
	if err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请上传 .zip 文件（字段名 file）"))
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxZipTotalBytes+1))
	if err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("读取 ZIP 文件失败"))
		return
	}
	if int64(len(data)) > maxZipTotalBytes {
		httpx.Error(ctx, pkgerr.BadRequest("ZIP 文件超过 150MB 限制"))
		return
	}
	res, err := importZipArchive(ctx.Context(), h.svc.store.data.DB(ctx.Context()), reqID, data)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

// ListAssets 返回指定需求的已上传附件清单。
func (h *Handler) ListAssets(ctx gorp.Context) {
	reqID, err := sanitizeReqIDForFS(ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	items, err := listReqAssets(ctx.Context(), h.svc.store.data.DB(ctx.Context()), AssetsRootDir(), reqID)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": items})
}

// ServeAsset 公开提供已上传需求图片/附件读取（供浏览器 <img> 标签直接加载）。
func (h *Handler) ServeAsset(ctx gorp.Context) {
	reqID, err := sanitizeReqIDForFS(ctx.Param("id"))
	if err != nil {
		ctx.Status(http.StatusBadRequest)
		return
	}
	rel, err := sanitizeRelAssetPath(ctx.Param("filepath"))
	if err != nil {
		ctx.Status(http.StatusBadRequest)
		return
	}
	ext := strings.ToLower(path.Ext(rel))
	if !allowedAssetExts[ext] {
		ctx.Status(http.StatusForbidden)
		return
	}
	var asset reqAsset
	result := h.svc.store.data.DB(ctx.Context()).Table("dh_req_asset").Where("req_id=? AND rel_path=?", reqID, rel).Take(&asset)
	if result.Error == nil {
		data, err := docstorage.Read(ctx.Context(), asset.Driver, asset.ObjectKey)
		if err != nil {
			ctx.Status(http.StatusBadGateway)
			return
		}
		ctx.SetHeader("X-Content-Type-Options", "nosniff")
		ctx.SetHeader("Cache-Control", "no-cache")
		ctx.Data(http.StatusOK, asset.ContentType, data)
		return
	}
	if result.Error != gorm.ErrRecordNotFound {
		ctx.Status(http.StatusInternalServerError)
		return
	}
	reqDir := filepath.Join(AssetsRootDir(), reqID)
	absTarget, err := safeJoinReqAsset(reqDir, rel)
	if err != nil {
		ctx.Status(http.StatusBadRequest)
		return
	}

	if st, statErr := os.Stat(absTarget); statErr != nil || st.IsDir() {
		// 容错回退：若导入时多剥了一层或少剥了一层子目录，按文件名兜底匹配
		baseName := path.Base(rel)
		var fallback string
		_ = filepath.WalkDir(reqDir, func(p string, d os.DirEntry, werr error) error {
			if werr != nil || d.IsDir() || fallback != "" {
				return nil
			}
			if d.Name() == baseName {
				fallback = p
			}
			return nil
		})
		if fallback == "" {
			ctx.Status(http.StatusNotFound)
			return
		}
		absTarget = fallback
	}

	ctx.SetHeader("X-Content-Type-Options", "nosniff")
	ctx.SetHeader("Cache-Control", "public, max-age=86400")
	ctx.File(absTarget)
}

type reqAsset struct {
	Driver      string
	ObjectKey   string
	ContentType string
}

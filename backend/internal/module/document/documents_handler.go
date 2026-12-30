package document

import (
	"github.com/ngq/admin-platform/internal/middleware"
	"net/http"
	"strconv"

	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

func docResponse(c gorp.Context, value any, err error) {
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Success(c, value)
}

func bindDoc(c gorp.Context, v any) bool {
	r := c.Request()
	r.Body = http.MaxBytesReader(nil, r.Body, 32<<20)
	if err := c.Bind(v); err != nil {
		httpx.Error(c, pkgerr.BadRequest("文档参数错误或请求过大"))
		return false
	}
	return true
}

func pageBounds(c gorp.Context) (int, int, error) {
	limit, offset := 40, 0
	var err error
	if v := c.Query("limit"); v != "" {
		limit, err = strconv.Atoi(v)
	}
	if err == nil && c.Query("offset") != "" {
		offset, err = strconv.Atoi(c.Query("offset"))
	}
	if err != nil || limit < 1 || limit > 100 || offset < 0 {
		return 0, 0, pkgerr.BadRequest("分页参数错误：每页 1–100 条，偏移量不能为负")
	}
	return limit, offset, nil
}

func (h *Handler) ListDocuments(c gorp.Context) {
	limit, offset, err := pageBounds(c)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	rows, err := h.store.listDocuments(c.Context(), middleware.ActorID(c), c.Query("workspace_id"), documentListParams{
		Query: c.Query("q"), Backlink: c.Query("backlink"), ReqID: c.Query("req_id"), Kind: c.Query("kind"), ParentID: c.Query("parent_id"), View: c.Query("view"), Owned: c.Query("owned") == "1", Mentioned: c.Query("mentioned") == "1", Limit: limit, Offset: offset,
	})
	docResponse(c, rows, err)
}
func (h *Handler) CreateDocument(c gorp.Context) {
	var in newDocument
	if !bindDoc(c, &in) {
		return
	}
	d, err := h.store.createDocument(c.Context(), middleware.ActorID(c), in)
	docResponse(c, d, err)
}
func (h *Handler) GetDocument(c gorp.Context) {
	d, err := h.store.getDocument(c.Context(), c.Param("doc_id"), middleware.ActorID(c), c.Query("version"))
	docResponse(c, d, err)
}
func (h *Handler) UpdateDocument(c gorp.Context) {
	var in docAction
	if !bindDoc(c, &in) {
		return
	}
	docResponse(c, true, h.store.updateDocument(c.Context(), c.Param("doc_id"), middleware.ActorID(c), in))
}
func (h *Handler) SyncDocument(c gorp.Context) {
	var in docSyncInput
	if !bindDoc(c, &in) {
		return
	}
	out, err := h.store.syncDocument(c.Context(), c.Param("doc_id"), middleware.ActorID(c), in)
	docResponse(c, out, err)
}
func (h *Handler) DocumentPeople(c gorp.Context) {
	rows, err := h.store.people(c.Context())
	docResponse(c, rows, err)
}
func (h *Handler) DocumentMembers(c gorp.Context) {
	rows, err := h.store.members(c.Context(), c.Param("doc_id"), middleware.ActorID(c))
	docResponse(c, rows, err)
}
func (h *Handler) DocumentVersions(c gorp.Context) {
	limit, offset, err := pageBounds(c)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	rows, err := h.store.versions(c.Context(), c.Param("doc_id"), middleware.ActorID(c), limit+1, offset)
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	docResponse(c, map[string]any{"items": rows, "more": more}, err)
}
func (h *Handler) RestoreDocumentVersion(c gorp.Context) {
	var in struct {
		ExpectRev *int `json:"expect_rev"`
	}
	if !bindDoc(c, &in) {
		return
	}
	if in.ExpectRev == nil {
		httpx.Error(c, pkgerr.BadRequest("缺少核对版本"))
		return
	}
	d, err := h.store.restoreVersion(c.Context(), c.Param("doc_id"), middleware.ActorID(c), c.Param("version_id"), *in.ExpectRev)
	docResponse(c, d, err)
}
func (h *Handler) SaveDocumentVersion(c gorp.Context) {
	var in struct {
		Name string `json:"name"`
		Rev  int    `json:"rev"`
	}
	if !bindDoc(c, &in) {
		return
	}
	docResponse(c, true, h.store.nameVersion(c.Context(), c.Param("doc_id"), middleware.ActorID(c), in.Name, in.Rev))
}
func (h *Handler) UploadDocumentFile(c gorp.Context) {
	r := c.Request()
	r.Body = http.MaxBytesReader(nil, r.Body, maxSingleAssetBytes+(1<<20))
	f, hdr, err := c.FormFile("file")
	if err != nil {
		httpx.Error(c, pkgerr.BadRequest("请选择 25 MiB 以内的附件"))
		return
	}
	defer f.Close()
	item, err := h.store.addDocFile(c.Context(), c.Param("doc_id"), middleware.ActorID(c), hdr.Filename, f)
	docResponse(c, item, err)
}
func (h *Handler) GetDocumentFile(c gorp.Context) {
	item, err := h.store.File(c.Context(), c.Param("doc_id"), middleware.ActorID(c), c.Param("file_id"))
	docResponse(c, item, err)
}

package document

import (
	"context"
	"strings"
	"time"

	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
)

type documentListParams struct {
	Query, Backlink, ReqID, View, ParentID, Kind string
	Mentioned, Owned                             bool
	Limit, Offset                                int
}

// A list row never includes the (potentially multi-megabyte) Record body or editor state.
type documentListItem struct {
	ID           string     `json:"id"`
	WorkspaceID  string     `json:"workspace_id"`
	ParentID     *string    `json:"parent_id,omitempty"`
	OwnerID      string     `json:"owner_id"`
	Kind         string     `json:"kind"`
	Title        string     `json:"title"`
	ReqID        *string    `json:"req_id,omitempty"`
	SourceRev    int        `json:"source_rev"`
	PublishedRev int        `json:"published_rev"`
	Rev          int        `json:"rev"`
	Trashed      bool       `json:"trashed"`
	UpdatedAt    time.Time  `json:"updated_at"`
	Role         string     `json:"role"`
	Favorite     bool       `json:"favorite"`
	VisitedAt    *time.Time `json:"visited_at,omitempty"`
	HasChildren  bool       `json:"has_children,omitempty"`
}

type documentPage struct {
	Items []documentListItem `json:"items"`
	More  bool               `json:"more"`
}

var escapeDocumentLike = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func (s *Store) listDocuments(ctx context.Context, actor, space string, in documentListParams) (documentPage, error) {
	var page documentPage
	if space == "" || actor == "" {
		return page, pkgerr.BadRequest("请选择工作区并登录")
	}
	if in.Limit == 0 {
		in.Limit = 40
	}
	if in.Limit < 1 || in.Limit > 100 || in.Offset < 0 {
		return page, pkgerr.BadRequest("分页参数错误")
	}
	// Filter indexed candidates first. Resolve only their ancestors, not every
	// descendant of every workspace root. Siblings share one fixed lineage.
	lineage := documentLineage
	args := []any{actor}
	if in.ParentID == "" {
		lineage = strings.Replace(lineage, "?", "d.parent_id", 1)
	} else {
		args = append(args, in.ParentID)
	}
	candidates := `SELECT d.id,d.workspace_id,d.parent_id,d.owner_id,d.kind,d.title,d.req_id,d.source_rev,
 d.published_rev,d.rev,d.updated_at,d.trashed,COALESCE(p.favorite,false) AS favorite,p.visited_at,
 m.role AS direct_role, CASE WHEN d.owner_id=? THEN 'owner' WHEN d.parent_id IS NOT NULL THEN (` + lineage + `
 SELECT a.role FROM lineage l JOIN dh_doc_member a ON a.doc_id=l.id WHERE a.user_id=? ORDER BY l.depth LIMIT 1
 ) END AS inherited_role
 FROM dh_document d
 LEFT JOIN dh_doc_member m ON m.doc_id=d.id AND m.user_id=? AND d.owner_id<>m.user_id
 LEFT JOIN dh_doc_preference p ON p.doc_id=d.id AND p.user_id=?
 WHERE d.workspace_id=?`
	args = append(args, actor, actor, actor, space)
	if in.Owned || in.View == "trash" {
		candidates += ` AND d.owner_id=?`
		args = append(args, actor)
	}
	if in.View == "trash" {
		candidates += ` AND d.trashed`
	} else {
		candidates += ` AND NOT d.trashed`
	}
	if in.ReqID != "" {
		candidates += ` AND d.req_id=?`
		args = append(args, in.ReqID)
	}
	switch in.Kind {
	case "":
	case "doc", "template", "folder":
		candidates += ` AND d.kind=?`
		args = append(args, in.Kind)
	case "parent":
		candidates += ` AND d.kind<>'template'`
	case "content":
		candidates += ` AND d.kind<>'folder'`
	default:
		return page, pkgerr.BadRequest("文档类型错误")
	}
	if q := strings.TrimSpace(in.Query); q != "" {
		pattern := "%" + escapeDocumentLike.Replace(q) + "%"
		candidates += ` AND (lower(d.title) LIKE lower(?) ESCAPE '!' OR lower(d.markdown) LIKE lower(?) ESCAPE '!')`
		args = append(args, pattern, pattern)
	}
	if in.Backlink != "" {
		candidates += ` AND NOT d.trashed AND lower(d.markdown) LIKE lower(?) ESCAPE '!'`
		args = append(args, "%/docs/"+escapeDocumentLike.Replace(in.Backlink)+"%")
	}
	if in.Mentioned {
		candidates += ` AND EXISTS (SELECT 1 FROM dh_doc_review r JOIN dh_doc_review_message m ON m.review_id=r.id
 WHERE r.doc_id=d.id AND m.mentions @> jsonb_build_array(CAST(? AS text)))`
		args = append(args, actor)
	}

	order := `updated_at DESC,id`
	access := `direct_role IS NOT NULL OR inherited_role IS NOT NULL`
	children := ""
	if in.ParentID != "" && in.View == "" {
		in.View = "tree"
	}
	switch in.View {
	case "":
	case "recent":
		candidates += ` AND p.visited_at IS NOT NULL`
		order = `visited_at DESC,id`
	case "star":
		candidates += ` AND p.favorite`
	case "trash":
	case "tree":
		children = `,EXISTS (SELECT 1 FROM dh_document c WHERE c.workspace_id=v.workspace_id AND c.parent_id=v.id AND NOT c.trashed) AS has_children`
		if in.ParentID == "" {
			// Include a directly shared subtree as a root only when its parent
			// is inaccessible. Don't expose that parent's id to the caller.
			candidates += ` AND d.id IN (
 SELECT id FROM dh_document WHERE workspace_id=? AND parent_id IS NULL AND owner_id=? AND NOT trashed
 UNION ALL SELECT doc_id FROM dh_doc_member WHERE user_id=?)`
			args = append(args, space, actor, actor)
			access = `(parent_id IS NULL AND inherited_role IS NOT NULL) OR (direct_role IS NOT NULL AND inherited_role IS NULL)`
		} else {
			candidates += ` AND d.parent_id=?`
			args = append(args, in.ParentID)
			access = `inherited_role IS NOT NULL`
		}
	default:
		return page, pkgerr.BadRequest("未知文档视图")
	}
	if in.ParentID != "" && in.View != "tree" {
		return page, pkgerr.BadRequest("只有目录视图支持指定上级")
	}
	query := `SELECT id,workspace_id,CASE WHEN inherited_role IS NOT NULL THEN parent_id END AS parent_id,
 owner_id,kind,title,req_id,source_rev,published_rev,rev,updated_at,trashed,favorite,visited_at,
 COALESCE(direct_role,inherited_role) AS role` + children + ` FROM (` + candidates + `) v
 WHERE ` + access + ` ORDER BY ` + order + ` LIMIT ? OFFSET ?`
	args = append(args, in.Limit+1, in.Offset)
	page.Items = make([]documentListItem, 0, in.Limit+1)
	if err := s.data.DB(ctx).Raw(query, args...).Scan(&page.Items).Error; err != nil {
		return page, err
	}
	if len(page.Items) > in.Limit {
		page.More = true
		page.Items = page.Items[:in.Limit]
	}
	return page, nil
}

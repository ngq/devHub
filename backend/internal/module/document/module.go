// Package document owns private drafts, membership, collaboration, reviews,
// resources and immutable revisions. Requirement publication and AI transfer
// are consumers of the locked document and snapshot APIs.
package document

import (
	"github.com/google/uuid"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"strings"
)

type Store struct{ data *datainfra.Data }

type Handler struct{ store *Store }

func NewHandler(data *datainfra.Data) *Handler {
	return &Handler{store: &Store{data: data}}
}

func newID(prefix string) string {
	return prefix + "_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
}

const maxSingleAssetBytes = 25 << 20

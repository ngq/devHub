package middleware

import (
	"fmt"
	gorp "github.com/ngq/gorp"
	"strings"
)

// ActorID is the durable principal used by document ACLs and requirement audit records.
func ActorID(ctx gorp.Context) string {
	if id, ok := GetPATIdentity(ctx); ok && id != nil {
		if id.UserID > 0 {
			return fmt.Sprintf("u:%d", id.UserID)
		}
		if s := strings.TrimSpace(id.Username); s != "" {
			return s
		}
	}
	if claims, ok := gorp.ClaimsFromContext(ctx); ok && claims != nil {
		return fmt.Sprintf("u:%d", claims.SubjectID)
	}
	if v, ok := ctx.Get("username"); ok {
		return strings.TrimSpace(fmt.Sprint(v))
	}
	return ""
}

package router

import (
	"github.com/ngq/admin-platform/internal/module/clarify"
	"github.com/ngq/admin-platform/internal/module/document"
	gorp "github.com/ngq/gorp"
)

type DocumentRoutes struct {
	docs         *document.Handler
	requirements *clarify.Handler
}

func NewDocumentRoutes(docs *document.Handler, requirements *clarify.Handler) *DocumentRoutes {
	return &DocumentRoutes{docs: docs, requirements: requirements}
}
func (r *DocumentRoutes) RegisterAdminAuth(adminAuth gorp.Router) {
	docs := adminAuth.Group("/devhub/docs")
	docs.GET("", r.docs.ListDocuments)
	docs.POST("", r.docs.CreateDocument)
	docs.GET("/people", r.docs.DocumentPeople)
	doc := docs.Group("/:doc_id")
	doc.GET("", r.docs.GetDocument)
	doc.POST("/update", r.docs.UpdateDocument)
	doc.POST("/sync", r.docs.SyncDocument)
	doc.GET("/members", r.docs.DocumentMembers)
	doc.GET("/versions", r.docs.DocumentVersions)
	doc.POST("/versions", r.docs.SaveDocumentVersion)
	doc.POST("/versions/:version_id/restore", r.docs.RestoreDocumentVersion)
	doc.POST("/files", r.docs.UploadDocumentFile)
	doc.GET("/files/:file_id", r.docs.GetDocumentFile)
	doc.GET("/reviews", r.docs.ListDocReviews)
	doc.POST("/reviews", r.docs.CreateDocReview)
	doc.POST("/reviews/:review_id/replies", r.docs.ReplyDocReview)
	doc.POST("/reviews/:review_id", r.docs.DecideDocReview)
	doc.POST("/assist", r.requirements.AssistDocument)
	doc.POST("/assist/transfer", r.requirements.TransferDocumentSuggestion)
	doc.GET("/delivery", r.requirements.GetDocDelivery)
	doc.POST("/publish", r.requirements.PublishDocument)
	doc.POST("/freeze", r.requirements.FreezeDocument)
	doc.POST("/advance", r.requirements.FreezeDocument)
	doc.POST("/changes", r.requirements.RequestDocChange)
	doc.POST("/changes/:cr_id/accept", r.requirements.AcceptDocChange)
	doc.POST("/trace-blocks", r.requirements.AddDocDeliveryBlock)
	doc.POST("/test-coverage", r.requirements.SetDocTestCoverage)
	doc.POST("/test-results", r.requirements.RecordDocTest)
	doc.POST("/acceptance", r.requirements.SignDocAcceptance)
	doc.GET("/handoffs/:version", r.requirements.GetDocHandoff)
}

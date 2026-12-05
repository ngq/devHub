package audit

import (
	"context"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
)

// OperationLog 操作日志视图/传输结构。
type OperationLog struct {
	ID             int64     `json:"id"`
	UserID         int64     `json:"user_id"`
	Username       string    `json:"username"`
	Method         string    `json:"method"`
	Path           string    `json:"path"`
	IP             string    `json:"ip"`
	UserAgent      string    `json:"user_agent"`
	RequestBody    string    `json:"request_body"`
	ResponseStatus int       `json:"response_status"`
	LatencyMs      int       `json:"latency_ms"`
	CreatedAt      time.Time `json:"created_at"`
}

// OperationLogStore 操作日志存储实现（同时满足 middleware.OperationLogWriter）。
type OperationLogStore struct {
	data *datainfra.Data
}

func NewOperationLogStore(d *datainfra.Data) *OperationLogStore {
	return &OperationLogStore{data: d}
}

func (s *OperationLogStore) CreateOperationLog(ctx context.Context, record *model.OperationLogPO) error {
	return s.data.DB(ctx).Create(record).Error
}

func (s *OperationLogStore) List(ctx context.Context, page, pageSize int, username, method, path string, startTime, endTime *time.Time) ([]*OperationLog, int64, error) {
	var list []model.OperationLogPO
	var count int64

	db := s.data.DB(ctx).Model(&model.OperationLogPO{})
	if username != "" {
		db = db.Where("username LIKE ?", "%"+username+"%")
	}
	if method != "" {
		db = db.Where("method = ?", method)
	}
	if path != "" {
		db = db.Where("path LIKE ?", "%"+path+"%")
	}
	if startTime != nil {
		db = db.Where("created_at >= ?", *startTime)
	}
	if endTime != nil {
		db = db.Where("created_at <= ?", *endTime)
	}

	if err := datainfra.Paginate(db, page, pageSize, "id DESC", &list, &count); err != nil {
		return nil, 0, err
	}

	logs := make([]*OperationLog, 0, len(list))
	for i := range list {
		logs = append(logs, operationLogFromPO(&list[i]))
	}
	return logs, count, nil
}

func (s *OperationLogStore) Delete(ctx context.Context, id int64) error {
	return s.data.DB(ctx).Delete(&model.OperationLogPO{}, id).Error
}

func (s *OperationLogStore) BatchDelete(ctx context.Context, ids []int64) error {
	return s.data.DB(ctx).Where("id IN ?", ids).Delete(&model.OperationLogPO{}).Error
}

func operationLogFromPO(o *model.OperationLogPO) *OperationLog {
	return &OperationLog{
		ID:             o.ID,
		UserID:         o.UserID,
		Username:       o.Username,
		Method:         o.Method,
		Path:           o.Path,
		IP:             o.IP,
		UserAgent:      o.UserAgent,
		RequestBody:    o.RequestBody,
		ResponseStatus: o.ResponseStatus,
		LatencyMs:      o.LatencyMs,
		CreatedAt:      o.CreatedAt,
	}
}

package audit

import (
	"context"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
)

// ErrorLog 错误日志视图/传输结构。
type ErrorLog struct {
	ID           int64     `json:"id"`
	UserID       int64     `json:"user_id"`
	Username     string    `json:"username"`
	Method       string    `json:"method"`
	Path         string    `json:"path"`
	ErrorMessage string    `json:"error_message"`
	Stack        string    `json:"stack"`
	Status       int8      `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ErrorLogStore 错误日志存储实现。
type ErrorLogStore struct {
	data *datainfra.Data
}

func NewErrorLogStore(d *datainfra.Data) *ErrorLogStore {
	return &ErrorLogStore{data: d}
}

func (s *ErrorLogStore) Create(ctx context.Context, log *model.ErrorLogPO) error {
	return s.data.DB(ctx).Create(log).Error
}

func (s *ErrorLogStore) List(ctx context.Context, page, pageSize int, username, path string, status int8) ([]*ErrorLog, int64, error) {
	var list []model.ErrorLogPO
	var count int64

	db := s.data.DB(ctx).Model(&model.ErrorLogPO{})
	if username != "" {
		db = db.Where("username LIKE ?", "%"+username+"%")
	}
	if path != "" {
		db = db.Where("path LIKE ?", "%"+path+"%")
	}
	if status != 0 {
		db = db.Where("status = ?", status)
	}

	if err := datainfra.Paginate(db, page, pageSize, "id DESC", &list, &count); err != nil {
		return nil, 0, err
	}

	logs := make([]*ErrorLog, 0, len(list))
	for i := range list {
		logs = append(logs, errorLogFromPO(&list[i]))
	}
	return logs, count, nil
}

func (s *ErrorLogStore) UpdateStatus(ctx context.Context, id int64, status int8) error {
	return s.data.DB(ctx).Model(&model.ErrorLogPO{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"status": status,
		}).Error
}

func (s *ErrorLogStore) Delete(ctx context.Context, id int64) error {
	return s.data.DB(ctx).Delete(&model.ErrorLogPO{}, id).Error
}

func (s *ErrorLogStore) BatchDelete(ctx context.Context, ids []int64) error {
	return s.data.DB(ctx).Where("id IN ?", ids).Delete(&model.ErrorLogPO{}).Error
}

func errorLogFromPO(e *model.ErrorLogPO) *ErrorLog {
	return &ErrorLog{
		ID:           e.ID,
		UserID:       e.UserID,
		Username:     e.Username,
		Method:       e.Method,
		Path:         e.Path,
		ErrorMessage: e.ErrorMessage,
		Stack:        e.Stack,
		Status:       e.Status,
		CreatedAt:    e.CreatedAt,
		UpdatedAt:    e.UpdatedAt,
	}
}

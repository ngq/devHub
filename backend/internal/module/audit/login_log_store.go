package audit

import (
	"context"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
)

const (
	LoginStatusSuccess int8 = 1
	LoginStatusFail    int8 = 2
)

// LoginLog 登录日志视图/传输结构。
type LoginLog struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Username  string    `json:"username"`
	IP        string    `json:"ip"`
	Location  string    `json:"location"`
	UserAgent string    `json:"user_agent"`
	Status    int8      `json:"status"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

// LoginLogStore 登录日志存储实现。
type LoginLogStore struct {
	data *datainfra.Data
}

func NewLoginLogStore(d *datainfra.Data) *LoginLogStore {
	return &LoginLogStore{data: d}
}

func (s *LoginLogStore) Create(ctx context.Context, log *model.LoginLogPO) error {
	return s.data.DB(ctx).Create(log).Error
}

func (s *LoginLogStore) List(ctx context.Context, page, pageSize int, username, ip string, status int8, startTime, endTime *time.Time) ([]*LoginLog, int64, error) {
	var list []model.LoginLogPO
	var count int64

	db := s.data.DB(ctx).Model(&model.LoginLogPO{})
	if username != "" {
		db = db.Where("username LIKE ?", "%"+username+"%")
	}
	if ip != "" {
		db = db.Where("ip = ?", ip)
	}
	if status != 0 {
		db = db.Where("status = ?", status)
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

	logs := make([]*LoginLog, 0, len(list))
	for i := range list {
		logs = append(logs, loginLogFromPO(&list[i]))
	}
	return logs, count, nil
}

func (s *LoginLogStore) Delete(ctx context.Context, id int64) error {
	return s.data.DB(ctx).Delete(&model.LoginLogPO{}, id).Error
}

func (s *LoginLogStore) BatchDelete(ctx context.Context, ids []int64) error {
	return s.data.DB(ctx).Where("id IN ?", ids).Delete(&model.LoginLogPO{}).Error
}

func loginLogFromPO(l *model.LoginLogPO) *LoginLog {
	return &LoginLog{
		ID:        l.ID,
		UserID:    l.UserID,
		Username:  l.Username,
		IP:        l.IP,
		Location:  l.Location,
		UserAgent: l.UserAgent,
		Status:    l.Status,
		Message:   l.Message,
		CreatedAt: l.CreatedAt,
	}
}

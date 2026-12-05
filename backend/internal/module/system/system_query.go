package system

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"github.com/ngq/admin-platform/internal/pkg/datainfra"
)

// DashboardData 仪表盘统计视图。
type DashboardData struct {
	UserCount   int64 `json:"user_count"`
	RoleCount   int64 `json:"role_count"`
	MenuCount   int64 `json:"menu_count"`
	APICount    int64 `json:"api_count"`
	OnlineCount int64 `json:"online_count"`
	LogCount    int64 `json:"log_count"`
}

// SystemInfoData 系统运行信息视图。
type SystemInfoData struct {
	GoVersion    string `json:"go_version"`
	NumGoroutine int    `json:"num_goroutine"`
	NumCPU       int    `json:"num_cpu"`
	StartTime    string `json:"start_time"`
	Uptime       string `json:"uptime"`
}

// SystemQuery 只读聚合查询（CQRS 读端，直查库快速投影）。
type SystemQuery struct {
	data      *datainfra.Data
	startTime time.Time
}

func NewSystemQuery(d *datainfra.Data) *SystemQuery {
	return &SystemQuery{
		data:      d,
		startTime: time.Now(),
	}
}

func (q *SystemQuery) GetDashboard(ctx context.Context) (*DashboardData, error) {
	db := q.data.DB(ctx)
	data := &DashboardData{}

	if err := db.Table("sys_users").Count(&data.UserCount).Error; err != nil {
		return nil, fmt.Errorf("获取用户统计失败: %w", err)
	}
	if err := db.Table("sys_roles").Count(&data.RoleCount).Error; err != nil {
		return nil, fmt.Errorf("获取角色统计失败: %w", err)
	}
	if err := db.Table("sys_menus").Count(&data.MenuCount).Error; err != nil {
		return nil, fmt.Errorf("获取菜单统计失败: %w", err)
	}
	if err := db.Table("sys_apis").Count(&data.APICount).Error; err != nil {
		return nil, fmt.Errorf("获取API统计失败: %w", err)
	}

	todayStart := time.Now().Truncate(24 * time.Hour)
	if err := db.Table("sys_operation_logs").Where("created_at >= ?", todayStart).Count(&data.LogCount).Error; err != nil {
		return nil, fmt.Errorf("获取日志统计失败: %w", err)
	}

	thirtyMinAgo := time.Now().Add(-30 * time.Minute)
	if err := db.Table("sys_operation_logs").
		Select("COUNT(DISTINCT username)").
		Where("created_at >= ?", thirtyMinAgo).
		Scan(&data.OnlineCount).Error; err != nil {
		return nil, fmt.Errorf("获取在线用户统计失败: %w", err)
	}

	return data, nil
}

func (q *SystemQuery) GetSystemInfo(_ context.Context) (*SystemInfoData, error) {
	uptime := time.Since(q.startTime)
	return &SystemInfoData{
		GoVersion:    runtime.Version(),
		NumGoroutine: runtime.NumGoroutine(),
		NumCPU:       runtime.NumCPU(),
		StartTime:    q.startTime.Format("2006-01-02 15:04:05"),
		Uptime:       fmt.Sprintf("%.0f小时%.0f分钟", uptime.Hours(), uptime.Minutes()-uptime.Hours()*60),
	}, nil
}

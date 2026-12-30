package iam

import (
	"context"
	"slices"

	"github.com/ngq/admin-platform/internal/pkg/errors"
)

var perspectiveIDs = [...]string{"product", "designer", "architect", "backend", "frontend", "qa", "manager"}

type perspectivePreferences struct {
	SelectedPerspectives []string `json:"selected_perspectives" gorm:"serializer:json"`
	PrimaryPerspective   *string  `json:"primary_perspective"`
	StartupMode          string   `json:"startup_mode"`
	DefaultPerspectives  []string `json:"default_perspectives" gorm:"serializer:json"`
	DefaultPrimary       *string  `json:"default_primary"`
	OnboardingCompleted  bool     `json:"onboarding_completed"`
	Revision             int64    `json:"revision"`
}

type perspectivePatch struct {
	expected          *int64
	selected          []string
	primary           *string
	setPrimary        bool // An explicit null clears the primary; omission preserves it.
	startupMode       *string
	defaults          []string
	defaultPrimary    *string
	setDefaultPrimary bool
	completed         *bool
}

func validPerspectiveGroup(ids []string, primary *string) bool {
	if len(ids) == 0 {
		return primary == nil
	}
	if len(ids) > len(perspectiveIDs) || primary == nil || !slices.Contains(ids, *primary) {
		return false
	}
	for i, id := range ids {
		if !slices.Contains(perspectiveIDs[:], id) || slices.Contains(ids[:i], id) {
			return false
		}
	}
	return true
}

func (p perspectivePatch) validate() error {
	if p.expected == nil || *p.expected < 0 {
		return errors.BadRequest("请提供非负整数 expected_revision")
	}
	if (p.selected != nil) != p.setPrimary || (p.defaults != nil) != p.setDefaultPrimary || (p.startupMode != nil) != p.setDefaultPrimary {
		return errors.BadRequest("请完整提交当前工作视角或启动偏好")
	}
	if p.selected == nil && p.startupMode == nil && p.completed == nil {
		return errors.BadRequest("请至少修改一项工作视角偏好")
	}
	if !validPerspectiveGroup(p.selected, p.primary) || !validPerspectiveGroup(p.defaults, p.defaultPrimary) {
		return errors.BadRequest("工作视角包含无效或重复的岗位，或主岗位与所选岗位不符")
	}
	if p.startupMode != nil && *p.startupMode != "fixed" && (*p.startupMode != "last" || len(p.defaults) != 0) {
		return errors.BadRequest("启动方式无效或与默认工作视角不符")
	}
	return nil
}

type PerspectiveService struct {
	store *PerspectiveStore
}

func NewPerspectiveService(store *PerspectiveStore) *PerspectiveService {
	return &PerspectiveService{store: store}
}

func (s *PerspectiveService) get(ctx context.Context, userID int64) (*perspectivePreferences, error) {
	prefs, err := s.store.get(ctx, userID)
	if err != nil {
		return nil, errors.InternalError("读取工作视角偏好失败")
	}
	if prefs == nil {
		prefs = &perspectivePreferences{SelectedPerspectives: []string{}, StartupMode: "last", DefaultPerspectives: []string{}}
	}
	return prefs, nil
}

func (s *PerspectiveService) save(ctx context.Context, userID int64, patch perspectivePatch) (*perspectivePreferences, error) {
	if err := patch.validate(); err != nil {
		return nil, err
	}
	prefs, err := s.store.save(ctx, userID, patch)
	if err != nil {
		return nil, errors.InternalError("保存工作视角偏好失败")
	}
	if prefs == nil {
		return nil, errors.Conflict("工作视角偏好已变更，请重新加载后确认")
	}
	return prefs, nil
}

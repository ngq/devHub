package iam

import (
	"context"
	"encoding/json"

	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"gorm.io/gorm"
)

type PerspectiveStore struct {
	data *datainfra.Data
}

func NewPerspectiveStore(data *datainfra.Data) *PerspectiveStore {
	return &PerspectiveStore{data: data}
}

const perspectiveColumns = `selected_perspectives, primary_perspective, startup_mode,
	default_perspectives, default_primary, onboarding_completed, revision`

func scanPerspective(query *gorm.DB) (*perspectivePreferences, error) {
	var prefs perspectivePreferences
	result := query.Scan(&prefs)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	return &prefs, nil
}

func (s *PerspectiveStore) get(ctx context.Context, userID int64) (*perspectivePreferences, error) {
	return scanPerspective(s.data.DB(ctx).Raw(`SELECT `+perspectiveColumns+` FROM dh_user_perspective WHERE user_id = ?`, userID))
}

// SQL NULL means omitted; a supplied empty list must reach PostgreSQL as [].
func perspectiveListJSON(ids []string) (any, error) {
	if ids == nil {
		return nil, nil
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	// Bind one value, not a slice that GORM expands inside COALESCE(...).
	return string(raw), nil
}

func (s *PerspectiveStore) save(ctx context.Context, userID int64, p perspectivePatch) (*perspectivePreferences, error) {
	selected, err := perspectiveListJSON(p.selected)
	if err != nil {
		return nil, err
	}
	defaults, err := perspectiveListJSON(p.defaults)
	if err != nil {
		return nil, err
	}
	db := s.data.DB(ctx)
	if *p.expected == 0 {
		return scanPerspective(db.Raw(`INSERT INTO dh_user_perspective
			(user_id, selected_perspectives, primary_perspective, startup_mode,
			 default_perspectives, default_primary, onboarding_completed)
			VALUES (?, COALESCE(?::jsonb, '[]'), ?, COALESCE(?, 'last'), COALESCE(?::jsonb, '[]'), ?, COALESCE(?, false))
			ON CONFLICT (user_id) DO NOTHING RETURNING `+perspectiveColumns,
			userID, selected, p.primary, p.startupMode, defaults, p.defaultPrimary, p.completed))
	}
	return scanPerspective(db.Raw(`UPDATE dh_user_perspective SET
		selected_perspectives = COALESCE(?::jsonb, selected_perspectives),
		primary_perspective = CASE WHEN ? THEN ? ELSE primary_perspective END,
		startup_mode = COALESCE(?, startup_mode),
		default_perspectives = COALESCE(?::jsonb, default_perspectives),
		default_primary = CASE WHEN ? THEN ? ELSE default_primary END,
		onboarding_completed = onboarding_completed OR COALESCE(?, false),
		revision = revision + 1, updated_at = now()
		WHERE user_id = ? AND revision = ? RETURNING `+perspectiveColumns,
		selected, p.setPrimary, p.primary, p.startupMode, defaults, p.setDefaultPrimary, p.defaultPrimary,
		p.completed, userID, *p.expected))
}

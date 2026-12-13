package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/wefantasy/cliphub/internal/domain"
)

// SettingsRepo persists the singleton AppSettings configuration in SQLite.
type SettingsRepo struct {
	db *DB
}

// NewSettingsRepo constructs a SettingsRepo backed by db.
func NewSettingsRepo(db *DB) *SettingsRepo {
	return &SettingsRepo{db: db}
}

// GetSettings loads AppSettings from SQLite, returning DefaultAppSettings() if none have been saved yet.
func (r *SettingsRepo) GetSettings(ctx context.Context) (domain.AppSettings, error) {
	var raw string
	err := r.db.sql.QueryRowContext(ctx, `SELECT settings_json FROM app_settings WHERE id = 1`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DefaultAppSettings(), nil
	}
	if err != nil {
		return domain.AppSettings{}, fmt.Errorf("storage: query app settings: %w", err)
	}

	// Start from defaults so newly introduced fields get sensible baseline values.
	settings := domain.DefaultAppSettings()
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return domain.AppSettings{}, fmt.Errorf("storage: unmarshal app settings: %w", err)
	}
	return settings, nil
}

// HasSettings reports whether settings have ever been persisted (false on first launch).
func (r *SettingsRepo) HasSettings(ctx context.Context) (bool, error) {
	var n int
	if err := r.db.sql.QueryRowContext(ctx, `SELECT COUNT(1) FROM app_settings WHERE id = 1`).Scan(&n); err != nil {
		return false, fmt.Errorf("storage: query app settings: %w", err)
	}
	return n > 0, nil
}

// SaveSettings persists the singleton AppSettings row and updates its UpdatedAt timestamp.
func (r *SettingsRepo) SaveSettings(ctx context.Context, settings domain.AppSettings) (domain.AppSettings, error) {
	settings.UpdatedAt = time.Now().UTC()
	data, err := json.Marshal(settings)
	if err != nil {
		return domain.AppSettings{}, fmt.Errorf("storage: marshal app settings: %w", err)
	}

	_, err = r.db.sql.ExecContext(ctx, `
		INSERT INTO app_settings (id, settings_json, updated_at)
		VALUES (1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			settings_json = excluded.settings_json,
			updated_at = excluded.updated_at
	`, string(data), formatTime(settings.UpdatedAt))
	if err != nil {
		return domain.AppSettings{}, fmt.Errorf("storage: save app settings: %w", err)
	}
	return settings, nil
}

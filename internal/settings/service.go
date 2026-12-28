// Package settings mengelola preferensi global aplikasi (tema, status sidebar,
// dan workspace aktif terakhir) secara persisten melalui Repository.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ThemeMode menentukan mode tampilan antarmuka aplikasi.
type ThemeMode string

const (
	ThemeSystem ThemeMode = "system"
	ThemeLight  ThemeMode = "light"
	ThemeDark   ThemeMode = "dark"
)

const (
	keyThemeMode        = "theme_mode"
	keySidebarCollapsed = "sidebar_collapsed"
	keyLastWorkspaceID  = "last_active_workspace_id"
	keyTagFilterMode    = "tag_filter_mode"
)

// TagFilterMode menentukan logika kombinasi filter multi-tag.
type TagFilterMode string

const (
	TagFilterAND TagFilterMode = "and"
	TagFilterOR  TagFilterMode = "or"
)

// ErrInvalidThemeMode dikembalikan saat nilai theme_mode berada di luar system/light/dark.
var ErrInvalidThemeMode = errors.New("settings: mode tema harus 'system', 'light', atau 'dark'")

// ErrInvalidTagFilterMode dikembalikan saat nilai tag_filter_mode berada di luar and/or.
var ErrInvalidTagFilterMode = errors.New("settings: mode filter tag harus 'and' atau 'or'")

// Repository adalah interface consumer-side untuk membaca/menyimpan pasangan key-JSON di app_settings.
type Repository interface {
	Get(ctx context.Context, key string) (valueJSON string, found bool, err error)
	Set(ctx context.Context, key, valueJSON, updatedAt string) error
}

// Service menyediakan akses bertipe atas pengaturan global Dokeenly.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService membuat Service settings baru dengan Repository yang diberikan.
func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
		now:  time.Now,
	}
}

// GetThemeMode membaca preferensi mode tema (default ThemeSystem).
func (s *Service) GetThemeMode(ctx context.Context) (ThemeMode, error) {
	raw, ok, err := s.repo.Get(ctx, keyThemeMode)
	if err != nil {
		return ThemeSystem, err
	}
	if !ok || raw == "" {
		return ThemeSystem, nil
	}
	var mode ThemeMode
	if err := json.Unmarshal([]byte(raw), &mode); err != nil {
		return ThemeSystem, fmt.Errorf("settings: gagal decode %s: %w", keyThemeMode, err)
	}
	if !isValidThemeMode(mode) {
		return ThemeSystem, nil
	}
	return mode, nil
}

// SetThemeMode memvalidasi lalu menyimpan preferensi mode tema.
func (s *Service) SetThemeMode(ctx context.Context, mode ThemeMode) error {
	if !isValidThemeMode(mode) {
		return ErrInvalidThemeMode
	}
	return s.setJSON(ctx, keyThemeMode, mode)
}

// GetSidebarCollapsed membaca status sidebar terlipat/terbuka (default false).
func (s *Service) GetSidebarCollapsed(ctx context.Context) (bool, error) {
	raw, ok, err := s.repo.Get(ctx, keySidebarCollapsed)
	if err != nil || !ok || raw == "" {
		return false, err
	}
	var collapsed bool
	if err := json.Unmarshal([]byte(raw), &collapsed); err != nil {
		return false, fmt.Errorf("settings: gagal decode %s: %w", keySidebarCollapsed, err)
	}
	return collapsed, nil
}

// SetSidebarCollapsed menyimpan status sidebar terlipat/terbuka.
func (s *Service) SetSidebarCollapsed(ctx context.Context, collapsed bool) error {
	return s.setJSON(ctx, keySidebarCollapsed, collapsed)
}

// GetLastWorkspaceID membaca ID workspace aktif terakhir (default "").
func (s *Service) GetLastWorkspaceID(ctx context.Context) (string, error) {
	raw, ok, err := s.repo.Get(ctx, keyLastWorkspaceID)
	if err != nil || !ok || raw == "" {
		return "", err
	}
	var id string
	if err := json.Unmarshal([]byte(raw), &id); err != nil {
		return "", fmt.Errorf("settings: gagal decode %s: %w", keyLastWorkspaceID, err)
	}
	return id, nil
}

// SetLastWorkspaceID menyimpan ID workspace aktif terakhir.
func (s *Service) SetLastWorkspaceID(ctx context.Context, id string) error {
	return s.setJSON(ctx, keyLastWorkspaceID, id)
}

// GetTagFilterMode membaca mode filter multi-tag terakhir (default TagFilterAND).
func (s *Service) GetTagFilterMode(ctx context.Context) (TagFilterMode, error) {
	raw, ok, err := s.repo.Get(ctx, keyTagFilterMode)
	if err != nil || !ok || raw == "" {
		return TagFilterAND, err
	}
	var mode TagFilterMode
	if err := json.Unmarshal([]byte(raw), &mode); err != nil {
		return TagFilterAND, fmt.Errorf("settings: gagal decode %s: %w", keyTagFilterMode, err)
	}
	if mode != TagFilterAND && mode != TagFilterOR {
		return TagFilterAND, nil
	}
	return mode, nil
}

// SetTagFilterMode memvalidasi lalu menyimpan mode filter multi-tag ('and'/'or').
func (s *Service) SetTagFilterMode(ctx context.Context, mode TagFilterMode) error {
	if mode != TagFilterAND && mode != TagFilterOR {
		return ErrInvalidTagFilterMode
	}
	return s.setJSON(ctx, keyTagFilterMode, mode)
}

func (s *Service) setJSON(ctx context.Context, key string, v any) error {
	encoded, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("settings: gagal encode %s: %w", key, err)
	}
	return s.repo.Set(ctx, key, string(encoded), s.now().UTC().Format(time.RFC3339))
}

func isValidThemeMode(m ThemeMode) bool {
	return m == ThemeSystem || m == ThemeLight || m == ThemeDark
}

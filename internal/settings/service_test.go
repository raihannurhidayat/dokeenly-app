package settings

import (
	"context"
	"errors"
	"testing"
)

type fakeRepo struct {
	data map[string]string
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{data: make(map[string]string)}
}

func (f *fakeRepo) Get(_ context.Context, key string) (string, bool, error) {
	v, ok := f.data[key]
	return v, ok, nil
}

func (f *fakeRepo) Set(_ context.Context, key, valueJSON, _ string) error {
	f.data[key] = valueJSON
	return nil
}

func TestSettingsServiceValidationAndPersistence(t *testing.T) {
	ctx := context.Background()
	svc := NewService(newFakeRepo())

	// Default values.
	mode, err := svc.GetThemeMode(ctx)
	if err != nil || mode != ThemeSystem {
		t.Fatalf("default theme harus system, got=%q err=%v", mode, err)
	}
	collapsed, err := svc.GetSidebarCollapsed(ctx)
	if err != nil || collapsed {
		t.Fatalf("default sidebar_collapsed harus false, got=%v err=%v", collapsed, err)
	}

	// Valid theme update.
	if err := svc.SetThemeMode(ctx, ThemeDark); err != nil {
		t.Fatalf("SetThemeMode(dark) gagal: %v", err)
	}
	mode, err = svc.GetThemeMode(ctx)
	if err != nil || mode != ThemeDark {
		t.Fatalf("theme setelah simpan harus dark, got=%q err=%v", mode, err)
	}

	// Invalid theme harus ditolak tanpa menimpa nilai lama.
	if err := svc.SetThemeMode(ctx, ThemeMode("neon")); !errors.Is(err, ErrInvalidThemeMode) {
		t.Fatalf("expected ErrInvalidThemeMode, got=%v", err)
	}
	mode, _ = svc.GetThemeMode(ctx)
	if mode != ThemeDark {
		t.Fatalf("nilai lama harus tetap dark, got=%q", mode)
	}

	// Sidebar & last workspace persistence.
	if err := svc.SetSidebarCollapsed(ctx, true); err != nil {
		t.Fatalf("SetSidebarCollapsed gagal: %v", err)
	}
	if got, _ := svc.GetSidebarCollapsed(ctx); !got {
		t.Fatalf("sidebar_collapsed harus true")
	}

	if err := svc.SetLastWorkspaceID(ctx, "ws-123"); err != nil {
		t.Fatalf("SetLastWorkspaceID gagal: %v", err)
	}
	if got, _ := svc.GetLastWorkspaceID(ctx); got != "ws-123" {
		t.Fatalf("last_active_workspace_id harus ws-123, got=%q", got)
	}

	// Tag filter mode default 'and', validasi & persistensi.
	if got, err := svc.GetTagFilterMode(ctx); err != nil || got != TagFilterAND {
		t.Fatalf("default tag_filter_mode harus 'and', got=%q err=%v", got, err)
	}
	if err := svc.SetTagFilterMode(ctx, TagFilterOR); err != nil {
		t.Fatalf("SetTagFilterMode(or) gagal: %v", err)
	}
	if got, _ := svc.GetTagFilterMode(ctx); got != TagFilterOR {
		t.Fatalf("tag_filter_mode harus 'or', got=%q", got)
	}
	if err := svc.SetTagFilterMode(ctx, TagFilterMode("xor")); !errors.Is(err, ErrInvalidTagFilterMode) {
		t.Fatalf("expected ErrInvalidTagFilterMode, got=%v", err)
	}
}

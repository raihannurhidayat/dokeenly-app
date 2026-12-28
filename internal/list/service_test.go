package list

import (
	"context"
	"errors"
	"sort"
	"testing"
)

type fakeListRepo struct {
	items map[string]List
}

func newFakeListRepo() *fakeListRepo {
	return &fakeListRepo{items: make(map[string]List)}
}

func (f *fakeListRepo) ListActiveByWorkspace(_ context.Context, workspaceID string) ([]ListWithCount, error) {
	var out []ListWithCount
	for _, l := range f.items {
		if l.WorkspaceID == workspaceID && l.ArchivedAt == nil {
			out = append(out, ListWithCount{List: l})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rank < out[j].Rank })
	return out, nil
}

func (f *fakeListRepo) GetByID(_ context.Context, workspaceID, listID string) (List, error) {
	l, ok := f.items[listID]
	if !ok || l.WorkspaceID != workspaceID {
		return List{}, ErrNotFound
	}
	return l, nil
}

func (f *fakeListRepo) Create(_ context.Context, l List) error {
	f.items[l.ID] = l
	return nil
}

func (f *fakeListRepo) Update(_ context.Context, l List) error {
	f.items[l.ID] = l
	return nil
}

func (f *fakeListRepo) UpdateRank(_ context.Context, workspaceID, listID, rank, updatedAt string) error {
	l, ok := f.items[listID]
	if !ok || l.WorkspaceID != workspaceID {
		return ErrNotFound
	}
	l.Rank = rank
	l.UpdatedAt = updatedAt
	f.items[listID] = l
	return nil
}

func (f *fakeListRepo) Delete(_ context.Context, workspaceID, listID string) error {
	l, ok := f.items[listID]
	if !ok || l.WorkspaceID != workspaceID {
		return ErrNotFound
	}
	delete(f.items, listID)
	return nil
}

func (f *fakeListRepo) CountActiveTasksInList(_ context.Context, _, _ string) (int, error) {
	return 0, nil
}

func (f *fakeListRepo) GetSmartCounts(_ context.Context, _, _ string) (SmartCounts, error) {
	return SmartCounts{}, nil
}

func (f *fakeListRepo) ListTasksForView(_ context.Context, _ TaskViewFilter) ([]TaskSummary, error) {
	return nil, nil
}

func (f *fakeListRepo) ListTagsByWorkspace(_ context.Context, _ string) ([]TagSummary, error) {
	return nil, nil
}

func TestListServiceGuardsAndIsolation(t *testing.T) {
	ctx := context.Background()
	repo := newFakeListRepo()
	repo.items["inbox-1"] = List{
		ID:          "inbox-1",
		WorkspaceID: "ws-1",
		Name:        "Inbox",
		IsInbox:     true,
		DefaultView: ViewList,
		Rank:        "a0",
	}
	svc := NewService(repo)

	// AC-012: Inbox tidak boleh dihapus.
	if err := svc.Delete(ctx, "ws-1", "inbox-1"); !errors.Is(err, ErrInboxProtected) {
		t.Fatalf("expected ErrInboxProtected, got %v", err)
	}

	// Buat list kustom di ws-1.
	l1, err := svc.Create(ctx, CreateInput{WorkspaceID: "ws-1", Name: "Tugas Akhir", DefaultView: ViewKanban})
	if err != nil {
		t.Fatalf("Create list gagal: %v", err)
	}
	if l1.IsInbox || l1.DefaultView != ViewKanban {
		t.Fatalf("unexpected list state: %+v", l1)
	}

	// Isolasi lintas workspace: akses dari ws-2 ditolak ErrNotFound.
	if _, err := svc.Update(ctx, "ws-2", l1.ID, UpdateInput{Name: "Hack", DefaultView: ViewList}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound saat akses lintas workspace, got %v", err)
	}

	// Hapus list kustom di ws-1 berhasil.
	if err := svc.Delete(ctx, "ws-1", l1.ID); err != nil {
		t.Fatalf("Delete list kustom gagal: %v", err)
	}
}

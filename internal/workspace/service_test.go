package workspace

import (
	"context"
	"errors"
	"sort"
	"testing"
)

type fakeWorkspaceRepo struct {
	items       map[string]Workspace
	inboxes     map[string]InboxSeed
	dueCounts   map[string]int
	impact      map[string]ImpactStats
	failNextUpd error
}

func newFakeWorkspaceRepo() *fakeWorkspaceRepo {
	return &fakeWorkspaceRepo{
		items:     make(map[string]Workspace),
		inboxes:   make(map[string]InboxSeed),
		dueCounts: make(map[string]int),
		impact:    make(map[string]ImpactStats),
	}
}

func (f *fakeWorkspaceRepo) ListActive(_ context.Context) ([]Workspace, error) {
	out := make([]Workspace, 0, len(f.items))
	for _, w := range f.items {
		if w.ArchivedAt == nil {
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Rank != out[j].Rank {
			return out[i].Rank < out[j].Rank
		}
		return out[i].CreatedAt < out[j].CreatedAt
	})
	return out, nil
}

func (f *fakeWorkspaceRepo) GetByID(_ context.Context, id string) (Workspace, error) {
	w, ok := f.items[id]
	if !ok || w.ArchivedAt != nil {
		return Workspace{}, ErrNotFound
	}
	return w, nil
}

func (f *fakeWorkspaceRepo) CreateWithInbox(_ context.Context, w Workspace, inbox InboxSeed) error {
	f.items[w.ID] = w
	f.inboxes[w.ID] = inbox
	return nil
}

func (f *fakeWorkspaceRepo) Update(_ context.Context, w Workspace) error {
	if f.failNextUpd != nil {
		err := f.failNextUpd
		f.failNextUpd = nil
		return err
	}
	f.items[w.ID] = w
	return nil
}

func (f *fakeWorkspaceRepo) UpdateRank(_ context.Context, id, rank, updatedAt string) error {
	w, ok := f.items[id]
	if !ok {
		return ErrNotFound
	}
	w.Rank = rank
	w.UpdatedAt = updatedAt
	f.items[id] = w
	return nil
}

func (f *fakeWorkspaceRepo) ArchiveOrDelete(_ context.Context, id string, hardDelete bool, archivedAt string) error {
	w, ok := f.items[id]
	if !ok {
		return ErrNotFound
	}
	if hardDelete {
		delete(f.items, id)
		return nil
	}
	w.ArchivedAt = &archivedAt
	f.items[id] = w
	return nil
}

func (f *fakeWorkspaceRepo) CountDueByWorkspace(_ context.Context, _ string) (map[string]int, error) {
	return f.dueCounts, nil
}

func (f *fakeWorkspaceRepo) CountImpact(_ context.Context, id string) (ImpactStats, error) {
	return f.impact[id], nil
}

func TestWorkspaceServiceLifecycleAndGuards(t *testing.T) {
	ctx := context.Background()
	repo := newFakeWorkspaceRepo()
	svc := NewService(repo)

	// AC-006: EnsureDefaultWorkspace membuat "Pribadi" + "Inbox".
	defWS, err := svc.EnsureDefaultWorkspace(ctx)
	if err != nil {
		t.Fatalf("EnsureDefaultWorkspace gagal: %v", err)
	}
	if defWS.Name != "Pribadi" || !defWS.IsDefault {
		t.Fatalf("expected Pribadi default workspace, got %+v", defWS)
	}
	if inbox, ok := repo.inboxes[defWS.ID]; !ok || inbox.Name != "Inbox" {
		t.Fatalf("expected Inbox seed untuk workspace default, got %+v", inbox)
	}

	// AC-009: Tidak boleh menghapus workspace terakhir.
	if _, err := svc.ArchiveOrDelete(ctx, defWS.ID, false); !errors.Is(err, ErrLastWorkspace) {
		t.Fatalf("expected ErrLastWorkspace, got %v", err)
	}

	// AC-007: Buat workspace baru beserta Inbox.
	kuliah, err := svc.Create(ctx, CreateInput{Name: "  Kuliah  "})
	if err != nil {
		t.Fatalf("Create Kuliah gagal: %v", err)
	}
	if kuliah.Name != "Kuliah" {
		t.Fatalf("nama harus di-trim: %q", kuliah.Name)
	}
	if _, ok := repo.inboxes[kuliah.ID]; !ok {
		t.Fatalf("Inbox tidak otomatis dibuat untuk Kuliah")
	}

	// Validasi nama kosong.
	if _, err := svc.Create(ctx, CreateInput{Name: "   "}); !errors.Is(err, ErrEmptyName) {
		t.Fatalf("expected ErrEmptyName, got %v", err)
	}

	// Reorder: pindahkan Kuliah sebelum Pribadi.
	newRank, err := svc.Reorder(ctx, kuliah.ID, "", defWS.Rank)
	if err != nil || newRank >= defWS.Rank {
		t.Fatalf("Reorder gagal: newRank=%q defRank=%q err=%v", newRank, defWS.Rank, err)
	}

	// Hapus Kuliah ketika ada 2 workspace mengembalikan fallback ke Pribadi.
	fallback, err := svc.ArchiveOrDelete(ctx, kuliah.ID, false)
	if err != nil || fallback != defWS.ID {
		t.Fatalf("expected fallback=%q, got=%q err=%v", defWS.ID, fallback, err)
	}
}

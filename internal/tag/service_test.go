package tag

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type fakeTagRepo struct {
	items map[string]Tag
}

func newFakeTagRepo() *fakeTagRepo {
	return &fakeTagRepo{items: make(map[string]Tag)}
}

func (f *fakeTagRepo) ListByWorkspace(_ context.Context, workspaceID string) ([]TagWithCount, error) {
	var out []TagWithCount
	for _, t := range f.items {
		if t.WorkspaceID == workspaceID {
			out = append(out, TagWithCount{Tag: t})
		}
	}
	return out, nil
}

func (f *fakeTagRepo) GetByID(_ context.Context, workspaceID, tagID string) (Tag, error) {
	t, ok := f.items[tagID]
	if !ok || t.WorkspaceID != workspaceID {
		return Tag{}, ErrNotFound
	}
	return t, nil
}

func (f *fakeTagRepo) GetByNormalizedName(_ context.Context, workspaceID, norm string) (Tag, bool, error) {
	for _, t := range f.items {
		if t.WorkspaceID == workspaceID && t.NormalizedName == norm {
			return t, true, nil
		}
	}
	return Tag{}, false, nil
}

func (f *fakeTagRepo) Create(_ context.Context, t Tag) error {
	f.items[t.ID] = t
	return nil
}

func (f *fakeTagRepo) Update(_ context.Context, t Tag) error {
	f.items[t.ID] = t
	return nil
}

func (f *fakeTagRepo) Delete(_ context.Context, workspaceID, tagID string) error {
	t, ok := f.items[tagID]
	if !ok || t.WorkspaceID != workspaceID {
		return ErrNotFound
	}
	delete(f.items, tagID)
	return nil
}

func TestTagServiceDuplicateCaseInsensitivePerWorkspace(t *testing.T) {
	ctx := context.Background()
	svc := NewService(newFakeTagRepo())

	if _, err := svc.Create(ctx, "ws-kuliah", "Urgent", ""); err != nil {
		t.Fatalf("create pertama gagal: %v", err)
	}
	if _, err := svc.Create(ctx, "ws-kuliah", "urgent", ""); !errors.Is(err, ErrDuplicateTag) {
		t.Fatalf("expected ErrDuplicateTag, got %v", err)
	}
	if _, err := svc.Create(ctx, "ws-bekerja", "urgent", ""); err != nil {
		t.Fatalf("tag sama di workspace lain harus diizinkan: %v", err)
	}
}

func TestParseInlineHashtagsIgnoresURLFragment(t *testing.T) {
	clean, tags := ParseInlineHashtags("Kumpul laporan https://kampus.id#bab1 #uts #Prioritas")
	wantTags := []string{"uts", "Prioritas"}
	if !slices.Equal(tags, wantTags) {
		t.Fatalf("tags = %v; want %v", tags, wantTags)
	}
	if clean != "Kumpul laporan https://kampus.id#bab1" {
		t.Fatalf("clean = %q", clean)
	}

	clean2, tags2 := ParseInlineHashtags("#kerja Selesaikan #Kerja #review_2")
	if !slices.Equal(tags2, []string{"kerja", "review_2"}) {
		t.Fatalf("tags2 = %v", tags2)
	}
	if clean2 != "Selesaikan" {
		t.Fatalf("clean2 = %q", clean2)
	}
}

package task

import (
	"context"
	"errors"
	"testing"
)

func TestTaskValidationAndLikeEscape(t *testing.T) {
	ctx := context.Background()
	svc := NewService(nil)

	if _, err := svc.Create(ctx, CreateInput{WorkspaceID: "ws", ListID: "l", Title: "   "}); !errors.Is(err, ErrEmptyTitle) {
		t.Fatalf("expected ErrEmptyTitle, got %v", err)
	}
	badTime := "25:99"
	if _, err := svc.Create(ctx, CreateInput{WorkspaceID: "ws", ListID: "l", Title: "Ok", DueTime: &badTime}); !errors.Is(err, ErrInvalidDueTime) {
		t.Fatalf("expected ErrInvalidDueTime, got %v", err)
	}
	badDate := "28-12-2026"
	if _, err := svc.Create(ctx, CreateInput{WorkspaceID: "ws", ListID: "l", Title: "Ok", DueDate: &badDate}); !errors.Is(err, ErrInvalidDueDate) {
		t.Fatalf("expected ErrInvalidDueDate, got %v", err)
	}

	// Wildcard escape check.
	if got := EscapeLikePattern(`a%b_c\d`); got != `%a\%b\_c\\d%` {
		t.Fatalf("EscapeLikePattern = %q", got)
	}
}

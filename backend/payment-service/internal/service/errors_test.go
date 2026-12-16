package service

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrorKinds(t *testing.T) {
	tests := []struct {
		err  error
		kind Kind
	}{
		{invalid("a"), KindInvalid},
		{forbidden("b"), KindForbidden},
		{notFound("c"), KindNotFound},
		{conflict("d"), KindConflict},
		{unavailable("e"), KindUnavailable},
	}
	for _, tt := range tests {
		got, ok := KindOf(fmt.Errorf("wrapped: %w", tt.err))
		if !ok || got != tt.kind {
			t.Fatalf("KindOf(%v) = %v, %v; want %v", tt.err, got, ok, tt.kind)
		}
	}
	if tt := invalid("bad field"); tt.Error() != "bad field" {
		t.Fatalf("Error() = %q", tt.Error())
	}
	if _, ok := KindOf(errors.New("unexpected")); ok {
		t.Fatal("unexpected errors have no kind")
	}
}

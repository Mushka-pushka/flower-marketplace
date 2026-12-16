package service

import (
	"errors"
	"strings"
	"testing"
)

var errBoom = errors.New("boom")

func TestInvalidInput(t *testing.T) {
	err := invalidInput("name is required")
	if !errors.Is(err, ErrInvalidInput) || err.Error() != "invalid input: name is required" {
		t.Fatalf("got %v", err)
	}
}

func TestRequireText(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		max     int
		want    string
		wantErr bool
	}{
		{"trims", "  Розы ", 10, "Розы", false},
		{"empty", "", 10, "", true},
		{"only spaces", "   ", 10, "", true},
		{"exactly the limit", "абвгд", 5, "абвгд", false},
		{"over the limit counts characters, not bytes", "абвгде", 5, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := requireText("name", tt.in, tt.max)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Fatalf("got %q, %v", got, err)
			}
			if tt.wantErr && !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("error must wrap ErrInvalidInput: %v", err)
			}
		})
	}
}

func TestLimitText(t *testing.T) {
	if got, err := limitText("unit", "  ", 5); err != nil || got != "" {
		t.Fatalf("an empty value is allowed: %q %v", got, err)
	}
	if got, err := limitText("unit", " шт ", 5); err != nil || got != "шт" {
		t.Fatalf("got %q %v", got, err)
	}
	if _, err := limitText("unit", "123456", 5); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("got %v", err)
	}
}

func TestNormalizePage(t *testing.T) {
	tests := []struct {
		name                  string
		limit, offset         int
		wantLimit, wantOffset int
	}{
		{"defaults", 0, 0, 20, 0},
		{"negative limit", -1, 5, 20, 5},
		{"capped", 500, 0, 100, 0},
		{"negative offset", 10, -7, 10, 0},
		{"unchanged", 30, 60, 30, 60},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			limit, offset := normalizePage(tt.limit, tt.offset, 20, 100)
			if limit != tt.wantLimit || offset != tt.wantOffset {
				t.Fatalf("got %d, %d", limit, offset)
			}
		})
	}
}

func TestNormalizeTags(t *testing.T) {
	got, err := normalizeTags([]string{" Розы ", "РОЗЫ", "", "  ", "пионы"})
	if err != nil || len(got) != 2 || got[0] != "розы" || got[1] != "пионы" {
		t.Fatalf("got %v %v", got, err)
	}
	if got, err := normalizeTags(nil); err != nil || len(got) != 0 {
		t.Fatalf("got %v %v", got, err)
	}
	if _, err := normalizeTags([]string{strings.Repeat("я", maxTagLength+1)}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("a long tag: %v", err)
	}

	many := make([]string, 0, maxTags+1)
	for i := 0; i <= maxTags; i++ {
		many = append(many, strings.Repeat("a", i+1))
	}
	if _, err := normalizeTags(many); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("too many tags: %v", err)
	}
}

func TestGenerateSlug(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"russian with a number", "Букет Роз 25!", "buket-roz-25"},
		{"yo and shch", "Ёлка щётка", "elka-shchetka"},
		{"hard and soft signs vanish", "Объект Соль", "obekt-sol"},
		{"latin", "Rose Bouquet", "rose-bouquet"},
		{"foreign letters are replaced", "café", "caf"},
		{"only symbols", "!!!", ""},
		{"empty", "", ""},
		{"long names are cut without a trailing dash", strings.Repeat("а", 99) + " б", strings.Repeat("a", 99)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := generateSlug(tt.in)
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
			if got != "" && !slugPattern.MatchString(got) {
				t.Fatalf("slug %q does not match the slug pattern", got)
			}
		})
	}

	long := generateSlug(strings.Repeat("а", 200))
	if len(long) != maxSlugLen {
		t.Fatalf("length = %d, want %d", len(long), maxSlugLen)
	}
}

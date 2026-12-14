package service

import (
	"strings"
	"testing"
)

func TestNormalizeCity(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"  Минск ", "Минск", false},
		{"Нижний   Новгород", "Нижний Новгород", false},
		{"", "", false},
		{"   ", "", false},
		{strings.Repeat("я", 101), "", true},
		{"Минск\x00", "", true},
	}
	for _, tc := range cases {
		got, err := normalizeCity(tc.in)
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Errorf("normalizeCity(%q) = %q, %v; want %q, error=%v", tc.in, got, err, tc.want, tc.wantErr)
		}
	}
}

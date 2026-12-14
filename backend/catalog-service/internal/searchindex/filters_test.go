package searchindex

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

func TestFilterConditionsUseArguments(t *testing.T) {
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	lowest := 10.0
	req := &models.SearchRequest{
		Tags:     []string{"розы", "8 марта"},
		Category: "roses",
		City:     "бобруйск",
		MinPrice: &lowest,
	}
	sql := strings.Join(filterConditions(req, arg), " AND ")
	if strings.Contains(sql, "розы") || strings.Contains(sql, "roses") || strings.Contains(sql, "марта") || strings.Contains(sql, "бобруйск") {
		t.Errorf("user values must be passed as arguments: %s", sql)
	}
	if len(args) != 5 {
		t.Errorf("want 5 arguments, got %v", args)
	}
}

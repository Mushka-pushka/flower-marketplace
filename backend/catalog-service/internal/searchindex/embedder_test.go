package searchindex

import (
	"math"
	"strings"
	"testing"
)

func TestVectorLiteral(t *testing.T) {
	v := make([]float32, EmbeddingDim)
	v[0], v[1] = 0.5, -0.25
	got, err := vectorLiteral(v)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "[0.500000,-0.250000,0.000000") || !strings.HasSuffix(got, "]::FLOAT[384]") {
		t.Errorf("unexpected literal %.60s", got)
	}
	v[2] = float32(math.NaN())
	if _, err := vectorLiteral(v); err == nil {
		t.Error("NaN must be rejected")
	}
}

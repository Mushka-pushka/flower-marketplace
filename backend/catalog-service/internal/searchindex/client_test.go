package searchindex

import (
	"reflect"
	"testing"
)

func TestTerms(t *testing.T) {
	if got, want := terms(`Красные "розы", 8 марта!`), []string{"красные", "розы", "8", "марта"}; !reflect.DeepEqual(got, want) {
		t.Errorf("terms = %v, want %v", got, want)
	}
	if got, want := terms("букет для мамы на 8 марта"), []string{"букет", "мамы", "8", "марта"}; !reflect.DeepEqual(got, want) {
		t.Errorf("stop words must be dropped: %v, want %v", got, want)
	}
	if got, want := terms("для на"), []string{"для", "на"}; !reflect.DeepEqual(got, want) {
		t.Errorf("a query of stop words must stay: %v, want %v", got, want)
	}
	if got := terms(`!!! "" ()`); len(got) != 0 {
		t.Errorf("punctuation only must give no terms, got %v", got)
	}
	if got := terms("один два три четыре пять шесть семь восемь девять десять"); len(got) != maxTerms {
		t.Errorf("terms must be limited to %d, got %d", maxTerms, len(got))
	}
}

func TestFuzzyDistance(t *testing.T) {
	cases := map[string]int{"ро": 0, "роза": 1, "тюльпаны": 2, "хризантемы": 2}
	for word, want := range cases {
		if got := fuzzyDistance(word); got != want {
			t.Errorf("fuzzyDistance(%q) = %d, want %d", word, got, want)
		}
	}
}

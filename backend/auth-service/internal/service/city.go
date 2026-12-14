package service

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxCityLen = 100

// normalizeCity trims the city, collapses inner whitespace and checks its length.
// An empty city is valid and means "not set".
func normalizeCity(raw string) (string, error) {
	city := strings.Join(strings.Fields(raw), " ")
	if utf8.RuneCountInString(city) > maxCityLen {
		return "", invalidInput(fmt.Sprintf("city must be at most %d characters", maxCityLen))
	}
	for _, r := range city {
		if unicode.IsControl(r) {
			return "", invalidInput("city contains invalid characters")
		}
	}
	return city, nil
}

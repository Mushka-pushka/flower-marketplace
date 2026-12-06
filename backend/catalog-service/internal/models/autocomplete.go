package models

// Types of search suggestions.
const (
	SuggestionProduct  = "product"
	SuggestionCategory = "category"
	SuggestionTag      = "tag"
)

// AutocompleteSuggestion is a single search suggestion.
type AutocompleteSuggestion struct {
	Text  string `json:"text" example:"Розы красные"`
	Type  string `json:"type" enums:"product,category,tag"`
	Slug  string `json:"slug,omitempty" example:"rozy-krasnye"`
	Score int    `json:"score"`
}

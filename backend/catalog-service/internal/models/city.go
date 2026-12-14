package models

// City is a city of verified shops with the number of their storefront products.
type City struct {
	Name          string `json:"name" example:"Минск"`
	ProductsCount int64  `json:"products_count" example:"12"`
}

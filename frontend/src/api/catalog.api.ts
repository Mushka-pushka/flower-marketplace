import client from './client'

export interface Category {
  id: string
  name: string
  slug: string
  description?: string
  parent_id?: string
  image_url?: string
  sort_order: number
  created_at: string
  product_count?: number // только при with_count=true
}

export interface Product {
  id: string
  shop_id: string
  shop_name?: string
  category_id: string
  name: string
  slug: string
  description: string
  price: number
  old_price?: number
  stock: number
  unit: string
  packaging?: string
  tags: string[]
  is_active: boolean
  is_featured: boolean
  rating: number
  views_count: number
  images?: string[]
  created_at: string
  updated_at: string
}

export type SortBy = 'relevance' | 'price_asc' | 'price_desc' | 'rating' | 'newest'

export interface SearchResponse {
  items: Product[]
  total: number
  limit: number
  offset: number
  query?: string
  tags_used?: string[]
  sort_by?: string
  has_more: boolean
}

export interface AutocompleteSuggestion {
  text: string
  type: 'product' | 'category' | 'tag'
  slug: string
  score: number
}

export interface City {
  name: string
  products_count: number
}

export interface DeliveryAddress {
  id: string
  user_id: string
  name: string
  address: string
  entrance?: string
  floor?: string
  intercom?: string
  comment?: string
  is_default: boolean
  created_at: string
  updated_at: string
}

export type AddressInput = {
  name: string
  address: string
  entrance?: string
  floor?: string
  intercom?: string
  comment?: string
  is_default?: boolean
}

export interface Review {
  id: string
  product_id: string
  user_id: string
  order_id?: string | null
  rating: number
  comment: string
  is_approved: boolean
  reply?: string | null
  reply_created_at?: string | null
  reply_updated_at?: string | null
  user_name?: string
  user_avatar?: string
  product_name?: string
  shop_id?: string
  created_at: string
  updated_at?: string
}
export type ReviewWithReply = Review

export interface CartItem {
  id: string
  user_id: string
  product_id: string
  quantity: number
  product_name: string
  product_price: number
  product_image?: string
  total_price: number
  created_at: string
  updated_at: string
}

export interface FavoriteItem {
  id: string
  product_id: string
  product_name: string
  product_price: number
  product_image?: string
  product_slug: string
  created_at: string
}

// ---- Каталог ----
export const getCategories = async (withCount = false): Promise<Category[]> =>
  (await client.get('/catalog/categories', { params: { with_count: withCount || undefined } })).data

export const searchProducts = async (params: {
  q?: string
  category?: string // slug категории
  city?: string
  tags?: string
  min_price?: number
  max_price?: number
  sort_by?: SortBy
  limit?: number
  offset?: number
}): Promise<SearchResponse> => (await client.get('/catalog/search', { params })).data

// принимает UUID или slug
export const getProductById = async (idOrSlug: string): Promise<Product> =>
  (await client.get(`/catalog/products/${idOrSlug}`)).data

export const getAutocomplete = async (query: string, limit?: number): Promise<AutocompleteSuggestion[]> =>
  (await client.get('/catalog/autocomplete', { params: { q: query, limit } })).data

export const getCities = async (): Promise<City[]> => (await client.get('/catalog/cities')).data

// ---- Адреса ----
export const getAddresses = async (): Promise<DeliveryAddress[]> =>
  (await client.get('/catalog/addresses')).data
export const createAddress = async (data: AddressInput): Promise<DeliveryAddress> =>
  (await client.post('/catalog/addresses', data)).data
export const updateAddress = async (id: string, data: AddressInput): Promise<DeliveryAddress> =>
  (await client.put(`/catalog/addresses/${id}`, data)).data
export const deleteAddress = async (id: string): Promise<void> => {
  await client.delete(`/catalog/addresses/${id}`)
}
export const setDefaultAddress = async (id: string): Promise<void> => {
  await client.put(`/catalog/addresses/${id}/default`)
}

// ---- Корзина (на сервере) ----
export const getCart = async (): Promise<{ items: CartItem[]; total: number }> =>
  (await client.get('/catalog/cart')).data
export const addToCart = async (productId: string, quantity = 1): Promise<void> => {
  await client.post('/catalog/cart/items', { product_id: productId, quantity })
}
export const setCartQuantity = async (productId: string, quantity: number): Promise<void> => {
  await client.put(`/catalog/cart/items/${productId}`, { quantity })
}
export const removeFromCart = async (productId: string): Promise<void> => {
  await client.delete(`/catalog/cart/items/${productId}`)
}

// ---- Избранное (на сервере) ----
export const getFavorites = async (): Promise<FavoriteItem[]> =>
  (await client.get('/catalog/favorites')).data
export const getFavoriteStatus = async (productId: string): Promise<boolean> =>
  (await client.get(`/catalog/favorites/${productId}`)).data.is_favorite
export const addFavorite = async (productId: string): Promise<void> => {
  await client.put(`/catalog/favorites/${productId}`)
}
export const removeFavorite = async (productId: string): Promise<void> => {
  await client.delete(`/catalog/favorites/${productId}`)
}

// ---- Отзывы ----
export const getProductReviews = async (
  productId: string,
  params?: { limit?: number; offset?: number },
): Promise<Review[]> => (await client.get(`/catalog/products/${productId}/reviews`, { params })).data

export const getMyReviews = async (): Promise<Review[]> =>
  (await client.get('/catalog/reviews/me')).data

export const createReview = async (data: {
  product_id: string
  rating: number
  comment: string
  order_id?: string
}): Promise<Review> => {
  const { product_id, ...body } = data
  return (await client.post(`/catalog/products/${product_id}/reviews`, body)).data
}

export const updateReview = async (
  reviewId: string,
  data: { rating: number; comment: string },
): Promise<Review> => (await client.put(`/catalog/reviews/${reviewId}`, data)).data

export const deleteReview = async (reviewId: string): Promise<void> => {
  await client.delete(`/catalog/reviews/${reviewId}`)
}

// ---- Продавец: товары ----
export type UpdateProductPayload = Partial<{
  name: string
  description: string
  category_id: string
  price: number
  old_price: number
  // снимает старую цену; old_price при этом не передаётся
  clear_old_price: boolean
  stock: number
  unit: string
  packaging: string
  tags: string[]
  is_active: boolean
  is_featured: boolean
}> 

export const getSellerProducts = async (): Promise<Product[]> =>
  (await client.get('/catalog/seller/products')).data

// multipart: name, description, category_id, price, old_price, stock, unit, packaging, tags, is_featured, images[]
export const createSellerProduct = async (data: FormData): Promise<Product> =>
  (await client.post('/catalog/seller/products', data)).data

export const updateSellerProduct = async (id: string, data: UpdateProductPayload): Promise<Product> =>
  (await client.patch(`/catalog/seller/products/${id}`, data)).data

export const replaceProductImages = async (id: string, files: File[]): Promise<Product> => {
  const form = new FormData()
  files.forEach((f) => form.append('images', f))
  return (await client.put(`/catalog/seller/products/${id}/images`, form)).data
}

export const deleteSellerProduct = async (id: string): Promise<void> => {
  await client.delete(`/catalog/seller/products/${id}`)
}

// ---- Продавец: отзывы ----
export const getSellerReviews = async (params?: { limit?: number; offset?: number }): Promise<{
  reviews: Review[]; total: number; limit: number; offset: number; has_more: boolean
}> => (await client.get('/catalog/seller/reviews', { params })).data

// один PUT и для добавления, и для изменения ответа
export const setReviewReply = async (reviewId: string, text: string): Promise<Review> =>
  (await client.put(`/catalog/seller/reviews/${reviewId}/reply`, { text })).data
export const addReplyToReview = setReviewReply
export const updateReplyOnReview = setReviewReply

export const deleteReplyFromReview = async (reviewId: string): Promise<void> => {
  await client.delete(`/catalog/seller/reviews/${reviewId}/reply`)
}

// ---- Админ: категории ----
export type CategoryInput = {
  name: string
  slug: string
  description?: string
  parent_id?: string | null
  sort_order?: number
}

// Для админки (возвращает категории с product_count)
export const adminGetCategories = async (): Promise<Category[]> =>
  (await client.get('/admin/categories')).data

export const createCategory = async (data: CategoryInput): Promise<Category> =>
  (await client.post('/admin/categories', data)).data

export const updateCategory = async (id: string, data: CategoryInput): Promise<Category> =>
  (await client.put(`/admin/categories/${id}`, data)).data

export const deleteCategory = async (id: string): Promise<void> => {
  await client.delete(`/admin/categories/${id}`)
}
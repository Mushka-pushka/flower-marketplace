import client from './client'

// Типы
export interface User {
  id: string
  email: string
  first_name: string
  last_name: string
  phone: string
  role: string
  is_active: boolean
  created_at: string
  updated_at: string
}

export interface SellerWithShop {
  shop_id: string
  shop_name: string
  shop_description?: string
  is_verified: boolean
  rating: number
  user_id: string
  email: string
  phone: string
  first_name: string
  last_name: string
  is_active: boolean
  created_at: string
}

export interface UsersListResponse {
  users: User[]
  total: number
  limit: number
  offset: number
}

// Статистика
export interface AdminStats {
  total_users: number
  users_by_role: Record<string, number>
  total_shops: number
  verified_shops: number
  total_orders: number
  orders_by_status: Record<string, number>
  total_revenue: number
  platform_revenue: number
  total_products: number
  active_products: number
  total_categories: number
}

export interface DailyStat {
  date: string
  orders_count: number
  revenue: number
}

// УПРАВЛЕНИЕ ПОЛЬЗОВАТЕЛЯМИ
export const adminGetUsers = async (params?: {
  search?: string
  role?: string
  is_active?: boolean
  limit?: number
  offset?: number
}): Promise<UsersListResponse> => {
  const response = await client.get('/admin/users/list', { params })
  return response.data
}

export const adminUpdateUserStatus = async (userId: string, isActive: boolean): Promise<void> => {
  await client.put('/admin/users/status', { user_id: userId, is_active: isActive })
}

// УПРАВЛЕНИЕ ПРОДАВЦАМИ
export const adminGetSellers = async (params?: { verified?: boolean }): Promise<SellerWithShop[]> => {
  const response = await client.get('/admin/sellers', { params })
  return response.data
}

export const adminVerifySeller = async (shopId: string, verify: boolean): Promise<void> => {
  await client.put('/admin/sellers/verify', { shop_id: shopId, verify })
}

// УПРАВЛЕНИЕ МАГАЗИНОМ (ДЛЯ ПРОДАВЦА)
export interface ShopInfo {
  id: string
  name: string
  city?: string
  is_verified: boolean
  rating: number
}

export interface UpdatedShop {
  shop_id: string
  shop_name: string
  shop_city?: string
}

// city: не передан — город не меняется, пустая строка — город очищается
export const updateShop = async (data: { name: string; city?: string }): Promise<UpdatedShop> => {
  const response = await client.put('/admin/shop', data)
  return response.data
}

export const updateShopName = (name: string): Promise<UpdatedShop> => updateShop({ name })

export const getShopInfo = async (): Promise<ShopInfo> => {
  const response = await client.get('/admin/shop')
  return response.data
}

// СТАТИСТИКА (АДМИН)
export const adminGetStats = async (): Promise<AdminStats> => {
  const response = await client.get('/admin/stats')
  return response.data
}

// Дневная статистика для графиков
export const adminGetDailyStats = async (days: number = 30): Promise<DailyStat[]> => {
  const response = await client.get('/admin/stats/daily', { params: { days } })
  return response.data
}

export const requestShopVerification = async (): Promise<void> => {
  await client.post('/admin/shop/request-verification')
}
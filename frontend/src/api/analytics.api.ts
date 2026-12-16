import client from './client'

export interface SellerAnalytics {
  total_orders: number; total_revenue: number
  completed_orders: number; cancelled_orders: number; average_order_sum: number
}
export interface StatusStat { status: string; count: number }
export interface PopularProduct {
  product_id: string; product_name: string
  total_sold: number; total_revenue: number; orders_count: number
}
export interface SalesDay { date: string; orders_count: number; revenue: number }

export interface TrendPoint {
  date: string
  orders_count: number
  revenue: number
  running_revenue: number
  moving_average_7d: number
}

export const ORDER_STATUSES = [
  'pending', 'paid', 'confirmed', 'preparing', 'packing', 'delivery', 'delivered', 'cancelled',
] as const
export type OrderStatus = (typeof ORDER_STATUSES)[number]

export interface StatusDay {
  date: string
  counts: Record<OrderStatus, number>
}

export type SalesLevel = 'category' | 'city' | 'total'
export interface CitySalesRow {
  level: SalesLevel
  city: string | null
  category: string | null
  orders_count: number
  revenue: number
}

export const getSellerAnalytics = async (): Promise<SellerAnalytics> =>
  (await client.get('/analytics/seller')).data
export const getStatusStats = async (): Promise<StatusStat[]> =>
  (await client.get('/analytics/statuses')).data ?? []
export const getPopularProducts = async (limit = 5): Promise<PopularProduct[]> =>
  (await client.get('/analytics/popular', { params: { limit } })).data ?? []
export const getSalesDynamics = async (days = 30): Promise<SalesDay[]> =>
  (await client.get('/analytics/dynamics', { params: { days } })).data ?? []

export const getSellerTrend = async (days = 30): Promise<TrendPoint[]> =>
  (await client.get('/analytics/seller/trend', { params: { days } })).data ?? []
export const getStatusDays = async (days = 30): Promise<StatusDay[]> =>
  (await client.get('/analytics/seller/status-days', { params: { days } })).data ?? []
export const getSalesByCity = async (days = 30): Promise<CitySalesRow[]> =>
  (await client.get('/analytics/admin/sales-by-city', { params: { days } })).data ?? []
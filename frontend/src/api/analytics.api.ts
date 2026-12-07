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

export const getSellerAnalytics = async (): Promise<SellerAnalytics> =>
  (await client.get('/analytics/seller')).data
export const getStatusStats = async (): Promise<StatusStat[]> =>
  (await client.get('/analytics/statuses')).data ?? []
export const getPopularProducts = async (limit = 5): Promise<PopularProduct[]> =>
  (await client.get('/analytics/popular', { params: { limit } })).data ?? []
export const getSalesDynamics = async (days = 30): Promise<SalesDay[]> =>
  (await client.get('/analytics/dynamics', { params: { days } })).data ?? []
import client from './client'

export type OrderStatusValue =
  | 'pending' | 'paid' | 'confirmed' | 'preparing'
  | 'packing' | 'delivery' | 'delivered' | 'cancelled'

export type SellerStatusValue = 'confirmed' | 'preparing' | 'packing' | 'delivery' | 'delivered'

export interface Order {
  id: string
  customer_id: string
  shop_id: string
  shop_name?: string
  delivery_address_id: string
  payment_type_id: number
  total_amount: number
  commission: number
  delivery_date: string | null
  delivery_time: string
  comment: string
  current_status: OrderStatusValue
  created_at: string
  updated_at: string
  // только в GET /orders/shop
  customer_first_name?: string
  customer_last_name?: string
  customer_email?: string
  customer_phone?: string
  delivery_address?: string
  product_names?: string
}

export interface OrderItem {
  id: string
  order_id: string
  product_id: string
  product_name?: string
  quantity: number
  price: number
  total: number
  packaging: string
  created_at: string
}

export interface OrderStatus {
  id: string
  order_id: string
  status: string
  changed_by: string
  comment: string
  created_at: string
}

export interface OrderDetails {
  order: Order
  items: OrderItem[]
  statuses: OrderStatus[]
  customer_first_name?: string
  customer_last_name?: string
  customer_email?: string
  customer_phone?: string
  delivery_address?: {
    address: string
    entrance?: string
    floor?: string
    intercom?: string
    comment?: string
  }
}

export interface OrderItemWithStatus {
  id: string
  order_id: string
  product_id: string
  product_name: string
  product_price: number
  quantity: number
  total: number
  order_status: string
  shop_id: string
  shop_name?: string
  delivery_date: string | null
  delivery_time: string
  comment: string
  created_at: string
  updated_at: string
}

type CreateOrderPayload = {
  delivery_address_id: string
  payment_type_id: number
  comment?: string
  items: { product_id: string; quantity: number }[]
  shop_id?: string // устарело: бэкенд поле не принимает, отбрасываем
}

export const createOrder = async ({ shop_id: _shopId, ...body }: CreateOrderPayload): Promise<Order> =>
  (await client.post('/orders', body)).data

// customerId оставлен только для совместимости со страницами: бэкенд берёт пользователя из JWT
export const getMyOrders = async (_customerId?: string): Promise<Order[]> =>
  (await client.get('/orders')).data

export const getMyOrderItems = async (): Promise<OrderItemWithStatus[]> =>
  (await client.get('/orders/items')).data

export const getOrderDetails = async (orderId: string): Promise<OrderDetails> =>
  (await client.get(`/orders/${orderId}`)).data

export const canReviewProduct = async (productId: string): Promise<boolean> => {
  try {
    return (await client.get('/orders/can-review', { params: { product_id: productId } })).data.can_review
  } catch {
    return false
  }
}

// shopId оставлен для совместимости: магазин берётся из JWT продавца
export const getShopOrders = async (_shopId?: string): Promise<Order[]> =>
  (await client.get('/orders/shop')).data

export const updateOrderStatus = async (data: {
  order_id: string
  status: SellerStatusValue
  comment?: string
}): Promise<void> => {
  const { order_id, ...body } = data
  await client.put(`/orders/${order_id}/status`, body)
}

// разрешено только в статусах pending, paid, confirmed
export const cancelOrder = async (orderId: string): Promise<void> => {
  await client.post(`/orders/${orderId}/cancel`)
}
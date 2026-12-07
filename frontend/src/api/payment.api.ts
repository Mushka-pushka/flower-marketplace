import client from './client'
import type { AxiosRequestConfig } from 'axios'

export type PaymentStatus = 'pending' | 'completed' | 'failed' | 'cancelled' | 'refunded'

export interface Payment {
  id: string
  order_id: string
  customer_id: string
  amount: number
  currency: string
  status: PaymentStatus
  payment_method: 'card' | 'cash'
  provider: string
  transaction_id?: string
  card_brand?: string
  card_last4?: string
  failure_code?: string
  failure_message?: string
  attempts: number
  payment_url?: string
  expires_at?: string
  completed_at?: string
  refunded_at?: string
  created_at: string
  updated_at: string
}

export interface CardData {
  card_number: string
  exp_month: number
  exp_year: number
  cvc: string
  cardholder_name?: string
}

// сумму бэкенд берёт из заказа, поле amount не отправляем
export const createPayment = async (data: {
  order_id: string
  payment_method: 'card' | 'cash'
  amount?: number
}): Promise<Payment> => {
  const { amount: _amount, ...body } = data
  return (await client.post('/payments', body)).data
}

// Шаг 2 для карты. Отказ банка приходит как 200 со status 'failed' и failure_code,
// всегда проверяйте status в ответе, а не только отсутствие исключения.
export const payWithCard = async (paymentId: string, card: CardData): Promise<Payment> =>
  (await client.post(`/payments/${paymentId}/pay`, card)).data

export const getPaymentStatus = async (paymentId: string): Promise<Payment> =>
  (await client.get(`/payments/${paymentId}`)).data

// Теперь принимает config (например, { silent: true })
export const getPaymentByOrder = async (orderId: string, config?: AxiosRequestConfig): Promise<Payment> =>
  (await client.get(`/payments/order/${orderId}`, config)).data

export interface PendingPayment { orderId: string; paymentId: string; amount: number }
export interface PendingCheckout { payments: PendingPayment[]; productIds: string[] }
export const PENDING_CHECKOUT_KEY = 'flower_pending_checkout'
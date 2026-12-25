import client from './client'

export type NotificationType =
  | 'order_created'
  | 'order_paid'
  | 'order_cancelled'
  | 'order_status_changed'

export interface Notification {
  id: string
  order_id: string
  type: NotificationType
  title: string
  message: string
  read_at?: string | null
  created_at: string
}

// silent: колокольчик опрашивает сервер в фоне, всплывающие ошибки здесь не нужны
export const getNotifications = async (): Promise<Notification[]> =>
  (await client.get('/notifications', { silent: true })).data

export const getUnreadCount = async (): Promise<number> =>
  (await client.get('/notifications/unread-count', { silent: true })).data.count

export const markNotificationRead = async (id: string): Promise<void> => {
  await client.post(`/notifications/${id}/read`, null, { silent: true })
}

export const markAllNotificationsRead = async (): Promise<void> => {
  await client.post('/notifications/read-all')
}
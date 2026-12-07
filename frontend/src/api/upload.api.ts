import client from './client'
import type { User } from './auth.api'

// Бэкенд возвращает обновлённый профиль целиком. Content-Type не задаём:
// браузер сам добавит boundary для multipart.
export const uploadAvatar = async (file: File): Promise<User> => {
  const formData = new FormData()
  formData.append('avatar', file)
  return (await client.post<User>('/auth/avatar', formData, {
    headers: { 'Content-Type': undefined },
  })).data
}
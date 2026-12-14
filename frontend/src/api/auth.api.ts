import client from './client'
import { clearSession, getRefreshToken, saveTokens, saveUser } from './session'

// Типы для ответов
export interface User {
  id: string
  email: string
  phone: string
  first_name: string
  last_name: string
  role: 'customer' | 'seller' | 'admin'
  is_active: boolean
  avatar_url?: string
  shop_id?: string
  shop_name?: string
  created_at: string
}

export interface LoginResponse {
  access_token: string
  refresh_token: string
  token_type: string
  expires_in: number
  user: User
}

export interface RegisterRequest {
  email: string
  password: string
  first_name: string
  last_name: string
  phone?: string
  role?: 'customer' | 'seller'
  city?: string
}

// Регистрация
export const register = async (data: RegisterRequest): Promise<User> =>
  (await client.post('/auth/register', data, { silent: true })).data

// Вход (с сохранением токенов и пользователя в localStorage)
export const login = async (email: string, password: string): Promise<LoginResponse> => {
  const { data } = await client.post<LoginResponse>('/auth/login', { email, password }, { silent: true })
  saveTokens(data.access_token, data.refresh_token)
  saveUser(data.user)
  return data
}

// Выход
export const logout = async () => {
  const refreshToken = getRefreshToken()
  try {
    if (refreshToken) {
      await client.post('/auth/logout', { refresh_token: refreshToken })
    }
  } catch {
    // сессия всё равно очищается локально
  } finally {
    clearSession()
  }
}

// Получение профиля
export const getProfile = async (): Promise<User> => {
  const response = await client.get('/auth/me')
  return response.data
}

// Обновление профиля
export const updateProfile = async (data: Partial<User>): Promise<User> => {
  const response = await client.put('/auth/profile', data)
  return response.data
}

// Смена пароля
export const changePassword = async (oldPassword: string, newPassword: string): Promise<void> => {
  await client.put('/auth/password', { old_password: oldPassword, new_password: newPassword })
}
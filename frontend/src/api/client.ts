import axios, { type AxiosError, type InternalAxiosRequestConfig } from 'axios'
import { toast } from 'react-hot-toast'
import { API_BASE_URL } from '../constants'
import {
  AUTH_EXPIRED_EVENT, clearSession, getAccessToken, getRefreshToken, saveTokens,
} from './session'

// Расширяем типы Axios, чтобы можно было передавать silent: true в конфиг запроса
declare module 'axios' {
  export interface AxiosRequestConfig {
    silent?: boolean
  }
  export interface InternalAxiosRequestConfig {
    silent?: boolean
  }
}

const client = axios.create({
  baseURL: API_BASE_URL,
  headers: { 'Content-Type': 'application/json' },
})

const AUTH_URLS = ['/auth/login', '/auth/register', '/auth/refresh']
type RetryConfig = InternalAxiosRequestConfig & { _retry?: boolean }
type ApiError = { error?: string; message?: string }

let refreshPromise: Promise<string> | null = null

const refreshAccessToken = (): Promise<string> => {
  if (!refreshPromise) {
    const refreshToken = getRefreshToken()
    if (!refreshToken) return Promise.reject(new Error('No refresh token'))
    refreshPromise = axios
      .post(`${API_BASE_URL}/auth/refresh`, { refresh_token: refreshToken })
      .then(({ data }) => {
        saveTokens(data.access_token, data.refresh_token)
        return data.access_token as string
      })
      .finally(() => { refreshPromise = null })
  }
  return refreshPromise
}

client.interceptors.request.use((config) => {
  const token = getAccessToken()
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

client.interceptors.response.use(
  (response) => response,
  async (error: AxiosError<ApiError>) => {
    const original = error.config as RetryConfig | undefined
    const status = error.response?.status
    const isAuthCall = AUTH_URLS.some((u) => original?.url?.includes(u))

    // Обработка 401 (истек access_token)
    if (status === 401 && original && !original._retry && !isAuthCall) {
      original._retry = true
      try {
        const token = await refreshAccessToken()
        original.headers.Authorization = `Bearer ${token}`
        return client(original)
      } catch (refreshError) {
        clearSession()
        window.dispatchEvent(new Event(AUTH_EXPIRED_EVENT))
        toast.error('Сессия истекла. Пожалуйста, войдите заново.')
        return Promise.reject(refreshError)
      }
    }

    // Формируем сообщение об ошибке
    const message = !error.response
      ? 'Нет связи с сервером'
      : status === 413
        ? 'Слишком большой запрос'
        : error.response.data?.error || error.response.data?.message
          || 'Произошла ошибка. Попробуйте позже.'

    // Показываем тост, только если запрос не помечен как silent
    if (!original?.silent) {
      toast.error(message)
    }
    
    return Promise.reject(error)
  },
)

export default client
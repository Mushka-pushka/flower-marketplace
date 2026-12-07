import { STORAGE_KEYS } from '../constants'

export const AUTH_EXPIRED_EVENT = 'auth:expired'
export const AUTH_TOKENS_EVENT = 'auth:tokens'

export const getAccessToken = () => localStorage.getItem(STORAGE_KEYS.ACCESS_TOKEN)
export const getRefreshToken = () => localStorage.getItem(STORAGE_KEYS.REFRESH_TOKEN)

export const saveTokens = (access: string, refresh: string) => {
  localStorage.setItem(STORAGE_KEYS.ACCESS_TOKEN, access)
  localStorage.setItem(STORAGE_KEYS.REFRESH_TOKEN, refresh)
  window.dispatchEvent(new Event(AUTH_TOKENS_EVENT))
}

export const saveUser = (user: unknown) =>
  localStorage.setItem(STORAGE_KEYS.USER, JSON.stringify(user))

export const getStoredUser = <T,>(): T | null => {
  try {
    const raw = localStorage.getItem(STORAGE_KEYS.USER)
    return raw ? (JSON.parse(raw) as T) : null
  } catch {
    return null
  }
}

export const clearSession = () => {
  localStorage.removeItem(STORAGE_KEYS.ACCESS_TOKEN)
  localStorage.removeItem(STORAGE_KEYS.REFRESH_TOKEN)
  localStorage.removeItem(STORAGE_KEYS.USER)
}

// Полный URL для файлов бэкенда (/uploads/...), которые лежат вне /api/v1
export const assetUrl = (path?: string | null, apiBase = '') =>
  !path ? '' : /^https?:\/\//.test(path) ? path : new URL(apiBase, window.location.origin).origin + path
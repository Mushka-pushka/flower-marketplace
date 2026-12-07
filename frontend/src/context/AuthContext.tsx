import { createContext, useContext, useEffect, useState } from 'react'
import type { ReactNode } from 'react'
import { getProfile, type User } from '../api/auth.api'
import {
  AUTH_EXPIRED_EVENT, 
  AUTH_TOKENS_EVENT, 
  clearSession,
  getAccessToken, 
  getRefreshToken, 
  getStoredUser, 
  saveUser,
} from '../api/session'

interface AuthContextType {
  user: User | null
  token: string | null
  login: (user: User, token: string) => void
  logout: () => void
  isLoading: boolean
  updateUser: (userData: Partial<User>) => void
}

const AuthContext = createContext<AuthContextType | undefined>(undefined)

export const AuthProvider = ({ children }: { children: ReactNode }) => {
  const [user, setUser] = useState<User | null>(null)
  // Инициализируем токен синхронно из localStorage при старте
  const [token, setToken] = useState<string | null>(getAccessToken())
  const [isLoading, setIsLoading] = useState(true)

  useEffect(() => {
    const loadUser = async () => {
      // Если нет ни access, ни refresh токена — сразу завершаем загрузку
      if (!getAccessToken() && !getRefreshToken()) {
        setIsLoading(false)
        return
      }

      try {
        // Пытаемся получить свежий профиль. 
        // Если access истек, axios-интерсептор попытается обновить его по refresh.
        const fresh = await getProfile()
        setUser(fresh)
        saveUser(fresh)
      } catch {
        // Если запрос упал (сессия истекла или сеть пропала)
        // Берем кэшированного пользователя (если сеть пропала) 
        // или null (если сессия истекла и clearSession уже сработал)
        setUser(getStoredUser<User>())
      } finally {
        setToken(getAccessToken())
        setIsLoading(false)
      }
    }

    loadUser()

    // Слушаем события обновления токена (из интерсептора)
    const onTokens = () => setToken(getAccessToken())
    // Слушаем событие полного истечения сессии
    const onExpired = () => {
      setUser(null)
      setToken(null)
    }

    window.addEventListener(AUTH_TOKENS_EVENT, onTokens)
    window.addEventListener(AUTH_EXPIRED_EVENT, onExpired)

    return () => {
      window.removeEventListener(AUTH_TOKENS_EVENT, onTokens)
      window.removeEventListener(AUTH_EXPIRED_EVENT, onExpired)
    }
  }, [])

  const login = (userData: User, tokenData: string) => {
    setUser(userData)
    setToken(tokenData)
    saveUser(userData)
    // saveTokens уже должен был быть вызван в auth.api при логине
  }

  const logout = () => {
    clearSession()
    setUser(null)
    setToken(null)
  }

  const updateUser = (userData: Partial<User>) => {
    if (!user) return
    const updated = { ...user, ...userData }
    setUser(updated)
    saveUser(updated)
  }

  return (
    <AuthContext.Provider value={{ user, token, login, logout, isLoading, updateUser }}>
      {children}
    </AuthContext.Provider>
  )
}

export const useAuth = () => {
  const context = useContext(AuthContext)
  if (!context) throw new Error('useAuth must be used within AuthProvider')
  return context
}
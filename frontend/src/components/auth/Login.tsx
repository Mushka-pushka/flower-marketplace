import { useState } from 'react'
import { Link, Navigate, useLocation, useNavigate } from 'react-router-dom'
import axios from 'axios'
import { FaSignInAlt, FaCheckCircle } from 'react-icons/fa'
import { login } from '../../api/auth.api'
import { useAuth } from '../../context/AuthContext'

const loginError = (err: unknown) => {
  if (axios.isAxiosError(err)) {
    if (!err.response) return 'Нет связи с сервером'
    if (err.response.status === 401) return 'Неверный email или пароль'
    if (err.response.status === 403) return 'Аккаунт заблокирован. Обратитесь в поддержку'
  }
  return 'Не удалось войти. Попробуйте позже'
}

const inputClass =
  'w-full px-4 py-3 border border-gray-200 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition'

const Login = () => {
  const navigate = useNavigate()
  const location = useLocation()
  const { user, login: authLogin } = useAuth()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  const state = location.state as { message?: string; from?: { pathname: string; search?: string } } | null
  const redirectTo = state?.from ? `${state.from.pathname}${state.from.search ?? ''}` : '/'

  if (user) return <Navigate to={redirectTo} replace />

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    setLoading(true)
    try {
      const response = await login(email, password)
      authLogin(response.user, response.access_token)
      navigate(redirectTo, { replace: true })
    } catch (err) {
      setError(loginError(err))
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="max-w-md mx-auto mt-16 bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-8 animate-fade-in-up border border-gray-100 dark:border-gray-700 transition-colors">
      <h2 className="text-3xl font-bold text-[#1C1C1C] dark:text-gray-100 text-center mb-2">Вход</h2>
      <p className="text-center text-gray-400 text-sm mb-6">Войдите в свой аккаунт</p>

      {state?.message && (
        <div className="bg-[#8A9A86]/10 text-[#5E6E5A] dark:text-[#8A9A86] p-3 rounded-lg mb-4 text-sm flex items-center gap-2 border border-[#8A9A86]/30">
          <FaCheckCircle /> {state.message}
        </div>
      )}
      {error && (
        <div className="bg-red-50 dark:bg-red-900/20 text-red-500 dark:text-red-400 p-3 rounded-lg mb-4 text-sm border border-red-100 dark:border-red-800">
          {error}
        </div>
      )}

      <form onSubmit={handleSubmit}>
        <div className="mb-4">
          <label className="block text-[#1C1C1C] dark:text-gray-100 text-sm font-medium mb-1">Email</label>
          <input type="email" autoComplete="email" value={email}
            onChange={(e) => setEmail(e.target.value)} className={inputClass} required />
        </div>
        <div className="mb-6">
          <label className="block text-[#1C1C1C] dark:text-gray-100 text-sm font-medium mb-1">Пароль</label>
          <input type="password" autoComplete="current-password" value={password}
            onChange={(e) => setPassword(e.target.value)} className={inputClass} required />
        </div>
        <button type="submit" disabled={loading}
          className="w-full bg-[#8A9A86] text-white py-3 rounded-xl hover:bg-[#7A8A76] transition flex items-center justify-center gap-2 text-base font-medium disabled:opacity-50">
          <FaSignInAlt /> {loading ? 'Вход...' : 'Войти'}
        </button>
      </form>

      <p className="text-center text-sm text-gray-400 mt-4">
        Нет аккаунта?{' '}
        <Link to="/register" className="text-[#8A9A86] hover:underline font-medium">Зарегистрироваться</Link>
      </p>
    </div>
  )
}

export default Login
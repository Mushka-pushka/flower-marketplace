import { useState } from 'react'
import { useNavigate, Link } from 'react-router-dom'
import { FaUserPlus, FaEye, FaEyeSlash } from 'react-icons/fa'
import axios from 'axios'
import { register, login } from '../../api/auth.api'
import { useAuth } from '../../context/AuthContext'

const Register = () => {
  const navigate = useNavigate()
  const { login: authLogin } = useAuth()
  
  const [form, setForm] = useState({
    email: '',
    password: '',
    confirmPassword: '',
    first_name: '',
    last_name: '',
    phone: '',
    role: 'customer' as 'customer' | 'seller',
    city: '',
  })
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const [showPassword, setShowPassword] = useState(false)
  const [showConfirmPassword, setShowConfirmPassword] = useState(false)
  const [passwordError, setPasswordError] = useState('')

  const handleChange = (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) => {
    setForm({ ...form, [e.target.name]: e.target.value })
    if (e.target.name === 'password' || e.target.name === 'confirmPassword') {
      setPasswordError('')
    }
  }

  const validatePassword = () => {
    if (form.password.length < 6) {
      setPasswordError('Пароль должен содержать минимум 6 символов')
      return false
    }
    if (form.password !== form.confirmPassword) {
      setPasswordError('Пароли не совпадают')
      return false
    }
    return true
  }

  const registerError = (err: unknown) => {
  if (axios.isAxiosError(err) && err.response) {
    const data = err.response.data as { error?: string; code?: number } | undefined
    const msg = (data?.error || '').toLowerCase()
    if (err.response.status === 409) {
      if (msg.includes('phone')) return 'Пользователь с таким телефоном уже зарегистрирован'
      if (msg.includes('email')) return 'Пользователь с таким email уже зарегистрирован'
      return 'Пользователь с такими данными уже зарегистрирован'
    }
    if (err.response.status === 400) return 'Проверьте введённые данные (пароль не короче 6 символов)'
    if (err.response.status === 413) return 'Слишком большой запрос'
  }
  return 'Не удалось зарегистрироваться. Попробуйте позже'
}

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    
    if (!validatePassword()) {
      return
    }

    setLoading(true)

    try {
      await register({
        email: form.email,
        password: form.password,
        first_name: form.first_name,
        last_name: form.last_name,
        phone: form.phone,
        role: form.role,
        city: form.role === 'seller' ? form.city.trim() || undefined : undefined,
      })
      
      try {
        const res = await login(form.email, form.password)
        authLogin(res.user, res.access_token)
        navigate(form.role === 'seller' ? '/profile?tab=shop' : '/', { replace: true })
      } catch {
        navigate('/login', { state: { message: 'Регистрация успешна! Войдите в аккаунт.' } })
      }
    } catch (err) {
      setError(registerError(err))
    } finally {
      setLoading(false)
    }
  }

  const inputClass =
    'w-full px-4 py-3 border border-gray-200 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition'

  return (
    <div className="max-w-md mx-auto mt-16 bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-8 animate-fade-in-up border border-gray-100 dark:border-gray-700 transition-colors">
      <h2 className="text-3xl font-bold text-[#1C1C1C] dark:text-gray-100 text-center mb-2">Регистрация</h2>
      <p className="text-center text-gray-400 text-sm mb-6">Создайте новый аккаунт</p>

      {error && (
        <div className="bg-red-50 dark:bg-red-900/20 text-red-500 dark:text-red-400 p-3 rounded-lg mb-4 text-sm border border-red-100 dark:border-red-800">
          {error}
        </div>
      )}

      {passwordError && (
        <div className="bg-amber-50 dark:bg-amber-900/20 text-amber-700 dark:text-amber-400 p-3 rounded-lg mb-4 text-sm border border-amber-200 dark:border-amber-800">
          {passwordError}
        </div>
      )}

      <form onSubmit={handleSubmit}>
        <div className="mb-4">
          <label className="block text-[#1C1C1C] dark:text-gray-100 text-sm font-medium mb-1">Имя *</label>
          <input
            type="text"
            name="first_name"
            value={form.first_name}
            onChange={handleChange}
            className={inputClass}
            required
          />
        </div>
        <div className="mb-4">
          <label className="block text-[#1C1C1C] dark:text-gray-100 text-sm font-medium mb-1">Фамилия *</label>
          <input
            type="text"
            name="last_name"
            value={form.last_name}
            onChange={handleChange}
            className={inputClass}
            required
          />
        </div>
        <div className="mb-4">
          <label className="block text-[#1C1C1C] dark:text-gray-100 text-sm font-medium mb-1">Email *</label>
          <input
            type="email"
            name="email"
            value={form.email}
            onChange={handleChange}
            className={inputClass}
            required
          />
        </div>
        <div className="mb-4">
          <label className="block text-[#1C1C1C] dark:text-gray-100 text-sm font-medium mb-1">
            Пароль * <span className="text-gray-400 text-xs">(минимум 6 символов)</span>
          </label>
          <div className="relative">
            <input
              type={showPassword ? 'text' : 'password'}
              name="password"
              value={form.password}
              onChange={handleChange}
              className={`${inputClass} pr-12`}
              required
              minLength={6}
            />
            <button
              type="button"
              onClick={() => setShowPassword(!showPassword)}
              className="absolute right-3 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600 dark:hover:text-gray-300"
            >
              {showPassword ? <FaEyeSlash /> : <FaEye />}
            </button>
          </div>
        </div>
        <div className="mb-4">
          <label className="block text-[#1C1C1C] dark:text-gray-100 text-sm font-medium mb-1">Подтвердите пароль *</label>
          <div className="relative">
            <input
              type={showConfirmPassword ? 'text' : 'password'}
              name="confirmPassword"
              value={form.confirmPassword}
              onChange={handleChange}
              className={`${inputClass} pr-12`}
              required
            />
            <button
              type="button"
              onClick={() => setShowConfirmPassword(!showConfirmPassword)}
              className="absolute right-3 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600 dark:hover:text-gray-300"
            >
              {showConfirmPassword ? <FaEyeSlash /> : <FaEye />}
            </button>
          </div>
        </div>
        <div className="mb-4">
          <label className="block text-[#1C1C1C] dark:text-gray-100 text-sm font-medium mb-1">Телефон</label>
          <input
            type="tel"
            name="phone"
            value={form.phone}
            onChange={handleChange}
            placeholder="+375 (29) 123-45-67"
            className={inputClass}
          />
        </div>
        <div className="mb-6">
          <label className="block text-[#1C1C1C] dark:text-gray-100 text-sm font-medium mb-1">Роль</label>
          <select
            name="role"
            value={form.role}
            onChange={handleChange}
            className={`${inputClass} bg-white dark:bg-gray-900`}
          >
            <option value="customer">Покупатель</option>
            <option value="seller">Продавец</option>
          </select>
          
          {form.role === 'seller' && (
            <p className="text-xs text-gray-400 mt-1.5">
              Магазин появится в каталоге после проверки администратором. Заявку можно отправить в настройках магазина.
            </p>
          )}
        </div>
                {form.role === 'seller' && (
          <div className="mb-6">
            <label className="block text-[#1C1C1C] dark:text-gray-100 text-sm font-medium mb-1">Город магазина</label>
            <input
              type="text"
              name="city"
              value={form.city}
              onChange={handleChange}
              maxLength={100}
              placeholder="Например, Минск"
              className={inputClass}
            />
            <p className="text-xs text-gray-400 mt-1.5">
              Покупатели смогут отфильтровать каталог по городу. Город можно изменить в настройках магазина.
            </p>
          </div>
        )}
        <button
          type="submit"
          disabled={loading}
          className="w-full bg-[#8A9A86] text-white py-3 rounded-xl hover:bg-[#7A8A76] transition flex items-center justify-center gap-2 text-base font-medium disabled:opacity-50"
        >
          <FaUserPlus />
          {loading ? 'Регистрация...' : 'Зарегистрироваться'}
        </button>
      </form>

      <p className="text-center text-sm text-gray-400 mt-4">
        Уже есть аккаунт?{' '}
        <Link to="/login" className="text-[#8A9A86] hover:underline font-medium">
          Войти
        </Link>
      </p>
    </div>
  )
}

export default Register
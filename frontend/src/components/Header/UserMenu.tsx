import { useState, useRef, useEffect } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { FaCog, FaSignOutAlt, FaChevronDown, FaUser, FaSun, FaMoon } from 'react-icons/fa'
import { useAuth } from '../../context/AuthContext'
import { useTheme } from '../../context/ThemeContext'

const UserMenu = () => {
  const { user, logout } = useAuth()
  const { theme, toggleTheme } = useTheme()
  const [isOpen, setIsOpen] = useState(false)
  const menuRef = useRef<HTMLDivElement>(null)
  const navigate = useNavigate()

  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(event.target as Node)) {
        setIsOpen(false)
      }
    }
    document.addEventListener('mousedown', handleClickOutside)
    return () => document.removeEventListener('mousedown', handleClickOutside)
  }, [])

  const handleLogout = async () => {
    setIsOpen(false)
    await logout()        
    navigate('/')         
  }

  if (!user) return null

  return (
    <div className="relative ml-2" ref={menuRef}>
      <button
        onClick={() => setIsOpen(!isOpen)}
        className="flex items-center gap-2 text-white/85 hover:text-white hover:bg-white/15 px-3 py-2 rounded-xl transition"
      >
        <div className="w-8 h-8 rounded-full bg-white/20 flex items-center justify-center overflow-hidden">
          {user.avatar_url ? (
            <img src={user.avatar_url} alt="Аватар" className="w-full h-full object-cover" />
          ) : (
            <FaUser className="text-white text-sm" />
          )}
        </div>
        <span className="hidden sm:block text-sm font-medium max-w-25 truncate">
          {user.first_name || 'Профиль'}
        </span>
        <FaChevronDown className={`text-xs transition-transform ${isOpen ? 'rotate-180' : ''}`} />
      </button>

      {isOpen && (
        <div className="absolute right-0 mt-2 w-56 bg-white dark:bg-gray-800 rounded-xl shadow-lg border border-gray-100 dark:border-gray-700 py-1 z-50 animate-fade-in-up">
          
          {/* Переключатель тёмной темы */}
          <div className="flex items-center justify-between px-4 py-2.5 text-sm text-gray-700 dark:text-gray-200">
            <span className="flex items-center gap-3">
              {theme === 'light' ? <FaSun className="text-[#8A9A86]" /> : <FaMoon className="text-[#8A9A86]" />}
              {theme === 'light' ? 'Светлая тема' : 'Тёмная тема'}
            </span>
            
            {/* Ползунок */}
            <button
              onClick={toggleTheme}
              className={`relative inline-flex h-6 w-11 items-center rounded-full transition-colors ${
                theme === 'dark' ? 'bg-[#8A9A86]' : 'bg-gray-300'
              }`}
            >
              <span
                className={`inline-block h-4 w-4 transform rounded-full bg-white transition-transform ${
                  theme === 'dark' ? 'translate-x-6' : 'translate-x-1'
                }`}
              />
            </button>
          </div>

          <div className="border-t border-gray-100 dark:border-gray-700 my-1" />

          <Link
            to="/profile?tab=settings"
            onClick={() => setIsOpen(false)}
            className="flex items-center gap-3 px-4 py-2.5 text-sm text-gray-700 dark:text-gray-200 hover:bg-gray-50 dark:hover:bg-gray-700 transition"
          >
            <FaCog className="text-[#8A9A86]" /> Настройки
          </Link>
          <button
            onClick={handleLogout}
            className="w-full flex items-center gap-3 px-4 py-2.5 text-sm text-red-600 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-900/20 transition"
          >
            <FaSignOutAlt /> Выйти
          </button>
        </div>
      )}
    </div>
  )
}

export default UserMenu
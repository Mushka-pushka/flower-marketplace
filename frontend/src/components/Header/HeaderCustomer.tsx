import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import {
  FaHome, FaBook, FaShoppingCart, FaSignOutAlt, FaLeaf,
  FaBars, FaTimes, FaHeart, FaBox, FaCog,
} from 'react-icons/fa'
import { useCart } from '../../context/CartContext'
import { useAuth } from '../../context/AuthContext'
import NotificationBell from '../NotificationBell'
import NavTab from './NavTab'
import UserMenu from './UserMenu'

const HeaderCustomer = () => {
  const { user, logout } = useAuth()
  const { totalItems } = useCart()
  const [isMenuOpen, setIsMenuOpen] = useState(false)
  const navigate = useNavigate()

  const closeMenu = () => setIsMenuOpen(false)

  // Асинхронный выход: сначала запрос на сервер (отзыв токена), потом очистка и редирект
  const handleLogout = async () => {
    await logout()
    closeMenu()
    navigate('/')
  }

  const authBtn =
    'text-white/85 hover:text-white hover:bg-white/15 px-4 py-2.5 rounded-xl transition flex items-center gap-2.5 text-base font-medium'

  return (
      <header className="bg-[#6F8069] dark:bg-gray-800 dark:border-b dark:border-gray-700 transition-colors sticky top-0 z-40 shadow-[0_4px_20px_rgba(0,0,0,0.12)]">
      <div className="max-w-7xl mx-auto px-4 py-5 flex justify-between items-center">
        <Link to="/" className="text-2xl font-bold text-white flex items-center gap-2 shrink-0">
          <FaLeaf className="text-3xl" />
          <span>FlowMarket</span>
        </Link>

        <div className="flex items-center gap-2">
          {/* Десктопное меню */}
          <nav className="hidden lg:flex gap-2 items-center">
            <NavTab variant="dark" to="/"><FaHome /> Главная</NavTab>
            <NavTab variant="dark" to="/catalog"><FaBook /> Каталог</NavTab>

            {user ? (
              <>
                <NavTab variant="dark" tab="orders" isDefault><FaBox /> Заказы</NavTab>
                <NavTab variant="dark" tab="favorites"><FaHeart /> Избранное</NavTab>
                <NavTab variant="dark" to="/cart" badge={totalItems}><FaShoppingCart /> Корзина</NavTab>
                <UserMenu />
              </>
            ) : (
              <>
                <NavTab variant="dark" to="/login">Вход</NavTab>
                <NavTab variant="dark" to="/register">Регистрация</NavTab>
              </>
            )}
          </nav>

          {/* Один колокольчик на все ширины экрана, чтобы не опрашивать сервер дважды */}
          {user && <NotificationBell ordersLink="/profile?tab=orders" />}

          {/* Бургер для узких экранов */}
          <button
            onClick={() => setIsMenuOpen((v) => !v)}
            className="lg:hidden text-2xl text-white hover:text-white/80 transition"
            aria-label="Меню"
          >
            {isMenuOpen ? <FaTimes /> : <FaBars />}
          </button>
        </div>
      </div>

      {/* Мобильное меню */}
      {isMenuOpen && (
        <div className="lg:hidden border-t border-white/15 p-4 flex flex-col gap-1 animate-fade-in-up">
          <NavTab variant="dark" to="/" onClick={closeMenu}><FaHome /> Главная</NavTab>
          <NavTab variant="dark" to="/catalog" onClick={closeMenu}><FaBook /> Каталог</NavTab>

          {user ? (
            <>
              <NavTab variant="dark" tab="orders" isDefault onClick={closeMenu}><FaBox /> Заказы</NavTab>
              <NavTab variant="dark" tab="favorites" onClick={closeMenu}><FaHeart /> Избранное</NavTab>
              <NavTab variant="dark" to="/cart" badge={totalItems} onClick={closeMenu}><FaShoppingCart /> Корзина</NavTab>
              <NavTab variant="dark" tab="settings" onClick={closeMenu}><FaCog /> Настройки</NavTab>
              <button
                onClick={handleLogout}
                className={`${authBtn} w-full text-left`}
              >
                <FaSignOutAlt /> Выйти
              </button>
            </>
          ) : (
            <>
              <NavTab variant="dark" to="/login" onClick={closeMenu}>Войти</NavTab>
              <NavTab variant="dark" to="/register" onClick={closeMenu}>Зарегистрироваться</NavTab>
            </>
          )}
        </div>
      )}
    </header>
  )
}

export default HeaderCustomer
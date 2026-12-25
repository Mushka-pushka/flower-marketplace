import { Link } from 'react-router-dom'
import { FaStore, FaClipboardList, FaLeaf, FaChartBar, FaStar } from 'react-icons/fa'
import NotificationBell from '../NotificationBell'
import NavTab from './NavTab'
import UserMenu from './UserMenu'

const HeaderSeller = () => {
  return (
      <header className="bg-[#6F8069] dark:bg-gray-800 dark:border-b dark:border-gray-700 transition-colors sticky top-0 z-40 shadow-[0_4px_20px_rgba(0,0,0,0.12)]">
      <div className="max-w-7xl mx-auto px-4 py-5 flex justify-between items-center">
        <div className="flex items-center gap-6 min-w-0">
          <Link to="/profile" className="text-2xl font-bold text-white flex items-center gap-2 shrink-0">
            <FaStore className="text-3xl" />
            <span className="hidden lg:inline">Панель продавца</span>
          </Link>

          <nav className="flex gap-2 items-center overflow-x-auto">
            <NavTab variant="dark" tab="seller-orders" isDefault><FaClipboardList /> Заказы</NavTab>
            <NavTab variant="dark" tab="seller-products"><FaLeaf /> Товары</NavTab>
            <NavTab variant="dark" tab="seller-reviews"><FaStar /> Отзывы</NavTab>
            <NavTab variant="dark" tab="seller-analytics"><FaChartBar /> Аналитика</NavTab>
            <NavTab variant="dark" tab="shop"><FaStore /> Магазин</NavTab>
            {/* Настройки убраны отсюда */}
          </nav>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          <UserMenu />
          <NotificationBell ordersLink="/profile?tab=seller-orders" />
        </div>
      </div>
    </header>
  )
}

export default HeaderSeller
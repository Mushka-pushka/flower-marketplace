import { Link } from 'react-router-dom'
import { FaCog, FaUsers, FaStore, FaChartLine, FaFolder } from 'react-icons/fa'
import NavTab from './NavTab'
import UserMenu from './UserMenu'

const HeaderAdmin = () => {
  return (
      <header className="bg-[#6F8069] dark:bg-gray-800 dark:border-b dark:border-gray-700 transition-colors sticky top-0 z-40 shadow-[0_4px_20px_rgba(0,0,0,0.12)]">
      <div className="max-w-7xl mx-auto px-4 py-5 flex justify-between items-center">
        <div className="flex items-center gap-6 min-w-0">
          <Link to="/profile" className="text-2xl font-bold text-white flex items-center gap-2 shrink-0">
            <FaCog className="text-3xl" />
            <span className="hidden lg:inline">Админ-панель</span>
          </Link>

          <nav className="flex gap-2 items-center overflow-x-auto">
            <NavTab variant="dark" tab="admin-sellers" isDefault><FaStore /> Продавцы</NavTab>
            <NavTab variant="dark" tab="admin-users"><FaUsers /> Пользователи</NavTab>
            <NavTab variant="dark" tab="admin-categories"><FaFolder /> Категории</NavTab>
            <NavTab variant="dark" tab="admin-stats"><FaChartLine /> Статистика</NavTab>
            {/* Настройки убраны отсюда */}
          </nav>
        </div>

        <UserMenu />
      </div>
    </header>
  )
}

export default HeaderAdmin
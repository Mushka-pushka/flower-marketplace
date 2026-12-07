import { Link } from 'react-router-dom'
import { FaSignOutAlt, FaCog, FaUsers, FaStore, FaChartLine, FaFolder } from 'react-icons/fa'
import { useAuth } from '../../context/AuthContext'
import NavTab from './NavTab'

const HeaderAdmin = () => {
  const { logout } = useAuth()

  return (
    <header className="bg-white border-b border-gray-100 sticky top-0 z-40 shadow-[0_4px_20px_rgba(0,0,0,0.04)]">
      <div className="max-w-7xl mx-auto px-4 py-5 flex justify-between items-center">
        {/* Логотип + навигация: min-w-0 защищает от растягивания */}
        <div className="flex items-center gap-8 min-w-0">
          <Link
            to="/profile"
            className="text-2xl font-bold text-[#1C1C1C] flex items-center gap-2 flex-shrink-0"
          >
            <FaCog className="text-[#8A9A86] text-2xl" />
            <span className="hidden sm:inline">Админ-панель</span>
          </Link>

          <nav className="flex gap-6 items-center overflow-x-auto pb-1">
            <NavTab tab="admin-users"><FaUsers /> Пользователи</NavTab>
            <NavTab tab="admin-sellers"><FaStore /> Продавцы</NavTab>
            <NavTab tab="admin-categories"><FaFolder /> Категории</NavTab>
            <NavTab tab="admin-stats"><FaChartLine /> Статистика</NavTab>
          </nav>
        </div>

        <button
          onClick={logout}
          className="hover:text-[#8A9A86] transition flex items-center gap-2 text-base font-medium flex-shrink-0 ml-4"
        >
          <FaSignOutAlt /> <span className="hidden sm:inline">Выйти</span>
        </button>
      </div>
    </header>
  )
}

export default HeaderAdmin
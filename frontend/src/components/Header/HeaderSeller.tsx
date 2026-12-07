import { Link } from 'react-router-dom'
import { FaSignOutAlt, FaStore, FaBox, FaLeaf, FaChartBar, FaStar, FaCog } from 'react-icons/fa'
import { useAuth } from '../../context/AuthContext'
import NavTab from './NavTab'

const HeaderSeller = () => {
  const { logout } = useAuth()

  return (
    <header className="bg-white border-b border-gray-100 sticky top-0 z-40 shadow-[0_4px_20px_rgba(0,0,0,0.04)]">
      <div className="max-w-7xl mx-auto px-4 py-5 flex justify-between items-center">
        <div className="flex items-center gap-8 overflow-hidden">
          <Link to="/profile" className="text-2xl font-bold text-[#1C1C1C] flex items-center gap-2 flex-shrink-0">
            <FaStore className="text-[#8A9A86] text-2xl" />
            <span className="hidden sm:inline">Панель продавца</span>
          </Link>
          
          <nav className="flex gap-6 items-center overflow-x-auto pb-1">
            <NavTab><FaBox /> Заказы</NavTab>
            <NavTab tab="seller-products"><FaLeaf /> Товары</NavTab>
            <NavTab tab="seller-reviews"><FaStar /> Отзывы</NavTab>
            <NavTab tab="seller-analytics"><FaChartBar /> Аналитика</NavTab>
            <NavTab tab="shop"><FaCog /> Магазин</NavTab>
          </nav>
        </div>
        
        <button onClick={logout} className="hover:text-[#8A9A86] transition flex items-center gap-2 text-base font-medium flex-shrink-0 ml-4">
          <FaSignOutAlt /> <span className="hidden sm:inline">Выйти</span>
        </button>
      </div>
    </header>
  )
}

export default HeaderSeller
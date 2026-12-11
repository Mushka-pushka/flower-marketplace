import { lazy, Suspense } from 'react'
import { useSearchParams } from 'react-router-dom'
import {
  FaBox,
  FaHeart,
  FaCog,
  FaClipboardList,
  FaLeaf,
  FaChartBar,
  FaStore,
  FaUsers,
  FaChartLine,
  FaFolder,
  FaUser,
  FaStar,
} from 'react-icons/fa'
import { useAuth } from '../context/AuthContext'
import OrdersPage from './OrdersPage'
import FavoritesList from '../components/FavoritesList'
import ProfileSettings from './ProfileSettings'

// Ленивые страницы для продавца и админа: не попадают в основной чанк профиля.
const SellerOrdersPage = lazy(() => import('./SellerOrdersPage'))
const SellerProductsPage = lazy(() => import('./SellerProductsPage'))
const SellerAnalyticsPage = lazy(() => import('./SellerAnalyticsPage'))
const SellerReviewsPage = lazy(() => import('./SellerReviewsPage'))
const SellerShopSettings = lazy(() => import('./SellerShopSettings'))
const AdminSellersPage = lazy(() => import('./AdminSellersPage'))
const AdminUsersPage = lazy(() => import('./AdminUsersPage'))
const AdminStatsPage = lazy(() => import('./AdminStatsPage'))
const AdminCategoriesPage = lazy(() => import('./AdminCategoriesPage'))

type TabType =
  | 'orders'
  | 'favorites'
  | 'settings'
  | 'shop'
  | 'seller-orders'
  | 'seller-products'
  | 'seller-reviews'
  | 'seller-analytics'
  | 'admin-sellers'
  | 'admin-users'
  | 'admin-stats'
  | 'admin-categories'

const ProfilePage = () => {
  const { user } = useAuth()
  const [searchParams] = useSearchParams()

  const getTabs = () => {
    if (user?.role === 'seller') {
      return [
        { id: 'seller-orders', label: 'Заказы магазина', icon: <FaClipboardList /> },
        { id: 'seller-products', label: 'Товары', icon: <FaLeaf /> },
        { id: 'seller-reviews', label: 'Отзывы', icon: <FaStar /> },
        { id: 'seller-analytics', label: 'Аналитика', icon: <FaChartBar /> },
        { id: 'shop', label: 'Магазин', icon: <FaStore /> },
        { id: 'settings', label: 'Настройки', icon: <FaCog /> },
      ]
    }

    if (user?.role === 'admin') {
      return [
        { id: 'admin-sellers', label: 'Продавцы', icon: <FaStore /> },
        { id: 'admin-users', label: 'Пользователи', icon: <FaUsers /> },
        { id: 'admin-stats', label: 'Статистика', icon: <FaChartLine /> },
        { id: 'admin-categories', label: 'Категории', icon: <FaFolder /> },
        { id: 'settings', label: 'Настройки', icon: <FaCog /> },
      ]
    }

    return [
      { id: 'orders', label: 'Мои заказы', icon: <FaBox /> },
      { id: 'favorites', label: 'Избранное', icon: <FaHeart /> },
      { id: 'settings', label: 'Настройки', icon: <FaCog /> },
    ]
  }

  const tabs = getTabs()

  const requested = searchParams.get('tab')
  const activeTab = (tabs.find((t) => t.id === requested)?.id ?? tabs[0].id) as TabType

  const renderContent = () => {
    switch (activeTab) {
      case 'orders':
        return <OrdersPage />
      case 'favorites':
        return <FavoritesList />
      case 'settings':
        return <ProfileSettings />
      case 'shop':
        return <SellerShopSettings />
      case 'seller-orders':
        return <SellerOrdersPage />
      case 'seller-products':
        return <SellerProductsPage />
      case 'seller-reviews':
        return <SellerReviewsPage />
      case 'seller-analytics':
        return <SellerAnalyticsPage />
      case 'admin-sellers':
        return <AdminSellersPage />
      case 'admin-users':
        return <AdminUsersPage />
      case 'admin-stats':
        return <AdminStatsPage />
      case 'admin-categories':
        return <AdminCategoriesPage />
      default:
        return null
    }
  }

  const isCustomer = !user || user.role === 'customer'
  const activeLabel = tabs.find((t) => t.id === activeTab)?.label ?? 'Личный кабинет'

  return (
    <div className={`mx-auto animate-fade-in-up px-4 sm:px-6 lg:px-8 ${isCustomer ? 'max-w-4xl' : 'max-w-6xl'}`}>
      <h1 className="text-2xl sm:text-3xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-6 flex items-center gap-2">
        <FaUser className="text-[#8A9A86]" />
        {activeLabel}
      </h1>

      <div className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-4 sm:p-6 border border-gray-100 dark:border-gray-700 transition-colors">
        <Suspense fallback={<div className="text-center py-8 text-gray-400">Загрузка...</div>}>
          {renderContent()}
        </Suspense>
      </div>
    </div>
  )
}

export default ProfilePage
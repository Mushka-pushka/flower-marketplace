import { lazy, Suspense } from 'react'
import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom'
import { AuthProvider } from './context/AuthContext'
import { CartProvider } from './context/CartContext'
import { FavoritesProvider } from './context/FavoritesContext'
import { useAuth } from './context/AuthContext'
import ProtectedRoute from './components/ProtectedRoute'
import { ThemeProvider } from './context/ThemeContext'

// Шапки
import HeaderCustomer from './components/Header/HeaderCustomer'
import HeaderSeller from './components/Header/HeaderSeller'
import HeaderAdmin from './components/Header/HeaderAdmin'

// Страницы (Home и Login — обычные, нужны при первом открытии)
import Home from './pages/Home'
import Login from './components/auth/Login'

// Остальные — ленивые
const Catalog = lazy(() => import('./pages/Catalog'))
const Register = lazy(() => import('./components/auth/Register'))
const CartPage = lazy(() => import('./pages/CartPage'))
const ProfilePage = lazy(() => import('./pages/ProfilePage'))
const CheckoutPage = lazy(() => import('./pages/CheckoutPage'))
const CheckoutSuccess = lazy(() => import('./pages/CheckoutSuccess'))
const PaymentPage = lazy(() => import('./pages/PaymentPage'))

// Компоненты
import FavoritesList from './components/FavoritesList'
import AssistantWidget from './components/AssistantWidget'

// Иконки
import { FaHeart } from 'react-icons/fa'

import './index.css'

function AppContent() {
  const { user, isLoading } = useAuth()

  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center text-gray-400">
        Загрузка...
      </div>
    )
  }

  const renderHeader = () => {
    if (user?.role === 'admin') return <HeaderAdmin />
    if (user?.role === 'seller') return <HeaderSeller />
    return <HeaderCustomer />
  }

  const renderHome = () => {
    if (user?.role === 'admin') return <Navigate to="/profile" replace />
    if (user?.role === 'seller') return <Navigate to="/profile" replace />
    return <Home />
  }

  return (
    <div className="min-h-screen transition-colors">
      {renderHeader()}

      <main className="max-w-7xl mx-auto px-4 py-8">
        <Suspense fallback={<div className="py-16 text-center text-gray-400">Загрузка...</div>}>
          <Routes>
            <Route path="/" element={renderHome()} />
            <Route path="/catalog" element={<Catalog />} />
            <Route path="/login" element={<Login />} />
            <Route path="/register" element={<Register />} />

            {/* Покупательские маршруты (только для customer) */}
            <Route path="/cart" element={
              <ProtectedRoute allowedRoles={['customer']}>
                <CartPage />
              </ProtectedRoute>
            } />

            {/* Профиль доступен всем авторизованным */}
            <Route path="/profile" element={
              <ProtectedRoute>
                <ProfilePage />
              </ProtectedRoute>
            } />

            <Route path="/checkout" element={
              <ProtectedRoute allowedRoles={['customer']}>
                <CheckoutPage />
              </ProtectedRoute>
            } />
            <Route path="/checkout/pay" element={
              <ProtectedRoute allowedRoles={['customer']}>
                <PaymentPage />
              </ProtectedRoute>
            } />
            <Route path="/checkout/success" element={
              <ProtectedRoute allowedRoles={['customer']}>
                <CheckoutSuccess />
              </ProtectedRoute>
            } />
            <Route path="/favorites" element={
              <ProtectedRoute allowedRoles={['customer']}>
                <div className="max-w-4xl mx-auto">
                  <h1 className="text-3xl font-bold text-[#1C1C1C] mb-6 flex items-center gap-2">
                    <FaHeart className="text-[#8A9A86]" />
                    Избранное
                  </h1>
                  <FavoritesList />
                </div>
              </ProtectedRoute>
            } />

            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </Suspense>
      </main>
      {user?.role !== 'admin' && <AssistantWidget key={user?.role ?? 'guest'} />}
    </div>
  )
}

function App() {
  return (
    <BrowserRouter>
      <ThemeProvider>
        <AuthProvider>
          <CartProvider>
            <FavoritesProvider>
              <AppContent />
            </FavoritesProvider>
          </CartProvider>
        </AuthProvider>
      </ThemeProvider>
    </BrowserRouter>
  )
}

export default App
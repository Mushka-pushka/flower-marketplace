import { useState, useEffect } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import {
  FaShoppingCart,
  FaTrash,
  FaPlus,
  FaMinus,
  FaLeaf,
  FaExclamationCircle,
} from 'react-icons/fa'
import { useCart } from '../context/CartContext'
import { useAuth } from '../context/AuthContext'
import ProductModal from '../components/ProductModal'
import { toast } from 'react-hot-toast'
import { assetUrl } from '../api/session'
import { CURRENCY, ASSET_ORIGINS } from '../constants'

const CartPage = () => {
  const navigate = useNavigate()
  const { user } = useAuth()
  const { items, removeFromCart, updateQuantity, clearCart } = useCart()
  const [selectedIds, setSelectedIds] = useState<string[]>(items.map(item => item.product_id))
  const [selectedProductId, setSelectedProductId] = useState<string | null>(null)
  const [authNotification, setAuthNotification] = useState(false)

  useEffect(() => {
    setSelectedIds((prev) => prev.filter((id) => items.some((i) => i.product_id === id)))
  }, [items])

  const toggleSelect = (productId: string) => {
    setSelectedIds(prev =>
      prev.includes(productId)
        ? prev.filter(id => id !== productId)
        : [...prev, productId]
    )
  }

  const toggleSelectAll = () => {
    if (selectedIds.length === items.length) {
      setSelectedIds([])
    } else {
      setSelectedIds(items.map(item => item.product_id))
    }
  }

  const handleUpdateQuantity = (productId: string, newQuantity: number) => {
    const cartItem = items.find(item => item.product_id === productId)
    
    if (cartItem && cartItem.stock !== undefined && newQuantity > cartItem.stock) {
      toast.error(`Доступно только ${cartItem.stock} шт.`)
      return
    }
    
    if (newQuantity < 1) {
      toast.error('Количество должно быть не меньше 1')
      return
    }
    
    updateQuantity(productId, newQuantity)
  }

  const selectedItems = items.filter(item => selectedIds.includes(item.product_id))
  const selectedTotal = selectedItems.reduce((sum, item) => sum + item.price * item.quantity, 0)

  const openModal = (productId: string) => {
    setSelectedProductId(productId)
  }

  const closeModal = () => {
    setSelectedProductId(null)
  }

  const handleCheckout = () => {
    if (!user) {
      setAuthNotification(true)
      setTimeout(() => setAuthNotification(false), 3000)
      return
    }
    navigate('/checkout', { state: { productIds: selectedIds } })
  }

  if (items.length === 0) {
    return (
      <div className="text-center py-16 px-4">
        <FaShoppingCart className="text-5xl text-gray-300 dark:text-gray-600 mx-auto mb-4" />
        <h2 className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-2">Корзина пуста</h2>
        <p className="text-gray-400 mb-4">Добавьте товары из каталога</p>
        <Link to="/catalog" className="text-[#8A9A86] hover:underline font-medium inline-block">
          Перейти в каталог
        </Link>
      </div>
    )
  }

  return (
    <div className="max-w-4xl mx-auto animate-fade-in-up px-4 sm:px-6 lg:px-8">
      {authNotification && (
        <div className="mb-4 bg-amber-50 dark:bg-amber-900/30 text-amber-700 dark:text-amber-400 px-4 py-3 rounded-xl flex items-center gap-2 border border-amber-200 dark:border-amber-800">
          <FaExclamationCircle className="flex-shrink-0" />
          <span className="text-sm">Войдите в аккаунт, чтобы оформить заказ</span>
        </div>
      )}

      <h1 className="text-2xl sm:text-3xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-6 flex items-center gap-2">
        <FaShoppingCart className="text-[#8A9A86]" />
        Корзина
      </h1>

      <div className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] overflow-hidden border border-gray-100 dark:border-gray-700 transition-colors">
        <div className="overflow-x-auto w-full">
          <div className="min-w-[700px]">
            {/* Шапка таблицы */}
            <div className="flex items-center gap-4 p-4 bg-gray-50/50 dark:bg-gray-900/50 border-b border-gray-100 dark:border-gray-700">
              <input
                type="checkbox"
                checked={selectedIds.length === items.length && items.length > 0}
                onChange={toggleSelectAll}
                className="w-5 h-5 accent-[#8A9A86] rounded flex-shrink-0"
              />
              <span className="text-sm font-medium text-[#1C1C1C] dark:text-gray-100 w-24">Выбрать всё</span>
              <span className="text-sm text-gray-400 flex-1">Товар</span>
              <span className="text-sm text-gray-400 w-24 text-center">Кол-во</span>
              <span className="text-sm text-gray-400 w-24 text-center">Цена</span>
              <span className="w-8" />
            </div>

            {items.map((item) => {
              const isSelected = selectedIds.includes(item.product_id)
              return (
                <div
                  key={item.id}
                  className={`flex items-center gap-4 p-4 border-b last:border-b-0 border-gray-100 dark:border-gray-700 transition cursor-pointer ${
                    isSelected ? 'bg-[#8A9A86]/5 dark:bg-[#8A9A86]/10' : 'hover:bg-gray-50/50 dark:hover:bg-gray-700/50'
                  }`}
                  onClick={() => openModal(item.product_id)}
                >
                  <div onClick={(e) => e.stopPropagation()} className="flex-shrink-0">
                    <input
                      type="checkbox"
                      checked={isSelected}
                      onChange={() => toggleSelect(item.product_id)}
                      className="w-5 h-5 accent-[#8A9A86] rounded"
                    />
                  </div>

                  <div className="w-16 h-16 bg-gray-50 dark:bg-gray-900 rounded-xl flex items-center justify-center text-2xl flex-shrink-0 overflow-hidden">
                    {item.image ? (
                      <img 
                        src={assetUrl(item.image, ASSET_ORIGINS.products)} 
                        alt={item.name} 
                        className="w-full h-full object-cover"
                      />
                    ) : (
                      <FaLeaf className="text-gray-300 dark:text-gray-600 text-2xl" />
                    )}
                  </div>

                  <div className="flex-1 min-w-0">
                    <h3 className="font-semibold text-[#1C1C1C] dark:text-gray-100 truncate text-base">{item.name}</h3>
                    <p className="text-sm text-gray-400">{item.price} {CURRENCY}</p>
                    {item.stock !== undefined && item.stock < 5 && item.stock > 0 && (
                      <p className="text-xs text-amber-600">Осталось {item.stock} шт.</p>
                    )}
                    {item.stock === 0 && (
                      <p className="text-xs text-red-500">Нет в наличии</p>
                    )}
                  </div>

                  <div className="flex items-center gap-2 w-24 justify-center flex-shrink-0" onClick={(e) => e.stopPropagation()}>
                    <button
                      onClick={() => handleUpdateQuantity(item.product_id, item.quantity - 1)}
                      className="w-8 h-8 border border-gray-200 dark:border-gray-600 rounded-full hover:border-[#8A9A86] hover:bg-[#8A9A86]/5 transition flex items-center justify-center disabled:opacity-50 disabled:cursor-not-allowed"
                      disabled={item.quantity <= 1}
                    >
                      <FaMinus className="text-xs text-[#1C1C1C] dark:text-gray-100" />
                    </button>
                    <span className="w-8 text-center font-medium text-[#1C1C1C] dark:text-gray-100">{item.quantity}</span>
                    <button
                      onClick={() => handleUpdateQuantity(item.product_id, item.quantity + 1)}
                      className="w-8 h-8 border border-gray-200 dark:border-gray-600 rounded-full hover:border-[#8A9A86] hover:bg-[#8A9A86]/5 transition flex items-center justify-center disabled:opacity-50 disabled:cursor-not-allowed"
                      disabled={item.stock !== undefined && item.quantity >= item.stock}
                    >
                      <FaPlus className="text-xs text-[#1C1C1C] dark:text-gray-100" />
                    </button>
                  </div>

                  <div className="w-24 text-center font-medium text-[#8A9A86] flex-shrink-0">
                    {item.price * item.quantity} {CURRENCY}
                  </div>

                  <button
                    onClick={(e) => {
                      e.stopPropagation()
                      removeFromCart(item.product_id)
                    }}
                    className="text-gray-300 hover:text-red-500 text-sm w-8 text-center transition flex-shrink-0"
                  >
                    <FaTrash />
                  </button>
                </div>
              )
            })}
          </div>
        </div>
      </div>

      <div className="mt-6 bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-4 flex flex-col sm:flex-row sm:flex-wrap justify-between items-start sm:items-center gap-4 border border-gray-100 dark:border-gray-700 transition-colors">
        <div className="flex flex-col sm:flex-row sm:items-center gap-2 sm:gap-6 w-full sm:w-auto">
          <span className="text-[#1C1C1C] dark:text-gray-100">
            Выбрано товаров: <strong>{selectedItems.length}</strong>
          </span>
          <span className="text-lg font-semibold text-[#1C1C1C] dark:text-gray-100">
            Итого: <span className="text-[#8A9A86]">{selectedTotal} {CURRENCY}</span>
          </span>
        </div>
        <div className="flex flex-col sm:flex-row gap-3 w-full sm:w-auto">
          <button
            onClick={clearCart}
            className="w-full sm:w-auto text-gray-400 hover:text-red-500 text-sm transition flex items-center justify-center gap-1.5 px-4 py-2"
          >
            <FaTrash /> Очистить
          </button>
          <button
            onClick={handleCheckout}
            className={`w-full sm:w-auto px-6 py-2.5 rounded-xl transition flex items-center justify-center gap-2 text-sm font-medium ${
              selectedIds.length > 0
                ? 'bg-[#8A9A86] text-white hover:bg-[#7A8A76]'
                : 'bg-gray-100 dark:bg-gray-700 text-gray-400 dark:text-gray-500 cursor-not-allowed'
            }`}
            disabled={selectedIds.length === 0}
          >
            Оформить выбранные
          </button>
        </div>
      </div>

      <ProductModal productId={selectedProductId} onClose={closeModal} />
    </div>
  )
}

export default CartPage
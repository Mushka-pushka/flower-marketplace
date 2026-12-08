import { useEffect, useState } from 'react'
import { createPortal } from 'react-dom'
import { useNavigate } from 'react-router-dom'
import Reviews from './Reviews'
import {
  FaTimes,
  FaShoppingCart,
  FaHeart,
  FaRegHeart,
  FaLeaf,
  FaCheckCircle,
  FaExclamationCircle,
  FaTrash,
  FaMinus,
  FaPlus,
} from 'react-icons/fa'
import { getProductById } from '../api/catalog.api'
import type { Product } from '../api/catalog.api'
import { useCart } from '../context/CartContext'
import { useFavorites } from '../context/FavoritesContext'
import { useAuth } from '../context/AuthContext'
import { useBodyScrollLock } from '../hooks/useBodyScrollLock'
import { assetUrl } from '../api/session'
import { ASSET_ORIGINS, CURRENCY } from '../constants'
import { toast } from 'react-hot-toast'

interface ProductModalProps {
  productId: string | null
  onClose: () => void
}

const ProductModal = ({ productId, onClose }: ProductModalProps) => {
  const navigate = useNavigate()
  const { user } = useAuth()
  const { items, addToCart, removeFromCart } = useCart()
  const { toggleFavorite, isFavorite } = useFavorites()
  
  const [product, setProduct] = useState<Product | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [showNotification, setShowNotification] = useState(false)
  const [authNotification, setAuthNotification] = useState(false)
  const [quantity, setQuantity] = useState(1)
  const [currentImageIndex, setCurrentImageIndex] = useState(0)

  useBodyScrollLock(Boolean(productId))

  useEffect(() => {
    if (!productId) return
    let cancelled = false
    setLoading(true)
    setError('')
    setProduct(null)
    setQuantity(1)
    setCurrentImageIndex(0)

    getProductById(productId)
      .then((data) => { if (!cancelled) setProduct(data) })
      .catch(() => { if (!cancelled) setError('Не удалось загрузить товар') })
      .finally(() => { if (!cancelled) setLoading(false) })

    return () => { cancelled = true }
  }, [productId])

  useEffect(() => {
    const handleEsc = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose() }
    window.addEventListener('keydown', handleEsc)
    return () => window.removeEventListener('keydown', handleEsc)
  }, [onClose])

  useEffect(() => {
    if (!showNotification) return
    const timer = setTimeout(() => setShowNotification(false), 2000)
    return () => clearTimeout(timer)
  }, [showNotification])

  useEffect(() => {
    if (!authNotification) return
    const timer = setTimeout(() => setAuthNotification(false), 3000)
    return () => clearTimeout(timer)
  }, [authNotification])

  if (!productId) return null

  const isInCart = product ? items.some((i) => i.product_id === product.id) : false
  const inStock = product ? product.stock > 0 && product.is_active : false
  const maxQty = product ? Math.min(product.stock, 99) : 1

  const handleAddToCart = () => {
    if (!user) { setAuthNotification(true); return }
    if (user.role !== 'customer') { toast.error('Покупки доступны только покупателям'); return }
    if (!product || !inStock) return
    
    addToCart({
      id: product.id, 
      name: product.name, 
      price: product.price, 
      shop_id: product.shop_id,
      image: product.images?.[0], 
      stock: product.stock, 
      quantity,
    })
    setShowNotification(true)
    setQuantity(1)
  }

  const handleRemoveFromCart = () => { if (product) removeFromCart(product.id) }

  const handleToggleFavorite = () => {
    if (!user) { setAuthNotification(true); return }
    if (!product) return
    toggleFavorite({ id: product.id, name: product.name, price: product.price, image: product.images?.[0] })
  }

  const modalContent = (
    <div
      className="fixed inset-0 z-[9999] flex items-center justify-center bg-black/40 backdrop-blur-sm p-2 sm:p-4"
      onClick={onClose}
    >
      <div
        className="bg-white dark:bg-gray-800 rounded-2xl w-full max-w-4xl max-h-[95vh] sm:max-h-[90vh] overflow-y-auto relative shadow-[0_8px_40px_rgba(0,0,0,0.08)] animate-fade-in-up border border-gray-100 dark:border-gray-700 transition-colors"
        onClick={(e) => e.stopPropagation()}
      >
        {showNotification && (
          <div className="sticky top-4 z-20 flex justify-center pointer-events-none">
            <div className="bg-[#8A9A86] text-white px-6 py-3 rounded-xl shadow-lg animate-bounce font-medium pointer-events-auto flex items-center gap-2">
              <FaCheckCircle /> Товар добавлен в корзину!
            </div>
          </div>
        )}

        {authNotification && (
          <div className="sticky top-4 z-20 flex justify-center pointer-events-none">
            <div
              className="bg-amber-50 dark:bg-amber-900/30 text-amber-700 dark:text-amber-400 px-6 py-3 rounded-xl shadow-lg animate-bounce font-medium pointer-events-auto flex items-center gap-2 border border-amber-200 dark:border-amber-800 cursor-pointer"
              onClick={() => navigate('/login')}
            >
              <FaExclamationCircle /> Войдите в аккаунт
            </div>
          </div>
        )}

        <div className="flex justify-between items-center p-4 sm:p-5 border-b border-gray-100 dark:border-gray-700 sticky top-0 bg-white dark:bg-gray-800 z-10 rounded-t-2xl">
          <h2 className="text-xl sm:text-2xl font-bold text-[#1C1C1C] dark:text-gray-100">Детали товара</h2>
          <button
            onClick={onClose}
            className="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300 text-2xl sm:text-3xl leading-none transition"
          >
            <FaTimes />
          </button>
        </div>

        <div className="p-4 sm:p-6">
          {loading && <div className="text-center py-12 text-gray-400">Загрузка...</div>}
          {error && <div className="text-center py-12 text-red-500">{error}</div>}

          {product && (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-6 sm:gap-8">
              <div className="aspect-square bg-gray-50 dark:bg-gray-900 rounded-xl flex items-center justify-center overflow-hidden relative">
                {product.images && product.images.length > 0 ? (
                  <>
                    <img 
                      src={assetUrl(product.images[currentImageIndex], ASSET_ORIGINS.products)} 
                      alt={product.name} 
                      className="w-full h-full object-cover"
                    />
                    {product.images.length > 1 && (
                      <>
                        <button
                          onClick={(e) => {
                            e.stopPropagation()
                            setCurrentImageIndex((prev) => (prev > 0 ? prev - 1 : product.images!.length - 1))
                          }}
                          className="absolute left-2 top-1/2 -translate-y-1/2 bg-white/80 dark:bg-gray-800/80 hover:bg-white dark:hover:bg-gray-700 text-[#1C1C1C] dark:text-gray-100 rounded-full w-10 h-10 flex items-center justify-center shadow-lg transition text-xl"
                        >
                          ‹
                        </button>
                        <button
                          onClick={(e) => {
                            e.stopPropagation()
                            setCurrentImageIndex((prev) => (prev < product.images!.length - 1 ? prev + 1 : 0))
                          }}
                          className="absolute right-2 top-1/2 -translate-y-1/2 bg-white/80 dark:bg-gray-800/80 hover:bg-white dark:hover:bg-gray-700 text-[#1C1C1C] dark:text-gray-100 rounded-full w-10 h-10 flex items-center justify-center shadow-lg transition text-xl"
                        >
                          ›
                        </button>
                        <div className="absolute bottom-2 left-1/2 -translate-x-1/2 flex gap-1">
                          {product.images.map((_, index) => (
                            <span
                              key={index}
                              className={`w-2 h-2 rounded-full transition ${
                                index === currentImageIndex ? 'bg-[#8A9A86]' : 'bg-white/60 dark:bg-gray-500/60'
                              }`}
                            />
                          ))}
                        </div>
                      </>
                    )}
                  </>
                ) : (
                  <FaLeaf className="text-gray-300 dark:text-gray-600 text-6xl" />
                )}
              </div>

              <div>
                <h3 className="text-2xl sm:text-3xl font-bold text-[#1C1C1C] dark:text-gray-100">{product.name}</h3>

                <div className="flex items-baseline gap-1 mt-2">
                  <span className="text-3xl sm:text-4xl font-bold text-[#8A9A86]">{product.price}</span>
                  <span className="text-gray-400 text-sm font-medium">{CURRENCY}</span>
                </div>
                {product.old_price && (
                  <p className="text-gray-400 text-sm line-through">{product.old_price} {CURRENCY}</p>
                )}

                <p className="text-gray-600 dark:text-gray-300 mt-4 leading-relaxed text-sm sm:text-base">
                  {product.description || 'Описание отсутствует'}
                </p>

                {product.shop_name && (
                  <p className="text-sm text-gray-400 mt-2">
                    Магазин: <span className="font-medium text-[#1C1C1C] dark:text-gray-100">{product.shop_name}</span>
                  </p>
                )}

                {product.tags && product.tags.length > 0 && (
                  <div className="flex flex-wrap gap-2 mt-4">
                    {product.tags.map((tag) => (
                      <span key={tag} className="bg-gray-50 dark:bg-gray-700 text-[#1C1C1C] dark:text-gray-200 text-xs sm:text-sm px-3 py-1 rounded-full border border-gray-200 dark:border-gray-600">
                        #{tag}
                      </span>
                    ))}
                  </div>
                )}

                <div className="mt-6 space-y-3">
                  <div className="flex items-center gap-3 mb-4 flex-wrap">
                    <label className="text-sm font-medium text-[#1C1C1C] dark:text-gray-100">Количество:</label>
                    <div className="flex items-center gap-2">
                      <button
                        onClick={() => setQuantity(Math.max(1, quantity - 1))}
                        disabled={quantity <= 1 || !inStock}
                        className="w-9 h-9 sm:w-8 sm:h-8 border border-gray-200 dark:border-gray-600 rounded-full hover:border-[#8A9A86] transition flex items-center justify-center disabled:opacity-50 disabled:cursor-not-allowed"
                      >
                        <FaMinus className="text-xs text-[#1C1C1C] dark:text-gray-100" />
                      </button>
                      <span className="w-10 text-center font-medium text-[#1C1C1C] dark:text-gray-100">{quantity}</span>
                      <button
                        onClick={() => setQuantity(Math.min(maxQty, quantity + 1))}
                        disabled={quantity >= maxQty || !inStock}
                        className="w-9 h-9 sm:w-8 sm:h-8 border border-gray-200 dark:border-gray-600 rounded-full hover:border-[#8A9A86] transition flex items-center justify-center disabled:opacity-50 disabled:cursor-not-allowed"
                      >
                        <FaPlus className="text-xs text-[#1C1C1C] dark:text-gray-100" />
                      </button>
                    </div>
                    {product.stock > 0 ? (
                      <span className="text-xs text-gray-400">В наличии: {product.stock} шт.</span>
                    ) : (
                      <span className="text-xs text-red-500">Нет в наличии</span>
                    )}
                  </div>

                  {isInCart ? (
                    <button
                      onClick={handleRemoveFromCart}
                      className="w-full bg-red-50 dark:bg-red-900/20 text-red-600 dark:text-red-400 border-2 border-red-200 dark:border-red-800 py-3.5 rounded-xl hover:bg-red-100 dark:hover:bg-red-900/30 transition flex items-center justify-center gap-2 text-sm sm:text-base font-medium"
                    >
                      <FaTrash /> Удалить из корзины
                    </button>
                  ) : (
                    <button
                      onClick={handleAddToCart}
                      disabled={!inStock}
                      className="w-full bg-[#8A9A86] text-white py-3.5 rounded-xl hover:bg-[#7A8A76] transition flex items-center justify-center gap-2 text-sm sm:text-base font-medium disabled:opacity-50 disabled:cursor-not-allowed"
                    >
                      <FaShoppingCart /> Добавить в корзину
                    </button>
                  )}

                  <button
                    onClick={handleToggleFavorite}
                    className={`w-full py-3.5 rounded-xl text-sm sm:text-base font-medium transition border-2 flex items-center justify-center gap-2 ${
                      isFavorite(product.id)
                        ? 'bg-gray-50 dark:bg-gray-700 border-[#8A9A86] text-[#8A9A86]'
                        : 'border-gray-200 dark:border-gray-600 text-[#1C1C1C] dark:text-gray-100 hover:border-[#8A9A86] hover:bg-gray-50 dark:hover:bg-gray-700'
                    }`}
                  >
                    {isFavorite(product.id) ? (
                      <>
                        <FaHeart className="text-[#8A9A86]" /> В избранном
                      </>
                    ) : (
                      <>
                        <FaRegHeart /> В избранное
                      </>
                    )}
                  </button>
                </div>

                <div className="mt-6 border-t border-gray-100 dark:border-gray-700 pt-4">
                  <Reviews productId={product.id} />
                </div>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  )

  return createPortal(modalContent, document.body)
}

export default ProductModal
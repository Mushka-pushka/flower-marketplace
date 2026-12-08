import { useState } from 'react'
import { Link } from 'react-router-dom'
import { FaHeart, FaTrash, FaLeaf, FaSpinner } from 'react-icons/fa'
import { useFavorites } from '../context/FavoritesContext'
import ProductModal from './ProductModal'
import { useBodyScrollLock } from '../hooks/useBodyScrollLock'
import { assetUrl } from '../api/session'
import { ASSET_ORIGINS, CURRENCY } from '../constants'

const FavoritesList = () => {
  const { items, removeFavorite, loading: favoritesLoading } = useFavorites()
  const [selectedProductId, setSelectedProductId] = useState<string | null>(null)
  const [visibleItems, setVisibleItems] = useState(6)

  useBodyScrollLock(Boolean(selectedProductId))

  const openModal = (productId: string) => {
    setSelectedProductId(productId)
  }

  const closeModal = () => {
    setSelectedProductId(null)
  }

  const loadMore = () => {
    setVisibleItems((prev) => Math.min(prev + 6, items.length))
  }

  if (favoritesLoading) {
    return (
      <div className="text-center py-12">
        <FaSpinner className="text-3xl text-[#8A9A86] animate-spin mx-auto" />
        <p className="text-gray-400 mt-3">Загрузка избранного...</p>
      </div>
    )
  }

  if (items.length === 0) {
    return (
      <div className="text-center py-12">
        <FaHeart className="text-4xl text-gray-300 dark:text-gray-600 mx-auto mb-4" />
        <p className="text-gray-400 text-lg">У вас пока нет избранных товаров</p>
        <Link to="/catalog" className="text-[#8A9A86] hover:underline mt-2 inline-block font-medium">
          Перейти в каталог
        </Link>
      </div>
    )
  }

  const displayedItems = items.slice(0, visibleItems)

  return (
    <>
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-5">
        {displayedItems.map((item) => (
          <div
            key={item.id}
            onClick={() => openModal(item.product_id)}
            className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] hover:shadow-[0_8px_30px_rgba(0,0,0,0.08)] transition-all duration-300 p-5 cursor-pointer flex flex-col border border-gray-100 dark:border-gray-700"
          >
            <div className="aspect-square bg-gray-50 dark:bg-gray-900 rounded-xl flex items-center justify-center overflow-hidden">
              {item.image ? (
                <img 
                  src={assetUrl(item.image, ASSET_ORIGINS.products)} 
                  alt={item.name} 
                  className="w-full h-full object-cover"
                  loading="lazy"
                />
              ) : (
                <FaLeaf className="text-gray-300 dark:text-gray-600 text-5xl" />
              )}
            </div>
            <h3 className="font-semibold text-[#1C1C1C] dark:text-gray-100 mt-3 truncate text-lg">{item.name}</h3>
            <p className="text-[#8A9A86] font-bold text-xl">{item.price} {CURRENCY}</p>
            <button
              onClick={(e) => {
                e.stopPropagation()
                removeFavorite(item.product_id)
              }}
              className="mt-3 text-gray-400 hover:text-red-500 text-sm self-start transition flex items-center gap-1.5"
            >
              <FaTrash /> Удалить
            </button>
          </div>
        ))}
      </div>

      {visibleItems < items.length && (
        <div className="text-center mt-6">
          <button
            onClick={loadMore}
            className="px-6 py-2 border border-[#8A9A86] text-[#8A9A86] rounded-xl hover:bg-[#8A9A86] hover:text-white transition text-sm font-medium"
          >
            Показать еще ({items.length - visibleItems} осталось)
          </button>
        </div>
      )}

      <ProductModal productId={selectedProductId} onClose={closeModal} />
    </>
  )
}

export default FavoritesList
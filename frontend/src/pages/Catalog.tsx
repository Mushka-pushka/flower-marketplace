import { useEffect, useState } from 'react'
import { FaLeaf, FaChevronLeft, FaChevronRight } from 'react-icons/fa'
import { searchProducts } from '../api/catalog.api'
import type { Product, SortBy } from '../api/catalog.api'
import ProductModal from '../components/ProductModal'
import SearchBar from '../components/catalog/SearchBar'
import Filters from '../components/catalog/Filters'
import { useSearchParams } from 'react-router-dom'
import { assetUrl } from '../api/session'
import { ASSET_ORIGINS, CURRENCY } from '../constants'
import { useBodyScrollLock } from '../hooks/useBodyScrollLock'

const SORT_VALUES: SortBy[] = ['relevance', 'price_asc', 'price_desc', 'rating', 'newest']
const isSortBy = (v: string | null | undefined): v is SortBy =>
  !!v && (SORT_VALUES as string[]).includes(v)

const Catalog = () => {
  const [searchParams, setSearchParams] = useSearchParams()
  const [products, setProducts] = useState<Product[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [selectedProductId, setSelectedProductId] = useState<string | null>(null)
  const [total, setTotal] = useState(0)

  // Блокировка скролла, пока открыта модалка (хук используется и в ProductModal, но Catalog управляет состоянием)
  useBodyScrollLock(Boolean(selectedProductId))

  const limit = 24

  // Читаем состояние прямо из URL (источник правды)
  const q = searchParams.get('q') || ''
  const category = searchParams.get('category') || ''
  const city = searchParams.get('city') || ''
  const minPrice = searchParams.get('minPrice') ? Number(searchParams.get('minPrice')) : undefined
  const maxPrice = searchParams.get('maxPrice') ? Number(searchParams.get('maxPrice')) : undefined
  const rawSortBy = searchParams.get('sortBy')
  const sortBy: SortBy = isSortBy(rawSortBy) ? rawSortBy : 'relevance'
  const offset = searchParams.get('offset') ? Number(searchParams.get('offset')) : 0

  useEffect(() => {
    let cancelled = false

    const fetchProducts = async () => {
      try {
        setLoading(true)
        setError('')

        const params = {
          q: q || undefined,
          category: category || undefined,
          city: city || undefined,
          min_price: minPrice,
          max_price: maxPrice,
          sort_by: sortBy !== 'relevance' ? sortBy : undefined,
          limit,
          offset,
        }

        const response = await searchProducts(params)

        if (!cancelled) {
          setProducts(response?.items || [])
          setTotal(response?.total || 0)
        }
      } catch (err: any) {
        if (!cancelled) {
          setError(err.response?.data?.error || 'Ошибка загрузки товаров')
        }
      } finally {
        if (!cancelled) {
          setLoading(false)
        }
      }
    }

    fetchProducts()

    return () => {
      cancelled = true
    }
  }, [q, category, city, minPrice, maxPrice, sortBy, offset])

  const openModal = (productId: string) => {
    setSelectedProductId(productId)
  }

  const closeModal = () => {
    setSelectedProductId(null)
  }

  const handleSearch = (query: string) => {
    updateParams({ q: query, offset: 0 })
  }

  const handleFilter = (newFilters: {
    category?: string
    city?: string
    minPrice?: number
    maxPrice?: number
    sortBy?: SortBy
  }) => {
    updateParams({
      category: newFilters.category !== undefined ? newFilters.category : category,
      city: newFilters.city !== undefined ? newFilters.city : city,
      minPrice: newFilters.minPrice !== undefined ? newFilters.minPrice : minPrice,
      maxPrice: newFilters.maxPrice !== undefined ? newFilters.maxPrice : maxPrice,
      sortBy: newFilters.sortBy !== undefined ? newFilters.sortBy : sortBy,
      offset: 0,
    })
  }

  const updateParams = (updates: Record<string, string | number | undefined>) => {
    const newParams = new URLSearchParams(searchParams)

    Object.entries(updates).forEach(([key, value]) => {
      if (value === undefined || value === '' || value === 0 || value === 'relevance') {
        newParams.delete(key)
      } else {
        newParams.set(key, String(value))
      }
    })

    setSearchParams(newParams)
  }

  const totalPages = Math.ceil(total / limit)
  const currentPage = Math.floor(offset / limit) + 1

  const goToPage = (page: number) => {
    updateParams({ offset: (page - 1) * limit })
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  return (
    <div className="animate-fade-in-up px-4 sm:px-6 lg:px-8">
      <div className="flex flex-col sm:flex-row justify-between items-start sm:items-center gap-4 mb-6">
        <h1 className="text-2xl sm:text-3xl font-bold text-[#1C1C1C] dark:text-gray-100">Каталог цветов</h1>
        <SearchBar key={q} onSearch={handleSearch} initialValue={q} />
      </div>

      <Filters
        onFilter={(filters) => {
          handleFilter({
            ...filters,
            sortBy: filters.sortBy as SortBy | undefined,
          })
        }}
        initialFilters={{
          category: category,
          city: city,
          minPrice: minPrice,
          maxPrice: maxPrice,
          sortBy: sortBy,
        }}
      />

      {/* Область сетки: показываем загрузку/ошибку/товары */}
      {loading ? (
        <div className="text-center py-12 text-gray-400">Загрузка...</div>
      ) : error ? (
        <div className="text-center py-12 text-red-500">{error}</div>
      ) : products.length === 0 ? (
        <div className="text-center py-12 mt-6">
          <p className="text-gray-400 text-lg">{q || category || city ? 'Ничего не найдено' : 'Товаров не найдено'}</p>
          <p className="text-gray-400 text-sm mt-2">
            {q || category || city
              ? 'Попробуйте изменить параметры поиска или фильтра'
              : 'Попробуйте изменить параметры фильтра'}
          </p>
        </div>
      ) : (
        <>
          <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4 gap-5 mt-6">
            {products.map((product) => (
              <div
                key={product.id}
                onClick={() => openModal(product.id)}
                className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] hover:shadow-[0_8px_30px_rgba(0,0,0,0.08)] transition-all duration-300 p-5 cursor-pointer h-full flex flex-col border border-gray-100 dark:border-gray-700"
              >
                <div className="aspect-square bg-gray-50 dark:bg-gray-900 rounded-xl mb-3 flex items-center justify-center overflow-hidden">
                  {product.images && product.images.length > 0 ? (
                    <img
                      src={assetUrl(product.images[0], ASSET_ORIGINS.products)}
                      alt={product.name}
                      className="w-full h-full object-cover"
                      loading="lazy"
                    />
                  ) : (
                    <FaLeaf className="text-gray-300 dark:text-gray-600 text-5xl" />
                  )}
                </div>
                <h3 className="font-semibold text-[#1C1C1C] dark:text-gray-100 truncate text-base">{product.name}</h3>
                {product.shop_name && (
                  <p className="text-xs text-gray-400 mt-1">
                    Магазин: {product.shop_name}
                  </p>
                )}
                <div className="flex items-baseline gap-0.5 mt-1">
                  <span className="text-[#8A9A86] font-bold text-xl">{product.price}</span>
                  <span className="text-gray-400 text-sm font-medium">{CURRENCY}</span>
                </div>
                {product.old_price && (
                  <p className="text-gray-400 text-sm line-through">{product.old_price} {CURRENCY}</p>
                )}
                {product.tags && product.tags.length > 0 && (
                  <div className="flex flex-wrap gap-1 mt-2">
                    {product.tags.slice(0, 3).map((tag) => (
                      <span key={tag} className="bg-gray-50 dark:bg-gray-700 text-[#1C1C1C] dark:text-gray-200 text-xs px-2 py-0.5 rounded-full border border-gray-200 dark:border-gray-600">
                        {tag}
                      </span>
                    ))}
                  </div>
                )}
              </div>
            ))}
          </div>

          {/* Пагинация */}
          {totalPages > 1 && (
            <div className="flex justify-center items-center gap-2 mt-8">
              <button
                onClick={() => goToPage(currentPage - 1)}
                disabled={currentPage === 1}
                className="px-4 py-2 border border-gray-200 dark:border-gray-600 rounded-xl hover:border-[#8A9A86] disabled:opacity-50 disabled:cursor-not-allowed transition flex items-center gap-1 text-[#1C1C1C] dark:text-gray-100"
              >
                <FaChevronLeft className="text-sm" />
                Назад
              </button>
              <span className="px-4 py-2 text-[#1C1C1C] dark:text-gray-100 font-medium">
                {currentPage} / {totalPages}
              </span>
              <button
                onClick={() => goToPage(currentPage + 1)}
                disabled={currentPage === totalPages}
                className="px-4 py-2 border border-gray-200 dark:border-gray-600 rounded-xl hover:border-[#8A9A86] disabled:opacity-50 disabled:cursor-not-allowed transition flex items-center gap-1 text-[#1C1C1C] dark:text-gray-100"
              >
                Вперед
                <FaChevronRight className="text-sm" />
              </button>
            </div>
          )}
        </>
      )}

      <ProductModal productId={selectedProductId} onClose={closeModal} />
    </div>
  )
}

export default Catalog
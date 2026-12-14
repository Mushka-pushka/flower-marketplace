import { useEffect, useState } from 'react'
import { FaFilter, FaUndo } from 'react-icons/fa'
import { getCategories, getCities } from '../../api/catalog.api'
import type { Category, City } from '../../api/catalog.api'
import type { ReactElement } from 'react'

interface FiltersProps {
  onFilter: (filters: {
    category?: string
    city?: string
    minPrice?: number
    maxPrice?: number
    sortBy?: string
  }) => void
  initialFilters?: {
    category?: string
    city?: string
    minPrice?: number
    maxPrice?: number
    sortBy?: string
  }
}

const Filters = ({ onFilter, initialFilters = {} }: FiltersProps) => {
  const [categories, setCategories] = useState<Category[]>([])
  const [loadingCategories, setLoadingCategories] = useState(true)
  const [cities, setCities] = useState<City[]>([])
  const [selectedCategory, setSelectedCategory] = useState(initialFilters.category || '')
  const [selectedCity, setSelectedCity] = useState(initialFilters.city || '')
  const [minPrice, setMinPrice] = useState(initialFilters.minPrice?.toString() || '')
  const [maxPrice, setMaxPrice] = useState(initialFilters.maxPrice?.toString() || '')
  const [sortBy, setSortBy] = useState(initialFilters.sortBy || 'relevance')

  useEffect(() => {
    const fetchCategories = async () => {
      try {
        setLoadingCategories(true)
        const data = await getCategories()
        setCategories(Array.isArray(data) ? data : [])
      } catch (error) {
        console.error('Ошибка загрузки категорий:', error)
        setCategories([])
      } finally {
        setLoadingCategories(false)
      }
    }
    fetchCategories()
  }, [])

  useEffect(() => {
    getCities()
      .then((data) => setCities(Array.isArray(data) ? data : []))
      .catch(() => setCities([]))
  }, [])

  useEffect(() => {
    setSelectedCategory(initialFilters.category || '')
    setSelectedCity(initialFilters.city || '')
    setMinPrice(initialFilters.minPrice?.toString() || '')
    setMaxPrice(initialFilters.maxPrice?.toString() || '')
    setSortBy(initialFilters.sortBy || 'relevance')
  }, [initialFilters])

  const applyFilters = () => {
    onFilter({
      category: selectedCategory || undefined,
      city: selectedCity || undefined,
      minPrice: minPrice ? Number(minPrice) : undefined,
      maxPrice: maxPrice ? Number(maxPrice) : undefined,
      sortBy: sortBy || undefined,
    })
  }

  const resetFilters = () => {
    setSelectedCategory('')
    setSelectedCity('')
    setMinPrice('')
    setMaxPrice('')
    setSortBy('relevance')
    onFilter({
      category: '',
      city: '',
      minPrice: undefined,
      maxPrice: undefined,
      sortBy: 'relevance',
    })
  }

  const handlePriceChange = (value: string, setter: (val: string) => void) => {
    if (/^\d*\.?\d*$/.test(value)) {
      setter(value)
    }
  }

  const cityValue =
    cities.find((c) => c.name.toLowerCase() === selectedCity.toLowerCase())?.name ?? selectedCity

  const renderCategories = () => {
    const parents = categories.filter((c) => !c.parent_id)
    const children = categories.filter((c) => c.parent_id)

    const options: ReactElement[] = []

    parents.forEach((parent) => {
      options.push(
        <option key={parent.id} value={parent.slug}>
          {parent.name}
        </option>
      )

      children
        .filter((c) => c.parent_id === parent.id)
        .forEach((child) => {
          options.push(
            <option key={child.id} value={child.slug}>
              &nbsp;&nbsp;— {child.name}
            </option>
          )
        })
    })

    if (parents.length === 0 && children.length > 0) {
      children.forEach((cat) => {
        options.push(
          <option key={cat.id} value={cat.slug}>
            {cat.name}
          </option>
        )
      })
    }

    return options
  }

  return (
    <div className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-4 sm:p-5 space-y-4 border border-gray-100 dark:border-gray-700 transition-colors">
      <div className="flex flex-col sm:flex-row sm:flex-wrap gap-4 items-start sm:items-end">
        {/* Категория */}
        <div className="w-full sm:flex-1 sm:min-w-[150px]">
          <label className="block text-sm font-medium text-[#1C1C1C] dark:text-gray-100 mb-1.5">Категория</label>
          <select
            value={selectedCategory}
            onChange={(e) => setSelectedCategory(e.target.value)}
            className="w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 text-sm"
            disabled={loadingCategories}
          >
            <option value="">
              {loadingCategories ? 'Загрузка категорий...' : 'Все категории'}
            </option>
            {!loadingCategories && renderCategories()}
          </select>
        </div>

        {/* Город */}
        <div className="w-full sm:flex-1 sm:min-w-[150px]">
          <label className="block text-sm font-medium text-[#1C1C1C] dark:text-gray-100 mb-1.5">Город</label>
          <select
            value={cityValue}
            onChange={(e) => setSelectedCity(e.target.value)}
            className="w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 text-sm"
          >
            <option value="">Все города</option>
            {cities.map((c) => (
              <option key={c.name} value={c.name}>
                {c.name} ({c.products_count})
              </option>
            ))}
            {cityValue && !cities.some((c) => c.name === cityValue) && (
              <option value={cityValue}>{cityValue}</option>
            )}
          </select>
        </div>

        {/* Цена от */}
        <div className="w-full sm:flex-1 sm:min-w-[100px]">
          <label className="block text-sm font-medium text-[#1C1C1C] dark:text-gray-100 mb-1.5">Цена от</label>
          <input
            type="text"
            value={minPrice}
            onChange={(e) => handlePriceChange(e.target.value, setMinPrice)}
            placeholder="0"
            className="w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 text-sm placeholder:text-gray-400 dark:placeholder:text-gray-500"
          />
        </div>

        {/* Цена до */}
        <div className="w-full sm:flex-1 sm:min-w-[100px]">
          <label className="block text-sm font-medium text-[#1C1C1C] dark:text-gray-100 mb-1.5">Цена до</label>
          <input
            type="text"
            value={maxPrice}
            onChange={(e) => handlePriceChange(e.target.value, setMaxPrice)}
            placeholder="1000"
            className="w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 text-sm placeholder:text-gray-400 dark:placeholder:text-gray-500"
          />
        </div>

        {/* Сортировка */}
        <div className="w-full sm:flex-1 sm:min-w-[150px]">
          <label className="block text-sm font-medium text-[#1C1C1C] dark:text-gray-100 mb-1.5">Сортировка</label>
          <select
            value={sortBy}
            onChange={(e) => setSortBy(e.target.value)}
            className="w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 text-sm"
          >
            <option value="relevance">По релевантности</option>
            <option value="price_asc">Сначала дешёвые</option>
            <option value="price_desc">Сначала дорогие</option>
            <option value="rating">По рейтингу</option>
            <option value="newest">Сначала новые</option>
          </select>
        </div>

        {/* Кнопки */}
        <div className="w-full sm:w-auto flex flex-col sm:flex-row gap-2 mt-2 sm:mt-0">
          <button
            onClick={applyFilters}
            className="w-full sm:w-auto bg-[#8A9A86] text-white px-5 py-2.5 rounded-xl hover:bg-[#7A8A76] transition flex items-center justify-center gap-2 text-sm font-medium"
          >
            <FaFilter className="text-sm" />
            Применить
          </button>
          <button
            onClick={resetFilters}
            className="w-full sm:w-auto bg-gray-100 dark:bg-gray-700 text-[#1C1C1C] dark:text-gray-200 px-5 py-2.5 rounded-xl hover:bg-gray-200 dark:hover:bg-gray-600 transition flex items-center justify-center gap-2 text-sm font-medium"
          >
            <FaUndo className="text-sm" />
            Сбросить
          </button>
        </div>
      </div>
    </div>
  )
}

export default Filters
import { useEffect, useState } from 'react'
import {
  FaBox,
  FaDollarSign,
  FaChartBar,
  FaShoppingCart,
  FaCalendarAlt,
} from 'react-icons/fa'
import {
  PieChart,
  Pie,
  Cell,
  LineChart,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
  ResponsiveContainer,
} from 'recharts'
import {
  getSellerAnalytics,
  getStatusStats,
  getPopularProducts,
  getSalesDynamics,
} from '../api/analytics.api'
import type {
  SellerAnalytics,
  StatusStat,
  PopularProduct,
  SalesDay,
} from '../api/analytics.api'
import { CURRENCY } from '../constants'
import { formatMoney } from '../utils/format'

const SellerAnalyticsPage = () => {
  const [loading, setLoading] = useState(true)
  const [analytics, setAnalytics] = useState<SellerAnalytics | null>(null)
  const [statusStats, setStatusStats] = useState<StatusStat[]>([])
  const [popularProducts, setPopularProducts] = useState<PopularProduct[]>([])
  const [salesDynamics, setSalesDynamics] = useState<SalesDay[]>([])
  const [period, setPeriod] = useState(30)

  const STATUS_COLORS: Record<string, string> = {
    pending: '#FBBF24',
    confirmed: '#3B82F6',
    preparing: '#8B5CF6',
    packing: '#6366F1',
    delivery: '#F97316',
    delivered: '#22C55E',
    cancelled: '#EF4444',
    paid: '#06B6D4',
  }

  const STATUS_LABELS: Record<string, string> = {
    pending: 'Ожидает',
    confirmed: 'Подтверждён',
    preparing: 'Готовится',
    packing: 'Упаковывается',
    delivery: 'В доставке',
    delivered: 'Доставлен',
    cancelled: 'Отменён',
    paid: 'Оплачен',
  }

  useEffect(() => {
    let cancelled = false
    const fetchAnalytics = async () => {
      try {
        setLoading(true)
        const [a, s, p, d] = await Promise.all([
          getSellerAnalytics(),
          getStatusStats(),
          getPopularProducts(5),
          getSalesDynamics(period),
        ])
        if (cancelled) return
        setAnalytics(a)
        setStatusStats(s)
        setPopularProducts(p)
        setSalesDynamics(d)
      } catch {
        // Ошибку уже покажет глобальный интерсептор
      } finally {
        if (!cancelled) setLoading(false)
      }
    }

    fetchAnalytics()

    return () => {
      cancelled = true
    }
  }, [period])

  if (loading) {
    return <div className="text-center py-8 text-gray-400">Загрузка аналитики...</div>
  }

  return (
    <div className="space-y-6">
      <h2 className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 flex items-center gap-2">
        <FaChartBar className="text-[#8A9A86]" />
        Аналитика магазина
      </h2>

      {/* Период */}
      <div className="flex items-center gap-4">
        <span className="text-sm font-medium text-[#1C1C1C] dark:text-gray-100 flex items-center gap-1">
          <FaCalendarAlt className="text-[#8A9A86]" />
          Период графика динамики:
        </span>
        <select
          value={period}
          onChange={(e) => setPeriod(Number(e.target.value))}
          className="px-4 py-2 border border-gray-200 dark:border-gray-600 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 text-sm"
        >
          <option value={7}>7 дней</option>
          <option value={14}>14 дней</option>
          <option value={30}>30 дней</option>
          <option value={90}>90 дней</option>
        </select>
      </div>

      {/* Карточки статистики */}
      {analytics && (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
          <div className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-5 border border-gray-100 dark:border-gray-700">
            <div className="flex items-center gap-3">
              <div className="w-10 h-10 bg-[#8A9A86]/10 rounded-xl flex items-center justify-center flex-shrink-0">
                <FaShoppingCart className="text-[#8A9A86]" />
              </div>
              <div className="min-w-0">
                <p className="text-sm text-gray-400">Всего заказов</p>
                <p className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 break-words">{analytics.total_orders}</p>
              </div>
            </div>
          </div>
          <div className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-5 border border-gray-100 dark:border-gray-700">
            <div className="flex items-center gap-3">
              <div className="w-10 h-10 bg-green-50 dark:bg-green-900/20 rounded-xl flex items-center justify-center flex-shrink-0">
                <FaDollarSign className="text-green-600 dark:text-green-400" />
              </div>
              <div className="min-w-0">
                <p className="text-sm text-gray-400">Выручка</p>
                <p className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 break-words">
                  {formatMoney(analytics.total_revenue)} {CURRENCY}
                </p>
              </div>
            </div>
          </div>
          <div className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-5 border border-gray-100 dark:border-gray-700">
            <div className="flex items-center gap-3">
              <div className="w-10 h-10 bg-blue-50 dark:bg-blue-900/20 rounded-xl flex items-center justify-center flex-shrink-0">
                <FaBox className="text-blue-600 dark:text-blue-400" />
              </div>
              <div className="min-w-0">
                <p className="text-sm text-gray-400">Доставлено</p>
                <p className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 break-words">{analytics.completed_orders}</p>
              </div>
            </div>
          </div>
          <div className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-5 border border-gray-100 dark:border-gray-700">
            <div className="flex items-center gap-3">
              <div className="w-10 h-10 bg-purple-50 dark:bg-purple-900/20 rounded-xl flex items-center justify-center flex-shrink-0">
                <FaChartBar className="text-purple-600 dark:text-purple-400" />
              </div>
              <div className="min-w-0">
                <p className="text-sm text-gray-400">Средний чек</p>
                <p className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 break-words">
                  {formatMoney(analytics.average_order_sum)} {CURRENCY}
                </p>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Графики */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        {/* Круговая диаграмма статусов */}
        <div className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-5 border border-gray-100 dark:border-gray-700">
          <h3 className="text-lg font-semibold text-[#1C1C1C] dark:text-gray-100 mb-4">Статусы заказов</h3>
          {statusStats.length > 0 ? (
            <div className="h-64">
              <ResponsiveContainer width="100%" height="100%">
                <PieChart>
                  <Pie
                    data={statusStats}
                    cx="50%"
                    cy="50%"
                    innerRadius={60}
                    outerRadius={80}
                    paddingAngle={2}
                    dataKey="count"
                    nameKey="status"
                  >
                    {statusStats.map((entry) => (
                      <Cell
                        key={entry.status}
                        fill={STATUS_COLORS[entry.status] || '#9CA3AF'}
                      />
                    ))}
                  </Pie>
                  <Tooltip
                    formatter={(value, name) => [`${value} заказов`, STATUS_LABELS[name as string] || name]}
                  />
                </PieChart>
              </ResponsiveContainer>
            </div>
          ) : (
            <p className="text-gray-400 text-sm">Нет данных по статусам</p>
          )}
        </div>

        {/* Популярные товары */}
        <div className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-5 border border-gray-100 dark:border-gray-700">
          <h3 className="text-lg font-semibold text-[#1C1C1C] dark:text-gray-100 mb-4">Популярные товары</h3>
          {popularProducts.length > 0 ? (
            <div className="space-y-3">
              {popularProducts.map((product, index) => (
                <div
                  key={product.product_id}
                  className="flex items-center gap-3 p-2 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-700 transition"
                >
                  <span className="text-lg font-bold text-[#8A9A86] w-8 flex-shrink-0">
                    #{index + 1}
                  </span>
                  <div className="flex-1 min-w-0">
                    <p className="font-medium text-[#1C1C1C] dark:text-gray-100 text-sm truncate">
                      {product.product_name}
                    </p>
                    <p className="text-xs text-gray-400">
                      Продано: {product.total_sold} шт. • {product.orders_count} заказов
                    </p>
                  </div>
                  <span className="text-sm font-bold text-[#8A9A86] flex-shrink-0">
                    {formatMoney(product.total_revenue)} {CURRENCY}
                  </span>
                </div>
              ))}
            </div>
          ) : (
            <p className="text-gray-400 text-sm">Нет данных по популярным товарам</p>
          )}
        </div>
      </div>

      {/* График динамики продаж */}
      <div className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-5 border border-gray-100 dark:border-gray-700">
        <h3 className="text-lg font-semibold text-[#1C1C1C] dark:text-gray-100 mb-4">Динамика продаж</h3>
        {salesDynamics.length > 0 ? (
          <div className="h-72">
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={salesDynamics}>
                <CartesianGrid strokeDasharray="3 3" stroke="#374151" /> {/* Тёмный цвет для сетки */}
                <XAxis
                  dataKey="date"
                  tick={{ fontSize: 12, fill: '#9CA3AF' }}
                  tickFormatter={(date: string) => new Date(date).toLocaleDateString('ru-RU')}
                />
                <YAxis
                  yAxisId="left"
                  tick={{ fontSize: 12, fill: '#9CA3AF' }}
                  tickFormatter={(value: number) => formatMoney(value)}
                />
                <YAxis
                  yAxisId="right"
                  orientation="right"
                  tick={{ fontSize: 12, fill: '#9CA3AF' }}
                  tickFormatter={(value: number) => `${value} шт.`}
                />
                <Tooltip
                  contentStyle={{ backgroundColor: '#1F2937', borderColor: '#374151', color: '#F3F4F6' }}
                  itemStyle={{ color: '#F3F4F6' }}
                  formatter={(value, name) => {
                    if (name === 'revenue') return [`${formatMoney(value as number)} ${CURRENCY}`, 'Выручка']
                    if (name === 'orders_count') return [`${value} заказов`, 'Заказы']
                    return [value, name]
                  }}
                  labelFormatter={(label) => {
                    if (typeof label === 'string') {
                      return new Date(label).toLocaleDateString('ru-RU')
                    }
                    return label
                  }}
                />
                <Legend />
                <Line
                  yAxisId="left"
                  type="monotone"
                  dataKey="revenue"
                  stroke="#8A9A86"
                  strokeWidth={2}
                  name="revenue"
                  dot={{ r: 3 }}
                />
                <Line
                  yAxisId="right"
                  type="monotone"
                  dataKey="orders_count"
                  stroke="#3B82F6"
                  strokeWidth={2}
                  name="orders_count"
                  dot={{ r: 3 }}
                />
              </LineChart>
            </ResponsiveContainer>
          </div>
        ) : (
          <p className="text-gray-400 text-sm">Нет данных по динамике продаж</p>
        )}
      </div>
    </div>
  )
}

export default SellerAnalyticsPage
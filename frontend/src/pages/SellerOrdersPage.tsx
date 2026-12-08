import { useEffect, useState } from 'react'
import { createPortal } from 'react-dom'
import {
  FaBox,
  FaTimes,
  FaShoppingBag,
  FaFilter,
  FaSearch,
  FaCheckCircle,
  FaTimesCircle,
} from 'react-icons/fa'
import { getShopOrders, getOrderDetails } from '../api/order.api'
import type { Order, OrderDetails } from '../api/order.api'
import OrderTimeline from '../components/OrderTimeline'
import { useBodyScrollLock } from '../hooks/useBodyScrollLock'
import { usePolling } from '../hooks/usePolling'
import { CURRENCY } from '../constants'

const SellerOrdersPage = () => {
  const [orders, setOrders] = useState<Order[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [selectedOrder, setSelectedOrder] = useState<OrderDetails | null>(null)
  const [isModalOpen, setIsModalOpen] = useState(false)
  const [statusFilter, setStatusFilter] = useState<string>('all')
  const [searchQuery, setSearchQuery] = useState('')

  useBodyScrollLock(isModalOpen)

  const fetchOrders = async (silent = false) => {
    try {
      if (!silent) setLoading(true)
      const data = await getShopOrders()
      setOrders(Array.isArray(data) ? data : [])
      setError('')
    } catch {
      if (!silent) setOrders([])
    } finally {
      if (!silent) setLoading(false)
    }
  }

  useEffect(() => {
    fetchOrders(false)
  }, [])

  usePolling(() => fetchOrders(true), 15000)

  const handleOrderClick = async (orderId: string) => {
    try {
      const details = await getOrderDetails(orderId)
      setSelectedOrder(details)
      setIsModalOpen(true)
    } catch {
    }
  }

  const handleStatusUpdate = async () => {
    await fetchOrders(true)
    if (selectedOrder) {
      try {
        const updated = await getOrderDetails(selectedOrder.order.id)
        setSelectedOrder(updated)
      } catch {
        setIsModalOpen(false)
      }
    }
  }

  const getStatusLabel = (status: string) => {
    const map: Record<string, string> = {
      pending: 'Ожидает оплаты',
      paid: 'Оплачен, ждёт подтверждения',
      confirmed: 'Подтверждён',
      preparing: 'Собирается',
      packing: 'Упаковывается',
      delivery: 'В доставке',
      delivered: 'Доставлен',
      cancelled: 'Отменён',
    }
    return map[status] || status
  }

  const getStatusColor = (status: string) => {
    const map: Record<string, string> = {
      pending: 'text-yellow-600 bg-yellow-50 border-yellow-200 dark:text-yellow-400 dark:bg-yellow-900/20 dark:border-yellow-800',
      paid: 'text-blue-600 bg-blue-50 border-blue-200 dark:text-blue-400 dark:bg-blue-900/20 dark:border-blue-800',
      confirmed: 'text-blue-600 bg-blue-50 border-blue-200 dark:text-blue-400 dark:bg-blue-900/20 dark:border-blue-800',
      preparing: 'text-purple-600 bg-purple-50 border-purple-200 dark:text-purple-400 dark:bg-purple-900/20 dark:border-purple-800',
      packing: 'text-indigo-600 bg-indigo-50 border-indigo-200 dark:text-indigo-400 dark:bg-indigo-900/20 dark:border-indigo-800',
      delivery: 'text-orange-600 bg-orange-50 border-orange-200 dark:text-orange-400 dark:bg-orange-900/20 dark:border-orange-800',
      delivered: 'text-green-600 bg-green-50 border-green-200 dark:text-green-400 dark:bg-green-900/20 dark:border-green-800',
      cancelled: 'text-red-600 bg-red-50 border-red-200 dark:text-red-400 dark:bg-red-900/20 dark:border-red-800',
    }
    return map[status] || 'text-gray-600 bg-gray-50 border-gray-200 dark:text-gray-300 dark:bg-gray-700 dark:border-gray-600'
  }

  const filteredOrders = orders.filter((order) => {
    if (statusFilter === 'all' && order.current_status === 'pending') return false
    if (statusFilter !== 'all' && order.current_status !== statusFilter) return false

    if (searchQuery) {
      const query = searchQuery.toLowerCase()
      const orderId = order.id.toLowerCase()
      const customerName = `${order.customer_first_name || ''} ${order.customer_last_name || ''}`.toLowerCase()
      const customerEmail = (order.customer_email || '').toLowerCase()
      const productNames = (order.product_names || '').toLowerCase()

      return orderId.includes(query) ||
        customerName.includes(query) ||
        customerEmail.includes(query) ||
        productNames.includes(query)
    }

    return true
  })

  const statusOptions = [
    { value: 'all', label: 'Все активные' },
    { value: 'pending', label: 'Ждут оплаты' },
    { value: 'paid', label: 'Оплачены' },
    { value: 'confirmed', label: 'Подтверждены' },
    { value: 'preparing', label: 'Готовятся' },
    { value: 'packing', label: 'Упаковываются' },
    { value: 'delivery', label: 'В доставке' },
    { value: 'delivered', label: 'Доставлены' },
    { value: 'cancelled', label: 'Отменены' },
  ]

  if (loading && orders.length === 0) {
    return <div className="text-center py-8 text-gray-400">Загрузка заказов...</div>
  }

  if (error) {
    return <div className="text-center py-8 text-red-500">{error}</div>
  }

  if (!orders || orders.length === 0) {
    return (
      <div>
        <h2 className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-4 flex items-center gap-2">
          <FaBox className="text-[#8A9A86]" />
          Заказы магазина
        </h2>
        <p className="text-gray-400 text-base">У вашего магазина пока нет заказов</p>
      </div>
    )
  }

  return (
    <div>
      <h2 className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-4 flex items-center gap-2">
        <FaBox className="text-[#8A9A86]" />
        Заказы магазина
      </h2>

      {/* Фильтр и поиск */}
      <div className="flex flex-wrap items-center gap-3 mb-4">
        <div className="flex items-center gap-2">
          <FaFilter className="text-[#8A9A86]" />
          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
            className="px-4 py-2 border border-gray-200 dark:border-gray-600 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition bg-white dark:bg-gray-800 text-[#1C1C1C] dark:text-gray-100 text-sm"
          >
            {statusOptions.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
        </div>

        <div className="flex-1 min-w-[200px] relative">
          <FaSearch className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400 text-sm" />
          <input
            type="text"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="Поиск по номеру заказа или покупателю..."
            className="w-full pl-9 pr-4 py-2 border border-gray-200 dark:border-gray-600 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition bg-white dark:bg-gray-800 text-[#1C1C1C] dark:text-gray-100 text-sm placeholder:text-gray-400 dark:placeholder:text-gray-500"
          />
        </div>

        <span className="text-sm text-gray-400 ml-auto whitespace-nowrap">
          Найдено: {filteredOrders.length} из {orders.length} заказов
        </span>
      </div>

      {/* Список заказов */}
      <div className="space-y-3">
        {filteredOrders.map((order) => (
          <div
            key={order.id}
            onClick={() => handleOrderClick(order.id)}
            className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] hover:shadow-[0_8px_30px_rgba(0,0,0,0.08)] transition-all duration-300 p-4 cursor-pointer border border-gray-100 dark:border-gray-700"
          >
            <div className="flex justify-between items-start">
              <div className="flex-1">
                <div className="flex items-center gap-3 flex-wrap">
                  <p className="text-sm font-medium text-[#1C1C1C] dark:text-gray-100">
                    Заказ #{order.id.slice(0, 8)}
                  </p>
                  <span className={`px-3 py-1 rounded-full text-xs font-medium border ${getStatusColor(order.current_status)}`}>
                    {getStatusLabel(order.current_status)}
                  </span>
                </div>
                <p className="text-sm text-gray-400 mt-1">
                  {order.customer_first_name} {order.customer_last_name} • {order.customer_email}
                </p>
                <p className="text-sm text-gray-400">
                  {new Date(order.created_at).toLocaleDateString('ru-RU', {
                    day: '2-digit',
                    month: '2-digit',
                    year: 'numeric',
                  })} • Сумма: <span className="font-bold text-[#8A9A86]">{order.total_amount} {CURRENCY}</span>
                </p>
                <p className="text-sm text-gray-400">
                  Товары: <span className="text-[#1C1C1C] dark:text-gray-100 font-medium">
                    {order.product_names ? order.product_names.split(', ').slice(0, 3).join(', ') + (order.product_names.split(',').length > 3 ? '...' : '') : '—'}
                  </span>
                </p>
              </div>

              <div className="flex flex-col items-end gap-2">
                {order.current_status === 'delivered' && (
                  <span className="text-xs text-green-600 dark:text-green-400 font-medium flex items-center gap-1">
                    <FaCheckCircle className="text-xs" /> Завершён
                  </span>
                )}
                {order.current_status === 'cancelled' && (
                  <span className="text-xs text-red-600 dark:text-red-400 font-medium flex items-center gap-1">
                    <FaTimesCircle className="text-xs" /> Отменён
                  </span>
                )}
                {order.current_status !== 'delivered' && order.current_status !== 'cancelled' && (
                  <span className="text-xs text-gray-400">
                    Нажмите, чтобы изменить статус
                  </span>
                )}
              </div>
            </div>
          </div>
        ))}

        {filteredOrders.length === 0 && (
          <p className="text-center text-gray-400 py-8">
            Заказы не найдены. Попробуйте изменить фильтры.
          </p>
        )}
      </div>

      {/* Модалка деталей заказа */}
      {isModalOpen &&
        selectedOrder &&
        createPortal(
          <div
            className="fixed inset-0 z-[9999] flex items-center justify-center bg-black/40 backdrop-blur-sm p-4"
            onClick={() => setIsModalOpen(false)}
          >
            <div
              className="bg-white dark:bg-gray-800 rounded-2xl w-full max-w-2xl max-h-[90vh] overflow-y-auto p-6 shadow-[0_8px_40px_rgba(0,0,0,0.08)] border border-gray-100 dark:border-gray-700 animate-fade-in-up"
              onClick={(e) => e.stopPropagation()}
            >
              <div className="flex justify-between items-center mb-4 pb-3 border-b border-gray-100 dark:border-gray-700">
                <h2 className="text-xl font-bold text-[#1C1C1C] dark:text-gray-100 flex items-center gap-2">
                  <FaShoppingBag className="text-[#8A9A86]" />
                  Заказ #{selectedOrder.order.id.slice(0, 8)}
                </h2>
                <button
                  onClick={() => setIsModalOpen(false)}
                  className="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300 text-2xl leading-none transition flex-shrink-0"
                >
                  <FaTimes />
                </button>
              </div>

              <div className="mb-4">
                <p className="text-sm text-gray-400">
                  Покупатель: <span className="font-medium text-[#1C1C1C] dark:text-gray-100">
                    {selectedOrder.customer_first_name} {selectedOrder.customer_last_name}
                  </span>
                </p>

                <p className="text-sm text-gray-400">
                  Email: <span className="font-medium text-[#1C1C1C] dark:text-gray-100">{selectedOrder.customer_email}</span>
                </p>

                {selectedOrder.customer_phone && (
                  <p className="text-sm text-[#1C1C1C] dark:text-gray-100 mt-1">
                    Телефон:{' '}
                    <a
                      href={`tel:${selectedOrder.customer_phone}`}
                      className="text-[#8A9A86] hover:underline font-medium"
                    >
                      {selectedOrder.customer_phone}
                    </a>
                  </p>
                )}

                {selectedOrder.delivery_address && (
                  <div className="text-sm text-[#1C1C1C] dark:text-gray-100 mt-1">
                    Адрес: <span className="font-medium">
                      {selectedOrder.delivery_address.address}
                      {selectedOrder.delivery_address.entrance && `, подъезд ${selectedOrder.delivery_address.entrance}`}
                      {selectedOrder.delivery_address.floor && `, этаж ${selectedOrder.delivery_address.floor}`}
                      {selectedOrder.delivery_address.intercom && `, домофон ${selectedOrder.delivery_address.intercom}`}
                    </span>
                    {selectedOrder.delivery_address.comment && (
                      <p className="text-xs text-gray-500 dark:text-gray-400 mt-0.5">
                        Комментарий: {selectedOrder.delivery_address.comment}
                      </p>
                    )}
                  </div>
                )}

                <p className="text-sm text-gray-400 mt-2">
                  Сумма: <span className="font-bold text-[#8A9A86]">{selectedOrder.order.total_amount} {CURRENCY}</span>
                </p>
                <p className="text-sm text-gray-400">
                  Статус:{' '}
                  <span
                    className={`px-3 py-1 rounded-full text-xs font-medium border ${getStatusColor(
                      selectedOrder.order.current_status
                    )}`}
                  >
                    {getStatusLabel(selectedOrder.order.current_status)}
                  </span>
                </p>
              </div>

              <div className="border-t border-gray-100 dark:border-gray-700 pt-4">
                <h3 className="font-semibold text-[#1C1C1C] dark:text-gray-100 mb-3">История статусов</h3>
                <OrderTimeline
                  statuses={selectedOrder.statuses}
                  orderId={selectedOrder.order.id}
                  currentStatus={selectedOrder.order.current_status}
                  onStatusUpdate={handleStatusUpdate}
                />
              </div>

              <div className="border-t border-gray-100 dark:border-gray-700 pt-4 mt-4">
                <h3 className="font-semibold text-[#1C1C1C] dark:text-gray-100 mb-2">Товары</h3>
                <div className="space-y-2">
                  {selectedOrder.items.map((item) => (
                    <div
                      key={item.id}
                      className="flex justify-between text-sm border-b border-gray-100 dark:border-gray-700 pb-2 last:border-0"
                    >
                      <span className="text-gray-400">
                        {item.quantity} × {item.price} {CURRENCY}
                      </span>
                      <span className="text-[#1C1C1C] dark:text-gray-100 font-medium">{item.total} {CURRENCY}</span>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </div>,
          document.body
        )}
    </div>
  )
}

export default SellerOrdersPage
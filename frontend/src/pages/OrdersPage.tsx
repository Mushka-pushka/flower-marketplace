import { useEffect, useState, useMemo } from 'react'
import { createPortal } from 'react-dom'
import { useNavigate } from 'react-router-dom'
import {
  FaBox,
  FaTimes,
  FaShoppingBag,
  FaChevronLeft,
  FaChevronRight,
  FaStar,
  FaRegStar,
  FaCreditCard,
} from 'react-icons/fa'
import { getMyOrderItems, getOrderDetails } from '../api/order.api'
import type { OrderItemWithStatus, OrderDetails } from '../api/order.api'
import { getPaymentByOrder, createPayment, PENDING_CHECKOUT_KEY } from '../api/payment.api'
import type { PendingCheckout } from '../api/payment.api'
import { getMyReviews, createReview } from '../api/catalog.api'
import OrderTimeline from '../components/OrderTimeline'
import { useAuth } from '../context/AuthContext'
import { toast } from 'react-hot-toast'
import ProductModal from '../components/ProductModal'
import { useBodyScrollLock } from '../hooks/useBodyScrollLock'
import { CURRENCY } from '../constants'
import { usePolling } from '../hooks/usePolling'

const OrdersPage = () => {
  const navigate = useNavigate()
  const { user } = useAuth()
  const [orderItems, setOrderItems] = useState<OrderItemWithStatus[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [selectedOrder, setSelectedOrder] = useState<OrderDetails | null>(null)
  const [isModalOpen, setIsModalOpen] = useState(false)
  const [limit] = useState(10)
  const [offset, setOffset] = useState(0)

  const [reviewModal, setReviewModal] = useState<{
    productId: string
    productName: string
    orderId: string
  } | null>(null)
  const [reviewRating, setReviewRating] = useState(5)
  const [reviewComment, setReviewComment] = useState('')
  const [submittingReview, setSubmittingReview] = useState(false)
  const [hasReviewed, setHasReviewed] = useState<Record<string, boolean>>({})

  const [productModalId, setProductModalId] = useState<string | null>(null)

  useBodyScrollLock(isModalOpen)

  const fetchOrderItems = async () => {
    if (!user) {
      setLoading(false)
      return
    }

    try {
      setLoading(true)
      const data = await getMyOrderItems()
      if (Array.isArray(data)) {
        setOrderItems(data)
      } else {
        setOrderItems([])
      }
    } catch (err: any) {
      console.error('Ошибка загрузки заказов:', err)
      setError(err.response?.data?.error || 'Ошибка загрузки заказов')
      setOrderItems([])
    } finally {
      setLoading(false)
    }
  }

  const fetchUserReviews = async () => {
    try {
      const reviews = await getMyReviews()
      const reviewMap: Record<string, boolean> = {}
      reviews.forEach((review) => {
        reviewMap[review.product_id] = true
      })
      setHasReviewed(reviewMap)
    } catch (error) {
      console.error('Ошибка загрузки отзывов пользователя:', error)
    }
  }

  useEffect(() => {
    if (user?.role === 'customer') {
      fetchOrderItems()
    } else {
      setLoading(false)
      setOrderItems([])
    }
  }, [user])

  useEffect(() => {
    if (isModalOpen && user) {
      fetchUserReviews()
    }
  }, [isModalOpen, user])

  usePolling(fetchOrderItems, 15000, Boolean(user))

  const orders = useMemo(() => {
    const map = new Map<string, OrderItemWithStatus[]>()
    for (const it of orderItems) {
      map.set(it.order_id, [...(map.get(it.order_id) ?? []), it])
    }
    return [...map.values()]
  }, [orderItems])

  const total = orders.length
  const totalPages = Math.ceil(total / limit)
  const currentPage = Math.floor(offset / limit) + 1
  const pageOrders = orders.slice(offset, offset + limit)

  const handleOrderClick = async (orderId: string) => {
    try {
      const details = await getOrderDetails(orderId)
      setSelectedOrder(details)
      setIsModalOpen(true)
    } catch (err) {
      console.error('Ошибка загрузки деталей заказа:', err)
      toast.error('Не удалось загрузить детали заказа')
    }
  }

  const handlePayOrder = async (orderId: string) => {
    try {
      let payment
      try {
        payment = await getPaymentByOrder(orderId, { silent: true })
      } catch {
        payment = await createPayment({ order_id: orderId, payment_method: 'card' })
      }
      const pending: PendingCheckout = {
        payments: [{ orderId, paymentId: payment.id, amount: payment.amount }],
        productIds: [],
      }
      sessionStorage.setItem(PENDING_CHECKOUT_KEY, JSON.stringify(pending))
      navigate('/checkout/pay', { state: pending })
    } catch {
      toast.error('Не удалось перейти к оплате')
    }
  }

  const handleOpenReviewModal = (productId: string, productName: string, orderId: string) => {
    setReviewModal({ productId, productName, orderId })
    setReviewRating(5)
    setReviewComment('')
  }

  const handleSubmitReview = async () => {
    if (!reviewModal) return
    if (!reviewComment.trim()) {
      toast.error('Пожалуйста, напишите комментарий')
      return
    }
    setSubmittingReview(true)
    try {
      await createReview({
        product_id: reviewModal.productId,
        rating: reviewRating,
        comment: reviewComment.trim(),
        order_id: reviewModal.orderId,
      })
      toast.success('Спасибо за ваш отзыв!')
      setReviewModal(null)
      await fetchUserReviews()
      await fetchOrderItems()
    } catch (error) {
      console.error('Ошибка отправки отзыва:', error)
      toast.error('Не удалось отправить отзыв')
    } finally {
      setSubmittingReview(false)
    }
  }

  const handleViewProduct = (productId: string) => {
    setProductModalId(productId)
  }

  const closeProductModal = () => {
    setProductModalId(null)
  }

  const getStatusLabel = (status: string) => {
    const map: Record<string, string> = {
      pending: 'Ожидает оплаты',
      paid: 'Оплачен, ждёт подтверждения',
      confirmed: 'Подтверждён продавцом',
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

  const goToPreviousPage = () => {
    setOffset(Math.max(0, offset - limit))
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  const goToNextPage = () => {
    setOffset(offset + limit)
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  if (loading && orderItems.length === 0) {
    return <div className="text-center py-8 text-gray-400">Загрузка заказов...</div>
  }

  if (error) {
    return <div className="text-center py-8 text-red-500">{error}</div>
  }

  if (total === 0) {
    return (
      <div>
        <h2 className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-4 flex items-center gap-2">
          <FaBox className="text-[#8A9A86]" />
          Мои заказы
        </h2>
        <p className="text-gray-400 text-base">У вас пока нет заказов</p>
      </div>
    )
  }

  const pageBtn =
    'px-4 py-2 border border-gray-200 dark:border-gray-600 rounded-xl text-[#1C1C1C] dark:text-gray-100 hover:border-[#8A9A86] disabled:opacity-50 disabled:cursor-not-allowed transition flex items-center gap-1'

  return (
    <div>
      <h2 className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-4 flex items-center gap-2">
        <FaBox className="text-[#8A9A86]" />
        Мои заказы
      </h2>
      <div className="space-y-3">
        {pageOrders.map((lines) => {
          const head = lines[0]
          const sum = lines.reduce((s, l) => s + l.total, 0)
          const itemsText = lines.map((l) => `${l.product_name} × ${l.quantity}`).join(', ')

          return (
            <div
              key={head.order_id}
              onClick={() => handleOrderClick(head.order_id)}
              className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] hover:shadow-[0_8px_30px_rgba(0,0,0,0.08)] transition-all duration-300 p-4 cursor-pointer border border-gray-100 dark:border-gray-700"
            >
              <div className="flex justify-between items-start gap-3">
                <div>
                  <p className="text-sm font-medium text-[#1C1C1C] dark:text-gray-100">{itemsText}</p>
                  {head.shop_name && (
                    <p className="text-sm text-gray-400">
                      Магазин: <span className="font-medium text-[#1C1C1C] dark:text-gray-100">{head.shop_name}</span>
                    </p>
                  )}
                  <p className="text-sm text-gray-400">
                    {new Date(head.created_at).toLocaleDateString('ru-RU', {
                      day: '2-digit', month: '2-digit', year: 'numeric',
                    })}
                  </p>
                </div>
                <div className="text-right flex-shrink-0">
                  <span className={`px-3 py-1 rounded-full text-xs font-medium border ${getStatusColor(head.order_status)}`}>
                    {getStatusLabel(head.order_status)}
                  </span>
                  <p className="text-lg font-bold text-[#8A9A86] mt-1">{sum} {CURRENCY}</p>
                </div>
              </div>
            </div>
          )
        })}
      </div>

      {total > limit && (
        <div className="flex justify-center items-center gap-2 mt-6">
          <button onClick={goToPreviousPage} disabled={offset === 0} className={pageBtn}>
            <FaChevronLeft className="text-sm" />
            Назад
          </button>
          <span className="px-4 py-2 text-[#1C1C1C] dark:text-gray-100 font-medium">
            {currentPage} / {totalPages}
          </span>
          <button onClick={goToNextPage} disabled={offset + limit >= total} className={pageBtn}>
            Вперед
            <FaChevronRight className="text-sm" />
          </button>
        </div>
      )}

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
                  {selectedOrder.items.length > 0
                    ? selectedOrder.items.map((item) => item.product_name || 'Товар').join(', ')
                    : `Заказ #${selectedOrder.order.id.slice(0, 8)}`}
                </h2>
                <button
                  onClick={() => setIsModalOpen(false)}
                  className="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300 text-2xl leading-none transition flex-shrink-0"
                >
                  <FaTimes />
                </button>
              </div>

              <div className="mb-4">
                {selectedOrder.order.shop_name && (
                  <p className="text-sm text-gray-400">
                    Магазин: <span className="font-medium text-[#1C1C1C] dark:text-gray-100">{selectedOrder.order.shop_name}</span>
                  </p>
                )}
                <p className="text-sm text-gray-400">
                  Сумма: <span className="font-bold text-[#8A9A86]">{selectedOrder.order.total_amount} {CURRENCY}</span>
                </p>
                <p className="text-sm text-gray-400">
                  Статус:{' '}
                  <span className={`px-3 py-1 rounded-full text-xs font-medium border ${getStatusColor(selectedOrder.order.current_status)}`}>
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
                  onStatusUpdate={async () => {
                    await fetchOrderItems()
                    try {
                      setSelectedOrder(await getOrderDetails(selectedOrder.order.id))
                    } catch {
                      setIsModalOpen(false)
                    }
                  }}
                />
              </div>

              <div className="border-t border-gray-100 dark:border-gray-700 pt-4 mt-4">
                <h3 className="font-semibold text-[#1C1C1C] dark:text-gray-100 mb-2">Товары</h3>
                <div className="space-y-2">
                  {selectedOrder.items.map((item) => {
                    const isDelivered = selectedOrder.order.current_status === 'delivered'
                    const alreadyReviewed = hasReviewed[item.product_id]
                    const canReview = isDelivered && !alreadyReviewed

                    return (
                      <div
                        key={item.id}
                        className="flex justify-between items-center text-sm border-b border-gray-100 dark:border-gray-700 pb-2 last:border-0"
                      >
                        <div className="flex-1">
                          <span className="text-gray-400">
                            {item.quantity} × {item.price} {CURRENCY}
                          </span>
                          <span className="text-[#1C1C1C] dark:text-gray-100 font-medium ml-2">
                            {item.total} {CURRENCY}
                          </span>
                          {item.product_name && (
                            <span className="text-[#1C1C1C] dark:text-gray-100 ml-2 font-medium">
                              — {item.product_name}
                            </span>
                          )}
                        </div>

                        <div className="flex items-center gap-2 ml-4">
                          {canReview && (
                            <button
                              onClick={(e) => {
                                e.stopPropagation()
                                handleOpenReviewModal(item.product_id, item.product_name || 'Товар', selectedOrder.order.id)
                              }}
                              className="px-3 py-1 text-xs bg-[#8A9A86] text-white rounded-lg hover:bg-[#7A8A76] transition whitespace-nowrap"
                            >
                              Оставить отзыв
                            </button>
                          )}

                          {isDelivered && (
                            <button
                              onClick={(e) => {
                                e.stopPropagation()
                                handleViewProduct(item.product_id)
                              }}
                              className="px-3 py-1 text-xs bg-gray-100 dark:bg-gray-700 text-[#1C1C1C] dark:text-gray-100 rounded-lg hover:bg-gray-200 dark:hover:bg-gray-600 transition whitespace-nowrap"
                            >
                              Посмотреть товар
                            </button>
                          )}

                          {isDelivered && alreadyReviewed && (
                            <span className="text-xs text-green-600 dark:text-green-400 whitespace-nowrap">
                              ✓ Отзыв оставлен
                            </span>
                          )}
                        </div>
                      </div>
                    )
                  })}
                </div>
              </div>

              {selectedOrder.order.current_status === 'pending' && (
                <div className="border-t border-gray-100 dark:border-gray-700 pt-4 mt-4">
                  <button
                    onClick={() => handlePayOrder(selectedOrder.order.id)}
                    className="w-full px-6 py-2.5 bg-[#8A9A86] text-white rounded-xl hover:bg-[#7A8A76] transition text-sm font-medium flex items-center justify-center gap-2"
                  >
                    <FaCreditCard /> Оплатить заказ
                  </button>
                </div>
              )}
            </div>
          </div>,
          document.body
        )}

      {reviewModal &&
        createPortal(
          <div
            className="fixed inset-0 z-[10000] flex items-center justify-center bg-black/40 backdrop-blur-sm p-4"
            onClick={() => setReviewModal(null)}
          >
            <div
              className="bg-white dark:bg-gray-800 rounded-2xl w-full max-w-md p-6 shadow-lg border border-gray-100 dark:border-gray-700 animate-fade-in-up"
              onClick={(e) => e.stopPropagation()}
            >
              <h3 className="text-xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-2">Оставить отзыв</h3>
              <p className="text-sm text-gray-400 mb-4">на товар «{reviewModal.productName}»</p>

              <div className="flex items-center gap-1 mb-3">
                <span className="text-sm text-gray-400 mr-2">Оценка:</span>
                {[1, 2, 3, 4, 5].map((star) => (
                  <button
                    key={star}
                    type="button"
                    onClick={() => setReviewRating(star)}
                    className="text-2xl hover:scale-110 transition focus:outline-none"
                  >
                    {star <= reviewRating ? (
                      <FaStar className="text-[#8A9A86]" />
                    ) : (
                      <FaRegStar className="text-gray-300 dark:text-gray-600" />
                    )}
                  </button>
                ))}
              </div>

              <textarea
                value={reviewComment}
                onChange={(e) => setReviewComment(e.target.value)}
                placeholder="Поделитесь впечатлениями о товаре..."
                className="w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 rounded-xl bg-white dark:bg-gray-800 text-[#1C1C1C] dark:text-gray-100 placeholder:text-gray-400 focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition resize-none text-sm"
                rows={4}
              />

              <div className="flex gap-3 mt-4">
                <button
                  onClick={() => setReviewModal(null)}
                  className="flex-1 px-4 py-2.5 border border-gray-200 dark:border-gray-600 text-[#1C1C1C] dark:text-gray-100 rounded-xl hover:bg-gray-50 dark:hover:bg-gray-700 transition text-sm font-medium"
                >
                  Отмена
                </button>
                <button
                  onClick={handleSubmitReview}
                  disabled={submittingReview || !reviewComment.trim()}
                  className="flex-1 bg-[#8A9A86] text-white px-4 py-2.5 rounded-xl hover:bg-[#7A8A76] transition text-sm font-medium disabled:opacity-50 disabled:cursor-not-allowed"
                >
                  {submittingReview ? 'Отправка...' : 'Отправить отзыв'}
                </button>
              </div>
            </div>
          </div>,
          document.body
        )}

      {productModalId && <ProductModal productId={productModalId} onClose={closeProductModal} />}
    </div>
  )
}

export default OrdersPage
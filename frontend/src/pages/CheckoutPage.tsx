import { useEffect, useMemo, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import axios from 'axios'
import { FaShoppingCart, FaExclamationCircle, FaCreditCard, FaInfoCircle } from 'react-icons/fa'
import { useCart } from '../context/CartContext'
import { useAuth } from '../context/AuthContext'
import { createOrder, cancelOrder } from '../api/order.api'
import { createPayment, PENDING_CHECKOUT_KEY } from '../api/payment.api'
import type { PendingCheckout, PendingPayment } from '../api/payment.api'
import { createAddress, getAddresses } from '../api/catalog.api'
import type { DeliveryAddress } from '../api/catalog.api'
import { CURRENCY, PAYMENT_TYPE_ONLINE } from '../constants'

type CartLine = ReturnType<typeof useCart>['items'][number]

const inputClass =
  'w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition'
const labelClass = 'block text-sm font-medium text-[#1C1C1C] dark:text-gray-100 mb-1.5'
const cardClass = 'bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-4 sm:p-6 border border-gray-100 dark:border-gray-700 transition-colors'

const errorText = (err: unknown) =>
  (axios.isAxiosError(err) && (err.response?.data as { error?: string } | undefined)?.error) ||
  'Ошибка оформления заказа'

const CheckoutPage = () => {
  const navigate = useNavigate()
  const location = useLocation()
  const { user } = useAuth()
  const { items } = useCart()

  const [addresses, setAddresses] = useState<DeliveryAddress[]>([])
  const [addressId, setAddressId] = useState('new')
  const [form, setForm] = useState({ address: '', entrance: '', floor: '', intercom: '', comment: '' })
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  const selectedIds = (location.state as { productIds?: string[] } | null)?.productIds
  const checkoutItems = useMemo(
    () => (selectedIds ? items.filter((i) => selectedIds.includes(i.product_id)) : items),
    [items, selectedIds],
  )
  const groups = useMemo(() => {
    const map = new Map<string, CartLine[]>()
    for (const line of checkoutItems) map.set(line.shop_id, [...(map.get(line.shop_id) ?? []), line])
    return [...map.values()]
  }, [checkoutItems])
  const total = checkoutItems.reduce((sum, i) => sum + i.price * i.quantity, 0)
  const hasPending = Boolean(sessionStorage.getItem(PENDING_CHECKOUT_KEY))

  useEffect(() => {
    if (!user) return
    getAddresses()
      .then((list) => {
        setAddresses(list)
        const preferred = list.find((a) => a.is_default) ?? list[0]
        setAddressId(preferred ? preferred.id : 'new')
      })
      .catch(() => setAddressId('new'))
  }, [user])

  if (!user) {
    return (
      <div className="text-center py-16">
        <FaExclamationCircle className="text-5xl text-amber-500 mx-auto mb-4" />
        <h2 className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-2">Войдите в аккаунт</h2>
        <p className="text-gray-400 mb-4">Чтобы оформить заказ, войдите в свой аккаунт</p>
        <Link to="/login" className="text-[#8A9A86] hover:underline font-medium">Войти</Link>
      </div>
    )
  }

  if (checkoutItems.length === 0) {
    return (
      <div className="text-center py-16">
        <FaShoppingCart className="text-5xl text-gray-300 dark:text-gray-600 mx-auto mb-4" />
        <h2 className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-2">Нечего оформлять</h2>
        <Link to="/catalog" className="text-[#8A9A86] hover:underline font-medium">Перейти в каталог</Link>
      </div>
    )
  }

  const handleChange = (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
    setForm({ ...form, [e.target.name]: e.target.value })

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (loading) return
    setError('')
    setLoading(true)
    const createdOrderIds: string[] = []
    try {
      let deliveryAddressId = addressId
      if (addressId === 'new') {
        const address = await createAddress({
          name: 'Доставка',
          address: form.address,
          entrance: form.entrance,
          floor: form.floor,
          intercom: form.intercom,
          is_default: addresses.length === 0,
        })
        deliveryAddressId = address.id
      }

      const payments: PendingPayment[] = []
      for (const lines of groups) {
        const order = await createOrder({
          delivery_address_id: deliveryAddressId,
          payment_type_id: PAYMENT_TYPE_ONLINE,
          comment: form.comment,
          items: lines.map((l) => ({ product_id: l.product_id, quantity: l.quantity })),
        })
        createdOrderIds.push(order.id)
        const payment = await createPayment({ order_id: order.id, payment_method: 'card' })
        payments.push({ orderId: order.id, paymentId: payment.id, amount: payment.amount })
      }

      const pending: PendingCheckout = { payments, productIds: checkoutItems.map((i) => i.product_id) }
      sessionStorage.setItem(PENDING_CHECKOUT_KEY, JSON.stringify(pending))
      navigate('/checkout/pay', { state: pending })
    } catch (err) {
      await Promise.allSettled(createdOrderIds.map((id) => cancelOrder(id)))
      setError(errorText(err))
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="max-w-3xl mx-auto animate-fade-in-up">
      <h1 className="text-3xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-6 flex items-center gap-2">
        <FaShoppingCart className="text-[#8A9A86]" />
        Оформление заказа
      </h1>

      {hasPending && (
        <div className="mb-4 bg-amber-50 dark:bg-amber-900/20 border border-amber-200 dark:border-amber-800 rounded-xl p-4 text-sm text-amber-800 dark:text-amber-300 flex items-center justify-between gap-3">
          <span>У вас есть неоплаченный заказ.</span>
          <Link to="/checkout/pay" className="font-medium text-[#8A9A86] hover:underline">Продолжить оплату</Link>
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-3 gap-6">
        <div className={`md:col-span-2 ${cardClass}`}>
          <form onSubmit={handleSubmit} className="space-y-4">
            <div>
              <label className={labelClass}>Адрес доставки *</label>
              <div className="space-y-2">
                {addresses.map((a) => (
                  <label
                    key={a.id}
                    className={`flex items-start gap-3 p-3 border rounded-xl cursor-pointer transition ${
                      addressId === a.id 
                        ? 'border-[#8A9A86] bg-[#8A9A86]/5 dark:bg-[#8A9A86]/10' 
                        : 'border-gray-200 dark:border-gray-600 hover:border-[#8A9A86]'
                    }`}
                  >
                    <input type="radio" name="addr" checked={addressId === a.id}
                      onChange={() => setAddressId(a.id)} className="mt-1 accent-[#8A9A86]" />
                    <span className="text-sm text-[#1C1C1C] dark:text-gray-100">{a.address}</span>
                  </label>
                ))}
                <label
                  className={`flex items-center gap-3 p-3 border rounded-xl cursor-pointer transition ${
                    addressId === 'new' 
                      ? 'border-[#8A9A86] bg-[#8A9A86]/5 dark:bg-[#8A9A86]/10' 
                      : 'border-gray-200 dark:border-gray-600 hover:border-[#8A9A86]'
                  }`}
                >
                  <input type="radio" name="addr" checked={addressId === 'new'}
                    onChange={() => setAddressId('new')} className="accent-[#8A9A86]" />
                  <span className="text-sm text-[#1C1C1C] dark:text-gray-100">Новый адрес</span>
                </label>
              </div>
            </div>

            {addressId === 'new' && (
              <>
                <input name="address" value={form.address} onChange={handleChange} required
                  placeholder="г. Гомель, ул. Советская, д. 10, кв. 25" className={inputClass} />
                <div className="grid grid-cols-3 gap-3">
                  <input name="entrance" value={form.entrance} onChange={handleChange} placeholder="Подъезд" className={inputClass} />
                  <input name="floor" value={form.floor} onChange={handleChange} placeholder="Этаж" className={inputClass} />
                  <input name="intercom" value={form.intercom} onChange={handleChange} placeholder="Домофон" className={inputClass} />
                </div>
              </>
            )}

            {!user.phone && (
              <div className="bg-amber-50 dark:bg-amber-900/20 border border-amber-200 dark:border-amber-800 rounded-xl p-4 flex items-start gap-3">
                <FaInfoCircle className="text-amber-600 dark:text-amber-400 text-lg mt-0.5 flex-shrink-0" />
                <p className="text-sm text-amber-800 dark:text-amber-300">
                  В профиле не указан телефон: продавцу не по чему будет согласовать доставку.{' '}
                  <Link to="/profile" className="font-medium text-[#8A9A86] hover:underline">Добавить номер</Link>
                </p>
              </div>
            )}

            <div className="bg-[#8A9A86]/5 dark:bg-[#8A9A86]/10 border border-[#8A9A86]/20 dark:border-[#8A9A86]/30 rounded-xl p-4 flex items-start gap-3">
              <FaCreditCard className="text-[#8A9A86] text-lg mt-0.5 flex-shrink-0" />
              <div>
                <p className="text-sm font-medium text-[#1C1C1C] dark:text-gray-100">Онлайн-оплата картой</p>
                <p className="text-xs text-gray-500 dark:text-gray-400 mt-0.5">
                  Следующий шаг: ввод данных карты. {groups.length > 1 && 'Товары из разных магазинов оформятся отдельными заказами, оплата одной картой.'}
                </p>
              </div>
            </div>

            <div>
              <label className={labelClass}>Комментарий к заказу</label>
              <textarea name="comment" value={form.comment} onChange={handleChange} rows={3}
                placeholder="Позвоните за 15 минут до доставки" className={`${inputClass} resize-none`} />
            </div>

            {error && <div className="bg-red-50 dark:bg-red-900/20 text-red-500 dark:text-red-400 p-3 rounded-xl text-sm border border-red-100 dark:border-red-800">{error}</div>}

            <button type="submit" disabled={loading}
              className="w-full bg-[#8A9A86] text-white py-3 rounded-xl hover:bg-[#7A8A76] transition text-base font-medium disabled:opacity-50">
              {loading ? 'Оформляем...' : 'Перейти к оплате'}
            </button>
          </form>
        </div>

        <div className="md:col-span-1">
          <div className={`${cardClass} md:sticky md:top-4`}>
            <h2 className="font-semibold text-[#1C1C1C] dark:text-gray-100 mb-4 flex items-center gap-2">
              <FaShoppingCart className="text-[#8A9A86]" /> Ваш заказ
            </h2>
            <div className="space-y-3 max-h-64 overflow-y-auto">
              {groups.map((lines, idx) => (
                <div key={lines[0].shop_id}>
                  {groups.length > 1 && <p className="text-xs text-gray-400 mb-1">Заказ {idx + 1}</p>}
                  {lines.map((item) => (
                    <div key={item.id} className="flex justify-between text-sm border-b border-gray-50 dark:border-gray-700 pb-1.5">
                      <span className="text-[#1C1C1C] dark:text-gray-100">{item.name} × {item.quantity}</span>
                      <span className="text-[#1C1C1C] dark:text-gray-100 font-medium">{item.price * item.quantity} {CURRENCY}</span>
                    </div>
                  ))}
                </div>
              ))}
            </div>
            <div className="border-t border-gray-100 dark:border-gray-700 pt-3 mt-3 flex justify-between font-semibold text-base">
              <span className="text-[#1C1C1C] dark:text-gray-100">Итого</span>
              <span className="text-[#8A9A86]">{total} {CURRENCY}</span>
            </div>
            <p className="text-xs text-gray-400 mt-2">Итоговую сумму подтверждает сервер по актуальным ценам.</p>
          </div>
        </div>
      </div>
    </div>
  )
}

export default CheckoutPage
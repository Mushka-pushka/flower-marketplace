import { useState } from 'react'
import { Navigate, useLocation, useNavigate } from 'react-router-dom'
import { FaCreditCard, FaLock } from 'react-icons/fa'
import { toast } from 'react-hot-toast'
import { useCart } from '../context/CartContext'
import { payWithCard, PENDING_CHECKOUT_KEY } from '../api/payment.api'
import type { PendingCheckout } from '../api/payment.api'
import { cancelOrder } from '../api/order.api'
import { CURRENCY } from '../constants'

const inputClass =
  'w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition'

const readPending = (fromState: unknown): PendingCheckout | null => {
  if (fromState && typeof fromState === 'object' && 'payments' in fromState) return fromState as PendingCheckout
  try {
    const raw = sessionStorage.getItem(PENDING_CHECKOUT_KEY)
    return raw ? (JSON.parse(raw) as PendingCheckout) : null
  } catch {
    return null
  }
}

const formatCardNumber = (v: string) => v.replace(/\D/g, '').slice(0, 19).replace(/(.{4})/g, '$1 ').trim()
const formatExpiry = (v: string) => {
  const d = v.replace(/\D/g, '').slice(0, 4)
  return d.length > 2 ? `${d.slice(0, 2)}/${d.slice(2)}` : d
}

const PaymentPage = () => {
  const navigate = useNavigate()
  const location = useLocation()
  const { removeFromCart } = useCart()
  const [pending] = useState(() => readPending(location.state))
  const [card, setCard] = useState({ number: '', holder: '', expiry: '', cvc: '' })
  const [paid, setPaid] = useState<string[]>([])
  const [paying, setPaying] = useState(false)
  const [error, setError] = useState('')

  if (!pending || pending.payments.length === 0) return <Navigate to="/cart" replace />

  const total = pending.payments.reduce((s, p) => s + p.amount, 0)

  const finish = () => {
    pending.productIds.forEach((id) => removeFromCart(id))
    sessionStorage.removeItem(PENDING_CHECKOUT_KEY)
    navigate('/checkout/success', {
      replace: true,
      state: { orderId: pending.payments[0].orderId, orderIds: pending.payments.map((p) => p.orderId) },
    })
  }

  const handlePay = async (e: React.FormEvent) => {
    e.preventDefault()
    const [mm, yy] = card.expiry.split('/').map((v) => Number(v))
    if (!mm || mm < 1 || mm > 12 || !yy) {
      setError('Укажите срок действия в формате ММ/ГГ')
      return
    }
    setError('')
    setPaying(true)
    const done = [...paid]
    try {
      for (const p of pending.payments) {
        if (done.includes(p.paymentId)) continue
        const result = await payWithCard(p.paymentId, {
          card_number: card.number,
          exp_month: mm,
          exp_year: yy < 100 ? 2000 + yy : yy,
          cvc: card.cvc,
          cardholder_name: card.holder.toUpperCase() || undefined,
        })
        // отказ банка приходит как 200 со status 'failed'
        if (result.status !== 'completed') {
          setPaid(done)
          setError(result.failure_message || 'Банк отклонил платёж. Проверьте данные или используйте другую карту.')
          return
        }
        done.push(p.paymentId)
        setPaid([...done])
      }
      finish()
    } catch {
      setPaid(done)
      setError('Не удалось выполнить оплату. Попробуйте ещё раз.')
    } finally {
      setPaying(false)
    }
  }

  const handleCancel = async () => {
    const unpaid = pending.payments.filter((p) => !paid.includes(p.paymentId))
    await Promise.allSettled(unpaid.map((p) => cancelOrder(p.orderId)))
    sessionStorage.removeItem(PENDING_CHECKOUT_KEY)
    toast('Заказ отменён, товары остались в корзине')
    navigate('/cart', { replace: true })
  }

  return (
    <div className="max-w-md mx-auto animate-fade-in-up">
      <h1 className="text-3xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-6 flex items-center gap-2">
        <FaCreditCard className="text-[#8A9A86]" /> Оплата
      </h1>
      <form onSubmit={handlePay}
        className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] p-6 border border-gray-100 dark:border-gray-700 space-y-4 transition-colors">
        <div className="flex justify-between font-semibold text-base">
          <span className="text-[#1C1C1C] dark:text-gray-100">К оплате{pending.payments.length > 1 && ` (${pending.payments.length} заказа)`}</span>
          <span className="text-[#8A9A86]">{total} {CURRENCY}</span>
        </div>
        <input value={card.number} onChange={(e) => setCard({ ...card, number: formatCardNumber(e.target.value) })}
          placeholder="Номер карты" inputMode="numeric" autoComplete="cc-number" required className={inputClass} />
        <input value={card.holder} onChange={(e) => setCard({ ...card, holder: e.target.value })}
          placeholder="Имя на карте" autoComplete="cc-name" className={inputClass} />
        <div className="grid grid-cols-2 gap-3">
          <input value={card.expiry} onChange={(e) => setCard({ ...card, expiry: formatExpiry(e.target.value) })}
            placeholder="ММ/ГГ" inputMode="numeric" autoComplete="cc-exp" required className={inputClass} />
          <input value={card.cvc} onChange={(e) => setCard({ ...card, cvc: e.target.value.replace(/\D/g, '').slice(0, 4) })}
            placeholder="CVC" inputMode="numeric" autoComplete="cc-csc" required className={inputClass} />
        </div>
        {import.meta.env.DEV && (
          <p className="text-xs text-gray-400">Тестовая карта (sandbox): 4242 4242 4242 4242, любой будущий срок, любой CVC.</p>
        )}
        {error && <div className="bg-red-50 dark:bg-red-900/20 text-red-500 dark:text-red-400 p-3 rounded-xl text-sm border border-red-100 dark:border-red-800">{error}</div>}
        <button type="submit" disabled={paying}
          className="w-full bg-[#8A9A86] text-white py-3 rounded-xl hover:bg-[#7A8A76] transition text-base font-medium disabled:opacity-50 flex items-center justify-center gap-2">
          <FaLock className="text-sm" /> {paying ? 'Оплачиваем...' : `Оплатить ${total} ${CURRENCY}`}
        </button>
        <button type="button" onClick={handleCancel} disabled={paying}
          className="w-full text-sm text-gray-400 hover:text-red-500 transition">
          Отменить заказ
        </button>
      </form>
    </div>
  )
}

export default PaymentPage
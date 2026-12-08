import { Link, Navigate, useLocation } from 'react-router-dom'
import { FaCheckCircle } from 'react-icons/fa'

const CheckoutSuccess = () => {
  const location = useLocation()
  const orderIds = (location.state as { orderIds?: string[] } | null)?.orderIds
  if (!orderIds?.length) return <Navigate to="/" replace />

  return (
    <div className="max-w-2xl mx-auto text-center py-20 animate-fade-in-up">
      <FaCheckCircle className="text-6xl text-[#8A9A86] mx-auto mb-6" />
      <h1 className="text-3xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-4">
        Оплата прошла, заказ оформлен!
      </h1>
      <p className="text-base text-gray-400 dark:text-gray-300 mb-2 max-w-md mx-auto">
        {orderIds.length > 1 ? 'Заказы' : 'Заказ'}: {orderIds.map((id) => `№${id.slice(0, 8)}`).join(', ')}
      </p>
      <p className="text-base text-gray-400 dark:text-gray-300 mb-8 max-w-md mx-auto">
        Продавец подтвердит заказ и свяжется с вами для согласования доставки.
      </p>
      <Link to="/profile"
        className="inline-block bg-[#8A9A86] text-white px-8 py-3 rounded-xl hover:bg-[#7A8A76] transition text-sm font-medium">
        Перейти к моим заказам
      </Link>
    </div>
  )
}

export default CheckoutSuccess
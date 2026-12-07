import { useState, useEffect } from 'react'
import { FaStar, FaRegStar, FaUser, FaEdit, FaTrash } from 'react-icons/fa'
import { getProductReviews, getMyReviews, createReview, updateReview, deleteReview } from '../api/catalog.api'
import { canReviewProduct } from '../api/order.api'
import type { Review } from '../api/catalog.api'
import { useAuth } from '../context/AuthContext'
import { assetUrl } from '../api/session' // или '../utils/assets'
import { ASSET_ORIGINS } from '../constants'
import { toast } from 'react-hot-toast'

interface ReviewsProps {
  productId: string
  averageRating?: number
}

const PAGE = 20

const Reviews = ({ productId, averageRating }: ReviewsProps) => {
  const { user } = useAuth()
  const [reviews, setReviews] = useState<Review[]>([])
  const [loading, setLoading] = useState(true)
  const [rating, setRating] = useState(5)
  const [comment, setComment] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [canReview, setCanReview] = useState(false)
  const [hasUserReviewed, setHasUserReviewed] = useState(false)
  const [hasMore, setHasMore] = useState(false)

  // Состояния для редактирования
  const [editingReview, setEditingReview] = useState<string | null>(null)
  const [editRating, setEditRating] = useState(5)
  const [editComment, setEditComment] = useState('')

  const loadReviews = async (offset = 0) => {
    const data = await getProductReviews(productId, { limit: PAGE, offset })
    setReviews((prev) => (offset === 0 ? data : [...prev, ...data]))
    setHasMore(data.length === PAGE)
  }

  // Загрузка данных при монтировании или смене товара/пользователя
  useEffect(() => {
    let cancelled = false
    setLoading(true)

    Promise.all([
      getProductReviews(productId, { limit: PAGE, offset: 0 }),
      user ? canReviewProduct(productId) : Promise.resolve(false),
      user ? getMyReviews() : Promise.resolve([] as Review[]),
    ])
      .then(([list, can, mine]) => {
        if (cancelled) return
        setReviews(list)
        setHasMore(list.length === PAGE)
        setCanReview(can)
        setHasUserReviewed(mine.some((r) => r.product_id === productId))
      })
      .catch(() => {})
      .finally(() => { 
        if (!cancelled) setLoading(false) 
      })

    return () => { cancelled = true }
  }, [productId, user?.id])

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    
    if (hasUserReviewed) {
      toast.error('Вы уже оставили отзыв на этот товар')
      return
    }

    if (!user) {
      toast.error('Войдите в аккаунт, чтобы оставить отзыв')
      return
    }

    if (!canReview) {
      toast.error('Вы можете оставить отзыв только на товары, которые заказывали и получали')
      return
    }

    setSubmitting(true)
    try {
      await createReview({
        product_id: productId,
        rating,
        comment,
      })
      toast.success('Спасибо за ваш отзыв!')
      await loadReviews(0)
      
      // Обновляем флаг после перезагрузки
      const mine = await getMyReviews()
      setHasUserReviewed(mine.some((r) => r.product_id === productId))
      
      setRating(5)
      setComment('')
    } catch {
      // Ошибку покажет глобальный интерсептор
    } finally {
      setSubmitting(false)
    }
  }

  const handleDeleteReview = async (reviewId: string) => {
    if (!confirm('Удалить отзыв?')) return
    try {
      await deleteReview(reviewId)
      await loadReviews(0)
      setHasUserReviewed(false)
      toast.success('Отзыв удален')
    } catch {
      // Ошибку покажет глобальный интерсептор
    }
  }

  const handleStartEdit = (review: Review) => {
    setEditingReview(review.id)
    setEditRating(review.rating)
    setEditComment(review.comment)
  }

  const handleCancelEdit = () => {
    setEditingReview(null)
    setEditRating(5)
    setEditComment('')
  }

  const handleSaveEdit = async (reviewId: string) => {
    try {
      await updateReview(reviewId, {
        rating: editRating,
        comment: editComment,
      })
      await loadReviews(0)
      setEditingReview(null)
      toast.success('Отзыв обновлен')
    } catch {
      // Ошибку покажет глобальный интерсептор
    }
  }

  if (loading) {
    return <div className="text-gray-400 text-sm">Загрузка отзывов...</div>
  }

  // Если рейтинг передан из товара, используем его, иначе считаем локально
  const average = averageRating ?? (
    reviews.length > 0 
      ? reviews.reduce((sum, r) => sum + r.rating, 0) / reviews.length 
      : 0
  )

  return (
    <div className="mt-4">
      <div className="flex items-center gap-2 mb-3">
        <div className="flex items-center gap-0.5">
          {[1, 2, 3, 4, 5].map((star) => (
            <span key={star} className="text-lg">
              {star <= Math.round(average) ? (
                <FaStar className="text-[#8A9A86]" />
              ) : (
                <FaRegStar className="text-gray-300" />
              )}
            </span>
          ))}
        </div>
        <span className="text-sm font-medium text-[#1C1C1C]">
          {average.toFixed(1)}
        </span>
        <span className="text-sm text-gray-400">
          ({reviews.length}{hasMore ? '+' : ''} отзывов)
        </span>
      </div>

      {user && canReview && !hasUserReviewed && (
        <form onSubmit={handleSubmit} className="mb-4 p-4 bg-gray-50 rounded-xl border border-gray-100">
          <h4 className="font-medium text-[#1C1C1C] mb-2">Оставить отзыв</h4>
          <div className="flex items-center gap-1 mb-2">
            {[1, 2, 3, 4, 5].map((star) => (
              <button
                key={star}
                type="button"
                onClick={() => setRating(star)}
                className="text-2xl hover:scale-110 transition"
              >
                {star <= rating ? (
                  <FaStar className="text-[#8A9A86]" />
                ) : (
                  <FaRegStar className="text-gray-300" />
                )}
              </button>
            ))}
          </div>
          <textarea
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            placeholder="Поделитесь впечатлениями о товаре..."
            className="w-full px-3 py-2 border border-gray-200 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition text-sm resize-none"
            rows={2}
            required
          />
          <button
            type="submit"
            disabled={submitting}
            className="mt-2 bg-[#8A9A86] text-white px-4 py-1.5 rounded-xl hover:bg-[#7A8A76] transition text-sm font-medium disabled:opacity-50"
          >
            {submitting ? 'Отправка...' : 'Отправить отзыв'}
          </button>
        </form>
      )}

      {user && hasUserReviewed && (
        <div className="mb-4 p-3 bg-green-50 rounded-xl border border-green-200 text-sm text-green-700">
          ✓ Вы уже оставили отзыв на этот товар. Вы можете редактировать или удалить его ниже.
        </div>
      )}

      {user && !canReview && !hasUserReviewed && (
        <p className="text-sm text-gray-400 mb-3">
          Вы можете оставить отзыв только после получения заказа с этим товаром
        </p>
      )}

      <div className="space-y-3 max-h-48 overflow-y-auto">
        {reviews.length === 0 ? (
          <p className="text-gray-400 text-sm">Пока нет отзывов</p>
        ) : (
          reviews.map((review) => {
            const isOwnReview = review.user_id === user?.id
            const isEditing = editingReview === review.id

            return (
              <div key={review.id} className="border-b border-gray-100 pb-2 last:border-0">
                {isEditing ? (
                  <div className="p-3 bg-gray-50 rounded-xl border border-gray-200">
                    <div className="flex items-center gap-1 mb-2">
                      {[1, 2, 3, 4, 5].map((star) => (
                        <button
                          key={star}
                          type="button"
                          onClick={() => setEditRating(star)}
                          className="text-xl hover:scale-110 transition"
                        >
                          {star <= editRating ? (
                            <FaStar className="text-[#8A9A86]" />
                          ) : (
                            <FaRegStar className="text-gray-300" />
                          )}
                        </button>
                      ))}
                    </div>
                    <textarea
                      value={editComment}
                      onChange={(e) => setEditComment(e.target.value)}
                      className="w-full px-3 py-2 border border-gray-200 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition text-sm resize-none"
                      rows={2}
                    />
                    <div className="flex gap-2 mt-2">
                      <button
                        onClick={() => handleSaveEdit(review.id)}
                        className="px-3 py-1 text-sm bg-[#8A9A86] text-white rounded-lg hover:bg-[#7A8A76] transition"
                      >
                        Сохранить
                      </button>
                      <button
                        onClick={handleCancelEdit}
                        className="px-3 py-1 text-sm bg-gray-200 text-gray-700 rounded-lg hover:bg-gray-300 transition"
                      >
                        Отмена
                      </button>
                    </div>
                  </div>
                ) : (
                  <>
                    <div className="flex items-center gap-2">
                      {review.user_avatar ? (
                        <img 
                          src={assetUrl(review.user_avatar, ASSET_ORIGINS.avatars)} 
                          alt={review.user_name || 'Пользователь'} 
                          className="w-6 h-6 rounded-full object-cover border border-gray-200"
                          onError={(e) => {
                            e.currentTarget.style.display = 'none'
                          }}
                        />
                      ) : null}
                      {!review.user_avatar && (
                        <FaUser className="text-gray-400 text-sm" />
                      )}
                      <span className="text-sm font-medium text-[#1C1C1C]">
                        {review.user_name || 'Пользователь'}
                      </span>
                      <div className="flex items-center gap-0.5 ml-auto">
                        {[1, 2, 3, 4, 5].map((star) => (
                          <span key={star} className="text-xs">
                            {star <= review.rating ? (
                              <FaStar className="text-[#8A9A86]" />
                            ) : (
                              <FaRegStar className="text-gray-300" />
                            )}
                          </span>
                        ))}
                      </div>
                    </div>
                    <p className="text-sm text-gray-600 mt-0.5">{review.comment}</p>
                    <p className="text-xs text-gray-400 mt-0.5">
                      {new Date(review.created_at).toLocaleDateString('ru-RU')}
                    </p>

                    {/* Блок с ответом продавца */}
                    {review.reply && (
                      <div className="mt-2 ml-4 pl-3 border-l-2 border-[#8A9A86] bg-gray-50/50 rounded-r-lg p-2">
                        <div className="flex items-center gap-2">
                          <span className="text-xs font-medium text-[#8A9A86]">Продавец ответил:</span>
                          <span className="text-xs text-gray-400">
                            {review.reply_created_at && new Date(review.reply_created_at).toLocaleDateString('ru-RU')}
                          </span>
                        </div>
                        <p className="text-sm text-gray-700 mt-0.5">{review.reply}</p>
                        {review.reply_updated_at && review.reply_created_at !== review.reply_updated_at && (
                          <span className="text-[10px] text-gray-400">(отредактировано)</span>
                        )}
                      </div>
                    )}

                    {isOwnReview && (
                      <div className="flex gap-3 mt-1">
                        <button
                          onClick={() => handleStartEdit(review)}
                          className="text-xs text-blue-500 hover:text-blue-700 transition flex items-center gap-1"
                        >
                          <FaEdit className="text-[10px]" /> Редактировать
                        </button>
                        <button
                          onClick={() => handleDeleteReview(review.id)}
                          className="text-xs text-red-500 hover:text-red-700 transition flex items-center gap-1"
                        >
                          <FaTrash className="text-[10px]" /> Удалить
                        </button>
                      </div>
                    )}
                  </>
                )}
              </div>
            )
          })
        )}
      </div>

      {hasMore && (
        <button
          onClick={() => loadReviews(reviews.length)}
          className="mt-4 w-full py-2 bg-gray-50 text-[#8A9A86] font-medium text-sm rounded-xl hover:bg-gray-100 transition border border-gray-200"
        >
          Показать ещё
        </button>
      )}
    </div>
  )
}

export default Reviews
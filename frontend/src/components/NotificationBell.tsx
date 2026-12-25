import { useCallback, useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { FaBell } from 'react-icons/fa'
import {
  getNotifications, getUnreadCount, markAllNotificationsRead, markNotificationRead,
  type Notification,
} from '../api/notification.api'
import { usePolling } from '../hooks/usePolling'

interface Props {
  // Куда перейти по клику на уведомление: у покупателя и продавца это разные вкладки
  ordersLink: string
}

const formatDate = (value: string) =>
  new Date(value).toLocaleString('ru-RU', {
    day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit',
  })

const NotificationBell = ({ ordersLink }: Props) => {
  const [unread, setUnread] = useState(0)
  const [items, setItems] = useState<Notification[]>([])
  const [isOpen, setIsOpen] = useState(false)
  const [loadFailed, setLoadFailed] = useState(false)
  const rootRef = useRef<HTMLDivElement>(null)
  const navigate = useNavigate()

  // Ошибку счётчика не показываем: следующий опрос повторит запрос
  const loadCount = useCallback(async () => {
    try {
      setUnread(await getUnreadCount())
    } catch {
      /* остаётся прежнее значение */
    }
  }, [])

  const loadList = useCallback(async () => {
    try {
      setItems(await getNotifications())
      setLoadFailed(false)
    } catch {
      setLoadFailed(true)
    }
  }, [])

  useEffect(() => { void loadCount() }, [loadCount])

  usePolling(async () => {
    await loadCount()
    if (isOpen) await loadList()
  })

  // Закрытие списка по клику вне него и по Escape
  useEffect(() => {
    if (!isOpen) return
    const onClick = (e: MouseEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setIsOpen(false)
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setIsOpen(false)
    }
    document.addEventListener('mousedown', onClick)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onClick)
      document.removeEventListener('keydown', onKey)
    }
  }, [isOpen])

  const toggle = () => {
    if (!isOpen) {
      void loadList()
      void loadCount()
    }
    setIsOpen(!isOpen)
  }

  const openNotification = async (item: Notification) => {
    setIsOpen(false)
    navigate(ordersLink)
    if (item.read_at) return
    try {
      await markNotificationRead(item.id)
    } finally {
      await loadCount()
    }
  }

  const readAll = async () => {
    await markAllNotificationsRead()
    await Promise.all([loadCount(), loadList()])
  }

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        onClick={toggle}
        className="relative p-2.5 rounded-xl text-xl text-white/85 hover:text-white hover:bg-white/15 transition"
        aria-label={unread > 0 ? `Уведомления, непрочитанных: ${unread}` : 'Уведомления'}
        aria-expanded={isOpen}
      >
        <FaBell />
        {unread > 0 && (
          <span className="absolute top-0 right-0 min-w-5 h-5 px-1 rounded-full bg-red-500 text-white text-xs font-bold flex items-center justify-center">
            {unread > 99 ? '99+' : unread}
          </span>
        )}
      </button>

            {isOpen && (
        <div className="fixed left-2 right-2 top-20 sm:absolute sm:left-auto sm:right-0 sm:top-full sm:mt-2 sm:w-96 bg-white dark:bg-gray-800 text-gray-800 dark:text-gray-100 rounded-2xl shadow-2xl border border-gray-100 dark:border-gray-700 overflow-hidden z-50">
          <div className="flex justify-between items-center px-4 py-3 border-b border-gray-100 dark:border-gray-700">
            <span className="font-semibold">Уведомления</span>
            {unread > 0 && (
              <button type="button" onClick={() => void readAll()} className="text-sm text-[#6F8069] dark:text-[#8A9A86] hover:underline">
                Прочитать все
              </button>
            )}
          </div>

          <ul className="max-h-96 overflow-y-auto">
            {items.length === 0 && (
              <li className="px-4 py-6 text-center text-sm text-gray-500 dark:text-gray-400">
                {loadFailed ? 'Не удалось загрузить уведомления' : 'Уведомлений пока нет'}
              </li>
            )}
            {items.map((item) => (
              <li key={item.id} className="border-b border-gray-50 dark:border-gray-700 last:border-0">
                <button
                  type="button"
                  onClick={() => void openNotification(item)}
                  className={`w-full text-left px-4 py-3 transition hover:bg-gray-50 dark:hover:bg-gray-700 ${item.read_at ? '' : 'bg-[#6F8069]/10 dark:bg-[#8A9A86]/20'}`}
                >
                  <span className={`block text-sm ${item.read_at ? 'font-medium' : 'font-bold'}`}>{item.title}</span>
                  <span className="block text-sm text-gray-600 dark:text-gray-300">{item.message}</span>
                  <span className="block text-xs text-gray-400 mt-1">{formatDate(item.created_at)}</span>
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  )
}

export default NotificationBell
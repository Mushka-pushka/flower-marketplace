import { useEffect, useState } from 'react'
import { FaUsers, FaUserCheck, FaUserTimes, FaSearch, FaEnvelope, FaCalendar } from 'react-icons/fa'
import { adminGetUsers, adminUpdateUserStatus } from '../api/admin.api'

interface User {
  id: string
  email: string
  first_name: string
  last_name: string
  phone: string
  role: string
  is_active: boolean
  created_at: string
  updated_at: string
}

const AdminUsersPage = () => {
  const [users, setUsers] = useState<User[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [search, setSearch] = useState('')
  const [debounced, setDebounced] = useState('')
  const [filterRole, setFilterRole] = useState('')
  const [limit] = useState(10)
  const [offset, setOffset] = useState(0)

  // Debounce поиска (300 мс)
  useEffect(() => {
    const t = setTimeout(() => {
      setDebounced(search.trim())
      setOffset(0)
    }, 300)
    return () => clearTimeout(t)
  }, [search])

  // Загрузка пользователей с сервера
  useEffect(() => {
    let cancelled = false
    setLoading(true)
    adminGetUsers({
      role: filterRole || undefined,
      search: debounced || undefined,
      limit,
      offset,
    })
      .then((data) => {
        if (cancelled) return
        setUsers(data.users ?? [])
        setTotal(data.total ?? 0)
      })
      .catch(() => {
        if (cancelled) return
        setUsers([])
        setTotal(0)
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => { cancelled = true }
  }, [filterRole, debounced, offset, limit])

  const toggleUserStatus = async (userId: string, currentStatus: boolean) => {
    if (!confirm(`Вы уверены, что хотите ${currentStatus ? 'заблокировать' : 'разблокировать'} этого пользователя?`)) return

    try {
      await adminUpdateUserStatus(userId, !currentStatus)
      setUsers((prev) =>
        prev.map((u) => (u.id === userId ? { ...u, is_active: !currentStatus } : u)),
      )
    } catch {
      // Ошибку покажет интерсептор
    }
  }

  const getRoleLabel = (role: string) => {
    const map: Record<string, string> = {
      customer: 'Покупатель',
      seller: 'Продавец',
      admin: 'Администратор',
    }
    return map[role] || role
  }

  const getRoleColor = (role: string) => {
    const map: Record<string, string> = {
      customer: 'bg-blue-50 dark:bg-blue-900/20 text-blue-600 dark:text-blue-400 border-blue-200 dark:border-blue-800',
      seller: 'bg-purple-50 dark:bg-purple-900/20 text-purple-600 dark:text-purple-400 border-purple-200 dark:border-purple-800',
      admin: 'bg-red-50 dark:bg-red-900/20 text-red-600 dark:text-red-400 border-red-200 dark:border-red-800',
    }
    return map[role] || 'bg-gray-50 dark:bg-gray-700 text-gray-600 dark:text-gray-300 border-gray-200 dark:border-gray-600'
  }

  const totalPages = Math.ceil(total / limit)
  const currentPage = Math.floor(offset / limit) + 1

  const goToPreviousPage = () => {
    setOffset(Math.max(0, offset - limit))
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  const goToNextPage = () => {
    setOffset(offset + limit)
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  return (
    <div>
      <div className="flex justify-between items-center mb-4">
        <h2 className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 flex items-center gap-2">
          <FaUsers className="text-[#8A9A86]" />
          Управление пользователями
          <span className="text-sm text-gray-400 font-normal ml-2">
            ({total} пользователей)
          </span>
        </h2>
      </div>

      {/* Фильтры */}
      <div className="flex flex-wrap items-center gap-3 mb-4">
        <div className="flex-1 min-w-[200px] relative">
          <FaSearch className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400 text-sm" />
          <input
            type="text"
            placeholder="Поиск по email или имени..."
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="w-full pl-9 pr-4 py-2 border border-gray-200 dark:border-gray-600 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition bg-white dark:bg-gray-800 text-[#1C1C1C] dark:text-gray-100 text-sm placeholder:text-gray-400 dark:placeholder:text-gray-500"
          />
        </div>

        <select
          value={filterRole}
          onChange={(e) => {
            setFilterRole(e.target.value)
            setOffset(0)
          }}
          className="px-4 py-2 border border-gray-200 dark:border-gray-600 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition bg-white dark:bg-gray-800 text-[#1C1C1C] dark:text-gray-100 text-sm"
        >
          <option value="">Все роли</option>
          <option value="customer">Покупатели</option>
          <option value="seller">Продавцы</option>
        </select>

        <span className="text-sm text-gray-400 ml-auto whitespace-nowrap">
          Найдено: {total}
        </span>
      </div>

      {/* Таблица */}
      <div className={`overflow-x-auto bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] border border-gray-100 dark:border-gray-700 transition-opacity ${loading ? 'opacity-60' : ''}`}>
        {loading && users.length === 0 ? (
          <div className="text-center py-12 text-gray-400">Загрузка пользователей...</div>
        ) : users.length === 0 ? (
          <div className="text-center py-12 text-gray-400">
            <FaUsers className="text-4xl mx-auto mb-3 text-gray-300 dark:text-gray-600" />
            <p>Пользователи не найдены</p>
          </div>
        ) : (
          <>
            <table className="w-full text-sm">
              <thead className="bg-gray-50 dark:bg-gray-900/50 border-b border-gray-100 dark:border-gray-700">
                <tr>
                  <th className="text-left p-3 font-medium text-[#1C1C1C] dark:text-gray-100">Пользователь</th>
                  <th className="text-left p-3 font-medium text-[#1C1C1C] dark:text-gray-100">Email</th>
                  <th className="text-left p-3 font-medium text-[#1C1C1C] dark:text-gray-100">Роль</th>
                  <th className="text-left p-3 font-medium text-[#1C1C1C] dark:text-gray-100">Дата регистрации</th>
                  <th className="text-center p-3 font-medium text-[#1C1C1C] dark:text-gray-100">Статус</th>
                  <th className="text-center p-3 font-medium text-[#1C1C1C] dark:text-gray-100">Действия</th>
                </tr>
              </thead>
              <tbody>
                {users.map((user) => (
                  <tr key={user.id} className="border-b border-gray-50 dark:border-gray-700 hover:bg-gray-50/50 dark:hover:bg-gray-700/50 transition">
                    <td className="p-3">
                      <span className="font-medium text-[#1C1C1C] dark:text-gray-100">
                        {user.first_name || user.last_name 
                          ? `${user.first_name || ''} ${user.last_name || ''}`.trim()
                          : 'Без имени'}
                      </span>
                    </td>
                    <td className="p-3">
                      <div className="flex items-center gap-2">
                        <FaEnvelope className="text-gray-300 dark:text-gray-600 text-xs" />
                        <span className="text-gray-600 dark:text-gray-300">{user.email}</span>
                      </div>
                    </td>
                    <td className="p-3">
                      <span className={`px-2.5 py-1 rounded-full text-xs font-medium border ${getRoleColor(user.role)}`}>
                        {getRoleLabel(user.role)}
                      </span>
                    </td>
                    <td className="p-3">
                      <div className="flex items-center gap-2">
                        <FaCalendar className="text-gray-300 dark:text-gray-600 text-xs" />
                        <span className="text-gray-500 dark:text-gray-400 text-xs">
                          {new Date(user.created_at).toLocaleDateString('ru-RU', {
                            day: '2-digit',
                            month: '2-digit',
                            year: 'numeric',
                          })}
                        </span>
                      </div>
                    </td>
                    <td className="p-3 text-center">
                      <span className={`px-3 py-1 rounded-full text-xs font-medium border ${
                        user.is_active 
                          ? 'bg-green-50 dark:bg-green-900/20 text-green-600 dark:text-green-400 border-green-200 dark:border-green-800' 
                          : 'bg-red-50 dark:bg-red-900/20 text-red-600 dark:text-red-400 border-red-200 dark:border-red-800'
                      }`}>
                        {user.is_active ? 'Активен' : 'Заблокирован'}
                      </span>
                    </td>
                    <td className="p-3 text-center">
                      <button
                        onClick={() => toggleUserStatus(user.id, user.is_active)}
                        disabled={user.role === 'admin'}
                        className={`px-3 py-1.5 rounded-lg text-xs font-medium transition flex items-center gap-1.5 mx-auto disabled:opacity-30 disabled:cursor-not-allowed ${
                          user.is_active 
                            ? 'bg-red-50 dark:bg-red-900/20 text-red-600 dark:text-red-400 hover:bg-red-100 dark:hover:bg-red-900/30 border border-red-200 dark:border-red-800' 
                            : 'bg-green-50 dark:bg-green-900/20 text-green-600 dark:text-green-400 hover:bg-green-100 dark:hover:bg-green-900/30 border border-green-200 dark:border-green-800'
                        }`}
                      >
                        {user.is_active ? (
                          <>
                            <FaUserTimes className="text-xs" />
                            Заблокировать
                          </>
                        ) : (
                          <>
                            <FaUserCheck className="text-xs" />
                            Разблокировать
                          </>
                        )}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>

            {/* Пагинация */}
            {totalPages > 1 && (
              <div className="flex justify-center items-center gap-2 p-4 border-t border-gray-100 dark:border-gray-700">
                <button
                  onClick={goToPreviousPage}
                  disabled={offset === 0}
                  className="px-4 py-2 border border-gray-200 dark:border-gray-600 rounded-xl hover:border-[#8A9A86] disabled:opacity-50 disabled:cursor-not-allowed transition text-sm text-[#1C1C1C] dark:text-gray-100"
                >
                  Назад
                </button>
                <span className="px-4 py-2 text-[#1C1C1C] dark:text-gray-100 font-medium text-sm">
                  {currentPage} / {totalPages}
                </span>
                <button
                  onClick={goToNextPage}
                  disabled={offset + limit >= total}
                  className="px-4 py-2 border border-gray-200 dark:border-gray-600 rounded-xl hover:border-[#8A9A86] disabled:opacity-50 disabled:cursor-not-allowed transition text-sm text-[#1C1C1C] dark:text-gray-100"
                >
                  Вперед
                </button>
              </div>
            )}
          </>
        )}
      </div>
    </div>
  )
}

export default AdminUsersPage
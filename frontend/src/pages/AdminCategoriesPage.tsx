import { useEffect, useState, useMemo } from 'react'
import {
  FaFolder,
  FaPlus,
  FaEdit,
  FaTrash,
  FaTimes,
  FaSave,
  FaSpinner,
  FaSearch,
  FaFolderOpen,
} from 'react-icons/fa'
import { toast } from 'react-hot-toast'
import {
  adminGetCategories,
  createCategory,
  updateCategory,
  deleteCategory,
} from '../api/catalog.api'
import type { Category } from '../api/catalog.api'
import { useBodyScrollLock } from '../hooks/useBodyScrollLock'

const AdminCategoriesPage = () => {
  const [categories, setCategories] = useState<Category[]>([])
  const [loading, setLoading] = useState(true)
  const [searchQuery, setSearchQuery] = useState('')
  const [isModalOpen, setIsModalOpen] = useState(false)
  const [editingCategory, setEditingCategory] = useState<Category | null>(null)
  const [submitting, setSubmitting] = useState(false)

  useBodyScrollLock(isModalOpen)

  const [form, setForm] = useState({
    name: '',
    slug: '',
    description: '',
    parent_id: '',
    sort_order: 0,
  })

  const fetchCategories = async () => {
    try {
      setLoading(true)
      setCategories(await adminGetCategories())
    } catch {
      setCategories([])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    fetchCategories()
  }, [])

  const handleOpenCreate = () => {
    setEditingCategory(null)
    setForm({
      name: '',
      slug: '',
      description: '',
      parent_id: '',
      sort_order: 0,
    })
    setIsModalOpen(true)
  }

  const handleOpenEdit = (category: Category) => {
    setEditingCategory(category)
    setForm({
      name: category.name || '',
      slug: category.slug || '',
      description: category.description || '',
      parent_id: category.parent_id || '',
      sort_order: category.sort_order || 0,
    })
    setIsModalOpen(true)
  }

  const generateSlug = (name: string) =>
    name
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '')

  const handleNameChange = (name: string) =>
    setForm((prev) => ({
      ...prev,
      name,
      ...(editingCategory ? {} : { slug: generateSlug(name) }),
    }))

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()

    if (!form.name.trim() || !form.slug.trim()) {
      toast.error('Название и Slug обязательны')
      return
    }

    if (!/^[a-z0-9]+(-[a-z0-9]+)*$/.test(form.slug)) {
      toast.error('Slug: только латиница, цифры и дефис')
      return
    }

    setSubmitting(true)
    try {
      const payload = {
        name: form.name.trim(),
        slug: form.slug.trim(),
        description: form.description.trim(),
        parent_id: form.parent_id || null,
        sort_order: Number(form.sort_order) || 0,
      }

      if (editingCategory) {
        await updateCategory(editingCategory.id, payload)
      } else {
        await createCategory(payload)
      }
      toast.success(editingCategory ? 'Категория обновлена' : 'Категория создана')
      setIsModalOpen(false)
      await fetchCategories()
    } catch {
      // Ошибку уже показал глобальный интерсептор
    } finally {
      setSubmitting(false)
    }
  }

  const handleDelete = async (category: Category) => {
    if (!confirm(`Удалить категорию "${category.name}"?`)) return

    try {
      await deleteCategory(category.id)
      toast.success('Категория удалена')
      await fetchCategories()
    } catch {
      // Ошибку уже показал глобальный интерсептор (например, 409)
    }
  }

  const rows = useMemo(() => {
    const q = searchQuery.trim().toLowerCase()
    const match = (c: Category) =>
      !q || c.name.toLowerCase().includes(q) || c.slug.toLowerCase().includes(q)

    const result: { category: Category; depth: number }[] = []
    const walk = (parentId: string | null, depth: number) => {
      categories
        .filter((c) => (c.parent_id ?? null) === parentId)
        .sort((a, b) => a.sort_order - b.sort_order)
        .forEach((c) => {
          if (match(c)) result.push({ category: c, depth })
          walk(c.id, depth + 1)
        })
    }
    walk(null, 0)
    return result
  }, [categories, searchQuery])

  const descendantIds = (id: string): string[] =>
    categories
      .filter((c) => c.parent_id === id)
      .flatMap((c) => [c.id, ...descendantIds(c.id)])

  const parentOptions = editingCategory
    ? categories.filter(
        (c) =>
          c.id !== editingCategory.id &&
          !descendantIds(editingCategory.id).includes(c.id),
      )
    : categories

  if (loading) {
    return (
      <div className="text-center py-12">
        <FaSpinner className="text-3xl text-[#8A9A86] animate-spin mx-auto" />
        <p className="text-gray-400 mt-3">Загрузка категорий...</p>
      </div>
    )
  }

  return (
    <div>
      {/* Заголовок */}
      <div className="flex flex-col sm:flex-row justify-between items-start sm:items-center gap-4 mb-6">
        <div>
          <h2 className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 flex items-center gap-2">
            <FaFolderOpen className="text-[#8A9A86]" />
            Управление категориями
          </h2>
          <p className="text-gray-400 text-sm">
            Всего категорий: {categories.length}
          </p>
        </div>
        <button
          onClick={handleOpenCreate}
          className="flex items-center gap-2 px-5 py-2.5 bg-[#8A9A86] text-white rounded-xl hover:bg-[#7A8A76] transition text-sm font-medium"
        >
          <FaPlus /> Добавить категорию
        </button>
      </div>

      {/* Поиск */}
      <div className="mb-4">
        <div className="relative max-w-sm">
          <FaSearch className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400 text-sm" />
          <input
            type="text"
            placeholder="Поиск категорий..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="w-full pl-9 pr-4 py-2 border border-gray-200 dark:border-gray-600 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition bg-white dark:bg-gray-800 text-[#1C1C1C] dark:text-gray-100 text-sm placeholder:text-gray-400 dark:placeholder:text-gray-500"
          />
        </div>
      </div>

      {/* Список категорий (дерево) */}
      {rows.length === 0 ? (
        <div className="text-center py-12 bg-white dark:bg-gray-800 rounded-xl border border-gray-100 dark:border-gray-700">
          <FaFolder className="text-4xl text-gray-300 dark:text-gray-600 mx-auto mb-3" />
          <p className="text-gray-400 text-lg">
            {searchQuery ? 'Категории не найдены' : 'Категорий пока нет'}
          </p>
          <p className="text-gray-400 text-sm">
            {searchQuery ? 'Попробуйте изменить поисковый запрос' : 'Создайте первую категорию'}
          </p>
        </div>
      ) : (
        <div className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] overflow-hidden border border-gray-100 dark:border-gray-700">
          <table className="w-full text-sm">
            <thead className="bg-gray-50 dark:bg-gray-900/50 border-b border-gray-100 dark:border-gray-700">
              <tr>
                <th className="text-left p-3 font-medium text-[#1C1C1C] dark:text-gray-100">Название</th>
                <th className="text-left p-3 font-medium text-[#1C1C1C] dark:text-gray-100">Slug</th>
                <th className="text-left p-3 font-medium text-[#1C1C1C] dark:text-gray-100">Товаров</th>
                <th className="text-left p-3 font-medium text-[#1C1C1C] dark:text-gray-100">Порядок</th>
                <th className="text-left p-3 font-medium text-[#1C1C1C] dark:text-gray-100">Дата</th>
                <th className="text-center p-3 font-medium text-[#1C1C1C] dark:text-gray-100">Действия</th>
              </tr>
            </thead>
            <tbody>
              {rows.map(({ category, depth }) => {
                const subcategoriesCount = categories.filter(
                  (c) => c.parent_id === category.id,
                ).length

                return (
                  <tr
                    key={category.id}
                    className="border-b border-gray-50 dark:border-gray-700 hover:bg-gray-50/50 dark:hover:bg-gray-700/50 transition"
                  >
                    <td className="p-3" style={{ paddingLeft: `${depth * 20 + 12}px` }}>
                      <div className="flex items-center gap-2">
                        <FaFolder
                          className={`${
                            subcategoriesCount > 0 ? 'text-[#8A9A86]' : 'text-gray-300 dark:text-gray-600'
                          } text-sm`}
                        />
                        <span className="font-medium text-[#1C1C1C] dark:text-gray-100">{category.name}</span>
                        {subcategoriesCount > 0 && (
                          <span className="text-xs text-gray-400 ml-1">
                            ({subcategoriesCount} подкатегорий)
                          </span>
                        )}
                      </div>
                    </td>
                    <td className="p-3 text-gray-500 dark:text-gray-400 font-mono text-xs">{category.slug}</td>
                    <td className="p-3 text-gray-500 dark:text-gray-400">
                      {category.product_count ?? 0} шт.
                    </td>
                    <td className="p-3 text-gray-500 dark:text-gray-400">{category.sort_order}</td>
                    <td className="p-3 text-gray-400 text-xs">
                      {new Date(category.created_at).toLocaleDateString('ru-RU', {
                        day: '2-digit',
                        month: '2-digit',
                        year: 'numeric',
                      })}
                    </td>
                    <td className="p-3 text-center">
                      <div className="flex justify-center gap-2">
                        <button
                          onClick={() => handleOpenEdit(category)}
                          className="text-blue-500 hover:text-blue-700 dark:hover:text-blue-300 transition p-1"
                          title="Редактировать"
                        >
                          <FaEdit />
                        </button>
                        <button
                          onClick={() => handleDelete(category)}
                          className="text-red-500 hover:text-red-700 dark:hover:text-red-300 transition p-1"
                          title="Удалить"
                        >
                          <FaTrash />
                        </button>
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}

      {/* Модалка создания/редактирования */}
      {isModalOpen && (
        <div
          className="fixed inset-0 z-[9999] flex items-center justify-center p-4 bg-black/40 backdrop-blur-sm"
          onClick={() => setIsModalOpen(false)}
        >
          <div
            className="bg-white dark:bg-gray-800 rounded-2xl w-full max-w-lg max-h-[90vh] overflow-y-auto p-6 shadow-[0_20px_60px_rgba(0,0,0,0.15)] border border-gray-100 dark:border-gray-700 animate-fade-in-up"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex justify-between items-center mb-4 pb-3 border-b border-gray-100 dark:border-gray-700">
              <h3 className="text-xl font-bold text-[#1C1C1C] dark:text-gray-100 flex items-center gap-2">
                <FaFolder className="text-[#8A9A86]" />
                {editingCategory ? 'Редактировать категорию' : 'Новая категория'}
              </h3>
              <button
                onClick={() => setIsModalOpen(false)}
                className="text-gray-400 hover:text-gray-600 dark:hover:text-gray-300 text-2xl leading-none transition"
              >
                <FaTimes />
              </button>
            </div>

            <form onSubmit={handleSubmit} className="space-y-4">
              <div>
                <label className="block text-sm font-medium text-[#1C1C1C] dark:text-gray-100 mb-1">
                  Название *
                </label>
                <input
                  type="text"
                  value={form.name}
                  onChange={(e) => handleNameChange(e.target.value)}
                  className="w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition"
                  placeholder="Например: Розы"
                  required
                />
              </div>

              <div>
                <label className="block text-sm font-medium text-[#1C1C1C] dark:text-gray-100 mb-1">
                  Slug (URL) *
                </label>
                <input
                  type="text"
                  value={form.slug}
                  onChange={(e) => setForm({ ...form, slug: e.target.value })}
                  className="w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition font-mono text-sm"
                  placeholder="Например: roses"
                  required
                />
                <p className="text-xs text-gray-400 mt-1">
                  Используется в URL. Только латиница, цифры и дефис.
                </p>
              </div>

              <div>
                <label className="block text-sm font-medium text-[#1C1C1C] dark:text-gray-100 mb-1">
                  Описание
                </label>
                <textarea
                  value={form.description}
                  onChange={(e) => setForm({ ...form, description: e.target.value })}
                  rows={3}
                  className="w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition resize-none"
                  placeholder="Краткое описание категории"
                />
              </div>

              <div>
                <label className="block text-sm font-medium text-[#1C1C1C] dark:text-gray-100 mb-1">
                  Родительская категория
                </label>
                <select
                  value={form.parent_id}
                  onChange={(e) => setForm({ ...form, parent_id: e.target.value })}
                  className="w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition"
                >
                  <option value="">Нет (корневая категория)</option>
                  {parentOptions.map((cat) => (
                    <option key={cat.id} value={cat.id}>
                      {cat.name}
                    </option>
                  ))}
                </select>
              </div>

              <div>
                <label className="block text-sm font-medium text-[#1C1C1C] dark:text-gray-100 mb-1">
                  Порядок сортировки
                </label>
                <input
                  type="number"
                  value={form.sort_order}
                  onChange={(e) =>
                    setForm({ ...form, sort_order: Number(e.target.value) })
                  }
                  className="w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-xl focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition"
                  placeholder="0"
                />
                <p className="text-xs text-gray-400 mt-1">
                  Меньше число — выше в списке
                </p>
              </div>

              <div className="flex gap-3 pt-4 border-t border-gray-100 dark:border-gray-700">
                <button
                  type="button"
                  onClick={() => setIsModalOpen(false)}
                  className="flex-1 px-4 py-2.5 border border-gray-200 dark:border-gray-600 text-[#1C1C1C] dark:text-gray-100 rounded-xl hover:bg-gray-50 dark:hover:bg-gray-700 transition text-sm font-medium"
                >
                  Отмена
                </button>
                <button
                  type="submit"
                  disabled={submitting}
                  className="flex-1 bg-[#8A9A86] text-white px-4 py-2.5 rounded-xl hover:bg-[#7A8A76] transition text-sm font-medium disabled:opacity-50 flex items-center justify-center gap-2"
                >
                  <FaSave />
                  {submitting ? 'Сохранение...' : 'Сохранить'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  )
}

export default AdminCategoriesPage
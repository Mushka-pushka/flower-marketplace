import { useState, useRef } from 'react'
import { FaUser, FaCamera, FaSave, FaKey, FaEye, FaEyeSlash } from 'react-icons/fa'
import { useAuth } from '../context/AuthContext'
import { updateProfile, changePassword } from '../api/auth.api'
import { uploadAvatar } from '../api/upload.api'
import { assetUrl } from '../api/session'
import { ASSET_ORIGINS } from '../constants'
import { toast } from 'react-hot-toast'

const ProfileSettings = () => {
  const { user, updateUser } = useAuth()
  const fileInputRef = useRef<HTMLInputElement>(null)

  const [firstName, setFirstName] = useState(user?.first_name || '')
  const [lastName, setLastName] = useState(user?.last_name || '')
  const [phone, setPhone] = useState(user?.phone || '')
  const [avatarUrl, setAvatarUrl] = useState(user?.avatar_url || '')
  const [loading, setLoading] = useState(false)

  const avatarFullUrl = avatarUrl ? assetUrl(avatarUrl, ASSET_ORIGINS.avatars) : ''

  const [oldPassword, setOldPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [showOldPassword, setShowOldPassword] = useState(false)
  const [showNewPassword, setShowNewPassword] = useState(false)
  const [showConfirmPassword, setShowConfirmPassword] = useState(false)
  const [passwordLoading, setPasswordLoading] = useState(false)

  const handleSaveProfile = async (e: React.FormEvent) => {
    e.preventDefault()
    setLoading(true)
    try {
      const updatedUser = await updateProfile({
        first_name: firstName,
        last_name: lastName,
        phone,
      })
      if (user) {
        updateUser({
          first_name: updatedUser.first_name,
          last_name: updatedUser.last_name,
          phone: updatedUser.phone,
        })
      }
      toast.success('Профиль обновлён')
    } catch {
    } finally {
      setLoading(false)
    }
  }

  const handleChangePassword = async (e: React.FormEvent) => {
    e.preventDefault()

    if (newPassword.length < 6) {
      toast.error('Новый пароль должен содержать минимум 6 символов')
      return
    }

    if (newPassword !== confirmPassword) {
      toast.error('Пароли не совпадают')
      return
    }

    setPasswordLoading(true)
    try {
      await changePassword(oldPassword, newPassword)
      toast.success('Пароль успешно изменён')
      setOldPassword('')
      setNewPassword('')
      setConfirmPassword('')
    } catch {
    } finally {
      setPasswordLoading(false)
    }
  }

  const handleAvatarUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return

    if (!['image/jpeg', 'image/png', 'image/gif', 'image/webp'].includes(file.type)) {
      toast.error('Допустимы JPEG, PNG, GIF и WebP')
      return
    }

    try {
      const result = await uploadAvatar(file)
      setAvatarUrl(result.avatar_url ?? '')
      if (user) {
        updateUser({ avatar_url: result.avatar_url })
      }
      toast.success('Аватар обновлён')
    } catch {
    }
  }

  return (
    <div className="max-w-2xl mx-auto animate-fade-in-up">
      <h2 className="text-2xl font-bold text-[#1C1C1C] dark:text-gray-100 mb-6 flex items-center gap-2">
        <FaUser className="text-[#8A9A86]" />
        Настройки профиля
      </h2>

      <div className="space-y-6">
        {/* --- КАРТОЧКА: ЛИЧНЫЕ ДАННЫЕ --- */}
        <div className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] border border-gray-100 dark:border-gray-700 overflow-hidden transition-colors">
          <div className="px-6 py-4 border-b border-gray-100 dark:border-gray-700 bg-gray-50/50 dark:bg-gray-900/50">
            <h3 className="text-lg font-semibold text-[#1C1C1C] dark:text-gray-100">Личные данные</h3>
            <p className="text-sm text-gray-500 dark:text-gray-400">Обновите фотографию и контактные данные</p>
          </div>

          <form onSubmit={handleSaveProfile}>
            <div className="p-6 space-y-6">
              {/* Аватар */}
              <div className="flex items-center gap-6">
                <div className="relative w-20 h-20 rounded-full bg-gray-100 dark:bg-gray-700 flex items-center justify-center overflow-hidden border-2 border-gray-200 dark:border-gray-600">
                  {avatarFullUrl ? (
                    <img
                      src={avatarFullUrl}
                      alt="Avatar"
                      className="w-full h-full object-cover"
                      key={avatarFullUrl}
                    />
                  ) : (
                    <FaUser className="text-3xl text-gray-400" />
                  )}
                </div>
                <div>
                  <button
                    type="button"
                    onClick={() => fileInputRef.current?.click()}
                    className="flex items-center gap-2 px-4 py-2 bg-white dark:bg-gray-700 border border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-200 rounded-lg hover:bg-gray-50 dark:hover:bg-gray-600 transition text-sm font-medium"
                  >
                    <FaCamera /> Загрузить фото
                  </button>
                  <input
                    ref={fileInputRef}
                    type="file"
                    accept="image/jpeg,image/png,image/gif,image/webp"
                    onChange={handleAvatarUpload}
                    className="hidden"
                  />
                  <p className="text-xs text-gray-400 mt-2">JPEG, PNG, GIF, WebP до 5MB</p>
                </div>
              </div>

              {/* Поля */}
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-6">
                <div>
                  <label className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1.5">Имя</label>
                  <input
                    type="text"
                    value={firstName}
                    onChange={(e) => setFirstName(e.target.value)}
                    className="w-full px-4 py-2.5 border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-lg focus:outline-none focus:ring-1 focus:ring-[#8A9A86] focus:border-[#8A9A86] transition"
                    required
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1.5">Фамилия</label>
                  <input
                    type="text"
                    value={lastName}
                    onChange={(e) => setLastName(e.target.value)}
                    className="w-full px-4 py-2.5 border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-lg focus:outline-none focus:ring-1 focus:ring-[#8A9A86] focus:border-[#8A9A86] transition"
                    required
                  />
                </div>
              </div>

              <div>
                <label className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1.5">Email</label>
                <input
                  type="email"
                  value={user?.email || ''}
                  disabled
                  className="w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 rounded-lg bg-gray-50 dark:bg-gray-800 text-gray-500 dark:text-gray-400 cursor-not-allowed"
                />
                <p className="text-xs text-gray-400 mt-1.5">Email нельзя изменить</p>
              </div>

              <div>
                <label className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1.5">Телефон</label>
                <input
                  type="tel"
                  value={phone}
                  onChange={(e) => setPhone(e.target.value)}
                  placeholder="+375 (29) 123-45-67"
                  className="w-full px-4 py-2.5 border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-lg focus:outline-none focus:ring-1 focus:ring-[#8A9A86] focus:border-[#8A9A86] transition"
                />
              </div>
            </div>

            {/* Футер с кнопкой */}
            <div className="px-6 py-4 border-t border-gray-100 dark:border-gray-700 bg-gray-50/50 dark:bg-gray-900/50 flex justify-end">
              <button
                type="submit"
                disabled={loading}
                className="flex items-center gap-2 px-6 py-2.5 bg-[#8A9A86] text-white rounded-lg hover:bg-[#7A8A76] transition text-sm font-medium disabled:opacity-50 shadow-sm"
              >
                <FaSave /> {loading ? 'Сохранение...' : 'Сохранить изменения'}
              </button>
            </div>
          </form>
        </div>

        {/* --- КАРТОЧКА: БЕЗОПАСНОСТЬ --- */}
        <div className="bg-white dark:bg-gray-800 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] border border-gray-100 dark:border-gray-700 overflow-hidden transition-colors">
          <div className="px-6 py-4 border-b border-gray-100 dark:border-gray-700 bg-gray-50/50 dark:bg-gray-900/50">
            <h3 className="text-lg font-semibold text-[#1C1C1C] dark:text-gray-100 flex items-center gap-2">
              <FaKey className="text-[#8A9A86]" /> Безопасность
            </h3>
            <p className="text-sm text-gray-500 dark:text-gray-400">Обновите пароль для защиты аккаунта</p>
          </div>

          <form onSubmit={handleChangePassword}>
            <div className="p-6 space-y-6">
              <div>
                <label className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1.5">Старый пароль</label>
                <div className="relative">
                  <input
                    type={showOldPassword ? 'text' : 'password'}
                    value={oldPassword}
                    onChange={(e) => setOldPassword(e.target.value)}
                    className="w-full px-4 py-2.5 border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-lg focus:outline-none focus:ring-1 focus:ring-[#8A9A86] focus:border-[#8A9A86] transition pr-12"
                    required
                  />
                  <button
                    type="button"
                    onClick={() => setShowOldPassword(!showOldPassword)}
                    className="absolute right-3 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600 dark:hover:text-gray-300"
                  >
                    {showOldPassword ? <FaEyeSlash /> : <FaEye />}
                  </button>
                </div>
              </div>

              <div>
                <label className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1.5">
                  Новый пароль <span className="text-gray-400 text-xs">(минимум 6 символов)</span>
                </label>
                <div className="relative">
                  <input
                    type={showNewPassword ? 'text' : 'password'}
                    value={newPassword}
                    onChange={(e) => setNewPassword(e.target.value)}
                    className="w-full px-4 py-2.5 border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-lg focus:outline-none focus:ring-1 focus:ring-[#8A9A86] focus:border-[#8A9A86] transition pr-12"
                    required
                    minLength={6}
                  />
                  <button
                    type="button"
                    onClick={() => setShowNewPassword(!showNewPassword)}
                    className="absolute right-3 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600 dark:hover:text-gray-300"
                  >
                    {showNewPassword ? <FaEyeSlash /> : <FaEye />}
                  </button>
                </div>
              </div>

              <div>
                <label className="block text-sm font-medium text-gray-700 dark:text-gray-300 mb-1.5">Подтверждение пароля</label>
                <div className="relative">
                  <input
                    type={showConfirmPassword ? 'text' : 'password'}
                    value={confirmPassword}
                    onChange={(e) => setConfirmPassword(e.target.value)}
                    className="w-full px-4 py-2.5 border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 rounded-lg focus:outline-none focus:ring-1 focus:ring-[#8A9A86] focus:border-[#8A9A86] transition pr-12"
                    required
                  />
                  <button
                    type="button"
                    onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                    className="absolute right-3 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600 dark:hover:text-gray-300"
                  >
                    {showConfirmPassword ? <FaEyeSlash /> : <FaEye />}
                  </button>
                </div>
              </div>
            </div>

            {/* Футер с кнопкой */}
            <div className="px-6 py-4 border-t border-gray-100 dark:border-gray-700 bg-gray-50/50 dark:bg-gray-900/50 flex justify-end">
              <button
                type="submit"
                disabled={passwordLoading}
                className="flex items-center gap-2 px-6 py-2.5 bg-white dark:bg-transparent border border-[#8A9A86] text-[#8A9A86] rounded-lg hover:bg-[#8A9A86] hover:text-white transition text-sm font-medium disabled:opacity-50"
              >
                <FaKey /> {passwordLoading ? 'Смена...' : 'Сменить пароль'}
              </button>
            </div>
          </form>
        </div>
      </div>
    </div>
  )
}

export default ProfileSettings
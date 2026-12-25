import { Link, useLocation } from 'react-router-dom'
import type { ReactNode } from 'react'

interface NavTabProps {
  tab?: string // значение ?tab=... для /profile
  to?: string // обычная страница: '/', '/catalog', '/cart'
  isDefault?: boolean // активна и при отсутствии ?tab=
  variant?: 'light' | 'dark'
  badge?: number
  onClick?: () => void
  children: ReactNode
}

const NavTab = ({ tab, to, isDefault = false, variant = 'light', badge, onClick, children }: NavTabProps) => {
  const { pathname, search } = useLocation()
  const current = new URLSearchParams(search).get('tab')

  let active: boolean
  if (to) {
    active = to === '/' ? pathname === '/' : pathname.startsWith(to)
  } else {
    const onProfile = pathname === '/profile'
    active = onProfile && (tab ? current === tab || (isDefault && !current) : !current)
  }

  const target = to ?? (tab ? `/profile?tab=${tab}` : '/profile')

  const styles =
    variant === 'dark'
      ? active
        ? 'bg-white text-[#4F5E4B] dark:bg-gray-700 dark:text-white shadow-sm'
        : 'text-white/85 hover:bg-white/15 hover:text-white'
      : active
        ? 'text-[#8A9A86]'
        : 'text-[#1C1C1C] hover:text-[#8A9A86]'

  const padding = variant === 'dark' ? 'px-4 py-2.5 rounded-xl' : ''

  return (
    <Link
      to={target}
      onClick={onClick}
      className={`transition flex items-center gap-2.5 font-medium whitespace-nowrap ${
        variant === 'dark' ? 'text-base' : 'text-sm'
      } ${padding} ${styles}`}
    >
      {children}
      {badge !== undefined && badge > 0 && (
        <span
          className={`min-w-5 h-5 px-1.5 rounded-full text-xs font-semibold flex items-center justify-center ${
            active ? 'bg-[#6F8069] text-white' : 'bg-white text-[#4F5E4B]'
          }`}
        >
          {badge}
        </span>
      )}
    </Link>
  )
}

export default NavTab
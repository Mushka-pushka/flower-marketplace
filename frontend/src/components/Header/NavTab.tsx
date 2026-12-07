import { Link, useLocation } from 'react-router-dom'
import type { ReactNode } from 'react'

interface NavTabProps {
  tab?: string // значение ?tab=..., пусто для вкладки по умолчанию
  children: ReactNode
}

const NavTab = ({ tab, children }: NavTabProps) => {
  const { pathname, search } = useLocation()
  const current = new URLSearchParams(search).get('tab')
  const active = pathname === '/profile' && (tab ? current === tab : !current)
  return (
    <Link
      to={tab ? `/profile?tab=${tab}` : '/profile'}
      className={`transition flex items-center gap-2 text-sm font-medium whitespace-nowrap ${
        active ? 'text-[#8A9A86]' : 'text-[#1C1C1C] hover:text-[#8A9A86]'
      }`}
    >
      {children}
    </Link>
  )
}

export default NavTab
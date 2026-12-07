import { ASSET_ORIGINS } from '../constants'

export const assetUrl = (path?: string | null): string => {
  if (!path) return ''
  if (/^https?:\/\//.test(path)) return path
  const normalized = path.startsWith('/') ? path : `/${path}`
  const origin = normalized.startsWith('/uploads/avatars') ? ASSET_ORIGINS.avatars : ASSET_ORIGINS.products
  return `${origin}${normalized}`
}
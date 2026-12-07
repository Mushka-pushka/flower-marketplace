import { createContext, useContext, useEffect, useState } from 'react'
import type { ReactNode } from 'react'
import { useAuth } from './AuthContext'
import { getFavorites, addFavorite as apiAddFavorite, removeFavorite as apiRemoveFavorite } from '../api/catalog.api'
import type { FavoriteItem as ServerFavorite } from '../api/catalog.api'

interface FavoriteItem { id: string; product_id: string; name: string; price: number; image?: string }
type FavoriteInput = { id: string; name: string; price: number; image?: string }

interface FavoritesContextType {
  items: FavoriteItem[]
  loading: boolean
  addFavorite: (product: FavoriteInput) => void
  removeFavorite: (productId: string) => void
  isFavorite: (productId: string) => boolean
  toggleFavorite: (product: FavoriteInput) => void
}

const FavoritesContext = createContext<FavoritesContextType | undefined>(undefined)

const fromServer = (f: ServerFavorite): FavoriteItem => ({
  id: f.id, product_id: f.product_id, name: f.product_name, price: f.product_price, image: f.product_image,
})

export const FavoritesProvider = ({ children }: { children: ReactNode }) => {
  const { user } = useAuth()
  const userId = user?.id
  const [items, setItems] = useState<FavoriteItem[]>([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!userId) { setItems([]); return }
    let cancelled = false
    setLoading(true)
    getFavorites()
      .then((list) => { if (!cancelled) setItems(list.map(fromServer)) })
      .catch(() => { if (!cancelled) setItems([]) })
      .finally(() => { if (!cancelled) setLoading(false) })
    return () => { cancelled = true }
  }, [userId])

  const isFavorite = (productId: string) => items.some((i) => i.product_id === productId)

  const addFavorite = (product: FavoriteInput) => {
    if (isFavorite(product.id)) return
    setItems((prev) => [...prev, {
      id: crypto.randomUUID(), product_id: product.id, name: product.name, price: product.price, image: product.image,
    }])
    apiAddFavorite(product.id).catch(() =>
      setItems((prev) => prev.filter((i) => i.product_id !== product.id)))
  }

  const removeFavorite = (productId: string) => {
    const removed = items.find((i) => i.product_id === productId)
    setItems((prev) => prev.filter((i) => i.product_id !== productId))
    apiRemoveFavorite(productId).catch(() => {
      if (removed) setItems((prev) => [...prev, removed])
    })
  }

  const toggleFavorite = (product: FavoriteInput) =>
    isFavorite(product.id) ? removeFavorite(product.id) : addFavorite(product)

  return (
    <FavoritesContext.Provider value={{ items, loading, addFavorite, removeFavorite, isFavorite, toggleFavorite }}>
      {children}
    </FavoritesContext.Provider>
  )
}

export const useFavorites = () => {
  const context = useContext(FavoritesContext)
  if (!context) throw new Error('useFavorites must be used within FavoritesProvider')
  return context
}
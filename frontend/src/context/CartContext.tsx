import { createContext, useContext, useState, useEffect } from 'react'
import type { ReactNode } from 'react'
import { useAuth } from './AuthContext'
import { CART_STORAGE_KEY } from '../constants'

export interface CartItem {
  id: string
  product_id: string
  name: string
  price: number
  quantity: number
  shop_id: string  
  image?: string
  stock?: number
}

export type AddToCartInput = {
  id: string
  name: string
  price: number
  shop_id: string
  image?: string
  stock?: number
  quantity?: number
}

interface CartContextType {
  items: CartItem[]
  addToCart: (product: AddToCartInput) => void
  removeFromCart: (productId: string) => void
  updateQuantity: (productId: string, quantity: number) => void
  clearCart: () => void
  totalItems: number
  totalPrice: number
}

const CartContext = createContext<CartContextType | undefined>(undefined)

const MAX_QTY = 99

export const CartProvider = ({ children }: { children: ReactNode }) => {
  const { user } = useAuth()
  const [items, setItems] = useState<CartItem[]>([])
  const [isInitialized, setIsInitialized] = useState(false)

  // Загрузка данных при смене пользователя
  useEffect(() => {
    const key = CART_STORAGE_KEY(user?.id)
    const saved = localStorage.getItem(key)
    
    if (saved) {
      try {
        const parsed = JSON.parse(saved)
        if (Array.isArray(parsed)) {
          setItems(parsed)
        }
      } catch (error) {
        console.warn('Failed to parse cart data:', error)
        setItems([])
      }
    } else {
      setItems([])
    }
    setIsInitialized(true)
  }, [user]) 

  // Сохранение данных при изменении
  useEffect(() => {
    if (!isInitialized) return
    
    const key = CART_STORAGE_KEY(user?.id)
    localStorage.setItem(key, JSON.stringify(items))
  }, [items, user, isInitialized])

  const addToCart = (product: AddToCartInput) => {
    const qty = Math.max(1, product.quantity ?? 1)
    const limit = Math.min(product.stock ?? MAX_QTY, MAX_QTY)

    setItems((prev) => {
      const existing = prev.find((item) => item.product_id === product.id)
      
      if (existing) {
        return prev.map((item) =>
          item.product_id === product.id
            ? { 
                ...item, 
                quantity: Math.min(item.quantity + qty, limit), 
                stock: product.stock ?? item.stock 
              }
            : item
        )
      }
      
      return [
        ...prev,
        {
          id: crypto.randomUUID(),
          product_id: product.id,
          name: product.name,
          price: product.price,
          shop_id: product.shop_id,
          image: product.image,
          stock: product.stock,
          quantity: Math.min(qty, limit),
        },
      ]
    })
  }

  const removeFromCart = (productId: string) => {
    setItems((prev) => prev.filter((item) => item.product_id !== productId))
  }

  const updateQuantity = (productId: string, quantity: number) => {
    if (quantity <= 0) {
      removeFromCart(productId)
      return
    }
    // Ограничиваем количество до MAX_QTY
    const newQuantity = Math.min(quantity, MAX_QTY)
    setItems((prev) =>
      prev.map((item) =>
        item.product_id === productId ? { ...item, quantity: newQuantity } : item
      )
    )
  }

  const clearCart = () => setItems([])

  const totalItems = items.reduce((sum, item) => sum + item.quantity, 0)
  const totalPrice = items.reduce((sum, item) => sum + item.price * item.quantity, 0)

  return (
    <CartContext.Provider
      value={{
        items,
        addToCart,
        removeFromCart,
        updateQuantity,
        clearCart,
        totalItems,
        totalPrice,
      }}
    >
      {children}
    </CartContext.Provider>
  )
}

export const useCart = () => {
  const context = useContext(CartContext)
  if (!context) throw new Error('useCart must be used within CartProvider')
  return context
}
import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { FaCommentDots, FaPaperPlane, FaTimes } from 'react-icons/fa'
import { useAuth } from '../context/AuthContext'
import { askAssistant } from '../api/assistant.api'
import type { AssistantAnswer, AssistantAudience } from '../api/assistant.api'

interface ChatMessage {
  id: number
  from: 'user' | 'bot'
  text: string
  mode?: AssistantAnswer['mode']
  sources?: AssistantAnswer['sources']
}

const SUGGESTIONS: Record<AssistantAudience, string[]> = {
  customer: ['Как оплатить заказ?', 'Сколько стоит доставка?', 'Как вернуть деньги за заказ?'],
  seller: ['Как добавить товар?', 'Какая комиссия платформы?', 'Как менять статус заказа?'],
}

const MODE_NOTE: Record<AssistantAnswer['mode'], string | null> = {
  generated: 'Ответ сформирован автоматически и может быть неточным.',
  fallback: 'Показан подходящий текст из справки.',
  declined: null,
}

const AssistantWidget = () => {
  const { user } = useAuth()
  const audience: AssistantAudience = user?.role === 'seller' ? 'seller' : 'customer'
  const [open, setOpen] = useState(false)
  const [input, setInput] = useState('')
  const [loading, setLoading] = useState(false)
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const endRef = useRef<HTMLDivElement>(null)
  const nextId = useRef(1)

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [messages, loading, open])

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open])

  const ask = async (raw: string) => {
    const question = raw.trim()
    if (!question || loading) return
    setInput('')
    setMessages((prev) => [...prev, { id: nextId.current++, from: 'user', text: question }])
    setLoading(true)
    try {
      const res = await askAssistant(question, audience)
      setMessages((prev) => [
        ...prev,
        { id: nextId.current++, from: 'bot', text: res.answer, mode: res.mode, sources: res.sources ?? [] },
      ])
    } catch {
      setMessages((prev) => [
        ...prev,
        { id: nextId.current++, from: 'bot', text: 'Не удалось получить ответ. Попробуйте ещё раз чуть позже.', mode: 'declined' },
      ])
    } finally {
      setLoading(false)
    }
  }

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    void ask(input)
  }

  return (
    <div className="fixed bottom-6 right-6 z-50">
      {open && (
        <div className="mb-3 w-[calc(100vw-3rem)] sm:w-96 h-128 max-h-[75vh] flex flex-col bg-white dark:bg-gray-800 rounded-2xl shadow-[0_8px_40px_rgba(0,0,0,0.18)] border border-gray-100 dark:border-gray-700 overflow-hidden">
          <div className="flex items-center justify-between px-4 py-3 bg-[#6F8069] text-white">
            <div>
              <p className="font-semibold">Помощник</p>
              <p className="text-xs text-white/80">
                {audience === 'seller' ? 'Вопросы продавца' : 'Вопросы покупателя'}
              </p>
            </div>
            <button onClick={() => setOpen(false)} aria-label="Закрыть" className="p-2 rounded-lg hover:bg-white/15 transition">
              <FaTimes />
            </button>
          </div>

          <div className="flex-1 overflow-y-auto p-4 space-y-3">
            {messages.length === 0 && (
              <div className="space-y-2">
                <p className="text-sm text-gray-500 dark:text-gray-300">
                  Задайте вопрос о заказах, оплате, доставке или работе сайта.
                </p>
                {SUGGESTIONS[audience].map((s) => (
                  <button
                    key={s}
                    onClick={() => void ask(s)}
                    className="block w-full text-left text-sm px-3 py-2 rounded-xl border border-gray-200 dark:border-gray-600 text-[#1C1C1C] dark:text-gray-100 hover:border-[#8A9A86] hover:bg-[#8A9A86]/10 transition"
                  >
                    {s}
                  </button>
                ))}
              </div>
            )}

            {messages.map((m) =>
              m.from === 'user' ? (
                <div key={m.id} className="flex justify-end">
                  <div className="max-w-[85%] px-3 py-2 rounded-2xl rounded-br-sm bg-[#8A9A86] text-white text-sm whitespace-pre-wrap">
                    {m.text}
                  </div>
                </div>
              ) : (
                <div key={m.id} className="flex flex-col items-start">
                  <div
                    className={`max-w-[90%] px-3 py-2 rounded-2xl rounded-bl-sm text-sm whitespace-pre-wrap ${
                      m.mode === 'declined'
                        ? 'bg-gray-100 dark:bg-gray-700 text-gray-500 dark:text-gray-300'
                        : 'bg-gray-100 dark:bg-gray-700 text-[#1C1C1C] dark:text-gray-100'
                    }`}
                  >
                    {m.text}
                  </div>
                  {m.mode && MODE_NOTE[m.mode] && (
                    <p className="text-[11px] text-gray-400 mt-1 px-1">{MODE_NOTE[m.mode]}</p>
                  )}
                  {m.sources && m.sources.length > 0 && (
                    <div className="mt-1 px-1 flex flex-wrap items-center gap-1">
                      <span className="text-[11px] text-gray-400">Источники:</span>
                      {m.sources.map((s) => (
                        <span key={s.slug} className="text-[11px] px-2 py-0.5 rounded-full bg-[#8A9A86]/10 text-[#5F6F5B] dark:text-[#B5C2B1]">
                          {s.title}
                        </span>
                      ))}
                    </div>
                  )}
                </div>
              ),
            )}

            {loading && <p className="text-sm text-gray-400">Помощник печатает…</p>}
            <div ref={endRef} />
          </div>

          <form onSubmit={onSubmit} className="p-3 border-t border-gray-100 dark:border-gray-700 flex items-center gap-2">
            <input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              maxLength={500}
              placeholder="Ваш вопрос…"
              className="flex-1 px-3 py-2 text-sm border border-gray-200 dark:border-gray-600 rounded-xl bg-white dark:bg-gray-900 text-[#1C1C1C] dark:text-gray-100 focus:outline-none focus:ring-2 focus:ring-[#8A9A86]"
            />
            <button
              type="submit"
              disabled={loading || !input.trim()}
              aria-label="Отправить"
              className="p-3 rounded-xl bg-[#8A9A86] text-white hover:bg-[#7A8A76] disabled:opacity-50 transition"
            >
              <FaPaperPlane />
            </button>
          </form>
        </div>
      )}

      <button
        onClick={() => setOpen((v) => !v)}
        aria-label="Открыть помощника"
        className="w-14 h-14 rounded-full bg-[#6F8069] text-white shadow-[0_8px_24px_rgba(0,0,0,0.25)] hover:bg-[#5F6F5B] transition flex items-center justify-center ml-auto"
      >
        {open ? <FaTimes className="text-xl" /> : <FaCommentDots className="text-2xl" />}
      </button>
    </div>
  )
}

export default AssistantWidget
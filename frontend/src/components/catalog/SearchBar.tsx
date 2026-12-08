import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { FaSearch, FaLeaf, FaFolder, FaTag } from 'react-icons/fa'
import { getAutocomplete } from '../../api/catalog.api'
import type { AutocompleteSuggestion } from '../../api/catalog.api'

interface SearchBarProps {
  onSearch: (query: string) => void
  initialValue?: string
}

const typeLabel = { product: 'Товар', category: 'Категория', tag: 'Тег' } as const

const SearchBar = ({ onSearch, initialValue = '' }: SearchBarProps) => {
  const [query, setQuery] = useState(initialValue)
  const [suggestions, setSuggestions] = useState<AutocompleteSuggestion[]>([])
  const [open, setOpen] = useState(false)
  const [selectedIndex, setSelectedIndex] = useState(-1)
  const wrapperRef = useRef<HTMLDivElement>(null)
  const listRef = useRef<HTMLDivElement>(null)
  const skipNextFetch = useRef(false)

  useEffect(() => { setQuery(initialValue) }, [initialValue])

  useEffect(() => {
    const onDown = (e: MouseEvent) => {
      if (wrapperRef.current && !wrapperRef.current.contains(e.target as Node)) {
        setOpen(false)
        setSelectedIndex(-1)
      }
    }
    document.addEventListener('mousedown', onDown)
    return () => document.removeEventListener('mousedown', onDown)
  }, [])

  useEffect(() => {
    if (skipNextFetch.current) { skipNextFetch.current = false; return }
    const q = query.trim()
    if (q.length < 2) { setSuggestions([]); setOpen(false); return }
    let cancelled = false
    const timer = setTimeout(() => {
      getAutocomplete(q, 6)
        .then((data) => {
          if (cancelled) return
          setSuggestions(Array.isArray(data) ? data : [])
          setOpen(true)
          setSelectedIndex(-1)
        })
        .catch(() => { if (!cancelled) setSuggestions([]) })
    }, 300)
    return () => { cancelled = true; clearTimeout(timer) }
  }, [query])

  useEffect(() => {
    listRef.current?.children[selectedIndex]?.scrollIntoView({ block: 'nearest' })
  }, [selectedIndex])

  const submit = (text: string) => {
    skipNextFetch.current = true
    setOpen(false)
    setSelectedIndex(-1)
    onSearch(text.trim())
  }

  const pick = (s: AutocompleteSuggestion) => {
    setQuery(s.text)
    submit(s.text)
  }

  const handleKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Escape') { setOpen(false); setSelectedIndex(-1); return }
    if (!open || suggestions.length === 0) return
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      setSelectedIndex((i) => Math.min(i + 1, suggestions.length - 1))
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      setSelectedIndex((i) => Math.max(i - 1, -1))
    } else if (e.key === 'Enter' && selectedIndex >= 0) {
      e.preventDefault()
      pick(suggestions[selectedIndex])
    }
  }

  return (
    <div ref={wrapperRef} className="relative w-full max-w-md">
      <form onSubmit={(e) => { e.preventDefault(); submit(query) }} className="flex items-center">
        <input
          type="text"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={handleKeyDown}
          onFocus={() => suggestions.length > 0 && setOpen(true)}
          placeholder="Поиск цветов..."
          role="combobox"
          aria-expanded={open}
          className="w-full px-4 py-2.5 border border-gray-200 dark:border-gray-600 rounded-l-xl bg-white dark:bg-gray-800 text-[#1C1C1C] dark:text-gray-100 placeholder:text-gray-400 dark:placeholder:text-gray-500 focus:outline-none focus:ring-2 focus:ring-[#8A9A86] transition text-sm"
        />
        <button type="submit" aria-label="Найти"
          className="bg-[#8A9A86] text-white px-5 py-2.5 rounded-r-xl hover:bg-[#7A8A76] transition flex items-center text-sm font-medium">
          <FaSearch />
        </button>
      </form>

      {open && suggestions.length > 0 && (
        <div ref={listRef} role="listbox"
          className="absolute top-full left-0 right-0 mt-1 bg-white dark:bg-gray-800 border border-gray-200 dark:border-gray-700 rounded-xl shadow-[0_4px_20px_rgba(0,0,0,0.04)] dark:shadow-[0_4px_20px_rgba(0,0,0,0.4)] z-20 max-h-60 overflow-y-auto">
          {suggestions.map((s, index) => (
            <div key={`${s.type}-${s.slug}-${index}`} role="option" aria-selected={index === selectedIndex}
              onClick={() => pick(s)} onMouseEnter={() => setSelectedIndex(index)}
              className={`px-4 py-2.5 cursor-pointer flex items-center gap-2 transition ${
                index === selectedIndex
                  ? 'bg-[#8A9A86]/10 dark:bg-[#8A9A86]/20'
                  : 'hover:bg-gray-50 dark:hover:bg-gray-700'
              }`}>
              <span className="text-sm flex items-center justify-center w-5 text-[#8A9A86]">
                {s.type === 'product' && <FaLeaf />}
                {s.type === 'category' && <FaFolder />}
                {s.type === 'tag' && <FaTag />}
              </span>
              <span className="text-[#1C1C1C] dark:text-gray-100">{s.text}</span>
              <span className="text-gray-400 text-xs ml-auto">{typeLabel[s.type]}</span>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

export default SearchBar
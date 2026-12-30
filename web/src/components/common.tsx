import React, { useState } from 'react'
import { Empty } from 'antd'

export function formatBytes(n: number | null | undefined): string {
  const v = Number(n || 0)
  if (v < 1024) return `${v} B`
  const units = ['KB', 'MB', 'GB', 'TB']
  let x = v / 1024
  let i = 0
  while (x >= 1024 && i < units.length - 1) {
    x /= 1024
    i++
  }
  return `${x.toFixed(x >= 100 ? 0 : x >= 10 ? 1 : 2)} ${units[i]}`
}

export function formatTime(s?: string | null): string {
  if (!s) return '-'
  const d = new Date(s)
  if (Number.isNaN(d.getTime())) return s
  const p = (x: number) => String(x).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

export function formatDuration(ms: number | null | undefined): string {
  const v = Number(ms || 0)
  if (v <= 0) return '-'
  const s = Math.floor(v / 1000)
  if (s < 60) return `${s} 秒`
  const m = Math.floor(s / 60)
  return `${m} 分 ${s % 60} 秒`
}

interface VirtualListProps<T> {
  items: T[]
  itemHeight?: number
  height?: number
  renderItem: (item: T, index: number) => React.ReactNode
  getKey?: (item: T, index: number) => React.Key
  emptyText?: string
  className?: string
}

/** 固定行高的轻量虚拟列表（不引入额外依赖）。 */
export function VirtualList<T>({ items, itemHeight = 60, height = 430, renderItem, getKey, emptyText = '没有匹配的结果', className }: VirtualListProps<T>) {
  const [scrollTop, setScrollTop] = useState(0)
  const total = items.length * itemHeight
  if (!items.length) {
    return (
      <div className={`vlist vlist-empty ${className || ''}`} style={{ height }}>
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={emptyText} />
      </div>
    )
  }
  const start = Math.max(0, Math.floor(scrollTop / itemHeight) - 4)
  const end = Math.min(items.length, Math.ceil((scrollTop + height) / itemHeight) + 4)
  const visible = items.slice(start, end)
  return (
    <div className={`vlist ${className || ''}`} style={{ height }} onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}>
      <div style={{ height: total, position: 'relative' }}>
        {visible.map((item, i) => {
          const idx = start + i
          const key = getKey ? getKey(item, idx) : idx
          return (
            <div key={key} style={{ position: 'absolute', top: idx * itemHeight, left: 0, right: 0, height: itemHeight }}>
              {renderItem(item, idx)}
            </div>
          )
        })}
      </div>
    </div>
  )
}

export function CodeBlock({ children }: { children: React.ReactNode }) {
  return <pre className="code-box">{children}</pre>
}

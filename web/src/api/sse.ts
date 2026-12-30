// SSE 订阅封装：浏览器自带 EventSource 自动重连，并通过 Last-Event-ID 续传。
// 事件约定见 docs/design.md 3.8。

export interface SseHandlers {
  onPrepareStart?: () => void
  onPrepareProgress?: (p: { phase: string; received?: number; total?: number; percent?: number }) => void
  onPrepareDone?: (d: { session: unknown; reset?: boolean }) => void
  onPrepareError?: (d: { code?: string; message?: string }) => void
  onBuildStarted?: (d: { state: string; startedAt: string; command?: string; logFile?: string }) => void
  onBuildLog?: (d: { line: string }) => void
  onBuildDone?: (d: { ok: boolean; exitCode: number; durationMs: number; copied?: string[] }) => void
  onResync?: (d: { reason?: string }) => void
  onOpen?: () => void
  onError?: () => void
}

export function openEvents(sessionId: string, since: number, handlers: SseHandlers): () => void {
  const q = new URLSearchParams({ session: sessionId })
  if (since > 0) q.set('since', String(since))
  const es = new EventSource(`/api/v1/events?${q.toString()}`)

  const listen = <T,>(name: string, fn?: (data: T) => void) => {
    es.addEventListener(name, (ev) => {
      if (!fn) return
      let data: unknown = {}
      try {
        data = JSON.parse((ev as MessageEvent).data || '{}')
      } catch {
        data = {}
      }
      fn(data as T)
    })
  }

  listen('prepare/start', () => handlers.onPrepareStart?.())
  listen('prepare/progress', handlers.onPrepareProgress)
  listen('prepare/done', handlers.onPrepareDone)
  listen('prepare/error', handlers.onPrepareError)
  listen('build/started', handlers.onBuildStarted)
  listen('build/log', handlers.onBuildLog)
  listen('build/done', handlers.onBuildDone)
  listen('resync', handlers.onResync)
  es.onopen = () => handlers.onOpen?.()
  es.onerror = () => handlers.onError?.()
  return () => es.close()
}

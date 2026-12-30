import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react'
import { api, ApiError } from '../api/client'
import { openEvents } from '../api/sse'
import type { BuildInfo, MetaResponse, SessionView } from '../api/types'

const LS_KEY = 'wct.sessionId'

export interface PrepareState {
  active: boolean
  phase: string
  percent: number
  received: number
  total: number
  error: string
  errorCode: string
}

export interface WizardContextValue {
  meta: MetaResponse | null
  session: SessionView | null
  /** 当前界面步骤 1..5 */
  step: number
  /** 允许到达的最大步骤（maxStep+1，封顶 5） */
  maxAllowed: number
  prepare: PrepareState
  logLines: string[]
  /** 构建状态变化的信号（每次 build/started、build/done 递增） */
  buildSignal: number
  /** 产物列表需要刷新的信号 */
  imagesSignal: number
  /** 会话恢复中（启动时读取 localStorage 期间） */
  restoring: boolean
  applySession: (s: SessionView, opts?: { resetPrepare?: boolean }) => void
  refreshSession: () => Promise<SessionView | null>
  clearSession: () => void
  setStep: (n: number) => void
  setLogLines: (lines: string[]) => void
  appendLog: (line: string) => void
  setPrepare: React.Dispatch<React.SetStateAction<PrepareState>>
  reloadBuildLog: (id?: string) => Promise<void>
  bumpBuild: () => void
}

const EMPTY_PREPARE: PrepareState = { active: false, phase: '', percent: 0, received: 0, total: 0, error: '', errorCode: '' }

const Ctx = createContext<WizardContextValue | null>(null)

export function useWizard(): WizardContextValue {
  const v = useContext(Ctx)
  if (!v) throw new Error('useWizard 必须在 WizardProvider 内使用')
  return v
}

function splitLog(text: string): string[] {
  if (!text) return []
  const lines = text.replace(/\r\n/g, '\n').split('\n')
  if (lines.length && lines[lines.length - 1] === '') lines.pop()
  return lines
}

export function WizardProvider({ children }: { children: React.ReactNode }) {
  const [meta, setMeta] = useState<MetaResponse | null>(null)
  const [session, setSession] = useState<SessionView | null>(null)
  const [step, setStepState] = useState(1)
  const [prepare, setPrepare] = useState<PrepareState>(EMPTY_PREPARE)
  const [logLines, setLogLinesState] = useState<string[]>([])
  const [buildSignal, setBuildSignal] = useState(0)
  const [imagesSignal, setImagesSignal] = useState(0)
  const [restoring, setRestoring] = useState(true)
  const sessionIdRef = useRef<string | null>(null)
  const stepRef = useRef(1)
  stepRef.current = step

  const applySession = useCallback((s: SessionView, opts?: { resetPrepare?: boolean }) => {
    const prev = sessionIdRef.current
    sessionIdRef.current = s.id
    try {
      localStorage.setItem(LS_KEY, s.id)
    } catch {
      /* ignore */
    }
    setSession(s)
    if (prev !== s.id || opts?.resetPrepare) {
      setPrepare((p) => (s.preparing ? { ...p, active: true, error: '', errorCode: '' } : { ...EMPTY_PREPARE, active: s.preparing }))
    }
    if (s.preparing) {
      setPrepare((p) => ({ ...p, active: true }))
    } else {
      setPrepare((p) => (p.active || p.error ? { ...p, active: false } : p))
    }
  }, [])

  const refreshSession = useCallback(async (): Promise<SessionView | null> => {
    const id = sessionIdRef.current
    if (!id) return null
    try {
      const s = await api.getSession(id)
      setSession(s)
      return s
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) {
        sessionIdRef.current = null
        setSession(null)
        setStepState(1)
        try {
          localStorage.removeItem(LS_KEY)
        } catch {
          /* ignore */
        }
      }
      return null
    }
  }, [])

  const clearSession = useCallback(() => {
    sessionIdRef.current = null
    setSession(null)
    setStepState(1)
    setPrepare(EMPTY_PREPARE)
    setLogLinesState([])
    try {
      localStorage.removeItem(LS_KEY)
    } catch {
      /* ignore */
    }
  }, [])

  const setStep = useCallback((n: number) => {
    setStepState(Math.max(1, Math.min(5, n)))
  }, [])

  const setLogLines = useCallback((lines: string[]) => setLogLinesState(lines), [])
  const appendLog = useCallback((line: string) => {
    setLogLinesState((prev) => {
      const next = prev.length > 20000 ? prev.slice(prev.length - 15000) : prev.slice()
      next.push(line)
      return next
    })
  }, [])

  const reloadBuildLog = useCallback(async (id?: string) => {
    const sid = id || sessionIdRef.current
    if (!sid) return
    try {
      const text = await api.buildLog(sid, 5000)
      setLogLinesState(splitLog(text))
    } catch {
      /* 日志拉取失败不打断界面，SSE 仍会继续推送 */
    }
  }, [])

  const bumpBuild = useCallback(() => setBuildSignal((n) => n + 1), [])

  // 初始化：meta + 会话恢复
  useEffect(() => {
    let alive = true
    api.meta().then((m) => alive && setMeta(m)).catch(() => undefined)
    let saved = ''
    try {
      saved = localStorage.getItem(LS_KEY) || ''
    } catch {
      saved = ''
    }
    if (!saved) {
      setRestoring(false)
      return
    }
    sessionIdRef.current = saved
    api
      .getSession(saved)
      .then((s) => {
        if (!alive) return
        setSession(s)
        if (!s.preparing) {
          // 回到上次完成的最远进度对应步骤
          setStepState(Math.max(1, Math.min(5, s.maxStep + 1)))
        }
        if (s.build && s.build.state && s.build.state !== 'idle') {
          api.buildLog(saved, 5000).then((text) => alive && setLogLinesState(splitLog(text))).catch(() => undefined)
        }
      })
      .catch(() => {
        sessionIdRef.current = null
        try {
          localStorage.removeItem(LS_KEY)
        } catch {
          /* ignore */
        }
      })
      .finally(() => alive && setRestoring(false))
    return () => {
      alive = false
    }
  }, [])

  // SSE：会话 ID 变化时重连
  const sid = session?.id || ''
  useEffect(() => {
    if (!sid) return
    const close = openEvents(sid, 0, {
      onPrepareProgress: (p) => {
        setPrepare((prev) => ({
          ...prev,
          active: true,
          phase: p.phase || prev.phase,
          received: typeof p.received === 'number' ? p.received : prev.received,
          total: typeof p.total === 'number' ? p.total : prev.total,
          percent: typeof p.percent === 'number' ? p.percent : prev.percent,
        }))
      },
      onPrepareDone: (d) => {
        const s = (d && (d.session as SessionView)) || null
        setPrepare({ ...EMPTY_PREPARE, active: false })
        if (s) {
          sessionIdRef.current = s.id
          setSession(s)
        }
      },
      onPrepareError: (d) => {
        setPrepare((prev) => ({ ...prev, active: false, error: d.message || '准备 ImageBuilder 失败', errorCode: d.code || 'PREPARE_FAILED' }))
      },
      onBuildStarted: (d) => {
        setLogLinesState([])
        setBuildSignal((n) => n + 1)
        setSession((prev) =>
          prev
            ? {
                ...prev,
                build: { ...prev.build, state: 'running', startedAt: d.startedAt || new Date().toISOString(), exitCode: null, logFile: d.logFile || prev.build.logFile },
              }
            : prev,
        )
      },
      onBuildLog: (d) => {
        if (d && typeof d.line === 'string') appendLog(d.line)
      },
      onBuildDone: (d) => {
        setBuildSignal((n) => n + 1)
        setImagesSignal((n) => n + 1)
        const ok = !!d?.ok
        setSession((prev) =>
          prev
            ? {
                ...prev,
                build: {
                  ...prev.build,
                  state: ok ? 'success' : 'failed',
                  exitCode: typeof d?.exitCode === 'number' ? d.exitCode : prev.build.exitCode,
                  durationMs: typeof d?.durationMs === 'number' ? d.durationMs : prev.build.durationMs,
                  copied: d?.copied || [],
                  endedAt: prev.build.endedAt || new Date().toISOString(),
                },
              }
            : prev,
        )
        // 以服务端为准刷新会话与日志（防止漏行）
        api
          .getSession(sid)
          .then((s) => {
            sessionIdRef.current = s.id
            setSession(s)
          })
          .catch(() => undefined)
        api
          .buildLog(sid, 5000)
          .then((text) => setLogLinesState(splitLog(text)))
          .catch(() => undefined)
      },
      onResync: () => {
        api
          .getSession(sid)
          .then((s) => {
            sessionIdRef.current = s.id
            setSession(s)
            if (s.build && s.build.state && s.build.state !== 'idle') {
              return api.buildLog(sid, 5000).then((text) => setLogLinesState(splitLog(text)))
            }
            return undefined
          })
          .catch((e) => {
            if (e instanceof ApiError && e.status === 404) {
              sessionIdRef.current = null
              setSession(null)
              setStepState(1)
              try {
                localStorage.removeItem(LS_KEY)
              } catch {
                /* ignore */
              }
            }
          })
      },
    })
    return close
  }, [sid, appendLog])

  const maxAllowed = useMemo(() => {
    if (!session) return 1
    if (session.preparing) return 1
    const ms = session.build && session.build.state === 'success' ? Math.max(session.maxStep, 5) : session.maxStep
    return Math.max(1, Math.min(5, ms + 1))
  }, [session])

  const value: WizardContextValue = {
    meta,
    session,
    step,
    maxAllowed,
    prepare,
    logLines,
    buildSignal,
    imagesSignal,
    restoring,
    applySession,
    refreshSession,
    clearSession,
    setStep,
    setLogLines,
    appendLog,
    setPrepare,
    reloadBuildLog,
    bumpBuild,
  }

  return <Ctx.Provider value={value}>{children}</Ctx.Provider>
}

export type { BuildInfo }

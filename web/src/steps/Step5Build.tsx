import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Alert, App as AntdApp, Button, Card, Popconfirm, Space, Spin, Tag, Tooltip } from 'antd'
import {
  ArrowLeftOutlined,
  ClearOutlined,
  CloudDownloadOutlined,
  DownOutlined,
  PlayCircleOutlined,
  ReloadOutlined,
  VerticalAlignBottomOutlined,
} from '@ant-design/icons'
import { api, ApiError, errorText } from '../api/client'
import type { ImageEntry } from '../api/types'
import { useWizard } from '../state/WizardContext'
import { formatBytes, formatDuration, formatTime } from '../components/common'

interface Props {
  onBack: () => void
}

const MAX_RENDER_LINES = 6000

function LogViewer({ lines, running }: { lines: string[]; running: boolean }) {
  const boxRef = useRef<HTMLDivElement>(null)
  const stickRef = useRef(true)
  const [atBottom, setAtBottom] = useState(true)

  const shown = useMemo(() => {
    if (lines.length <= MAX_RENDER_LINES) return lines
    return lines.slice(lines.length - MAX_RENDER_LINES)
  }, [lines])

  useEffect(() => {
    const el = boxRef.current
    if (!el) return
    if (stickRef.current) {
      el.scrollTop = el.scrollHeight
      setAtBottom(true)
    }
  }, [shown, running])

  const onScroll = useCallback(() => {
    const el = boxRef.current
    if (!el) return
    const near = el.scrollHeight - el.scrollTop - el.clientHeight < 40
    stickRef.current = near
    setAtBottom(near)
  }, [])

  function scrollToBottom() {
    const el = boxRef.current
    if (!el) return
    stickRef.current = true
    el.scrollTop = el.scrollHeight
    setAtBottom(true)
  }

  return (
    <div style={{ position: 'relative' }}>
      <div className="log-viewer" ref={boxRef} onScroll={onScroll}>
        {!shown.length ? (
          <div className="log-empty">
            {running ? '正在启动编译，等待输出…' : '暂无编译日志。点击下方「开始编译」后，编译输出会实时显示在这里。'}
          </div>
        ) : (
          shown.map((line, i) => {
            const offset = lines.length - shown.length
            const isCmd = /^(make|gcc|g\+\+|ld|cp |rm |mkdir|unzip|tar )/.test(line) || line.startsWith('$ ')
            const isErr = /error|Error|ERROR|failed|Failed|FAILED|错误|失败/.test(line) && !/^make.*ignored/i.test(line)
            return (
              <div key={offset + i} className={`log-row ${isErr ? 'log-err' : isCmd ? 'log-cmd' : ''}`}>
                <span className="log-no">{offset + i + 1}</span>
                <span className="log-text">{line || ' '}</span>
              </div>
            )
          })
        )}
      </div>
      {!atBottom && shown.length > 0 && (
        <Button
          className="log-fab"
          size="small"
          icon={<VerticalAlignBottomOutlined />}
          onClick={scrollToBottom}
          type="primary"
          shape="round"
        >
          回到底部
        </Button>
      )}
    </div>
  )
}

export default function Step5Build({ onBack }: Props) {
  const { message } = AntdApp.useApp()
  const { session, logLines, buildSignal, imagesSignal, reloadBuildLog, refreshSession } = useWizard()
  const sid = session?.id || ''

  const [starting, setStarting] = useState(false)
  const [actionError, setActionError] = useState('')
  const [images, setImages] = useState<ImageEntry[]>([])
  const [imagesDir, setImagesDir] = useState('/bwrtimages')
  const [imagesLoading, setImagesLoading] = useState(true)
  const [imagesError, setImagesError] = useState('')
  const [cleaning, setCleaning] = useState(false)
  const refreshedForBuild = useRef('')

  const build = session?.build
  const state = build?.state || 'idle'
  const running = state === 'running'

  const loadImages = useCallback(async () => {
    setImagesLoading(true)
    setImagesError('')
    try {
      const res = await api.images()
      setImages(res.files || [])
      setImagesDir(res.dir)
    } catch (e) {
      setImagesError(errorText(e))
    } finally {
      setImagesLoading(false)
    }
  }, [])

  useEffect(() => {
    loadImages()
  }, [loadImages, imagesSignal])

  // build 状态变化后刷新会话，确保拿到最新的 build 信息
  useEffect(() => {
    if (!sid) return
    const key = `${state}:${build?.endedAt || ''}:${build?.startedAt || ''}:${buildSignal}`
    if (refreshedForBuild.current === key) return
    refreshedForBuild.current = key
    refreshSession()
  }, [sid, state, build?.endedAt, build?.startedAt, buildSignal, refreshSession])

  // 若页面刷新后编译仍在进行或已结束，拉取完整日志
  useEffect(() => {
    if (!sid) return
    if (state === 'running' || state === 'success' || state === 'failed') {
      reloadBuildLog(sid)
    }
  }, [sid, state, reloadBuildLog])

  async function startBuild() {
    if (!sid || starting || running) return
    setActionError('')
    setStarting(true)
    try {
      await api.startBuild(sid)
      message.success('编译已开始')
      await refreshSession()
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        setActionError(e.message)
        message.warning('已有编译任务正在进行中')
        refreshSession()
      } else {
        setActionError(errorText(e))
        message.error('启动编译失败')
      }
    } finally {
      setStarting(false)
    }
  }

  async function cleanImages() {
    setCleaning(true)
    setImagesError('')
    try {
      const res = await api.cleanImages()
      setImages(res.files || [])
      setImagesDir(res.dir)
      message.success(`已清空 ${res.dir}（删除 ${res.removed} 个文件）`)
    } catch (e) {
      setImagesError(errorText(e))
      message.error('清理产物目录失败')
    } finally {
      setCleaning(false)
    }
  }

  if (!session) {
    return <Alert type="warning" showIcon message="请先完成第一步：选择并下载 ImageBuilder" />
  }

  const canBuild = !!session.workDir && !(session.preparing || false)

  return (
    <div>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 14 }}
        message={
          <span>
            编译工作目录：<span className="mono">{session.workDir}</span>；成功后产物会复制到{' '}
            <span className="mono">{imagesDir}</span>
          </span>
        }
        description={
          <span>
            编译使用 <span className="mono">make image PROFILE=… PACKAGES="…" FILES="…" ROOTFS_PARTSIZE=…</span> 执行；同一会话编译中再次请求会返回 409，
            不会排队也不会取消正在进行的编译。离开本页面不影响编译继续进行。
          </span>
        }
      />

      {actionError && (
        <Alert
          type="error"
          showIcon
          closable
          onClose={() => setActionError('')}
          style={{ marginBottom: 14 }}
          message={actionError}
        />
      )}

      <Card
        size="small"
        style={{ marginBottom: 14 }}
        title={
          <Space wrap>
            <span>编译</span>
            {state === 'running' && (
              <Tag color="processing" icon={<Spin size="small" />}>
                编译中
              </Tag>
            )}
            {state === 'success' && <Tag color="success">编译成功</Tag>}
            {state === 'failed' && <Tag color="error">编译失败</Tag>}
            {state === 'idle' && <Tag>尚未编译</Tag>}
          </Space>
        }
        extra={
          <Space wrap>
            <Button icon={<ReloadOutlined />} onClick={() => sid && reloadBuildLog(sid)} disabled={!logLines.length && !running && state === 'idle'}>
              刷新日志
            </Button>
            <Tooltip title={running ? '已有编译任务正在进行中（不会排队）' : ''}>
              <Button
                type="primary"
                size="large"
                icon={<PlayCircleOutlined />}
                loading={starting || (running && !build?.endedAt)}
                disabled={!canBuild || running}
                onClick={startBuild}
              >
                {running ? '编译中…' : state === 'idle' ? '开始编译' : '重新编译'}
              </Button>
            </Tooltip>
          </Space>
        }
      >
        {running && (
          <Alert
            type="info"
            showIcon
            style={{ marginBottom: 10 }}
            message={`正在编译（开始于 ${formatTime(build?.startedAt)}）… 编译过程可能需要数分钟，日志实时输出如下。`}
          />
        )}
        {state === 'success' && (
          <Alert
            type="success"
            showIcon
            style={{ marginBottom: 10 }}
            message={`编译成功，耗时 ${formatDuration(build?.durationMs)}（开始 ${formatTime(build?.startedAt)}，结束 ${formatTime(build?.endedAt)}）`}
            description={
              <span>
                已复制 {build?.copied?.length || 0} 个产物到 <span className="mono">{imagesDir}</span>：
                <span className="mono">{build?.copied?.join('、') || '-'}</span>
              </span>
            }
          />
        )}
        {state === 'failed' && (
          <Alert
            type="error"
            showIcon
            style={{ marginBottom: 10 }}
            message={`编译失败（退出码 ${build?.exitCode ?? '?'}，耗时 ${formatDuration(build?.durationMs)}）`}
            description="请查看下方日志定位失败原因。修改软件选择或配置后可重新编译。"
          />
        )}
        <LogViewer lines={logLines} running={running || starting} />
        <div className="hint" style={{ marginTop: 6 }}>
          当前显示 {logLines.length} 行日志{logLines.length > MAX_RENDER_LINES ? `（仅渲染最后 ${MAX_RENDER_LINES} 行）` : ''}
          {build?.logFile ? (
            <>
              {' '}
              · 完整日志文件：<span className="mono">{build.logFile}</span>
            </>
          ) : null}
        </div>
      </Card>

      <Card
        size="small"
        title={
          <Space>
            <span>固件产物</span>
            <Tag>{images.length}</Tag>
          </Space>
        }
        extra={
          <Space>
            <Button icon={<ReloadOutlined />} onClick={loadImages} loading={imagesLoading}>
              刷新
            </Button>
            <Popconfirm
              title={`清空 ${imagesDir}？`}
              description="将删除该目录下的全部文件（包括历史产物），此操作不可撤销。"
              okText="清空"
              cancelText="取消"
              okButtonProps={{ danger: true }}
              onConfirm={cleanImages}
            >
              <Button danger icon={<ClearOutlined />} loading={cleaning} disabled={!images.length}>
                清理产物目录
              </Button>
            </Popconfirm>
          </Space>
        }
      >
        {imagesError && <Alert type="error" showIcon message={imagesError} style={{ marginBottom: 10 }} />}
        {imagesLoading && !images.length ? (
          <div style={{ padding: 24, textAlign: 'center' }}>
            <Spin />
          </div>
        ) : !images.length ? (
          <div className="hint" style={{ padding: '8px 0' }}>
            <span className="mono">{imagesDir}</span> 中暂无文件。编译成功后的固件与校验文件会自动复制到这里。
          </div>
        ) : (
          <div className="image-list">
            {images.map((f) => (
              <div className="image-row" key={f.name}>
                <div style={{ minWidth: 0 }}>
                  <a className="image-name mono" href={api.downloadUrl(f.name)} title={`点击下载 ${f.name}`}>
                    <CloudDownloadOutlined /> {f.name}
                  </a>
                  <div className="muted small">
                    {formatBytes(f.size)} · {formatTime(f.modTime)}
                  </div>
                </div>
                <Space>
                  <Button type="primary" size="small" icon={<DownOutlined />} href={api.downloadUrl(f.name)}>
                    下载
                  </Button>
                </Space>
              </div>
            ))}
          </div>
        )}
        <div className="hint" style={{ marginTop: 8 }}>
          文件保存在 <span className="mono">{imagesDir}</span>，本工具只新增或覆盖同名文件，不会自动删除历史产物（可通过「清理产物目录」手动清空）。
        </div>
      </Card>

      <div className="step-footer">
        <Button icon={<ArrowLeftOutlined />} onClick={onBack}>
          上一步
        </Button>
      </div>
    </div>
  )
}

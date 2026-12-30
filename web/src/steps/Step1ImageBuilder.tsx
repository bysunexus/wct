import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Alert, App as AntdApp, Button, Card, Col, Descriptions, Divider, Modal, Progress, Row, Segmented, Select, Space, Tag, Input } from 'antd'
import { ArrowRightOutlined, CloudDownloadOutlined, SearchOutlined } from '@ant-design/icons'
import { api, errorText } from '../api/client'
import type { ModelItem, ProfileDetail, SourceItem, VersionInfo, VersionsResponse } from '../api/types'
import { useWizard } from '../state/WizardContext'
import { CodeBlock, formatBytes, VirtualList } from '../components/common'

interface Props {
  onNext: () => void
}

const PHASE_TEXT: Record<string, string> = {
  download: '正在下载 ImageBuilder 压缩包…',
  verify: '校验压缩包大小与 SHA256、计算 CRC32…',
  extract: '正在解压到工作目录（去掉压缩包顶层目录）…',
  info: '正在执行 make info，收集预装软件列表…',
}

export default function Step1ImageBuilder({ onNext }: Props) {
  const { message, modal } = AntdApp.useApp()
  const { meta, session, prepare, applySession, clearSession, setPrepare } = useWizard()

  const [sources, setSources] = useState<SourceItem[]>([])
  const [source, setSource] = useState('')
  const [versionsData, setVersionsData] = useState<VersionsResponse | null>(null)
  const [version, setVersion] = useState('')
  const [versionsLoading, setVersionsLoading] = useState(false)
  const [models, setModels] = useState<ModelItem[]>([])
  const [modelsLoading, setModelsLoading] = useState(false)
  const [query, setQuery] = useState('')
  const [picked, setPicked] = useState<ModelItem | null>(null)
  const [detail, setDetail] = useState<ProfileDetail | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)
  const [error, setError] = useState('')
  const [creating, setCreating] = useState(false)
  const detailCache = useRef<Map<string, ProfileDetail>>(new Map())
  const modelsReq = useRef(0)

  // 1) 发行版列表
  useEffect(() => {
    let alive = true
    api
      .sources()
      .then((r) => {
        if (!alive) return
        const list = r.sources || []
        setSources(list)
        if (list.length) {
          // 默认选择 OpenWrt；若列表中没有则退回第一项
          const def = list.find((s) => s.id === 'openwrt') || list[0]
          setSource((cur) => cur || def.id)
        }
      })
      .catch((e) => alive && setError(errorText(e)))
    return () => {
      alive = false
    }
  }, [])

  // 2) 版本列表
  useEffect(() => {
    if (!source) return
    let alive = true
    setVersionsLoading(true)
    setVersionsData(null)
    setVersion('')
    api
      .versions(source)
      .then((r) => {
        if (!alive) return
        setVersionsData(r)
        // 默认选中最新稳定版；若列表为空则选 snapshot（若有）
        const def = r.versions.find((v) => v.version === r.latest) || r.versions.find((v) => !v.snapshot) || r.versions[0]
        setVersion(def ? def.version : '')
      })
      .catch((e) => alive && setError(errorText(e)))
      .finally(() => alive && setVersionsLoading(false))
    return () => {
      alive = false
    }
  }, [source])

  // 3) 型号列表
  useEffect(() => {
    if (!source || !version) return
    const rid = ++modelsReq.current
    setModelsLoading(true)
    setModels([])
    setPicked(null)
    setDetail(null)
    setQuery('')
    api
      .profiles(source, version)
      .then((r) => {
        if (rid !== modelsReq.current) return
        setModels(r.models || [])
      })
      .catch((e) => rid === modelsReq.current && setError(errorText(e)))
      .finally(() => rid === modelsReq.current && setModelsLoading(false))
  }, [source, version])

  // 4) 选中型号 → 详情
  const pickModel = useCallback(
    (m: ModelItem) => {
      setPicked(m)
      setDetail(null)
      const key = `${m.source}|${m.version}|${m.target}|${m.id}`
      const cached = detailCache.current.get(key)
      if (cached) {
        setDetail(cached)
        return
      }
      setDetailLoading(true)
      api
        .profile(m.source, m.version, m.target, m.id)
        .then((d) => {
          detailCache.current.set(key, d)
          setPicked((cur) => {
            if (cur && cur.target === m.target && cur.id === m.id) setDetail(d)
            return cur
          })
        })
        .catch((e) => {
          setError(errorText(e))
        })
        .finally(() => setDetailLoading(false))
    },
    [],
  )

  const filtered = useMemo(() => {
    const terms = query.trim().toLowerCase().split(/\s+/).filter(Boolean)
    if (!terms.length) return models
    return models.filter((m) => {
      const hay = `${m.title} ${m.vendor} ${m.model} ${m.target} ${m.id}`.toLowerCase()
      return terms.every((t) => hay.includes(t))
    })
  }, [models, query])

  const currentVersion: VersionInfo | undefined = versionsData?.versions.find((v) => v.version === version)
  const prepared = !!(session && !session.preparing && !session.prepareError)
  const preparedHere = !!(
    prepared &&
    session &&
    picked &&
    session.source === source &&
    session.version === version &&
    session.target === picked.target &&
    session.profile === picked.id
  )
  const host = useMemo(() => {
    const s = sources.find((x) => x.id === source)
    if (!s) return ''
    return s.baseUrl.replace(/^https?:\/\//, '')
  }, [sources, source])

  const busy = prepare.active && (creating || (session?.preparing ?? false))

  useEffect(() => {
    // 准备失败时给出持久错误提示
    if (prepare.error) setError('')
  }, [prepare.error])

  async function startDownload() {
    if (!picked) return message.warning('请先在列表中选择一个型号')
    setError('')
    setCreating(true)
    detailCache.current.clear()
    setPrepare({ active: true, phase: '', percent: 0, received: 0, total: 0, error: '', errorCode: '' })
    try {
      const resp = await api.createSession({ source, version, target: picked.target, profile: picked.id })
      applySession(resp.session, { resetPrepare: true })
      if (resp.reset) {
        modal.confirm({
          title: '该型号的工作目录已存在',
          content: (
            <div className="small">
              同一发行版、版本、型号的工作目录此前已经下载解压过。继续将复用该目录并
              <b>重置 WCT 托管的配置</b>（软件源、已选软件、配置、配置包都会回到初始状态），
              但不会再重新下载 ImageBuilder。可在下方查看准备进度。
            </div>
          ),
          okText: '知道了',
          cancelButtonProps: { style: { display: 'none' } },
        })
      }
    } catch (e) {
      setError(errorText(e))
    } finally {
      setCreating(false)
    }
  }

  const btnLabel = preparedHere ? '已下载并解压' : '下载并解压 ImageBuilder'
  const p = prepare

  return (
    <div>
      {error && <Alert type="error" showIcon closable onClose={() => setError('')} style={{ marginBottom: 14 }} message="操作失败" description={error} />}

      <Row gutter={16}>
        <Col xs={24} lg={9}>
          <Card size="small" title="1. 选择发行版与版本">
            <div className="field-label">发行版</div>
            <Segmented
              block
              value={source || undefined}
              onChange={(v) => setSource(String(v))}
              options={sources.map((s) => ({ label: s.name, value: s.id }))}
            />
            <div className="field-label" style={{ marginTop: 16 }}>
              版本（24.10 / 25.12 正式版与 snapshot，不含 23.05）
            </div>
            <Select
              style={{ width: '100%' }}
              loading={versionsLoading}
              value={version || undefined}
              placeholder={versionsLoading ? '加载中…' : '请选择版本'}
              onChange={(v) => setVersion(v)}
              options={(versionsData?.versions || []).map((v) => ({
                value: v.version,
                label: (
                  <Space size={4} wrap>
                    <span>{v.version}</span>
                    {v.version === versionsData?.latest && <Tag color="green">最新稳定版</Tag>}
                    {v.version === versionsData?.oldstable && <Tag color="gold">旧稳定版</Tag>}
                    {v.snapshot && <Tag color="purple">快照版 snapshot</Tag>}
                    <Tag>{v.packageManager === 'apk' ? 'apk' : 'opkg'}</Tag>
                  </Space>
                ),
              }))}
            />
            <div className="hint" style={{ marginTop: 12 }}>
              版本数据来自 <span className="mono">{host}/.versions.json</span>。
              {currentVersion && (
                <>
                  {' '}当前代际：<b>{currentVersion.generation}</b>，包管理器 <b>{currentVersion.packageManager === 'apk' ? 'apk' : 'opkg'}</b>。
                  {currentVersion.snapshot && ' snapshot 为滚动更新版本，ImageBuilder 每次下载的文件内容可能不同。'}
                </>
              )}
            </div>
            <Divider style={{ margin: '14px 0' }} />
            <div className="field-label">当前将下载的 ImageBuilder</div>
            <div className="mono small break">{detail ? detail.imageBuilder : '请选择型号后显示'}</div>
          </Card>
        </Col>

        <Col xs={24} lg={15}>
          <Card
            size="small"
            title={
              <>
                2. 选择型号{' '}
                <span className="muted">
                  （{modelsLoading ? '加载中…' : `${models.length} 个型号`}，来自 .overview.json + profiles.json）
                </span>
              </>
            }
            extra={<span className="muted small">已选：{picked ? picked.title : '未选择'}</span>}
          >
            <Row gutter={12}>
              <Col xs={24} md={13}>
                <Input
                  allowClear
                  prefix={<SearchOutlined />}
                  placeholder="搜索厂商、型号、target 或 profile id"
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                />
                <div className="hint" style={{ margin: '6px 0' }}>
                  匹配到 {filtered.length} 个型号，点击选中
                </div>
                <VirtualList
                  key={`${source}-${version}`}
                  items={filtered}
                  height={400}
                  itemHeight={60}
                  emptyText={modelsLoading ? '正在加载型号列表…' : '没有匹配的型号'}
                  getKey={(m) => `${m.target}/${m.id}`}
                  renderItem={(m) => (
                    <div
                      className={`model-row ${picked && picked.target === m.target && picked.id === m.id ? 'active' : ''}`}
                      onClick={() => pickModel(m)}
                    >
                      <div className="model-title">
                        {m.vendor} <span className="muted">{m.model}</span>
                      </div>
                      <div className="model-sub">
                        <Tag className="tiny-tag">{m.target}</Tag>
                        <span className="mono small">{m.id}</span>
                      </div>
                    </div>
                  )}
                />
              </Col>
              <Col xs={24} md={11}>
                {!picked ? (
                  <div className="detail-empty">
                    <div className="hint">在左侧列表中选择一个型号查看详情</div>
                  </div>
                ) : (
                  <div className="detail-pane">
                    <div className="detail-title">{picked.title}</div>
                    {detailLoading || !detail ? (
                      <div className="hint">正在加载型号详情…</div>
                    ) : (
                      <>
                        <Descriptions
                          size="small"
                          column={1}
                          bordered
                          items={[
                            { key: 't', label: 'target', children: <span className="mono">{detail.target}</span> },
                            { key: 'p', label: 'profile id', children: <span className="mono">{detail.id}</span> },
                            { key: 'a', label: '架构（arch）', children: <span className="mono">{detail.arch}</span> },
                            {
                              key: 'd',
                              label: '默认包',
                              children: `${(detail.defaultPackages || []).length} 个`,
                            },
                          ]}
                        />
                        <div className="field-label" style={{ marginTop: 10 }}>
                          设备包（profile packages）
                        </div>
                        <div className="tag-wrap">
                          {((detail.devicePackages || []).length ? detail.devicePackages : []).map((x) => (
                            <Tag key={x} className="tiny-tag">
                              {x}
                            </Tag>
                          ))}
                          {!(detail.devicePackages || []).length && <span className="hint">无</span>}
                        </div>
                      </>
                    )}
                  </div>
                )}
              </Col>
            </Row>
          </Card>
        </Col>
      </Row>

      <Card size="small" style={{ marginTop: 16 }} title="3. 下载并解压 ImageBuilder">
        <Row gutter={16} align="middle">
          <Col xs={24} md={15}>
            <Space wrap>
              <Button
                type="primary"
                icon={<CloudDownloadOutlined />}
                loading={busy}
                disabled={!picked || !version || preparedHere || busy}
                onClick={startDownload}
              >
                {btnLabel}
              </Button>
              <span className="muted small">
                工作根目录固定为 <span className="mono">{meta?.rootDir || '/bwrtbuilder'}</span>，目录名 ={' '}
                <span className="mono">{'{发行版}-{版本号}-{型号}-{CRC32}'}</span>
              </span>
              {session && !busy && (
                <Button size="small" onClick={clearSession} disabled={busy}>
                  重置会话（回到初始状态）
                </Button>
              )}
            </Space>

            {(prepare.active || (creating && !prepare.active)) && (
              <div style={{ marginTop: 14 }}>
                <Progress percent={p.percent || 0} status="active" />
                <div className="hint">
                  {PHASE_TEXT[p.phase] || '正在创建会话并准备 ImageBuilder…'}
                  {p.phase === 'download' && p.total > 0 && `（${formatBytes(p.received)} / ${formatBytes(p.total)}）`}
                </div>
              </div>
            )}

            {prepare.error && (
              <Alert
                style={{ marginTop: 14 }}
                type="error"
                showIcon
                message={`准备 ImageBuilder 失败${prepare.errorCode ? `（${prepare.errorCode}）` : ''}`}
                description={prepare.error}
              />
            )}

            {prepared && session && (
              <Alert
                style={{ marginTop: 14 }}
                type={preparedHere ? 'success' : 'info'}
                showIcon
                message={
                  <span>
                    工作目录：<span className="mono">{session.workDir}</span>
                    {!preparedHere && <span className="muted">（当前选择与已准备工作目录的型号不一致，可继续使用下方「下一步」）</span>}
                  </span>
                }
                description={
                  <div className="small">
                    <div>
                      压缩包 CRC32：<span className="mono">{session.crc32 || '-'}</span>，架构：<span className="mono">{session.arch}</span>
                      {session.revision ? (
                        <>
                          ，revision：<span className="mono">{session.revision}</span>
                        </>
                      ) : null}
                    </div>
                    <div>
                      make info：Default Packages {(session.defaultPackages || []).length} 个，profile 设备包{' '}
                      {(session.profilePackages || []).length} 个，预装合计 {(session.preinstalled || []).length} 个
                    </div>
                    <div>同一型号再次下载会复用该目录并重置 WCT 托管内容（软件源、已选软件、配置、配置包），不会重复下载 ImageBuilder。</div>
                    <pre className="code-box" style={{ marginTop: 8, marginBottom: 0 }}>
                      {`预装软件：${(session.preinstalled || []).join(' ')}`}
                    </pre>
                  </div>
                }
              />
            )}
          </Col>
          <Col xs={24} md={9}>
            <div className="hint">
              下载完成后依次：校验 SHA256 → 计算 CRC32（作为工作目录名后缀）→ 解压（去掉顶层目录）→ 生成 baseline 快照 → 执行{' '}
              <span className="mono">make info</span> 获取预装软件列表。
            </div>
          </Col>
        </Row>
      </Card>

      <div className="step-footer">
        <span />
        <Button type="primary" size="large" disabled={!prepared} onClick={onNext}>
          下一步：添加自定义软件源 <ArrowRightOutlined />
        </Button>
      </div>
    </div>
  )
}

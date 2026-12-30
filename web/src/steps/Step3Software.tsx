import React, { useEffect, useMemo, useState } from 'react'
import { Alert, App as AntdApp, Button, Card, Col, Empty, Input, Popconfirm, Row, Space, Spin, Tag, Tooltip, Upload } from 'antd'
import {
  ArrowLeftOutlined,
  ArrowRightOutlined,
  DeleteOutlined,
  InboxOutlined,
  SearchOutlined,
  ThunderboltOutlined,
  UploadOutlined,
} from '@ant-design/icons'
import { api, errorText } from '../api/client'
import type { CatalogEntry, SoftwareView } from '../api/types'
import { useWizard } from '../state/WizardContext'
import { VirtualList, formatBytes } from '../components/common'

interface Props {
  onBack: () => void
  onNext: () => void
}

const TYPE_COLORS: Record<string, string> = {
  必备: 'red',
  推荐: 'blue',
  翻墙: 'purple',
  网络: 'cyan',
  工具: 'geekblue',
  下载: 'green',
  媒体: 'magenta',
  存储: 'gold',
  主题: 'volcano',
  其他: 'default',
}

function genLabel(gen: string) {
  return gen === '24.10' ? 'ipk' : 'apk'
}

export default function Step3Software({ onBack, onNext }: Props) {
  const { message } = AntdApp.useApp()
  const { session, refreshSession } = useWizard()
  const sid = session?.id || ''
  const gen = session?.generation || ''

  const [catalog, setCatalog] = useState<CatalogEntry[]>([])
  const [catalogLoading, setCatalogLoading] = useState(true)
  const [catalogError, setCatalogError] = useState('')
  const [view, setView] = useState<SoftwareView | null>(null)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [uploading, setUploading] = useState(false)
  const [query, setQuery] = useState('')
  const [selectedType, setSelectedType] = useState('')
  const [commonPackages, setCommonPackages] = useState<string[]>([])
  const [error, setError] = useState('')

  useEffect(() => {
    let alive = true
    if (!sid) return
    setSelectedType('')
    setLoading(true)
    api
      .getSoftware(sid)
      .then((v) => alive && setView(v))
      .catch((e) => alive && setError(errorText(e)))
      .finally(() => alive && setLoading(false))
    api
      .availableSoftware(sid)
      .then((c) => alive && setCatalog(c.packages || []))
      .catch((e) => alive && setCatalogError(errorText(e)))
      .finally(() => alive && setCatalogLoading(false))
    api
      .commonPackages()
      .then((r) => alive && setCommonPackages(r.packages || []))
      .catch(() => alive && setCommonPackages([]))
    return () => {
      alive = false
    }
  }, [sid])

  const preinstalled = useMemo(() => view?.preinstalled || [], [view])
  const added = useMemo(() => view?.added || [], [view])
  const removed = useMemo(() => view?.removed || [], [view])
  const custom = useMemo(() => view?.custom || [], [view])

  const preSet = useMemo(() => new Set(preinstalled), [preinstalled])
  const addSet = useMemo(() => new Set(added), [added])
  const remSet = useMemo(() => new Set(removed), [removed])

  const TYPE_ORDER = useMemo(() => ['必备', '推荐', '翻墙', '网络', '工具', '下载', '媒体', '存储', '主题', '其他'], [])

  const typeOptions = useMemo(() => {
    const counts = new Map<string, number>()
    for (const e of catalog) {
      if (e.type) counts.set(e.type, (counts.get(e.type) || 0) + 1)
    }
    const names = Array.from(counts.keys())
    names.sort((a, b) => {
      const ia = TYPE_ORDER.indexOf(a)
      const ib = TYPE_ORDER.indexOf(b)
      if (ia !== -1 || ib !== -1) {
        if (ia === -1) return 1
        if (ib === -1) return -1
        return ia - ib
      }
      return a.localeCompare(b, 'zh-Hans-CN')
    })
    return names.map((name) => ({ name, count: counts.get(name) || 0 }))
  }, [catalog, TYPE_ORDER])

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    return catalog.filter((e) => {
      if (selectedType && e.type !== selectedType) return false
      if (!q) return true
      return (
        e.name.toLowerCase().includes(q) ||
        (e.description || '').toLowerCase().includes(q) ||
        (e.type || '').toLowerCase().includes(q)
      )
    })
  }, [catalog, query, selectedType])

  async function save(nextAdded: string[], nextRemoved: string[]): Promise<boolean> {
    if (!sid || saving) return false
    setSaving(true)
    setError('')
    try {
      const v = await api.putSoftware(sid, { added: nextAdded, removed: nextRemoved })
      setView(v)
      refreshSession()
      return true
    } catch (e) {
      setError(errorText(e))
      message.error('保存软件选择失败')
      return false
    } finally {
      setSaving(false)
    }
  }

  async function handleAddCommon() {
    if (!sid || saving) return
    if (catalogError) {
      message.error('可选软件列表加载失败，无法添加常用软件')
      return
    }
    if (catalogLoading) {
      message.info('可选软件列表仍在加载，请稍候')
      return
    }
    if (!commonPackages.length) {
      message.info('常用软件列表为空')
      return
    }
    const catSet = new Set(catalog.map((e) => e.name))
    const toAdd: string[] = []
    const pending = new Set<string>()
    let ignoredPre = 0
    let ignoredMissing = 0
    let existed = 0
    for (const pkg of commonPackages) {
      // 预装软件（无论是否已剔除）一律忽略
      if (preSet.has(pkg)) {
        ignoredPre++
        continue
      }
      // 当前软件源的可选软件列表中不存在的也忽略
      if (!catSet.has(pkg)) {
        ignoredMissing++
        continue
      }
      if (addSet.has(pkg) || pending.has(pkg)) {
        existed++
        continue
      }
      pending.add(pkg)
      toAdd.push(pkg)
    }
    if (!toAdd.length) {
      message.info(
        `没有需要添加的常用软件（已预装 ${ignoredPre} 个，不在当前软件源中 ${ignoredMissing} 个，已在已选列表中 ${existed} 个）`,
      )
      return
    }
    const ok = await save([...added, ...toAdd], removed)
    if (ok) {
      const skipped = ignoredPre + ignoredMissing + existed
      message.success(
        `已添加 ${toAdd.length} 个常用软件` + (skipped ? `，忽略 ${skipped} 个（已预装 ${ignoredPre}，不在软件源中 ${ignoredMissing}，已选 ${existed}）` : ''),
      )
    }
  }

  function togglePreinstalled(pkg: string) {
    if (remSet.has(pkg)) {
      save(added, removed.filter((p) => p !== pkg))
    } else {
      save(
        added.filter((p) => p !== pkg),
        [...removed, pkg],
      )
    }
  }

  function removeAdded(pkg: string) {
    save(
      added.filter((p) => p !== pkg),
      removed,
    )
  }

  function toggleCatalog(e: CatalogEntry) {
    if (preSet.has(e.name)) {
      togglePreinstalled(e.name)
    } else if (addSet.has(e.name)) {
      removeAdded(e.name)
    } else {
      save([...added, e.name], removed)
    }
  }

  async function handleUpload(file: File) {
    if (!sid) return
    const lower = file.name.toLowerCase()
    const want = gen === '24.10' ? '.ipk' : '.apk'
    if (!lower.endsWith(want)) {
      message.error(`当前固件为 ${gen}，自定义软件包仅支持 ${want} 格式`)
      return
    }
    setUploading(true)
    setError('')
    try {
      const res = await api.uploadPackage(sid, file)
      setView(res.software)
      refreshSession()
      message.success(`已上传 ${res.package.package}（${res.package.fileName}）`)
    } catch (e) {
      setError(errorText(e))
      message.error('上传软件包失败')
    } finally {
      setUploading(false)
    }
  }

  async function handleDelete(pkg: string) {
    if (!sid) return
    setError('')
    try {
      const res = await api.deletePackage(sid, pkg)
      setView(res.software)
      refreshSession()
      message.success(`已删除自定义软件包 ${pkg}`)
    } catch (e) {
      setError(errorText(e))
      message.error('删除软件包失败')
    }
  }

  if (!session) {
    return <Alert type="warning" showIcon message="请先完成第一步：选择并下载 ImageBuilder" />
  }

  const totalSelected = preinstalled.length - removed.length + added.length + custom.length

  return (
    <Spin spinning={loading}>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 14 }}
        message={
          <span>
            固件 <b>{session.version}</b>（{gen}）只能安装 <b>{genLabel(gen)}</b> 格式的软件包；已选软件会写入编译参数{' '}
            <span className="mono">PACKAGES</span>。
          </span>
        }
        description={
          <span>
            预装软件（来自 <span className="mono">make info</span>，共 {preinstalled.length} 个）点击标签即可加 ❌ 剔除，编译时以{' '}
            <span className="mono">-包名</span> 排除；自行添加的软件点击标签即移除；上传的自定义包保存在工作目录{' '}
            <span className="mono">packages/</span> 下并在编译时自动安装。
          </span>
        }
      />

      {error && <Alert type="error" showIcon closable onClose={() => setError('')} style={{ marginBottom: 14 }} message={error} />}

      <Row gutter={14}>
        <Col xs={24} lg={10}>
          <Card
            size="small"
            title={
              <Space>
                <span>已选软件</span>
                <Tag color="blue">{totalSelected}</Tag>
              </Space>
            }
            extra={
              <Space size={8}>
                <span className="hint">点击标签切换选中状态</span>
                <Tooltip
                  title={
                    commonPackages.length
                      ? `将 data/common_packages 中的 ${commonPackages.length} 个常用软件加入已选列表；已预装或当前软件源中不存在的软件会自动忽略`
                      : 'data/common_packages 中暂无常用软件'
                  }
                >
                  <Button
                    size="small"
                    icon={<ThunderboltOutlined />}
                    loading={saving}
                    disabled={catalogLoading || !!catalogError}
                    onClick={handleAddCommon}
                  >
                    一键添加常用软件
                  </Button>
                </Tooltip>
              </Space>
            }
            style={{ marginBottom: 14 }}
          >
            {!preinstalled.length ? (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无预装软件列表" />
            ) : (
              <>
                <div className="field-label">
                  预装软件（{preinstalled.length} 个，点击剔除/恢复）
                </div>
                <div className="tag-wrap">
                  {preinstalled.map((p) => {
                    const isRemoved = remSet.has(p)
                    return (
                      <Tag
                        key={p}
                        color={isRemoved ? 'default' : 'green'}
                        className={`pkg-tag preset ${isRemoved ? 'removed' : ''}`}
                        onClick={() => !saving && togglePreinstalled(p)}
                      >
                        {p}
                        {isRemoved ? ' ❌' : ''}
                      </Tag>
                    )
                  })}
                </div>
              </>
            )}

            <div className="field-label" style={{ marginTop: 14 }}>
              已添加软件（{added.length} 个，点击移除）
            </div>
            {added.length ? (
              <div className="tag-wrap">
                {added.map((p) => (
                  <Tag
                    key={p}
                    color="blue"
                    className="pkg-tag added"
                    closable
                    onClose={(e) => {
                      e.preventDefault()
                      if (!saving) removeAdded(p)
                    }}
                  >
                    {p}
                  </Tag>
                ))}
              </div>
            ) : (
              <div className="hint">尚未从可选软件中添加任何软件。</div>
            )}

            <div className="field-label" style={{ marginTop: 14 }}>
              自定义软件包（{custom.length} 个）
            </div>
            {custom.length ? (
              <div className="tag-wrap">
                {custom.map((c) => (
                  <Tag
                    key={c.package}
                    color="orange"
                    className="pkg-tag"
                    closable
                    onClose={(e) => {
                      e.preventDefault()
                      handleDelete(c.package)
                    }}
                  >
                    {c.package}
                  </Tag>
                ))}
              </div>
            ) : (
              <div className="hint">尚未上传自定义软件包。</div>
            )}
          </Card>

          <Card size="small" title={`自定义软件包上传（${genLabel(gen)}）`}>
            <Upload.Dragger
              accept={gen === '24.10' ? '.ipk' : '.apk'}
              multiple
              showUploadList={false}
              disabled={uploading}
              beforeUpload={(file) => {
                handleUpload(file as File)
                return false
              }}
            >
              <p className="ant-upload-drag-icon">
                <InboxOutlined />
              </p>
              <p className="ant-upload-text">点击或拖拽 {genLabel(gen)} 文件到此处上传</p>
              <p className="ant-upload-hint">仅支持当前固件代际对应的 {genLabel(gen)} 格式，可一次选择多个文件</p>
            </Upload.Dragger>
            {uploading && (
              <div style={{ marginTop: 8 }}>
                <Spin size="small" /> <span className="hint">正在上传并解析软件包…</span>
              </div>
            )}
            {custom.length > 0 && (
              <table className="custom-pkg-table" style={{ width: '100%', marginTop: 10 }}>
                <tbody>
                  {custom.map((c) => (
                    <tr key={c.package}>
                      <td className="mono">{c.package}</td>
                      <td className="muted small">{c.fileName}</td>
                      <td className="muted small" style={{ whiteSpace: 'nowrap' }}>
                        {formatBytes(c.size)}
                      </td>
                      <td style={{ width: 40 }}>
                        <Popconfirm
                          title={`删除自定义软件包 ${c.package}？`}
                          description="将同时删除 packages 下的文件并从编译参数中移除。"
                          okText="删除"
                          cancelText="取消"
                          okButtonProps={{ danger: true }}
                          onConfirm={() => handleDelete(c.package)}
                        >
                          <Button type="text" danger size="small" icon={<DeleteOutlined />} />
                        </Popconfirm>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Card>
        </Col>

        <Col xs={24} lg={14}>
          <Card
            size="small"
            title={
              <Space>
                <span>可选软件</span>
                <Tag>
                  {filtered.length}
                  {filtered.length !== catalog.length ? ` / ${catalog.length}` : ''}
                </Tag>
              </Space>
            }
            extra={<span className="hint">点击条目添加 / 取消</span>}
          >
            <Input
              allowClear
              size="large"
              prefix={<SearchOutlined />}
              placeholder="搜索名称、描述或分类关键词（如：passwall、ddns）"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              style={{ marginBottom: 10 }}
            />
            {typeOptions.length > 0 && (
              <div className="type-filter-row" aria-label="按分类筛选">
                <span className="hint type-filter-label">分类</span>
                <Tag
                  color={selectedType === '' ? 'blue' : undefined}
                  className={`type-filter-tag ${selectedType === '' ? 'active' : ''}`}
                  onClick={() => setSelectedType('')}
                >
                  全部 {catalog.length}
                </Tag>
                {typeOptions.map((t) => {
                  const active = selectedType === t.name
                  return (
                    <Tag
                      key={t.name}
                      color={active ? TYPE_COLORS[t.name] || 'blue' : undefined}
                      className={`type-filter-tag ${active ? 'active' : ''}`}
                      onClick={() => setSelectedType(active ? '' : t.name)}
                    >
                      {t.name} {t.count}
                    </Tag>
                  )
                })}
              </div>
            )}
            {catalogError ? (
              <Alert type="error" showIcon message={`加载软件源软件列表失败：${catalogError}`} />
            ) : (
              <Spin spinning={catalogLoading} tip="正在从软件源获取软件列表…">
                <VirtualList
                  items={filtered}
                  itemHeight={68}
                  height={560}
                  emptyText={
                    query ? '没有匹配的软件' : selectedType ? '该分类下没有匹配的软件' : '软件源中暂无可用软件'
                  }
                  getKey={(e) => e.name}
                  renderItem={(e) => {
                    const isPre = preSet.has(e.name)
                    const isRemoved = remSet.has(e.name)
                    const isAdded = addSet.has(e.name)
                    const selected = (isPre && !isRemoved) || (!isPre && isAdded)
                    const cls = `cat-row ${isPre ? 'preset' : ''} ${isRemoved ? 'removed' : ''} ${isAdded ? 'added' : ''} ${e.description ? '' : 'no-desc'}`
                    return (
                      <div
                        className={cls}
                        style={{ cursor: saving ? 'progress' : 'pointer' }}
                        onClick={() => !saving && toggleCatalog(e)}
                        title={isPre ? '已预装：点击剔除或恢复' : isAdded ? '已添加：点击移除' : '点击添加到已选软件'}
                      >
                        <div className="cat-head">
                          <span className="cat-name mono">{e.name}</span>
                          <Space size={4}>
                            {e.type && <Tag color={TYPE_COLORS[e.type] || 'default'}>{e.type}</Tag>}
                            {isPre && <Tag color={isRemoved ? 'default' : 'green'}>{isRemoved ? '预装·已剔除' : '预装'}</Tag>}
                            {!isPre && isAdded && <Tag color="blue">已添加</Tag>}
                            {selected && !isPre && <span className="cat-state">✓</span>}
                            {isRemoved && <span className="cat-state">❌</span>}
                          </Space>
                        </div>
                        {e.description && (
                          <Tooltip title={e.description} placement="bottom">
                            <div className="cat-desc">{e.description}</div>
                          </Tooltip>
                        )}
                      </div>
                    )
                  }}
                />
              </Spin>
            )}
          </Card>
        </Col>
      </Row>

      <Card size="small" style={{ marginTop: 14 }}>
        <div className="field-label">当前编译参数 PACKAGES</div>
        <div className="mono small break" style={{ wordBreak: 'break-all' }}>
          {view?.packagesParam || '（空）'}
        </div>
        <div className="hint" style={{ marginTop: 6 }}>
          剔除项以 <span className="mono">-包名</span> 表示；自定义包后附 <span className="mono">/tmp/custom-pkgs/包文件名</span> 直接从 packages/ 安装。每次切换都会立即保存。
        </div>
      </Card>

      <div className="step-footer">
        <Button icon={<ArrowLeftOutlined />} onClick={onBack}>
          上一步
        </Button>
        <Button type="primary" size="large" onClick={onNext} loading={saving}>
          下一步：配置固件 <ArrowRightOutlined />
        </Button>
      </div>
    </Spin>
  )
}

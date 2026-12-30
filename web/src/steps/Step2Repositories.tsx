import React, { useMemo, useRef, useState } from 'react'
import { Alert, App as AntdApp, Button, Card, Checkbox, Col, Input, Radio, Row, Select, Space, Tag } from 'antd'
import { ArrowLeftOutlined, ArrowRightOutlined, DeleteOutlined, PlusOutlined, UploadOutlined } from '@ant-design/icons'
import { api, ApiError, errorText } from '../api/client'
import type { CustomSource, RepositoriesResult } from '../api/types'
import { useWizard } from '../state/WizardContext'
import { CodeBlock } from '../components/common'

interface Props {
  onBack: () => void
  onNext: () => void
}

interface PresetMeta {
  id: string
  label: string
  desc: string
  line2512: string
  line2410: string
  key2512: string
  key2410: string
  keyName2512: string
}

const PRESET_ORDER = ['dllkids', 'eamonxg']
const PRESETS: PresetMeta[] = [
  {
    id: 'dllkids',
    label: 'dllkids 软件源',
    desc: 'dllkids 维护的 OpenWrt 软件源（25.12 使用 apk 源，24.10 使用 opkg 源）。',
    line2512: 'https://down.dllkids.xyz/openwrt-feed/25.12/{arch}/packages.adb',
    line2410: 'src/gz dllkids_feed https://down.dllkids.xyz/openwrt-feed/24.10/{arch}/Packages.gz',
    key2512: 'https://down.dllkids.xyz/openwrt-feed/keys/dllkids-feed.pub.pem',
    key2410: 'https://down.dllkids.xyz/openwrt-feed/keys/dllkids-feed.pub',
    keyName2512: 'dllkids-feed.pub.pem',
  },
  {
    id: 'eamonxg',
    label: 'eamonxg 软件源',
    desc: 'eamonxg 维护的 OpenWrt 软件源（snapshots apk / opkg）。',
    line2512: 'https://openwrt.eamonxg.fun/snapshots/apk/packages.adb',
    line2410: 'src/gz eamonxg https://openwrt.eamonxg.fun/snapshots/opkg',
    key2512: 'https://openwrt.eamonxg.fun/eamonxg.pem',
    key2410: 'https://openwrt.eamonxg.fun/eamonxg.pub',
    keyName2512: 'eamonxg.pem',
  },
]

interface CustomRow extends CustomSource {
  id: number
}

function presetView(p: PresetMeta, gen: string, arch: string) {
  if (gen === '24.10') {
    return { line: p.line2410.replace('{arch}', arch), keyUrl: p.key2410, keyFile: '' }
  }
  return { line: p.line2512.replace('{arch}', arch), keyUrl: p.key2512, keyFile: p.keyName2512 }
}

export default function Step2Repositories({ onBack, onNext }: Props) {
  const { message } = AntdApp.useApp()
  const { session, meta, refreshSession } = useWizard()
  const gen = session?.generation || ''
  const arch = session?.arch || ''
  const repoFile = session?.repositoryFile || (gen === '24.10' ? 'repositories.conf' : 'repositories')
  const maxCustom = meta?.limits?.maxCustomSources ?? 20

  const [presets, setPresets] = useState<string[]>(() => (session?.repositories?.presets || []).slice())
  const [custom, setCustom] = useState<CustomRow[]>(() =>
    (session?.repositories?.custom || []).map((c, i) => ({ ...c, id: i + 1 })),
  )
  const [applied, setApplied] = useState<RepositoriesResult | null>(null)
  const [applying, setApplying] = useState(false)
  const [error, setError] = useState('')
  const seq = useRef(1000)

  const baseKeyHint = useMemo(() => (gen === '24.10' ? 'ImageBuilder 自带的 usign key（原始 key 保留）' : 'ImageBuilder 自带的 apk key（原始 key 保留）'), [gen])

  if (!session) {
    return <Alert type="warning" showIcon message="请先完成第一步：选择并下载 ImageBuilder" />
  }

  function togglePreset(id: string, checked: boolean) {
    setPresets((prev) => (checked ? [...prev.filter((p) => p !== id), id] : prev.filter((p) => p !== id)))
  }

  function addCustom() {
    if (custom.length >= maxCustom) return message.warning(`一次最多添加 ${maxCustom} 个自定义软件源`)
    seq.current += 1
    setCustom((prev) => [...prev, { id: seq.current, generation: '', url: '', keyType: 'url', keyValue: '' }])
  }

  function updateCustom(id: number, patch: Partial<CustomRow>) {
    setCustom((prev) => prev.map((c) => (c.id === id ? { ...c, ...patch } : c)))
  }

  function removeCustom(id: number) {
    setCustom((prev) => prev.filter((c) => c.id !== id))
  }

  async function doApply(thenNext: boolean) {
    setError('')
    if (!session) return
    const payload = {
      presets: PRESET_ORDER.filter((p) => presets.includes(p)),
      custom: custom.map((c) => ({ generation: c.generation, url: c.url.trim(), keyType: c.keyType, keyValue: c.keyValue })),
    }
    setApplying(true)
    try {
      const res = await api.applyRepositories(session.id, payload)
      setApplied(res)
      await refreshSession()
      message.success(`已应用 ${payload.presets.length + payload.custom.length} 个软件源（${res.repositoryFile} 已按全量重建）`)
      if (thenNext) onNext()
    } catch (e) {
      const msg = e instanceof ApiError ? `${e.message}${e.code ? `（${e.code}）` : ''}` : errorText(e)
      setError(msg)
      message.error('应用软件源失败')
    } finally {
      setApplying(false)
    }
  }

  return (
    <div>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 14 }}
        message={
          <span>
            当前固件 <b>{session.version}</b>（<b>{gen}</b> 代，{gen === '25.12' ? 'apk' : 'opkg'}，架构{' '}
            <span className="mono">{arch}</span>）
          </span>
        }
        description={
          <span>
            软件源将写入工作目录的 <span className="mono">{repoFile}</span>，key 下载到 <span className="mono">keys/</span>。
            {gen === '25.12'
              ? ' 25.12 每行直接写完整 URL，key 以 PEM 文件保存。'
              : ' 24.10 每行格式为 src/gz <名称> <URL>，key 以 usign 指纹（16 位十六进制）命名。'}
            应用时以 ImageBuilder 原始内容为基准全量重建，重复应用不会产生重复行。{baseKeyHint}。
          </span>
        }
      />

      <Card size="small" title="预设软件源（可多选，也可都不选）" style={{ marginBottom: 14 }}>
        <Row gutter={14}>
          {PRESETS.map((p) => {
            const v = presetView(p, gen, arch)
            return (
              <Col xs={24} md={12} key={p.id}>
                <div className={`preset-card ${presets.includes(p.id) ? 'checked' : ''}`}>
                  <Checkbox checked={presets.includes(p.id)} onChange={(e) => togglePreset(p.id, e.target.checked)}>
                    <b>{p.label}</b>
                  </Checkbox>
                  <div className="hint" style={{ margin: '4px 0 8px' }}>
                    {p.desc}
                  </div>
                  <div className="field-label">写入 {repoFile} 的行</div>
                  <CodeBlock>{v.line}</CodeBlock>
                  <div className="field-label" style={{ marginTop: 8 }}>
                    key 地址
                  </div>
                  <div className="mono small break">{v.keyUrl}</div>
                  <div className="hint" style={{ marginTop: 6 }}>
                    保存为：
                    <span className="mono">{v.keyFile ? `keys/${v.keyFile}` : 'keys/<usign 指纹>'}</span>
                    {!v.keyFile && '（由 usign -F -p 计算公钥指纹）'}
                  </div>
                </div>
              </Col>
            )
          })}
        </Row>
      </Card>

      <Card
        size="small"
        title={`自定义软件源（可添加多个，最多 ${maxCustom} 个）`}
        extra={
          <Button icon={<PlusOutlined />} onClick={addCustom} disabled={custom.length >= maxCustom}>
            添加自定义源
          </Button>
        }
        style={{ marginBottom: 14 }}
      >
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          message="请明确选择每个自定义源适用的固件代际"
          description="25.12 使用 apk 源、24.10 使用 opkg 源。选择与当前固件不一致的代际时，应用会被拒绝并提示原因，不会写入任何内容。"
        />
        {!custom.length && <div className="hint" style={{ padding: '6px 0 2px' }}>尚未添加自定义软件源。不添加任何源也可以直接进入下一步。</div>}
        {custom.map((c, i) => (
          <div className="custom-source" key={c.id}>
            <div className="custom-source-head">
              <Space>
                <Tag color="blue">custom{i + 1}</Tag>
                <span className="muted small">
                  写入行：{gen === '25.12' ? '(URL)' : `src/gz custom${i + 1} (URL)`}
                </span>
              </Space>
              <Button type="text" danger size="small" icon={<DeleteOutlined />} onClick={() => removeCustom(c.id)}>
                删除
              </Button>
            </div>
            <Row gutter={12}>
              <Col xs={24} md={6}>
                <div className="field-label">
                  适用代际 <span className="req">*</span>
                </div>
                <Select
                  style={{ width: '100%' }}
                  placeholder="请选择代际"
                  value={c.generation || undefined}
                  onChange={(v) => updateCustom(c.id, { generation: v })}
                  options={[
                    { value: '25.12', label: '25.12（apk）' },
                    { value: '24.10', label: '24.10（opkg）' },
                  ]}
                />
                <div className="hint" style={{ marginTop: 4 }}>
                  必须与固件版本一致
                </div>
              </Col>
              <Col xs={24} md={18}>
                <div className="field-label">
                  源地址 <span className="req">*</span>
                </div>
                <Input
                  placeholder={
                    gen === '25.12'
                      ? 'https://example.com/feed/packages.adb'
                      : 'https://example.com/feed/Packages.gz 或 src/gz myfeed https://...'
                  }
                  value={c.url}
                  onChange={(e) => updateCustom(c.id, { url: e.target.value })}
                />
              </Col>
              <Col xs={24} md={6} style={{ marginTop: 10 }}>
                <div className="field-label">
                  Key 提供方式 <span className="req">*</span>
                </div>
                <Radio.Group
                  value={c.keyType}
                  onChange={(e) => updateCustom(c.id, { keyType: e.target.value, keyValue: '' })}
                  options={[
                    { label: 'Key 地址', value: 'url' },
                    { label: '粘贴 Key 内容', value: 'content' },
                  ]}
                />
              </Col>
              <Col xs={24} md={18} style={{ marginTop: 10 }}>
                <div className="field-label">
                  Key {c.keyType === 'url' ? '地址' : '内容'} <span className="req">*</span>
                </div>
                {c.keyType === 'url' ? (
                  <Input
                    placeholder="https://example.com/keys/feed.pub.pem"
                    value={c.keyValue}
                    onChange={(e) => updateCustom(c.id, { keyValue: e.target.value })}
                  />
                ) : (
                  <Input.TextArea
                    rows={3}
                    className="mono"
                    placeholder={'-----BEGIN PUBLIC KEY-----\n...\n-----END PUBLIC KEY-----'}
                    value={c.keyValue}
                    onChange={(e) => updateCustom(c.id, { keyValue: e.target.value })}
                  />
                )}
              </Col>
            </Row>
          </div>
        ))}
      </Card>

      {error && (
        <Alert
          type="error"
          showIcon
          closable
          onClose={() => setError('')}
          style={{ marginBottom: 14 }}
          message="应用软件源失败，本次修改未生效（磁盘上仍为上一次成功应用的状态）"
          description={<div style={{ whiteSpace: 'pre-line' }}>{error}</div>}
        />
      )}

      <Card
        size="small"
        title="当前仓库文件与 keys"
        extra={
          <Button type="primary" icon={<UploadOutlined />} loading={applying} onClick={() => doApply(false)}>
            应用软件源
          </Button>
        }
      >
        {!applied ? (
          <div className="hint">
            点击「应用软件源」后，这里会显示 {repoFile} 的完整内容与 keys 目录。未应用的修改不会生效。
            {session.repositories && (session.repositories.presets.length > 0 || session.repositories.custom.length > 0) && (
              <div style={{ marginTop: 6 }}>已保留上次成功应用的软件源配置，可直接点击「应用软件源」重新生成。 </div>
            )}
          </div>
        ) : (
          <Row gutter={14}>
            <Col xs={24} lg={15}>
              <div className="field-label">{applied.repositoryFile} 完整内容</div>
              <CodeBlock>{applied.content}</CodeBlock>
            </Col>
            <Col xs={24} lg={9}>
              <div className="field-label">keys/ 目录（{applied.keys.length} 个 key 文件）</div>
              <div className="tag-wrap">
                {applied.keys.map((k) => (
                  <Tag key={k} color="green" className="mono">
                    {k}
                  </Tag>
                ))}
              </div>
              <div className="hint" style={{ marginTop: 8 }}>
                取消勾选预设或删除自定义源后重新应用，对应行与 key 会被移除，ImageBuilder 原始 key 始终保留。
              </div>
            </Col>
          </Row>
        )}
      </Card>

      <div className="step-footer">
        <Button icon={<ArrowLeftOutlined />} onClick={onBack}>
          上一步
        </Button>
        <Button type="primary" size="large" loading={applying} onClick={() => doApply(true)}>
          下一步：软件选择 <ArrowRightOutlined />
        </Button>
      </div>
    </div>
  )
}

import React, { useEffect, useMemo, useRef, useState } from 'react'
import {
  Alert, App as AntdApp, Button, Card, Checkbox, Col, ConfigProvider, Descriptions, Divider, Empty,
  Form, Input, Progress, Radio, Row, Select, Segmented, Space, Steps, Switch, Table, Tag, Upload,
} from 'antd'
import zhCN from 'antd/locale/zh_CN'
import {
  ArrowLeftOutlined, ArrowRightOutlined, CloudDownloadOutlined, DeleteOutlined, DownloadOutlined,
  InboxOutlined, PlayCircleOutlined, PlusOutlined, ReloadOutlined, SearchOutlined, UploadOutlined,
} from '@ant-design/icons'
import {
  ARCH, CATALOG, DEFAULT_CONFIG, MODELS, PRESET_META, SOURCES, VERSIONS, archiveInfo, baselineRepo,
  buildPaths, buildScript, findModel, formatBytes, generationOf, generateScript, hashHex, makeInfo,
  parseUploadPackageName, presetRepo, searchModels, sourceOf,
} from './mock'
import './styles.css'

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const PRESET_ORDER = ['dllkids', 'eamonxg']
const IPV4_RE = /^((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)$/
const PKG_NAME_RE = /^[A-Za-z0-9][A-Za-z0-9._+~-]*$/

function isNetmask(value) {
  if (!IPV4_RE.test(value)) return false
  const n = value.split('.').reduce((acc, part) => ((acc << 8) >>> 0) + Number(part), 0) >>> 0
  if (n === 0) return false
  const inv = (~n) >>> 0
  return ((((inv + 1) >>> 0) & inv) >>> 0) === 0
}

/* ------------------------------ 通用组件 ------------------------------ */

function VirtualList({ items, itemHeight = 60, height = 430, renderItem, emptyText = '没有匹配的结果' }) {
  const [scrollTop, setScrollTop] = useState(0)
  const total = items.length * itemHeight
  const start = Math.max(0, Math.floor(scrollTop / itemHeight) - 4)
  const end = Math.min(items.length, Math.ceil((scrollTop + height) / itemHeight) + 4)
  const visible = items.slice(start, end)
  if (!items.length) {
    return (
      <div className="vlist vlist-empty" style={{ height }}>
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={emptyText} />
      </div>
    )
  }
  return (
    <div className="vlist" style={{ height }} onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}>
      <div style={{ height: total, position: 'relative' }}>
        {visible.map((item, i) => (
          <div key={item.key ?? item.name ?? start + i} style={{ position: 'absolute', top: (start + i) * itemHeight, left: 0, right: 0, height: itemHeight }}>
            {renderItem(item, start + i)}
          </div>
        ))}
      </div>
    </div>
  )
}

function CodeBlock({ children }) {
  return <pre className="code-box">{children}</pre>
}

/* ------------------------------ 第一步 ------------------------------ */

function Step1ImageBuilder({ session, onPrepared, onNext, resetKey }) {
  const { message } = AntdApp.useApp()
  const [source, setSource] = useState('openwrt')
  const [version, setVersion] = useState(VERSIONS.openwrt.latest)
  const [modelKey, setModelKey] = useState('')
  const [query, setQuery] = useState('')
  const [dl, setDl] = useState({ active: false, phase: '', percent: 0, received: 0, total: 0, filename: '' })
  const runRef = useRef(0)

  const versions = VERSIONS[source]
  const filtered = useMemo(() => searchModels(MODELS, query), [query])
  const selected = findModel(modelKey)
  const preparedHere = !!(session && session.source === source && session.version === version && `${session.target}/${session.profile}` === modelKey && dl.phase !== 'download')
  const preview = selected ? archiveInfo({ source, version, target: selected.target, profile: selected.id }) : null

  function changeSource(nextSource) {
    runRef.current++
    setSource(nextSource)
    setVersion(VERSIONS[nextSource].latest)
    setModelKey('')
    setQuery('')
    setDl({ active: false, phase: '', percent: 0, received: 0, total: 0, filename: '' })
  }

  async function startDownload() {
    const model = selected
    if (!model) return message.warning('请先选择型号')
    const rid = ++runRef.current
    const base = { source, version, generation: generationOf(version), target: model.target, profile: model.id, profileTitle: model.title }
    const info = archiveInfo(base)
    setDl({ active: true, phase: 'download', percent: 0, received: 0, total: info.size, filename: info.filename })
    let done = 0
    while (done < info.size) {
      await sleep(110)
      if (runRef.current !== rid) return
      done = Math.min(info.size, done + info.size * (0.05 + Math.random() * 0.06))
      setDl((d) => ({ ...d, phase: 'download', percent: Math.floor((done / info.size) * 100), received: done }))
    }
    for (const phase of ['verify', 'extract', 'info']) {
      setDl((d) => ({ ...d, phase, percent: 100 }))
      await sleep(phase === 'extract' ? 750 : 450)
      if (runRef.current !== rid) return
    }
    const mi = makeInfo(base)
    const paths = buildPaths(base)
    const sess = { ...base, ...mi, ...paths, id: 's_' + hashHex(base.source + base.version + base.target + base.profile, 8) }
    setDl((d) => ({ ...d, active: false, phase: 'done', received: info.size, total: info.size }))
    onPrepared(sess)
  }

  const phaseText = {
    download: `正在下载 ${dl.filename}`,
    verify: '校验压缩包并计算 CRC32…',
    extract: '正在解压到工作目录（去掉压缩包顶层目录）…',
    info: '正在执行 make info，收集预装软件列表…',
  }
  const showResult = preparedHere && dl.phase !== 'download' && dl.phase !== 'verify' && dl.phase !== 'extract' && dl.phase !== 'info'

  return (
    <div>
      <Row gutter={16}>
        <Col xs={24} lg={9}>
          <Card size="small" title="1. 选择发行版与版本">
            <div className="field-label">发行版</div>
            <Segmented
              block
              value={source}
              onChange={changeSource}
              options={SOURCES.map((s) => ({ label: s.name, value: s.id }))}
            />
            <div className="field-label" style={{ marginTop: 16 }}>版本（仅显示 24.10 / 25.12 正式版）</div>
            <Select
              style={{ width: '100%' }}
              value={version}
              onChange={(v) => { setVersion(v); if (!findModel(modelKey)) setModelKey('') }}
              options={versions.list.map((v) => ({
                value: v,
                label: (
                  <Space>
                    <span>{v}</span>
                    {v === versions.latest && <Tag color="green">最新稳定版</Tag>}
                    {v === versions.oldstable && <Tag color="gold">旧稳定版</Tag>}
                    <Tag>{generationOf(v) === '25.12' ? 'apk' : 'opkg'}</Tag>
                  </Space>
                ),
              }))}
            />
            <div className="hint" style={{ marginTop: 12 }}>
              版本数据来自 <span className="mono">{sourceOf(source).host}/.versions.json</span>（演示数据）。
              当前代际：<b>{generationOf(version)}</b>，包管理器 <b>{generationOf(version) === '25.12' ? 'apk' : 'opkg'}</b>。
            </div>
            <Divider style={{ margin: '14px 0' }} />
            <div className="field-label">当前将下载的 ImageBuilder</div>
            <div className="mono small break">{preview ? preview.filename : '请选择型号后显示'}</div>
          </Card>
        </Col>

        <Col xs={24} lg={15}>
          <Card
            size="small"
            title={<>2. 选择型号 <span className="muted">（演示数据 {MODELS.length} 个型号，来自 .overview.json + profiles.json）</span></>}
            extra={<span className="muted small">已选：{selected ? selected.title : '未选择'}</span>}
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
                <div className="hint" style={{ margin: '6px 0' }}>匹配到 {filtered.length} 个型号，点击选中</div>
                <VirtualList
                  key={`${source}-${query}`}
                  items={filtered}
                  height={400}
                  itemHeight={60}
                  renderItem={(m) => (
                    <div className={`model-row ${modelKey === m.key ? 'active' : ''}`} onClick={() => setModelKey(m.key)}>
                      <div className="model-title">{m.vendor} <span className="muted">{m.model}</span></div>
                      <div className="model-sub"><Tag className="tiny-tag">{m.target}</Tag><span className="mono small">{m.id}</span></div>
                    </div>
                  )}
                />
              </Col>
              <Col xs={24} md={11}>
                {!selected ? (
                  <div className="detail-empty"><Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="在左侧列表中选择一个型号查看详情" /></div>
                ) : (
                  <div className="detail-pane">
                    <div className="detail-title">{selected.title}</div>
                    <Descriptions size="small" column={1} bordered items={[
                      { key: 't', label: 'target', children: <span className="mono">{selected.target}</span> },
                      { key: 'p', label: 'profile id', children: <span className="mono">{selected.id}</span> },
                      { key: 'a', label: '架构（arch）', children: <span className="mono">{ARCH[selected.target]}</span> },
                      { key: 'd', label: '默认包', children: `${makeInfo({ source, version, target: selected.target, profile: selected.id }).defaultPackages.length} 个（含 ${generationOf(version) === '25.12' ? 'apk-mbedtls' : 'opkg'}）` },
                    ]} />
                    <div className="field-label" style={{ marginTop: 10 }}>设备包（profile packages）</div>
                    <div className="tag-wrap">
                      {makeInfo({ source, version, target: selected.target, profile: selected.id }).profilePackages.map((p) => (
                        <Tag key={p} className="tiny-tag">{p}</Tag>
                      ))}
                    </div>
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
                loading={dl.active}
                disabled={!selected || preparedHere}
                onClick={startDownload}
              >
                {showResult ? '已下载并解压' : '下载并解压 ImageBuilder'}
              </Button>
              <span className="muted small">工作根目录固定为 <span className="mono">/bwrtbuilder</span>，目录名 = <span className="mono">{'{yyyyMMdd}-{CRC32}'}</span></span>
            </Space>
            {dl.active && (
              <div style={{ marginTop: 14 }}>
                <Progress percent={dl.percent} status="active" />
                <div className="hint">
                  {phaseText[dl.phase]}
                  {dl.phase === 'download' && `（${formatBytes(dl.received)} / ${formatBytes(dl.total)}）`}
                </div>
              </div>
            )}
            {showResult && (
              <Alert
                style={{ marginTop: 14 }}
                type="success"
                showIcon
                message={
                  <span>
                    工作目录：<span className="mono">{session.workDir}</span>
                  </span>
                }
                description={
                  <div className="small">
                    <div>压缩包：<span className="mono">{session.filename}</span>（{formatBytes(session.size)}，CRC32 <span className="mono">{session.crc}</span>）</div>
                    <div>make info：Default Packages {session.defaultPackages.length} 个，profile 设备包 {session.profilePackages.length} 个（revision <span className="mono">{session.revision}</span>）</div>
                    <div>同日同型号再次选择时会复用该目录并重置 WCT 托管的配置内容。</div>
                  </div>
                }
              />
            )}
          </Col>
          <Col xs={24} md={9}>
            <div className="hint">
              下载完成后会依次：校验压缩包 → 计算 CRC32 → 解压（去掉顶层目录）→ 生成 baseline 快照 → 执行 <span className="mono">make info</span> 获取预装软件列表。
            </div>
          </Col>
        </Row>
      </Card>

      <div className="step-footer">
        <span />
        <Button type="primary" size="large" disabled={!preparedHere} onClick={onNext}>
          下一步：添加自定义软件源 <ArrowRightOutlined />
        </Button>
      </div>
    </div>
  )
}

/* ------------------------------ 第二步 ------------------------------ */

function Step2Repositories({ session, onBack, onNext, onApplied }) {
  const { message } = AntdApp.useApp()
  const gen = session.generation
  const arch = session.arch
  const repoFile = gen === '25.12' ? 'repositories' : 'repositories.conf'
  const [presets, setPresets] = useState([])
  const [custom, setCustom] = useState([])
  const [applied, setApplied] = useState(null)
  const [applying, setApplying] = useState(false)
  const [error, setError] = useState('')
  const seq = useRef(0)

  function togglePreset(id, checked) {
    setPresets((prev) => (checked ? [...prev, id] : prev.filter((p) => p !== id)))
  }

  function addCustom() {
    if (custom.length >= 20) return message.warning('一次最多添加 20 个自定义软件源')
    seq.current += 1
    setCustom((prev) => [...prev, { id: seq.current, generation: '', url: '', keyType: 'url', keyValue: '' }])
  }

  function updateCustom(id, patch) {
    setCustom((prev) => prev.map((c) => (c.id === id ? { ...c, ...patch } : c)))
  }

  function removeCustom(id) {
    setCustom((prev) => prev.filter((c) => c.id !== id))
  }

  function computeApplied() {
    const problems = []
    const extra = []
    const baseKeys = gen === '25.12' ? [`openwrt-${gen}.pem`] : [fingerprintOf('builtin-' + session.source)]
    const files = new Set(baseKeys)

    for (const p of PRESET_ORDER) {
      if (!presets.includes(p)) continue
      const r = presetRepo(p, gen, arch)
      extra.push(r.line)
      files.add(r.keyFile || fingerprintOf(r.keyUrl))
    }

    custom.forEach((c, i) => {
      const name = `custom${i + 1}`
      const url = (c.url || '').trim()
      if (!c.generation) { problems.push(`${name}：请选择适用代际（25.12 或 24.10）`); return }
      if (c.generation !== gen) { problems.push(`${name}：当前固件为 ${gen} 代，无法使用 ${c.generation} 代的软件源`); return }
      if (!url) { problems.push(`${name}：请填写源地址`); return }
      if (url.length > 2048) { problems.push(`${name}：源地址长度不能超过 2048`); return }
      let repoUrl = url
      if (gen === '24.10') {
        const m = url.match(/^src\/gz\s+\S+\s+(\S+)$/)
        if (m) repoUrl = m[1]
        if (!/^https?:\/\/\S+$/i.test(repoUrl)) {
          problems.push(`${name}：源地址应为 http(s):// 开头的 URL（或 src/gz <名称> <URL> 形式）`)
          return
        }
        extra.push(`src/gz ${name} ${repoUrl}`)
      } else {
        if (!/^https?:\/\/\S+$/i.test(repoUrl)) { problems.push(`${name}：源地址必须以 http:// 或 https:// 开头`); return }
        extra.push(repoUrl)
      }
      const kv = (c.keyValue || '').trim()
      if (c.keyType === 'url') {
        if (!/^https?:\/\/\S+$/i.test(kv)) { problems.push(`${name}：请填写有效的 key 地址（http/https）`); return }
      } else {
        if (!kv) { problems.push(`${name}：请粘贴 key 内容`); return }
        if (kv.length > 64 * 1024) { problems.push(`${name}：key 内容不能超过 64KB`); return }
      }
      if (gen === '25.12') {
        if (c.keyType === 'url') {
          const base = kv.split(/[?#]/)[0].split('/').filter(Boolean).pop() || ''
          files.add(/^[A-Za-z0-9][A-Za-z0-9._-]*$/.test(base) ? base : `${name}.pem`)
        } else {
          files.add(`${name}.pem`)
        }
      } else {
        files.add(fingerprintOf(kv))
      }
    })

    if (problems.length) return { problems }
    const base = baselineRepo(session)
    const content = `${base}\n${extra.join('\n')}${extra.length ? '\n' : ''}`
    return {
      problems: [],
      result: {
        repoFile,
        content,
        lines: extra,
        keys: [...files],
        newKeys: [...files].filter((f) => !baseKeys.includes(f)),
      },
    }
  }

  async function doApply(thenNext) {
    setApplying(true)
    await sleep(550)
    const res = computeApplied()
    setApplying(false)
    if (res.problems.length) {
      setError(res.problems.join('\n'))
      return false
    }
    setError('')
    setApplied(res.result)
    onApplied({
      chart: gen === '25.12' ? 'apk' : 'opkg',
      presetCount: presets.length,
      customCount: custom.length,
      keyCount: res.result.newKeys.length,
      repoFile: res.result.repoFile,
    })
    message.success(`已应用 ${presets.length + custom.length} 个软件源（${repoFile} 已按全量重建）`)
    if (thenNext) onNext()
    return true
  }

  return (
    <div>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 14 }}
        message={<span>当前固件 <b>{session.version}</b>（<b>{gen}</b> 代，{gen === '25.12' ? 'apk' : 'opkg'}，架构 <span className="mono">{arch}</span>）</span>}
        description={
          <span>
            软件源将写入工作目录的 <span className="mono">{repoFile}</span>，key 下载到 <span className="mono">keys/</span>。
            {gen === '25.12' ? ' 25.12 每行直接写完整 URL，key 以 PEM 文件保存。' : ' 24.10 每行格式为 src/gz <名称> <URL>，key 以 usign 指纹（16 位十六进制）命名。'}
            应用时以 ImageBuilder 原始内容为基准全量重建，重复应用不会产生重复行。
          </span>
        }
      />

      <Card size="small" title="预设软件源（可多选，也可都不选）" style={{ marginBottom: 14 }}>
        <Row gutter={14}>
          {PRESET_META.map((meta) => {
            const r = presetRepo(meta.id, gen, arch)
            return (
              <Col xs={24} md={12} key={meta.id}>
                <div className={`preset-card ${presets.includes(meta.id) ? 'checked' : ''}`}>
                  <Checkbox checked={presets.includes(meta.id)} onChange={(e) => togglePreset(meta.id, e.target.checked)}>
                    <b>{meta.label}</b>
                  </Checkbox>
                  <div className="hint" style={{ margin: '4px 0 8px' }}>{meta.desc}</div>
                  <div className="field-label">写入 {repoFile} 的行</div>
                  <CodeBlock>{r.line}</CodeBlock>
                  <div className="field-label" style={{ marginTop: 8 }}>key 地址</div>
                  <div className="mono small break">{r.keyUrl}</div>
                  <div className="hint" style={{ marginTop: 6 }}>
                    保存为：<span className="mono">keys/{r.keyFile || fingerprintOf(r.keyUrl)}</span>
                    {!r.keyFile && '（usign -F -p 计算的指纹）'}
                  </div>
                </div>
              </Col>
            )
          })}
        </Row>
      </Card>

      <Card
        size="small"
        title="自定义软件源（可添加多个，最多 20 个）"
        extra={<Button icon={<PlusOutlined />} onClick={addCustom} disabled={custom.length >= 20}>添加自定义源</Button>}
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
                <span className="muted small">写入行：{gen === '25.12' ? '{(URL)}' : `src/gz custom${i + 1} {(URL)}`}</span>
              </Space>
              <Button type="text" danger size="small" icon={<DeleteOutlined />} onClick={() => removeCustom(c.id)}>删除</Button>
            </div>
            <Row gutter={12}>
              <Col xs={24} md={6}>
                <div className="field-label">适用代际 <span className="req">*</span></div>
                <Select
                  style={{ width: '100%' }}
                  placeholder="请选择代际"
                  value={c.generation || undefined}
                  onChange={(v) => updateCustom(c.id, { generation: v })}
                  options={[{ value: '25.12', label: '25.12（apk）' }, { value: '24.10', label: '24.10（opkg）' }]}
                />
              </Col>
              <Col xs={24} md={18}>
                <div className="field-label">源地址 <span className="req">*</span></div>
                <Input
                  placeholder={gen === '25.12' ? 'https://example.com/feed/packages.adb' : 'https://example.com/feed/Packages.gz 或 src/gz myfeed https://...'}
                  value={c.url}
                  onChange={(e) => updateCustom(c.id, { url: e.target.value })}
                />
              </Col>
              <Col xs={24} md={6} style={{ marginTop: 10 }}>
                <div className="field-label">Key 提供方式 <span className="req">*</span></div>
                <Radio.Group
                  value={c.keyType}
                  onChange={(e) => updateCustom(c.id, { keyType: e.target.value, keyValue: '' })}
                  options={[{ label: 'Key 地址', value: 'url' }, { label: '粘贴 Key 内容', value: 'content' }]}
                />
              </Col>
              <Col xs={24} md={18} style={{ marginTop: 10 }}>
                <div className="field-label">Key {c.keyType === 'url' ? '地址' : '内容'} <span className="req">*</span></div>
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
                    placeholder="-----BEGIN PUBLIC KEY-----&#10;...&#10;-----END PUBLIC KEY-----"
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
          <div className="hint">点击「应用软件源」后，这里会显示 {repoFile} 的完整内容与 keys 目录。未应用的修改不会生效。</div>
        ) : (
          <Row gutter={14}>
            <Col xs={24} lg={15}>
              <div className="field-label">{applied.repoFile}（共 {applied.lines.length} 条新增源）</div>
              <CodeBlock>{applied.content}</CodeBlock>
            </Col>
            <Col xs={24} lg={9}>
              <div className="field-label">keys/ 目录（含原始 key）</div>
              <div className="tag-wrap">
                {applied.keys.map((k) => (
                  <Tag key={k} color={applied.newKeys.includes(k) ? 'green' : 'default'} className="mono">{k}</Tag>
                ))}
              </div>
              <div className="hint" style={{ marginTop: 8 }}>绿色为本次新增的 key；取消勾选或删除自定义源后重新应用，对应行与 key 会被移除，原始 key 保留。</div>
            </Col>
          </Row>
        )}
      </Card>

      <div className="step-footer">
        <Button icon={<ArrowLeftOutlined />} onClick={onBack}>上一步</Button>
        <Button type="primary" size="large" loading={applying} onClick={() => doApply(true)}>
          下一步：软件选择 <ArrowRightOutlined />
        </Button>
      </div>
    </div>
  )
}

function fingerprintOf(str) {
  return hashHex('fp|' + str, 16)
}

/* ------------------------------ 第三步 ------------------------------ */

function Step3Software({ session, onBack, onNext }) {
  // onNext(packagesParam) 把最终 PACKAGES 字符串传给第五步
  const { message } = AntdApp.useApp()
  const gen = session.generation
  const [removed, setRemoved] = useState([])
  const [added, setAdded] = useState([])
  const [customPkgs, setCustomPkgs] = useState([])
  const [query, setQuery] = useState('')

  const preset = useMemo(() => {
    const seen = new Set()
    const out = []
    for (const p of [...session.defaultPackages, ...session.profilePackages]) {
      if (!seen.has(p)) { seen.add(p); out.push(p) }
    }
    return out
  }, [session])
  const presetSet = useMemo(() => new Set(preset), [preset])

  const filtered = useMemo(() => {
    const terms = query.trim().toLowerCase().split(/\s+/).filter(Boolean)
    if (!terms.length) return CATALOG
    return CATALOG.filter((item) => {
      const hay = `${item.name} ${item.description} ${item.type || ''}`.toLowerCase()
      return terms.every((t) => hay.includes(t))
    })
  }, [query])

  const packagesParam = [...added, ...customPkgs.map((p) => p.package), ...removed.map((p) => '-' + p)].join(' ')

  function clickPreset(name) {
    if (removed.includes(name)) {
      setRemoved((prev) => prev.filter((p) => p !== name))
    } else {
      setRemoved((prev) => [...prev, name])
      message.info(`${name} 已标记剔除，编译时 PACKAGES 将包含 -${name}`)
    }
  }

  function removeAdded(name) {
    setAdded((prev) => prev.filter((p) => p !== name))
  }

  function restorePreset() {
    setRemoved([])
    setAdded([])
    message.success('已恢复为默认预装列表')
  }

  function pickCatalog(item) {
    const name = item.name
    if (presetSet.has(name)) {
      if (removed.includes(name)) {
        setRemoved((prev) => prev.filter((p) => p !== name))
        message.success(`${name} 已恢复为预装`)
      } else {
        message.info(`${name} 已在已选软件列表中`)
      }
      return
    }
    if (added.includes(name)) {
      message.info(`${name} 已在已选软件列表中`)
      return
    }
    setAdded((prev) => [...prev, name])
  }

  function customUpload(file) {
    const pkg = parseUploadPackageName(file.name, gen)
    if (!pkg) {
      message.error(`${gen === '25.12' ? '25.12' : '24.10'} 代只接受 ${gen === '25.12' ? '.apk' : '.ipk'} 软件包，已拒绝 ${file.name}`)
      return Upload.LIST_IGNORE
    }
    if (!PKG_NAME_RE.test(pkg)) {
      message.error(`无法从文件名解析出合法的包名：${file.name}`)
      return Upload.LIST_IGNORE
    }
    if (file.size > 200 * 1024 * 1024) {
      message.error('软件包大小不能超过 200MB')
      return Upload.LIST_IGNORE
    }
    setCustomPkgs((prev) => {
      const exists = prev.find((p) => p.package === pkg)
      if (exists) message.info(`包 ${pkg} 已存在，已用新上传的文件覆盖`)
      else message.success(`已上传 ${pkg}，文件名 ${file.name}`)
      return [...prev.filter((p) => p.package !== pkg), { package: pkg, fileName: file.name, size: file.size || 1 }]
    })
    return false
  }

  function removeCustom(pkg) {
    setCustomPkgs((prev) => prev.filter((p) => p.package !== pkg))
    message.success(`已删除 ${pkg} 并移除编译参数 packages/${pkg}`)
  }

  return (
    <div>
      <Row gutter={14}>
        <Col xs={24} xl={9}>
          <Card
            size="small"
            title="已选软件"
            extra={<Button size="small" disabled={!removed.length && !added.length} onClick={restorePreset}>恢复预装</Button>}
          >
            <div className="hint" style={{ marginBottom: 8 }}>
              预装 {preset.length} 个 · 已剔除 <b className="danger-text">{removed.length}</b> 个 · 额外添加 <b className="green-text">{added.length}</b> 个
            </div>
            <div className="hint" style={{ marginBottom: 10 }}>
              预装软件来自 <span className="mono">make info</span> 的 Default Packages 与 profile 设备包。点击预装标签切换剔除（显示 ❌，编译参数加 <span className="mono">-包名</span>）；点击额外添加的标签直接移除。
            </div>
            <div className="tag-wrap selected-tags">
              {preset.map((name) => {
                const isRemoved = removed.includes(name)
                return (
                  <span
                    key={name}
                    className={`pkg-tag preset ${isRemoved ? 'removed' : ''}`}
                    title={isRemoved ? `已剔除，编译时 PACKAGES 增加 -${name}；再次点击恢复` : `预装软件，点击标记剔除（PACKAGES 增加 -${name}）`}
                    onClick={() => clickPreset(name)}
                  >
                    {name}{isRemoved && <span className="x">❌</span>}
                  </span>
                )
              })}
              {added.map((name) => (
                <span key={name} className="pkg-tag added" title="点击从已选列表移除" onClick={() => removeAdded(name)}>
                  {name}<span className="x">×</span>
                </span>
              ))}
            </div>
            <Divider style={{ margin: '12px 0' }} />
            <div className="field-label">编译参数预览</div>
            <CodeBlock>{`PACKAGES="${packagesParam}"`}</CodeBlock>
            <div className="hint" style={{ marginTop: 6 }}>只写入增量和剔除项；预装且未剔除的包由 ImageBuilder 自动包含。</div>
          </Card>
        </Col>

        <Col xs={24} xl={9}>
          <Card size="small" title={<>可选软件 <span className="muted">（data/packages.json，演示数据 {CATALOG.length} 条）</span></>}>
            <Input
              allowClear
              prefix={<SearchOutlined />}
              placeholder="搜索名称、描述或类型（如：翻墙、存储、passwall）"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
            <div className="hint" style={{ margin: '6px 0' }}>命中 {filtered.length} 条；点击条目加入已选列表</div>
            <VirtualList
              key={query}
              items={filtered}
              height={470}
              itemHeight={62}
              renderItem={(item) => {
                const inPreset = presetSet.has(item.name)
                const isAdded = added.includes(item.name)
                const isRemoved = removed.includes(item.name)
                const picked = (inPreset && !isRemoved) || isAdded
                return (
                  <div className={`cat-row ${picked ? 'picked' : ''}`} onClick={() => pickCatalog(item)}>
                    <div className="cat-head">
                      <span className="mono cat-name">{item.name}</span>
                      {item.type && <Tag color="blue" className="tiny-tag">{item.type}</Tag>}
                      <span className="cat-state">{picked ? '已选' : inPreset && isRemoved ? '点击恢复' : '点击添加'}</span>
                    </div>
                    <div className="cat-desc">{item.description}</div>
                  </div>
                )
              }}
            />
          </Card>
        </Col>

        <Col xs={24} xl={6}>
          <Card size="small" title="自定义软件包">
            <Upload.Dragger
              multiple
              accept={gen === '25.12' ? '.apk' : '.ipk'}
              showUploadList={false}
              beforeUpload={customUpload}
            >
              <p className="ant-upload-drag-icon"><InboxOutlined /></p>
              <p className="ant-upload-text">点击或拖拽上传</p>
              <p className="ant-upload-hint small">
                仅接受 <b>{gen === '25.12' ? '.apk' : '.ipk'}</b>（当前 {gen} 代，{gen === '25.12' ? 'apk' : 'opkg'}），单文件 ≤ 200MB
              </p>
            </Upload.Dragger>
            <div className="hint" style={{ margin: '8px 0' }}>
              文件保存在工作目录 <span className="mono">packages/</span>，包名加入 <span className="mono">PACKAGES</span>。演示环境不会真正上传文件字节。
            </div>
            {!customPkgs.length && <div className="hint" style={{ padding: '8px 0' }}>尚未上传自定义软件包。</div>}
            {customPkgs.map((p) => (
              <div className="custom-pkg" key={p.package}>
                <div style={{ minWidth: 0 }}>
                  <div className="mono cat-name">{p.package}</div>
                  <div className="hint break">{p.fileName} · {formatBytes(p.size)}</div>
                </div>
                <Button type="text" danger size="small" icon={<DeleteOutlined />} onClick={() => removeCustom(p.package)} />
              </div>
            ))}
            {!!customPkgs.length && <div className="hint" style={{ marginTop: 8 }}>删除时会同时移除 packages/ 下的文件与 PACKAGES 参数中的包名。</div>}
          </Card>
        </Col>
      </Row>

      <div className="step-footer">
        <Button icon={<ArrowLeftOutlined />} onClick={onBack}>上一步</Button>
        <Button type="primary" size="large" onClick={() => onNext(packagesParam)}>
          下一步：配置固件 <ArrowRightOutlined />
        </Button>
      </div>
    </div>
  )
}

/* ------------------------------ 第四步 ------------------------------ */

const MOCK_FILES = (archiveName, size) => [
  { path: 'etc/config/system', size: 412, type: 'file' },
  { path: 'etc/config/network', size: 1024, type: 'file' },
  { path: 'etc/banner', size: 1408, type: 'file' },
  { path: 'etc/uci-defaults/50-custom', size: 620, type: 'file' },
  { path: 'etc/rc.d/S99custom', size: 0, type: 'symlink' },
  { path: `etc/wct-archive/${archiveName}`, size: size || 2048, type: 'file' },
]

function Step4Config({ session, onBack, onNext }) {
  const { message } = AntdApp.useApp()
  const [form] = Form.useForm()
  const wifiEnabled = Form.useWatch('wifiEnabled', form)
  const lanEnabled = Form.useWatch('lanEnabled', form)
  const pppoeEnabled = Form.useWatch('pppoeEnabled', form)
  const [saved, setSaved] = useState(DEFAULT_CONFIG)
  const [saving, setSaving] = useState(false)
  const [files, setFiles] = useState([])
  const [archive, setArchive] = useState(null)
  const [uploading, setUploading] = useState(false)
  const uploadSeq = useRef(0)

  const script = useMemo(() => generateScript(saved), [saved])

  async function save(showTip = true) {
    let values
    try {
      values = await form.validateFields()
    } catch {
      return false
    }
    const cfg = {
      rootPassword: values.rootPassword || '',
      wifi: { enabled: !!wifiEnabled, ssid: values.wifiSsid || '', password: values.wifiPassword || '' },
      lan: { enabled: !!lanEnabled, ipaddr: values.lanIp || '', netmask: values.lanNetmask || '' },
      pppoe: { enabled: !!pppoeEnabled, username: values.pppoeUser || '', password: values.pppoePassword || '' },
    }
    setSaving(true)
    await sleep(400)
    setSaving(false)
    setSaved(cfg)
    if (showTip) message.success('配置已保存，已重新生成 files/etc/uci-defaults/99-wct-config')
    return true
  }

  async function next() {
    const ok = await save(false)
    if (ok) onNext()
  }

  function uploadFiles(file) {
    const lower = file.name.toLowerCase()
    const okExt = ['.zip', '.tar', '.gz', '.tgz', '.bz2', '.xz', '.zst'].some((e) => lower.endsWith(e))
    if (!okExt) {
      message.error('仅支持 .zip / .tar / .tar.gz / .tgz / .tar.bz2 / .tar.xz / .tar.zst 格式的配置包')
      return Upload.LIST_IGNORE
    }
    if (file.size > 512 * 1024 * 1024) {
      message.error('配置包大小不能超过 512MB')
      return Upload.LIST_IGNORE
    }
    doExtract(file)
    return false
  }

  async function doExtract(file) {
    const rid = ++uploadSeq.current
    setUploading(true)
    await sleep(650)
    if (uploadSeq.current !== rid) return
    setUploading(false)
    setFiles(MOCK_FILES(file.name, file.size))
    setArchive({ name: file.name, size: file.size, time: new Date().toLocaleTimeString('zh-CN', { hour12: false }) })
    message.success(`配置包已解压到 ${session.filesDir}（演示：解压前的旧内容已清空）`)
  }

  function clearFiles() {
    uploadSeq.current += 1
    setUploading(false)
    setFiles([])
    setArchive(null)
    message.success('已清空配置目录 files/（目录本身保留）')
  }

  const inputRule = (requiredMsg, extra) => ({
    validator: (_, value) => {
      const v = (value || '').trim()
      if (!v) return Promise.reject(new Error(requiredMsg))
      if (extra && !extra(v)) return Promise.reject(new Error('格式不正确'))
      return Promise.resolve()
    },
  })

  const fileColumns = [
    { title: '相对路径（相对 files/，即固件根目录）', dataIndex: 'path', render: (v, r) => <span className="mono small">{v}{r.type === 'symlink' && <Tag style={{ marginLeft: 6 }}>符号链接</Tag>}</span> },
    { title: '大小', dataIndex: 'size', width: 100, render: (v, r) => (r.type === 'symlink' ? '-' : formatBytes(v)) },
  ]

  return (
    <div>
      <Row gutter={14}>
        <Col xs={24} xl={13}>
          <Card size="small" title="固件配置（写入 files/etc/uci-defaults/99-wct-config，首次启动时生效）">
            <Form
              form={form}
              layout="vertical"
              initialValues={{
                rootPassword: '',
                wifiEnabled: false, wifiSsid: '', wifiPassword: '',
                lanEnabled: true, lanIp: '192.168.1.1', lanNetmask: '255.255.255.0',
                pppoeEnabled: false, pppoeUser: '', pppoePassword: '',
              }}
            >
              <div className="form-section-title">路由器 root 用户密码</div>
              <Row gutter={12}>
                <Col xs={24} md={12}>
                  <Form.Item name="rootPassword" label="root 密码（留空则不修改）" rules={[{ max: 64, message: '密码长度不能超过 64 个字符' }]}>
                    <Input.Password placeholder="留空表示首次启动不修改 root 密码" autoComplete="new-password" />
                  </Form.Item>
                </Col>
                <Col xs={24} md={12}>
                  <div className="hint" style={{ paddingTop: 30 }}>通过首次启动脚本执行 <span className="mono">passwd root</span> 设置，脚本执行后由系统自动删除。</div>
                </Col>
              </Row>

              <div className="form-section-title">WiFi</div>
              <Row gutter={12}>
                <Col xs={24} md={12}>
                  <Form.Item name="wifiEnabled" label="启用 WiFi 配置" valuePropName="checked" style={{ marginBottom: 8 }}>
                    <Switch checkedChildren="启用" unCheckedChildren="关闭" />
                  </Form.Item>
                </Col>
                <Col xs={24}>
                  <div className="hint" style={{ marginBottom: 10 }}>启用后对设备上所有 wifi-iface 生效（2.4G / 5G 使用同一 SSID 与密码），加密方式为 WPA2/WPA3 混合（sae-mixed）。没有无线网卡的固件会跳过。</div>
                </Col>
                {wifiEnabled && (
                  <>
                    <Col xs={24} md={10}>
                      <Form.Item name="wifiSsid" label="WiFi 名称（SSID）" rules={[inputRule('启用 WiFi 时请填写 SSID', (v) => v.length <= 32)]}>
                        <Input placeholder="1~32 个字符" />
                      </Form.Item>
                    </Col>
                    <Col xs={24} md={14}>
                      <Form.Item name="wifiPassword" label="WiFi 密码" rules={[inputRule('启用 WiFi 时请填写密码', (v) => v.length >= 8 && v.length <= 63), { min: 8, message: '密码至少 8 位' }]}>
                        <Input.Password placeholder="8~63 个字符" autoComplete="new-password" />
                      </Form.Item>
                    </Col>
                  </>
                )}
              </Row>

              <div className="form-section-title">LAN 口 IP 与子网掩码</div>
              <Row gutter={12}>
                <Col xs={24} md={12}>
                  <Form.Item name="lanEnabled" label="启用 LAN 配置" valuePropName="checked" style={{ marginBottom: 8 }}>
                    <Switch checkedChildren="启用" unCheckedChildren="关闭" />
                  </Form.Item>
                </Col>
                <Col xs={24}>
                  <div className="hint" style={{ marginBottom: 10 }}>设置 network.lan 的 ipaddr 与 netmask。与默认值（192.168.1.1 / 255.255.255.0）完全相同时不会写入脚本。</div>
                </Col>
                {lanEnabled && (
                  <>
                    <Col xs={24} md={12}>
                      <Form.Item name="lanIp" label="路由器 IP" rules={[inputRule('请填写路由器 IP', (v) => IPV4_RE.test(v))]}>
                        <Input placeholder="192.168.1.1" />
                      </Form.Item>
                    </Col>
                    <Col xs={24} md={12}>
                      <Form.Item name="lanNetmask" label="子网掩码" rules={[inputRule('请填写子网掩码', isNetmask)]}>
                        <Input placeholder="255.255.255.0" />
                      </Form.Item>
                    </Col>
                  </>
                )}
              </Row>

              <div className="form-section-title">WAN 口 PPPoE 拨号</div>
              <Row gutter={12}>
                <Col xs={24} md={12}>
                  <Form.Item name="pppoeEnabled" label="启用 PPPoE 拨号" valuePropName="checked" style={{ marginBottom: 8 }}>
                    <Switch checkedChildren="启用" unCheckedChildren="关闭" />
                  </Form.Item>
                </Col>
                <Col xs={24}>
                  <div className="hint" style={{ marginBottom: 10 }}>将 network.wan 的 proto 设为 pppoe 并写入账号密码，同时删除 wan 原有的静态 ipaddr / netmask。</div>
                </Col>
                {pppoeEnabled && (
                  <>
                    <Col xs={24} md={12}>
                      <Form.Item name="pppoeUser" label="PPPoE 用户名" rules={[inputRule('启用 PPPoE 时请填写用户名')]}>
                        <Input placeholder="宽带账号" autoComplete="off" />
                      </Form.Item>
                    </Col>
                    <Col xs={24} md={12}>
                      <Form.Item name="pppoePassword" label="PPPoE 密码" rules={[inputRule('启用 PPPoE 时请填写密码')]}>
                        <Input.Password placeholder="宽带密码" autoComplete="new-password" />
                      </Form.Item>
                    </Col>
                  </>
                )}
              </Row>

              <Button type="primary" icon={<UploadOutlined />} loading={saving} onClick={() => save(true)}>保存配置并生成脚本</Button>
            </Form>
          </Card>
        </Col>

        <Col xs={24} xl={11}>
          <Card size="small" title="脚本预览：files/etc/uci-defaults/99-wct-config" style={{ marginBottom: 14 }}>
            {script ? (
              <>
                <CodeBlock>{script}</CodeBlock>
                <div className="hint" style={{ marginTop: 8 }}>
                  脚本内容随「保存配置」更新；保存/上传配置包/开始编译前都会重新生成，权限 0755。所有值已做单引号安全转义，写入前还会执行 <span className="mono">sh -n</span> 语法检查。
                </div>
              </>
            ) : (
              <div className="hint">当前没有需要写入的配置（LAN 为默认值且其他项未启用/留空），不会生成 99-wct-config。</div>
            )}
          </Card>

          <Card
            size="small"
            title="配置文件包（解压到 FILES 目录：工作目录下的 files/）"
            extra={<Button danger size="small" disabled={!files.length && !archive} onClick={clearFiles}>清空配置目录</Button>}
          >
            <Upload.Dragger
              accept=".zip,.tar,.gz,.tgz,.bz2,.xz,.zst"
              showUploadList={false}
              beforeUpload={uploadFiles}
              disabled={uploading}
            >
              <p className="ant-upload-drag-icon">{uploading ? <UploadOutlined spin /> : <InboxOutlined />}</p>
              <p className="ant-upload-text">{uploading ? '正在解压配置包…' : '点击或拖拽上传配置文件包'}</p>
              <p className="ant-upload-hint small">支持 .zip / .tar / .tar.gz / .tgz / .tar.bz2 / .tar.xz / .tar.zst，≤ 512MB；包内路径即固件根路径</p>
            </Upload.Dragger>
            <div className="hint" style={{ margin: '8px 0' }}>
              重复上传会先清空 files/ 再解压；压缩包内的 etc/uci-defaults/99-wct-config 会被 WCT 配置覆盖；不允许绝对路径、<span className="mono">..</span> 与越界链接。
            </div>
            {archive && (
              <Alert
                type="info"
                showIcon
                style={{ marginBottom: 10 }}
                message={<span>当前配置包：<span className="mono">{archive.name}</span>（{formatBytes(archive.size)}，{archive.time}）</span>}
                description={<span>已解压到 <span className="mono">{session.filesDir}</span>，共 {files.length} 个条目（演示数据）。</span>}
              />
            )}
            <Table
              size="small"
              rowKey="path"
              columns={fileColumns}
              dataSource={files}
              pagination={false}
              locale={{ emptyText: 'files/ 目录当前为空' }}
            />
          </Card>
        </Col>
      </Row>

      <div className="step-footer">
        <Button icon={<ArrowLeftOutlined />} onClick={onBack}>上一步</Button>
        <Button type="primary" size="large" loading={saving} onClick={next}>
          下一步：编译与下载 <ArrowRightOutlined />
        </Button>
      </div>
    </div>
  )
}

/* ------------------------------ 第五步 ------------------------------ */

const INITIAL_IMAGES = [
  { name: 'openwrt-25.12.7-x86-64-generic-squashfs-combined-efi.img.gz', size: 13281895, mtime: '2026-12-28 21:14' },
  { name: 'openwrt-25.12.7-x86-64-generic-ext4-combined-efi.img.gz', size: 14520110, mtime: '2026-12-28 21:14' },
  { name: 'openwrt-24.10.8-x86-64-generic-squashfs-combined-efi.img.gz', size: 11940233, mtime: '2026-12-27 16:02' },
]

function nowTime() {
  const d = new Date()
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

function Step5Build({ session, reposSummary, packagesParam, onBack }) {
  const { message } = AntdApp.useApp()
  const [buildState, setBuildState] = useState('idle')
  const [logs, setLogs] = useState([])
  const [images, setImages] = useState(INITIAL_IMAGES)
  const [startedAt, setStartedAt] = useState(null)
  const [endedAt, setEndedAt] = useState(null)
  const [exitCode, setExitCode] = useState(null)
  const [follow, setFollow] = useState(true)
  const [pkgParam, setPkgParam] = useState(packagesParam || '')
  const logRef = useRef(null)
  const runRef = useRef(0)

  useEffect(() => { setPkgParam(packagesParam || '') }, [packagesParam])
  useEffect(() => {
    if (!follow || !logRef.current) return
    logRef.current.scrollTop = logRef.current.scrollHeight
  }, [logs, follow])

  async function startBuild() {
    if (buildState === 'running') return
    const rid = ++runRef.current
    const { cmd, lines, images: newNames } = buildScript(session, pkgParam)
    setBuildState('running')
    setLogs([`$ ${cmd}`])
    setStartedAt(new Date())
    setEndedAt(null)
    setExitCode(null)
    setFollow(true)
    for (let i = 1; i < lines.length; i++) {
      let delay = 110
      if (lines[i].startsWith('Downloading')) delay = 380
      else if (lines[i].startsWith('Installing package')) delay = 700
      else if (lines[i].includes('Generating') || lines[i].includes('Building images')) delay = 600
      await sleep(delay)
      if (runRef.current !== rid) return
      setLogs((prev) => [...prev, lines[i]])
    }
    await sleep(400)
    if (runRef.current !== rid) return
    setExitCode(0)
    setEndedAt(new Date())
    setBuildState('success')
    setImages((prev) => [
      ...newNames.map((name) => ({ name, size: 8_000_000 + (parseInt(hashHex(name, 6), 16) % 7_000_000), mtime: nowTime(), isNew: true })),
      ...prev.map((p) => ({ ...p, isNew: false })),
    ])
    message.success('编译成功，产物已复制到 /bwrtimages（演示模拟）')
  }

  function download(img) {
    const blob = new Blob([`WCT 演示文件：${img.name}\n\n这是演示页面生成的占位内容，不是真实固件。\n真实环境中此处为 ImageBuilder 编译产物。\n`], { type: 'application/octet-stream' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = img.name
    document.body.appendChild(a)
    a.click()
    a.remove()
    setTimeout(() => URL.revokeObjectURL(url), 2000)
  }

  const running = buildState === 'running'
  const statusTag = buildState === 'idle'
    ? <Tag>未开始</Tag>
    : buildState === 'running'
      ? <Tag color="processing">编译中…</Tag>
      : <Tag color="success">编译成功（退出码 {exitCode}）</Tag>

  const elapsed = startedAt ? Math.max(0, Math.round(((endedAt || new Date()) - startedAt) / 1000)) : 0
  const imagesColumns = [
    {
      title: '/bwrtimages 文件',
      dataIndex: 'name',
      render: (v, r) => (
        <Space size={6} wrap>
          <a onClick={() => download(r)} className="mono">{v}</a>
          {r.isNew && <Tag color="green">新</Tag>}
        </Space>
      ),
    },
    { title: '大小', dataIndex: 'size', width: 110, render: (v) => formatBytes(v) },
    { title: '修改时间', dataIndex: 'mtime', width: 150 },
    {
      title: '操作',
      width: 90,
      render: (_, r) => <Button type="link" size="small" icon={<DownloadOutlined />} onClick={() => download(r)}>下载</Button>,
    },
  ]

  return (
    <div>
      <Card size="small" style={{ marginBottom: 14 }}>
        <Descriptions
          size="small"
          column={{ xs: 1, md: 2, xl: 3 }}
          items={[
            { key: 'm', label: '型号', children: `${session.profileTitle}（${session.profile}）` },
            { key: 't', label: 'target / 架构', children: <span className="mono">{session.target} / {session.arch}</span> },
            { key: 'v', label: '版本', children: `${sourceOf(session.source).name} ${session.version}（${session.generation}）` },
            { key: 'w', label: '工作目录', children: <span className="mono small">{session.workDir}</span> },
            { key: 'f', label: 'FILES 参数', children: <span className="mono small">{session.filesDir}</span> },
            { key: 'r', label: '软件源', children: reposSummary ? `${reposSummary.presetCount} 个预设 + ${reposSummary.customCount} 个自定义（${reposSummary.repoFile}，${reposSummary.keyCount} 个新 key）` : '未应用任何软件源' },
            { key: 'p', label: 'PACKAGES 参数', span: 3, children: <span className="mono small break">{pkgParam ? `PACKAGES="${pkgParam}"` : 'PACKAGES=""（未修改预装软件）'}</span> },
          ]}
        />
        <div style={{ marginTop: 12 }}>
          <Space wrap>
            <Input
              style={{ width: 420, maxWidth: '100%' }}
              placeholder='可选：填入第三步的 PACKAGES 增量，例如 luci-app-passwall -dnsmasq'
              value={pkgParam}
              disabled={running}
              onChange={(e) => setPkgParam(e.target.value)}
            />
            <Button
              type="primary"
              size="large"
              icon={<PlayCircleOutlined />}
              loading={running}
              onClick={startBuild}
            >
              {running ? '正在编译…' : buildState === 'success' ? '再次编译' : '开始编译'}
            </Button>
            <span>{statusTag}</span>
            {startedAt && <span className="hint">耗时 {elapsed}s</span>}
          </Space>
          <div className="hint" style={{ marginTop: 8 }}>
            执行 <span className="mono">make -j4 image PROFILE={session.profile} PACKAGES="…" FILES="{session.filesDir}" BIN_DIR="{session.binDir}"</span>；同一时间只允许一个编译任务，编译成功后产物自动复制到 <span className="mono">/bwrtimages</span>（同名覆盖）。
          </div>
        </div>
      </Card>

      <Card
        size="small"
        title="实时输出"
        style={{ marginBottom: 14 }}
        extra={
          <Space>
            <span className="hint">自动跟随</span>
            <Switch size="small" checked={follow} onChange={setFollow} />
            {!follow && running && <Button size="small" onClick={() => setFollow(true)}>回到底部</Button>}
          </Space>
        }
      >
        <div className="log-view" ref={logRef} onScroll={(e) => {
          const el = e.currentTarget
          const nearBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 24
          if (!nearBottom && follow) setFollow(false)
        }}>
          {logs.length ? logs.map((line, i) => (
            <div key={i} className={`log-line ${/error|failed|warning/i.test(line) ? 'warn' : ''}`}>
              <span className="log-no">{String(i + 1).padStart(3, '0')}</span>{line}
            </div>
          )) : (
            <div className="log-placeholder">点击「开始编译」后，stdout 与 stderr 会逐行实时显示在这里，并同步写入 .wct/logs/build-yyyyMMdd-HHmmss.log</div>
          )}
        </div>
        {buildState === 'success' && (
          <Alert
            style={{ marginTop: 10 }}
            type="success"
            showIcon
            message="编译完成，退出码 0"
            description={<span>产物已复制到 /bwrtimages：{images.filter((i) => i.isNew).length} 个文件（演示环境仅更下列表，下载内容为占位文本）。</span>}
          />
        )}
      </Card>

      <Card size="small" title={<>/bwrtimages 下载列表 <span className="muted">（点击文件名即可下载）</span></>}>
        <Table rowKey="name" size="small" columns={imagesColumns} dataSource={images} pagination={false} />
      </Card>

      <div className="step-footer">
        <Button icon={<ArrowLeftOutlined />} onClick={onBack} disabled={running}>上一步</Button>
        <span className="hint">返回上一步修改不会影响已生成的 /bwrtimages 文件。</span>
      </div>
    </div>
  )
}

/* ------------------------------ 向导容器 ------------------------------ */

const STEP_ITEMS = [
  { title: '选择 ImageBuilder', description: '发行版 / 版本 / 型号' },
  { title: '自定义软件源', description: '预设源 + 自定义源' },
  { title: '软件选择', description: '预装 / 可选 / 上传' },
  { title: '配置固件', description: '密码 / 网络 / 配置文件包' },
  { title: '编译与下载', description: '实时日志 / 产物下载' },
]

function Wizard() {
  const { message } = AntdApp.useApp()
  const [session, setSession] = useState(null)
  const [step, setStep] = useState(1)
  const [maxStep, setMaxStep] = useState(1)
  const [demoKey, setDemoKey] = useState(0)
  const [flowKey, setFlowKey] = useState(0)
  const [reposSummary, setReposSummary] = useState(null)
  const [packagesParam, setPackagesParam] = useState('')

  function handlePrepared(sess) {
    setSession(sess)
    setReposSummary(null)
    setPackagesParam('')
    setFlowKey((k) => k + 1)
    setMaxStep(2)
    setStep(1)
  }

  function resetDemo() {
    setSession(null)
    setReposSummary(null)
    setPackagesParam('')
    setStep(1)
    setMaxStep(1)
    setDemoKey((k) => k + 1)
    setFlowKey((k) => k + 1)
    message.info('已重置演示')
  }

  function goto(nextStep, minReach) {
    if (minReach) setMaxStep((m) => Math.max(m, minReach))
    setStep(nextStep)
  }

  return (
    <div className="app-shell">
      <header className="app-header">
        <div>
          <div className="brand">
            <span className="brand-mark">WCT</span>
            <span className="brand-name">OpenWrt Customization Tools</span>
            <Tag color="purple">交互演示</Tag>
          </div>
          <div className="brand-sub">OpenWrt / ImmortalWrt ImageBuilder 固件定制编译工具 · 前端 React + Ant Design · 后端 Go + Gin</div>
        </div>
        <Space wrap>
          {session ? (
            <Tag color="blue" className="mono workdir-tag" icon={<UploadOutlined />}>工作目录 {session.workDir}</Tag>
          ) : (
            <Tag className="workdir-tag">尚未选择 ImageBuilder</Tag>
          )}
          <Button icon={<ReloadOutlined />} onClick={resetDemo}>重置演示</Button>
        </Space>
      </header>

      <Alert
        type="warning"
        showIcon
        style={{ marginBottom: 14 }}
        message="演示模式：页面中的所有版本、型号、软件目录、软件源、配置包与编译日志均为浏览器内的模拟数据，不会访问真实下载站，也不会调用 ImageBuilder。"
      />

      <Card size="small" style={{ marginBottom: 14 }}>
        <Steps
          current={step - 1}
          onChange={(idx) => { if (idx + 1 <= maxStep) setStep(idx + 1) }}
          items={STEP_ITEMS.map((it, i) => ({ ...it, disabled: i + 1 > maxStep }))}
          size="small"
        />
      </Card>

      <div style={{ display: step === 1 ? 'block' : 'none' }}>
        <Step1ImageBuilder key={`s1-${demoKey}`} session={session} onPrepared={handlePrepared} onNext={() => goto(2, 2)} />
      </div>

      {session && (
        <div key={`flow-${flowKey}`}>
          <div style={{ display: step === 2 ? 'block' : 'none' }}>
            <Step2Repositories
              session={session}
              onBack={() => setStep(1)}
              onNext={() => goto(3, 3)}
              onApplied={setReposSummary}
            />
          </div>
          <div style={{ display: step === 3 ? 'block' : 'none' }}>
            <Step3Software
              session={session}
              onBack={() => setStep(2)}
              onNext={(param) => { setPackagesParam(param); goto(4, 4) }}
            />
          </div>
          <div style={{ display: step === 4 ? 'block' : 'none' }}>
            <Step4Config session={session} onBack={() => setStep(3)} onNext={() => goto(5, 5)} />
          </div>
          <div style={{ display: step === 5 ? 'block' : 'none' }}>
            <Step5Build session={session} reposSummary={reposSummary} packagesParam={packagesParam} onBack={() => setStep(4)} />
          </div>
        </div>
      )}

      <footer className="app-footer">
        固定目录：<span className="mono">/bwrtbuilder</span>（工作目录 / 缓存）与 <span className="mono">/bwrtimages</span>（产物下载） ·
        完整需求见 <span className="mono">docs/requirements.md</span>，开发设计见 <span className="mono">docs/design.md</span>
      </footer>
    </div>
  )
}

export default function App() {
  return (
    <ConfigProvider
      locale={zhCN}
      theme={{
        token: {
          colorPrimary: '#1677ff',
          borderRadius: 8,
          fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif',
        },
      }}
    >
      <AntdApp>
        <Wizard />
      </AntdApp>
    </ConfigProvider>
  )
}

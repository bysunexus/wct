import React, { useEffect, useState } from 'react'
import {
  Alert,
  App as AntdApp,
  Button,
  Card,
  Col,
  Divider,
  Form,
  Input,
  InputNumber,
  Popconfirm,
  Row,
  Space,
  Spin,
  Switch,
  Tag,
  Upload,
} from 'antd'
import {
  ArrowLeftOutlined,
  ArrowRightOutlined,
  ClearOutlined,
  InboxOutlined,
  SaveOutlined,
} from '@ant-design/icons'
import { api, ApiError, errorText } from '../api/client'
import type { Config, ConfigView } from '../api/types'
import { useWizard } from '../state/WizardContext'
import { CodeBlock, formatBytes } from '../components/common'

interface Props {
  onBack: () => void
  onNext: () => void
}

interface FormValues {
  rootfsPartsize: number
  rootPassword: string
  wifi: { enabled: boolean; ssid: string; password: string }
  lan: { enabled: boolean; ipaddr: string; netmask: string }
  pppoe: { enabled: boolean; username: string; password: string }
}

const DEFAULTS: FormValues = {
  rootfsPartsize: 1024,
  rootPassword: '',
  wifi: { enabled: false, ssid: '', password: '' },
  lan: { enabled: false, ipaddr: '192.168.1.1', netmask: '255.255.255.0' },
  pppoe: { enabled: false, username: '', password: '' },
}

function fromConfig(c: Config | undefined): FormValues {
  if (!c) return DEFAULTS
  return {
    rootfsPartsize: c.rootfsPartsize && c.rootfsPartsize > 0 ? c.rootfsPartsize : 1024,
    rootPassword: c.rootPassword || '',
    wifi: { enabled: !!c.wifi?.enabled, ssid: c.wifi?.ssid || '', password: c.wifi?.password || '' },
    lan: { enabled: !!c.lan?.enabled, ipaddr: c.lan?.ipaddr || '192.168.1.1', netmask: c.lan?.netmask || '255.255.255.0' },
    pppoe: { enabled: !!c.pppoe?.enabled, username: c.pppoe?.username || '', password: c.pppoe?.password || '' },
  }
}

function toConfig(v: FormValues): Config {
  return {
    rootfsPartsize: Number(v.rootfsPartsize) || 0,
    rootPassword: v.rootPassword || '',
    wifi: { enabled: !!v.wifi?.enabled, ssid: v.wifi?.ssid || '', password: v.wifi?.password || '' },
    lan: { enabled: !!v.lan?.enabled, ipaddr: v.lan?.ipaddr || '', netmask: v.lan?.netmask || '' },
    pppoe: { enabled: !!v.pppoe?.enabled, username: v.pppoe?.username || '', password: v.pppoe?.password || '' },
  }
}

export default function Step4Config({ onBack, onNext }: Props) {
  const { message } = AntdApp.useApp()
  const { session, refreshSession } = useWizard()
  const sid = session?.id || ''
  const [form] = Form.useForm<FormValues>()
  const [view, setView] = useState<ConfigView | null>(null)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [uploading, setUploading] = useState(false)
  const [clearing, setClearing] = useState(false)
  const [error, setError] = useState('')
  const [fieldErrs, setFieldErrs] = useState<Record<string, string>>({})

  const wifiEnabled = Form.useWatch(['wifi', 'enabled'], form)
  const lanEnabled = Form.useWatch(['lan', 'enabled'], form)
  const pppoeEnabled = Form.useWatch(['pppoe', 'enabled'], form)

  useEffect(() => {
    let alive = true
    if (!sid) return
    setLoading(true)
    api
      .getConfig(sid)
      .then((v) => {
        if (!alive) return
        setView(v)
        form.setFieldsValue(fromConfig(v.config))
      })
      .catch((e) => alive && setError(errorText(e)))
      .finally(() => alive && setLoading(false))
    return () => {
      alive = false
    }
  }, [sid, form])

  async function save(thenNext: boolean) {
    if (!sid) return
    setError('')
    setFieldErrs({})
    let values: FormValues
    try {
      values = await form.validateFields()
    } catch {
      message.warning('请先修正表单中标红的字段')
      return
    }
    setSaving(true)
    try {
      const v = await api.putConfig(sid, toConfig(values))
      setView(v)
      form.setFieldsValue(fromConfig(v.config))
      refreshSession()
      message.success('配置已保存，99-wct-config 已重新生成')
      if (thenNext) onNext()
    } catch (e) {
      if (e instanceof ApiError) {
        const fields = (e.details as { fields?: Record<string, string> } | undefined)?.fields
        if (fields) setFieldErrs(fields)
        setError(e.message)
      } else {
        setError(errorText(e))
      }
      message.error('保存配置失败')
    } finally {
      setSaving(false)
    }
  }

  async function handleUpload(file: File) {
    if (!sid) return
    const lower = file.name.toLowerCase()
    if (!/\.(zip|tar|tar\.gz|tgz|tar\.xz|txz)$/.test(lower)) {
      message.error('配置文件包仅支持 .zip / .tar / .tar.gz / .tgz / .tar.xz 格式')
      return
    }
    setUploading(true)
    setError('')
    try {
      const v = await api.uploadConfigFiles(sid, file)
      setView(v)
      refreshSession()
      message.success('配置文件包已上传并解压到 files/（原有内容已清空）')
    } catch (e) {
      setError(errorText(e))
      message.error('上传配置文件包失败')
    } finally {
      setUploading(false)
    }
  }

  async function clearFiles() {
    if (!sid) return
    setClearing(true)
    setError('')
    try {
      const v = await api.clearConfigFiles(sid)
      setView(v)
      refreshSession()
      message.success('已清空 files/ 目录')
    } catch (e) {
      setError(errorText(e))
      message.error('清空 files/ 目录失败')
    } finally {
      setClearing(false)
    }
  }

  function fieldError(name: string) {
    return fieldErrs[name] || undefined
  }

  if (!session) {
    return <Alert type="warning" showIcon message="请先完成第一步：选择并下载 ImageBuilder" />
  }

  const files = view?.files || []
  const total = view?.total || 0

  return (
    <Spin spinning={loading}>
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 14 }}
        message="配置会写入 files/etc/uci-defaults/99-wct-config，在固件首次启动时一次性应用（root 密码、WiFi、LAN、PPPoE）"
        description={
          <span>
            所有项均可留空不配置。WiFi / LAN / PPPoE 需先打开开关后填写对应内容，开关关闭时不会写入对应配置。
            配置文件包会解压到编译参数 <span className="mono">FILES</span> 指向的{' '}
            <span className="mono">{session.filesDir || 'files'}</span> 目录；重复上传会先清空该目录再解压。
          </span>
        }
      />

      {error && (
        <Alert
          type="error"
          showIcon
          closable
          onClose={() => setError('')}
          style={{ marginBottom: 14 }}
          message="操作失败"
          description={<div style={{ whiteSpace: 'pre-line' }}>{error}</div>}
        />
      )}

      <Row gutter={14}>
        <Col xs={24} xl={14}>
          <Card size="small" title="基础与网络配置" style={{ marginBottom: 14 }}>
            <Form form={form} layout="vertical" initialValues={DEFAULTS} requiredMark={false}>
              <Divider orientation="left" plain style={{ marginTop: 0 }}>
                固件大小
              </Divider>
              <Form.Item
                label="固件大小（ROOTFS_PARTSIZE）"
                name="rootfsPartsize"
                rules={[
                  { required: true, message: '请填写固件大小' },
                  { type: 'number', min: 1, max: 65536, message: '固件大小需为 1～65536 之间的整数（MiB）' },
                ]}
                validateStatus={fieldError('rootfsPartsize') ? 'error' : undefined}
                help={fieldError('rootfsPartsize') || '根文件系统分区大小，单位 MiB；编译时作为 ROOTFS_PARTSIZE 参数传入，默认 1024'}
              >
                <InputNumber
                  min={1}
                  max={65536}
                  precision={0}
                  step={1}
                  addonAfter="MiB"
                  placeholder="1024"
                  style={{ width: '100%', maxWidth: 280 }}
                />
              </Form.Item>

              <Divider orientation="left" plain>
                root 用户
              </Divider>
              <Form.Item
                label="root 密码"
                name="rootPassword"
                validateStatus={fieldError('rootPassword') ? 'error' : undefined}
                help={fieldError('rootPassword') || '留空则不修改固件默认 root 密码；不超过 64 个字符'}
              >
                <Input.Password placeholder="留空表示不修改" autoComplete="new-password" maxLength={64} />
              </Form.Item>

              <Divider orientation="left" plain>
                WiFi（无线名称与密码）
              </Divider>
              <Form.Item label="启用 WiFi 配置" name={['wifi', 'enabled']} valuePropName="checked" style={{ marginBottom: 10 }}>
                <Switch checkedChildren="启用" unCheckedChildren="关闭" />
              </Form.Item>
              <Row gutter={12}>
                <Col xs={24} md={10}>
                  <Form.Item
                    label="WiFi 名称（SSID）"
                    name={['wifi', 'ssid']}
                    rules={wifiEnabled ? [{ required: true, message: '启用 WiFi 时必须填写 SSID' }] : []}
                    validateStatus={fieldError('wifi.ssid') ? 'error' : undefined}
                    help={fieldError('wifi.ssid')}
                  >
                    <Input disabled={!wifiEnabled} placeholder="1～32 字节" maxLength={32} />
                  </Form.Item>
                </Col>
                <Col xs={24} md={14}>
                  <Form.Item
                    label="WiFi 密码"
                    name={['wifi', 'password']}
                    rules={wifiEnabled ? [{ required: true, message: '启用 WiFi 时必须填写密码' }] : []}
                    validateStatus={fieldError('wifi.password') ? 'error' : undefined}
                    help={fieldError('wifi.password') || '8～63 个字符'}
                  >
                    <Input.Password disabled={!wifiEnabled} placeholder="至少 8 位" autoComplete="new-password" maxLength={63} />
                  </Form.Item>
                </Col>
              </Row>

              <Divider orientation="left" plain>
                LAN（路由器 IP 与子网掩码）
              </Divider>
              <Form.Item label="修改 LAN 配置" name={['lan', 'enabled']} valuePropName="checked" style={{ marginBottom: 10 }}>
                <Switch checkedChildren="启用" unCheckedChildren="关闭" />
              </Form.Item>
              <Row gutter={12}>
                <Col xs={24} md={12}>
                  <Form.Item
                    label="路由器 IP 地址"
                    name={['lan', 'ipaddr']}
                    rules={lanEnabled ? [{ required: true, message: '启用 LAN 配置时必须填写 IP 地址' }] : []}
                    validateStatus={fieldError('lan.ipaddr') ? 'error' : undefined}
                    help={fieldError('lan.ipaddr')}
                  >
                    <Input disabled={!lanEnabled} placeholder="192.168.1.1" />
                  </Form.Item>
                </Col>
                <Col xs={24} md={12}>
                  <Form.Item
                    label="子网掩码"
                    name={['lan', 'netmask']}
                    rules={lanEnabled ? [{ required: true, message: '启用 LAN 配置时必须填写子网掩码' }] : []}
                    validateStatus={fieldError('lan.netmask') ? 'error' : undefined}
                    help={fieldError('lan.netmask')}
                  >
                    <Input disabled={!lanEnabled} placeholder="255.255.255.0" />
                  </Form.Item>
                </Col>
              </Row>

              <Divider orientation="left" plain>
                WAN 口 PPPoE 拨号
              </Divider>
              <Form.Item label="启用 PPPoE 拨号配置" name={['pppoe', 'enabled']} valuePropName="checked" style={{ marginBottom: 10 }}>
                <Switch checkedChildren="启用" unCheckedChildren="关闭" />
              </Form.Item>
              <Row gutter={12}>
                <Col xs={24} md={12}>
                  <Form.Item
                    label="拨号用户名"
                    name={['pppoe', 'username']}
                    rules={pppoeEnabled ? [{ required: true, whitespace: true, message: '启用 PPPoE 时必须填写拨号用户名' }] : []}
                    validateStatus={fieldError('pppoe.username') ? 'error' : undefined}
                    help={fieldError('pppoe.username')}
                  >
                    <Input disabled={!pppoeEnabled} placeholder="宽带账号" autoComplete="off" maxLength={128} />
                  </Form.Item>
                </Col>
                <Col xs={24} md={12}>
                  <Form.Item
                    label="拨号密码"
                    name={['pppoe', 'password']}
                    rules={pppoeEnabled ? [{ required: true, message: '启用 PPPoE 时必须填写拨号密码' }] : []}
                    validateStatus={fieldError('pppoe.password') ? 'error' : undefined}
                    help={fieldError('pppoe.password')}
                  >
                    <Input.Password disabled={!pppoeEnabled} placeholder="宽带密码" autoComplete="new-password" maxLength={128} />
                  </Form.Item>
                </Col>
              </Row>

              <Space style={{ marginTop: 4 }}>
                <Button icon={<SaveOutlined />} loading={saving} onClick={() => save(false)}>
                  保存配置
                </Button>
                <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={() => save(true)}>
                  保存并进入下一步 <ArrowRightOutlined />
                </Button>
              </Space>
            </Form>
          </Card>
        </Col>

        <Col xs={24} xl={10}>
          <Card size="small" title="配置文件包（FILES）" style={{ marginBottom: 14 }}>
            <Upload.Dragger
              accept=".zip,.tar,.gz,.tgz,.xz"
              multiple={false}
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
              <p className="ant-upload-text">点击或拖拽配置文件包到此处上传</p>
              <p className="ant-upload-hint">支持 zip / tar / tar.gz / tgz / tar.xz；上传后解压到 files/ 目录（覆盖原有内容）</p>
            </Upload.Dragger>
            {uploading && (
              <div style={{ marginTop: 8 }}>
                <Spin size="small" /> <span className="hint">正在上传并解压…</span>
              </div>
            )}
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginTop: 12 }}>
              <Space>
                <Tag color="blue">files/ 中共 {total} 项</Tag>
              </Space>
              <Popconfirm
                title="清空 files/ 目录中的所有内容？"
                description="清空后可重新上传配置文件包，此操作不可撤销。"
                okText="清空"
                cancelText="取消"
                okButtonProps={{ danger: true }}
                onConfirm={clearFiles}
              >
                <Button danger size="small" icon={<ClearOutlined />} loading={clearing} disabled={uploading || total === 0}>
                  清空配置目录
                </Button>
              </Popconfirm>
            </div>
            {!files.length ? (
              <div className="hint" style={{ marginTop: 8 }}>
                files/ 目录当前为空。也可以不上传配置文件包，仅使用上面的表单配置。
              </div>
            ) : (
              <div className="file-list" style={{ marginTop: 8 }}>
                <table style={{ width: '100%' }}>
                  <tbody>
                    {files.map((f) => (
                      <tr key={f.path}>
                        <td className="mono small break">{f.path}</td>
                        <td className="muted small" style={{ whiteSpace: 'nowrap', width: 70 }}>
                          {f.type === 'dir' ? '目录' : f.type === 'symlink' ? '链接' : formatBytes(f.size)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                {total > files.length && (
                  <div className="hint" style={{ marginTop: 6 }}>
                    仅显示前 {files.length} 项（共 {total} 项）。
                  </div>
                )}
              </div>
            )}
          </Card>

          <Card size="small" title="配置脚本预览（99-wct-config）">
            <CodeBlock>{view?.script || '（尚未生成）'}</CodeBlock>
          </Card>
        </Col>
      </Row>

      <div className="step-footer">
        <Button icon={<ArrowLeftOutlined />} onClick={onBack}>
          上一步
        </Button>
        <Button type="primary" size="large" icon={<SaveOutlined />} loading={saving} onClick={() => save(true)}>
          保存并进入下一步 <ArrowRightOutlined />
        </Button>
      </div>
    </Spin>
  )
}

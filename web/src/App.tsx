import React, { useEffect } from 'react'
import { ConfigProvider, App as AntdApp, Spin, Steps, Tag, Tooltip } from 'antd'
import zhCN from 'antd/locale/zh_CN'
import { WizardProvider, useWizard } from './state/WizardContext'
import Step1ImageBuilder from './steps/Step1ImageBuilder'
import Step2Repositories from './steps/Step2Repositories'
import Step3Software from './steps/Step3Software'
import Step4Config from './steps/Step4Config'
import Step5Build from './steps/Step5Build'

const STEP_ITEMS = [
  { title: '选择镜像' },
  { title: '软件源' },
  { title: '软件选择' },
  { title: '固件配置' },
  { title: '编译与下载' },
]

function Shell() {
  const { session, step, setStep, maxAllowed, restoring } = useWizard()

  // 没有会话时只允许停留在第一步
  useEffect(() => {
    if (!restoring && !session && step !== 1) setStep(1)
  }, [restoring, session, step, setStep])

  // 会话恢复后如果当前步骤超过允许范围，拉回到允许的最远步骤
  useEffect(() => {
    if (!restoring && session && step > maxAllowed) setStep(maxAllowed)
  }, [restoring, session, step, maxAllowed, setStep])

  const currentStep = session ? Math.max(1, Math.min(5, step)) : 1

  return (
    <div className="app-shell">
      <header className="app-header">
        <div className="topbar">
          <div className="topbar-inner">
            <div className="topbar-left">
              <div className="brand">
                <div className="brand-mark">W</div>
                <div className="brand-text">
                  <div className="brand-title">WCT</div>
                  <div className="brand-sub">OpenWrt Customization Tools · ImageBuilder 在线定制固件</div>
                </div>
              </div>
            </div>
            <div className="topbar-right">
              {session && (
                <>
                  <Tag color="blue">{session.source === 'immortalwrt' ? 'ImmortalWrt' : 'OpenWrt'}</Tag>
                  <Tag>{session.version}</Tag>
                  <Tooltip
                    title={`型号：${session.profileTitle || session.profile}（profile: ${session.profile}${session.target ? ` · target: ${session.target}` : ''}）`}
                  >
                    <Tag color="purple" className="model-tag">
                      {session.profileTitle || session.profile}
                    </Tag>
                  </Tooltip>
                  <Tooltip title="本次编译工作目录">
                    <span className="workdir-tag mono">{session.workDir || '准备中…'}</span>
                  </Tooltip>
                </>
              )}
            </div>
          </div>
        </div>
        <div className="step-bar">
          <Steps
            size="small"
            current={currentStep - 1}
            items={STEP_ITEMS}
            onChange={(idx) => {
              const target = idx + 1
              if (target === 1 || (session && target <= maxAllowed)) setStep(target)
            }}
          />
        </div>
      </header>

      <main className="page">
        {restoring ? (
          <div style={{ textAlign: 'center', padding: '80px 0' }}>
            <Spin size="large" />
            <div className="hint" style={{ marginTop: 12 }}>
              正在恢复上次的编译会话…
            </div>
          </div>
        ) : (
          <>
            {currentStep === 1 && <Step1ImageBuilder onNext={() => setStep(2)} />}
            {currentStep === 2 && session && <Step2Repositories onBack={() => setStep(1)} onNext={() => setStep(3)} />}
            {currentStep === 3 && session && <Step3Software onBack={() => setStep(2)} onNext={() => setStep(4)} />}
            {currentStep === 4 && session && <Step4Config onBack={() => setStep(3)} onNext={() => setStep(5)} />}
            {currentStep === 5 && session && <Step5Build onBack={() => setStep(4)} />}
          </>
        )}
      </main>

      <footer className="app-footer">WCT · OpenWrt Customization Tools</footer>
    </div>
  )
}

export default function App() {
  return (
    <ConfigProvider
      locale={zhCN}
      theme={{
        token: {
          colorPrimary: '#2563eb',
          borderRadius: 8,
          fontFamily:
            "-apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', 'Helvetica Neue', Arial, sans-serif",
        },
      }}
    >
      <AntdApp>
        <WizardProvider>
          <Shell />
        </WizardProvider>
      </AntdApp>
    </ConfigProvider>
  )
}

# WCT 演示页（交互原型）

纯前端 mock 的 WCT（OpenWrt Customization Tools）五步向导演示，不依赖后端，不访问真实下载站，不调用 ImageBuilder。

## 运行

```bash
# 开发模式（热更新）
npm install
npm run dev        # http://127.0.0.1:5173

# 或构建后用静态服务预览
npm run build
npm run preview    # http://127.0.0.1:4173
```

也可以用任意静态服务器托管 `dist/`（`base: './'`，可放子目录）。

## 演示覆盖范围

| 步骤 | 演示内容 |
|---|---|
| 1 选择并下载 ImageBuilder | OpenWrt / ImmortalWrt 切换，仅 24.10 / 25.12 正式版；94 个内置型号的搜索与虚拟列表；型号详情（target / profile / 架构 / 默认包 / 设备包）；下载进度（下载 → 校验 → 解压 → make info）与工作目录 `/bwrtbuilder/{yyyyMMdd}-{crc32}` 生成 |
| 2 自定义软件源 | dllkids / eamonxg 预设按代际（apk 25.12 / opkg 24.10）生成仓库行与 key；自定义源可增删、代际不一致会拦截；应用后展示 repositories 内容与 keys 预览 |
| 3 软件选择 | 已选软件（预装标签点击切换为 `-包名` 剔除态；新增标签可点击移除）、可搜索可选软件（按名称/描述/类型）、自定义软件包上传（按代际解析包名、可删除）、PACKAGES 参数预览 |
| 4 配置固件 | root 密码、WiFi（SSID/密码，sae-mixed）、LAN IP/掩码、PPPoE；实时生成 `files/etc/uci-defaults/99-wct-config` 脚本预览；配置包上传与清空配置目录 |
| 5 编译与下载 | 摘要信息、实时逐行日志、自动跟随开关、模拟编译成功后的 `/bwrtimages` 链接列表（下载为占位文件） |

页面右上角「重置演示」可回到初始状态。

## 文件

- `src/mock.js`：全部 mock 数据与逻辑（版本/型号/软件目录、仓库行与 key、make info、PACKAGES 解析、构建日志与产物、uci-defaults 脚本生成等）
- `src/App.jsx`：五步向导组件与虚拟列表
- `src/styles.css`：样式
- `docs/requirements.md`、`docs/design.md`、`docs/decisions.md`：需求文档、开发设计方案、设计决策清单

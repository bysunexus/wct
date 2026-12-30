# WCT 设计决策清单（提示词未涉及的部分）

> 依据 AGENTS.md 铁律：记录实现过程中遇到的、用户提示词未涉及的品味与设计决策，并为每项附上考虑过的其他选项。
> 状态：待批准；批准后开发阶段如有新增决策会继续追加到本文件末尾的“开发阶段新增”。

## 一、需求澄清（已由用户确认）

| # | 问题 | 决定 | 用户确认 |
|---|---|---|---|
| Q1 | 版本范围 | 只支持 24.10.x 与 25.12.x，列表过滤为纯 `X.Y.Z` 正式版 | 符合预期 |
| Q2 | 过期数据源 / 不支持架构 | 先刷新、失败回退过期缓存；不支持架构给出弃用提示并禁用下载 | 可以（可调整） |
| Q3 | 上传软件包范围 | 与目标固件相同的包格式（24.10=ipk，25.12=apk） | 可以（可调整） |
| Q4 | 已有编译工作目录 | 复用工作目录并重置为初始状态，不做清理按钮 | 符合预期 |
| Q5 | 并发与编译 | 全局单任务构建，编译中拒绝新请求（HTTP 409） | 同意 |

## 二、总体架构决策

| # | 决策 | 其他选项 | 选择理由 |
|---|---|---|---|
| A1 | **会话持久化为工作目录内的 JSON 文件**（`/bwrtbuilder/{目录}/.wct/session.json`，0600） | ① SQLite ② 内存 map ③ 每个会话一个 DB 行 | 无数据库依赖、与工作目录同生命周期；单二进制部署简单；重启后向导可恢复；敏感字段权限可控。SQLite 对单用户工具过重；纯内存重启丢失且与“工作目录即状态”不一致。 |
| A2 | **单个 Go 二进制 + `embed` 内嵌前端构建产物** | ① 前端单独静态托管 ② Nginx 反代 ③ 开发时 Vite 代理 | 用户要求 B/S 单工具；单文件部署最省心。开发期仍用 Vite dev server + 代理到 Go，生产 `make build` 产出单二进制。 |
| A3 | **前后端通信：REST + SSE**（日志与下载进度用 Server-Sent Events） | ① WebSocket ② 轮询 ③ gRPC-Web | 事件是单向的服务端推送，SSE 基于普通 HTTP、自动重连、与 Gin 集成简单、可用 `curl` 调试（`/api/v1/events`）。WebSocket 需要额外库与心跳协议，收益只在双向实时交互，本项目没有。 |
| A4 | **全部接口挂 `/api/v1` 前缀，错误统一为 `{"error":{"code","message","details"}}`** | ① 裸 REST + 文本错误 ② RFC7807 problem+json | 统一结构让前端能按 `code` 做分支并直接展示 `message`；`code` 稳定、`message` 可改。 |
| A5 | **上游元数据三级回退**：先在线（`firmware-selector.*` 的 `.versions.json` / `.overview.json` / `profiles.json`），再目录索引扫描，最后过期缓存 | ① 只用 selector 接口 ② 启动时全量抓取入库 | selector 接口在部分部署/网络不可达；目录索引是镜像编译器的权威来源；三级回退让“不可达时仍可用”，与 Q2 一致。 |
| A6 | **元数据缓存与下载缓存放在 `/bwrtbuilder/.cache/`**（隐藏目录，不属于任何会话工作目录） | ① 放在 `/var/cache` ② 放用户主目录 ③ 不缓存 | 工作根固定且已有权限；下载缓存让同一 imagebuilder 只下一次；`.cache` 不会被“日期-CRC32”命名规则冲突。 |
| A7 | **工作目录命名 `{yyyyMMdd}-{crc32}` 的“日期”取下载/创建当天本地日期，CRC32 为镜像压缩包全文件 CRC32（8 位小写十六进制）** | ① UTC 日期 ② 解压后目录 CRC ③ 取压缩包前若干字节 CRC | 用户原文“imagebuild 压缩包的 CRC32”最直接的解释是整包 CRC32；本地日期更符合“今天下载的”直觉。CRC 相同且日期相同即复用同一目录，天然幂等。 |
| A8 | **路径安全**：所有上传/解压/下载名做白名单校验，解压拒绝绝对路径、`..`、设备节点、越界符号链接，限制条目数与解压总大小 | ① 信任压缩包 ② 只校验后缀 | 工具以 root 运行（写 `/bwrtbuilder`、执行 `make`），必须防 Zip-Slip 类攻击；白名单比黑名单可靠。 |
| A9 | **`make info` 在下载解压后立即执行一次并写入会话**，而不是每次进入第三步现跑 | ① 每次进第三步现跑 ② 不预取，第三步首次进入时跑 | ① 下载步骤已需要校验 imagebuilder 可用；② 让状态机更简单——会话创建完成即含预装列表；③ 失败可以在第一步就报错而不是在第三步中途失败。代价是下载多花约 1–3 秒。 |
| A10 | **预装软件剔除以 `-包名` 追加在 `PACKAGES` 末尾，且 `make info` 中以 `-` 开头的默认 token（排除列表）始终保留** | ① 从默认列表中删掉再重算 ② 依赖 `PACKAGES` 覆盖语义丢默认包 | OpenWrt ImageBuilder 的 `PACKAGES` 语义是“默认包集合 + 追加 + `-xxx` 剔除”；显式 `-pkg` 才可靠；`make info` 里 `-` 开头的 token 是 profile 自带的排除项，丢弃会改变固件（如 `-kmod-*`、`-wpad-basic`）。 |
| A11 | **`PACKAGES` 只写增量**：新增的已选软件 + 自定义包名 + profile 排除 token + 被剔除的预装软件，不重复默认列表 | ① 把全量已选列表都写进去 | 全量写会与 ImageBuilder 默认集合叠加导致重复解析、且 24.10 与 25.12 的默认包名差异要自己维护；只写增量让“默认集合”由 ImageBuilder 自己决定。 |
| A12 | **自定义源 `key` 的 24.10 与 25.12 处理**：25.12 把 key 放到 `keys/` 并以 URL 基名或 `customN.pem` 命名，`repositories` 行写裸 URL；24.10 下载公钥后用宿主 `staging_dir/host/bin/usign -F -p <key>` 计算指纹写入 `keys/<名称>`，`repositories.conf` 行写 `src/gz <名称> <URL>` | ① 24.10 直接写 PEM 文件不转指纹 ② 让用户手填指纹 | opkg 的 `src/gz` 签名校验只认 usign 指纹文本格式（`key="id=...,ver=..."`）或对应公钥；ImageBuilder 自带的 `usign` 可以现场把 PEM/公钥转成指纹，对用户最省事。25.12 的 apk 直接读 PEM。 |
| A13 | **软件源重建采用“baseline + 全量重建”**：保存解压后的原始 `repositories(.conf)` 与 `keys/` 列表，每次修改后从 baseline 完整重写并原子替换；任一 key/下载校验失败则整体回滚不生效 | ① 增量编辑（删一行加一行） ② 直接改文件，失败后由用户手修 | 增量编辑在“用户勾选/取消/改自定义地址”组合下很容易残留脏行；全量重建的代码更短、结果可预测；原子写入避免半成品进入编译。 |
| A14 | **key 下载先到 `.wct/tmp/` 校验（非空、可解析）再移入 `keys/`** | ① 直接下载到 keys/ | 与 A13 的原子性一致：失败不污染工作目录。 |
| A15 | **第四步配置通过 `files/etc/uci-defaults/99-wct-config` 在首次启动时生效**，而不是编译期改 rootfs | ① 解包修改 `/etc/shadow`、`/etc/config/*` 再重打包 ② 让用户上传 `ucidefaults` 片段 | ① UCI 脚本是 OpenWrt 官方定制机制，不改固件分区结构；② root 密码用 `(echo pw; sleep 1; echo pw) | passwd root` 兼容 busybox `passwd` 交互；③ 与用户上传的配置包共存（配置包解压到 `files/`，脚本由后端每次生成并覆盖，不依赖用户包内容）；④ 用户完全清空配置时脚本自动移除。缺点：`passwd` 交互在不同版本有细微差异，已在设计中用注释说明并留测试点。 |
| A16 | **表单字段全部可空；只有填写/启用的字段才写进脚本**；LAN 字段为空或等于默认值 `192.168.1.1/255.255.255.0` 时不写 | ① 必填 ② 总是写默认值 | 不填代表“保持固件默认”，避免覆盖 profile 自带的非默认 LAN 配置；空 = 不修改语义最直观。 |
| A17 | **WiFi 只支持单个 SSID 一套参数**，加密固定 `sae-mixed` | ① 同时支持 2.4G/5G 两套 SSID/密码 ② 加密方式可选 | 用户原文只说“waln 的名称和密码（如果启用）”，单 SSID 最小满足；`sae-mixed` 同时兼容 WPA2/WPA3 设备。若后续需要分频多 SSID，再扩展为列表——已在需求文档 Out of scope 中注明。 |
| A18 | **PPPoE 的 `proto` 设为 `pppoe` 时同时删除静态 IPv4/netmask 选项**（`uci -q delete network.wan.ipaddr; uci -q delete network.wan.netmask`） | ① 不删除 ipaddr ② 额外删除 gateway | 不删除时 wan 口可能残留 `ipaddr/netmask` 与 PPPoE 冲突；gateway 通常不存在，保留无害。 |
| A19 | **配置文件包支持 zip / tar / tar.gz / tgz / tar.bz2 / tar.xz / tar.zst，解压到 `files/` 时保留压缩包内的相对目录结构** | ① 只支持 zip/tar.gz ② 把内容铺平到 files 根 | 常见配置包结构是 `etc/config/...` 与 `usr/lib/...`；支持用户最常用的压缩格式，保留结构才能直接成为 `FILES` 根目录。 |
| A20 | **上传软件包时解析包名**：apk 用 ImageBuilder 自带 `apk adbdump` 读取 `info.name`；ipk 读 `control.tar.gz` 中 `control` 的 `Package:` 字段；解析失败回退到文件名（去扩展名、去 `_版本_架构` 后缀） | ① 强制文件名即包名 ② 要求用户手填包名 | 包内元数据是权威；回退保证用户起的名字也能用。点出错误而非静默错误命名。 |
| A21 | **构建时以 `make image` 生成镜像并设置 `BIN_DIR` 到会话 `bin/`**，不直接调用 `make` 默认目标 | ① `make` 默认目标 ② `make all` | `image` 只构建固件不编译交叉工具链，速度最快；`BIN_DIR` 隔离产物，不污染 ImageBuilder 自身的 `bin/`；每次构建前清空 `bin/` 防止旧产物被误当新产物。 |
| A22 | **构建成功后只复制最终镜像与 `sha256sums` 到 `/bwrtimages`**，其他 `profiles.json`、`.manifest`、`.buildinfo`、`.bom.cdx.json` 不复制；同名文件覆盖 | ① 复制所有 `bin/**` ② 追加时间戳避免覆盖 | 用户下载的是固件镜像和校验和；其余文件是构建元数据，会把链接列表弄得很乱。同名覆盖符合“以最新构建为准”，且文件名天然包含版本与日期。 |
| A23 | **所有编译输出（stdout+stderr 合并）按行推送到 SSE，同时写 `.wct/logs/build-<时间>.log`；前端支持自动跟随与手动滚动** | ① 只写日志文件前端轮询 ② 不落盘只推 SSE | 行级实时显示要求推送；落盘便于失败后排查与刷新恢复；环形缓冲 5000 条事件支持 `Last-Event-ID` 断线重放。 |
| A24 | **前端路由/状态**：单页向导，无路由切换，sessionId 存 `localStorage`，刷新后从 `/sessions/{id}` 恢复进度与步骤 | ① React Router 多页 ② Redux 全局状态 ③ 不持久化，刷新重来 | 五步线性向导用单页状态机最合适；`localStorage` 足够保存会话 ID；不引入 Redux，用 Context 即可。 |
| A25 | **演示页为纯前端 mock 实现**（`demo/` 独立 Vite 工程），与正式前端分离 | ① 演示页复用正式 `web/` 工程加 mock 开关 ② 直接做正式前端再演示 | 演示页要在批准前给出完整可点击的五步流程，不能被后端进度阻塞；mock 数据集中在 `demo/src/mock.js`，不污染产品代码。 |
| A26 | **演示页的型号/软件目录为内置示例数据**（约百条真实型号、约七十五条软件目录），非全量实时数据 | ① 让演示页实时请求真实接口 ② 只放十条假数据 | 约百条足以演示搜索/虚拟滚动/详情，且离线可跑；真实全量数据在正式实现中通过上游 API 获取。 |
| A27 | **构建并发**：全局单任务 `TryLock`，已有构建时返回 409；`make -j` 默认 `min(4, NumCPU)` 且可在配置覆盖 | ① 允许多会话并行 ② `-j` 固定为 CPU 数 | 构建吃内存/CPU 且会同时写 `/bwrtimages`；单任务最稳，错误信息明确；`-j` 上限 4 防止小内存路由器宿主机 OOM。 |
| A28 | **敏感信息**：会话 JSON 权限 0600；HTTP 响应中的配置接口返回明文（单机工具，本地使用），但日志与错误信息绝不打印密码/密钥内容 | ① 响应中掩码 ② 磁盘加密 | 本地单人工具需要回显以便编辑；日志是唯一会被复制/分享的产物，必须脱敏。 |
| A29 | **`/images` 名称白名单 + 下载只接受 `/bwrtimages` 直接子项**（不做子目录递归） | ① 递归子目录 ② 不做校验 | 复制源只来自构建的 `bin/`，直接子项即可；严格校验防 `../` 下载任意文件。 |
| A30 | **`/bwrtbuilder`、`/bwrtimages` 为代码常量**（写在 `internal/config` 默认值中，但按用户要求“默认工作目录为 `/bwrtbuilder` 不可修改”） | ① 允许配置覆盖 ② 环境变量覆盖 | 用户明确“不可修改”，因此只保留常量，不暴露配置项；根目录需求变更需改代码。 |

## 三、需要用户确认/可调整的假设（来自需求文档第 7 节前的开放问题）

| # | 假设 | 当前默认 | 可调整方向 |
|---|---|---|---|
| O1 | 支持版本 | 仅 24.10.x / 25.12.x 正式版 | 加入 snapshot 或其他版本（需另加代际判断与仓库格式映射） |
| O2 | 上传软件包格式 | 按会话代际自动选择 apk 或 ipk | 允许两种都接受（24.10 需要 opkg 源配合） |
| O3 | WiFi 数量 | 单 SSID 一套参数 | 多 SSID/分频配置列表 |
| O4 | 配置字段空值 | 空 = 保持固件默认 | 空 = 必填校验 |
| O5 | 并发 | 全局单任务，冲突返回 409 | 排队队列或允许并行 |
| O6 | 历史产物 | `/bwrtimages` 只增不删，同名覆盖 | 增加清理旧产物功能 |
| O7 | 演示页数据 | 内置示例数据（离线可跑） | 接入真实后端接口（开发阶段自然切换） |

## 四、开发阶段新增
（批准并进入开发后，按“遇到的问题 → 备选 → 决定与理由”格式追加）

### D1. 快照（snapshot）纳入支持、同时排除 23.05
- 用户明确：版本包含 snapshot，不包含 23.05。代码上 snapshot 的版本号固定为 `SNAPSHOT`，代际判定与 25.12 相同（apk），仓库行取 ImageBuilder 自带的 snapshot 源。
- 其他选项：把 snapshot 当作 25.12 的别名只换显示名（会让 `repositories` 源指向错误路径，弃用）；单独建代际 `snapshot`（代际判断与软件包格式都相同，没必要）。

### D2. `/bwrtimages` 的“只增不删 + 手动清理”策略
- 用户确认：产物目录不自动删除历史文件（同名覆盖），另提供“清理产物目录”按钮（带确认弹窗），由用户主动清空。
- 其他选项：每次构建前自动清空（会删掉其他会话固件，不可接受）；保留最近 N 个（规则复杂且仍可能误删）。

### D3. 软件选择采用“每次点击立即 PUT 保存”，不做“暂存-提交”两段式
- 其他选项：本地暂存直到点击下一步（用户忘记保存会丢改动，且与第四步的保存语义不一致）；因此选择立即保存并回显服务端返回的 `PACKAGES` 参数。

### D4. 可选软件列表中对“已预装”条目点击 = 切换剔除，对其他条目点击 = 添加/移除
- 其他选项：预装条目在列表里只读（用户在可选列表里看到它却点不动，困惑）；列表只列非预装（用户无法从搜索里确认某软件是否已预装）。保留在列表里并标注“预装/预装·已剔除”，行为与“已选软件”标签一致。

### D5. 第四步表单的“启用”开关
- WiFi / LAN / PPPoE 各配一个开关；关闭时字段禁用且不参与校验。
- 其他选项：用“字段留空表示不启用”（WiFi SSID 留空与“想用但没填”无法区分）；只用占位符提示（校验错误时机不清晰）。

### D6. 配置脚本中的密码在配置表单中回显，但日志与错误信息不输出
- 与 A28 一致，用户确认“日志与错误信息中绝不输出密码/密钥内容”。

### D7. 产物下载通过后端接口 `/api/v1/images/{name}/download`，而非静态目录挂载
- 其他选项：`router.Static("/bwrtimages", …)`（会暴露目录列表且不易加白名单校验）；直接拼接 `/bwrtimages/name`（在反向代理下路径不可控）。接口方式可做名称白名单和 `Content-Disposition` 附件头。

### D8. SSE 事件采用 `event:` 分类型 + `id:` 递增序号，支持 `Last-Event-ID` 重放；过旧时发 `resync` 让前端整体刷新
- 其他选项：单一 `message` 事件带 JSON `type` 字段（也可行，但分类型更直观、EventSource 可直接按事件名分发）；不做重放（刷新或短暂断线会漏日志）。

### D9. 前端使用单文件 `WizardContext` 管理向导状态，不引入 Redux / React Router
- 其他选项：Redux（5 步单页状态量小，过度设计）；React Router（步骤切换不需要 URL，且进度以会话为中心，刷新恢复靠 `localStorage` 的 sessionId + 服务端 `maxStep`）。

### D10. 后端 `Makefile` 自动探测 `go` 路径
- 开发环境 `go` 不在默认 PATH（位于 `/usr/local/go/bin/go`），Makefile 中 `GO ?= $(shell command -v go || /usr/local/go/bin/go)` 兼容；其他选项是要求用户手动改 PATH（CI/本地都容易踩坑）。

### D11. 可选软件列表以软件源实际提供的包为准（`GET /sessions/:id/software/available`）
- 需求：可选软件列表要列出软件源中的所有软件；`packages.json` 中有信息的按其中信息显示，没有信息的直接显示包名；软件源中不存在的软件不显示。
- 实现：后端用 ImageBuilder 自带工具在独立临时目录拉取当前 `repositories(.conf)` 的索引——25.12/SNAPSHOT 为 `apk add --initdb` + `apk update` + `apk adbdump` 解析 `APKINDEX.*`，24.10 为 `opkg update` 后解析（可能 gzip 压缩的）列表文件中的 `Package:` 行；以仓库文件与 `keys/` 内容的 SHA-256 为键在内存缓存 10 分钟，软件源或 key 变更即失效。返回顺序为“`packages.json` 中有记录的包（按其名称排序）”在前，其余按名称排序。
- 其他选项：只从 `packages.json` 过滤掉不存在的包（不满足“列出软件源中所有软件”）；直接解析远程 `packages.adb`/`Packages.gz`（需在 Go 中复刻签名校验与 apk v3 索引格式，或放弃校验）。复用 ImageBuilder 自带工具可保证与真实编译环境一致。
- 列表不返回描述为空的“暂无描述”占位，前端对无描述条目不渲染描述行并垂直居中。

### D12. 可选软件列表按 `type` 筛选（彩色标签行）
- 需求（m01185）：软件选择步骤的可选软件列表增加按 `packages.json` 中 `type` 筛选；方案批准选择“方案3”（一排可点击的彩色 Tag，m01188）。
- 实现（仅前端 `web/src/steps/Step3Software.tsx`、`web/src/styles.css`）：搜索框下方渲染“分类”标签行；首项为“全部 + 总数”，其余选项从当前会话已加载软件包中**实际存在的非空 `type`** 动态提取并显示每个分类的数量，按固定顺序（必备、推荐、翻墙、网络、工具、下载、媒体、存储、主题、其他）排列，未知分类按名称排在后面。标签沿用列表内的分类配色 `TYPE_COLORS`，未选中时为灰底，选中项加粗并带蓝色描边/光晕；点击已选中的分类标签可切回“全部”。
- 筛选逻辑：分类与搜索词为 AND 关系（搜索仍匹配名称、描述、分类）；选中分类时，`type` 为空的包（不在 `packages.json` 中或未填写分类）不显示；未选分类时行为与原来一致。卡片计数在存在筛选时显示“筛选后 / 总数”；空状态区分“没有匹配的软件”与“该分类下没有匹配的软件”；进入步骤时重置为“全部”。
- 备选：单选 `Select`（更省空间但多一次点击且看不到全部分类）、多选 `Select`（可跨分类但占空间与交互更重）；未采用的原因：彩色标签与列表中已有分类标签视觉一致、可一屏看到所有分类及数量、单击即筛选。
- 验证：`web` 的 `tsc --noEmit` 与 `make build` 均通过。

### D13. 2026-12-29 四项界面与命名调整
- **工作目录命名**改为 `/bwrtbuilder/{发行版}-{版本号}-{型号}-{CRC32}`（`internal/builder/builder.go` `WorkDirFor(source, version, profile, crc)`），取代 `{yyyyMMdd}-{CRC32}`。发行版取来源 ID `openwrt`/`immortalwrt`（小写、与 ImageBuilder 压缩包命名一致）；型号取 profile id；对路径不安全字符做替换（`/`、反斜杠、空白→`-`，其余非 `[A-Za-z0-9._+-]`→`_`，空值→`unknown`）。备选：用展示名 `OpenWrt`/`ImmortalWrt`（大小写敏感且与上游命名风格不一致）；用 target 或型号中文标题（含 `/`、空格且可能重名）。旧的日期式工作目录不迁移、不删除，仅新会话使用新命名。
- **默认发行版**改为 OpenWrt：后端 `/api/v1/sources` 顺序调整为 `openwrt, immortalwrt`，前端 `Step1ImageBuilder.tsx` 显式优先选择 `id === 'openwrt'`，缺失时退回第一项。备选：仅调整列表顺序依赖前端取第一项（若上游配置或顺序变化不够稳健）。
- **固件大小**：`model.Config` 新增 `rootfsPartsize`（`Config.RootfsPartsize`，默认 `model.DefaultRootfsPartsize = 1024`），第四步表单新增 `InputNumber`（1～65536 的整数，单位 MiB，默认 1024），编译时追加 `ROOTFS_PARTSIZE=<值>` 参数（`internal/builder/build.go`）。旧会话配置缺失该字段（`<=0`）时，读取视图与编译均回退 1024；保存时强制校验 1～65536。备选：允许留空表示不传该参数（会增加“是否使用 ImageBuilder 默认分区”的隐式状态，且与需求“默认为 1024”不符）；上限 65536 防止明显无效/溢出输入。
- **顶栏**：移除版本号后的橙色 `snapshot` 标签（`SNAPSHOT` 已在版本标签中体现），改为显示所选型号 `profileTitle`（缺失时回退 `profile`）的紫色标签，超长省略，`Tooltip` 展示型号、profile id、target。备选：显示 profile id（可读性差）；同时保留 snapshot 标签（用户明确要求该位置替换为型号信息）。

### D14. 常用软件列表（data/common_packages）与“一键添加常用软件”
- 需求（m01400）：第三步增加“一键添加常用软件”按钮，将 `data/common_packages` 列表中（每行一个）软件加入已选软件列表；已预装或可选软件列表中不存在的忽略。
- 实现：后端新增 `internal/catalog/common.go`，启动时由 `--common-packages`（默认 `data/common_packages`）读取；每行一个包名，忽略空行与 `#` 注释、兼容 UTF-8 BOM、按首次出现去重并保持顺序；非法包名启动报错并给出行号（与 `packages.json` 一样严格，避免拼写错误被静默吞掉），文件不存在时仅告警并视为空列表（不让可选功能阻塞服务）。`GET /api/v1/common-packages` 返回 `{count, packages}`，启动时加载一次，修改后重启服务生效（与 `packages.json` 一致）。
- 前端 `Step3Software.tsx` 在“已选软件”卡片右上角提供按钮；点击时以当前会话 `availableSoftware` 返回的完整可选软件集合判断存在性（与搜索/分类筛选无关）：先忽略预装软件（无论是否被剔除，不自动恢复），再忽略不在集合中的包，再忽略已在已选列表的包，其余追加到 `added` 后调用原有 `PUT /software` 保存；提示成功添加数与各类忽略数；可选列表加载中/失败时按钮禁用。按钮按需批量添加，不改变 `removed`。
- 其他选项：后端直接执行合并（需要新增会话级接口且规则逻辑分散前后端）；读文件热更新（多一层文件监听/每次请求 IO，收益小）；忽略非法行（手滑写错包名时无感知）。前端执行合并可复用现有保存与校验逻辑，保证所有写入仍走同一接口。
- 验证：新增 `internal/catalog/common_test.go`（解析、去重、注释、非法行号）；`go test ./internal/catalog/`、`make build` 通过；启动服务实测 `GET /api/v1/common-packages` 返回 60 个包。

### D15. 配置包中的绝对/越界符号链接改为跳过而非报错
- 需求（m01490）：上传路由器备份配置包时报“压缩包包含指向绝对路径的符号链接：etc/collectd.conf”，要求直接删除/丢弃该符号链接，不要报错。
- 实现：`internal/archive/archive.go` 的 `Options` 新增 `SkipUnsafeSymlinks`；`writeSymlink` 改为返回 `(created bool, err error)`，开启后绝对目标与越界目标的符号链接（tar 与 zip 均覆盖）返回 `(false, nil)`，不写入磁盘、不计入条目列表；安全相对链接仍保留；缺少目标、与已有目录冲突、硬链接等仍按错误处理。仅为用户配置包上传（`internal/builder/firmware.go` `UploadConfigFiles`）开启该选项；ImageBuilder 解压沿用 `AllowAbsSymlinks: true`，其他调用方默认行为不变（仍拒绝）。
- 其他选项：解压后统一删除所有符号链接（会误删路由器备份中指向包内相对路径的安全链接）；对所有解压场景全局跳过（削弱 ImageBuilder/通用解压的安全性）。
- 验证：新增 `internal/archive/archive_test.go`（绝对链接被跳过、相对安全链接保留、越界链接被跳过、未开启选项时仍报错）；`go test ./internal/archive/ ./internal/catalog/`、`make build` 通过；用 `backup-bwrt-2026-12-29.tar.gz` 实测解压成功（114 个条目，`files/etc/collectd.conf` 未生成）。需重启 WCT 服务后生效。

### D16. 修复 SNAPSHOT ImageBuilder 解压后的 mtime 与失效宿主工具链接
- 现象（m01758）：OpenWrt SNAPSHOT ImageBuilder 编译在前置检查阶段失败：`make[1]: *** [Makefile:136: staging_dir/host/.prereq-build] Error 1`，日志仅显示 `Prerequisite check failed`。手动重跑前置检查得到 `staging_dir/host/bin/gcc: not found`。
- 原因：上游 SNAPSHOT 归档所有文件 mtime 相同，但解压未保留归档时间，导致 `staging_dir/host/bin/mkhash` 早于 `scripts/mkhash.c`，make 误判需要重建 `mkhash` 并调用 `staging_dir/host/bin/gcc`；而归档内 `gcc`/`g++` 是指向构建容器 `/builder/main_x86_64/ccache_*.sh` 的失效绝对符号链接（`xxd`、`ldconfig` 也指向不存在的 `/builder/...`）。IB 模式跳过宿主机 gcc 探测，无法自愈。
- 实现：`internal/archive/archive.go` 解压 tar/zip 时按归档时间恢复普通文件与目录 mtime（目录最后逆序恢复，不触碰符号链接目标时间）；新增 `internal/builder/hosttools.go` `repairImageBuilderHostTools(workDir)`：`staging_dir/host/bin` 中指向 `/builder/` 的失效链接，`gcc`/`g++` 改指宿主机 `gcc`/`g++`，其余删除交由 Makefile 重建；在解压后、准备执行 `make info` 前以及每次编译开始前调用（兼容旧工作区）。
- 其他选项：只在编译命令加 `FORCE=1`（跳过全部前置检查，掩盖真实缺依赖且不能保证后续）；把 mkhash 时间 touch 到最新（治标，其他文件时间仍可能误判）；只修 gcc 链接不保留 mtime（每次仍重编 mkhash 等预置工具，慢且可能触发其他失效工具）；原样携带 /builder 链接（依赖宿主机恰有该路径，不可移植）。
- 验证：新增 `internal/builder/hosttools_test.go` 与 `internal/archive/archive_test.go` 的 `TestExtractPreservesModTime`；`go test ./...`、`go build -o bin/wct ./cmd/wct` 通过；用最新 SNAPSHOT 归档重新解压验证 mtime 保留、失效链接修复，`make info` 与完整的 `make image`（generic 最小包集）均成功产出固件。

### D17. 新增多阶段 Dockerfile
- 需求（m01926/m01940）：生成 Dockerfile，运行阶段需安装指定的 ImageBuilder 宿主工具包列表。
- 实现：`Dockerfile` 三阶段：`node:22-bookworm-slim` 构建 `web/dist`（`npm ci && npm run build`）；`golang:1.27.5-bookworm` 在 `CGO_ENABLED=0` 下编译 `./cmd/wct` 并嵌入前端；`debian:bookworm-slim` 安装用户列出的全部宿主工具包（build-essential、make、gcc、g++、bash、perl、python3、python3-dev、python3-distutils、python3-setuptools、rsync、unzip、bzip2、wget、curl、file、which、patch、diffutils、gawk、grep、xz-utils、zstd、cpio、util-linux、libncurses-dev、openssl、ca-certificates、git、gettext、flex、bison、libssl-dev、libelf-dev、liblzma-dev、libbsd-dev、zlib1g-dev、xsltproc、pigz、pbzip2、pkg-config），复制二进制、默认配置与 `data/`；预建 `/bwrtbuilder`、`/bwrtimages`、`/var/log/wct`，`EXPOSE 8088` 并声明 `VOLUME`；设置 `WCT_SERVER_LISTEN=0.0.0.0:8088` 覆盖默认回环监听； `.dockerignore` 排除本机构建产物与文档/演示目录；README 增加 Docker 使用说明。
- 后续调整（m01958）：按用户要求容器内改为非 root 运行。新增构建参数 `WCT_UID`/`WCT_GID`（默认 `1000`），创建 `wct` 用户与 `/home/wct`，将 `/bwrtbuilder`、`/bwrtimages`、`/var/log/wct`、`/home/wct` 属主设为 `wct:wct` 后 `USER wct`；`HOME=/home/wct`。README 补充宿主机挂载目录权限与 `--build-arg` 调整方法。其他选项：固定 UID 1000 不允许调整（宿主机用户 UID 非 1000 时 bind mount 无法写）；运行期用 `--user` 覆盖（容器内用户/目录属主不匹配，容易权限失败）；以 `nobody` 运行（UID 65534 与多数宿主机目录不匹配且无 home）。
- 无外网构建兼容（m01968）：移除首行 `# syntax=docker/dockerfile:1`，避免 BuildKit 额外拉取 `docker.io/docker/dockerfile:1` 前端镜像；本 Dockerfile 只用到内置前端已支持的语法。若基础镜像也未缓存，仍需可访问镜像仓库或配置镜像加速/代理。
- 其他选项：Alpine 运行时（体积小但 ImageBuilder 依赖 GNU 工具链与 python3-distutils，兼容风险大）；单阶段构建（会把 Node/Go 工具链与源码带入镜像，体积大）；把监听地址改到配置文件（会影响本地非容器运行，故用环境变量覆盖）；额外生成 docker-compose.yml（用户未要求，未生成）。
- 验证：已确认 Docker Hub 存在 `node:22-bookworm-slim`、`golang:1.27.5-bookworm`、`debian:bookworm-slim`，并核对全部 apt 包名在 bookworm 仓库可用；当前环境未安装 docker/podman，无法实际执行 `docker build`。

### D18. GitHub Actions 自动构建并发布 Docker 镜像到 GHCR
- 需求（m01990）：代码变动时触发编译 Docker 镜像并发布到 ghcr.io。
- 实现：新增 `.github/workflows/docker.yml`。触发条件：任意分支 push、`v*` tag push、`pull_request`、`workflow_dispatch`；`concurrency` 按 workflow+ref 取消旧构建；权限 `contents: read`、`packages: write`。步骤：`actions/checkout@v4` → 生成小写镜像名 `ghcr.io/<owner>/<repo>` → `docker/setup-buildx-action@v3` → 非 PR 用 `docker/login-action@v3` 以 `github.actor` + `GITHUB_TOKEN` 登录 GHCR → `docker/metadata-action@v5` 生成标签（分支名、tag、semver `{{version}}`/`{{major}}.{{minor}}`、`sha-<short>`、默认分支 `latest`）→ `docker/build-push-action@v6` 构建并推送，使用 GitHub Actions 缓存（`type=gha`），平台 `linux/amd64`；PR 只构建不推送。README 补充 Actions 与 GHCR 拉取说明。
- 其他选项：仅监听 main/默认分支（无法构建其他分支与 tag 镜像）；用 PAT 登录 GHCR（需要额外 secret，`GITHUB_TOKEN` 足够）；多架构 amd64+arm64（需要 QEMU/arm64 构建，耗时明显增加，当前未要求）；不处理 PR（PR 无写权限，会失败，故 PR 只构建验证）；直接使用 `github.repository` 作为镜像名（含大写时 GHCR 拒绝，故先转小写）。
- 验证：YAML 静态检查（如可用）与内容复核；实际推送需在 GitHub 仓库运行后验证。

### D19. 添加 GPLv3 许可证
- 需求（m01996）：添加 GPLv3 license。
- 实现：在仓库根目录添加标准 GPLv3 全文 `LICENSE`（与系统 `/usr/share/common-licenses/GPL-3` 一致，35KB，未改写条款）；README 末尾增加“许可证”章节说明项目基于 GPL-3.0 发布并链接 `LICENSE`。
- 其他选项：GPL-3.0-or-later（需在源代码头部或 README 明确 “or later” 声明，当前未声明，仅按 GPLv3 提供）；MIT/Apache-2.0（更宽松但不符合用户指定 GPLv3）；给每个源文件加版权/SPDX 头（工作量大且未提供版权人信息，暂未添加）。
- 验证：`head/tail LICENSE` 与系统 GPL-3 一致；SHA256 对比一致；README 许可证章节存在。

### D20. 新增 compose.yaml（拉取 GHCR 镜像）
- 需求（m02004）：新建 `compose.yaml`，其中拉取 ghcr.io 上的镜像。
- 实现：新增 `compose.yaml`，服务 `wct` 使用 `image: ghcr.io/bysunexus/wct:latest`（由 `git remote origin` 得到仓库 `bysunexus/wct`，与 workflow 的 `ghcr.io/<owner>/<repo>` 命名一致），`container_name: wct`，`pull_policy: always`，`restart: unless-stopped`，端口映射 `8088:8088`，环境变量 `WCT_SERVER_LISTEN=0.0.0.0:8088`；挂载命名卷 `wct-builder:/bwrtbuilder`、`wct-images:/bwrtimages`、`wct-logs:/var/log/wct` 并在顶层声明三个卷。README 的 Docker 章节补充 compose 用法。
- 其他选项：使用 `build: .` 本地构建（不符合“拉取 ghcr.io 镜像”的要求）；用宿主机 bind mount（需手工处理非 root UID 1000 的目录权限，开箱即用性差，命名卷由镜像目录属主初始化更省事）；固定某一版本 tag（会错过 latest 更新，当前保留 latest 由 `pull_policy: always` 主动拉取）。
- 验证：YAML 静态检查；当前环境无 docker，未能实际执行 `docker compose config` / `docker compose up`。

### D21. 重写 README 为面向使用者的说明
- 需求（m02013）：重新生成 README，使用人类易读的方式改写，功能使用步骤配合软件截图。
- 实现：按“简介 → 界面预览 → 快速开始（Compose / Docker / 本地二进制）→ 五步使用指南 → 配置 → 软件目录数据 → 开发与常用命令 → Docker 自动发布 → 注意事项 → 许可证”重写 `README.md`；在界面预览和步骤说明中引用已有截图 `docs/screenshots/step1-select.png`、`docs/screenshots/step5-build.png`；更新工作目录说明为当前的 `{发行版}-{版本号}-{型号}-{CRC32}` 命名，并补充 Compose、非 root 挂载权限、环境变量覆盖等新内容。
- 其他选项：继续保留原技术清单式 README（信息密度高但不易读）；为每个步骤新生成截图（当前仅有第一步和第五步截图，重新截图需要运行演示页或真实服务并处理浏览器视口，本次沿用已有截图）；把详细设计留在 README（改为指向 `docs/`）。
- 验证：核对 README 中命令、路径、镜像名、配置项与现有 Dockerfile/compose.yaml/workflow 一致；Markdown 图片路径存在。

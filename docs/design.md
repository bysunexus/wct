# WCT 开发设计文档

版本：v1.0（2026-12-29）
对应需求：`docs/requirements.md` v1.0
状态：待批准

---

## 1. 总体架构

### 1.1 形态

- **单进程、单二进制**：Go 后端同时提供 REST API、SSE 推送，并内嵌打包后的前端静态资源（`web/dist`）。
- 前端开发时用 Vite dev server，`/api` 代理到后端；生产构建后由后端在 `/` 提供页面。
- 不做数据库：会话与配置以 JSON 文件落在工作目录的 `.wct/` 下；外部元数据缓存在 `/bwrtbuilder/.cache/`。

```
Browser (React + AntD)
   │  REST /api/v1/*            SSE /api/v1/events
   ▼
Gin  ── middleware: requestId / zap / recover / X-WCT-Client
   ├── upstream   外部数据客户端（.versions.json / .overview.json / profiles.json / 目录索引）+ TTL 缓存
   ├── catalog    data/packages.json
   ├── session    会话状态机（内存 + .wct/session.json）
   ├── builder    ImageBuilder 适配：下载/解压/make info/软件源/软件/配置脚本/配置包/编译
   ├── archive    安全解压（tar.* / zip）
   └── images     /bwrtimages 列表与下载
   ▼
/bwrtbuilder/{发行版}-{版本号}-{型号}-{crc32}/  工作目录（ImageBuilder）
/bwrtbuilder/.cache/                    下载缓存与元数据缓存
/bwrtimages/                            固件产物
```

### 1.2 目录结构

```
wct/
├── cmd/wct/main.go                 入口：加载配置/日志/依赖装配/启动 HTTP
├── internal/
│   ├── config/                     Viper 配置
│   ├── logging/                    Zap 初始化
│   ├── model/                      共享数据结构（API DTO、会话）
│   ├── upstream/                   版本/型号/详情/目录索引客户端 + 缓存
│   ├── catalog/                    packages.json 加载与校验
│   ├── pkgmgr/                     apk/ipk 包名解析
│   ├── archive/                    安全解压（tar/gz/bz2/xz/zst/zip）
│   ├── builder/                    工作目录、下载、make info、软件源、软件、uci 脚本、配置包、编译
│   ├── session/                    会话管理、事件总线、构建互斥
│   ├── images/                     /bwrtimages 列表、下载路径校验
│   └── api/                        Gin 路由、handler、SSE、静态资源
├── web/                            React 前端（Vite + TS + AntD）
├── demo/                           独立演示页（Vite + React + AntD，全 mock）
├── data/packages.json              种子软件目录
├── configs/config.example.yaml
├── docs/
└── Makefile
```

依赖选择：`github.com/klauspost/compress/zstd`（tar.zst、tar.zst 配置包）、`github.com/ulikunitz/xz`（tar.xz 配置包）；其余（zip、gzip、bzip2、tar）用标准库。

### 1.3 配置（Viper）

优先级：环境变量（前缀 `WCT_`，`.` 换 `_`）> 配置文件 > 默认值。配置文件查找：`./config.yaml`、`/etc/wct/config.yaml`（可用 `WCT_CONFIG` 指定）。

```yaml
server:
  listen: "0.0.0.0:8080"
upstream:
  openwrt_base: "https://downloads.openwrt.org"
  immortalwrt_base: "https://downloads.immortalwrt.org"
  timeout: 30s
  retries: 2
  ttl: { versions: 30m, overview: 1h, profiles: 1h, index: 30m }
build:
  jobs: 0            # 0 = min(4, NumCPU)
log:
  level: info
  dir: "/var/log/wct"   # 不存在或不可写时退回 stderr
  console: true
limits:
  max_custom_sources: 20
  max_package_mb: 200
  max_archive_mb: 512
  max_archive_entries: 10000
  max_archive_uncompressed_mb: 1024
```

- `/bwrtbuilder`、`/bwrtimages` 是**代码内常量**（`internal/config`），不提供配置项、不接受请求参数。
- 外部数据源基址可配，便于内网镜像；预置软件源的 URL 属于需求约定，写在代码常量里。

---

## 2. 数据模型

### 2.1 会话（`Session`）

持久化于 `{workDir}/.wct/session.json`（0600）；同一份结构也用于 API 视图（脱敏后返回）。

```json
{
  "id": "s_20261229_8f3a2c",
  "source": "openwrt",
  "version": "25.12.7",
  "generation": "25.12",
  "target": "x86/64",
  "profile": "generic",
  "profileTitle": "Generic x86/64",
  "workDir": "/bwrtbuilder/openwrt-25.12.7-x86_64-generic-a1b2c3d4",
  "crc32": "a1b2c3d4",
  "arch": "x86_64",
  "revision": "r33553-be3d18fc70",
  "defaultPackages": ["base-files", "..."],
  "profilePackages": ["kmod-e1000e", "..."],
  "profileExcludes": [],
  "repositories": {
    "presets": ["dllkids"],
    "custom": [
      { "generation": "25.12", "url": "https://example.com/packages.adb", "keyType": "url", "keyValue": "https://example.com/key.pem", "name": "custom1" }
    ]
  },
  "software": {
    "added": ["luci-app-passwall"],
    "removed": ["dnsmasq"],
    "custom": [ { "package": "my-app", "fileName": "my-app-1.0-r1.apk", "size": 12345 } ]
  },
  "config": {
    "rootPassword": "",
    "wifi":  { "enabled": false, "ssid": "", "password": "" },
    "lan":   { "enabled": true, "ipaddr": "192.168.1.1", "netmask": "255.255.255.0" },
    "pppoe": { "enabled": false, "username": "", "password": "" },
    "rootfsPartsize": 1024
  },
  "maxStep": 2,
  "build": { "state": "idle", "exitCode": null, "startedAt": null, "endedAt": null, "logFile": "" },
  "createdAt": "2026-12-29T14:30:00Z",
  "updatedAt": "2026-12-29T14:55:00Z"
}
```

- `build.state`：`idle | running | success | failed`。
- `maxStep`：已完成的最大步骤（1–5），服务端计算；前端只能前进到 `maxStep + 1`。编译成功后置 5。
- 密码类字段明文存储于 0600 文件（编译前需要重新生成 uci 脚本）；API 返回给前端也回显（FR-4.4 要求回显）。

### 2.2 工作目录内 WCT 受管文件

```
{workDir}/
├── .wct/
│   ├── session.json      会话状态（0600）
│   ├── baseline.json     ImageBuilder 原始快照：仓库文件名/内容、keys 文件列表、packages 文件列表
│   ├── tmp/              下载/解压临时区（每次操作前清空）
│   └── logs/build-*.log  构建日志（追加写）
├── repositories | repositories.conf   按代际二选一
├── keys/
├── packages/
├── files/                FILES 参数目标
└── bin/                  BIN_DIR（每次编译前清空）
```

`baseline.json` 在压缩包解压完成后立即生成，是 FR-1.6 重置规则与软件源「全量重建」的唯一依据。

---

## 3. 后端设计

### 3.1 upstream（外部数据）

| 接口 | 上游 URL | 解析 |
|---|---|---|
| 版本列表 | `{base}/.versions.json` | `stable_version`、`oldstable_version`、`versions_list[]`；过滤 `^\d+\.\d+\.\d+$` 且 `X.Y ∈ {24.10, 25.12}`；按 semver 降序；标记 latest/oldstable |
| 型号总览 | `{base}/releases/{version}/.overview.json` | `profiles[]`，每项 `{id, titles[{vendor,model}], target}`；前端选项键 = `target + "/" + id`（`generic` 等 id 在不同 target 间重复）；额外缓存 `models` 字段：`{source, version, target, id, title}` |
| 型号详情 | `{base}/releases/{version}/targets/{target}/profiles.json` | 取 `profiles[id]`：`arch_packages`、`default_packages`、`device_packages`、`titles`、`images`；另外读取顶层 `arch_packages` 作为兜底 |
| 目录索引 | `{base}/releases/{version}/targets/{target}/` | 解析 HTML 中 `href`，用 `^(openwrt\|immortalwrt)-imagebuilder-<ver>-<target 中 / 换 ->\.Linux-x86_64\.tar\.zst$` 匹配；同页存在 `sha256sums` 时一并获取 |

缓存：`/bwrtbuilder/.cache/meta/{source}/{version}/…`（原始响应体 + 获取时间）。请求顺序：TTL 内直接读；过期则拉取，成功覆盖，失败且有过期缓存则**降级使用并记 warn**；无缓存则返回 `502/504`。

`target` 在 URL 路径中保留 `/`（如 `.../targets/x86/64/profiles.json`），API 路径参数用 `?target=x86/64` 查询参数传递，避免编码歧义。

### 3.2 第一步：工作目录准备

`POST /sessions` 后台任务（goroutine），进度通过 SSE 推送：

1. 校验 `source/version/target/profile` 与上游数据一致（版本在允许范围、profile 存在于该 target）。
2. 定位压缩包：缓存 `/bwrtbuilder/.cache/downloads/<filename>`。不存在则下载到临时文件（`.part`），流式写盘并统计进度，`Content-Length` 已知时计算百分比；`sha256sums` 有对应条目则校验 sha256；失败重试最多 2 次。缓存存在直接复用。
3. 计算压缩包 CRC32：`crc32.ChecksumIEEE`，格式 `%08x`（小写 8 位）。
4. `workDir = /bwrtbuilder/{发行版}-{版本号}-{型号}-{crc}`（发行版取 `openwrt`/`immortalwrt`，版本号如 `25.12.7` 或 `SNAPSHOT`，型号为 profile id；`/`、空白替换为 `-`，其余非 `[A-Za-z0-9._+-]` 字符替换为 `_`，空值回退 `unknown`）。
5. 若 `workDir` 存在且 `baseline.json` 与 `session` 标记完整：**复用并重置**（见 3.3）；否则解压。
6. 解压 tar.zst 到 `workDir`：安全校验（拒绝绝对路径、`..`、越界符号链接、设备节点；限制条目数 50000、总大小 4GB）；去掉压缩包顶层目录（首个路径分量）；保留文件权限与符号链接。
7. 生成 `baseline.json`。
8. 运行 `make info`（在 `workDir`，`timeout 60s`），解析后落盘会话；`maxStep=1`。
9. 推送 `prepare/done` 或 `prepare/error`。

**压缩包定位与 CRC 的关系**：目录名依赖 CRC，而 CRC 只能从压缩包内容得到，所以「是否已存在」只能在拿到压缩包（缓存或下载）后判断；缓存让「同日同目标再次选择」免去重新下载，判断出目录已存在后跳过解压。

**重置（FR-1.6）**：按 `baseline.json` 恢复——
- 仓库文件写回 baseline 内容；
- `keys/` 删除不在 baseline 列表中的文件；
- `packages/` 删除不在 baseline 列表中的文件与 WCT 临时文件；
- `files/` 清空并重建；
- `bin/` 删除；
- 会话内软件源、软件、配置恢复默认值，`maxStep=1`。

**同会话短路**：若内存中已存在 `source+version+target+profile` 完全相同的活跃会话且 `workDir` 存在，直接返回该会话（不重置），避免重复点击/刷新导致丢失进度。前端在 Step1 切换选择时，如服务端返回 `reset: true`（该工作目录将被重置），先弹确认框。

### 3.3 `make info` 解析

在 `workDir` 执行 `make info`（不依赖 tmp 目录告警，忽略 stderr 非致命输出，退出码非 0 视为失败）：

- `Current Target: "…"`、`Current Architecture: "…"`、`Current Revision: "…"`
- `Default Packages: a b c` → 分词
- `Available Profiles:` 之后：以非空白开头且以 `:` 结尾的行开启一个 profile 块；块内 `    <名称>` 第一行为标题；`    Packages: …` 为设备包；`    hasImageMetadata: N` 忽略。一个 profile 可出现多个 `    Packages:` 行（合并）。
- 包 token 若以 `-` 开头 → 归入 `profileExcludes`（该型号对默认包的剔除），不作为预装标签展示，但始终原样写入最终 `PACKAGES`。

解析器以真实输出为 fixture（OpenWrt 25.12.7 与 24.10.8 的 `make info` 输出各一份）。

### 3.4 软件源（第二步）

**写入规则**（`generation` ∈ `24.10 | 25.12`，`arch` = `arch_packages`）：

| 来源 | 25.12（`repositories` 追加行） | 24.10（`repositories.conf` 追加行） |
|---|---|---|
| 预设 dllkids | `https://down.dllkids.xyz/openwrt-feed/25.12/{arch}/packages.adb` | `src/gz dllkids_feed https://down.dllkids.xyz/openwrt-feed/24.10/{arch}/Packages.gz` |
| 预设 eamonxg | `https://openwrt.eamonxg.fun/snapshots/apk/packages.adb` | `src/gz eamonxg https://openwrt.eamonxg.fun/snapshots/opkg` |
| 自定义 N | 原样 URL（必须 `http(s)://` 开头） | `src/gz customN <URL>`（若填写的是 `src/gz … <URL>` 形式则提取 `<URL>`） |

**key 命名**：
- 25.12：`keys/<文件名>`，文件名取 URL 路径基名（如 `dllkids-feed.pub.pem`、`eamonxg.pem`）；key 为内容时用 `customN.pem`。校验内容包含 `-----BEGIN PUBLIC KEY-----`。
- 24.10：下载到临时文件后用 `{workDir}/staging_dir/host/bin/usign -F -p <file>` 计算 16 位指纹，`keys/<指纹>`（如 `82d72f5ededb6163`）；usign 失败视为非法 key。不依赖文件名。

**应用流程（`PUT /sessions/:id/repositories`）**——全量、原子、幂等：
1. 校验：`len(custom) ≤ 20`，URL 长度/协议，自定义源 `generation` 必须等于会话代际（否则 422 + 指定文案），key 二选一非空且 ≤64KB。
2. 下载全部需要的 key 到 `.wct/tmp/keys/`，计算指纹/校验格式；任一失败 → 整体失败，不改动磁盘与会话状态。
3. 计算目标仓库内容 = `baseline.仓库内容`（补齐结尾换行）+ 选中预设行（固定顺序 dllkids、eamonxg）+ 自定义行（按界面顺序）。
4. 计算目标 `keys` 文件集合 = baseline 中的 keys + 本次 key 文件。
5. 落盘：仓库文件写临时文件后 `rename`；keys 先拷入临时目录再逐文件 rename，删除不在集合中的非 baseline 文件。
6. 更新会话并持久化，返回 `{repositoryFile, content, keys[], generation}`。

### 3.5 软件选择（第三步）

- `GET /catalog`：返回 `[{name, description, type}]`（按 name 排序）。
- 预装列表 = `defaultPackages + profilePackages`（去重、保序，排除 `-` 开头 token）；`profileExcludes` 单独返回。
- `PUT /sessions/:id/software` 请求体 `{added:[], removed:[]}`：
  - `removed ⊆ 预装列表`；`added` 中不得包含预装列表成员；全部包名通过正则 `^[A-Za-z0-9][A-Za-z0-9._+~-]*$`；重复项去重；
  - 服务端保存并返回完整视图（含 `packagesParam`）。
- 最终 `PACKAGES` 组成顺序：`added`（加入顺序）→ 自定义包（上传顺序，取解析出的包名）→ `profileExcludes` → `-预装包名`（`removed`，按预装顺序）。若 `removed` 与 `profileExcludes` 指向同一包，仅保留 `-预装包名` 一次。全部为空时返回空串，命令行传 `PACKAGES=`。

**自定义软件包**：
- `POST /sessions/:id/packages`（multipart 字段 `file`）：扩展名按代际校验（25.12 仅 `.apk`，24.10 仅 `.ipk`）→ 文件名校验 → 写入 `packages/`（先写 `.part` 再 rename）→ 解析包名：
  - apk：`{workDir}/staging_dir/host/bin/apk adbdump <file>`，取 `info:` 块内 `name:`；失败回退文件名 `^(.+?)-(\d[^-]*(?:-r\d+)?)\.apk$`。
  - ipk：读外层 gzip+tar，取 `./control.tar.gz`（或 `control.tar.gz`），再读内层 `./control`，取 `^Package:\s*(\S+)$`；失败回退文件名 `^([^_]+)_`。
  - 包名解析失败 → 删除已写入文件，返回 422。
- 同名包（同一包名）再次上传：删除旧文件记录，写入新文件并替换；同文件名不同包名：覆盖文件。
- `DELETE /sessions/:id/packages/{pkg}`：按包名找到对应文件，删除并把记录从 `software.custom` 移除。
- `packages/` 中用户文件与 `software.custom` 一一对应；重置/reset 时一并清理。

### 3.6 配置固件（第四步）

`PUT /sessions/:id/config`：校验（见需求 FR-4.1）→ 更新会话 → 生成脚本到 `files/etc/uci-defaults/99-wct-config`（0755）。

- 当 root 密码非空或 WiFi/PPPoE 启用或 LAN 启用且 IP/掩码非默认时，写入脚本；否则删除脚本文件。
- 脚本由结构化模板 + `shQuote()`（`'` → `'\''`，整体单引号包裹）生成，写盘前用 `sh -n` 语法检查（`/bin/sh`，30s）。
- 模板：

```sh
#!/bin/sh
# Generated by WCT. Runs once on first boot, then init removes it.
[root 密码非空时]
(echo 'PW'; sleep 1; echo 'PW') | passwd root
[wifi.enabled]
for s in $(uci -q show wireless | sed -n 's/^wireless\.\([^=]*\)=wifi-iface$/\1/p'); do
  uci set wireless."$s".ssid='SSID'
  uci set wireless."$s".key='PASSWORD'
  uci set wireless."$s".encryption='sae-mixed'
  uci set wireless."$s".disabled='0'
done
[lan.enabled]
uci set network.lan.ipaddr='IPADDR'
uci set network.lan.netmask='NETMASK'
[pppoe.enabled]
uci set network.wan.proto='pppoe'
uci set network.wan.username='USER'
uci set network.wan.password='PASS'
uci -q delete network.wan.ipaddr
uci -q delete network.wan.netmask
uci commit
exit 0
```

- 配置文件包：`POST /sessions/:id/config/files`（multipart `file`）→ 按扩展名识别 zip/tar/tar.gz/tgz/tar.bz2/tar.xz/tar.zst → 解压到 `.wct/tmp/files-<rand>`（各项限额见配置；拒绝绝对路径、`..`、越界符号链接、硬链接、设备节点；保留权限；符号链接须为相对且解析后仍在根内）→ 成功后清空 `files/` 并将临时目录内容 rename 进 `files/` → 按当前配置重新生成 `99-wct-config`（覆盖压缩包自带的同名文件）→ 返回文件清单。失败：清空 `files/`，返回 422 与原因。
- `DELETE /sessions/:id/config/files`：清空 `files/` 内容，按当前配置重建脚本（若配置全空则无脚本）。
- 文件清单：递归遍历 `files/`，返回 `[{path, size, mode, type}]`，最多返回 1000 条并给出 `total`。

### 3.7 编译与下载（第五步）

`POST /sessions/:id/build`：

1. `buildMu.TryLock()` 失败 → 409（附带正在编译的 `sessionId`）。
2. 检查会话已准备完成（`workDir`、`make info` 成功）。
3. 生成/更新 `99-wct-config`（与 3.6 同一函数）。
4. 清空 `{workDir}/bin`；创建日志文件 `.wct/logs/build-<yyyyMMdd-HHmmss>.log`。
5. 执行 `make -j{jobs} image PROFILE=<profile> PACKAGES=<PACKAGES> FILES=<workDir>/files ROOTFS_PARTSIZE=<rootfsPartsize> BIN_DIR=<workDir>/bin`（`Dir=workDir`；`SysProcAttr{Setpgid:true}`；stdout/stderr 同一管道；`bufio.Reader` 按行读取，保留超长行截断到 8KB/行）。每行：写日志文件 + 发 `build/log` 事件 `{seq, line}`。
6. 进程退出：`build/done` 事件 `{ok, exitCode, durationMs, copied[]}`；释放锁。
7. 成功（退出码 0）：复制 `bin/` 中匹配 `*.img.gz`、`*.img`、`*.iso`、`*.tar.gz`、`*.bin`、`sha256sums` 的文件到 `/bwrtimages/`（临时文件 + rename，覆盖同名，0644）。不复制 `profiles.json`、`*.manifest`、`*.buildinfo`、`*.bom.cdx.json`。`maxStep=5`。
8. 失败：不复制任何产物，`state=failed`。

服务优雅退出时若正在编译：`kill(-pgid, SIGTERM)`，等待 5s 后 `SIGKILL`，会话标记 `failed`。不提供取消接口。

**下载**：
- `GET /images` → `{files:[{name,size,modTime}], dir:"/bwrtimages"}`，按 modTime 降序。
- `GET /images/{name}/download`：`name` 必须匹配 `^[A-Za-z0-9][A-Za-z0-9._+~-]*$` 且为普通文件；响应 `Content-Disposition: attachment; filename="..."`、`Content-Type: application/octet-stream`、`Content-Length`。

### 3.8 事件总线（SSE）

- `GET /api/v1/events?session=<id>&since=<seq>`，响应头 `text/event-stream`、`Cache-Control: no-cache`、`X-Accel-Buffering: no`。
- 事件格式：`id: <seq>\nevent: <type>\ndata: <json>\n\n`。`seq` 为会话内单调递增序号；`Last-Event-ID` 头优先于 `since`。
- 事件类型：`prepare/start`、`prepare/progress {phase:"download"|"verify"|"extract"|"info", received, total, percent}`、`prepare/done {session}`、`prepare/error {code,message}`、`build/started`、`build/log {line}`、`build/done {ok,exitCode,copied}`、`resync`。
- 每会话环形缓冲保留最近 5000 条事件。重连时若 `since` 之后的事件已全部在缓冲中则补发；否则发 `resync`，客户端重新 `GET /sessions/:id` 并（若 `build.state` 非 idle）用 `GET /sessions/:id/build/log` 拉取日志。
- 心跳：每 15 秒写 `: ping\n\n`。SSE 路由不设写超时（服务端 `WriteTimeout=0`）。
- 事件只发给订阅了对应 `session` 的客户端；会话在内存中被回收/重启后订阅得到 `resync` 或 404。

### 3.9 错误模型

```json
{ "error": { "code": "SOURCE_GENERATION_MISMATCH", "message": "当前固件为 25.12 代，无法使用 24.10 代的软件源", "details": { "sourceName": "custom1" } } }
```

| HTTP | 典型 code |
|---|---|
| 400 | `INVALID_ARGUMENT`（参数/包名/URL/表单校验失败） |
| 404 | `SESSION_NOT_FOUND`、`IMAGE_NOT_FOUND`、`FILE_NOT_FOUND` |
| 409 | `BUILD_IN_PROGRESS`、`SESSION_NOT_READY`、`STEP_PREREQUISITE` |
| 422 | `SOURCE_GENERATION_MISMATCH`、`UNSUPPORTED_PACKAGE_TYPE`、`INVALID_ARCHIVE`、`ARCHIVE_TOO_LARGE`、`INVALID_KEY`、`PACKAGE_PARSE_FAILED` |
| 502/504 | `UPSTREAM_ERROR`、`UPSTREAM_TIMEOUT` |
| 500 | `INTERNAL` |

消息一律中文、可操作；`details` 放结构化信息（哪个源、哪个文件）。

### 3.10 API 一览

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/health` | 存活检查 |
| GET | `/api/v1/meta` | 版本、固定目录、限制值、代际支持 |
| GET | `/api/v1/sources` | 两个发行版 |
| GET | `/api/v1/sources/{source}/versions` | FR-1.2 |
| GET | `/api/v1/sources/{source}/versions/{version}/profiles?q=` | FR-1.3，`q` 可选，服务端过滤可省但保留（按 vendor/model/target/id 过滤） |
| GET | `/api/v1/sources/{source}/versions/{version}/profile?target=&id=` | FR-1.4 |
| POST | `/api/v1/sessions` | 创建会话并启动准备；返回 `{session, reset}`；body `{source,version,target,profile}` |
| GET | `/api/v1/sessions/{id}` | 会话快照（含 `maxStep`） |
| GET | `/api/v1/events?session=&since=` | SSE |
| PUT | `/api/v1/sessions/{id}/repositories` | 应用软件源；body `{presets:[], custom:[{generation,url,keyType,keyValue}]}` |
| GET | `/api/v1/sessions/{id}/software` | 软件视图 |
| PUT | `/api/v1/sessions/{id}/software` | body `{added:[], removed:[]}` |
| POST | `/api/v1/sessions/{id}/packages` | 上传自定义包（multipart `file`） |
| DELETE | `/api/v1/sessions/{id}/packages/{pkg}` | 删除自定义包 |
| GET | `/api/v1/catalog` | 软件目录 |
| GET | `/api/v1/sessions/{id}/config` | 配置 + 脚本预览 + files 清单 |
| PUT | `/api/v1/sessions/{id}/config` | 保存配置 |
| POST | `/api/v1/sessions/{id}/config/files` | 上传配置包（multipart `file`） |
| DELETE | `/api/v1/sessions/{id}/config/files` | 清空 files |
| POST | `/api/v1/sessions/{id}/build` | 开始编译；409 忙；返回 `{build}` |
| GET | `/api/v1/sessions/{id}/build` | 构建状态 |
| GET | `/api/v1/sessions/{id}/build/log?tail=2000` | 日志文本（重连兜底） |
| GET | `/api/v1/images` | `/bwrtimages` 列表 |
| GET | `/api/v1/images/{name}/download` | 下载 |

所有非 GET 请求需带 `X-WCT-Client: web` 头（轻量防跨站；前端统一注入），缺失返回 400。请求体上限：JSON 1MB，multipart 按配置限制。

会话存储：`session.Manager` 内存 map + 每会话锁 + 每次变更写盘（临时文件 + rename）。服务重启后内存会话丢失：`GET /sessions/{id}` 返回 404，前端提示「服务已重启，请从第一步重新选择（同一型号会复用已有工作目录）」；模型选择页正常。

### 3.11 日志（Zap）

- 业务日志 JSON 或 console（配置），字段：`ts/level/msg/requestId/method/path/status/latencyMs/sessionId`。
- 中间件为每个请求生成 `requestId`（随机 12 hex），响应头 `X-Request-Id` 返回。
- 不记录请求体、密码、key 内容。构建输出只进构建日志文件与 SSE，不进 Zap。

---

## 4. 前端设计（web/）

### 4.1 技术栈与结构

React 18 + TypeScript + Vite + Ant Design v5。不引入全局状态库；`WizardContext` 管理 `session` 与步骤，`api.ts` 封装 fetch（自动加 `X-WCT-Client`、解析错误模型）。

```
web/src/
├── main.tsx / App.tsx           ConfigProvider(zhCN) + WizardProvider + 布局
├── api/                         client.ts、types.ts、sse.ts
├── state/WizardContext.tsx      session、step、刷新与保存
├── components/                  StepBar、ErrorBanner、GenerationTag、CopyableCode、LogViewer、VirtualList…
├── steps/
│   ├── Step1ImageBuilder.tsx
│   ├── Step2Repositories.tsx
│   ├── Step3Software.tsx
│   ├── Step4Config.tsx
│   └── Step5Build.tsx
└── styles.css
```

- 顶栏：WCT 标题 + 当前工作目录 Tag + 构建状态指示灯；下方 `Steps`（五步），可点击已到达步骤返回，前进受 `maxStep+1` 限制。
- 每步底部统一 `上一步 / 下一步`；「下一步」先提交该步脏状态（保存/应用），成功才前进。
- `sessionId` 存 `localStorage`；刷新后 `GET /sessions/{id}` 恢复；404 则清空并回第一步。

### 4.2 各步交互要点

**Step1**：发行版 `Segmented`；版本 `Select`（Label 带 latest/oldstable 徽标）；型号区左右分栏：左为搜索输入 + 虚拟列表（`rc-virtual-list`，每项显示厂商/型号、target、profile id；搜索匹配标题、target、id，2000 条本地过滤），右为详情卡（架构、默认包、设备包）。底部「下载并解压」按钮 → `POST /sessions` → 订阅 SSE 显示阶段与 `Progress`（下载字节数/百分比）→ 完成自动刷新会话并启用下一步。若响应 `reset: true` 则先 `Modal.confirm` 提示该型号工作目录已存在、继续将重置其中的自定义内容。

**Step2**：顶部 Alert 说明当前代际及写入的仓库文件；两个预设源 `Checkbox` 卡片，各自展示「仓库行」「key 地址」；自定义源卡片列表（代际 `Select` 带必填星号与「请按固件版本选择，不匹配会被拒绝」提示、URL `Input`、key 方式 `Radio`：地址/粘贴内容、删除按钮、添加按钮 ≤20）；底部「应用软件源」→ `PUT repositories`；右侧/下方结果区展示仓库文件名、完整内容（等宽只读）与 keys 列表；失败用 `Alert` 列出每个源的原因。

**Step3**：三栏栅格（`Row/Col`：左 9、中 9、右 6；窄屏折叠）。左：统计（预装/剔除/添加）与「恢复预装」、`Tag.CheckableTag` 风格的已选标签——预装未剔除为蓝色、剔除态带 `❌` 且删除线/灰色，非预装带关闭交互；下方 `PACKAGES` 预览（等宽）。中：`Input.Search`（placeholder：搜索名称、描述或类型）+ 虚拟列表（包名、type 标签、描述；右侧「已选」/「点击添加」状态），无结果 `Empty`。右：`Upload.Dragger`（accept 按代际 `.apk`/`.ipk`，显示大小限制）+ 自定义包列表（包名、文件名、大小、删除）。操作后以服务端返回的视图为准刷新。

**Step4**：左表单（`Form` 分区块：root 密码 → WiFi 开关/SSID/密码 → LAN 开关/IP/掩码 → PPPoE 开关/用户名/密码），字段级校验同 FR-4.1；保存按钮 + 保存态反馈。右侧或折叠面板：`99-wct-config` 脚本预览（等宽）；配置包上传 `Upload.Dragger`、清空按钮（`Popconfirm`）、已解压文件表格（路径/大小/类型，超过 1000 条提示截断）。上传区提示「重复上传会清空现有 files 后解压；压缩包内的 etc/uci-defaults/99-wct-config 会被 WCT 配置覆盖」。

**Step5**：摘要（型号、架构、PACKAGES、已选源、自定义包数）+ 「开始编译」大按钮（构建中禁用）；状态条（阶段/耗时/退出码）；日志 `LogViewer`（等宽深色，行号可选，默认自动跟随底部，用户上滚后暂停跟随并显示「回到底部」）；完成后自动刷新 `/images` 列表并高亮新文件；产物列表（文件名、大小、时间、下载链接）在进入此步时也加载一次。失败时红色 Alert + 退出码。

### 4.3 SSE 客户端

`createEventSource(sessionId, since)`：浏览器 `EventSource` 自动带 `Last-Event-ID`；各事件类型分发到 `WizardContext` 的回调；`onerror` 由浏览器自动重连，`resync` 时调 `reloadSession()` 和 `fetchBuildLog()`。组件卸载或切换会话时关闭。

---

## 5. 演示页（demo/）

- 独立 Vite + React + AntD 应用，**不依赖后端**，`cd demo && npm install && npm run dev`，`npm run build` 产出 `demo/dist`。
- `demo/src/mock/`：模拟数据（8 个版本覆盖 25.12/24.10 两个发行版、约 150 个型号、约 80 条软件目录、模拟产物列表）与 `mockApi.ts`（延迟 + 定时器模拟下载进度、应用软件源、上传包解析、构建日志逐行输出）。
- 界面结构、文案、校验规则与 `web/` 一致（组件可直接迁移）；额外提供右上角「重置演示」。
- 覆盖可点击的完整链路：五步、预装剔除 ❌、搜索过滤、上传/删除（基于 `URL.createObjectURL` 模拟文件）、配置校验与脚本预览、模拟构建日志与产物下载（Blob 下载）。

---

## 6. 测试与验证

| 层级 | 范围 | 方式 |
|---|---|---|
| 单元 | semver 过滤/排序、overview→models 键、make info 解析（两份真实 fixture）、token 拆分与 PACKAGES 合成、shell 转义、仓库行生成、key 命名、包名解析（apk/ipk fixture）、CRC 命名、路径安全 | `go test ./...` |
| 集成 | 解压样例 tar.zst、workspace 重置、软件源全量应用/回滚（`httptest` 假 key 服务）、配置脚本 `sh -n`、配置包安全解压、API handler 全流程（假上游 + fixture Makefile 的伪 ImageBuilder 目录） | `go test -tags=integration ./...` |
| 真实构建 | OpenWrt 25.12.7 x86/64 与 24.10.8 x86/64 各编译一次，检查产物、uci 脚本、`files` 落盘 | 手动/验收（AC-9） |
| 前端 | 类型检查、构建、五步手工走查；demo 走查 | `npm run build`、`tsc --noEmit` |
| 代码质量 | `gofmt -l`、`go vet ./...` | Makefile |

fixture Makefile 用于集成测试：在临时目录放 `Makefile`，`info:` 回放真实 `make info` 输出，`image:` 回显参数并生成假 `bin/*.img.gz`，使会话/编译/复制/SSE 全链路可离线测试。仓库自带的 `data/packages.json` 种子数据同时作为 catalog 测试数据。

---

## 7. 里程碑

| 阶段 | 内容 | 产出/验证 |
|---|---|---|
| M1 | 骨架：配置、日志、静态托管、catalog、upstream 接口 | 版本/型号/详情 API 可用 |
| M2 | 工作目录：下载、CRC、解压、baseline、make info、reset、SSE、Step1 页面 | 单测 + 真实下载解压 |
| M3 | 软件源 + 软件选择 + 自定义包（后端 + Step2/Step3 页面） | 单测/集成 |
| M4 | 配置固件 + 配置包上传（后端 + Step4 页面） | 安全解压测试、`sh -n` |
| M5 | 编译、日志流、产物复制、下载（后端 + Step5 页面） | 真实构建 AC-9 |
| M6 | 完善 demo、文档、全部测试与 lint | 验收清单 AC-1~AC-10 |

---

## 8. 备选方案与否决理由

| 主题 | 选定 | 备选 | 否决理由 |
|---|---|---|---|
| 外部数据来源 | downloads 站元数据（`.versions.json`、`.overview.json`、`profiles.json`） | 直接抓取 firmware-selector 页面/接口 | 同一份数据、无 HTML 依赖、可缓存；selector 本身也读这些文件 |
| 实时推送 | SSE | WebSocket / 轮询 | 单向推送足够；SSE 走普通 HTTP、自动重连、实现简单 |
| 会话存储 | JSON 文件 + 内存 | SQLite / Redis | 单机单用户工具，不引入额外依赖与运维 |
| 命令执行 | `os/exec` 直接调 `make` | 用 Go 重写构建 | ImageBuilder 的 Makefile 是唯一事实来源 |
| 型号列表渲染 | 前端虚拟列表 + 本地过滤 | 服务端分页 | 约 2000 条，本地过滤零延迟；接口仍保留可选 `q` |
| 配置固件生效 | 生成 `/etc/uci-defaults/99-wct-config` | 直接改解压后的 rootfs / 生成 `uci-defaults` + 修改 `files/etc/config/*` | 首次启动生效、对 x86 等无无线设备安全；不预先假定设备 cfg 结构（WiFi 名称未知） |
| 预设源地址 | 按需求固定 `24.10`/`25.12` 字面值 | 跟随 `$SDK` 环境变量 / 上游脚本逻辑 | 需求已明确按代际区分；`$SDK` 是脚本内部变量，不跨版本稳定 |
| 软件列表 PACKAGES | 仅写增量与 `-剔除` | 显式写全量包名 | 全量会与型号默认包重复/冲突；ImageBuilder 原生支持 `-pkg` |
| 自定义包上传识别 | 上传即解析包名 | 让用户手填包名 | 少一个出错点；解析失败再回退文件名 |
| 仓库文件维护方式 | 以 baseline 全量重建 | 在现有文件上追加/删除 | 幂等、可回退，避免重复行与残留 key |
| 配置列表明文存储 | session.json 0600 明文 | 加密存储 | 需回显表单且本机可信；加密密钥管理超出范围 |
| 前端状态 | React Context + fetch | Redux/React Query | 状态规模小，少依赖 |

---

## 9. 风险与待验证项

| 风险 | 影响 | 应对 |
|---|---|---|
| ImageBuilder 对 `packages/` 中自定义 apk 的索引（apk 需重建 `packages.adb`） | 自定义 apk 可能不被识别 | M5 前用真实 25.12 ImageBuilder 验证；若需手动重建索引，在编译前由后端调用自带 `apk` 生成 |
| 25.12 custom key 的格式要求（PEM 公钥路径、文件名约束） | key 不被 apk 信任 | 以 `openssl`/imagebuilder 实测；保留 `--allow-untrusted` 时的行为说明 |
| 24.10 `usign` 对非标准公钥（如 eamonxg.pub）的解析 | key 指纹计算失败 | 已确认 eamonxg.pub 可被 usign 解析；失败时给出明确错误 |
| ImmortalWrt 版本/资源路径差异 | 下载 404 | 路径规则与 OpenWrt 一致（已核对 25.12.2 索引）；M2 实测 |
| 配置包解压占满磁盘 | 服务不可用 | 限额 + 解压前检查可用空间（预留 2GB 余量） |
| 下载站不可达 | 第一步不可用 | 重试、TTL 缓存降级、清晰错误提示 |
| 构建耗时长（x86/64 约 2 分钟） | 用户误以为卡住 | 实时日志 + 状态条；SSE 断线可重连补齐 |

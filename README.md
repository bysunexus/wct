# WCT — OpenWrt Customization Tools

使用 OpenWrt / ImmortalWrt ImageBuilder 在线定制并编译路由器固件的 B/S 工具。前端 React + Ant Design，后端 Go（Gin + Viper + Zap），单个二进制内嵌前端页面。

## 功能

五步向导：

1. **选择镜像**：选择发行版（默认 OpenWrt，可选 ImmortalWrt）→ 版本（24.10.x、25.12.x、SNAPSHOT；不含 23.05）→ 型号；后端下载对应 ImageBuilder 压缩包并解压到 `/bwrtbuilder/{发行版}-{版本号}-{型号}-{CRC32}`，实时显示下载进度与预装软件列表；顶栏显示当前所选型号（悬停可查看完整 profile 与 target）。
2. **软件源**：可多选 dllkids、eamonxg 预设源，也可添加多个自定义源（必须指明适用于 25.12（apk）还是 24.10（opkg），源地址 + key 地址或 key 内容）；应用后显示 `repositories(.conf)` 完整内容与 `keys/` 清单。
3. **软件选择**：预装软件标签点击加 ❌ 剔除（编译时为 `-包名`）；可选软件列表实时列出当前软件源中的全部软件包（`data/packages.json` 有记录的附带描述与分类，其余仅显示包名；不在软件源中的包不会出现），可搜索名称/描述/分类、点击分类彩色标签按 `type` 筛选并点击添加；提供“一键添加常用软件”按钮，将 `data/common_packages`（每行一个包名）中的软件批量加入已选列表，已预装或当前软件源中不存在的软件自动忽略；上传自定义 `.apk`（25.12）或 `.ipk`（24.10）软件包；实时预览 `PACKAGES` 参数。
4. **配置固件**：固件大小（编译参数 `ROOTFS_PARTSIZE`，默认 1024，单位 MiB，范围 1～65536）、root 密码、WiFi SSID/密码、LAN IP/掩码、PPPoE 账号/密码，生成 `files/etc/uci-defaults/99-wct-config`；可上传配置文件包（zip/tar/tar.gz/tgz/tar.xz，解压到 `files/`，重复上传先清空），也可一键清空 `files/`。
5. **编译与下载**：实时显示编译输出；编译完成后产物复制到 `/bwrtimages`，以链接列表展示并可下载，同时提供“清理产物目录”按钮。

更多细节见 `docs/requirements.md`（需求文档）、`docs/design.md`（开发设计）、`docs/decisions.md`（决策记录）。

## 目录结构

```
cmd/wct/               后端入口（--config、--catalog、--common-packages、--static）
internal/
  api/                 Gin 路由与处理器（REST + SSE）
  builder/             核心业务：准备会话、软件源、软件、配置、构建
  catalog/             可选软件目录（data/packages.json）
  images/              产物目录管理
  session/             会话、事件总线、管理
  upstream/            上游版本/型号数据 + 元数据缓存
  webui/               内嵌前端（dist 由 make web 生成）
data/packages.json     可选软件目录 {"包名":{"description":"…","type":"…"}}
data/common_packages   常用软件列表（每行一个包名，“一键添加常用软件”使用）
configs/               配置示例与本地配置
web/                   正式前端（React + TypeScript + Ant Design + Vite）
demo/                  需求阶段的可点击演示页（纯前端 mock）
docs/                  需求、设计、决策
```

## 构建与运行

依赖：Go 1.22+、Node.js 18+ / npm。

```bash
make build          # 构建前端（内嵌）+ 后端二进制 bin/wct
./bin/wct --config configs/config.yaml
# 浏览器打开 http://127.0.0.1:8088
```

常用目标：

| 命令 | 说明 |
|---|---|
| `make web-install` | 安装前端依赖（`web/node_modules`） |
| `make web` | 仅构建前端到 `internal/webui/dist` |
| `make backend` | 仅构建后端 `bin/wct` |
| `make build` | 前端 + 后端（默认目标） |
| `make run` | 构建并启动，使用 `configs/config.yaml` |
| `make dev-backend` | 不内嵌前端，读取磁盘上的 `web/dist`，配合 `cd web && npm run dev`（Vite 已代理 `/api` 到 8088） |
| `make demo-build` | 单独构建演示页 `demo/dist` |
| `make test` / `make vet` | Go 测试 / 静态检查 |

## Docker

仓库提供多阶段 `Dockerfile`：阶段一用 Node 构建前端，阶段二用 Go 把前端内嵌进单个二进制，阶段三基于 `debian:bookworm-slim` 安装 ImageBuilder 所需宿主工具并运行 `wct`。

```bash
docker build -t wct .
docker run -d --name wct -p 8088:8088 \
  -v /host/bwrtbuilder:/bwrtbuilder \
  -v /host/bwrtimages:/bwrtimages \
  -v /host/wct-logs:/var/log/wct \
  wct
```

- 容器内通过 `WCT_SERVER_LISTEN=0.0.0.0:8088` 覆盖配置文件中的 `127.0.0.1:8088`，因此可以直接用 `-p 8088:8088` 访问。
- `/bwrtbuilder`（工作目录与下载缓存）、`/bwrtimages`（固件产物）、`/var/log/wct`（日志）建议挂载到宿主机以持久化。
- 默认配置内置在镜像的 `/app/configs/config.yaml`；如需自定义，可挂载配置文件到该路径，或通过 `WCT_*` 环境变量覆盖。
- `.dockerignore` 排除了 `web/node_modules`、`web/dist`、`bin`、`docs`、`demo` 等本机产物，前端与后端均在构建阶段重新生成。
- 容器内默认使用非 root 用户 `wct`（UID/GID `1000`）运行。挂载 `/bwrtbuilder`、`/bwrtimages`、`/var/log/wct` 时需确保宿主机目录对该 UID/GID 可写；如宿主机用户 UID 不同，可用 `docker build --build-arg WCT_UID=$(id -u) --build-arg WCT_GID=$(id -g) -t wct .` 重新构建，或 `sudo chown -R 1000:1000` 调整宿主机目录。

## GitHub Actions 自动构建镜像

仓库包含 `.github/workflows/docker.yml`：

- 推送到任意分支、推送 `v*` 标签、提交 Pull Request 或手动触发时，自动构建 Docker 镜像。
- 非 Pull Request 事件会登录 GHCR（使用 `GITHUB_TOKEN`）并推送镜像到 `ghcr.io/<owner>/<repo>`（仓库名自动转小写）。
- 标签规则：分支名、`sha-<短哈希>`、默认分支额外打 `latest`；`v*` 标签额外生成 `v*` 与语义化版本标签（如 `1.2.3`、`1.2`）。
- Pull Request 只构建验证，不推送镜像。

拉取示例：

```bash
docker pull ghcr.io/<owner>/<repo>:latest
```

首次推送后需到 GitHub 仓库的 Packages 页面确认镜像包可见性（默认可能为私有）；如为私有，拉取前需 `docker login ghcr.io`。

## 配置（configs/config.yaml）

- `server.listen`：默认 `127.0.0.1:8088`。对外暴露请自行加反向代理或改为 `0.0.0.0:8088`。
- `upstream.*`：上游地址、超时、重试与缓存 TTL。
- `build.jobs`：`make -j` 并行度。
- `log.*`：Zap 日志级别、目录（不可写时退回 stderr）与是否输出控制台。
- `limits.*`：自定义源数量、单个软件包大小、配置包压缩/解压大小与条目上限。
- 环境变量可覆盖配置：前缀 `WCT_`，`.` 换 `_`，如 `WCT_SERVER_LISTEN=0.0.0.0:8088`。

固定目录（不可通过配置修改）：工作目录 `/bwrtbuilder`，产物目录 `/bwrtimages`。

## 软件目录

可选软件列表以当前会话软件源（`repositories` / `repositories.conf` 中的全部仓库）实际提供的包为准：后端调用 ImageBuilder 自带的 `apk update`（25.12 / SNAPSHOT）或 `opkg update`（24.10）拉取仓库索引并提取包名，按仓库文件与 `keys/` 内容缓存 10 分钟，软件源变化后自动失效重取。

`data/packages.json` 只用于补充包的描述（`description`，必填）与分类（`type`，可空），不再决定列表中有哪些包：有记录的包按其中文描述与分类显示，没有记录的包仅显示包名，记录中存在但软件源里不存在的包不会显示。格式：

```json
{
  "luci-app-example": {
    "description": "中文描述（必填）",
    "type": "推荐"
  }
}
```

`type` 可空，界面按分类着色显示。修改后重启服务生效。

`data/common_packages` 为“一键添加常用软件”的数据源，每行一个包名（空行与 `#` 注释行忽略，重复项只保留第一个）；非法包名会在启动时报错并指出行号，文件不存在时仅记录警告、按钮无条目可添加。该接口为 `GET /api/v1/common-packages`，服务启动时读取一次，修改后需重启服务。

## 注意事项

- 这是在本机运行的单用户工具，未内置登录鉴权，请勿直接暴露到公网。
- 修改类接口（POST/PUT/DELETE）要求请求头 `X-WCT-Client: web`（防跨站表单提交）；curl 调试时请手动加上。
- 编译中的新构建请求返回 HTTP 409，不排队；不提供取消编译。
- 日志与错误信息不会输出密码/密钥内容；会话文件权限为 `0600`。
- `/bwrtbuilder/{日期-CRC32}` 目录会被复用：同一型号再次下载会复用并重置 WCT 托管内容（软件源、已选软件、配置、配置包）。
- `/bwrtimages` 只增不删（同名覆盖），需要时使用界面上的“清理产物目录”按钮手动清空。

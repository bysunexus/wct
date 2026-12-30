# WCT — OpenWrt Customization Tools

WCT 是一个在浏览器里定制 OpenWrt / ImmortalWrt 固件的小工具。你只需要按向导走完五步：选镜像、加软件源、挑软件、配参数、点编译，剩下的下载 ImageBuilder、打包固件和提供下载都由 WCT 完成。

前端使用 React + Ant Design，后端使用 Go（Gin + Viper + Zap）；前端资源会打进后端二进制，部署时只需要一个可执行文件（或一个 Docker 容器）。

## 界面预览

**第一步：选择发行版、版本和路由器型号**

![第一步：选择 ImageBuilder](docs/screenshots/step1-select.png)

**第五步：查看实时编译日志并下载固件**

![第五步：编译与下载](docs/screenshots/step5-build.png)

> 截图来自项目自带的交互演示页（`demo/`）。实际运行时的功能与操作流程一致，具体界面以实际版本为准。

## 快速开始

> **内存要求：最小 4 GB，推荐 8 GB。** 内存过小会导致 ImageBuilder 编译镜像失败；使用 Docker 时请确保容器可用内存（或宿主机空闲内存）满足要求，不要给容器设置低于 4 GB 的内存上限。

### 方式一：Docker Compose（推荐）

仓库自带 `compose.yaml`，会直接拉取 GitHub Actions 构建并发布到 GHCR 的镜像：

```bash
docker compose up -d
```

然后打开 <http://localhost:8088>。需要更新时执行：

```bash
docker compose pull && docker compose up -d
```

说明：

- 镜像地址为 `ghcr.io/bysunexus/wct:latest`；如果仓库 Packages 页面显示镜像为私有，请先执行 `docker login ghcr.io`。
- 数据保存在 Docker 命名卷 `wct-builder`（`/bwrtbuilder`）、`wct-images`（`/bwrtimages`）和 `wct-logs`（`/var/log/wct`）中，删除容器不会丢失编译工作区和固件。
- 容器使用非 root 用户 `wct`（UID/GID 默认 `1000`）运行，监听 `0.0.0.0:8088`。

### 方式二：Docker 手动运行

```bash
docker pull ghcr.io/bysunexus/wct:latest
docker run -d --name wct -p 8088:8088 \
  -v /host/bwrtbuilder:/bwrtbuilder \
  -v /host/bwrtimages:/bwrtimages \
  -v /host/wct-logs:/var/log/wct \
  ghcr.io/bysunexus/wct:latest
```

使用宿主机目录挂载时，请确保这些目录对容器内 UID/GID `1000` 可写（例如 `sudo chown -R 1000:1000 /host/bwrtbuilder /host/bwrtimages /host/wct-logs`）。如果宿主机用户 UID 不是 `1000`，也可以自行构建并调整：

```bash
docker build --build-arg WCT_UID=$(id -u) --build-arg WCT_GID=$(id -g) -t wct .
docker run -d --name wct -p 8088:8088 \
  -v /host/bwrtbuilder:/bwrtbuilder \
  -v /host/bwrtimages:/bwrtimages \
  -v /host/wct-logs:/var/log/wct \
  wct
```

### 方式三：直接运行二进制

依赖：Go 1.27.5+、Node.js 18+ / npm，以及 Linux 下的 ImageBuilder 宿主工具（`make`、`gcc`、`g++`、`perl`、`python3`、`rsync`、`unzip`、`bzip2`、`wget`、`file`、`patch`、`gzip`、`xz`、`zstd` 等）。

```bash
make build          # 构建前端并编译后端，生成 bin/wct
./bin/wct --config configs/config.yaml
# 浏览器打开 http://127.0.0.1:8088
```

默认只监听 `127.0.0.1:8088`。如果希望从其他机器访问，请修改 `configs/config.yaml` 的 `server.listen`，或设置环境变量 `WCT_SERVER_LISTEN=0.0.0.0:8088`。

## 使用步骤

### 第一步：选择并下载 ImageBuilder

1. 选择发行版：`OpenWrt` 或 `ImmortalWrt`。
2. 选择版本：支持 `24.10.x`、`25.12.x` 和 `SNAPSHOT`，不提供 `23.05` 及更早版本。
3. 搜索并选择路由器型号，右侧会显示 target、profile、架构、默认软件包和设备包。
4. 点击“下载并解压 ImageBuilder”。WCT 会自动下载压缩包、校验 SHA-256、计算 CRC32、解压并执行 `make info`，整个过程都有进度提示。

下载完成后的工作目录固定为：

```
/bwrtbuilder/{发行版}-{版本号}-{型号}-{CRC32}
```

例如 `/bwrtbuilder/openwrt-25.12.7-generic-1a2b3c4d`。同一型号再次进入第一步会复用该目录，并把软件源、已选软件、固件配置和 `files/` 重置为初始状态。

### 第二步：添加自定义软件源

这一步可以跳过，直接使用 ImageBuilder 自带的软件源。

- 可以勾选预设源：`dllkids`、`eamonxg`。
- 也可以添加自定义源，添加时需要明确它属于哪一代：
  - **25.12（apk）**：填写 `packages.adb` 源地址，以及 key 地址或直接填写 key 内容；
  - **24.10（opkg）**：填写 `Packages.gz` 源地址，以及 key 地址或直接填写 key 内容。
- 点击“应用软件源”后，WCT 会把源写入 `repositories`（25.12）或 `repositories.conf`（24.10），并把 key 保存到 `keys/`，同时在页面上展示最终内容和 key 清单。

### 第三步：选择软件

页面分为三块：

- **已选软件**：默认列出 ImageBuilder 的预装软件。点击预装标签会加上 ❌，表示编译时从固件中剔除（对应 `PACKAGES` 里的 `-包名`）；再次点击可以恢复。自己添加的软件点击标签即可移除。
- **可选软件**：列出当前软件源实际提供的全部软件包。可以按名称、中文描述或分类搜索，也可以点击彩色分类标签筛选；点击软件即可加入已选列表。有中文说明的包来自 `data/packages.json`，其余包只显示名称。
- **自定义软件包**：可以上传 `.apk`（25.12）或 `.ipk`（24.10）格式的软件包，文件保存在工作目录的 `packages/` 下，包名会自动加入 `PACKAGES`；列表里可以删除已上传的包。

此外，页面提供“一键添加常用软件”按钮，会按 `data/common_packages` 列表把软件批量加入已选列表；已经预装、已在列表或不在当前软件源中的包会被自动忽略。页面底部会实时预览最终的 `PACKAGES` 参数。

### 第四步：配置固件

在这里填写会写入固件的初始配置：

- 固件大小（`ROOTFS_PARTSIZE`，单位 MiB，默认 `1024`，范围 `1～65536`）
- root 用户密码
- WiFi 名称和密码（启用 WiFi 时生效）
- LAN 口 IP 地址和子网掩码
- WAN 口 PPPoE 拨号用户名和密码（启用 PPPoE 时生效）

这些配置会生成 `files/etc/uci-defaults/99-wct-config`，在路由器首次启动时执行。

也可以上传配置压缩包（支持 `zip`、`tar`、`tar.gz`、`tgz`、`tar.xz`），WCT 会把它解压到 `FILES` 参数对应的 `files/` 目录。重复上传会先清空 `files/` 再解压，页面也提供“清空配置目录”按钮。配置包中的绝对路径或越界符号链接会被自动跳过，不会导致上传失败。

### 第五步：编译与下载

点击“开始编译”后，页面会实时显示 `make image` 的输出日志。同一时间只允许一个编译任务，编译期间再次提交会返回 409；当前版本不提供取消编译按钮。

编译成功后：

- 固件产物会从工作目录的 `bin/` 复制到 `/bwrtimages`（同名文件会覆盖）；
- 页面下方会列出 `/bwrtimages` 中的所有文件，点击文件名即可下载；
- 可以点击“清理产物目录”手动清空 `/bwrtimages`（平时只增不删）。

## 配置说明

配置文件位于 `configs/config.yaml`（示例见 `configs/config.example.yaml`）。所有配置项都可以用环境变量覆盖，前缀为 `WCT_`，并把 `.` 换成 `_`，例如 `WCT_SERVER_LISTEN=0.0.0.0:8088`。

| 配置项 | 作用 |
|---|---|
| `server.listen` | 监听地址，默认 `127.0.0.1:8088` |
| `upstream.*` | OpenWrt / ImmortalWrt 上游地址、超时、重试次数和缓存时间 |
| `build.jobs` | `make -j` 并行度，留空时按 CPU 自动选择 |
| `log.level` / `log.dir` / `log.console` | 日志级别、日志目录和是否输出到控制台 |
| `limits.*` | 自定义源数量、软件包大小、配置压缩包大小/条目数/解压大小等限制 |

以下两个目录是代码内固定值，不能通过配置修改：

- `/bwrtbuilder`：ImageBuilder 下载缓存、工作目录和各会话数据
- `/bwrtimages`：编译完成的固件产物

## 软件目录数据

- `data/packages.json`：为可选软件补充中文描述（`description`，必填）和分类（`type`，可空），格式为：

  ```json
  {
    "luci-app-example": {
      "description": "示例插件",
      "type": "推荐"
    }
  }
  ```

  可选软件列表本身来自当前软件源实际提供的包：WCT 会调用 ImageBuilder 自带的 `apk update`（25.12 / SNAPSHOT）或 `opkg update`（24.10）刷新索引，再提取包名，并按软件源和 `keys/` 内容缓存约 10 分钟。修改 `packages.json` 后需要重启服务生效。

- `data/common_packages`：“一键添加常用软件”使用的列表，每行一个包名；空行和 `#` 开头的行会被忽略，重复项只保留第一个。格式不合法的包名会在启动时报错并指出行号；文件不存在时只记录警告，按钮不可用。

## 开发

### 目录结构

```
cmd/wct/               后端入口（--config、--catalog、--common-packages、--static）
internal/
  api/                 Gin 路由与处理器（REST + SSE）
  builder/             会话准备、软件源、软件、固件配置与编译
  catalog/             可选软件目录与常用软件列表
  images/              /bwrtimages 产物管理
  session/             会话、事件总线、管理
  upstream/            上游版本/型号数据与缓存
  webui/               内嵌前端静态资源
data/                  软件目录与常用软件列表
configs/               配置示例与本地配置
web/                   正式前端（React + TypeScript + Ant Design + Vite）
demo/                  需求阶段的可交互原型（纯前端 mock）
docs/                  需求、设计、决策记录与截图
```

### 常用命令

| 命令 | 说明 |
|---|---|
| `make build` | 构建前端 + 后端，生成 `bin/wct`（默认目标） |
| `make web` | 只构建前端到 `internal/webui/dist` |
| `make backend` | 只编译后端 `bin/wct` |
| `make run` | 构建并启动，使用 `configs/config.yaml` |
| `make dev-backend` | 不内嵌前端，读取 `web/dist` 启动后端（配合 `cd web && npm run dev`） |
| `make test` / `make vet` | Go 测试 / 静态检查 |
| `make demo-build` | 构建交互演示页 `demo/dist` |

`web/` 开发模式使用 Vite，已配置把 `/api` 代理到 `127.0.0.1:8088`。

## Docker 镜像自动发布

`.github/workflows/docker.yml` 会在以下情况自动构建镜像：

- 推送到任意分支
- 推送 `v*` 标签
- 提交 Pull Request（只构建验证，不推送）
- 手动触发 `workflow_dispatch`

构建成功后镜像会推送到 `ghcr.io/<owner>/<repo>`。标签包括分支名、`sha-<短哈希>`；默认分支额外打 `latest`；`v*` 标签还会生成对应版本标签。工作流使用 GitHub Actions 缓存加速后续构建，目标平台为 `linux/amd64`。

首次推送后，请到 GitHub 仓库的 Packages 页面确认镜像包可见性；私有镜像拉取前需要先登录：

```bash
docker login ghcr.io
```

## 注意事项

- 运行环境建议至少 4 GB 内存，推荐 8 GB；内存不足时镜像编译会失败。
- WCT 面向本机或内部使用，没有登录鉴权，请不要直接暴露到公网。
- 修改类接口（POST/PUT/DELETE）要求请求头 `X-WCT-Client: web`，用 curl 调试时请自行添加。
- 日志和错误信息不会输出密码或密钥内容；会话文件权限为 `0600`。
- 编译中的新请求会返回 HTTP 409，不排队；不提供取消编译。
- 同一型号再次使用时会复用 `/bwrtbuilder/{发行版}-{版本号}-{型号}-{CRC32}`，并重置 WCT 托管的内容（软件源、已选软件、配置和配置包）。
- 使用自定义软件源时，请确认源代际与当前固件代际一致（24.10 使用 opkg/ipk，25.12 使用 apk）。

更多设计与历史决策见 `docs/`：`requirements.md`（需求）、`design.md`（设计方案）、`decisions.md`（决策记录）。

## 许可证

本项目基于 GNU General Public License v3.0（GPL-3.0）许可发布，完整条款见 [LICENSE](LICENSE)。

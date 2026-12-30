# ---------- 阶段一：构建前端 ----------
FROM node:22-bookworm-slim AS web

WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# ---------- 阶段二：构建后端（内嵌前端） ----------
FROM golang:1.27.5-bookworm AS backend

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist/ /src/internal/webui/dist/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/wct ./cmd/wct

# ---------- 阶段三：运行镜像 ----------
FROM debian:bookworm-slim AS runtime

ARG WCT_UID=1000
ARG WCT_GID=1000

ENV DEBIAN_FRONTEND=noninteractive \
    WCT_SERVER_LISTEN=0.0.0.0:8088 \
    HOME=/home/wct

# ImageBuilder / OpenWrt 编译所需宿主工具
RUN apt-get update && apt-get install -y --no-install-recommends \
        build-essential make gcc g++ bash perl python3 python3-dev \
        python3-distutils python3-setuptools rsync unzip bzip2 wget curl \
        file which patch diffutils gawk grep xz-utils zstd cpio util-linux \
        libncurses-dev openssl ca-certificates git gettext flex bison \
        libssl-dev libelf-dev liblzma-dev libbsd-dev zlib1g-dev xsltproc \
        pigz pbzip2 pkg-config passwd \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY --from=backend /out/wct /usr/local/bin/wct
COPY configs/config.yaml /app/configs/config.yaml
COPY data/packages.json data/common_packages /app/data/

# 以非 root 用户运行；UID/GID 可通过 --build-arg 调整以匹配宿主机挂载目录属主
RUN groupadd -g "${WCT_GID}" wct \
    && useradd -u "${WCT_UID}" -g wct -m -d /home/wct -s /bin/bash wct \
    && mkdir -p /bwrtbuilder /bwrtimages /var/log/wct /home/wct \
    && chown -R wct:wct /bwrtbuilder /bwrtimages /var/log/wct /home/wct

EXPOSE 8088
VOLUME ["/bwrtbuilder", "/bwrtimages", "/var/log/wct"]

USER wct

ENTRYPOINT ["/usr/local/bin/wct"]
CMD ["--config", "/app/configs/config.yaml"]

// WCT 演示页的模拟数据与模拟逻辑。全部数据仅用于界面演示。

export const SOURCES = [
  { id: 'openwrt', name: 'OpenWrt', host: 'https://downloads.openwrt.org' },
  { id: 'immortalwrt', name: 'ImmortalWrt', host: 'https://downloads.immortalwrt.org' },
]

export const VERSIONS = {
  openwrt: {
    latest: '25.12.7',
    oldstable: '24.10.8',
    list: [
      '25.12.7', '25.12.6', '25.12.5', '25.12.4', '25.12.3', '25.12.2', '25.12.1', '25.12.0',
      '24.10.8', '24.10.7', '24.10.5', '24.10.4', '24.10.2', '24.10.1', '24.10.0',
    ],
  },
  immortalwrt: {
    latest: '25.12.2',
    oldstable: '24.10.7',
    list: ['25.12.2', '25.12.1', '25.12.0', '24.10.7', '24.10.6', '24.10.5', '24.10.3', '24.10.2', '24.10.0'],
  },
}

export const generationOf = (version) => version.split('.').slice(0, 2).join('.')
export const sourceOf = (id) => SOURCES.find((s) => s.id === id)

export const ARCH = {
  'x86/64': 'x86_64',
  'ramips/mt7621': 'mipsel_24kc',
  'mediatek/filogic': 'aarch64_cortex-a53',
  'mediatek/mt7622': 'aarch64_cortex-a53',
  'qualcommax/ipq807x': 'aarch64_cortex-a53',
  'ath79/generic': 'mips_24kc',
  'bcm27xx/bcm2711': 'aarch64_cortex-a72',
  'bcm27xx/bcm2710': 'aarch64_cortex-a53',
  'rockchip/armv8': 'aarch64_generic',
  'mvebu/cortexa9': 'arm_cortex-a9_vfpv3-d16',
  octeon: 'mips64_octeonplus',
  'sunxi/cortexa53': 'aarch64_cortex-a53',
}

// [target, vendor, model, id]
const SEEDS = [
  ['x86/64', 'Generic', 'x86/64', 'generic'],

  ['ramips/mt7621', 'Xiaomi', 'Mi Router 4A Gigabit', 'xiaomi_mi-router-4a-gigabit'],
  ['ramips/mt7621', 'Xiaomi', 'Mi Router 4A Gigabit v2', 'xiaomi_mi-router-4a-gigabit-v2'],
  ['ramips/mt7621', 'Xiaomi', 'Mi Router 3G', 'xiaomi_mi-router-3g'],
  ['ramips/mt7621', 'Xiaomi', 'Mi Router 4', 'xiaomi_mi-router-4'],
  ['ramips/mt7621', 'Xiaomi', 'Mi Router AC2100', 'xiaomi_mi-router-ac2100'],
  ['ramips/mt7621', 'Xiaomi', 'Redmi Router AC2100', 'xiaomi_redmi-router-ac2100'],
  ['ramips/mt7621', 'D-Link', 'DIR-860L B1', 'dlink_dir-860l-b1'],
  ['ramips/mt7621', 'D-Link', 'DIR-882 A1', 'dlink_dir882-a1'],
  ['ramips/mt7621', 'Newifi', 'Newifi D2', 'newifi-d2'],
  ['ramips/mt7621', 'PHICOMM', 'K2P', 'phicomm_k2p'],
  ['ramips/mt7621', 'Netgear', 'R6850', 'netgear_r6850'],
  ['ramips/mt7621', 'Linksys', 'E5600', 'linksys_e5600'],
  ['ramips/mt7621', 'Zyxel', 'WSM20', 'zyxel_wsm20'],
  ['ramips/mt7621', 'Ubiquiti', 'EdgeRouter X', 'ubnt_edgerouter-x'],
  ['ramips/mt7621', 'H3C', 'TX1800 Plus', 'h3c_tx1800-plus'],
  ['ramips/mt7621', 'JCG', 'Q20', 'jcg_q20'],
  ['ramips/mt7621', 'TP-Link', 'Archer C6 v3', 'tplink_archer-c6-v3'],
  ['ramips/mt7621', 'Netgear', 'WAC124', 'netgear_wac124'],
  ['ramips/mt7621', 'Cudy', 'WR1300', 'cudy_wr1300'],
  ['ramips/mt7621', 'ASUS', 'RT-AC57U', 'asus_rt-ac57u'],
  ['ramips/mt7621', 'MikroTik', 'hEX (RB750Gr3)', 'mikrotik_rb750gr3'],
  ['ramips/mt7621', 'Zyxel', 'LTE3301-Plus', 'zyxel_lte3301-plus'],

  ['mediatek/filogic', 'Xiaomi', 'Redmi Router AX6000', 'xiaomi_redmi-router-ax6000'],
  ['mediatek/filogic', 'Xiaomi', 'Redmi Router AX6000 (stock layout)', 'xiaomi_redmi-router-ax6000-stock'],
  ['mediatek/filogic', 'Xiaomi', 'Mi Router AX3000T', 'xiaomi_mi-router-ax3000t'],
  ['mediatek/filogic', 'Xiaomi', 'Mi Router WR30U', 'xiaomi_mi-router-wr30u'],
  ['mediatek/filogic', 'GL.iNet', 'GL-MT3000', 'glinet_gl-mt3000'],
  ['mediatek/filogic', 'GL.iNet', 'GL-MT6000', 'glinet_gl-mt6000'],
  ['mediatek/filogic', 'GL.iNet', 'GL-MT2500', 'glinet_gl-mt2500'],
  ['mediatek/filogic', 'Cudy', 'TR3000 v1', 'cudy_tr3000-v1'],
  ['mediatek/filogic', 'Cudy', 'WR3000 v1', 'cudy_wr3000-v1'],
  ['mediatek/filogic', 'TP-Link', 'TL-XDR6088', 'tplink_tl-xdr6088'],
  ['mediatek/filogic', 'TP-Link', 'TL-XDR6086', 'tplink_tl-xdr6086'],
  ['mediatek/filogic', 'JDCloud', 'RE-CP-03', 'jdcloud_re-cp-03'],
  ['mediatek/filogic', 'CMCC', 'RAX3000M', 'cmcc_rax3000m'],
  ['mediatek/filogic', 'H3C', 'Magic NX30 Pro', 'h3c_magic-nx30-pro'],
  ['mediatek/filogic', 'Qihoo 360', 'T7', 'qihoo_360-t7'],
  ['mediatek/filogic', 'Netgear', 'WAX206', 'netgear_wax206'],
  ['mediatek/filogic', 'ASUS', 'TUF-AX4200', 'asus_tuf-ax4200'],
  ['mediatek/filogic', 'Zyxel', 'NWA50AX Pro', 'zyxel_nwa50ax-pro'],
  ['mediatek/filogic', 'Bananapi', 'BPi-R4', 'bananapi_bpi-r4'],
  ['mediatek/filogic', 'Ubiquiti', 'UniFi 6 LR', 'ubnt_unifi-6-lr-v1'],

  ['mediatek/mt7622', 'Xiaomi', 'Redmi Router AX6S', 'xiaomi_redmi-router-ax6s'],
  ['mediatek/mt7622', 'Totolink', 'X5000R', 'totolink_x5000r'],
  ['mediatek/mt7622', 'Linksys', 'E8450', 'linksys_e8450-ubi'],
  ['mediatek/mt7622', 'Belkin', 'RT3200', 'belkin_rt3200-ubi'],

  ['qualcommax/ipq807x', 'Xiaomi', 'Mi Router AX3600', 'xiaomi_ax3600'],
  ['qualcommax/ipq807x', 'Xiaomi', 'Mi Router AX9000', 'xiaomi_ax9000'],
  ['qualcommax/ipq807x', 'Xiaomi', 'Redmi Router AX6', 'redmi_ax6'],
  ['qualcommax/ipq807x', 'Xiaomi', 'Redmi Router AX6 (stock layout)', 'redmi_ax6-stock'],
  ['qualcommax/ipq807x', 'Zyxel', 'NBG7815', 'zyxel_nbg7815'],
  ['qualcommax/ipq807x', 'Netgear', 'RAX120v2', 'netgear_rax120v2'],
  ['qualcommax/ipq807x', 'Linksys', 'MX5300', 'linksys_mx5300'],
  ['qualcommax/ipq807x', 'Buffalo', 'WXR-5950AX12', 'buffalo_wxr-5950ax12'],
  ['qualcommax/ipq807x', 'QNAP', 'QHora-301W', 'qnap_qhora-301w'],
  ['qualcommax/ipq807x', 'Edgecore', 'EAP102', 'edgecore_eap102'],
  ['qualcommax/ipq807x', 'Netgear', 'WAX218', 'netgear_wax218'],

  ['ath79/generic', 'TP-Link', 'Archer C7 v2', 'tplink_archer-c7-v2'],
  ['ath79/generic', 'TP-Link', 'Archer C7 v5', 'tplink_archer-c7-v5'],
  ['ath79/generic', 'TP-Link', 'TL-WDR4300 v1', 'tplink_tl-wdr4300-v1'],
  ['ath79/generic', 'TP-Link', 'TL-WR1043ND v2', 'tplink_tl-wr1043nd-v2'],
  ['ath79/generic', 'Ubiquiti', 'UniFi AC LR', 'ubnt_unifi-ap-ac-lr'],
  ['ath79/generic', 'Ubiquiti', 'UniFi AC Pro', 'ubnt_unifi-ap-ac-pro'],
  ['ath79/generic', 'Netgear', 'WNDR3700 v2', 'netgear_wndr3700-v2'],
  ['ath79/generic', 'Buffalo', 'WZR-HP-G300NH', 'buffalo_wzr-hp-g300nh'],

  ['bcm27xx/bcm2711', 'Raspberry Pi', '4B 1GB', 'rpi-4b-1gb'],
  ['bcm27xx/bcm2711', 'Raspberry Pi', '4B 2GB', 'rpi-4b-2gb'],
  ['bcm27xx/bcm2711', 'Raspberry Pi', '4B 4GB', 'rpi-4b-4gb'],
  ['bcm27xx/bcm2711', 'Raspberry Pi', '4B 8GB', 'rpi-4b-8gb'],
  ['bcm27xx/bcm2711', 'Raspberry Pi', 'Compute Module 4', 'rpi-cm4'],
  ['bcm27xx/bcm2710', 'Raspberry Pi', '3B', 'rpi-3b'],
  ['bcm27xx/bcm2710', 'Raspberry Pi', '3B Plus', 'rpi-3b-plus'],

  ['rockchip/armv8', 'FriendlyElec', 'NanoPi R2C', 'friendlyarm_nanopi-r2c'],
  ['rockchip/armv8', 'FriendlyElec', 'NanoPi R2S', 'friendlyarm_nanopi-r2s'],
  ['rockchip/armv8', 'FriendlyElec', 'NanoPi R4S', 'friendlyarm_nanopi-r4s'],
  ['rockchip/armv8', 'FriendlyElec', 'NanoPi R5S', 'friendlyarm_nanopi-r5s'],
  ['rockchip/armv8', 'FriendlyElec', 'NanoPi R6S', 'friendlyarm_nanopi-r6s'],
  ['rockchip/armv8', 'Xunlong', 'Orange Pi R1 Plus', 'xunlong_orangepi-r1-plus'],
  ['rockchip/armv8', 'Xunlong', 'Orange Pi R1 Plus LTS', 'xunlong_orangepi-r1-plus-lts'],
  ['rockchip/armv8', 'Radxa', 'Rock 3A', 'radxa_rock-3a'],
  ['rockchip/armv8', 'Radxa', 'E25', 'radxa_e25'],
  ['rockchip/armv8', 'Firefly', 'ROC-RK3328-CC', 'firefly_roc-rk3328-cc'],

  ['mvebu/cortexa9', 'Linksys', 'WRT3200ACM', 'linksys_wrt3200acm'],
  ['mvebu/cortexa9', 'Linksys', 'WRT1900ACS', 'linksys_wrt1900acs'],
  ['mvebu/cortexa9', 'Linksys', 'WRT32X', 'linksys_wrt32x'],
  ['mvebu/cortexa9', 'GL.iNet', 'GL-MV1000', 'glinet_gl-mv1000'],
  ['mvebu/cortexa9', 'Marvell', 'Armada 3720 DB', 'marvell_armada-3720-db'],

  ['octeon', 'Ubiquiti', 'EdgeRouter Lite', 'ubnt_edgerouter-lite'],
  ['octeon', 'Ubiquiti', 'EdgeRouter 4', 'ubnt_edgerouter-4'],
  ['octeon', 'Ubiquiti', 'EdgeRouter 6P', 'ubnt_edgerouter-6p'],

  ['sunxi/cortexa53', 'Xunlong', 'Orange Pi One Plus', 'xunlong_orangepi-one-plus'],
  ['sunxi/cortexa53', 'Xunlong', 'Orange Pi Zero Plus2', 'xunlong_orangepi-zero-plus2'],
  ['sunxi/cortexa53', 'FriendlyElec', 'NanoPi NEO Plus2', 'friendlyarm_nanopi-neo-plus2'],
]

export const MODELS = SEEDS.map(([target, vendor, model, id]) => ({
  target,
  vendor,
  model,
  id,
  key: `${target}/${id}`,
  title: `${vendor} ${model}`,
}))

export function findModel(modelKey) {
  return MODELS.find((m) => m.key === modelKey)
}

export function searchModels(models, query) {
  const q = query.trim().toLowerCase()
  if (!q) return models
  const terms = q.split(/\s+/)
  return models.filter((m) => {
    const hay = `${m.vendor} ${m.model} ${m.target} ${m.id}`.toLowerCase()
    return terms.every((t) => hay.includes(t))
  })
}

export function hashHex(str, len = 8) {
  let h1 = 0x811c9dc5
  let h2 = 0x1000193
  for (let i = 0; i < str.length; i++) {
    const c = str.charCodeAt(i)
    h1 = Math.imul(h1 ^ c, 0x01000193) >>> 0
    h2 = Math.imul(h2 ^ (c + i), 0x85ebca6b) >>> 0
  }
  return (h1.toString(16).padStart(8, '0') + h2.toString(16).padStart(8, '0')).slice(0, len)
}

export const fingerprint = (str) => hashHex(str, 16)

const X86_DEFAULT = (gen) => [
  'base-files', 'ca-bundle', 'dropbear', 'fstools', 'libc', 'libgcc', 'libustream-mbedtls',
  'logd', 'mtd', 'netifd', 'uci', 'uclient-fetch', 'urandom-seed', 'urngd', 'partx-utils',
  'mkf2fs', 'e2fsprogs', 'kmod-button-hotplug', 'grub2-bios-setup', 'procd-ujail', 'dnsmasq',
  'firewall4', 'nftables', 'kmod-nft-offload', 'odhcp6c', 'odhcpd-ipv6only', 'ppp',
  'ppp-mod-pppoe', gen === '25.12' ? 'apk-mbedtls' : 'opkg',
]

const COMMON_DEFAULT = (gen) => [
  'base-files', 'ca-bundle', 'dropbear', 'fstools', 'libc', 'libgcc', 'libustream-mbedtls',
  'logd', 'mtd', 'netifd', 'uci', 'uclient-fetch', 'urandom-seed', 'urngd', 'kmod-gpio-button-hotplug',
  'procd-ujail', 'dnsmasq', 'firewall4', 'nftables', 'kmod-nft-offload', 'odhcp6c',
  'odhcpd-ipv6only', 'ppp', 'ppp-mod-pppoe', 'kmod-usb3',
  gen === '25.12' ? 'apk-mbedtls' : 'opkg',
]

const WIFI_DEFAULT = {
  'ramips/mt7621': ['wpad-basic-mbedtls', 'kmod-mt7603', 'kmod-mt76x2'],
  'mediatek/filogic': ['wpad-basic-mbedtls', 'kmod-mt7915e', 'kmod-mt7986-firmware'],
  'mediatek/mt7622': ['wpad-basic-mbedtls', 'kmod-mt7915e'],
  'qualcommax/ipq807x': ['wpad-basic-mbedtls', 'kmod-ath11k', 'ath11k-firmware-ipq8074'],
  'ath79/generic': ['wpad-basic-mbedtls', 'kmod-ath9k', 'kmod-ath10k'],
  'bcm27xx/bcm2711': ['wpad-basic-mbedtls', 'kmod-brcmfmac', 'brcmfmac-firmware-43455-sdio'],
  'bcm27xx/bcm2710': ['wpad-basic-mbedtls', 'kmod-brcmfmac', 'brcmfmac-firmware-43430-sdio'],
}

const DEVICE_PACKAGES = {
  'x86/64': [
    'kmod-amazon-ena', 'kmod-amd-xgbe', 'kmod-bnx2', 'kmod-dwmac-intel', 'kmod-e1000e',
    'kmod-e1000', 'kmod-forcedeth', 'kmod-fs-vfat', 'kmod-igb', 'kmod-igc', 'kmod-ixgbe',
    'kmod-r8169', 'kmod-tg3', 'kmod-drm-i915',
  ],
  'ramips/mt7621': ['kmod-mt7603', 'kmod-mt76x2', 'kmod-mt7530', 'kmod-mmc', 'kmod-sdhci-mt7620', 'kmod-usb-ledtrig-usbport'],
  'mediatek/filogic': ['kmod-mt7915e', 'kmod-mt7986-firmware', 'kmod-mt7530', 'kmod-mmc', 'kmod-hwmon-pwmfan', 'kmod-phy-aquantia', 'kmod-rtc-pcf8563'],
  'mediatek/mt7622': ['kmod-mt7915e', 'kmod-mt7530', 'kmod-mmc'],
  'qualcommax/ipq807x': ['kmod-ath11k', 'ath11k-firmware-ipq8074', 'ath11k-firmware-qcn9074', 'kmod-mmc'],
  'ath79/generic': ['kmod-ath9k', 'kmod-ath10k', 'kmod-usb2', 'kmod-usb-ledtrig-usbport'],
  'bcm27xx/bcm2711': ['kmod-usb-dwc2', 'kmod-usb-xhci-hcd', 'kmod-brcmfmac', 'kmod-i2c-bcm2835', 'kmod-sdhci'],
  'bcm27xx/bcm2710': ['kmod-usb-dwc2', 'kmod-brcmfmac', 'kmod-sdhci'],
  'rockchip/armv8': ['kmod-rtc-rk808', 'kmod-mmc', 'kmod-phy-realtek', 'kmod-usb-net-rtl8152'],
  'mvebu/cortexa9': ['kmod-mwlwifi', 'mwlwifi-firmware-88w8964', 'kmod-mmc', 'kmod-i2c-mv64xxx'],
  octeon: ['kmod-usb-ehci', 'kmod-usb-ohci', 'kmod-usb2', 'kmod-usb3', 'kmod-crypto-ghash'],
  'sunxi/cortexa53': ['kmod-usb-ehci', 'kmod-usb-ohci', 'kmod-usb2', 'kmod-rtc-sunxi'],
}

export function makeInfo(session) {
  const { source, version, target, profile } = session
  const gen = generationOf(version)
  const defaults = target === 'x86/64'
    ? X86_DEFAULT(gen)
    : [...COMMON_DEFAULT(gen), ...(WIFI_DEFAULT[target] || [])]
  const profilePkgs = DEVICE_PACKAGES[target] || []
  const revision = `r${Math.floor(30000 + (parseInt(hashHex(source + version + target, 4), 16) % 9000))}-${hashHex(version + target + profile, 8)}`
  return { defaultPackages: defaults, profilePackages: profilePkgs, profileExcludes: [], revision, arch: ARCH[target] || 'generic' }
}

export function imageBuilderName({ source, version, target }) {
  return `${source}-imagebuilder-${version}-${target.replace(/\//g, '-')}.Linux-x86_64.tar.zst`
}

export function archiveInfo(session) {
  const filename = imageBuilderName(session)
  const size = 38_500_000 + parseInt(hashHex(filename, 6), 16) % 2_000_000
  const crc = hashHex(`${session.source}|${session.version}|${session.target}|${session.profile}`, 8)
  const now = new Date()
  const ymd = `${now.getFullYear()}${String(now.getMonth() + 1).padStart(2, '0')}${String(now.getDate()).padStart(2, '0')}`
  return { filename, size, crc, dirName: `${ymd}-${crc}` }
}

export function buildPaths(session) {
  const info = archiveInfo(session)
  const workDir = `/bwrtbuilder/${info.dirName}`
  return {
    workDir,
    filesDir: `${workDir}/files`,
    binDir: `${workDir}/bin`,
    imagesDir: '/bwrtimages',
    ...info,
  }
}

// ---------------- 软件目录种子数据 ----------------

export const CATALOG = [
  ['luci-app-passwall', '多功能代理插件，支持 Xray / sing-box / Hysteria 等核心', '翻墙'],
  ['luci-app-openclash', '基于 Clash 内核的代理客户端，支持订阅与规则分流', '翻墙'],
  ['luci-app-ssr-plus', 'SSR Plus+ 代理插件，支持多种协议与分流规则', '翻墙'],
  ['luci-app-vssr', '支持 V2Ray / Xray / Trojan / Shadowsocks 的代理面板', '翻墙'],
  ['luci-app-bypass', '轻量级代理插件，支持 Xray 与 sing-box 核心', '翻墙'],
  ['luci-app-xray', 'Xray 核心的 LuCI 管理界面', '翻墙'],
  ['luci-app-trojan', 'Trojan 客户端 LuCI 配置界面', '翻墙'],
  ['luci-app-v2raya', 'V2RayA 的 LuCI 集成，支持透明代理与节点管理', '翻墙'],
  ['sing-box', '通用代理核心，支持一整套入站与出站协议', '翻墙'],
  ['xray-core', 'Xray 代理核心', '翻墙'],
  ['v2ray-geoip', 'V2Ray 使用的 GeoIP 数据库', '翻墙'],
  ['v2ray-domain-list-community', 'V2Ray 使用的社区域名列表', '翻墙'],

  ['luci-app-adguardhome', 'AdGuard Home DNS 去广告与防污染，带 LuCI 管理页', '网络'],
  ['adguardhome', 'AdGuard Home DNS 服务器', '网络'],
  ['luci-app-smartdns', 'SmartDNS 智能 DNS 解析插件', '网络'],
  ['luci-app-mosdns', 'MosDNS 域名分流与 DNS 缓存，带 LuCI 管理', '网络'],
  ['luci-app-ddns', '动态域名解析（DDNS）配置界面', '网络'],
  ['luci-app-upnp', 'UPnP / NAT-PMP 端口映射服务', '网络'],
  ['luci-app-wol', '局域网网络唤醒工具', '网络'],
  ['luci-app-nlbwmon', '按设备统计网络带宽与流量', '网络'],
  ['luci-app-wireguard', 'WireGuard VPN 的 LuCI 配置界面', '网络'],
  ['luci-app-openvpn', 'OpenVPN 客户端 / 服务端配置界面', '网络'],
  ['luci-app-frpc', 'FRP 内网穿透客户端', '网络'],
  ['luci-app-frps', 'FRP 内网穿透服务端', '网络'],
  ['luci-app-zerotier', 'ZeroTier 组网插件', '网络'],
  ['luci-app-tailscale', 'Tailscale 远程组网插件', '网络'],
  ['luci-app-easytier', 'EasyTier 去中心化组网插件', '网络'],
  ['luci-app-pbr', '基于策略的路由与出口分流', '网络'],
  ['luci-app-sqm', '智能队列管理（SQM），降低缓冲导致的高延迟', '网络'],
  ['luci-app-turboacc', '网络加速与软件流量分载合集', '网络'],
  ['luci-app-nginx', 'Nginx 反向代理与 Web 服务管理界面', '网络'],
  ['luci-app-uhttpd', 'uHTTPd Web 服务配置界面', '网络'],
  ['luci-app-acme', 'ACME 自动申请和续期 Let\'s Encrypt 证书', '网络'],
  ['luci-app-watchcat', '断网自动检测与重连', '网络'],
  ['luci-app-syncdial', '多拨与负载均衡插件', '网络'],
  ['luci-app-softether', 'SoftEther VPN 服务端图形界面', '网络'],
  ['luci-app-cpufreq', 'CPU 调频策略与温度查看', '其他'],

  ['luci-app-samba4', '共享文件夹（Samba 网络共享）管理界面', '存储'],
  ['luci-app-ksmbd', 'KSMBd 内核态 SMB 共享服务管理界面', '存储'],
  ['luci-app-webdav', 'WebDAV 文件服务器管理界面', '存储'],
  ['luci-app-rclone', 'Rclone 云盘挂载与同步管理界面', '存储'],
  ['luci-app-alist', 'AList 网盘列表程序，支持挂载多种网盘', '存储'],
  ['luci-app-cifs-mount', '挂载远程 SMB/CIFS 共享目录', '存储'],
  ['luci-app-diskman', '磁盘分区、格式化与挂载工具', '存储'],
  ['luci-app-hd-idle', '硬盘空闲自动休眠', '存储'],
  ['luci-app-aria2', 'Aria2 下载器 LuCI 管理界面', '下载'],
  ['luci-app-qbittorrent', 'qBittorrent 下载器管理界面', '下载'],
  ['luci-app-transmission', 'Transmission BT 下载管理界面', '下载'],
  ['luci-app-minidlna', 'DLNA 家庭媒体服务器', '媒体'],
  ['luci-app-upmpdcli', 'UPnP/DLNA 音频渲染控制', '媒体'],
  ['luci-app-udpxy', 'IPTV 组播转单播代理', '媒体'],

  ['luci-app-docker', 'Docker 容器管理（推荐使用 Dockerman）', '其他'],
  ['luci-app-dockerman', 'Docker 容器可视化管理界面', '其他'],
  ['luci-app-homeassistant', 'Home Assistant 智能家居套件', '其他'],
  ['luci-app-nodered', 'Node-RED 可视化流程编排', '其他'],
  ['luci-app-ttyd', '网页终端', '其他'],
  ['luci-app-filetransfer', '网页文件管理与传输', '其他'],
  ['luci-app-temp-status', 'CPU、WiFi 温度实时查看', '其他'],
  ['luci-app-netdata', 'Netdata 实时性能监控', '其他'],
  ['luci-app-prometheus', 'Prometheus 节点指标导出', '其他'],
  ['luci-app-usb-printer', 'USB 打印机共享', '其他'],
  ['luci-app-printserver', '打印服务器管理', '其他'],

  ['luci-theme-argon', 'Argon 主题，简洁现代的 LuCI 主题', '主题'],
  ['luci-app-argon-config', 'Argon 主题配置界面', '主题'],
  ['luci-theme-design', 'Design 主题', '主题'],

  ['curl', '命令行 URL 传输工具', '推荐'],
  ['wget-ssl', '支持 HTTPS 的 wget', '推荐'],
  ['htop', '交互式系统进程查看器', '推荐'],
  ['nano', '轻量级文本编辑器', '推荐'],
  ['vim', '强大的文本编辑器', '推荐'],
  ['bash', 'GNU Bash Shell', '推荐'],
  ['tmux', '终端多路复用器', '推荐'],
  ['openssh-sftp-server', 'SFTP 服务，配合 WinSCP 等工具传文件', '推荐'],
  ['tcpdump', '命令行抓包工具', '网络'],
  ['iputils-ping', 'ping 命令', '推荐'],
  ['bind-dig', 'DNS 查询工具 dig', '网络'],
  ['socat', '多用途网络转发工具', '网络'],
  ['ca-certificates', 'CA 根证书集合', '必备'],
  ['luci-app-advanced-reboot', '高级重启菜单，可在不同固件分区间切换重启', '其他'],
].map(([name, description, type]) => ({ name, description, type }))

// ---------------- 软件源 ----------------

export const PRESET_META = [
  { id: 'dllkids', label: 'dllkids 软件源', desc: '社区维护的插件合集，按架构提供 apk / ipk 源' },
  { id: 'eamonxg', label: 'eamonxg 软件源', desc: '第三方插件源，25.12 使用 apk，24.10 使用 ipk' },
]

export function presetRepo(preset, generation, arch) {
  if (preset === 'dllkids') {
    return generation === '25.12'
      ? {
          line: `https://down.dllkids.xyz/openwrt-feed/25.12/${arch}/packages.adb`,
          keyUrl: 'https://down.dllkids.xyz/openwrt-feed/keys/dllkids-feed.pub.pem',
          keyFile: 'dllkids-feed.pub.pem',
        }
      : {
          line: `src/gz dllkids_feed https://down.dllkids.xyz/openwrt-feed/24.10/${arch}/Packages.gz`,
          keyUrl: 'https://down.dllkids.xyz/openwrt-feed/keys/dllkids-feed.pub',
          keyFromUrl: true,
        }
  }
  return generation === '25.12'
    ? {
        line: 'https://openwrt.eamonxg.fun/snapshots/apk/packages.adb',
        keyUrl: 'https://openwrt.eamonxg.fun/eamonxg.pem',
        keyFile: 'eamonxg.pem',
      }
    : {
        line: 'src/gz eamonxg https://openwrt.eamonxg.fun/snapshots/opkg',
        keyUrl: 'https://openwrt.eamonxg.fun/eamonxg.pub',
        keyFromUrl: true,
      }
}

export function baselineRepo(session) {
  const host = sourceOf(session.source).host
  const { version, target, arch, generation } = session
  if (generation === '25.12') {
    return [
      `${host}/releases/${version}/targets/${target}/packages/packages.adb`,
      `${host}/releases/${version}/packages/${arch}/base/packages.adb`,
      `${host}/releases/${version}/packages/${arch}/luci/packages.adb`,
      `${host}/releases/${version}/packages/${arch}/packages/packages.adb`,
      `${host}/releases/${version}/packages/${arch}/routing/packages.adb`,
      `${host}/releases/${version}/packages/${arch}/telephony/packages.adb`,
    ].join('\n')
  }
  const pkg = session.source === 'openwrt' ? 'openwrt' : 'immortalwrt'
  return [
    '## Remote package repositories',
    '',
    `src/gz ${pkg}_core ${host}/releases/${version}/targets/${target}/packages`,
    `src/gz ${pkg}_base ${host}/releases/${version}/packages/${arch}/base`,
    `src/gz ${pkg}_luci ${host}/releases/${version}/packages/${arch}/luci`,
    `src/gz ${pkg}_packages ${host}/releases/${version}/packages/${arch}/packages`,
    `src/gz ${pkg}_routing ${host}/releases/${version}/packages/${arch}/routing`,
    `src/gz ${pkg}_telephony ${host}/releases/${version}/packages/${arch}/telephony`,
    '',
    '## This is the local package repository, runtimes, and libraries',
    'src imagebuilder file:packages',
  ].join('\n')
}

// ---------------- 配置脚本 ----------------

export const shQuote = (value) => `'${String(value).replace(/'/g, `'\\''`)}'`

export const DEFAULT_CONFIG = {
  rootPassword: '',
  wifi: { enabled: false, ssid: '', password: '' },
  lan: { enabled: true, ipaddr: '192.168.1.1', netmask: '255.255.255.0' },
  pppoe: { enabled: false, username: '', password: '' },
}

export function generateScript(cfg) {
  const lines = ['#!/bin/sh', '# Generated by WCT. Runs once on first boot, then init removes it.']
  let hasContent = false

  if (cfg.rootPassword) {
    hasContent = true
    const q = shQuote(cfg.rootPassword)
    lines.push(`(echo ${q}; sleep 1; echo ${q}) | passwd root`)
  }
  if (cfg.wifi.enabled) {
    hasContent = true
    lines.push(
      'for s in $(uci -q show wireless | sed -n \'s/^wireless\\.\\([^=]*\\)=wifi-iface$/\\1/p\'); do',
      `  uci set wireless."$s".ssid=${shQuote(cfg.wifi.ssid)}`,
      `  uci set wireless."$s".key=${shQuote(cfg.wifi.password)}`,
      "  uci set wireless.\"$s\".encryption='sae-mixed'",
      "  uci set wireless.\"$s\".disabled='0'",
      'done',
    )
  }
  if (cfg.lan.enabled && (cfg.lan.ipaddr !== '192.168.1.1' || cfg.lan.netmask !== '255.255.255.0')) {
    hasContent = true
    lines.push(
      `uci set network.lan.ipaddr=${shQuote(cfg.lan.ipaddr)}`,
      `uci set network.lan.netmask=${shQuote(cfg.lan.netmask)}`,
    )
  }
  if (cfg.pppoe.enabled) {
    hasContent = true
    lines.push(
      "uci set network.wan.proto='pppoe'",
      `uci set network.wan.username=${shQuote(cfg.pppoe.username)}`,
      `uci set network.wan.password=${shQuote(cfg.pppoe.password)}`,
      'uci -q delete network.wan.ipaddr',
      'uci -q delete network.wan.netmask',
    )
  }
  if (!hasContent) return ''
  lines.push('uci commit', 'exit 0')
  return lines.join('\n') + '\n'
}

export function parseUploadPackageName(filename, generation) {
  const lower = filename.toLowerCase()
  if (generation === '25.12' && !lower.endsWith('.apk')) return null
  if (generation === '24.10' && !lower.endsWith('.ipk')) return null
  if (generation === '25.12') {
    const m = filename.replace(/\.apk$/i, '').match(/^(.+?)-\d[^-]*(?:-r\d+)?$/)
    return m ? m[1] : filename.replace(/\.apk$/i, '')
  }
  return filename.replace(/\.ipk$/i, '').split('_')[0]
}

// ---------------- 构建输出模拟 ----------------

export function buildScript(session, packagesParam) {
  const { workDir, filesDir, binDir } = buildPaths(session)
  const gen = session.generation
  const { version, target, profile, arch, source } = session
  const tag = `${source}-${version}-${target.replace(/\//g, '-')}-${profile}`
  const pkgs = packagesParam ? ` PACKAGES="${packagesParam}"` : ' PACKAGES=""'
  const out = []
  const run = `make -j4 image PROFILE=${profile}${pkgs} FILES="${filesDir}" BIN_DIR="${binDir}"`
  out.push(`$ ${run}`)
  out.push('Checking build system dependencies:')
  out.push('[ -d /tmp ] || mkdir -p /tmp ...')
  out.push('BUILD_NLS support: ok')
  out.push(`rm -rf ${workDir}/build_dir/target-${arch}_musl* ${workDir}/staging_dir/target-*`)
  out.push(`mkdir -p ${workDir}/build_dir/target-${arch}_musl ${workDir}/staging_dir/target-${arch}_musl ${binDir}`)
  out.push(`make[1]: Entering directory '${workDir}'`)
  out.push(`mkdir -p ${workDir}/staging_dir/host/stamp`)
  out.push('Collecting package info:')
  const feeds = gen === '25.12'
    ? [`targets/${target}/packages/packages.adb`, `packages/${arch}/base/packages.adb`, `packages/${arch}/luci/packages.adb`, `packages/${arch}/packages/packages.adb`]
    : [`targets/${target}/packages/Packages.gz`, `packages/${arch}/base/Packages.gz`, `packages/${arch}/luci/Packages.gz`, `packages/${arch}/packages/Packages.gz`]
  for (const f of feeds) {
    out.push(`Downloading https://downloads.${source === 'openwrt' ? 'openwrt.org' : 'immortalwrt.org'}/releases/${version}/${f}`)
  }
  out.push('Downloading https://down.dllkids.xyz/openwrt-feed/25.12/x86_64/packages.adb')
  out.push('Updated list of available packages in staging_dir/target/pkginfo')
  if (gen === '25.12') {
    out.push('apk add --root staging_dir/target --no-scripts --no-chown --repository=...')
  } else {
    out.push('opkg --volatile-cache -f repositories.conf --offline-root staging_dir/root --add ...')
  }
  out.push(`Installing package: ${(session.defaultPackages || []).slice(0, 8).join(' ')} ...`)
  out.push('Installing package: luci-app-passwall ...')
  out.push('Installing package: xray-core ...')
  out.push(`Building target-${arch}_musl image ...`)
  out.push(`mkdir -p ${workDir}/build_dir/target-${arch}_musl/root.squashfs/etc/uci-defaults`)
  out.push(`cp -fpR ${filesDir}/. ${workDir}/build_dir/target-${arch}_musl/root.squashfs/`)
  out.push('Configuring root password and network on first boot (etc/uci-defaults/99-wct-config)')
  out.push('Generating squashfs root filesystem image')
  out.push(`Building images for ${target} - ${profile}`)
  const img = (suffix) => `/bwrtimages/${tag}-${suffix}`
  const exts = target === 'x86/64'
    ? ['squashfs-combined-efi.img.gz', 'squashfs-combined.img.gz', 'ext4-combined-efi.img.gz', 'ext4-combined.img.gz', 'rootfs.tar.gz']
    : ['squashfs-sysupgrade.bin', 'squashfs-factory.bin', 'rootfs.tar.gz']
  out.push('Calculating checksums...')
  for (const e of exts) {
    out.push(`cp ${workDir}/bin/${tag}-${e} ${img(e)}`)
  }
  out.push('INFO: Build completed successfully')
  out.push(`make[1]: Leaving directory '${workDir}'`)
  return { cmd: run, lines: out, images: exts.map((e) => `${tag}-${e}`) }
}

export const formatBytes = (n) => {
  if (n == null) return '-'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

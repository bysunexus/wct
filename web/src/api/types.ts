// 与 internal/model/model.go 中的 DTO 对应。

export interface Limits {
  maxCustomSources: number
  maxPackageMB: number
  maxArchiveMB: number
  maxArchiveEntries: number
  maxArchiveUncompressedMB: number
}

export interface MetaResponse {
  version: string
  rootDir: string
  imagesDir: string
  generations: string[]
  snapshot: boolean
  defaultJobs: number
  limits: Limits
  maxArchiveSize: number
}

export interface SourceItem {
  id: string
  name: string
  baseUrl: string
}

export interface VersionInfo {
  version: string
  generation: string
  packageManager: string
  latest: boolean
  oldstable: boolean
  snapshot: boolean
}

export interface VersionsResponse {
  source: string
  name: string
  latest: string
  oldstable: string
  versions: VersionInfo[]
}

export interface ModelItem {
  source: string
  version: string
  target: string
  id: string
  title: string
  vendor: string
  model: string
}

export interface ProfilesResponse {
  source: string
  version: string
  count: number
  models: ModelItem[]
}

export interface ProfileDetail {
  source: string
  version: string
  target: string
  id: string
  title: string
  arch: string
  generation: string
  defaultPackages: string[]
  devicePackages: string[]
  imageBuilder: string
  snapshot: boolean
}

export interface CustomSource {
  generation: string
  url: string
  keyType: 'url' | 'content'
  keyValue: string
}

export interface RepositoriesPayload {
  presets: string[]
  custom: CustomSource[]
}

export interface RepositoriesResult {
  repositoryFile: string
  content: string
  keys: string[]
  generation: string
}

export interface CustomPackage {
  package: string
  fileName: string
  size: number
}

export interface Software {
  added: string[]
  removed: string[]
  custom: CustomPackage[]
}

export interface WifiConfig {
  enabled: boolean
  ssid: string
  password: string
}

export interface LANConfig {
  enabled: boolean
  ipaddr: string
  netmask: string
}

export interface PPPoEConfig {
  enabled: boolean
  username: string
  password: string
}

export interface Config {
  rootPassword: string
  wifi: WifiConfig
  lan: LANConfig
  pppoe: PPPoEConfig
  rootfsPartsize: number
}

export interface BuildInfo {
  state: 'idle' | 'running' | 'success' | 'failed' | string
  exitCode: number | null
  startedAt: string
  endedAt: string
  logFile: string
  copied: string[] | null
  durationMs: number
}

export interface Session {
  id: string
  source: string
  version: string
  generation: string
  snapshot: boolean
  target: string
  profile: string
  profileTitle: string
  workDir: string
  crc32: string
  arch: string
  revision: string
  defaultPackages: string[] | null
  profilePackages: string[] | null
  profileExcludes: string[] | null
  repositories: RepositoriesPayload
  software: Software
  config: Config
  maxStep: number
  build: BuildInfo
  createdAt: string
  updatedAt: string
}

export interface SessionView extends Session {
  preinstalled: string[] | null
  packagesParam: string
  repositoryFile: string
  preparing: boolean
  prepareError?: string
  filesDir: string
  binDir: string
}

export interface SoftwareView {
  preinstalled: string[] | null
  profileExcludes: string[] | null
  added: string[] | null
  removed: string[] | null
  custom: CustomPackage[] | null
  packagesParam: string
}

export interface FileEntry {
  path: string
  size: number
  mode: string
  type: string
}

export interface ConfigView {
  config: Config
  script: string
  files: FileEntry[] | null
  total: number
}

export interface ImageEntry {
  name: string
  size: number
  modTime: string
}

export interface ImagesResponse {
  dir: string
  files: ImageEntry[] | null
}

export interface CatalogEntry {
  name: string
  description: string
  type: string
}

export interface CatalogResponse {
  count: number
  packages: CatalogEntry[] | null
}

export interface CommonPackagesResponse {
  count: number
  packages: string[]
}

export interface CreateSessionResponse {
  session: SessionView
  reset: boolean
}

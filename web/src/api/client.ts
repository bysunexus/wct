import type {
  BuildInfo,
  CatalogResponse,
  CommonPackagesResponse,
  Config,
  ConfigView,
  CreateSessionResponse,
  ImagesResponse,
  MetaResponse,
  ProfileDetail,
  ProfilesResponse,
  RepositoriesPayload,
  RepositoriesResult,
  SessionView,
  SoftwareView,
  SourceItem,
  VersionsResponse,
} from './types'

const BASE = '/api/v1'

export class ApiError extends Error {
  status: number
  code: string
  details?: unknown

  constructor(status: number, code: string, message: string, details?: unknown) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.details = details
  }
}

export function errorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 0) return err.message
    return err.message || `请求失败（HTTP ${err.status}）`
  }
  if (err instanceof Error) return err.message
  return String(err)
}

async function parseError(resp: Response): Promise<ApiError> {
  let code = 'HTTP_' + resp.status
  let message = `请求失败（HTTP ${resp.status}）`
  let details: unknown
  try {
    const text = await resp.text()
    if (text) {
      const data = JSON.parse(text)
      if (data && data.error) {
        code = data.error.code || code
        message = data.error.message || message
        details = data.error.details
      }
    }
  } catch {
    // 非 JSON 错误体，保留默认信息
  }
  return new ApiError(resp.status, code, message, details)
}

interface RequestOpts {
  method?: string
  body?: unknown
  formData?: FormData
  signal?: AbortSignal
}

async function request<T>(path: string, opts: RequestOpts = {}): Promise<T> {
  const method = opts.method || 'GET'
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (method !== 'GET' && method !== 'HEAD') headers['X-WCT-Client'] = 'web'
  let body: BodyInit | undefined
  if (opts.formData) {
    body = opts.formData
  } else if (opts.body !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(opts.body)
  }
  let resp: Response
  try {
    resp = await fetch(BASE + path, { method, headers, body, signal: opts.signal })
  } catch (e) {
    if (e instanceof DOMException && e.name === 'AbortError') throw e
    throw new ApiError(0, 'NETWORK', '无法连接 WCT 服务，请确认后端已启动')
  }
  if (!resp.ok) throw await parseError(resp)
  if (resp.status === 204) return undefined as T
  const ct = resp.headers.get('content-type') || ''
  if (!ct.includes('application/json')) return (await resp.text()) as unknown as T
  return (await resp.json()) as T
}

export const api = {
  meta: () => request<MetaResponse>('/meta'),
  sources: () => request<{ sources: SourceItem[] }>('/sources'),
  versions: (source: string) => request<VersionsResponse>(`/sources/${encodeURIComponent(source)}/versions`),
  profiles: (source: string, version: string) =>
    request<ProfilesResponse>(`/sources/${encodeURIComponent(source)}/versions/${encodeURIComponent(version)}/profiles`),
  profile: (source: string, version: string, target: string, id: string) =>
    request<ProfileDetail>(
      `/sources/${encodeURIComponent(source)}/versions/${encodeURIComponent(version)}/profile?target=${encodeURIComponent(target)}&id=${encodeURIComponent(id)}`,
    ),
  catalog: (q?: string) => request<CatalogResponse>(`/catalog${q ? `?q=${encodeURIComponent(q)}` : ''}`),
  commonPackages: () => request<CommonPackagesResponse>('/common-packages'),

  createSession: (body: { source: string; version: string; target: string; profile: string }, signal?: AbortSignal) =>
    request<CreateSessionResponse>('/sessions', { method: 'POST', body, signal }),
  getSession: (id: string) => request<SessionView>(`/sessions/${encodeURIComponent(id)}`),

  applyRepositories: (id: string, body: RepositoriesPayload) =>
    request<RepositoriesResult>(`/sessions/${encodeURIComponent(id)}/repositories`, { method: 'PUT', body }),

  getSoftware: (id: string) => request<SoftwareView>(`/sessions/${encodeURIComponent(id)}/software`),
  availableSoftware: (id: string) =>
    request<CatalogResponse>(`/sessions/${encodeURIComponent(id)}/software/available`),
  putSoftware: (id: string, body: { added: string[]; removed: string[] }) =>
    request<SoftwareView>(`/sessions/${encodeURIComponent(id)}/software`, { method: 'PUT', body }),
  uploadPackage: (id: string, file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    return request<{ package: { package: string; fileName: string; size: number }; software: SoftwareView }>(
      `/sessions/${encodeURIComponent(id)}/packages`,
      { method: 'POST', formData: fd },
    )
  },
  deletePackage: (id: string, pkg: string) =>
    request<{ software: SoftwareView }>(
      `/sessions/${encodeURIComponent(id)}/packages/${encodeURIComponent(pkg)}`,
      { method: 'DELETE' },
    ),

  getConfig: (id: string) => request<ConfigView>(`/sessions/${encodeURIComponent(id)}/config`),
  putConfig: (id: string, body: Config) =>
    request<ConfigView>(`/sessions/${encodeURIComponent(id)}/config`, { method: 'PUT', body }),
  uploadConfigFiles: (id: string, file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    return request<ConfigView>(`/sessions/${encodeURIComponent(id)}/config/files`, { method: 'POST', formData: fd })
  },
  clearConfigFiles: (id: string) =>
    request<ConfigView>(`/sessions/${encodeURIComponent(id)}/config/files`, { method: 'DELETE' }),

  startBuild: (id: string) => request<{ build: BuildInfo }>(`/sessions/${encodeURIComponent(id)}/build`, { method: 'POST' }),
  buildLog: (id: string, tail = 5000) =>
    request<string>(`/sessions/${encodeURIComponent(id)}/build/log?tail=${tail}`),

  images: () => request<ImagesResponse>('/images'),
  cleanImages: () => request<ImagesResponse & { removed: number }>('/images/clean', { method: 'POST' }),
  downloadUrl: (name: string) => `${BASE}/images/${encodeURIComponent(name)}/download`,
}

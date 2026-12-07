import type { Strings } from './i18n'
import type { DayTotals, Point } from './rules'

export type ErrorCode = keyof Strings['errors']

export type Agent = {
  Name: string
  Hostname: string
  OS: string
  Version: string
  Online: boolean
  LastSeen: string
}

export type Effect = 'ok' | 'degraded' | 'outage'
export type Kind = 'success' | 'failure' | 'slower' | 'code' | 'expiring'
export type Override = { count?: number; ms?: number; codes?: string; days?: number }
export type StatusLook = {
  id: number
  builtin?: 'down' | 'slow' | 'expiring' | 'up' | 'nodata' | 'maintenance'
  name: string
  translations?: Record<string, string>
  icon: string
  color: string
}
export type Status = StatusLook & { effect: Effect | ''; condition: { kind: Kind | ''; count: number; ms?: number; codes?: string; days?: number } }
export type Banner = 'ok' | 'degraded' | 'partial' | 'major' | 'nodata' | 'maintenance'
export type PublicPage = {
  banner: Banner
  statuses: StatusLook[]
  groups: { id: number; open: boolean; worst: number; name: string; services: { id: number; view: Service['view']; name: string; status: number; maintenance?: boolean }[] }[]
  incidents: PublicIncident[]
  maintenance: PublicMaintenance[]
}
export type Stage = 'investigating' | 'identified' | 'monitoring' | 'resolved'
export type IncidentUpdate = { at: number; stage: Stage; text: string }
export type PublicIncident = { id: number; title: string; services: string[]; updates: IncidentUpdate[] }
export type PublicMaintenance = { id: number; description: string; start: number; end: number; services: string[] }
export type Maintenance = { id: number; description: string; start: number; end: number; services: number[] }
export type AdminIncidents = { incidents: { id: number; title: string; services: number[]; updates: IncidentUpdate[] }[]; maintenance: Maintenance[] }
export type Uptime = { uptime: number | null; days: DayTotals[] }
export type PublicHistory = { pageDays: number; services: Record<string, Uptime> }
export type PublicService = Uptime & { name: string; status: number; statuses: StatusLook[]; points: Point[]; events: { at: number; status: number }[]; maintenance?: boolean }
export type ServiceHistory = Uptime & { name: string; checks: { id: number; type: string; target: string; agent: string; points: Point[] }[] }
export type PastEvents = { incidents: PublicIncident[]; statuses: StatusLook[]; events: { at: number; service: number; name: string; status: number }[] }
export type HistorySettings = { days: number; pageDays: number }
export type Check = {
  id?: number
  type: 'http' | 'tcp' | 'tls' | 'dns' | 'docker'
  target: string
  agent: string
  interval: number
  timeout: number
  expectCode: number
  skipVerify: boolean
  overrides?: Record<string, Override>
  expect: string
  record: string
  resolver: string
}
export type Container = { state: string; restarts: number; cpuPercent: number; memoryBytes: number }
export type Service = { id: number; name: string; group: number; rule: 'all' | 'any'; view: 'history' | 'status'; checks: Check[] }
export type Group = { id: number; name: string; display: 'expanded' | 'collapsed' | 'worse'; worseThan: number }
export type Config = { statuses: Status[]; groups: Group[]; services: Service[] }
export type Observation = { at: string; ok: boolean; latencyNs: number; code?: number; error?: string; certExpires?: string; container?: Container }
export type CheckState = { id: number; status: number; last?: Observation }
export type LiveState = { banner: Banner; services: { id: number; status: number; checks: CheckState[]; maintenance?: boolean }[] }

export type Telegram = {
  hasToken: boolean
  bot: string
  chat: string
  language: 'en' | 'uk' | 'ru'
  code?: string
  codeExpires?: string
  lastError?: string
}

export type Mail = { server: string; port: number; security: 'starttls' | 'tls' | 'none'; login: string; password?: string; hasPassword: boolean; from: string; pageUrl: string }
export type MailGuess = { found: boolean; server: string; port: number; security: Mail['security']; login: string }

export type AgentSettings = { server: string; fingerprint: string; interval: number; host: boolean; checks: boolean; docker: boolean; dockerExclude: string[] }
export type AgentSettingsView = { reported: AgentSettings | null; dictated: AgentSettings | null; error: string }

export class ApiError extends Error {
  constructor(public code: ErrorCode, public field = '', public detail = '') {
    super(code)
  }
}

export const errorCode = (e: unknown): ErrorCode => (e instanceof ApiError ? e.code : 'internal')

export async function request<T = void>(method: string, path: string, body?: unknown, timeout = 15000): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, {
      method,
      body: body === undefined ? undefined : body instanceof Blob ? body : JSON.stringify(body),
      signal: AbortSignal.timeout(timeout),
    })
  } catch {
    throw new ApiError('network')
  }
  if (!res.ok) {
    const data = await res.json().catch(() => null)
    throw new ApiError(data?.error ?? 'internal', data?.field, data?.detail)
  }
  return (res.status === 204 ? undefined : await res.json()) as T
}

export type ImageKind = 'logo' | 'logoDark' | 'banner'
export type Appearance = { title: string; accent: string; hideTitle: boolean; images?: Partial<Record<ImageKind, string>> }

export const imageUrl = (kind: ImageKind, version: string) => `/api/brand/${kind}?v=${version}`

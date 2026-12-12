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
  IP: string
  Containers?: string[] // what the agent sees in Docker
  BlockedUntil: string // "0001…" when the key is not put aside
  Bound?: string // only in GET /api/agents
}

export type IssueKind = 'agentOffline' | 'agentBlocked' | 'agentAddress' | 'agentSettings' | 'disk' | 'memory' | 'cpu' | 'agentVersion' | 'mail' | 'push' | 'telegram' | 'backup'
export type Issue = { kind: IssueKind; subject?: string; detail?: string; since: string }
export type Limits = { disk: number; memory: number; cpu: number }
export type Issues = { issues: Issue[]; limits: Limits }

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
export type Status = StatusLook & { effect: Effect | ''; condition: { kind: Kind | ''; count: number; ms?: number; codes?: string; days?: number }; internal?: boolean }
export type Banner = 'ok' | 'degraded' | 'partial' | 'major' | 'nodata' | 'maintenance'
export type PublicPage = {
  banner: Banner
  statuses: StatusLook[]
  groups: { id: number; open: boolean; banner: Banner; name: string; services: { id: number; view: Service['view']; name: string; translations?: Record<string, string>; logo?: string; logoDark?: string; status: number; maintenance?: boolean }[] }[]
  incidents: PublicIncident[]
  maintenance: PublicMaintenance[]
  subscriptions: boolean
  push?: string
}
export type Stage = 'reported' | 'investigating' | 'identified' | 'monitoring' | 'resolved'
export type IncidentUpdate = { id?: number; at: number; stage: Stage; text: string } // id only in the panel
// A service an incident or maintenance names, with what draws its small card.
export type Affecting = Named & { id: number; page?: boolean; to?: string; logo?: string; logoDark?: string }
export type PublicIncident = { id: number; title: string; services: Affecting[]; updates: IncidentUpdate[] }
// end is the deadline being waited for; 0 means the work lasts until finished by hand.
export type PublicMaintenance = { id: number; title?: string; description: string; start: number; end: number; message?: string; extended?: boolean; services: Affecting[] }
export type Affected = { id: number; status: number }
export type Deadline = { at: number; message: string }
export type Maintenance = { id: number; title: string; description: string; start: number; end: number; notice: number; deadlines: Deadline[]; finished: boolean; services: Affected[] }
export type Template = { id: number; kind: 'incident' | 'maintenance'; title: string; services: Affected[]; tags?: Affected[]; overrides?: Affected[]; stage?: Stage; text?: string; description?: string; duration?: number; notice?: number }
export type AdminIncidents = { templates: Template[]; incidents: { id: number; title: string; services: Affected[]; updates: IncidentUpdate[] }[]; maintenance: Maintenance[]; followers?: Record<string, number> }
export type Uptime = { uptime: number | null; days: DayTotals[] }
export type PublicHistory = { pageDays: number; services: Record<string, Uptime>; statuses: StatusLook[] }
export type PublicService = Uptime & Named & { view: Service['view']; incidents: PublicIncident[]; notices: PublicMaintenance[]; subscriptions: boolean; push?: string; logo?: string; logoDark?: string; status: number; statuses: StatusLook[]; points: Point[]; events: { at: number; status: number }[]; maintenance?: boolean }
export type ServiceHistory = Uptime & Named & { statuses: StatusLook[]; checks: { id: number; type: string; target: string; agent: string; points: Point[] }[] }
export type PastEvents = { incidents: PublicIncident[]; statuses: StatusLook[]; events: (Named & { at: number; service: number; status: number })[] }
export type HistorySettings = { days: number; pageDays: number }
export type Check = {
  id?: number
  type: 'http' | 'tcp' | 'tls' | 'dns' | 'ping' | 'docker'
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
  internal?: boolean
}
export type Container = { state: string; restarts: number; cpuPercent: number; memoryBytes: number }
export type Service = Named & { id: number; logo?: string; logoDark?: string; group: number; rule: 'all' | 'any'; view: 'history' | 'days' | 'status'; checks: Check[]; manual?: number; manualUntilData?: boolean; tags?: number[] }
export type Group = { id: number; name: string; display: 'expanded' | 'collapsed' | 'worse'; worseThan: number }
export type Tag = { id: number; name: string; services: number[] }
export type Config = { statuses: Status[]; groups: Group[]; services: Service[]; tags: Tag[] }
export type Observation = { at: string; ok: boolean; latencyNs: number; code?: number; error?: string; certExpires?: string; container?: Container }
export type CheckState = { id: number; status: number; last?: Observation }
export type LiveState = { banner: Banner; services: { id: number; status: number; full: number; checks: CheckState[]; maintenance?: boolean; source?: 'incident' | 'maintenance' | 'manual'; auto: number }[] }

export type Telegram = {
  hasToken: boolean
  bot: string
  chat: string
  admin: string
  forAdmin?: boolean
  language: 'en' | 'uk' | 'ru'
  code?: string
  codeExpires?: string
  lastError?: string
  access?: 'ok' | 'noDelete'
}

export type Mail = { server: string; port: number; security: 'starttls' | 'tls' | 'none'; login: string; password?: string; hasPassword: boolean; from: string; pageUrl: string; name: string; subscriptions: boolean }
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

// A service's logo is "service-<id>" or "serviceDark-<id>".
export type ImageKind = `service-${number}` | `serviceDark-${number}` | 'logo' | 'logoDark' | 'banner'
export type Appearance = { title: string; accent: string; hideTitle: boolean; images?: Partial<Record<ImageKind, string>> }

export const imageUrl = (kind: ImageKind, version: string) => `/api/brand/${kind}?v=${version}`

export type Named = { name: string; translations?: Record<string, string> }

/** One run of a check as the admin's log tells it; reason is a key the page words. */
export type LogEntry = { at: number; level: 'ok' | 'warn' | 'error'; ms: number; code?: number; reason?: string; error?: string }

import type { Strings } from './i18n'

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
export type Kind = 'success' | 'failure' | 'slower' | 'code'
export type Override = { count?: number; ms?: number; codes?: string }
export type StatusLook = {
  id: number
  builtin?: 'down' | 'slow' | 'up' | 'nodata'
  name: string
  translations?: Record<string, string>
  icon: string
  color: string
}
export type Status = StatusLook & { effect: Effect | ''; condition: { kind: Kind | ''; count: number; ms?: number; codes?: string } }
export type Banner = 'ok' | 'degraded' | 'partial' | 'major' | 'nodata'
export type PublicPage = {
  banner: Banner
  statuses: StatusLook[]
  groups: { name: string; services: { name: string; status: number }[] }[]
}
export type Check = {
  id?: number
  type: 'http' | 'tcp'
  target: string
  agent: string
  interval: number
  timeout: number
  expectCode: number
  skipVerify: boolean
  overrides?: Record<string, Override>
}
export type Service = { id: number; name: string; group: number; rule: 'all' | 'any'; checks: Check[] }
export type Group = { id: number; name: string }
export type Config = { statuses: Status[]; groups: Group[]; services: Service[] }
export type Observation = { at: string; ok: boolean; latencyNs: number; code?: number; error?: string }
export type CheckState = { id: number; status: number; last?: Observation }
export type LiveState = { banner: Banner; services: { id: number; status: number; checks: CheckState[] }[] }

export type Telegram = {
  hasToken: boolean
  bot: string
  chat: string
  language: 'en' | 'uk' | 'ru'
  code?: string
  codeExpires?: string
  lastError?: string
}

export type Updates = {
  installed: string
  channel: 'release' | 'dev' | ''
  enabled: boolean
  latest: string
  releases: { version: string; url: string; notes: string }[]
  checkedAt?: string
  error?: string
}

export class ApiError extends Error {
  constructor(public code: ErrorCode, public field = '') {
    super(code)
  }
}

export const errorCode = (e: unknown): ErrorCode => (e instanceof ApiError ? e.code : 'internal')

export async function request<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, {
      method,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(15000),
    })
  } catch {
    throw new ApiError('network')
  }
  if (!res.ok) {
    const data = await res.json().catch(() => null)
    throw new ApiError(data?.error ?? 'internal', data?.field)
  }
  return (res.status === 204 ? undefined : await res.json()) as T
}

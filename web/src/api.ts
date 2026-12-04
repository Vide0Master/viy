import type { Strings } from './i18n'

export type ErrorCode = keyof Strings['errors']

export type Agent = {
  Name: string
  Hostname: string
  OS: string
  Online: boolean
  LastSeen: string
}

export class ApiError extends Error {
  constructor(public code: ErrorCode) {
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
    throw new ApiError(data?.error ?? 'internal')
  }
  return (res.status === 204 ? undefined : await res.json()) as T
}

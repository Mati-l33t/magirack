import type { Brand } from './types'

export class ApiError extends Error {
  readonly status: number
  /** Certificate to compare before connecting. */
  readonly fingerprint?: string
  /** The password was right, and two-factor login asks for a code as well. */
  readonly codeNeeded: boolean

  constructor(status: number, message: string, { fingerprint, codeNeeded = false }: { fingerprint?: string; codeNeeded?: boolean } = {}) {
    super(message)
    this.status = status
    this.fingerprint = fingerprint
    this.codeNeeded = codeNeeded
  }
}

const KEY_NAME = 'magirack-session-key'

/** Used when the browser does not let the page save anything. */
let unsavedKey = ''

/**
 * Half of the session, the other half is a cookie. Browsers send cookies to all
 * apps on the same computer, whatever their port is, but this stays here.
 */
const sessionKey = {
  read: () => {
    try {
      return localStorage.getItem(KEY_NAME) ?? unsavedKey
    } catch {
      return unsavedKey
    }
  },
  save: (key: string) => {
    unsavedKey = key
    try {
      localStorage.setItem(KEY_NAME, key)
    } catch {
      // It still works until the page is closed.
    }
  },
}

async function request(path: string, options?: RequestInit) {
  let response: Response
  try {
    response = await fetch(`/api/${path}`, { ...options, headers: { ...options?.headers, 'X-Session-Key': sessionKey.read() } })
  } catch {
    throw new ApiError(0, 'MagiRack does not respond')
  }
  if (response.ok) return response
  const body = (await response.json().catch(() => null)) as { error?: string; fingerprint?: string; codeNeeded?: boolean } | null
  const message = body?.error ?? 'Something went wrong'
  throw new ApiError(response.status, message[0].toUpperCase() + message.slice(1), body ?? {})
}

export const get = async <T>(path: string, options?: RequestInit) => (await (await request(path, options)).json()) as T

type Method = 'POST' | 'PUT' | 'DELETE'

const sendJson = (method: Method, path: string, body: object) =>
  request(path, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })

export const send = async (method: Method, path: string, body: object = {}) => {
  await sendJson(method, path, body)
}

/** Sends something that has an answer. */
export const ask = async <T>(method: Method, path: string, body: object = {}) => (await (await sendJson(method, path, body)).json()) as T

export const upload = async (path: string, file: File) =>
  (await (await request(path, { method: 'POST', headers: { 'Content-Type': file.type }, body: file })).json()) as { id: string }

/** Opens a connection that stays open. */
export const openSocket = (path: string) =>
  new WebSocket(`${location.origin.replace(/^http/, 'ws')}/api/${path}`, ['magirack', sessionKey.read() || 'none'])

/** Starts a session, with the password or the code for the first start. */
export const startSession = async (path: 'login' | 'setup', body: object) => {
  const { key } = await ask<{ key: string }>('POST', path, body)
  sessionKey.save(key)
}

export interface SessionInfo {
  setupNeeded: boolean
  signedIn: boolean
  /** This login can look and nothing else. */
  viewOnly: boolean
  brand: Brand
  docker: boolean
}

/** How long a server that hangs may keep the page waiting. */
const SESSION_TIMEOUT = 10_000

export const readSession = () => get<SessionInfo>('session', { signal: AbortSignal.timeout(SESSION_TIMEOUT) })

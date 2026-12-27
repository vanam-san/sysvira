import type {
  Alert,
  Inventory,
  ProcessList,
  Rule,
  SocketList,
  Status,
  TimelineEvent,
} from '@/lib/api'

export type { Alert, Inventory, ProcessList, Rule, SocketList, Status }
export type Role = '' | 'see' | 'acknowledge' | 'everything'

export interface Session {
  signedIn: boolean
  name: string
  role: Role
  address: string
  version?: string
  demo: boolean
}
export interface Shares {
  events: boolean
  services: boolean
  apps: boolean
  connections: boolean
  containers: boolean
}
export interface AppUse {
  name: string
  cpu: number | null
  memory: number | null
  network: number | null
  disk: number | null
  processes: number
  connections: number
}
export interface Machine {
  id: string
  name: string
  os: string
  app: string
  address: string
  online: boolean
  seen: number
  uptime: number | null
  cpu: number | null
  memory: number | null
  disk: number | null
  volume: string
  down: number | null
  up: number | null
  busiest: string
  shares: Shares
  decided: number
  by: string
  alerts: number
  open: number
  severity: string
  note: string
  changed: Record<string, boolean>
}
export interface Info {
  kernel: string
  arch: string
  system: string
  cores: number
  load: number[]
  swap: { used: number; total: number } | null
  processes: number | null
  volumes: {
    name: string
    type: string
    usage: { used: number; total: number }
    readOnly: boolean
    status: Status
  }[]
  sensors: { name: string; kind: string; value: number; high: number }[]
  gpus: {
    name: string
    percent: number | null
    temperature: number | null
  }[]
  battery: { present: boolean; percent: number | null; pluggedIn: boolean }
  disks: { name: string; health: string }[]
  interfaces: { name: string; up: boolean; addresses: string[] }[]
  services: { running: number; total: number } | null
  statuses: Record<string, Status>
}
export interface Layer {
  name: string
  cpu: (number | null)[]
  memory: (number | null)[]
  network: (number | null)[]
  disk: (number | null)[]
}
export interface History {
  times: number[]
  cpu: (number | null)[]
  memory: (number | null)[]
  total: number | null
  down: (number | null)[]
  up: (number | null)[]
  read: (number | null)[]
  write: (number | null)[]
  apps: Layer[]
  containers: Layer[]
}
export interface MachineDetail {
  machine: Machine & {
    info: Info
    last?: {
      cpu: number | null
      mem: number | null
      dn: number | null
      up: number | null
      rd: number | null
      wr: number | null
      apps?: AppUse[]
      con?: AppUse[]
    } | null
  }
  history: History
  alerts: Alert[]
}
export interface Request {
  id: string
  name: string
  os: string
  arch: string
  app: string
  address: string
  key: string
  code: string
  asked: number
  shares: Shares
}
export interface Notice {
  id: number
  time: number
  kind: string
  severity: string
  title: string
  detail: string
  target: string
}
export interface State {
  time: number
  started: number
  machines: Machine[]
  requests: Request[]
  notices: Notice[]
  notice: number
}
export type HubAlert = Alert & { machineName: string }
export type HubEvent = TimelineEvent & { row: number; machine: string }
export interface Agent extends Machine {
  state: string
  key: string
  newer: boolean
}
export interface Key {
  id: number
  name: string
  hint: string
  uses: number
  used: number
  until: number
  ask: boolean
  by: string
}
export interface HubSettings {
  address: string
  askHours: number
  detailDays: number
  longDays: number
  reminderMinutes: number
  settleSeconds: number
}
export interface Person {
  id: number
  name: string
  role: Role
  ready: boolean
}
export interface Rules {
  rules: Record<string, Rule>
  own: Record<string, Rule>
  reminderMinutes: number
  settleSeconds: number
}
export interface Container {
  id: string
  name: string
  image: string
  state: string
  health: string
  cpu: number | null
  memory: number | null
  network: number | null
  disk: number | null
}

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly code: string,
  ) {
    super(message)
  }
}

let onSignedOut = () => {}
export const whenSignedOut = (handler: () => void) => (onSignedOut = handler)

/** Takes a request to the hub. Status 0 means that nothing came back. */
export type Carrier = (
  method: string,
  path: string,
  body: string,
) => Promise<{ status: number; body: string }>

const browser: Carrier = async (method, path, body) => {
  try {
    const response = await fetch(`/api/${path}`, {
      method,
      headers: body ? { 'Content-Type': 'application/json' } : undefined,
      body: body || undefined,
    })
    return { status: response.status, body: await response.text() }
  } catch {
    return {
      status: 0,
      body: '{"error":"the hub isn’t answering","code":"offline"}',
    }
  }
}
let carry = browser
/** True in the desktop app, which reaches the hub through its own program. */
export let inApp = false
export function useApp(carrier: Carrier) {
  carry = carrier
  inApp = true
}

async function call<T>(method: string, path: string, body?: unknown) {
  const answer = await carry(method, path, body ? JSON.stringify(body) : '')
  let data: { error?: string; code?: string } = {}
  try {
    data = JSON.parse(answer.body)
  } catch {
    // An answer that isn't JSON is handled by its status.
  }
  if (answer.status < 200 || answer.status > 299) {
    if (answer.status === 401) onSignedOut()
    throw new ApiError(
      data.error ?? 'something went wrong',
      answer.status,
      data.code ?? '',
    )
  }
  return data as T
}
const get = <T>(path: string) => call<T>('GET', path)
const post = <T = unknown>(path: string, body: unknown = {}) =>
  call<T>('POST', path, body)
const id = encodeURIComponent

export const hub = {
  session: () => get<Session>('session'),
  login: (name: string, password: string) => post('login', { name, password }),
  logout: () => post('logout'),
  welcome: (link: string, password = '') =>
    post<Person>('welcome', { link, password }),
  state: (after: number) => get<State>(`state?after=${after}`),
  machine: (machine: string, range: string, app: string) =>
    get<MachineDetail>(`machines/${id(machine)}?range=${range}&app=${id(app)}`),
  list: <T>(machine: string, kind: string) =>
    get<T>(`machines/${id(machine)}/list/${kind}`),
  events: (query: Record<string, string>) =>
    get<{ events: HubEvent[]; more: boolean }>(
      `events?${new URLSearchParams(query)}`,
    ),
  alerts: () => get<HubAlert[]>('alerts'),
  alert: (alert: number) =>
    get<{
      alert: HubAlert
      week: number
      points: [number, number | null][]
      rule: Rule
    }>(`alerts/${alert}`),
  acknowledge: (alert: number, note: string, minutes: number) =>
    post(`alerts/${alert}/acknowledge`, { note, minutes }),
  test: (machine = '') => post<Alert>('alerts/test', { machine }),
  rules: (machine: string) => get<Rules>(`rules?machine=${id(machine)}`),
  setRule: (kind: string, rule: Rule, machine: string) =>
    call<Rule>('PUT', `rules/${kind}?machine=${id(machine)}`, rule),
  resetRule: (kind: string, machine: string) =>
    call('DELETE', `rules/${kind}?machine=${id(machine)}`),
  agents: () => get<{ agents: Agent[]; keys: Key[] }>('agents'),
  accept: (agent: string) => post(`agents/${id(agent)}/accept`),
  reject: (agent: string) => post(`agents/${id(agent)}/reject`),
  unblock: (agent: string) => post(`agents/${id(agent)}/unblock`),
  remove: (agent: string, history: boolean) =>
    post(`agents/${id(agent)}/remove`, { history }),
  createKey: (key: {
    name: string
    uses: number
    hours: number
    ask: boolean
  }) => post<{ key: string }>('keys', key),
  revokeKey: (key: number) => call('DELETE', `keys/${key}`),
  settings: () =>
    get<{
      settings: HubSettings
      people: Person[]
      me: number
      fingerprint: string
    }>('settings'),
  saveSettings: (settings: Partial<HubSettings>) =>
    call<HubSettings>('PUT', 'settings', settings),
  addPerson: (name: string, role: Role) =>
    post<{ link: string }>('people', { name, role }),
  personLink: (person: number) =>
    post<{ link: string }>(`people/${person}/link`),
  removePerson: (person: number) => call('DELETE', `people/${person}`),
}

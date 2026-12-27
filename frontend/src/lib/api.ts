import * as service from '../../bindings/github.com/vanam-san/sysvira/cmd/sysvira-desktop/service'

/**
 * Go lists and maps are typed as nullable, but the backend always sends them.
 * This removes that null while keeping it on readings that can be missing.
 */
type Filled<T> = T extends (infer U)[]
  ? Filled<U>[]
  : T extends object
    ? {
        [K in keyof T]: NonNullable<T[K]> extends
          unknown[] | Record<string, unknown>
          ? FilledList<NonNullable<T[K]>, T[K]>
          : Filled<T[K]>
      }
    : T
type FilledList<N, Original> = N extends unknown[]
  ? Filled<N>
  : string extends keyof N
    ? Filled<N>
    : Filled<Original>
type Result<F extends (...args: never[]) => PromiseLike<unknown>> = Filled<
  NonNullable<Awaited<ReturnType<F>>>
>

export type AppInfo = Result<typeof service.Info>
export type Overview = Result<typeof service.Overview>
export type ProcessList = Result<typeof service.Processes>
export type ProcessRow = ProcessList['rows'][number]
export type ProcessDetail = Result<typeof service.Inspect>
export type SocketList = Result<typeof service.Sockets>
export type Socket = SocketList['rows'][number]
export type ClosedSocket = Result<typeof service.ClosedConnections>[number]
export type Inventory = Result<typeof service.Inventory>
export type InventoryItem = Inventory['services']['items'][number]
export type Health = Result<typeof service.Health>
export type Timeline = Result<typeof service.Timeline>
export type TimelineEvent = Timeline['events'][number]
export type Alert = Result<typeof service.Alerts>[number]
export type Status = ProcessList['status']
export type Rule = {
  enabled: boolean
  notify: boolean
  threshold: number
  critical: number
  seconds: number
}
export type Settings = Omit<Result<typeof service.Settings>, 'rules'> & {
  rules: Record<string, Rule>
}
export type ScanView = Result<typeof service.Scan>
export type Listing = Result<typeof service.ListFolder>
export type Entry = Listing['entries'][number]
export type Findings = Result<typeof service.Findings>
export type Duplicates = Result<typeof service.Duplicates>
export type HubConnection = Result<typeof service.Hub>
export type HubLink = Result<typeof service.HubLink>
export type SavedScan = Result<typeof service.SavedScans>[number]
export type Change = Result<typeof service.CompareScans>[number]

const call = <T>(work: PromiseLike<unknown>) => work as Promise<T>

export const api = {
  info: () => call<AppInfo>(service.Info()),
  hub: () => call<HubConnection>(service.Hub()),
  shareWithHub: (shares: HubConnection['status']['shares']) =>
    call<void>(service.ShareWithHub(shares)),
  leaveHub: () => call<void>(service.LeaveHub()),
  hubLink: () => call<HubLink>(service.HubLink()),
  lookAtHub: (address: string) =>
    call<{ address: string; fingerprint: string }>(service.LookAtHub(address)),
  trustHub: (address: string, fingerprint: string) =>
    call<void>(service.TrustHub(address, fingerprint)),
  forgetHub: () => call<void>(service.ForgetHub()),
  hubRequest: (method: string, path: string, body: string) =>
    call<{ status: number; body: string }>(
      service.HubRequest(method, path, body),
    ),
  openHubInBrowser: () => call<void>(service.OpenHubInBrowser()),
  startWithHub: () => call<boolean>(service.StartWithHub()),
  overview: (minutes: number) => call<Overview>(service.Overview(minutes)),
  processes: () => call<ProcessList>(service.Processes()),
  inspect: (pid: number, started: number) =>
    call<ProcessDetail>(service.Inspect(pid, started)),
  commandLine: (pid: number, started: number) =>
    call<{ text: string; status: Status }>(service.CommandLine(pid, started)),
  whoUses: (path: string) =>
    call<{ users: { pid: number; name: string }[]; status: Status }>(
      service.WhoUses(path),
    ),
  sockets: () => call<SocketList>(service.Sockets()),
  closed: () => call<ClosedSocket[]>(service.ClosedConnections()),
  resolve: (addresses: string[]) =>
    call<Record<string, string>>(service.ResolveHosts(addresses)),
  inventory: () => call<Inventory>(service.Inventory()),
  health: () => call<Health>(service.Health()),
  timeline: () => call<Timeline>(service.Timeline()),
  clearEvents: () => call<void>(service.ClearEvents()),
  alerts: () => call<Alert[]>(service.Alerts()),
  acknowledge: (id: number, note: string, againMinutes: number) =>
    call<Alert>(service.Acknowledge(id, note, againMinutes)),
  testAlert: () => call<Alert>(service.TestAlert()),
  settings: () => call<Settings>(service.Settings()),
  saveSettings: (settings: Settings) =>
    call<Settings>(service.SaveSettings(settings as never)),
  startScan: (path: string, cross: boolean) =>
    call<void>(service.StartScan(path, cross)),
  cancelScan: () => call<void>(service.CancelScan()),
  scan: () => call<ScanView>(service.Scan()),
  list: (path: string) => call<Listing>(service.ListFolder(path)),
  search: (text: string) => call<Entry[]>(service.SearchScan(text)),
  findings: () => call<Findings>(service.Findings()),
  startDuplicates: () => call<void>(service.StartDuplicates()),
  cancelDuplicates: () => call<void>(service.CancelDuplicates()),
  duplicates: () => call<Duplicates>(service.Duplicates()),
  savedScans: () => call<SavedScan[]>(service.SavedScans()),
  compare: (before: string, after: string) =>
    call<Change[]>(service.CompareScans(before, after)),
  chooseFolder: () => call<string>(service.ChooseFolder()),
  chooseFile: () => call<string>(service.ChooseFile()),
  export: (kind: 'report-html' | 'report-json' | 'scan' | 'events') =>
    call<string>(service.Export(kind)),
  setCompact: (on: boolean) => call<void>(service.SetCompact(on)),
}

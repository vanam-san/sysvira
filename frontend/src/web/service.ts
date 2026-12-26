// Replaces the generated desktop bindings in the web build (see vite.config.ts).
// The same Go engine answers, compiled to WebAssembly and using sample data.
import type * as Desktop from '../../bindings/github.com/vanam-san/sysvira/cmd/sysvira-desktop/service'
import engineURL from '../../.wasm/sysvira.wasm?url'
import { createFiles } from './files'

type Service = typeof Desktop
interface GoRuntime {
  importObject: WebAssembly.Imports
  env: Record<string, string>
  run(instance: WebAssembly.Instance): Promise<void>
}
declare global {
  var Go: new () => GoRuntime
  var sysviraCall: (
    name: string,
    args: string,
    resolve: (json: string) => void,
    reject: (reason: string) => void,
  ) => void
}

let started: Promise<void> | undefined
let stopped = false

async function start() {
  // Go's runtime looks for `fs` while it loads, so this comes first.
  Object.assign(globalThis, { fs: createFiles() })
  await import('./runtime')
  const go = new Go()
  go.env = { HOME: '/home/sam' }
  const { instance } = await WebAssembly.instantiateStreaming(
    fetch(engineURL),
    go.importObject,
  )
  void go.run(instance).finally(() => (stopped = true))
}

async function run(name: string, args: unknown[]): Promise<unknown> {
  // A failed download is tried again on the next call.
  started ??= start().catch((error: unknown) => {
    started = undefined
    throw error
  })
  await started
  if (stopped) throw new Error('The demo stopped. Reload the page.')
  return new Promise((resolve, reject) =>
    sysviraCall(
      name,
      JSON.stringify(args),
      (json) => resolve(JSON.parse(json)),
      (reason) => reject(new Error(reason)),
    ),
  )
}

const call = <K extends keyof Service>(name: K) =>
  ((...args: unknown[]) => run(name, args)) as unknown as Service[K]

export const Info = call('Info')
export const Overview = call('Overview')
export const Processes = call('Processes')
export const Inspect = call('Inspect')
export const CommandLine = call('CommandLine')
export const WhoUses = call('WhoUses')
export const Sockets = call('Sockets')
export const ClosedConnections = call('ClosedConnections')
export const ResolveHosts = call('ResolveHosts')
export const Inventory = call('Inventory')
export const Health = call('Health')
export const Timeline = call('Timeline')
export const ClearEvents = call('ClearEvents')
export const Settings = call('Settings')
export const SaveSettings = call('SaveSettings')
export const StartScan = call('StartScan')
export const CancelScan = call('CancelScan')
export const Scan = call('Scan')
export const ListFolder = call('ListFolder')
export const SearchScan = call('SearchScan')
export const Findings = call('Findings')
export const StartDuplicates = call('StartDuplicates')
export const CancelDuplicates = call('CancelDuplicates')
export const Duplicates = call('Duplicates')
export const SavedScans = call('SavedScans')
export const CompareScans = call('CompareScans')
export const ChooseFolder = call('ChooseFolder')
export const ChooseFile = call('ChooseFile')

/** The desktop app asks where to save. A browser downloads the file. */
export async function Export(kind: string) {
  const file = (await run('Export', [kind])) as { name: string; text: string }
  const type = file.name.endsWith('.html') ? 'text/html' : 'application/json'
  const url = URL.createObjectURL(new Blob([file.text], { type }))
  const link = document.createElement('a')
  link.href = url
  link.download = file.name
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
  return file.name
}

/** A page can't resize its window, so the web build hides this action. */
export async function SetCompact() {}

// A small in-memory file system for the live demo. Go's WebAssembly runtime
// calls it with the same functions as Node's `fs`, so the real disk scanner
// runs on made-up files. Nothing on the visitor's computer is read.

const KiB = 1024
const MiB = 1024 * KiB
const GiB = 1024 * MiB
const day = 86_400_000
const twoYears = 730 * day

/** Path, size and, for some, age. The home folder matches e2e/sample-home.sh. */
const samples: [path: string, size: number, age?: number][] = [
  ['/home/sam/Videos/holiday-2025.mp4', 3800 * MiB],
  ['/home/sam/Videos/garden-timelapse.mp4', 2100 * MiB],
  ['/home/sam/Videos/birthday.mov', 1400 * MiB],
  ['/home/sam/Projects/atlas/node_modules/.cache/bundle.pack', 820 * MiB],
  ['/home/sam/Projects/atlas/dist/app.js', 46 * MiB],
  ['/home/sam/Projects/atlas/data/tiles.db', 1300 * MiB],
  ['/home/sam/Projects/notes/index.md', 14 * KiB],
  ['/home/sam/Projects/render/scene.blend', 690 * MiB],
  ['/home/sam/Projects/render/textures/oak.exr', 310 * MiB],
  ['/home/sam/Projects/render/textures/stone.exr', 280 * MiB],
  ['/home/sam/Downloads/ubuntu-24.04-desktop-amd64.iso', 5900 * MiB],
  ['/home/sam/Downloads/fonts.zip', 88 * MiB],
  ['/home/sam/Downloads/report-final.pdf', 6 * MiB],
  ['/home/sam/Pictures/2024/raw/IMG_0412.dng', 61 * MiB],
  ['/home/sam/Pictures/2024/raw/IMG_0413.dng', 63 * MiB],
  ['/home/sam/Pictures/2024/export.png', 3_000_000],
  ['/home/sam/Pictures/2025/album.psd', 940 * MiB],
  ['/home/sam/Music/live-set.flac', 720 * MiB, twoYears],
  ['/home/sam/Music/demos/idea-01.wav', 210 * MiB],
  ['/home/sam/VMs/fedora.qcow2', 7400 * MiB, twoYears],
  ['/home/sam/Documents/tax-2025.pdf', 3 * MiB],
  ['/home/sam/Documents/export-copy.png', 3_000_000],
  ['/home/shared/recordings/workshop.mkv', 164 * GiB],
  ['/home/shared/recordings/interviews.mkv', 121 * GiB],
  ['/data/backups/laptop-full.img', 910 * GiB, 40 * day],
  ['/data/backups/laptop-changes.img', 236 * GiB, 5 * day],
  ['/data/media/films.zip', 540 * GiB, twoYears],
  ['/data/media/photos-archive.tar', 15 * GiB],
  ['/usr/lib/libsample.so', 48 * MiB],
  ['/usr/share/games/castle/assets.pak', 88 * GiB],
  ['/usr/share/fonts/sample.ttc', 19 * MiB],
  ['/var/lib/containers/layers.img', 97 * GiB],
  ['/var/lib/postgres/base.db', 18 * GiB],
  ['/var/log/journal/system.journal', 2 * GiB],
]
const emptyFolders = [
  '/home/sam/Projects/old-idea',
  '/home/sam/Documents/Empty',
  '/tmp',
]
const brokenLink = '/home/sam/Documents/broken-link'
/** Folders that are separate drives, as on the Overview screen. */
const drives = ['/data', '/home']

type Kind = 'file' | 'folder' | 'link'
interface Node {
  kind: Kind
  ino: number
  dev: number
  size: number
  modified: number
  /** Contents of written files. Sample files have none and read as one letter. */
  data?: Uint8Array
  names: Set<string>
}
type Callback = (error: Error | null, result?: unknown) => void

const modes = { file: 0o100644, folder: 0o040755, link: 0o120777 }
const constants = {
  O_WRONLY: 1,
  O_RDWR: 2,
  O_CREAT: 64,
  O_EXCL: 128,
  O_TRUNC: 512,
  O_APPEND: 1024,
  O_DIRECTORY: 65536,
}

function failure(code: string) {
  return Object.assign(new Error(code), { code })
}
function split(path: string) {
  const at = path.lastIndexOf('/')
  return [path.slice(0, at) || '/', path.slice(at + 1)] as const
}

export function createFiles(now = Date.now()) {
  const nodes = new Map<string, Node>()
  const open = new Map<number, { path: string; node: Node; at: number }>()
  let nextID = 1
  let nextFile = 10

  const make = (kind: Kind, path: string, size = 0, modified = now): Node => ({
    kind,
    ino: nextID++,
    dev: 1 + drives.findIndex((d) => path === d || path.startsWith(`${d}/`)),
    size,
    modified,
    names: new Set(),
  })
  nodes.set('/', make('folder', '/'))

  const find = (path: string) => {
    const node = nodes.get(path)
    if (!node) throw failure('ENOENT')
    return node
  }
  function insert(path: string, node: Node) {
    const [parent, name] = split(path)
    const folder = find(parent)
    if (folder.kind !== 'folder') throw failure('ENOTDIR')
    folder.names.add(name)
    nodes.set(path, node)
  }
  function remove(path: string) {
    const [parent, name] = split(path)
    find(path)
    find(parent).names.delete(name)
    nodes.delete(path)
  }
  function folders(path: string) {
    if (nodes.has(path)) return
    folders(split(path)[0])
    insert(path, make('folder', path))
  }
  for (const [path, size, age = 30 * day] of samples) {
    folders(split(path)[0])
    insert(path, make('file', path, size, now - age))
  }
  emptyFolders.forEach(folders)
  insert(brokenLink, make('link', brokenLink))

  const describe = (node: Node) => ({
    dev: node.dev,
    ino: node.ino,
    mode: modes[node.kind],
    nlink: 1,
    uid: 1000,
    gid: 1000,
    rdev: 0,
    size: node.size,
    blksize: 4096,
    blocks: 0,
    atimeMs: node.modified,
    mtimeMs: node.modified,
    ctimeMs: node.modified,
    isDirectory: () => node.kind === 'folder',
  })
  const handle = (id: number) => {
    const file = open.get(id)
    if (!file) throw failure('EBADF')
    return file
  }

  const calls = {
    open(path: string, flags: number) {
      let node = nodes.get(path)
      if (node && flags & constants.O_CREAT && flags & constants.O_EXCL)
        throw failure('EEXIST')
      if (!node) {
        if (!(flags & constants.O_CREAT)) throw failure('ENOENT')
        node = make('file', path)
        node.data = new Uint8Array()
        insert(path, node)
      }
      if (node.kind === 'link') throw failure('ENOENT')
      if (flags & constants.O_TRUNC) {
        node.data = new Uint8Array()
        node.size = 0
      }
      open.set(nextFile, { path, node, at: 0 })
      return nextFile++
    },
    close: (id: number) => void open.delete(id),
    fstat: (id: number) => describe(handle(id).node),
    lstat: (path: string) => describe(find(path)),
    stat(path: string) {
      const node = find(path)
      // The only link points nowhere.
      if (node.kind === 'link') throw failure('ENOENT')
      return describe(node)
    },
    mkdir(path: string) {
      if (nodes.has(path)) throw failure('EEXIST')
      insert(path, make('folder', path))
    },
    unlink: remove,
    rmdir(path: string) {
      if (find(path).names.size) throw failure('ENOTEMPTY')
      remove(path)
    },
    rename(from: string, to: string) {
      const node = find(from)
      remove(from)
      insert(to, node)
    },
    chmod: () => {},
    fchmod: () => {},
    fsync: () => {},
    read(
      id: number,
      buffer: Uint8Array,
      offset: number,
      length: number,
      position: number | null,
    ) {
      const file = handle(id)
      if (file.node.kind === 'folder') throw failure('EISDIR')
      const from = position ?? file.at
      const count = Math.max(0, Math.min(length, file.node.size - from))
      if (file.node.data)
        buffer.set(file.node.data.subarray(from, from + count), offset)
      else buffer.fill(118, offset, offset + count)
      if (position == null) file.at += count
      return count
    },
    write(
      id: number,
      buffer: Uint8Array,
      offset: number,
      length: number,
      position: number | null,
    ) {
      const bytes = buffer.slice(offset, offset + length)
      if (id === 1 || id === 2) {
        console.error(new TextDecoder().decode(bytes))
        return length
      }
      const file = handle(id)
      const from = position ?? file.at
      const old = file.node.data ?? new Uint8Array()
      const data = new Uint8Array(Math.max(old.length, from + length))
      data.set(old)
      data.set(bytes, from)
      file.node.data = data
      file.node.size = data.length
      if (position == null) file.at += length
      return length
    },
  }

  /** Turns a function that returns or throws into one with a Node callback. */
  const node =
    (work: (...args: never[]) => unknown) =>
    (...args: unknown[]) => {
      const done = args.pop() as Callback
      let result: unknown
      try {
        result = work(...(args as never[]))
      } catch (error) {
        done(error as Error)
        return
      }
      done(null, result)
    }
  return {
    constants,
    ...Object.fromEntries(
      Object.entries(calls).map(([name, work]) => [name, node(work)]),
    ),
    // A short pause lets the page draw while a scan runs.
    readdir(path: string, done: Callback) {
      setTimeout(() => {
        const found = nodes.get(path)
        if (found?.kind === 'folder') done(null, [...found.names])
        else done(failure(found ? 'ENOTDIR' : 'ENOENT'))
      }, 15)
    },
    // Go looks these up, but a scan never needs them.
    ...Object.fromEntries(
      [
        'chown',
        'fchown',
        'lchown',
        'link',
        'symlink',
        'readlink',
        'truncate',
        'ftruncate',
        'utimes',
      ].map((name) => [
        name,
        node(() => {
          throw failure('ENOSYS')
        }),
      ]),
    ),
  }
}

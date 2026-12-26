import { describe, expect, it } from 'vitest'
import { createFiles } from './files'

type Call = (...args: unknown[]) => void
const files = createFiles() as unknown as Record<string, Call>
const call = (name: string, ...args: unknown[]) =>
  new Promise<never>((resolve, reject) =>
    files[name](...args, (error: Error | null, result: never) =>
      error ? reject(error) : resolve(result),
    ),
  )

describe('sample files', () => {
  it('lists folders and reports sizes', async () => {
    expect(await call('readdir', '/home/sam/Projects')).toEqual([
      'atlas',
      'notes',
      'render',
      'old-idea',
    ])
    expect(
      await call('stat', '/home/sam/Projects/notes/index.md'),
    ).toHaveProperty('size', 14 * 1024)
  })
  it('keeps other drives and broken links apart', async () => {
    const [root, home] = await Promise.all([
      call('stat', '/usr'),
      call('stat', '/home/sam'),
    ])
    expect((root as { dev: number }).dev).not.toBe(
      (home as { dev: number }).dev,
    )
    const link = '/home/sam/Documents/broken-link'
    await expect(call('stat', link)).rejects.toMatchObject({ code: 'ENOENT' })
    await expect(call('lstat', link)).resolves.toBeTruthy()
  })
  it('writes, renames and reads back a file', async () => {
    const text = new TextEncoder().encode('hello')
    const file = await call('open', '/tmp/a', 64 | 128 | 2, 0o600)
    expect(await call('write', file, text, 0, 5, null)).toBe(5)
    await call('close', file)
    await call('rename', '/tmp/a', '/tmp/b')
    const again = await call('open', '/tmp/b', 0, 0)
    const buffer = new Uint8Array(8)
    expect(await call('read', again, buffer, 0, 8, null)).toBe(5)
    expect(await call('read', again, buffer, 0, 8, null)).toBe(0)
    expect(buffer.subarray(0, 5)).toEqual(text)
    await expect(call('stat', '/tmp/a')).rejects.toMatchObject({
      code: 'ENOENT',
    })
  })
})

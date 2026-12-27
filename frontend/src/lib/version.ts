const parse = (text: string | undefined) => {
  const found = /^v?(\d+)\.(\d+)\.\d+/.exec(text ?? '')
  return found && [Number(found[1]), Number(found[2])]
}

/**
 * Compares the hub's version with this app's. A different first number means
 * that the two may not understand each other. Patches never matter.
 */
export function compareVersions(
  hub: string | undefined,
  app: string | undefined,
): 'same' | 'newer' | 'older' | 'incompatible' {
  const [a, b] = [parse(hub), parse(app)]
  if (!a || !b) return 'same'
  if (a[0] !== b[0]) return 'incompatible'
  return a[1] === b[1] ? 'same' : a[1] > b[1] ? 'newer' : 'older'
}

export interface Box<T> {
  item: T
  x: number
  y: number
  width: number
  height: number
}

/** Squarified treemap: areas match sizes and boxes stay close to square. */
export function treemap<T>(
  items: T[],
  size: (item: T) => number,
  width: number,
  height: number,
): Box<T>[] {
  const rest = items
    .filter((i) => size(i) > 0)
    .sort((a, b) => size(b) - size(a))
  const total = rest.reduce((sum, i) => sum + size(i), 0)
  if (!total || width <= 0 || height <= 0) return []
  const scale = (width * height) / total
  const boxes: Box<T>[] = []
  let x = 0
  let y = 0
  let w = width
  let h = height
  const worst = (areas: number[], side: number) => {
    const sum = areas.reduce((a, b) => a + b, 0)
    return Math.max(
      (side * side * Math.max(...areas)) / (sum * sum),
      (sum * sum) / (side * side * Math.min(...areas)),
    )
  }
  let index = 0
  while (index < rest.length) {
    const side = Math.min(w, h)
    const areas = [size(rest[index]) * scale]
    let next = index + 1
    while (next < rest.length) {
      const wider = [...areas, size(rest[next]) * scale]
      if (worst(wider, side) > worst(areas, side)) break
      areas.push(wider[wider.length - 1])
      next++
    }
    const depth = areas.reduce((a, b) => a + b, 0) / side
    let offset = 0
    for (const [i, area] of areas.entries()) {
      const length = area / depth
      boxes.push(
        w >= h
          ? {
              item: rest[index + i],
              x,
              y: y + offset,
              width: depth,
              height: length,
            }
          : {
              item: rest[index + i],
              x: x + offset,
              y,
              width: length,
              height: depth,
            },
      )
      offset += length
    }
    if (w >= h) {
      x += depth
      w -= depth
    } else {
      y += depth
      h -= depth
    }
    index = next
  }
  return boxes
}

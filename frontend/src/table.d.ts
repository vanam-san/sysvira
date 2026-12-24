import '@tanstack/vue-table'

declare module '@tanstack/vue-table' {
  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  interface ColumnMeta<TData, TValue> {
    /** Right-align numbers. */
    right?: boolean
    /** Take the remaining width. */
    grow?: boolean
  }
}

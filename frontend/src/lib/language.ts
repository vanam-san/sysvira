// With LANG=C.UTF-8, WebKitGTK reports the language as "C". That isn't a valid tag,
// and uPlot passes it to Intl while loading, which would leave a blank window.
// Import this before anything else.
try {
  Intl.getCanonicalLocales(navigator.language)
} catch {
  Object.defineProperty(navigator, 'language', {
    value: 'en',
    configurable: true,
  })
}

export {}

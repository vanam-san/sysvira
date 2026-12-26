// Go's own loader, copied here by build/web.sh. It isn't a module: it defines
// the global `Go`, and it reads the global `fs`, which must be set first.
import '../../.wasm/wasm_exec.js'

export {}

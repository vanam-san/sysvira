import { watch } from 'vue'
import { useLocalStorage } from '@vueuse/core'
import { look } from '@/lib/ui'

/** The theme in a browser. The desktop app has its own setting. */
export const theme = useLocalStorage('hub.theme', 'system')
watch(theme, (now) => (look.theme = now), { immediate: true })

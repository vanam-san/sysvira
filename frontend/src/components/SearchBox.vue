<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { Search } from '@lucide/vue'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from '@/components/ui/input-group'

defineProps<{ label: string; placeholder: string }>()
const model = defineModel<string>({ required: true })
const box = ref<HTMLElement>()

function focus(event: KeyboardEvent) {
  const target = event.target as HTMLElement
  if (
    event.key !== '/' ||
    event.ctrlKey ||
    event.metaKey ||
    target.closest('input, textarea, [role=dialog]')
  )
    return
  event.preventDefault()
  box.value?.querySelector('input')?.focus()
}
onMounted(() => window.addEventListener('keydown', focus))
onUnmounted(() => window.removeEventListener('keydown', focus))
</script>

<template>
  <div ref="box" class="w-56">
    <InputGroup class="bg-card">
      <InputGroupInput
        v-model="model"
        type="search"
        :aria-label="label"
        :placeholder="placeholder"
        @keydown.esc="model = ''"
      />
      <InputGroupAddon><Search aria-hidden="true" /></InputGroupAddon>
    </InputGroup>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

/** Shows a fingerprint in short lines, which are easier to compare. */
const props = defineProps<{ value: string }>()
const lines = computed(() => props.value.match(/(?:[0-9A-F]{2}:?){1,8}/g) ?? [])
</script>

<template>
  <p class="rounded-lg border px-4 py-3 font-mono text-[0.8125rem] leading-6">
    <span v-for="line in lines" :key="line" class="block">{{
      line.replace(/:$/, '')
    }}</span>
  </p>
</template>

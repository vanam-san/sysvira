<script setup lang="ts">
defineProps<{ online: boolean }>()
</script>

<template>
  <span
    class="inline-flex shrink-0 items-center gap-1.5 text-xs font-medium"
    :class="online ? 'text-success' : 'text-destructive'"
  >
    <!-- A ring instead of a dot keeps the difference visible without colour. -->
    <span
      class="size-2 rounded-full border-2 border-current"
      :class="online && 'bg-current'"
      aria-hidden="true"
    />{{ online ? 'Online' : 'Offline' }}
  </span>
</template>

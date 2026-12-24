<script setup lang="ts">
import type { Component } from 'vue'
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
defineProps<{ icon: Component; title: string; text: string }>()
</script>

<template>
  <Empty class="py-12">
    <EmptyHeader>
      <EmptyMedia variant="icon"
        ><component :is="icon" aria-hidden="true"
      /></EmptyMedia>
      <EmptyTitle>{{ title }}</EmptyTitle>
      <EmptyDescription>{{ text }}</EmptyDescription>
    </EmptyHeader>
    <EmptyContent v-if="$slots.default"><slot /></EmptyContent>
  </Empty>
</template>

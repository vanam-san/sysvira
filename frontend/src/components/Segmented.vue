<script setup lang="ts" generic="T extends string">
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
defineProps<{ label: string; options: { value: T; label: string }[] }>()
const model = defineModel<T>({ required: true })
</script>

<template>
  <ToggleGroup
    type="single"
    variant="outline"
    size="sm"
    :aria-label="label"
    :model-value="model"
    class="bg-card"
    @update:model-value="(value) => value && (model = value as T)"
  >
    <ToggleGroupItem
      v-for="option in options"
      :key="option.value"
      :value="option.value"
      class="border-l-0! px-3 first:rounded-l-lg! first:border-l! last:rounded-r-lg! data-[state=on]:bg-accent data-[state=on]:text-accent-foreground"
    >
      {{ option.label }}
    </ToggleGroupItem>
  </ToggleGroup>
</template>

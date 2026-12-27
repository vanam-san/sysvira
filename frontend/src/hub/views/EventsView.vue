<script setup lang="ts">
import PageHeader from '@/components/PageHeader.vue'
import EventList from '../EventList.vue'
</script>

<template>
  <div class="flex h-full min-h-0 flex-col gap-4">
    <PageHeader
      title="Events"
      description="What happened on every machine that shares its events, kept for 90 days"
    />
    <EventList />
  </div>
</template>

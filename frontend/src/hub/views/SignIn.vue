<script setup lang="ts">
import { Card, CardContent } from '@/components/ui/card'
import SignInForm from '../SignInForm.vue'

defineEmits<{ done: [] }>()
</script>

<template>
  <main class="grid min-h-dvh place-items-center p-4">
    <Card class="w-full max-w-sm">
      <CardContent><SignInForm @done="$emit('done')" /></CardContent>
    </Card>
  </main>
</template>

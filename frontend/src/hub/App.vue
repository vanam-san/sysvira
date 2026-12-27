<script setup lang="ts">
import { ref } from 'vue'
import { useLocalStorage } from '@vueuse/core'
import { LogOut, Moon, ShieldCheck, Sun } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarTrigger,
} from '@/components/ui/sidebar'
import { Toaster } from '@/components/ui/sonner'
import { dark } from '@/lib/ui'
import RequestDialog from './RequestDialog.vue'
import { useHub } from './screens'
import { can, go, machines, route, session, trouble } from './store'
import { theme } from './theme'
import BrowserSettings from './views/BrowserSettings.vue'
import SignIn from './views/SignIn.vue'

const { menu, names, parent, current, online, inside, check, leave } = useHub({
  settings: BrowserSettings,
  every: () => 2000,
})
void check()
const sidebar = useLocalStorage('hub.sidebar', true)
const content = ref<HTMLElement>()
</script>

<template>
  <SignIn v-if="session && !inside" @done="check" />
  <SidebarProvider
    v-else-if="session"
    v-model:open="sidebar"
    class="h-dvh min-h-0"
    style="--sidebar-width: 13rem"
  >
    <a
      href="#content"
      class="sr-only focus:not-sr-only focus:absolute focus:z-50 focus:m-2 focus:rounded-md focus:bg-primary focus:px-3 focus:py-2 focus:text-primary-foreground"
      @click.prevent="content?.focus()"
      >Skip to content</a
    >
    <Sidebar collapsible="icon" role="region" aria-label="Sidebar">
      <SidebarHeader
        class="h-12 justify-center px-4 py-0 group-data-[collapsible=icon]:px-3"
      >
        <div class="flex items-center gap-2 overflow-hidden">
          <div
            class="grid size-6 shrink-0 place-items-center rounded-md bg-primary text-primary-foreground"
          >
            <ShieldCheck class="size-4" aria-hidden="true" />
          </div>
          <span class="font-semibold tracking-tight">Sysvira hub</span>
        </div>
      </SidebarHeader>
      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupContent>
            <nav aria-label="Main">
              <SidebarMenu class="gap-1">
                <SidebarMenuItem v-for="name in names" :key="name">
                  <SidebarMenuButton
                    :is-active="parent === name"
                    :tooltip="menu[name].title"
                    :aria-current="parent === name ? 'page' : undefined"
                    class="max-md:h-11"
                    @click="go(name)"
                  >
                    <component
                      :is="menu[name].icon"
                      aria-hidden="true"
                    /><span>{{ menu[name].title }}</span>
                  </SidebarMenuButton>
                  <SidebarMenuBadge v-if="menu[name].badge?.()"
                    >{{ menu[name].badge?.()
                    }}<span class="sr-only"> {{ menu[name].word }}</span>
                  </SidebarMenuBadge>
                </SidebarMenuItem>
              </SidebarMenu>
            </nav>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>
      <SidebarFooter
        class="gap-1 p-4 text-xs text-muted-foreground group-data-[collapsible=icon]:hidden"
      >
        <p>{{ online }} of {{ machines.length }} machines online</p>
        <p class="truncate">Signed in as {{ session.name }}</p>
      </SidebarFooter>
    </Sidebar>
    <SidebarInset class="min-w-0 overflow-hidden">
      <header class="flex h-12 shrink-0 items-center gap-2 border-b px-4">
        <SidebarTrigger class="-ml-1 max-md:size-11" />
        <Badge v-if="session.demo" variant="secondary">Sample data</Badge>
        <p v-if="trouble" class="text-destructive" role="status">
          The hub isn’t answering. These readings may be old.
        </p>
        <span
          class="ml-auto truncate text-[0.8125rem] text-muted-foreground max-sm:hidden"
          >{{ session.address }}</span
        >
        <Button
          variant="ghost"
          size="icon-sm"
          class="max-sm:ml-auto max-md:size-11"
          :aria-label="dark ? 'Use light theme' : 'Use dark theme'"
          @click="theme = dark ? 'light' : 'dark'"
          ><Sun v-if="dark" aria-hidden="true" /><Moon
            v-else
            aria-hidden="true"
        /></Button>
        <Button
          v-if="!session.demo"
          variant="ghost"
          size="icon-sm"
          class="max-md:size-11"
          aria-label="Sign out"
          @click="leave"
          ><LogOut aria-hidden="true"
        /></Button>
      </header>
      <div
        id="content"
        ref="content"
        tabindex="-1"
        class="min-h-0 flex-1 overflow-auto p-5 outline-none max-sm:p-4"
      >
        <component :is="current" :key="parent + (route[1] ?? '')" />
      </div>
    </SidebarInset>
    <RequestDialog v-if="can('everything')" />
  </SidebarProvider>
  <p v-else class="p-8 text-center text-muted-foreground" role="status">
    {{ trouble ? 'The hub isn’t answering. Trying again…' : 'Loading…' }}
  </p>
  <Toaster :theme="dark ? 'dark' : 'light'" position="bottom-right" />
</template>

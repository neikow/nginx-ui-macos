<script setup>
import { RouterLink, useRoute } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import {
  HomeIcon,
  ServerIcon,
  ShieldCheckIcon,
  LockClosedIcon,
  UsersIcon,
  Cog6ToothIcon,
  ArrowRightOnRectangleIcon,
} from '@heroicons/vue/24/outline'

const auth = useAuthStore()
const route = useRoute()

const navItems = [
  { to: '/dashboard', label: 'Dashboard', icon: HomeIcon },
  { to: '/hosts', label: 'Proxy Hosts', icon: ServerIcon },
  { to: '/certs', label: 'SSL Certificates', icon: LockClosedIcon },
  { to: '/acl', label: 'Access Control', icon: ShieldCheckIcon },
  { to: '/users', label: 'Users', icon: UsersIcon, admin: true },
  { to: '/settings', label: 'Settings', icon: Cog6ToothIcon, admin: true },
]
</script>

<template>
  <div class="flex h-screen bg-gray-50">
    <!-- Sidebar -->
    <aside class="w-60 bg-gray-900 flex flex-col">
      <!-- Logo -->
      <div class="flex items-center gap-2 px-5 py-4 border-b border-gray-700">
        <div class="w-8 h-8 bg-indigo-500 rounded-lg flex items-center justify-center">
          <ServerIcon class="w-5 h-5 text-white" />
        </div>
        <span class="text-white font-semibold text-sm">Nginx UI</span>
      </div>

      <!-- Nav -->
      <nav class="flex-1 px-3 py-4 space-y-1 overflow-y-auto">
        <template v-for="item in navItems" :key="item.to">
          <RouterLink
            v-if="!item.admin || auth.user?.role === 'admin'"
            :to="item.to"
            class="flex items-center gap-3 px-3 py-2 rounded-lg text-sm font-medium transition-colors"
            :class="route.path === item.to
              ? 'bg-indigo-600 text-white'
              : 'text-gray-400 hover:bg-gray-800 hover:text-white'"
          >
            <component :is="item.icon" class="w-5 h-5 shrink-0" />
            {{ item.label }}
          </RouterLink>
        </template>
      </nav>

      <!-- User footer -->
      <div class="border-t border-gray-700 px-3 py-3">
        <div class="flex items-center gap-2 px-2 py-1 mb-1">
          <img
            v-if="auth.user?.avatar_url"
            :src="auth.user.avatar_url"
            class="w-7 h-7 rounded-full"
            alt="avatar"
          />
          <div class="flex-1 min-w-0">
            <p class="text-white text-xs font-medium truncate">{{ auth.user?.name || auth.user?.github_login }}</p>
            <p class="text-gray-400 text-xs truncate capitalize">{{ auth.user?.role }}</p>
          </div>
        </div>
        <button
          @click="auth.logout"
          class="w-full flex items-center gap-2 px-3 py-2 rounded-lg text-sm text-gray-400 hover:bg-gray-800 hover:text-white transition-colors"
        >
          <ArrowRightOnRectangleIcon class="w-4 h-4" />
          Sign out
        </button>
      </div>
    </aside>

    <!-- Main content -->
    <main class="flex-1 overflow-y-auto">
      <slot />
    </main>
  </div>
</template>

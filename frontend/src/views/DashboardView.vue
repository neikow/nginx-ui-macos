<script setup>
import { ref, onMounted } from 'vue'
import { useHostsStore } from '../stores/hosts'
import { useCertsStore } from '../stores/certs'
import { useAclStore } from '../stores/acl'
import { useAuthStore } from '../stores/auth'
import { ServerIcon, LockClosedIcon, ShieldCheckIcon } from '@heroicons/vue/24/outline'

const hostsStore = useHostsStore()
const certsStore = useCertsStore()
const aclStore = useAclStore()
const auth = useAuthStore()

onMounted(async () => {
  await Promise.all([
    hostsStore.fetchHosts(),
    certsStore.fetchCerts(),
    aclStore.fetchRules(),
  ])
})

const stats = [
  { label: 'Proxy Hosts', icon: ServerIcon, get value() { return hostsStore.hosts?.length ?? 0 }, color: 'bg-indigo-500' },
  { label: 'SSL Certs', icon: LockClosedIcon, get value() { return certsStore.certs?.length ?? 0 }, color: 'bg-emerald-500' },
  { label: 'ACL Rules', icon: ShieldCheckIcon, get value() { return aclStore.rules?.length ?? 0 }, color: 'bg-amber-500' },
]
</script>

<template>
  <div class="p-8">
    <div class="mb-6">
      <h2 class="text-2xl font-bold text-gray-900">Dashboard</h2>
      <p class="text-gray-500 text-sm mt-1">Welcome back, {{ auth.user?.name || auth.user?.github_login }}</p>
    </div>

    <!-- Stats cards -->
    <div class="grid grid-cols-1 sm:grid-cols-3 gap-4 mb-8">
      <div
        v-for="stat in stats"
        :key="stat.label"
        class="bg-white rounded-xl border border-gray-200 p-5 flex items-center gap-4"
      >
        <div :class="['w-11 h-11 rounded-xl flex items-center justify-center', stat.color]">
          <component :is="stat.icon" class="w-6 h-6 text-white" />
        </div>
        <div>
          <p class="text-2xl font-bold text-gray-900">{{ stat.value }}</p>
          <p class="text-gray-500 text-sm">{{ stat.label }}</p>
        </div>
      </div>
    </div>

    <!-- Recent hosts -->
    <div class="bg-white rounded-xl border border-gray-200">
      <div class="px-5 py-4 border-b border-gray-100">
        <h3 class="font-semibold text-gray-800">Recent Proxy Hosts</h3>
      </div>
      <div v-if="hostsStore.loading" class="p-8 text-center text-gray-400">Loading...</div>
      <div v-else-if="!hostsStore.hosts?.length" class="p-8 text-center text-gray-400">
        No hosts yet. <RouterLink to="/hosts" class="text-indigo-600 hover:underline">Add one →</RouterLink>
      </div>
      <ul v-else class="divide-y divide-gray-100">
        <li
          v-for="host in hostsStore.hosts.slice(0, 5)"
          :key="host.id"
          class="px-5 py-3 flex items-center justify-between"
        >
          <div>
            <p class="font-medium text-gray-900 text-sm">{{ host.domain }}</p>
            <p class="text-xs text-gray-400">{{ host.target_url }}</p>
          </div>
          <span
            :class="host.enabled
              ? 'bg-emerald-100 text-emerald-700'
              : 'bg-gray-100 text-gray-500'"
            class="text-xs px-2 py-0.5 rounded-full font-medium"
          >
            {{ host.enabled ? 'Active' : 'Disabled' }}
          </span>
        </li>
      </ul>
    </div>
  </div>
</template>

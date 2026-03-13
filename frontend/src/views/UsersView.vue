<script setup>
import { ref, onMounted } from 'vue'
import { useUsersStore } from '../stores/users'
import { useAuthStore } from '../stores/auth'
import { TrashIcon } from '@heroicons/vue/24/outline'

const store = useUsersStore()
const auth = useAuthStore()
const saving = ref({})

onMounted(() => store.fetchUsers())

async function toggleAllowed(user) {
  saving.value[user.id] = true
  try {
    await store.updateUser(user.id, { allowed: !user.allowed })
  } finally {
    delete saving.value[user.id]
  }
}

async function setRole(user, role) {
  saving.value[user.id] = true
  try {
    await store.updateUser(user.id, { role })
  } finally {
    delete saving.value[user.id]
  }
}

async function remove(id) {
  if (!confirm('Delete this user?')) return
  await store.deleteUser(id)
}
</script>

<template>
  <div class="p-8">
    <div class="mb-6">
      <h2 class="text-2xl font-bold text-gray-900">User Management</h2>
      <p class="text-gray-500 text-sm mt-1">
        Users sign in via GitHub OAuth. Approve or revoke access below.
      </p>
    </div>

    <div class="bg-white rounded-xl border border-gray-200 overflow-hidden">
      <div v-if="store.loading" class="p-8 text-center text-gray-400">Loading...</div>
      <div v-else-if="!store.users?.length" class="p-12 text-center text-gray-400">No users found.</div>
      <table v-else class="w-full text-sm">
        <thead class="bg-gray-50 border-b border-gray-100">
          <tr>
            <th class="text-left px-5 py-3 font-medium text-gray-600">User</th>
            <th class="text-left px-5 py-3 font-medium text-gray-600">Role</th>
            <th class="text-left px-5 py-3 font-medium text-gray-600">Access</th>
            <th class="px-5 py-3"></th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-100">
          <tr v-for="user in store.users" :key="user.id" class="hover:bg-gray-50">
            <td class="px-5 py-3">
              <div class="flex items-center gap-3">
                <img v-if="user.avatar_url" :src="user.avatar_url"
                  class="w-8 h-8 rounded-full" alt="" />
                <div v-else class="w-8 h-8 rounded-full bg-gray-200 flex items-center justify-center text-gray-500 text-xs font-bold">
                  {{ (user.github_login || 'U')[0].toUpperCase() }}
                </div>
                <div>
                  <p class="font-medium text-gray-900">{{ user.name || user.github_login }}</p>
                  <p class="text-xs text-gray-400">@{{ user.github_login }}</p>
                </div>
              </div>
            </td>
            <td class="px-5 py-3">
              <select
                :value="user.role"
                :disabled="user.id === auth.user?.id || saving[user.id]"
                @change="setRole(user, $event.target.value)"
                class="border border-gray-300 rounded-lg px-2 py-1 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500 disabled:opacity-50"
              >
                <option value="admin">Admin</option>
                <option value="user">User</option>
              </select>
            </td>
            <td class="px-5 py-3">
              <button
                :disabled="user.id === auth.user?.id || saving[user.id]"
                @click="toggleAllowed(user)"
                :class="user.allowed
                  ? 'bg-emerald-600 hover:bg-emerald-700'
                  : 'bg-gray-300 hover:bg-gray-400'"
                class="relative inline-flex h-6 w-11 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none disabled:opacity-50"
              >
                <span
                  :class="user.allowed ? 'translate-x-5' : 'translate-x-0'"
                  class="inline-block h-5 w-5 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out"
                />
              </button>
              <span class="ml-2 text-xs text-gray-500">{{ user.allowed ? 'Allowed' : 'Blocked' }}</span>
            </td>
            <td class="px-5 py-3 flex justify-end">
              <button
                :disabled="user.id === auth.user?.id"
                @click="remove(user.id)"
                class="p-1.5 text-gray-400 hover:text-red-600 rounded-lg hover:bg-red-50 transition-colors disabled:opacity-30"
              >
                <TrashIcon class="w-4 h-4" />
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

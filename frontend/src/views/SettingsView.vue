<script setup>
import { ref, onMounted } from 'vue'
import { useAuthStore } from '../stores/auth'
import api from '../api'

const auth = useAuthStore()

const form = ref({
  port: 81,
  nginx_bin: '',
  nginx_config_dir: '',
  github_client_id: '',
  github_client_secret: '',
  allowed_org: '',
})

const loading = ref(true)
const saving = ref(false)
const message = ref(null) // { type: 'success'|'error', text: string }

onMounted(async () => {
  try {
    const { data } = await api.get('/api/settings')
    Object.assign(form.value, data)
  } catch (e) {
    message.value = { type: 'error', text: 'Failed to load settings.' }
  } finally {
    loading.value = false
  }
})

async function save() {
  saving.value = true
  message.value = null
  try {
    const { data } = await api.put('/api/settings', form.value)
    Object.assign(form.value, data)
    message.value = { type: 'success', text: 'Settings saved. Some changes (port, OAuth) require a restart to take effect.' }
  } catch (e) {
    message.value = { type: 'error', text: e.response?.data?.error || 'Failed to save settings.' }
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="p-8 max-w-2xl">
    <div class="mb-6">
      <h2 class="text-2xl font-bold text-gray-900">Settings</h2>
      <p class="text-gray-500 text-sm mt-1">Application configuration (admin only)</p>
    </div>

    <div v-if="loading" class="text-gray-400 text-sm">Loading…</div>

    <form v-else @submit.prevent="save" class="space-y-6">
      <!-- Feedback -->
      <div
        v-if="message"
        :class="message.type === 'success'
          ? 'bg-emerald-50 border-emerald-200 text-emerald-800'
          : 'bg-red-50 border-red-200 text-red-800'"
        class="px-4 py-3 rounded-lg border text-sm flex items-center justify-between"
      >
        <span>{{ message.text }}</span>
        <button type="button" @click="message = null" class="ml-4 text-lg leading-none opacity-60 hover:opacity-100">&times;</button>
      </div>

      <!-- Web UI -->
      <fieldset class="bg-white rounded-xl border border-gray-200 p-5 space-y-4">
        <legend class="text-sm font-semibold text-gray-700 px-1">Web UI</legend>
        <div>
          <label class="block text-sm font-medium text-gray-700 mb-1">Listen Port</label>
          <input
            v-model.number="form.port"
            type="number"
            min="1"
            max="65535"
            class="w-32 rounded-lg border border-gray-300 px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500"
          />
          <p class="text-xs text-gray-400 mt-1">Requires restart to take effect.</p>
        </div>
      </fieldset>

      <!-- Nginx -->
      <fieldset class="bg-white rounded-xl border border-gray-200 p-5 space-y-4">
        <legend class="text-sm font-semibold text-gray-700 px-1">Nginx</legend>
        <div>
          <label class="block text-sm font-medium text-gray-700 mb-1">Nginx Binary</label>
          <input
            v-model="form.nginx_bin"
            type="text"
            placeholder="/opt/homebrew/bin/nginx"
            class="w-full rounded-lg border border-gray-300 px-3 py-2 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-indigo-500"
          />
        </div>
        <div>
          <label class="block text-sm font-medium text-gray-700 mb-1">Nginx Config Directory</label>
          <input
            v-model="form.nginx_config_dir"
            type="text"
            placeholder="~/Library/Application Support/NginxUI/nginx"
            class="w-full rounded-lg border border-gray-300 px-3 py-2 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-indigo-500"
          />
        </div>
      </fieldset>

      <!-- GitHub OAuth -->
      <fieldset class="bg-white rounded-xl border border-gray-200 p-5 space-y-4">
        <legend class="text-sm font-semibold text-gray-700 px-1">GitHub OAuth</legend>
        <div>
          <label class="block text-sm font-medium text-gray-700 mb-1">Client ID</label>
          <input
            v-model="form.github_client_id"
            type="text"
            placeholder="Ghid_..."
            class="w-full rounded-lg border border-gray-300 px-3 py-2 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-indigo-500"
          />
        </div>
        <div>
          <label class="block text-sm font-medium text-gray-700 mb-1">Client Secret</label>
          <input
            v-model="form.github_client_secret"
            type="password"
            placeholder="Leave blank to keep existing"
            class="w-full rounded-lg border border-gray-300 px-3 py-2 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-indigo-500"
          />
        </div>
        <div>
          <label class="block text-sm font-medium text-gray-700 mb-1">Allowed GitHub Org <span class="text-gray-400 font-normal">(optional)</span></label>
          <input
            v-model="form.allowed_org"
            type="text"
            placeholder="my-org"
            class="w-full rounded-lg border border-gray-300 px-3 py-2 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-indigo-500"
          />
          <p class="text-xs text-gray-400 mt-1">Only members of this org can log in. Leave blank to allow any GitHub user.</p>
        </div>
        <p class="text-xs text-gray-400">OAuth changes require a restart to take effect.</p>
      </fieldset>

      <div class="flex justify-end">
        <button
          type="submit"
          :disabled="saving"
          class="px-5 py-2 rounded-lg bg-indigo-600 text-white text-sm font-medium hover:bg-indigo-700 disabled:opacity-50 disabled:cursor-not-allowed transition"
        >
          {{ saving ? 'Saving…' : 'Save Settings' }}
        </button>
      </div>
    </form>
  </div>
</template>

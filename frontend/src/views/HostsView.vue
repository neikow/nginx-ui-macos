<script setup>
import { ref, onMounted } from 'vue'
import { useHostsStore } from '../stores/hosts'
import { useCertsStore } from '../stores/certs'
import { PlusIcon, PencilIcon, TrashIcon } from '@heroicons/vue/24/outline'

const store = useHostsStore()
const certsStore = useCertsStore()

const showModal = ref(false)
const editingHost = ref(null)
const saving = ref(false)
const error = ref('')

const defaultForm = () => ({
  domain: '',
  target_url: '',
  certificate_id: '',
  force_ssl: false,
  http2: true,
  hsts_enabled: false,
  websocket_support: false,
  enabled: true,
})
const form = ref(defaultForm())

onMounted(async () => {
  await Promise.all([store.fetchHosts(), certsStore.fetchCerts()])
})

function openCreate() {
  editingHost.value = null
  form.value = defaultForm()
  error.value = ''
  showModal.value = true
}

function openEdit(host) {
  editingHost.value = host
  form.value = { ...host }
  error.value = ''
  showModal.value = true
}

async function save() {
  saving.value = true
  error.value = ''
  try {
    if (editingHost.value) {
      await store.updateHost(editingHost.value.id, form.value)
    } else {
      await store.createHost(form.value)
    }
    showModal.value = false
  } catch (e) {
    error.value = e.response?.data?.error || e.message
  } finally {
    saving.value = false
  }
}

async function remove(id) {
  if (!confirm('Delete this host?')) return
  await store.deleteHost(id)
}
</script>

<template>
  <div class="p-8">
    <div class="flex items-center justify-between mb-6">
      <div>
        <h2 class="text-2xl font-bold text-gray-900">Proxy Hosts</h2>
        <p class="text-gray-500 text-sm mt-1">Manage nginx reverse proxy configurations</p>
      </div>
      <button
        @click="openCreate"
        class="flex items-center gap-2 bg-indigo-600 hover:bg-indigo-700 text-white px-4 py-2 rounded-lg text-sm font-medium transition-colors"
      >
        <PlusIcon class="w-4 h-4" />
        Add Host
      </button>
    </div>

    <div class="bg-white rounded-xl border border-gray-200 overflow-hidden">
      <div v-if="store.loading" class="p-8 text-center text-gray-400">Loading...</div>
      <div v-else-if="!store.hosts?.length" class="p-12 text-center text-gray-400">
        No proxy hosts configured yet.
      </div>
      <table v-else class="w-full text-sm">
        <thead class="bg-gray-50 border-b border-gray-100">
          <tr>
            <th class="text-left px-5 py-3 font-medium text-gray-600">Domain</th>
            <th class="text-left px-5 py-3 font-medium text-gray-600">Target</th>
            <th class="text-left px-5 py-3 font-medium text-gray-600">SSL</th>
            <th class="text-left px-5 py-3 font-medium text-gray-600">Status</th>
            <th class="px-5 py-3"></th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-100">
          <tr v-for="host in store.hosts" :key="host.id" class="hover:bg-gray-50">
            <td class="px-5 py-3 font-medium text-gray-900">{{ host.domain }}</td>
            <td class="px-5 py-3 text-gray-600">{{ host.target_url }}</td>
            <td class="px-5 py-3">
              <span
                :class="host.certificate_id
                  ? 'bg-emerald-100 text-emerald-700'
                  : 'bg-gray-100 text-gray-500'"
                class="text-xs px-2 py-0.5 rounded-full font-medium"
              >
                {{ host.certificate_id ? 'SSL' : 'HTTP' }}
              </span>
            </td>
            <td class="px-5 py-3">
              <span
                :class="host.enabled
                  ? 'bg-emerald-100 text-emerald-700'
                  : 'bg-gray-100 text-gray-500'"
                class="text-xs px-2 py-0.5 rounded-full font-medium"
              >
                {{ host.enabled ? 'Active' : 'Disabled' }}
              </span>
            </td>
            <td class="px-5 py-3 flex items-center justify-end gap-2">
              <button
                @click="openEdit(host)"
                class="p-1.5 text-gray-400 hover:text-indigo-600 rounded-lg hover:bg-indigo-50 transition-colors"
              >
                <PencilIcon class="w-4 h-4" />
              </button>
              <button
                @click="remove(host.id)"
                class="p-1.5 text-gray-400 hover:text-red-600 rounded-lg hover:bg-red-50 transition-colors"
              >
                <TrashIcon class="w-4 h-4" />
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Modal -->
    <Teleport to="body">
      <div v-if="showModal" class="fixed inset-0 bg-black/50 flex items-center justify-center p-4 z-50">
        <div class="bg-white rounded-2xl shadow-2xl w-full max-w-lg">
          <div class="px-6 py-4 border-b border-gray-100 flex items-center justify-between">
            <h3 class="font-semibold text-gray-900">{{ editingHost ? 'Edit Host' : 'Add Proxy Host' }}</h3>
            <button @click="showModal = false" class="text-gray-400 hover:text-gray-600">✕</button>
          </div>
          <form @submit.prevent="save" class="px-6 py-4 space-y-4">
            <div>
              <label class="block text-sm font-medium text-gray-700 mb-1">Domain</label>
              <input v-model="form.domain" required placeholder="example.com"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
            </div>
            <div>
              <label class="block text-sm font-medium text-gray-700 mb-1">Target URL</label>
              <input v-model="form.target_url" required placeholder="http://127.0.0.1:8080"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
            </div>
            <div>
              <label class="block text-sm font-medium text-gray-700 mb-1">SSL Certificate</label>
              <select v-model="form.certificate_id"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500">
                <option value="">None (HTTP only)</option>
                <option v-for="cert in certsStore.certs" :key="cert.id" :value="cert.id">
                  {{ cert.domain }} ({{ cert.status }})
                </option>
              </select>
            </div>
            <div class="grid grid-cols-2 gap-3">
              <label class="flex items-center gap-2 text-sm text-gray-700 cursor-pointer">
                <input type="checkbox" v-model="form.force_ssl" class="rounded" />
                Force HTTPS
              </label>
              <label class="flex items-center gap-2 text-sm text-gray-700 cursor-pointer">
                <input type="checkbox" v-model="form.http2" class="rounded" />
                HTTP/2
              </label>
              <label class="flex items-center gap-2 text-sm text-gray-700 cursor-pointer">
                <input type="checkbox" v-model="form.hsts_enabled" class="rounded" />
                HSTS
              </label>
              <label class="flex items-center gap-2 text-sm text-gray-700 cursor-pointer">
                <input type="checkbox" v-model="form.websocket_support" class="rounded" />
                WebSocket
              </label>
              <label class="flex items-center gap-2 text-sm text-gray-700 cursor-pointer">
                <input type="checkbox" v-model="form.enabled" class="rounded" />
                Enabled
              </label>
            </div>

            <div v-if="error" class="bg-red-50 border border-red-200 rounded-lg px-3 py-2 text-sm text-red-700">
              {{ error }}
            </div>

            <div class="flex gap-3 pt-2">
              <button type="button" @click="showModal = false"
                class="flex-1 border border-gray-300 rounded-lg px-4 py-2 text-sm font-medium hover:bg-gray-50 transition-colors">
                Cancel
              </button>
              <button type="submit" :disabled="saving"
                class="flex-1 bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50 text-white rounded-lg px-4 py-2 text-sm font-medium transition-colors">
                {{ saving ? 'Saving...' : (editingHost ? 'Update' : 'Create') }}
              </button>
            </div>
          </form>
        </div>
      </div>
    </Teleport>
  </div>
</template>

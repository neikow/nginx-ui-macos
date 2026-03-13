<script setup>
import { ref, onMounted } from 'vue'
import { useCertsStore } from '../stores/certs'
import { PlusIcon, TrashIcon, ArrowPathIcon } from '@heroicons/vue/24/outline'

const store = useCertsStore()
const showModal = ref(false)
const saving = ref(false)
const error = ref('')

const form = ref({
  domain: '',
  sans: '',
  challenge_type: 'http',
  dns_provider: 'ovh',
  dns_config: {
    ovh_endpoint: 'ovh-eu',
    ovh_application_key: '',
    ovh_application_secret: '',
    ovh_consumer_key: '',
  },
})

onMounted(() => store.fetchCerts())

function openCreate() {
  error.value = ''
  showModal.value = true
}

async function save() {
  saving.value = true
  error.value = ''
  try {
    const payload = {
      ...form.value,
      sans: form.value.sans ? form.value.sans.split(',').map(s => s.trim()).filter(Boolean) : [],
    }
    if (payload.challenge_type !== 'dns') {
      payload.dns_provider = ''
      payload.dns_config = {}
    }
    await store.requestCert(payload)
    showModal.value = false
  } catch (e) {
    error.value = e.response?.data?.error || e.message
  } finally {
    saving.value = false
  }
}

async function remove(id) {
  if (!confirm('Delete this certificate?')) return
  await store.deleteCert(id)
}

const statusColor = {
  pending: 'bg-yellow-100 text-yellow-700',
  active: 'bg-emerald-100 text-emerald-700',
  expiring: 'bg-orange-100 text-orange-700',
  expired: 'bg-red-100 text-red-700',
  error: 'bg-red-100 text-red-700',
}
</script>

<template>
  <div class="p-8">
    <div class="flex items-center justify-between mb-6">
      <div>
        <h2 class="text-2xl font-bold text-gray-900">SSL Certificates</h2>
        <p class="text-gray-500 text-sm mt-1">Let's Encrypt HTTP-01 and DNS-01 via OVH</p>
      </div>
      <button
        @click="openCreate"
        class="flex items-center gap-2 bg-indigo-600 hover:bg-indigo-700 text-white px-4 py-2 rounded-lg text-sm font-medium transition-colors"
      >
        <PlusIcon class="w-4 h-4" />
        Request Certificate
      </button>
    </div>

    <div class="bg-white rounded-xl border border-gray-200 overflow-hidden">
      <div v-if="store.loading" class="p-8 text-center text-gray-400">Loading...</div>
      <div v-else-if="!store.certs?.length" class="p-12 text-center text-gray-400">
        No certificates yet.
      </div>
      <table v-else class="w-full text-sm">
        <thead class="bg-gray-50 border-b border-gray-100">
          <tr>
            <th class="text-left px-5 py-3 font-medium text-gray-600">Domain</th>
            <th class="text-left px-5 py-3 font-medium text-gray-600">Challenge</th>
            <th class="text-left px-5 py-3 font-medium text-gray-600">Status</th>
            <th class="text-left px-5 py-3 font-medium text-gray-600">Expires</th>
            <th class="px-5 py-3"></th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-100">
          <tr v-for="cert in store.certs" :key="cert.id" class="hover:bg-gray-50">
            <td class="px-5 py-3">
              <p class="font-medium text-gray-900">{{ cert.domain }}</p>
              <p v-if="cert.sans?.length" class="text-xs text-gray-400">+{{ cert.sans.join(', ') }}</p>
            </td>
            <td class="px-5 py-3 text-gray-600 capitalize">
              {{ cert.challenge_type }}
              <span v-if="cert.dns_provider" class="text-xs text-gray-400">({{ cert.dns_provider }})</span>
            </td>
            <td class="px-5 py-3">
              <span :class="statusColor[cert.status] || 'bg-gray-100 text-gray-500'"
                class="text-xs px-2 py-0.5 rounded-full font-medium capitalize">
                {{ cert.status }}
              </span>
              <p v-if="cert.error" class="text-xs text-red-500 mt-1 max-w-xs truncate" :title="cert.error">{{ cert.error }}</p>
            </td>
            <td class="px-5 py-3 text-gray-500 text-xs">
              {{ cert.expires_at ? new Date(cert.expires_at).toLocaleDateString() : '—' }}
            </td>
            <td class="px-5 py-3 flex items-center justify-end">
              <button @click="remove(cert.id)"
                class="p-1.5 text-gray-400 hover:text-red-600 rounded-lg hover:bg-red-50 transition-colors">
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
        <div class="bg-white rounded-2xl shadow-2xl w-full max-w-lg max-h-[90vh] overflow-y-auto">
          <div class="px-6 py-4 border-b border-gray-100 flex items-center justify-between">
            <h3 class="font-semibold text-gray-900">Request SSL Certificate</h3>
            <button @click="showModal = false" class="text-gray-400 hover:text-gray-600">✕</button>
          </div>
          <form @submit.prevent="save" class="px-6 py-4 space-y-4">
            <div>
              <label class="block text-sm font-medium text-gray-700 mb-1">Domain</label>
              <input v-model="form.domain" required placeholder="example.com"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
            </div>
            <div>
              <label class="block text-sm font-medium text-gray-700 mb-1">Additional domains (SANs)</label>
              <input v-model="form.sans" placeholder="www.example.com, api.example.com"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
              <p class="text-xs text-gray-400 mt-1">Comma-separated</p>
            </div>
            <div>
              <label class="block text-sm font-medium text-gray-700 mb-1">Challenge Type</label>
              <select v-model="form.challenge_type"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500">
                <option value="http">HTTP-01 (Let's Encrypt standalone)</option>
                <option value="dns">DNS-01 (OVH API)</option>
              </select>
            </div>

            <!-- OVH DNS config -->
            <template v-if="form.challenge_type === 'dns'">
              <div class="border border-gray-200 rounded-xl p-4 space-y-3 bg-gray-50">
                <p class="text-sm font-medium text-gray-700">OVH API Credentials</p>
                <div>
                  <label class="block text-xs font-medium text-gray-600 mb-1">Endpoint</label>
                  <select v-model="form.dns_config.ovh_endpoint"
                    class="w-full border border-gray-300 rounded-lg px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500">
                    <option value="ovh-eu">ovh-eu (Europe)</option>
                    <option value="ovh-ca">ovh-ca (Canada)</option>
                    <option value="ovh-us">ovh-us (US)</option>
                  </select>
                </div>
                <div>
                  <label class="block text-xs font-medium text-gray-600 mb-1">Application Key</label>
                  <input v-model="form.dns_config.ovh_application_key" required
                    class="w-full border border-gray-300 rounded-lg px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
                </div>
                <div>
                  <label class="block text-xs font-medium text-gray-600 mb-1">Application Secret</label>
                  <input v-model="form.dns_config.ovh_application_secret" type="password" required
                    class="w-full border border-gray-300 rounded-lg px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
                </div>
                <div>
                  <label class="block text-xs font-medium text-gray-600 mb-1">Consumer Key</label>
                  <input v-model="form.dns_config.ovh_consumer_key" required
                    class="w-full border border-gray-300 rounded-lg px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
                </div>
              </div>
            </template>

            <div v-if="error" class="bg-red-50 border border-red-200 rounded-lg px-3 py-2 text-sm text-red-700">
              {{ error }}
            </div>

            <div class="flex gap-3 pt-2">
              <button type="button" @click="showModal = false"
                class="flex-1 border border-gray-300 rounded-lg px-4 py-2 text-sm font-medium hover:bg-gray-50">
                Cancel
              </button>
              <button type="submit" :disabled="saving"
                class="flex-1 bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50 text-white rounded-lg px-4 py-2 text-sm font-medium transition-colors">
                {{ saving ? 'Requesting...' : 'Request Certificate' }}
              </button>
            </div>
          </form>
        </div>
      </div>
    </Teleport>
  </div>
</template>

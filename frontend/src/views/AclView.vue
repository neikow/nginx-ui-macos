<script setup>
import { ref, onMounted } from 'vue'
import { useAclStore } from '../stores/acl'
import { useHostsStore } from '../stores/hosts'
import { PlusIcon, TrashIcon } from '@heroicons/vue/24/outline'

const store = useAclStore()
const hostsStore = useHostsStore()

const showModal = ref(false)
const saving = ref(false)
const error = ref('')

const form = ref({
  host_id: '',
  cidr: '',
  type: 'allow',
  comment: '',
})

onMounted(async () => {
  await Promise.all([store.fetchRules(), hostsStore.fetchHosts()])
})

function openCreate() {
  form.value = { host_id: '', cidr: '', type: 'allow', comment: '' }
  error.value = ''
  showModal.value = true
}

async function save() {
  saving.value = true
  error.value = ''
  try {
    await store.addRule(form.value)
    showModal.value = false
  } catch (e) {
    error.value = e.response?.data?.error || e.message
  } finally {
    saving.value = false
  }
}

async function remove(id) {
  if (!confirm('Delete this rule?')) return
  await store.deleteRule(id)
}

function hostLabel(id) {
  if (!id) return 'Global'
  const h = hostsStore.hosts?.find(h => h.id === id)
  return h?.domain || id
}
</script>

<template>
  <div class="p-8">
    <div class="flex items-center justify-between mb-6">
      <div>
        <h2 class="text-2xl font-bold text-gray-900">Access Control</h2>
        <p class="text-gray-500 text-sm mt-1">IP whitelist and blacklist rules for proxy hosts</p>
      </div>
      <button
        @click="openCreate"
        class="flex items-center gap-2 bg-indigo-600 hover:bg-indigo-700 text-white px-4 py-2 rounded-lg text-sm font-medium transition-colors"
      >
        <PlusIcon class="w-4 h-4" />
        Add Rule
      </button>
    </div>

    <div class="bg-white rounded-xl border border-gray-200 overflow-hidden">
      <div v-if="store.loading" class="p-8 text-center text-gray-400">Loading...</div>
      <div v-else-if="!store.rules?.length" class="p-12 text-center text-gray-400">
        No ACL rules configured.
      </div>
      <table v-else class="w-full text-sm">
        <thead class="bg-gray-50 border-b border-gray-100">
          <tr>
            <th class="text-left px-5 py-3 font-medium text-gray-600">CIDR / IP</th>
            <th class="text-left px-5 py-3 font-medium text-gray-600">Type</th>
            <th class="text-left px-5 py-3 font-medium text-gray-600">Scope</th>
            <th class="text-left px-5 py-3 font-medium text-gray-600">Comment</th>
            <th class="px-5 py-3"></th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-100">
          <tr v-for="rule in store.rules" :key="rule.id" class="hover:bg-gray-50">
            <td class="px-5 py-3 font-mono text-gray-900">{{ rule.cidr }}</td>
            <td class="px-5 py-3">
              <span
                :class="rule.type === 'allow'
                  ? 'bg-emerald-100 text-emerald-700'
                  : 'bg-red-100 text-red-700'"
                class="text-xs px-2 py-0.5 rounded-full font-medium capitalize"
              >
                {{ rule.type }}
              </span>
            </td>
            <td class="px-5 py-3 text-gray-600">{{ hostLabel(rule.host_id) }}</td>
            <td class="px-5 py-3 text-gray-400">{{ rule.comment || '—' }}</td>
            <td class="px-5 py-3 flex justify-end">
              <button @click="remove(rule.id)"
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
        <div class="bg-white rounded-2xl shadow-2xl w-full max-w-md">
          <div class="px-6 py-4 border-b border-gray-100 flex items-center justify-between">
            <h3 class="font-semibold text-gray-900">Add ACL Rule</h3>
            <button @click="showModal = false" class="text-gray-400 hover:text-gray-600">✕</button>
          </div>
          <form @submit.prevent="save" class="px-6 py-4 space-y-4">
            <div>
              <label class="block text-sm font-medium text-gray-700 mb-1">CIDR / IP Address</label>
              <input v-model="form.cidr" required placeholder="192.168.1.0/24 or 10.0.0.1"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-indigo-500" />
            </div>
            <div>
              <label class="block text-sm font-medium text-gray-700 mb-1">Rule Type</label>
              <select v-model="form.type"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500">
                <option value="allow">Allow (whitelist)</option>
                <option value="deny">Deny (blacklist)</option>
              </select>
            </div>
            <div>
              <label class="block text-sm font-medium text-gray-700 mb-1">Scope</label>
              <select v-model="form.host_id"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500">
                <option value="">Global (all hosts)</option>
                <option v-for="h in hostsStore.hosts" :key="h.id" :value="h.id">{{ h.domain }}</option>
              </select>
            </div>
            <div>
              <label class="block text-sm font-medium text-gray-700 mb-1">Comment (optional)</label>
              <input v-model="form.comment" placeholder="e.g. Office LAN"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
            </div>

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
                {{ saving ? 'Saving...' : 'Add Rule' }}
              </button>
            </div>
          </form>
        </div>
      </div>
    </Teleport>
  </div>
</template>

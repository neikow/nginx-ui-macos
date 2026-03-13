import { defineStore } from 'pinia'
import { ref } from 'vue'
import api from '../api'

export const useAclStore = defineStore('acl', () => {
  const rules = ref([])
  const loading = ref(false)
  const error = ref(null)

  async function fetchRules(hostId) {
    loading.value = true
    error.value = null
    try {
      const params = hostId ? { host_id: hostId } : {}
      const { data } = await api.get('/api/acl', { params })
      rules.value = data || []
    } catch (e) {
      error.value = e.response?.data?.error || e.message
    } finally {
      loading.value = false
    }
  }

  async function addRule(payload) {
    const { data } = await api.post('/api/acl', payload)
    rules.value.push(data)
    return data
  }

  async function deleteRule(id) {
    await api.delete(`/api/acl/${id}`)
    rules.value = rules.value.filter(r => r.id !== id)
  }

  return { rules, loading, error, fetchRules, addRule, deleteRule }
})

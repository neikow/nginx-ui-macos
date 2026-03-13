import { defineStore } from 'pinia'
import { ref } from 'vue'
import api from '../api'

export const useHostsStore = defineStore('hosts', () => {
  const hosts = ref([])
  const loading = ref(false)
  const error = ref(null)

  async function fetchHosts() {
    loading.value = true
    error.value = null
    try {
      const { data } = await api.get('/api/hosts')
      hosts.value = data || []
    } catch (e) {
      error.value = e.response?.data?.error || e.message
    } finally {
      loading.value = false
    }
  }

  async function createHost(payload) {
    const { data } = await api.post('/api/hosts', payload)
    hosts.value.push(data)
    return data
  }

  async function updateHost(id, payload) {
    const { data } = await api.put(`/api/hosts/${id}`, payload)
    const idx = hosts.value.findIndex(h => h.id === id)
    if (idx >= 0) hosts.value[idx] = data
    return data
  }

  async function deleteHost(id) {
    await api.delete(`/api/hosts/${id}`)
    hosts.value = hosts.value.filter(h => h.id !== id)
  }

  return { hosts, loading, error, fetchHosts, createHost, updateHost, deleteHost }
})

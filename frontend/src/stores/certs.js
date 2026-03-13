import { defineStore } from 'pinia'
import { ref } from 'vue'
import api from '../api'

export const useCertsStore = defineStore('certs', () => {
  const certs = ref([])
  const loading = ref(false)
  const error = ref(null)

  async function fetchCerts() {
    loading.value = true
    error.value = null
    try {
      const { data } = await api.get('/api/certs')
      certs.value = data || []
    } catch (e) {
      error.value = e.response?.data?.error || e.message
    } finally {
      loading.value = false
    }
  }

  async function requestCert(payload) {
    const { data } = await api.post('/api/certs', payload)
    certs.value.push(data)
    return data
  }

  async function deleteCert(id) {
    await api.delete(`/api/certs/${id}`)
    certs.value = certs.value.filter(c => c.id !== id)
  }

  return { certs, loading, error, fetchCerts, requestCert, deleteCert }
})

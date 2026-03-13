import { defineStore } from 'pinia'
import { ref } from 'vue'
import api from '../api'

export const useUsersStore = defineStore('users', () => {
  const users = ref([])
  const loading = ref(false)
  const error = ref(null)

  async function fetchUsers() {
    loading.value = true
    error.value = null
    try {
      const { data } = await api.get('/api/users')
      users.value = data || []
    } catch (e) {
      error.value = e.response?.data?.error || e.message
    } finally {
      loading.value = false
    }
  }

  async function updateUser(id, payload) {
    const { data } = await api.patch(`/api/users/${id}`, payload)
    const idx = users.value.findIndex(u => u.id === id)
    if (idx >= 0) users.value[idx] = data
    return data
  }

  async function deleteUser(id) {
    await api.delete(`/api/users/${id}`)
    users.value = users.value.filter(u => u.id !== id)
  }

  return { users, loading, error, fetchUsers, updateUser, deleteUser }
})

import { defineStore } from 'pinia'
import { ref } from 'vue'
import api from '../api'

export const useAuthStore = defineStore('auth', () => {
  const user = ref(null)
  const loading = ref(false)

  async function fetchMe() {
    loading.value = true
    try {
      const { data } = await api.get('/api/me')
      user.value = data
    } finally {
      loading.value = false
    }
  }

  async function logout() {
    await api.post('/auth/logout')
    user.value = null
    window.location.href = '/login'
  }

  function loginWithGitHub() {
    window.location.href = '/auth/github'
  }

  return { user, loading, fetchMe, logout, loginWithGitHub }
})

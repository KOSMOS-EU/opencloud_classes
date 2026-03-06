import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import api from '@/api/client'

export const useAuthStore = defineStore('auth', () => {
  const token = ref<string | null>(localStorage.getItem('portal_token'))
  const studentId = ref<string | null>(localStorage.getItem('student_id'))
  const expiresAt = ref<number | null>(
    localStorage.getItem('expires_at')
      ? parseInt(localStorage.getItem('expires_at')!)
      : null
  )

  const isAuthenticated = computed(() => {
    if (!token.value) return false
    if (expiresAt.value && Date.now() / 1000 > expiresAt.value) {
      logout()
      return false
    }
    return true
  })

  async function login(id: string, password: string) {
    const response = await api.post('/portal/login', {
      student_id: id,
      password: password,
    })

    token.value = response.data.token
    studentId.value = id
    expiresAt.value = response.data.expires_at

    localStorage.setItem('portal_token', response.data.token)
    localStorage.setItem('student_id', id)
    localStorage.setItem('expires_at', response.data.expires_at.toString())
  }

  function logout() {
    token.value = null
    studentId.value = null
    expiresAt.value = null

    localStorage.removeItem('portal_token')
    localStorage.removeItem('student_id')
    localStorage.removeItem('expires_at')
  }

  return {
    token,
    studentId,
    expiresAt,
    isAuthenticated,
    login,
    logout,
  }
})

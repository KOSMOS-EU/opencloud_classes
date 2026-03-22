import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import axios from 'axios'

export interface Student {
  id: string
  has_password: boolean
  created_at: number
}

export interface Distribution {
  id: string
  title: string
  instructor_id: string
  share_count: number
  created_at: number
  screencast_room_code?: string
  screencast_active?: boolean
}

const adminApi = axios.create({
  baseURL: '',
  headers: {
    'Content-Type': 'application/json',
  },
})

export const useAdminStore = defineStore('admin', () => {
  const token = ref<string | null>(localStorage.getItem('admin_token'))
  const students = ref<Student[]>([])
  const distributions = ref<Distribution[]>([])
  const loading = ref(false)
  const error = ref<string | null>(null)

  const isAuthenticated = computed(() => !!token.value)

  function setAuthHeader() {
    if (token.value) {
      adminApi.defaults.headers.common['Authorization'] = `Bearer ${token.value}`
    }
  }

  async function login(adminToken: string): Promise<boolean> {
    token.value = adminToken
    setAuthHeader()

    try {
      // Validate token by fetching students
      await adminApi.get('/admin/students')
      localStorage.setItem('admin_token', adminToken)
      return true
    } catch (err: any) {
      token.value = null
      localStorage.removeItem('admin_token')
      throw new Error(err.response?.data?.error || 'Invalid admin token')
    }
  }

  function logout() {
    token.value = null
    students.value = []
    distributions.value = []
    localStorage.removeItem('admin_token')
    delete adminApi.defaults.headers.common['Authorization']
  }

  async function fetchStudents() {
    setAuthHeader()
    loading.value = true
    error.value = null

    try {
      const response = await adminApi.get('/admin/students')
      students.value = response.data || []
    } catch (err: any) {
      error.value = err.response?.data?.error || 'Failed to fetch students'
      if (err.response?.status === 401 || err.response?.status === 403) {
        logout()
      }
    } finally {
      loading.value = false
    }
  }

  async function fetchDistributions() {
    setAuthHeader()
    loading.value = true
    error.value = null

    try {
      const response = await adminApi.get('/admin/distributions')
      distributions.value = response.data || []
    } catch (err: any) {
      error.value = err.response?.data?.error || 'Failed to fetch distributions'
      if (err.response?.status === 401 || err.response?.status === 403) {
        logout()
      }
    } finally {
      loading.value = false
    }
  }

  async function setPassword(studentId: string, password: string): Promise<void> {
    setAuthHeader()

    try {
      await adminApi.post('/admin/set-password', {
        student_id: studentId,
        password: password,
      })
      // Refresh student list to update has_password status
      await fetchStudents()
    } catch (err: any) {
      throw new Error(err.response?.data?.error || 'Failed to set password')
    }
  }

  async function deleteStudent(studentId: string): Promise<void> {
    setAuthHeader()

    try {
      await adminApi.delete(`/admin/students/${encodeURIComponent(studentId)}`)
      // Refresh student list
      await fetchStudents()
    } catch (err: any) {
      throw new Error(err.response?.data?.error || 'Failed to delete student')
    }
  }

  // Initialize auth header if token exists
  if (token.value) {
    setAuthHeader()
  }

  return {
    token,
    students,
    distributions,
    loading,
    error,
    isAuthenticated,
    login,
    logout,
    fetchStudents,
    fetchDistributions,
    setPassword,
    deleteStudent,
  }
})

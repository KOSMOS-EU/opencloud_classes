<template>
  <div class="dashboard">
    <header>
      <h1>My Assignments</h1>
      <div class="user-info">
        <span>{{ auth.studentId }}</span>
        <button @click="handleLogout" class="logout-btn">Logout</button>
      </div>
    </header>

    <main>
      <div v-if="loading" class="loading">
        <p>Loading assignments...</p>
      </div>

      <div v-else-if="error" class="error-state">
        <p>{{ error }}</p>
        <button @click="loadAssignments">Try Again</button>
      </div>

      <div v-else-if="assignments.length === 0" class="empty-state">
        <p>No assignments available.</p>
        <p class="hint">Check back later for new assignments from your instructors.</p>
      </div>

      <div v-else class="assignment-grid">
        <AssignmentCard
          v-for="assignment in assignments"
          :key="assignment.id"
          :assignment="assignment"
        />
      </div>
    </main>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import AssignmentCard from '@/components/AssignmentCard.vue'
import api from '@/api/client'

interface Assignment {
  id: string
  title: string
  share_link: string
  created_at: string
  expires_at: string
  instructor_name?: string
}

const router = useRouter()
const auth = useAuthStore()

const assignments = ref<Assignment[]>([])
const loading = ref(true)
const error = ref('')

async function loadAssignments() {
  loading.value = true
  error.value = ''

  try {
    const response = await api.get('/portal/api/assignments')
    assignments.value = response.data || []
  } catch (err: any) {
    error.value = err.response?.data?.error || 'Failed to load assignments'
  } finally {
    loading.value = false
  }
}

function handleLogout() {
  auth.logout()
  router.push('/portal/login')
}

onMounted(() => {
  loadAssignments()
})
</script>

<style scoped>
.dashboard {
  min-height: 100vh;
  padding: 20px;
  max-width: 1200px;
  margin: 0 auto;
}

header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 32px;
  padding-bottom: 16px;
  border-bottom: 1px solid #eee;
}

h1 {
  color: #333;
  font-size: 28px;
}

.user-info {
  display: flex;
  align-items: center;
  gap: 16px;
}

.user-info span {
  color: #666;
  font-size: 14px;
}

.logout-btn {
  padding: 8px 16px;
  background-color: transparent;
  color: #666;
  border: 1px solid #ddd;
  border-radius: 4px;
  font-size: 14px;
  cursor: pointer;
  transition: all 0.2s;
}

.logout-btn:hover {
  background-color: #f5f5f5;
  color: #333;
}

.loading,
.error-state,
.empty-state {
  text-align: center;
  padding: 60px 20px;
  color: #666;
}

.error-state p {
  color: #dc3545;
  margin-bottom: 16px;
}

.error-state button {
  padding: 10px 20px;
  background-color: #007bff;
  color: white;
  border: none;
  border-radius: 4px;
  cursor: pointer;
}

.empty-state .hint {
  font-size: 14px;
  color: #999;
  margin-top: 8px;
}

.assignment-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 20px;
}
</style>

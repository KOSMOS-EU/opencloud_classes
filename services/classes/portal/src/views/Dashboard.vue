<template>
  <div class="dashboard">
    <header>
      <h1>Meine Aufgaben</h1>
      <div class="user-info">
        <span>{{ auth.studentId }}</span>
        <button @click="handleLogout" class="logout-btn">Abmelden</button>
      </div>
    </header>

    <main>
      <div v-if="loading" class="loading">
        <p>Aufgaben werden geladen...</p>
      </div>

      <div v-else-if="error" class="error-state">
        <p>{{ error }}</p>
        <button @click="loadAssignments">Erneut versuchen</button>
      </div>

      <div v-else-if="assignments.length === 0" class="empty-state">
        <p>Keine Aufgaben verfügbar.</p>
        <p class="hint">Schau später nochmal vorbei.</p>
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

interface QuizInfo {
  id: string
  title: string
  type: string
}

interface Assignment {
  id: string
  distribution_id: string
  title: string
  type?: string
  share_link: string
  webdav_link?: string
  created_at: string
  expires_at: string
  instructor_name?: string
  quizzes?: QuizInfo[]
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
    error.value = err.response?.data?.error || 'Aufgaben konnten nicht geladen werden'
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
  padding: var(--oc-space-lg);
  max-width: 1200px;
  margin: 0 auto;
}

header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: var(--oc-space-xl);
  padding-bottom: var(--oc-space-md);
  border-bottom: 1px solid var(--oc-role-outline-variant);
}

h1 {
  color: var(--oc-role-on-surface);
  font-size: 28px;
}

.user-info {
  display: flex;
  align-items: center;
  gap: var(--oc-space-md);
}

.user-info span {
  color: var(--oc-role-on-surface-variant);
  font-size: 14px;
}

.logout-btn {
  padding: var(--oc-space-sm) var(--oc-space-md);
  background-color: transparent;
  color: var(--oc-role-on-surface-variant);
  border: 1px solid var(--oc-role-outline-variant);
  border-radius: var(--oc-radius-sm);
  font-size: 14px;
  cursor: pointer;
  transition: all 0.2s;
}

.logout-btn:hover {
  background-color: var(--oc-role-surface-container);
  color: var(--oc-role-on-surface);
}

.loading,
.error-state,
.empty-state {
  text-align: center;
  padding: 60px var(--oc-space-lg);
  color: var(--oc-role-on-surface-variant);
}

.error-state p {
  color: var(--oc-role-error);
  margin-bottom: var(--oc-space-md);
}

.error-state button {
  padding: 10px 20px;
  background-color: var(--oc-role-primary);
  color: var(--oc-role-on-primary);
  border: none;
  border-radius: var(--oc-radius-sm);
  cursor: pointer;
}

.empty-state .hint {
  font-size: 14px;
  color: var(--oc-role-outline);
  margin-top: var(--oc-space-sm);
}

.assignment-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: var(--oc-space-lg);
}
</style>

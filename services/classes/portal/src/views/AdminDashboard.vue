<template>
  <div class="admin-dashboard">
    <header class="header">
      <h1>Admin Dashboard</h1>
      <button class="logout-btn" @click="handleLogout">Logout</button>
    </header>

    <div class="tabs">
      <button
        :class="['tab', { active: activeTab === 'students' }]"
        @click="activeTab = 'students'"
      >
        Students ({{ students.length }})
      </button>
      <button
        :class="['tab', { active: activeTab === 'distributions' }]"
        @click="activeTab = 'distributions'"
      >
        Distributions ({{ distributions.length }})
      </button>
      <button
        :class="['tab', { active: activeTab === 'progress' }]"
        @click="activeTab = 'progress'; loadProgress()"
      >
        Fortschritt
      </button>
    </div>

    <div v-if="loading" class="loading">Loading...</div>
    <div v-else-if="error" class="error">{{ error }}</div>

    <!-- Students Tab -->
    <div v-else-if="activeTab === 'students'" class="tab-content">
      <div v-if="students.length === 0" class="empty">
        No students registered yet.
      </div>
      <table v-else class="data-table">
        <thead>
          <tr>
            <th>Student ID</th>
            <th>Password Set</th>
            <th>Created</th>
            <th>Actions</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="student in students" :key="student.id">
            <td class="id-cell">{{ student.id }}</td>
            <td>
              <span :class="['badge', student.has_password ? 'badge-success' : 'badge-warning']">
                {{ student.has_password ? 'Yes' : 'No' }}
              </span>
            </td>
            <td>{{ formatDate(student.created_at) }}</td>
            <td class="actions-cell">
              <button class="action-btn" @click="openPasswordModal(student.id)">
                {{ student.has_password ? 'Reset Password' : 'Set Password' }}
              </button>
              <button class="action-btn delete-btn" @click="openDeleteModal(student.id)">
                Delete
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Distributions Tab -->
    <div v-else-if="activeTab === 'distributions'" class="tab-content">
      <div v-if="distributions.length === 0" class="empty">
        No distributions created yet.
      </div>
      <table v-else class="data-table">
        <thead>
          <tr>
            <th>Title</th>
            <th>Instructor</th>
            <th>Shares</th>
            <th>Created</th>
            <th>Aktionen</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="dist in distributions" :key="dist.id">
            <td>{{ dist.title || '(Untitled)' }}</td>
            <td>{{ dist.instructor_id }}</td>
            <td>{{ dist.share_count }}</td>
            <td>{{ formatDate(dist.created_at) }}</td>
            <td class="actions-cell">
              <button class="action-btn progress-btn" @click="viewDistributionProgress(dist.id)">
                Fortschritt
              </button>
              <a
                v-if="dist.screencast_room_code"
                :href="`/portal/screencast/${dist.screencast_room_code}/cast`"
                class="action-btn screen-btn"
                :class="{ 'live': dist.screencast_active }"
                target="_blank"
              >
                <span v-if="dist.screencast_active" class="live-indicator"></span>
                Screen
              </a>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Progress/Heatmap Tab -->
    <div v-else-if="activeTab === 'progress'" class="tab-content">
      <div class="progress-header">
        <select v-model="selectedDistribution" @change="loadProgress" class="distribution-filter">
          <option value="">Alle Verteilungen</option>
          <option v-for="dist in distributions" :key="dist.id" :value="dist.id">
            {{ dist.title || '(Untitled)' }}
          </option>
        </select>
        <button @click="exportProgress" class="export-btn" :disabled="!progressData">
          CSV Export
        </button>
      </div>

      <div v-if="progressLoading" class="loading">Fortschritt wird geladen...</div>
      <div v-else-if="progressError" class="error">{{ progressError }}</div>
      <div v-else-if="!progressData || progressData.students.length === 0" class="empty">
        Keine Fortschrittsdaten verfügbar.
      </div>

      <div v-else class="heatmap-container">
        <!-- Statistics Summary -->
        <div class="stats-summary">
          <div class="stat-card">
            <div class="stat-value">{{ completionRate }}%</div>
            <div class="stat-label">Abschlussrate</div>
          </div>
          <div class="stat-card">
            <div class="stat-value">{{ averageScore }}%</div>
            <div class="stat-label">Durchschnitt</div>
          </div>
          <div class="stat-card">
            <div class="stat-value">{{ passRate }}%</div>
            <div class="stat-label">Bestehensquote</div>
          </div>
        </div>

        <!-- Heatmap Table -->
        <div class="heatmap-scroll">
          <table class="heatmap-table">
            <thead>
              <tr>
                <th class="student-col">Schüler</th>
                <th v-for="quiz in progressData.quizzes" :key="quiz.id" class="quiz-col">
                  <div class="quiz-title">{{ quiz.title }}</div>
                  <div class="quiz-type">{{ quiz.type }}</div>
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(student, sIdx) in progressData.students" :key="student.id">
                <td class="student-cell">{{ student.id }}</td>
                <td
                  v-for="(quiz, qIdx) in progressData.quizzes"
                  :key="quiz.id"
                  :class="['heatmap-cell', getCellClass(progressData.matrix[sIdx][qIdx])]"
                  :title="getCellTooltip(progressData.matrix[sIdx][qIdx])"
                >
                  <span v-if="progressData.matrix[sIdx][qIdx].score !== null">
                    {{ Math.round((progressData.matrix[sIdx][qIdx].score || 0) * 100) }}%
                  </span>
                  <span v-else-if="progressData.matrix[sIdx][qIdx].status === 'not_started'">–</span>
                  <span v-else>...</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- Legend -->
        <div class="heatmap-legend">
          <div class="legend-item"><span class="legend-color not-started"></span> Nicht gestartet</div>
          <div class="legend-item"><span class="legend-color in-progress"></span> In Bearbeitung</div>
          <div class="legend-item"><span class="legend-color passed"></span> Bestanden</div>
          <div class="legend-item"><span class="legend-color failed"></span> Nicht bestanden</div>
        </div>
      </div>
    </div>

    <!-- Password Modal -->
    <div v-if="passwordModal.show" class="modal-overlay" @click.self="closePasswordModal">
      <div class="modal">
        <h2>Set Password</h2>
        <p>Setting password for: <strong>{{ passwordModal.studentId }}</strong></p>

        <form @submit.prevent="handleSetPassword">
          <div class="form-group">
            <label for="newPassword">New Password</label>
            <input
              id="newPassword"
              v-model="passwordModal.password"
              type="password"
              placeholder="Enter new password"
              required
              minlength="6"
            />
          </div>

          <div class="form-group">
            <label for="confirmPassword">Confirm Password</label>
            <input
              id="confirmPassword"
              v-model="passwordModal.confirm"
              type="password"
              placeholder="Confirm password"
              required
            />
          </div>

          <p v-if="passwordModal.error" class="error">{{ passwordModal.error }}</p>
          <p v-if="passwordModal.success" class="success">{{ passwordModal.success }}</p>

          <div class="modal-actions">
            <button type="button" class="cancel-btn" @click="closePasswordModal">Cancel</button>
            <button type="submit" :disabled="passwordModal.loading">
              {{ passwordModal.loading ? 'Saving...' : 'Save' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- Delete Confirmation Modal -->
    <div v-if="deleteModal.show" class="modal-overlay" @click.self="closeDeleteModal">
      <div class="modal">
        <h2>Delete Student</h2>
        <p>Are you sure you want to delete <strong>{{ deleteModal.studentId }}</strong>?</p>
        <p class="warning-text">This will also delete all their shares and cannot be undone.</p>

        <p v-if="deleteModal.error" class="error">{{ deleteModal.error }}</p>

        <div class="modal-actions">
          <button type="button" class="cancel-btn" @click="closeDeleteModal">Cancel</button>
          <button
            type="button"
            class="delete-confirm-btn"
            :disabled="deleteModal.loading"
            @click="handleDeleteStudent"
          >
            {{ deleteModal.loading ? 'Deleting...' : 'Delete' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, reactive, computed } from 'vue'
import { useRouter } from 'vue-router'
import { useAdminStore } from '@/stores/admin'
import { storeToRefs } from 'pinia'
import api from '@/api/client'

interface ProgressCell {
  status: string
  score: number | null
  attempt_count: number
}

interface ProgressMatrix {
  students: Array<{ id: string; total_quizzes: number; completed_count: number; passed_count: number; average_score: number | null }>
  quizzes: Array<{ id: string; title: string; type: string; distribution_id: string; distribution_title: string }>
  matrix: ProgressCell[][]
}

const router = useRouter()
const admin = useAdminStore()
const { students, distributions, loading, error } = storeToRefs(admin)

const activeTab = ref<'students' | 'distributions' | 'progress'>('students')
const selectedDistribution = ref('')
const progressData = ref<ProgressMatrix | null>(null)
const progressLoading = ref(false)
const progressError = ref('')
let progressRefreshInterval: ReturnType<typeof setInterval> | null = null

const passwordModal = reactive({
  show: false,
  studentId: '',
  password: '',
  confirm: '',
  loading: false,
  error: '',
  success: '',
})

const deleteModal = reactive({
  show: false,
  studentId: '',
  loading: false,
  error: '',
})

onMounted(async () => {
  // Use session-auth API for OIDC login
  try {
    const [studentsRes, distRes] = await Promise.all([
      api.get('/portal/admin/api/students'),
      api.get('/portal/admin/api/distributions')
    ])
    students.value = studentsRes.data || []
    distributions.value = distRes.data || []
  } catch (err: any) {
    error.value = err.response?.data?.error || 'Failed to load data'
  }
})

// Progress/Heatmap functions
async function loadProgress() {
  progressLoading.value = true
  progressError.value = ''

  try {
    const params = selectedDistribution.value ? { distribution_id: selectedDistribution.value } : {}
    const response = await api.get('/portal/admin/api/progress', { params })
    progressData.value = response.data

    // Start auto-refresh (every 30 seconds)
    if (progressRefreshInterval) {
      clearInterval(progressRefreshInterval)
    }
    progressRefreshInterval = setInterval(loadProgress, 30000)
  } catch (err: any) {
    progressError.value = err.response?.data?.error || 'Fortschrittsdaten konnten nicht geladen werden'
  } finally {
    progressLoading.value = false
  }
}

function getCellClass(cell: ProgressCell): string {
  return cell.status.replace('_', '-')
}

function getCellTooltip(cell: ProgressCell): string {
  let tooltip = `Status: ${cell.status}`
  if (cell.score !== null) {
    tooltip += `\nPunktzahl: ${Math.round(cell.score * 100)}%`
  }
  if (cell.attempt_count > 0) {
    tooltip += `\nVersuche: ${cell.attempt_count}`
  }
  return tooltip
}

async function exportProgress() {
  try {
    const params = selectedDistribution.value ? { distribution_id: selectedDistribution.value } : {}
    const response = await api.get('/portal/admin/api/progress/export', {
      params,
      responseType: 'blob'
    })

    const url = window.URL.createObjectURL(new Blob([response.data]))
    const link = document.createElement('a')
    link.href = url
    link.setAttribute('download', 'fortschritt.csv')
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
  } catch (err: any) {
    alert('Export fehlgeschlagen: ' + (err.response?.data?.error || err.message))
  }
}

// Computed statistics
const completionRate = computed(() => {
  if (!progressData.value || progressData.value.matrix.length === 0) return 0
  const total = progressData.value.matrix.flat().length
  if (total === 0) return 0
  const completed = progressData.value.matrix.flat().filter(c =>
    c.status === 'completed' || c.status === 'passed' || c.status === 'failed'
  ).length
  return Math.round((completed / total) * 100)
})

const averageScore = computed(() => {
  if (!progressData.value || progressData.value.matrix.length === 0) return 0
  const scores = progressData.value.matrix.flat().filter(c => c.score !== null).map(c => c.score as number)
  if (scores.length === 0) return 0
  return Math.round((scores.reduce((a, b) => a + b, 0) / scores.length) * 100)
})

const passRate = computed(() => {
  if (!progressData.value || progressData.value.matrix.length === 0) return 0
  const completed = progressData.value.matrix.flat().filter(c =>
    c.status === 'completed' || c.status === 'passed' || c.status === 'failed'
  )
  if (completed.length === 0) return 0
  const passed = completed.filter(c => c.status === 'passed').length
  return Math.round((passed / completed.length) * 100)
})

function formatDate(timestamp: number): string {
  return new Date(timestamp * 1000).toLocaleString('de-DE', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function handleLogout() {
  admin.logout()
  router.push('/portal/admin/login')
}

function viewDistributionProgress(distributionId: string) {
  selectedDistribution.value = distributionId
  activeTab.value = 'progress'
  loadProgress()
}

function openPasswordModal(studentId: string) {
  passwordModal.show = true
  passwordModal.studentId = studentId
  passwordModal.password = ''
  passwordModal.confirm = ''
  passwordModal.error = ''
  passwordModal.success = ''
}

function closePasswordModal() {
  passwordModal.show = false
}

async function handleSetPassword() {
  passwordModal.error = ''
  passwordModal.success = ''

  if (passwordModal.password !== passwordModal.confirm) {
    passwordModal.error = 'Passwords do not match'
    return
  }

  if (passwordModal.password.length < 6) {
    passwordModal.error = 'Password must be at least 6 characters'
    return
  }

  passwordModal.loading = true

  try {
    await admin.setPassword(passwordModal.studentId, passwordModal.password)
    passwordModal.success = 'Password updated successfully'
    setTimeout(() => {
      closePasswordModal()
    }, 1500)
  } catch (err: any) {
    passwordModal.error = err.message || 'Failed to set password'
  } finally {
    passwordModal.loading = false
  }
}

function openDeleteModal(studentId: string) {
  deleteModal.show = true
  deleteModal.studentId = studentId
  deleteModal.error = ''
}

function closeDeleteModal() {
  deleteModal.show = false
}

async function handleDeleteStudent() {
  deleteModal.error = ''
  deleteModal.loading = true

  try {
    await admin.deleteStudent(deleteModal.studentId)
    closeDeleteModal()
  } catch (err: any) {
    deleteModal.error = err.message || 'Failed to delete student'
  } finally {
    deleteModal.loading = false
  }
}
</script>

<style scoped>
.admin-dashboard {
  min-height: 100vh;
  background: var(--oc-role-surface-container-low);
}

.header {
  background: var(--oc-role-chrome);
  color: var(--oc-role-on-chrome);
  padding: var(--oc-space-lg) 40px;
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.header h1 {
  margin: 0;
  font-size: 24px;
}

.logout-btn {
  background: transparent;
  border: 1px solid var(--oc-role-on-chrome);
  color: var(--oc-role-on-chrome);
  padding: var(--oc-space-sm) var(--oc-space-md);
  border-radius: var(--oc-radius-sm);
  cursor: pointer;
  transition: all 0.2s;
}

.logout-btn:hover {
  background: var(--oc-role-on-chrome);
  color: var(--oc-role-chrome);
}

.tabs {
  display: flex;
  gap: 0;
  background: var(--oc-role-surface);
  border-bottom: 1px solid var(--oc-role-outline-variant);
  padding: 0 40px;
}

.tab {
  background: transparent;
  border: none;
  padding: var(--oc-space-md) var(--oc-space-lg);
  cursor: pointer;
  font-size: 16px;
  color: var(--oc-role-on-surface-variant);
  border-bottom: 2px solid transparent;
  transition: all 0.2s;
}

.tab:hover {
  color: var(--oc-role-primary);
}

.tab.active {
  color: var(--oc-role-primary);
  border-bottom-color: var(--oc-role-primary);
}

.tab-content {
  padding: 40px;
}

.loading,
.error,
.empty {
  text-align: center;
  padding: 40px;
  color: var(--oc-role-on-surface-variant);
}

.error {
  color: var(--oc-role-error);
}

.data-table {
  width: 100%;
  background: var(--oc-role-surface);
  border-radius: var(--oc-radius-md);
  border-collapse: collapse;
  box-shadow: var(--oc-shadow-md);
}

.data-table th,
.data-table td {
  padding: var(--oc-space-md);
  text-align: left;
  border-bottom: 1px solid var(--oc-role-surface-container);
}

.data-table th {
  background: var(--oc-role-surface-container-low);
  font-weight: 600;
  color: var(--oc-role-on-surface);
}

.data-table tr:last-child td {
  border-bottom: none;
}

.id-cell {
  font-family: monospace;
  font-size: 14px;
}

.badge {
  display: inline-block;
  padding: var(--oc-space-xs) 12px;
  border-radius: 12px;
  font-size: 12px;
  font-weight: 500;
}

.badge-success {
  background: var(--oc-color-success-bg);
  color: var(--oc-color-success-text);
}

.badge-warning {
  background: var(--oc-color-warning-bg);
  color: var(--oc-color-warning-text);
}

.actions-cell {
  display: flex;
  gap: var(--oc-space-sm);
}

.action-btn {
  background: var(--oc-role-primary);
  color: var(--oc-role-on-primary);
  border: none;
  padding: var(--oc-space-sm) var(--oc-space-md);
  border-radius: var(--oc-radius-sm);
  cursor: pointer;
  font-size: 14px;
  transition: background 0.2s;
}

.action-btn:hover {
  background: var(--oc-role-primary-hover);
}

.action-btn.delete-btn {
  background: var(--oc-role-error);
}

.action-btn.delete-btn:hover {
  background: var(--oc-role-error-hover);
}

.action-btn.progress-btn {
  background: #2196F3;
}

.action-btn.progress-btn:hover {
  background: #1976D2;
}

.action-btn.screen-btn {
  background: #E91E63;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  text-decoration: none;
}

.action-btn.screen-btn:hover {
  background: #C2185B;
}

.action-btn.screen-btn.live {
  animation: pulse 2s infinite;
}

.screen-btn .live-indicator {
  width: 8px;
  height: 8px;
  background: #fff;
  border-radius: 50%;
  animation: blink 1s infinite;
}

@keyframes pulse {
  0%, 100% {
    box-shadow: 0 0 0 0 rgba(233, 30, 99, 0.4);
  }
  50% {
    box-shadow: 0 0 0 8px rgba(233, 30, 99, 0);
  }
}

@keyframes blink {
  50% {
    opacity: 0.3;
  }
}

.warning-text {
  color: var(--oc-role-error);
  font-size: 14px;
}

.delete-confirm-btn {
  background: var(--oc-role-error);
  border: none;
  color: var(--oc-role-on-error);
}

.delete-confirm-btn:hover {
  background: var(--oc-role-error-hover);
}

/* Modal Styles */
.modal-overlay {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  background: rgba(0, 0, 0, 0.5);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
}

.modal {
  background: var(--oc-role-surface);
  border-radius: var(--oc-radius-md);
  padding: var(--oc-space-xl);
  width: 100%;
  max-width: 400px;
  box-shadow: 0 4px 20px rgba(0, 0, 0, 0.2);
}

.modal h2 {
  margin: 0 0 var(--oc-space-sm) 0;
  color: var(--oc-role-on-surface);
}

.modal p {
  color: var(--oc-role-on-surface-variant);
  margin-bottom: var(--oc-space-lg);
}

.form-group {
  margin-bottom: var(--oc-space-md);
}

.form-group label {
  display: block;
  font-size: 14px;
  font-weight: 500;
  margin-bottom: 6px;
  color: var(--oc-role-on-surface);
}

.form-group input {
  width: 100%;
  padding: 10px;
  border: 1px solid var(--oc-role-outline-variant);
  border-radius: var(--oc-radius-sm);
  font-size: 14px;
}

.form-group input:focus {
  outline: none;
  border-color: var(--oc-role-primary);
}

.modal .error {
  color: var(--oc-role-error);
  font-size: 14px;
  margin-bottom: var(--oc-space-md);
  padding: 0;
}

.modal .success {
  color: var(--oc-role-success);
  font-size: 14px;
  margin-bottom: var(--oc-space-md);
}

.modal-actions {
  display: flex;
  gap: 12px;
  justify-content: flex-end;
  margin-top: var(--oc-space-lg);
}

.modal-actions button {
  padding: 10px 20px;
  border-radius: var(--oc-radius-sm);
  font-size: 14px;
  cursor: pointer;
  transition: all 0.2s;
}

.cancel-btn {
  background: var(--oc-role-surface-container);
  border: 1px solid var(--oc-role-outline-variant);
  color: var(--oc-role-on-surface-variant);
}

.cancel-btn:hover {
  background: var(--oc-role-surface-container-low);
}

.modal-actions button:not(.cancel-btn) {
  background: var(--oc-role-primary);
  border: none;
  color: var(--oc-role-on-primary);
}

.modal-actions button:not(.cancel-btn):hover {
  background: var(--oc-role-primary-hover);
}

.modal-actions button:disabled {
  background: var(--oc-role-outline-variant);
  cursor: not-allowed;
}

/* Progress/Heatmap Styles */
.progress-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: var(--oc-space-lg);
}

.distribution-filter {
  padding: var(--oc-space-sm) var(--oc-space-md);
  border: 1px solid var(--oc-role-outline-variant);
  border-radius: var(--oc-radius-sm);
  font-size: 14px;
  min-width: 200px;
}

.export-btn {
  padding: var(--oc-space-sm) var(--oc-space-md);
  background: var(--oc-role-secondary);
  color: var(--oc-role-on-secondary);
  border: none;
  border-radius: var(--oc-radius-sm);
  cursor: pointer;
  font-size: 14px;
  transition: opacity 0.2s;
}

.export-btn:hover {
  opacity: 0.9;
}

.export-btn:disabled {
  background: var(--oc-role-outline-variant);
  cursor: not-allowed;
}

.stats-summary {
  display: flex;
  gap: var(--oc-space-lg);
  margin-bottom: var(--oc-space-xl);
}

.stat-card {
  background: var(--oc-role-surface);
  padding: var(--oc-space-lg);
  border-radius: var(--oc-radius-md);
  box-shadow: var(--oc-shadow-sm);
  text-align: center;
  min-width: 150px;
}

.stat-value {
  font-size: 32px;
  font-weight: 700;
  color: var(--oc-role-primary);
}

.stat-label {
  font-size: 14px;
  color: var(--oc-role-on-surface-variant);
  margin-top: var(--oc-space-xs);
}

.heatmap-container {
  background: var(--oc-role-surface);
  border-radius: var(--oc-radius-md);
  box-shadow: var(--oc-shadow-md);
  padding: var(--oc-space-lg);
}

.heatmap-scroll {
  overflow-x: auto;
  margin-bottom: var(--oc-space-lg);
}

.heatmap-table {
  width: 100%;
  border-collapse: collapse;
  min-width: 600px;
}

.heatmap-table th,
.heatmap-table td {
  padding: var(--oc-space-sm) var(--oc-space-md);
  border: 1px solid var(--oc-role-outline-variant);
  text-align: center;
}

.heatmap-table th {
  background: var(--oc-role-surface-container-low);
  font-weight: 600;
  font-size: 12px;
}

.student-col {
  text-align: left !important;
  min-width: 120px;
}

.student-cell {
  font-family: monospace;
  font-size: 13px;
  text-align: left !important;
}

.quiz-col {
  min-width: 100px;
  max-width: 150px;
}

.quiz-title {
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.quiz-type {
  font-size: 10px;
  color: var(--oc-role-on-surface-variant);
  text-transform: uppercase;
}

.heatmap-cell {
  font-weight: 500;
  font-size: 13px;
  cursor: help;
  transition: opacity 0.2s;
}

.heatmap-cell:hover {
  opacity: 0.8;
}

.heatmap-cell.not-started {
  background: #e0e0e0;
  color: #666;
}

.heatmap-cell.in-progress {
  background: #fff3cd;
  color: #856404;
}

.heatmap-cell.completed {
  background: #cce5ff;
  color: #004085;
}

.heatmap-cell.passed {
  background: #d4edda;
  color: #155724;
}

.heatmap-cell.failed {
  background: #f8d7da;
  color: #721c24;
}

.heatmap-legend {
  display: flex;
  gap: var(--oc-space-lg);
  justify-content: center;
  flex-wrap: wrap;
}

.legend-item {
  display: flex;
  align-items: center;
  gap: var(--oc-space-xs);
  font-size: 12px;
  color: var(--oc-role-on-surface-variant);
}

.legend-color {
  width: 16px;
  height: 16px;
  border-radius: 2px;
}

.legend-color.not-started {
  background: #e0e0e0;
}

.legend-color.in-progress {
  background: #fff3cd;
}

.legend-color.passed {
  background: #d4edda;
}

.legend-color.failed {
  background: #f8d7da;
}
</style>

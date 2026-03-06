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
            <td>
              <button class="action-btn" @click="openPasswordModal(student.id)">
                {{ student.has_password ? 'Reset Password' : 'Set Password' }}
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
          </tr>
        </thead>
        <tbody>
          <tr v-for="dist in distributions" :key="dist.id">
            <td>{{ dist.title || '(Untitled)' }}</td>
            <td>{{ dist.instructor_id }}</td>
            <td>{{ dist.share_count }}</td>
            <td>{{ formatDate(dist.created_at) }}</td>
          </tr>
        </tbody>
      </table>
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
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, reactive } from 'vue'
import { useRouter } from 'vue-router'
import { useAdminStore } from '@/stores/admin'
import { storeToRefs } from 'pinia'

const router = useRouter()
const admin = useAdminStore()
const { students, distributions, loading, error } = storeToRefs(admin)

const activeTab = ref<'students' | 'distributions'>('students')

const passwordModal = reactive({
  show: false,
  studentId: '',
  password: '',
  confirm: '',
  loading: false,
  error: '',
  success: '',
})

onMounted(async () => {
  await Promise.all([admin.fetchStudents(), admin.fetchDistributions()])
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
</script>

<style scoped>
.admin-dashboard {
  min-height: 100vh;
  background: #f5f5f5;
}

.header {
  background: #1a1a2e;
  color: white;
  padding: 20px 40px;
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
  border: 1px solid white;
  color: white;
  padding: 8px 16px;
  border-radius: 4px;
  cursor: pointer;
  transition: all 0.2s;
}

.logout-btn:hover {
  background: white;
  color: #1a1a2e;
}

.tabs {
  display: flex;
  gap: 0;
  background: white;
  border-bottom: 1px solid #ddd;
  padding: 0 40px;
}

.tab {
  background: transparent;
  border: none;
  padding: 16px 24px;
  cursor: pointer;
  font-size: 16px;
  color: #666;
  border-bottom: 2px solid transparent;
  transition: all 0.2s;
}

.tab:hover {
  color: #1a1a2e;
}

.tab.active {
  color: #1a1a2e;
  border-bottom-color: #1a1a2e;
}

.tab-content {
  padding: 40px;
}

.loading,
.error,
.empty {
  text-align: center;
  padding: 40px;
  color: #666;
}

.error {
  color: #dc3545;
}

.data-table {
  width: 100%;
  background: white;
  border-radius: 8px;
  border-collapse: collapse;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.1);
}

.data-table th,
.data-table td {
  padding: 16px;
  text-align: left;
  border-bottom: 1px solid #eee;
}

.data-table th {
  background: #f8f9fa;
  font-weight: 600;
  color: #333;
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
  padding: 4px 12px;
  border-radius: 12px;
  font-size: 12px;
  font-weight: 500;
}

.badge-success {
  background: #d4edda;
  color: #155724;
}

.badge-warning {
  background: #fff3cd;
  color: #856404;
}

.action-btn {
  background: #007bff;
  color: white;
  border: none;
  padding: 8px 16px;
  border-radius: 4px;
  cursor: pointer;
  font-size: 14px;
  transition: background 0.2s;
}

.action-btn:hover {
  background: #0056b3;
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
  background: white;
  border-radius: 8px;
  padding: 32px;
  width: 100%;
  max-width: 400px;
  box-shadow: 0 4px 20px rgba(0, 0, 0, 0.2);
}

.modal h2 {
  margin: 0 0 8px 0;
  color: #333;
}

.modal p {
  color: #666;
  margin-bottom: 24px;
}

.form-group {
  margin-bottom: 16px;
}

.form-group label {
  display: block;
  font-size: 14px;
  font-weight: 500;
  margin-bottom: 6px;
  color: #333;
}

.form-group input {
  width: 100%;
  padding: 10px;
  border: 1px solid #ddd;
  border-radius: 4px;
  font-size: 14px;
}

.form-group input:focus {
  outline: none;
  border-color: #007bff;
}

.modal .error {
  color: #dc3545;
  font-size: 14px;
  margin-bottom: 16px;
  padding: 0;
}

.modal .success {
  color: #28a745;
  font-size: 14px;
  margin-bottom: 16px;
}

.modal-actions {
  display: flex;
  gap: 12px;
  justify-content: flex-end;
  margin-top: 24px;
}

.modal-actions button {
  padding: 10px 20px;
  border-radius: 4px;
  font-size: 14px;
  cursor: pointer;
  transition: all 0.2s;
}

.cancel-btn {
  background: #f5f5f5;
  border: 1px solid #ddd;
  color: #666;
}

.cancel-btn:hover {
  background: #e5e5e5;
}

.modal-actions button:not(.cancel-btn) {
  background: #007bff;
  border: none;
  color: white;
}

.modal-actions button:not(.cancel-btn):hover {
  background: #0056b3;
}

.modal-actions button:disabled {
  background: #ccc;
  cursor: not-allowed;
}
</style>

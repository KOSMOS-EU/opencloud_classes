<template>
  <div class="login-container">
    <div class="login-box">
      <h1>Admin Portal</h1>
      <p class="subtitle">Enter your admin token to continue</p>

      <form @submit.prevent="handleLogin">
        <div class="form-group">
          <label for="token">Admin Token</label>
          <input
            id="token"
            v-model="adminToken"
            type="password"
            placeholder="Enter admin token"
            required
            :disabled="loading"
          />
        </div>

        <p v-if="error" class="error">{{ error }}</p>

        <button type="submit" :disabled="loading">
          <span v-if="loading">Validating...</span>
          <span v-else>Login</span>
        </button>
      </form>

      <div class="back-link">
        <router-link to="/portal/login">Back to Student Login</router-link>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAdminStore } from '@/stores/admin'

const router = useRouter()
const admin = useAdminStore()

const adminToken = ref('')
const loading = ref(false)
const error = ref('')

async function handleLogin() {
  loading.value = true
  error.value = ''

  try {
    await admin.login(adminToken.value)
    router.push('/portal/admin/dashboard')
  } catch (err: any) {
    error.value = err.message || 'Invalid token'
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.login-container {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  background: linear-gradient(135deg, #1a1a2e 0%, #16213e 100%);
}

.login-box {
  background: white;
  border-radius: 8px;
  box-shadow: 0 4px 20px rgba(0, 0, 0, 0.3);
  padding: 40px;
  width: 100%;
  max-width: 400px;
}

h1 {
  color: #1a1a2e;
  margin-bottom: 8px;
  text-align: center;
}

.subtitle {
  color: #666;
  text-align: center;
  margin-bottom: 32px;
}

.form-group {
  margin-bottom: 20px;
}

label {
  display: block;
  color: #333;
  font-size: 14px;
  font-weight: 500;
  margin-bottom: 6px;
}

input {
  width: 100%;
  padding: 12px;
  border: 1px solid #ddd;
  border-radius: 4px;
  font-size: 16px;
  font-family: monospace;
  transition: border-color 0.2s;
}

input:focus {
  outline: none;
  border-color: #1a1a2e;
}

input:disabled {
  background-color: #f5f5f5;
}

button {
  width: 100%;
  padding: 14px;
  background-color: #1a1a2e;
  color: white;
  border: none;
  border-radius: 4px;
  font-size: 16px;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 0.2s;
}

button:hover:not(:disabled) {
  background-color: #16213e;
}

button:disabled {
  background-color: #ccc;
  cursor: not-allowed;
}

.error {
  color: #dc3545;
  font-size: 14px;
  margin-bottom: 16px;
  text-align: center;
}

.back-link {
  margin-top: 24px;
  text-align: center;
}

.back-link a {
  color: #666;
  text-decoration: none;
  font-size: 14px;
}

.back-link a:hover {
  color: #1a1a2e;
  text-decoration: underline;
}
</style>

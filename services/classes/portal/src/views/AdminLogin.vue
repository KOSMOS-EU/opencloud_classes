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
  padding: var(--oc-space-lg);
  background: linear-gradient(135deg, var(--oc-role-chrome) 0%, #16213e 100%);
}

.login-box {
  background: var(--oc-role-surface);
  border-radius: var(--oc-radius-md);
  box-shadow: 0 4px 20px rgba(0, 0, 0, 0.3);
  padding: 40px;
  width: 100%;
  max-width: 400px;
}

h1 {
  color: var(--oc-role-chrome);
  margin-bottom: var(--oc-space-sm);
  text-align: center;
}

.subtitle {
  color: var(--oc-role-on-surface-variant);
  text-align: center;
  margin-bottom: var(--oc-space-xl);
}

.form-group {
  margin-bottom: var(--oc-space-lg);
}

label {
  display: block;
  color: var(--oc-role-on-surface);
  font-size: 14px;
  font-weight: 500;
  margin-bottom: 6px;
}

input {
  width: 100%;
  padding: 12px;
  border: 1px solid var(--oc-role-outline-variant);
  border-radius: var(--oc-radius-sm);
  font-size: 16px;
  font-family: monospace;
  transition: border-color 0.2s;
}

input:focus {
  outline: none;
  border-color: var(--oc-role-chrome);
}

input:disabled {
  background-color: var(--oc-role-surface-container);
}

button {
  width: 100%;
  padding: 14px;
  background-color: var(--oc-role-chrome);
  color: var(--oc-role-on-chrome);
  border: none;
  border-radius: var(--oc-radius-sm);
  font-size: 16px;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 0.2s;
}

button:hover:not(:disabled) {
  background-color: #16213e;
}

button:disabled {
  background-color: var(--oc-role-outline-variant);
  cursor: not-allowed;
}

.error {
  color: var(--oc-role-error);
  font-size: 14px;
  margin-bottom: var(--oc-space-md);
  text-align: center;
}

.back-link {
  margin-top: var(--oc-space-lg);
  text-align: center;
}

.back-link a {
  color: var(--oc-role-on-surface-variant);
  text-decoration: none;
  font-size: 14px;
}

.back-link a:hover {
  color: var(--oc-role-chrome);
  text-decoration: underline;
}
</style>

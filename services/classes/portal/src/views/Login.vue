<template>
  <div class="login-container">
    <div class="login-box">
      <h1>Schülerportal</h1>
      <p class="subtitle">Melde dich an, um deine Aufgaben zu sehen</p>

      <form @submit.prevent="handleLogin">
        <div class="form-group">
          <label for="studentId">Kennung</label>
          <input
            id="studentId"
            v-model="studentId"
            type="text"
            placeholder="z.B. max.mustermann"
            required
            :disabled="loading"
          />
        </div>

        <div class="form-group">
          <label for="password">Passwort</label>
          <input
            id="password"
            v-model="password"
            type="password"
            placeholder="Dein Passwort"
            required
            :disabled="loading"
          />
        </div>

        <p v-if="error" class="error">{{ error }}</p>

        <button type="submit" :disabled="loading">
          <span v-if="loading">Anmeldung...</span>
          <span v-else>Anmelden</span>
        </button>
      </form>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const auth = useAuthStore()

const studentId = ref('')
const password = ref('')
const loading = ref(false)
const error = ref('')

async function handleLogin() {
  loading.value = true
  error.value = ''

  try {
    await auth.login(studentId.value, password.value)
    router.push('/portal/dashboard')
  } catch (err: any) {
    error.value = err.response?.data?.error || 'Anmeldung fehlgeschlagen. Bitte versuche es erneut.'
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
}

.login-box {
  background: var(--oc-role-surface);
  border-radius: var(--oc-radius-md);
  box-shadow: var(--oc-shadow-md);
  padding: 40px;
  width: 100%;
  max-width: 400px;
}

h1 {
  color: var(--oc-role-on-surface);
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
  transition: border-color 0.2s;
}

input:focus {
  outline: none;
  border-color: var(--oc-role-primary);
}

input:disabled {
  background-color: var(--oc-role-surface-container);
}

button {
  width: 100%;
  padding: 14px;
  background-color: var(--oc-role-primary);
  color: var(--oc-role-on-primary);
  border: none;
  border-radius: var(--oc-radius-sm);
  font-size: 16px;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 0.2s;
}

button:hover:not(:disabled) {
  background-color: var(--oc-role-primary-hover);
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
</style>

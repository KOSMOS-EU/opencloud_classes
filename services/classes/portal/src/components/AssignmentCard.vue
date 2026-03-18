<template>
  <div class="assignment-card">
    <div class="card-header">
      <h3>{{ assignment.title || 'Aufgabe' }}</h3>
      <span v-if="isExpiringSoon" class="expiring-badge">Läuft bald ab</span>
    </div>

    <div class="card-body">
      <div class="info-row" v-if="assignment.instructor_name">
        <span class="label">Lehrer:</span>
        <span class="value">{{ assignment.instructor_name }}</span>
      </div>

      <div class="info-row">
        <span class="label">Erstellt:</span>
        <span class="value">{{ formatDate(assignment.created_at) }}</span>
      </div>

      <div class="info-row">
        <span class="label">Gültig bis:</span>
        <span class="value" :class="{ 'text-warning': isExpiringSoon }">
          {{ formatDate(assignment.expires_at) }}
        </span>
      </div>
    </div>

    <div class="card-footer">
      <div class="link-buttons">
        <a :href="assignment.share_link" target="_blank" class="open-btn web-btn">
          Web
        </a>
        <a v-if="assignment.webdav_link" :href="assignment.webdav_link" class="open-btn dav-btn">
          DAV
        </a>
      </div>

      <!-- Quiz Links -->
      <div v-if="assignment.quizzes && assignment.quizzes.length > 0" class="quiz-section">
        <div class="quiz-header">Quizzes</div>
        <div class="quiz-links">
          <a
            v-for="quiz in assignment.quizzes"
            :key="quiz.id"
            :href="`/portal/lti/launch/${quiz.id}`"
            class="quiz-btn"
          >
            <span class="quiz-icon">📝</span>
            {{ quiz.title }}
          </a>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

interface QuizInfo {
  id: string
  title: string
  type: string
}

interface Assignment {
  id: string
  title: string
  share_link: string
  webdav_link?: string
  created_at: string
  expires_at: string
  instructor_name?: string
  quizzes?: QuizInfo[]
}

const props = defineProps<{
  assignment: Assignment
}>()

const isExpiringSoon = computed(() => {
  const expiresAt = new Date(props.assignment.expires_at)
  const now = new Date()
  const hoursRemaining = (expiresAt.getTime() - now.getTime()) / (1000 * 60 * 60)
  return hoursRemaining < 6
})

function formatDate(dateStr: string): string {
  const date = new Date(dateStr)
  return date.toLocaleString('de-DE', {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}
</script>

<style scoped>
.assignment-card {
  background: var(--oc-role-surface);
  border-radius: var(--oc-radius-md);
  box-shadow: var(--oc-shadow-md);
  overflow: hidden;
  transition: box-shadow 0.2s;
}

.assignment-card:hover {
  box-shadow: var(--oc-shadow-lg);
}

.card-header {
  padding: var(--oc-space-md) var(--oc-space-lg);
  border-bottom: 1px solid var(--oc-role-surface-container);
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.card-header h3 {
  color: var(--oc-role-on-surface);
  font-size: 18px;
  font-weight: 600;
  margin: 0;
}

.expiring-badge {
  background-color: var(--oc-color-warning-bg);
  color: var(--oc-color-warning-text);
  padding: var(--oc-space-xs) var(--oc-space-sm);
  border-radius: var(--oc-radius-sm);
  font-size: 12px;
  font-weight: 500;
}

.card-body {
  padding: var(--oc-space-md) var(--oc-space-lg);
}

.info-row {
  display: flex;
  margin-bottom: var(--oc-space-sm);
}

.info-row:last-child {
  margin-bottom: 0;
}

.label {
  color: var(--oc-role-on-surface-variant);
  font-size: 14px;
  width: 80px;
  flex-shrink: 0;
}

.value {
  color: var(--oc-role-on-surface);
  font-size: 14px;
}

.text-warning {
  color: var(--oc-color-warning-text);
  font-weight: 500;
}

.card-footer {
  padding: var(--oc-space-md) var(--oc-space-lg);
  background-color: var(--oc-role-surface-container-low);
}

.link-buttons {
  display: flex;
  gap: var(--oc-space-sm);
}

.open-btn {
  flex: 1;
  text-align: center;
  padding: 12px;
  color: var(--oc-role-on-primary);
  text-decoration: none;
  border-radius: var(--oc-radius-sm);
  font-weight: 500;
  transition: background-color 0.2s;
}

.web-btn {
  background-color: var(--oc-role-primary);
}

.web-btn:hover {
  background-color: var(--oc-role-primary-hover);
}

.dav-btn {
  background-color: var(--oc-role-chrome);
}

.dav-btn:hover {
  opacity: 0.9;
}

.quiz-section {
  margin-top: var(--oc-space-md);
  padding-top: var(--oc-space-md);
  border-top: 1px solid var(--oc-role-outline-variant);
}

.quiz-header {
  font-size: 12px;
  font-weight: 600;
  color: var(--oc-role-on-surface-variant);
  text-transform: uppercase;
  letter-spacing: 0.5px;
  margin-bottom: var(--oc-space-sm);
}

.quiz-links {
  display: flex;
  flex-direction: column;
  gap: var(--oc-space-xs);
}

.quiz-btn {
  display: flex;
  align-items: center;
  gap: var(--oc-space-sm);
  padding: var(--oc-space-sm) var(--oc-space-md);
  background-color: var(--oc-role-secondary-container);
  color: var(--oc-role-on-secondary-container);
  text-decoration: none;
  border-radius: var(--oc-radius-sm);
  font-size: 14px;
  transition: background-color 0.2s;
}

.quiz-btn:hover {
  background-color: var(--oc-role-secondary);
  color: var(--oc-role-on-secondary);
}

.quiz-icon {
  font-size: 16px;
}
</style>

<template>
  <div class="assignment-card">
    <div class="card-header" :class="{ 'learn-header': isLearn }">
      <div class="title-row">
        <span v-if="isLearn" class="type-icon">📖</span>
        <span v-else class="type-icon">📁</span>
        <h3>{{ assignment.title || 'Aufgabe' }}</h3>
      </div>
      <span v-if="isLearn" class="type-badge learn-badge">Thema</span>
      <span v-else-if="isExpiringSoon" class="expiring-badge">Läuft bald ab</span>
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
        <template v-if="isLearn">
          <router-link :to="`/portal/thema/${assignment.distribution_id}`" class="open-btn thema-btn">
            Thema öffnen
          </router-link>
        </template>
        <template v-else>
          <a :href="assignment.share_link" target="_blank" class="open-btn web-btn">
            Web
          </a>
          <a v-if="assignment.webdav_link" :href="assignment.webdav_link" class="open-btn dav-btn">
            DAV
          </a>
          <a
            v-for="quiz in (assignment.quizzes || [])"
            :key="quiz.id"
            :href="`/portal/quiz/v2/${quiz.id}?token=${quiz.launch_token || ''}`"
            class="open-btn quiz-btn"
          >
            Quiz
          </a>
          <a
            v-if="assignment.screencast_room_code"
            :href="`/portal/screencast/${assignment.screencast_room_code}`"
            class="open-btn screen-btn"
            :class="{ 'live': assignment.screencast_active }"
          >
            <span v-if="assignment.screencast_active" class="live-indicator"></span>
            Screen
          </a>
        </template>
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
  launch_token?: string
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
  screencast_room_code?: string
  screencast_active?: boolean
}

const props = defineProps<{
  assignment: Assignment
}>()

const isLearn = computed(() => props.assignment.type === 'learn')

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

.title-row {
  display: flex;
  align-items: center;
  gap: var(--oc-space-sm);
}

.type-icon {
  font-size: 20px;
}

.card-header h3 {
  color: var(--oc-role-on-surface);
  font-size: 18px;
  font-weight: 600;
  margin: 0;
}

.learn-header {
  border-bottom-color: #2E7D32;
}

.type-badge {
  padding: var(--oc-space-xs) var(--oc-space-sm);
  border-radius: var(--oc-radius-sm);
  font-size: 12px;
  font-weight: 500;
}

.learn-badge {
  background-color: #E8F5E9;
  color: #2E7D32;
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

.thema-btn {
  background-color: #2E7D32;
  text-decoration: none;
}

.thema-btn:hover {
  background-color: #1B5E20;
}

.quiz-btn {
  background-color: #8E24AA;
}

.quiz-btn:hover {
  background-color: #7B1FA2;
}

.screen-btn {
  background-color: #E91E63;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
}

.screen-btn:hover {
  background-color: #C2185B;
}

.screen-btn.live {
  animation: pulse 2s infinite;
}

.live-indicator {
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
</style>

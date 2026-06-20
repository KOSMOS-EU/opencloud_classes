<template>
  <div class="thema-view">
    <header>
      <button @click="router.push('/portal/dashboard')" class="back-btn">&larr; Zurück</button>
      <h1>{{ content?.title || 'Thema' }}</h1>
      <div class="rating-buttons" v-if="content">
        <button
          class="rate-btn"
          :class="{ active: status?.rating === 1 }"
          @click="rate(1)"
          title="Gefällt mir"
        >👍</button>
        <button
          class="rate-btn"
          :class="{ active: status?.rating === -1 }"
          @click="rate(-1)"
          title="Gefällt mir nicht"
        >👎</button>
      </div>
    </header>

    <div v-if="loading" class="loading">Thema wird geladen...</div>
    <div v-else-if="error" class="error-state">
      <p>{{ error }}</p>
      <button @click="load">Erneut versuchen</button>
    </div>

    <template v-else-if="content">
      <!-- seite.md description -->
      <section v-if="content.description" class="description-section">
        <div class="markdown-content" v-html="renderedDescription"></div>
      </section>

      <!-- Tasks -->
      <section class="tasks-section">
        <h2>Aufgaben</h2>
        <div v-if="content.tasks.length === 0" class="empty-tasks">
          Keine Aufgaben in diesem Thema.
        </div>
        <div v-else class="task-list">
          <div
            v-for="task in content.tasks"
            :key="task.filename"
            class="task-card"
            :class="taskCardClass(task)"
          >
            <div class="task-header">
              <button
                class="check-btn"
                :class="{ checked: isCompleted(task), confirmed: isConfirmed(task) }"
                @click="toggleComplete(task)"
                :disabled="isConfirmed(task)"
              >
                <span v-if="isConfirmed(task)">✅</span>
                <span v-else-if="isCompleted(task)">☑️</span>
                <span v-else>⬜</span>
              </button>
              <div class="task-title-area">
                <h3>{{ task.title }}</h3>
                <div class="task-meta">
                  <span v-if="task.type" class="task-type">{{ taskTypeLabel(task.type) }}</span>
                  <span v-if="task.duration" class="task-duration">{{ task.duration }}</span>
                  <span v-if="task.socialForm" class="task-social">{{ task.socialForm }}</span>
                </div>
              </div>
            </div>

            <div v-if="task.description" class="task-description markdown-content" v-html="renderMarkdown(task.description)"></div>

            <div v-if="task.attachments && task.attachments.length > 0" class="task-attachments">
              <span class="attachment-label">Anhänge:</span>
              <span v-for="att in task.attachments" :key="att" class="attachment-name">{{ att }}</span>
            </div>

            <div v-if="task.requiresConfirmation" class="confirmation-hint">
              <template v-if="isConfirmed(task)">
                Bestätigt von {{ getConfirmedBy(task) }}
              </template>
              <template v-else-if="isCompleted(task)">
                Warte auf Lehrkraft-Bestätigung...
              </template>
              <template v-else>
                Erfordert Lehrkraft-Bestätigung
              </template>
            </div>
          </div>
        </div>
      </section>

      <!-- Progress summary -->
      <section class="progress-section" v-if="content.tasks.length > 0">
        <div class="progress-bar">
          <div class="progress-fill" :style="{ width: progressPercent + '%' }"></div>
        </div>
        <span class="progress-text">{{ completedCount }} / {{ content.tasks.length }} erledigt</span>
      </section>
    </template>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { marked } from 'marked'
import api from '@/api/client'

interface ThemaTask {
  filename: string
  title: string
  type: string
  description: string
  duration?: string
  socialForm?: string
  submission?: string
  requiresConfirmation?: boolean
  attachments?: string[]
}

interface ThemaContent {
  title: string
  description: string
  tasks: ThemaTask[]
}

interface TaskStatus {
  completed: boolean
  confirmedBy?: string
}

interface ThemaStatus {
  tasks: Record<string, TaskStatus>
  rating: number | null
}

const route = useRoute()
const router = useRouter()
const distributionId = computed(() => route.params.distributionId as string)

const content = ref<ThemaContent | null>(null)
const status = ref<ThemaStatus | null>(null)
const loading = ref(true)
const error = ref('')

function renderMarkdown(md: string): string {
  return marked.parse(md, { async: false }) as string
}

const renderedDescription = computed(() => {
  if (!content.value?.description) return ''
  // Strip YAML frontmatter
  let md = content.value.description
  if (md.startsWith('---')) {
    const end = md.indexOf('---', 3)
    if (end > 0) md = md.substring(end + 3).trim()
  }
  return renderMarkdown(md)
})

function isCompleted(task: ThemaTask): boolean {
  return status.value?.tasks?.[task.filename]?.completed || false
}

function isConfirmed(task: ThemaTask): boolean {
  return !!status.value?.tasks?.[task.filename]?.confirmedBy
}

function getConfirmedBy(task: ThemaTask): string {
  return status.value?.tasks?.[task.filename]?.confirmedBy || ''
}

function taskCardClass(task: ThemaTask) {
  if (isConfirmed(task)) return 'task-confirmed'
  if (isCompleted(task)) return 'task-completed'
  return ''
}

const completedCount = computed(() => {
  if (!content.value || !status.value) return 0
  return content.value.tasks.filter(t => isCompleted(t)).length
})

const progressPercent = computed(() => {
  if (!content.value || content.value.tasks.length === 0) return 0
  return Math.round((completedCount.value / content.value.tasks.length) * 100)
})

function taskTypeLabel(type: string): string {
  const labels: Record<string, string> = {
    video: 'Video',
    arbeitsblatt: 'Arbeitsblatt',
    weblink: 'Weblink',
    learningapp: 'LearningApp',
    selbsttest: 'Selbsttest',
    kreativ: 'Kreativ',
    lesen: 'Lesen',
    schreiben: 'Schreiben',
    recherche: 'Recherche',
    diskussion: 'Diskussion',
    experiment: 'Experiment',
  }
  return labels[type] || type
}

async function toggleComplete(task: ThemaTask) {
  if (isConfirmed(task)) return
  const newState = !isCompleted(task)
  try {
    await api.post(`/portal/api/thema/${distributionId.value}/task/${task.filename}/complete`, {
      completed: newState
    })
    if (!status.value) status.value = { tasks: {}, rating: null }
    if (!status.value.tasks) status.value.tasks = {}
    status.value.tasks[task.filename] = {
      ...status.value.tasks[task.filename],
      completed: newState
    }
  } catch (e: any) {
    console.error('Failed to update task:', e)
  }
}

async function rate(rating: number) {
  // Toggle off if clicking same rating
  const newRating = status.value?.rating === rating ? 0 : rating
  if (newRating === 0) return // Can't unrate (only switch)
  try {
    await api.post(`/portal/api/thema/${distributionId.value}/rate`, { rating })
    if (!status.value) status.value = { tasks: {}, rating: null }
    status.value.rating = rating
  } catch (e: any) {
    console.error('Failed to rate:', e)
  }
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [contentRes, statusRes] = await Promise.all([
      api.get(`/portal/api/thema/${distributionId.value}`),
      api.get(`/portal/api/thema/${distributionId.value}/status`)
    ])
    content.value = contentRes.data
    status.value = statusRes.data
  } catch (e: any) {
    error.value = e.response?.data?.error || 'Thema konnte nicht geladen werden'
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.thema-view {
  max-width: 800px;
  margin: 0 auto;
  padding: var(--oc-space-lg);
  min-height: 100vh;
}

header {
  display: flex;
  align-items: center;
  gap: var(--oc-space-md);
  margin-bottom: var(--oc-space-xl);
  padding-bottom: var(--oc-space-md);
  border-bottom: 1px solid var(--oc-role-outline-variant);
}

header h1 {
  flex: 1;
  font-size: 24px;
  color: var(--oc-role-on-surface);
}

.back-btn {
  padding: var(--oc-space-sm) var(--oc-space-md);
  background: transparent;
  border: 1px solid var(--oc-role-outline-variant);
  border-radius: var(--oc-radius-sm);
  cursor: pointer;
  color: var(--oc-role-on-surface-variant);
  font-size: 14px;
}

.back-btn:hover {
  background: var(--oc-role-surface-container);
}

.rating-buttons {
  display: flex;
  gap: 4px;
}

.rate-btn {
  font-size: 24px;
  background: transparent;
  border: 2px solid transparent;
  border-radius: var(--oc-radius-sm);
  cursor: pointer;
  padding: 4px 8px;
  opacity: 0.5;
  transition: all 0.2s;
}

.rate-btn:hover {
  opacity: 0.8;
}

.rate-btn.active {
  opacity: 1;
  border-color: var(--oc-role-primary);
  background: var(--oc-role-surface-container);
}

.loading, .error-state {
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
  background: var(--oc-role-primary);
  color: var(--oc-role-on-primary);
  border: none;
  border-radius: var(--oc-radius-sm);
  cursor: pointer;
}

/* Description */
.description-section {
  background: var(--oc-role-surface);
  border-radius: var(--oc-radius-md);
  padding: var(--oc-space-lg);
  margin-bottom: var(--oc-space-xl);
  box-shadow: var(--oc-shadow-sm);
}

.markdown-content :deep(h1),
.markdown-content :deep(h2),
.markdown-content :deep(h3) {
  margin-top: var(--oc-space-md);
  margin-bottom: var(--oc-space-sm);
  color: var(--oc-role-on-surface);
}

.markdown-content :deep(p) {
  margin-bottom: var(--oc-space-sm);
  line-height: 1.6;
}

.markdown-content :deep(ul),
.markdown-content :deep(ol) {
  margin-left: var(--oc-space-lg);
  margin-bottom: var(--oc-space-sm);
}

.markdown-content :deep(a) {
  color: var(--oc-role-primary);
}

/* Tasks */
.tasks-section {
  margin-bottom: var(--oc-space-xl);
}

.tasks-section h2 {
  font-size: 20px;
  margin-bottom: var(--oc-space-md);
  color: var(--oc-role-on-surface);
}

.empty-tasks {
  color: var(--oc-role-on-surface-variant);
  padding: var(--oc-space-lg);
  text-align: center;
}

.task-list {
  display: flex;
  flex-direction: column;
  gap: var(--oc-space-md);
}

.task-card {
  background: var(--oc-role-surface);
  border-radius: var(--oc-radius-md);
  padding: var(--oc-space-md) var(--oc-space-lg);
  box-shadow: var(--oc-shadow-sm);
  border-left: 4px solid var(--oc-role-outline-variant);
  transition: border-color 0.2s;
}

.task-card.task-completed {
  border-left-color: #FFA726;
}

.task-card.task-confirmed {
  border-left-color: #2E7D32;
}

.task-header {
  display: flex;
  align-items: flex-start;
  gap: var(--oc-space-md);
}

.check-btn {
  background: transparent;
  border: none;
  font-size: 22px;
  cursor: pointer;
  padding: 2px;
  flex-shrink: 0;
  line-height: 1;
}

.check-btn:disabled {
  cursor: default;
}

.task-title-area {
  flex: 1;
}

.task-title-area h3 {
  font-size: 16px;
  font-weight: 600;
  color: var(--oc-role-on-surface);
  margin: 0 0 4px;
}

.task-meta {
  display: flex;
  gap: var(--oc-space-sm);
  flex-wrap: wrap;
}

.task-type, .task-duration, .task-social {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 10px;
  background: var(--oc-role-surface-container);
  color: var(--oc-role-on-surface-variant);
}

.task-description {
  margin-top: var(--oc-space-sm);
  padding-left: 38px;
  font-size: 14px;
  color: var(--oc-role-on-surface-variant);
  line-height: 1.5;
}

.task-attachments {
  margin-top: var(--oc-space-sm);
  padding-left: 38px;
  display: flex;
  gap: var(--oc-space-sm);
  flex-wrap: wrap;
  align-items: center;
}

.attachment-label {
  font-size: 12px;
  color: var(--oc-role-on-surface-variant);
}

.attachment-name {
  font-size: 12px;
  padding: 2px 8px;
  background: var(--oc-role-surface-container);
  border-radius: 4px;
  color: var(--oc-role-on-surface-variant);
}

.confirmation-hint {
  margin-top: var(--oc-space-sm);
  padding-left: 38px;
  font-size: 13px;
  color: #F57C00;
  font-style: italic;
}

.task-confirmed .confirmation-hint {
  color: #2E7D32;
  font-style: normal;
}

/* Progress */
.progress-section {
  display: flex;
  align-items: center;
  gap: var(--oc-space-md);
  padding: var(--oc-space-md) 0;
}

.progress-bar {
  flex: 1;
  height: 8px;
  background: var(--oc-role-surface-container);
  border-radius: 4px;
  overflow: hidden;
}

.progress-fill {
  height: 100%;
  background: #2E7D32;
  border-radius: 4px;
  transition: width 0.3s;
}

.progress-text {
  font-size: 14px;
  color: var(--oc-role-on-surface-variant);
  white-space: nowrap;
}
</style>

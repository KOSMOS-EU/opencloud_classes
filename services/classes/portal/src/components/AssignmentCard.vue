<template>
  <div class="assignment-card">
    <div class="card-header">
      <h3>{{ assignment.title || 'Assignment' }}</h3>
      <span v-if="isExpiringSoon" class="expiring-badge">Expiring Soon</span>
    </div>

    <div class="card-body">
      <div class="info-row" v-if="assignment.instructor_name">
        <span class="label">Instructor:</span>
        <span class="value">{{ assignment.instructor_name }}</span>
      </div>

      <div class="info-row">
        <span class="label">Created:</span>
        <span class="value">{{ formatDate(assignment.created_at) }}</span>
      </div>

      <div class="info-row">
        <span class="label">Expires:</span>
        <span class="value" :class="{ 'text-warning': isExpiringSoon }">
          {{ formatDate(assignment.expires_at) }}
        </span>
      </div>
    </div>

    <div class="card-footer">
      <a :href="assignment.share_link" target="_blank" class="open-btn">
        Open Assignment
      </a>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

interface Assignment {
  id: string
  title: string
  share_link: string
  created_at: string
  expires_at: string
  instructor_name?: string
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
  return date.toLocaleString('en-US', {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  })
}
</script>

<style scoped>
.assignment-card {
  background: white;
  border-radius: 8px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
  overflow: hidden;
  transition: box-shadow 0.2s;
}

.assignment-card:hover {
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.12);
}

.card-header {
  padding: 16px 20px;
  border-bottom: 1px solid #f0f0f0;
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.card-header h3 {
  color: #333;
  font-size: 18px;
  font-weight: 600;
  margin: 0;
}

.expiring-badge {
  background-color: #fff3cd;
  color: #856404;
  padding: 4px 8px;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 500;
}

.card-body {
  padding: 16px 20px;
}

.info-row {
  display: flex;
  margin-bottom: 8px;
}

.info-row:last-child {
  margin-bottom: 0;
}

.label {
  color: #666;
  font-size: 14px;
  width: 80px;
  flex-shrink: 0;
}

.value {
  color: #333;
  font-size: 14px;
}

.text-warning {
  color: #856404;
  font-weight: 500;
}

.card-footer {
  padding: 16px 20px;
  background-color: #f9f9f9;
}

.open-btn {
  display: block;
  text-align: center;
  padding: 12px;
  background-color: #007bff;
  color: white;
  text-decoration: none;
  border-radius: 4px;
  font-weight: 500;
  transition: background-color 0.2s;
}

.open-btn:hover {
  background-color: #0056b3;
}
</style>

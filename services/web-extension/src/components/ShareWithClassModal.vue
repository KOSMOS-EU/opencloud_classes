<template>
  <div class="share-with-class-modal">
    <!-- Preview Info -->
    <div class="preview-section">
      <div class="info-row">
        <span class="label">Class file:</span>
        <span class="value">{{ preview.class_file }}</span>
      </div>
      <div class="info-row">
        <span class="label">Students:</span>
        <span class="value">{{ preview.student_count }}</span>
        <button
          type="button"
          class="toggle-list-btn"
          @click="toggleStudents"
        >
          {{ showStudents ? 'Hide' : 'Show' }}
        </button>
      </div>

      <!-- Student list (collapsible) -->
      <div v-if="showStudents" class="student-list">
        <div v-for="student in preview.students" :key="student" class="student-item">
          {{ student }}
        </div>
      </div>
    </div>

    <!-- Form -->
    <form @submit.prevent="handleSubmit" class="share-form">
      <div class="form-group">
        <label for="taskName">Task name</label>
        <input
          id="taskName"
          v-model="taskName"
          type="text"
          placeholder="Enter task name"
          required
        />
      </div>

      <div class="form-group">
        <label for="expiration">Valid for</label>
        <select id="expiration" v-model="expirationHours">
          <option :value="24">1 day</option>
          <option :value="72">3 days</option>
          <option :value="168">1 week</option>
          <option :value="336">2 weeks</option>
          <option :value="720">1 month</option>
        </select>
      </div>

      <div class="form-actions">
        <button type="button" class="cancel-btn" @click="handleCancel">
          Cancel
        </button>
        <button type="submit" class="confirm-btn" :disabled="loading">
          {{ loading ? 'Creating...' : 'Create Shares' }}
        </button>
      </div>
    </form>
  </div>
</template>

<script lang="ts">
import { defineComponent, ref, PropType } from 'vue'
import { useModals } from '@opencloud-eu/web-pkg'
import { storeToRefs } from 'pinia'

interface PreviewResponse {
  class_file: string
  students: string[]
  student_count: number
  suggested_task_name: string
}

export default defineComponent({
  name: 'ShareWithClassModal',
  props: {
    preview: {
      type: Object as PropType<PreviewResponse>,
      required: true
    },
    resourcePath: {
      type: String,
      required: true
    },
    onConfirm: {
      type: Function as PropType<(title: string, expirationHours: number) => Promise<void>>,
      required: true
    }
  },
  setup(props) {
    const modals = useModals()
    const { activeModal } = storeToRefs(modals)
    const { removeModal } = modals

    const showStudents = ref(false)
    const taskName = ref(props.preview.suggested_task_name)
    const expirationHours = ref(72)
    const loading = ref(false)

    const toggleStudents = () => {
      showStudents.value = !showStudents.value
    }

    const handleCancel = () => {
      if (activeModal.value) {
        removeModal(activeModal.value.id)
      }
    }

    const handleSubmit = async () => {
      loading.value = true
      try {
        await props.onConfirm(taskName.value, expirationHours.value)
        handleCancel()
      } finally {
        loading.value = false
      }
    }

    return {
      showStudents,
      taskName,
      expirationHours,
      loading,
      toggleStudents,
      handleCancel,
      handleSubmit
    }
  }
})
</script>

<style scoped>
.share-with-class-modal {
  padding: 16px 0;
}

.preview-section {
  background: #f5f5f5;
  border-radius: 8px;
  padding: 16px;
  margin-bottom: 24px;
}

.info-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}

.info-row:last-child {
  margin-bottom: 0;
}

.label {
  font-weight: 500;
  color: #666;
}

.value {
  font-weight: 600;
}

.toggle-list-btn {
  margin-left: auto;
  background: transparent;
  border: 1px solid #ddd;
  padding: 4px 12px;
  border-radius: 4px;
  cursor: pointer;
  font-size: 12px;
}

.toggle-list-btn:hover {
  background: #eee;
}

.student-list {
  margin-top: 12px;
  max-height: 150px;
  overflow-y: auto;
  border: 1px solid #ddd;
  border-radius: 4px;
  background: white;
}

.student-item {
  padding: 8px 12px;
  font-family: monospace;
  font-size: 13px;
  border-bottom: 1px solid #eee;
}

.student-item:last-child {
  border-bottom: none;
}

.share-form {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.form-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.form-group label {
  font-weight: 500;
  font-size: 14px;
}

.form-group input,
.form-group select {
  padding: 10px 12px;
  border: 1px solid #ddd;
  border-radius: 4px;
  font-size: 14px;
}

.form-group input:focus,
.form-group select:focus {
  outline: none;
  border-color: #007bff;
}

.form-actions {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
  margin-top: 8px;
}

.cancel-btn,
.confirm-btn {
  padding: 10px 20px;
  border-radius: 4px;
  font-size: 14px;
  cursor: pointer;
  transition: all 0.2s;
}

.cancel-btn {
  background: transparent;
  border: 1px solid #ddd;
  color: #333;
}

.cancel-btn:hover {
  background: #f5f5f5;
}

.confirm-btn {
  background: #007bff;
  border: none;
  color: white;
}

.confirm-btn:hover:not(:disabled) {
  background: #0056b3;
}

.confirm-btn:disabled {
  background: #ccc;
  cursor: not-allowed;
}
</style>

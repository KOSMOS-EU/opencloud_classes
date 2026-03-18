<template>
  <div class="share-with-class-modal">
    <!-- Preview Info -->
    <div class="preview-section">
      <div class="info-row">
        <span class="label">Klassenliste:</span>
        <span class="value">{{ preview.class_file }}</span>
      </div>
      <div class="info-row">
        <span class="label">Schüler:</span>
        <span class="value">{{ preview.student_count }}</span>
        <button
          type="button"
          class="toggle-list-btn"
          @click="toggleStudents"
        >
          {{ showStudents ? 'Ausblenden' : 'Anzeigen' }}
        </button>
      </div>

      <!-- Student list (collapsible) -->
      <div v-if="showStudents" class="student-list">
        <div v-for="student in preview.students" :key="student" class="student-item">
          {{ student }}
        </div>
      </div>

      <!-- Quiz files detected -->
      <div v-if="preview.quizzes && preview.quizzes.length > 0" class="info-row quiz-row">
        <span class="label">Quizzes:</span>
        <span class="value">{{ preview.quizzes.length }}</span>
      </div>
      <div v-if="preview.quizzes && preview.quizzes.length > 0" class="quiz-list">
        <div v-for="quiz in preview.quizzes" :key="quiz.file" class="quiz-item">
          <span class="quiz-icon">📝</span>
          <span class="quiz-title">{{ quiz.title }}</span>
          <span class="quiz-type">{{ quiz.type }}</span>
        </div>
      </div>
    </div>

    <!-- Form fields only - buttons handled by modal -->
    <div class="share-form">
      <div class="form-group">
        <label for="taskName">Aufgabenname</label>
        <input
          id="taskName"
          v-model="formState.taskName"
          type="text"
          placeholder="Name der Aufgabe"
        />
      </div>

      <div class="form-group">
        <label for="expiration">Gültig für</label>
        <select id="expiration" v-model="formState.expirationHours">
          <option :value="1">1 Stunde</option>
          <option :value="2">2 Stunden</option>
          <option :value="3">3 Stunden</option>
          <option :value="5">5 Stunden</option>
          <option :value="24">1 Tag</option>
          <option :value="72">3 Tage</option>
          <option :value="168">1 Woche</option>
          <option :value="336">2 Wochen</option>
          <option :value="720">1 Monat</option>
        </select>
      </div>
    </div>
  </div>
</template>

<script lang="ts">
import { defineComponent, ref, PropType, watch } from 'vue'

interface QuizInfo {
  file: string
  type: string
  title: string
  passing_score?: number
}

interface PreviewResponse {
  class_file: string
  students: string[]
  student_count: number
  suggested_task_name: string
  quizzes?: QuizInfo[]
}

interface FormState {
  taskName: string
  expirationHours: number
}

export default defineComponent({
  name: 'ShareWithClassModal',
  props: {
    preview: {
      type: Object as PropType<PreviewResponse>,
      required: true
    },
    formState: {
      type: Object as PropType<FormState>,
      required: true
    }
  },
  setup(props) {
    const showStudents = ref(false)

    const toggleStudents = () => {
      showStudents.value = !showStudents.value
    }

    return {
      showStudents,
      toggleStudents
    }
  }
})
</script>

<style scoped>
.share-with-class-modal {
  padding: 8px 0;
}

.preview-section {
  border-radius: 8px;
  padding: 12px;
  margin-bottom: 16px;
  border: 1px solid currentColor;
  opacity: 0.9;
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
}

.value {
  font-weight: 600;
}

.toggle-list-btn {
  margin-left: auto;
  background: transparent;
  border: 1px solid currentColor;
  padding: 4px 12px;
  border-radius: 4px;
  cursor: pointer;
  font-size: 12px;
  color: inherit;
}

.toggle-list-btn:hover {
  opacity: 0.8;
}

.student-list {
  margin-top: 12px;
  max-height: 150px;
  overflow-y: auto;
  border: 1px solid currentColor;
  border-radius: 4px;
}

.student-item {
  padding: 8px 12px;
  font-family: monospace;
  font-size: 13px;
  color: inherit;
  border-bottom: 1px solid currentColor;
  opacity: 0.9;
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
  border: 1px solid currentColor;
  border-radius: 4px;
  font-size: 14px;
  background: transparent;
  color: inherit;
}

.form-group input:focus,
.form-group select:focus {
  outline: none;
  opacity: 1;
}

.quiz-row {
  margin-top: 8px;
}

.quiz-list {
  margin-top: 8px;
  border: 1px solid currentColor;
  border-radius: 4px;
  opacity: 0.9;
}

.quiz-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-bottom: 1px solid currentColor;
  opacity: 0.9;
}

.quiz-item:last-child {
  border-bottom: none;
}

.quiz-icon {
  font-size: 16px;
}

.quiz-title {
  flex: 1;
  font-weight: 500;
}

.quiz-type {
  font-size: 11px;
  opacity: 0.7;
  text-transform: uppercase;
}
</style>

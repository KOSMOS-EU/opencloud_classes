<template>
  <div class="share-with-class-modal">
    <!-- Class Selection (from .classes/) -->
    <div v-if="preview.availableClasses && preview.availableClasses.length > 0" class="preview-section">
      <div class="form-group">
        <label for="classSelect">Klasse auswählen</label>
        <select id="classSelect" v-model="formState.selectedClass" @change="$emit('class-changed', formState.selectedClass)">
          <option value="" disabled>-- Klasse wählen --</option>
          <option v-for="cls in preview.availableClasses" :key="cls" :value="cls">
            {{ cls.replace('.md', '') }}
          </option>
        </select>
      </div>
    </div>

    <!-- Preview Info -->
    <div v-if="preview.studentCount > 0" class="preview-section">
      <div v-if="preview.classFile" class="info-row">
        <span class="label">Klassenliste:</span>
        <span class="value">{{ preview.classFile.replace('.md', '') }}</span>
      </div>
      <div class="info-row">
        <span class="label">Schüler:</span>
        <span class="value">{{ preview.studentCount }}</span>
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
        <div v-for="(quiz, qIndex) in preview.quizzes" :key="quiz.file" class="quiz-item-container">
          <div class="quiz-item">
            <span class="quiz-icon">📝</span>
            <span class="quiz-title">{{ quiz.title }}</span>
            <span class="quiz-type">{{ quiz.type }}</span>
            <button
              v-if="quiz.questions && quiz.questions.length > 0"
              type="button"
              class="toggle-list-btn"
              @click="toggleQuiz(qIndex)"
            >
              {{ expandedQuizzes[qIndex] ? 'Ausblenden' : 'Anzeigen' }}
            </button>
          </div>
          <!-- Quiz questions preview -->
          <div v-if="expandedQuizzes[qIndex] && quiz.questions" class="quiz-questions">
            <div class="quiz-meta">
              <span v-if="quiz.author">Autor: {{ quiz.author }}</span>
              <span v-if="quiz.subject">Fach: {{ quiz.subject }}</span>
              <span v-if="quiz.gradeLevel">Klasse: {{ quiz.gradeLevel }}</span>
            </div>
            <div v-for="(question, idx) in quiz.questions" :key="question.id" class="question-item">
              <div class="question-text">{{ idx + 1 }}. {{ question.text }}</div>
              <div v-if="question.options && question.options.length > 0" class="question-options">
                <div v-for="(opt, optIdx) in question.options" :key="optIdx" class="option-item" :class="{ correct: opt.correct }">
                  {{ opt.text }} <span v-if="opt.correct" class="correct-marker">✓</span>
                </div>
              </div>
              <div v-if="question.solution" class="question-solution">
                Lösung: {{ question.solution }}
              </div>
            </div>
          </div>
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

      <div class="form-group checkbox-group">
        <label class="checkbox-label">
          <input
            type="checkbox"
            v-model="formState.readOnly"
          />
          <span>Nur bereitstellen</span>
        </label>
        <span class="checkbox-hint">Schüler erhalten Nur-Lese-Zugriff auf das Original (keine Kopie)</span>
      </div>

      <div class="form-group checkbox-group">
        <label class="checkbox-label">
          <input
            type="checkbox"
            v-model="formState.enableScreencast"
          />
          <span>Bildschirmübertragung aktivieren</span>
        </label>
        <span class="checkbox-hint">Erstellt einen Raum-Code für Live-Bildschirmfreigabe</span>
      </div>
    </div>
  </div>
</template>

<script lang="ts">
import { defineComponent, ref, PropType, watch } from 'vue'

interface QuizOption {
  text: string
  correct: boolean
}

interface QuizQuestion {
  id: number
  text: string
  type: string
  options?: QuizOption[]
  solution?: string
}

interface QuizInfo {
  file: string
  type: string
  title: string
  passingScore?: number
  author?: string
  subject?: string
  gradeLevel?: string
  questions?: QuizQuestion[]
}

interface PreviewResponse {
  classFile: string
  classFromSpace?: boolean
  availableClasses?: string[]
  students: string[]
  studentCount: number
  suggestedTaskName: string
  quizzes?: QuizInfo[]
}

interface FormState {
  taskName: string
  selectedClass: string
  readOnly: boolean
  expirationHours: number
  enableScreencast: boolean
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
    const expandedQuizzes = ref<Record<number, boolean>>({})

    const toggleStudents = () => {
      showStudents.value = !showStudents.value
    }

    const toggleQuiz = (index: number) => {
      expandedQuizzes.value[index] = !expandedQuizzes.value[index]
    }

    return {
      showStudents,
      toggleStudents,
      expandedQuizzes,
      toggleQuiz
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

.quiz-item-container {
  border-bottom: 1px solid currentColor;
  opacity: 0.9;
}

.quiz-item-container:last-child {
  border-bottom: none;
}

.quiz-questions {
  padding: 12px;
  background: rgba(0, 0, 0, 0.05);
  border-top: 1px dashed currentColor;
}

.quiz-meta {
  display: flex;
  gap: 16px;
  margin-bottom: 12px;
  font-size: 12px;
  opacity: 0.8;
}

.question-item {
  margin-bottom: 12px;
  padding-bottom: 12px;
  border-bottom: 1px dotted currentColor;
}

.question-item:last-child {
  border-bottom: none;
  margin-bottom: 0;
  padding-bottom: 0;
}

.question-text {
  font-weight: 500;
  margin-bottom: 8px;
}

.question-options {
  margin-left: 16px;
}

.option-item {
  padding: 4px 8px;
  margin: 4px 0;
  border-radius: 4px;
  font-size: 13px;
}

.option-item.correct {
  background: rgba(76, 175, 80, 0.15);
}

.correct-marker {
  color: #4CAF50;
  font-weight: bold;
  margin-left: 8px;
}

.question-solution {
  margin-top: 8px;
  padding: 8px;
  background: rgba(33, 150, 243, 0.1);
  border-radius: 4px;
  font-size: 13px;
}

.checkbox-group {
  margin-top: 8px;
}

.checkbox-label {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  font-weight: 500;
}

.checkbox-label input[type="checkbox"] {
  width: 18px;
  height: 18px;
  cursor: pointer;
}

.checkbox-hint {
  font-size: 12px;
  opacity: 0.7;
  margin-top: 4px;
  margin-left: 26px;
}
</style>

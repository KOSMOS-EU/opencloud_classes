<template>
  <div class="share-thema-modal">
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

    <!-- Thema Info -->
    <div class="thema-header">
      <span class="thema-icon">📖</span>
      <span class="thema-label">Lernthema: <strong>{{ formState.taskName }}</strong></span>
    </div>

    <!-- Preview Info (after class selected) -->
    <div v-if="preview.studentCount > 0" class="preview-section">
      <div v-if="preview.classFile" class="info-row">
        <span class="label">Klassenliste:</span>
        <span class="value">{{ preview.classFile.replace('.md', '') }}</span>
      </div>
      <div class="info-row">
        <span class="label">Schüler:</span>
        <span class="value">{{ preview.studentCount }}</span>
        <button type="button" class="toggle-list-btn" @click="showStudents = !showStudents">
          {{ showStudents ? 'Ausblenden' : 'Anzeigen' }}
        </button>
      </div>
      <div v-if="showStudents" class="student-list">
        <div v-for="student in preview.students" :key="student" class="student-item">
          {{ student }}
        </div>
      </div>
    </div>

    <div class="share-info">
      <div class="info-text">
        Das Lernthema wird im Schüler-Portal als Nur-Lese-Inhalt angezeigt.
        Es wird nichts kopiert — der classes-Dienst rendert die Inhalte direkt aus dem Space.
      </div>
    </div>

    <div class="share-form">
      <div class="form-group">
        <label for="taskName">Themenname</label>
        <input id="taskName" v-model="formState.taskName" type="text" placeholder="Name des Themas" />
      </div>

      <div class="form-group">
        <label for="expiration">Gültig für</label>
        <select id="expiration" v-model="formState.expirationHours">
          <option :value="24">1 Tag</option>
          <option :value="72">3 Tage</option>
          <option :value="168">1 Woche</option>
          <option :value="336">2 Wochen</option>
          <option :value="720">1 Monat</option>
          <option :value="2160">3 Monate</option>
          <option :value="4320">6 Monate</option>
        </select>
      </div>
    </div>
  </div>
</template>

<script lang="ts">
import { defineComponent, ref, PropType } from 'vue'

interface PreviewResponse {
  classFile: string
  classFromSpace?: boolean
  availableClasses?: string[]
  students: string[]
  studentCount: number
  suggestedTaskName: string
}

interface FormState {
  taskName: string
  selectedClass: string
  expirationHours: number
}

export default defineComponent({
  name: 'ShareThemaModal',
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
  emits: ['class-changed'],
  setup() {
    const showStudents = ref(false)
    return { showStudents }
  }
})
</script>

<style scoped>
.share-thema-modal {
  padding: 8px 0;
}

.thema-header {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px;
  margin-bottom: 16px;
  border-radius: 8px;
  border: 1px solid currentColor;
  font-size: 15px;
}

.thema-icon {
  font-size: 24px;
  flex-shrink: 0;
}

.thema-label strong {
  font-weight: 600;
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
  border-bottom: 1px solid currentColor;
  opacity: 0.9;
}

.student-item:last-child {
  border-bottom: none;
}

.share-info {
  padding: 10px 12px;
  margin-bottom: 16px;
  border-radius: 8px;
  border: 1px solid currentColor;
  opacity: 0.75;
  font-size: 13px;
  line-height: 1.5;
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
</style>

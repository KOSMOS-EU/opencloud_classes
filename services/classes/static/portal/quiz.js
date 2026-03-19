/**
 * QuizRunner - Minimal quiz rendering and submission
 *
 * Expects these global variables (injected by server):
 * - QUIZ_DATA: Quiz definition (questions, metadata)
 * - QUIZ_ID: Quiz identifier
 * - STUDENT_ID: Student identifier
 * - SUBMIT_URL: URL for quiz submission
 * - TOKEN: Authentication token
 */

class QuizRunner {
  constructor(data, containerId) {
    this.quiz = data;
    this.container = document.getElementById(containerId);
    this.answers = {};
    this.startTime = Date.now();
    this.submitted = false;
  }

  render() {
    if (!this.container) {
      console.error('Quiz container not found');
      return;
    }

    this.container.innerHTML = `
      <header class="quiz-header">
        <h1>${this.escapeHtml(this.quiz.title)}</h1>
        <div class="quiz-meta">
          ${this.quiz.subject ? `<span class="meta-item">${this.escapeHtml(this.quiz.subject)}</span>` : ''}
          ${this.quiz.gradeLevel ? `<span class="meta-item">Klasse ${this.escapeHtml(this.quiz.gradeLevel)}</span>` : ''}
          ${this.quiz.passingScore > 0 ? `<span class="meta-item">Bestehensgrenze: ${Math.round(this.quiz.passingScore * 100)}%</span>` : ''}
        </div>
      </header>

      <form id="quiz-form" class="quiz-form">
        ${this.quiz.questions.map((q, i) => this.renderQuestion(q, i)).join('')}
        <div class="quiz-actions">
          <button type="submit" class="submit-btn" id="submit-btn">Abschicken</button>
        </div>
      </form>

      <div id="quiz-result" class="quiz-result" style="display:none;"></div>
    `;

    document.getElementById('quiz-form').addEventListener('submit', (e) => this.handleSubmit(e));
  }

  renderQuestion(q, index) {
    const questionNum = index + 1;
    let inputHtml = '';

    switch (q.type) {
      case 'multiple-choice':
        inputHtml = this.renderMultipleChoice(q);
        break;
      case 'multiple-select':
        inputHtml = this.renderMultipleSelect(q);
        break;
      case 'text-input':
        inputHtml = this.renderTextInput(q);
        break;
      case 'self-rating':
        inputHtml = this.renderSelfRating(q);
        break;
      default:
        inputHtml = this.renderMultipleChoice(q);
    }

    return `
      <div class="question" data-question-id="${q.id}">
        <p class="question-text">${questionNum}. ${this.escapeHtml(q.text)}</p>
        <div class="question-input">
          ${inputHtml}
        </div>
      </div>
    `;
  }

  renderMultipleChoice(q) {
    if (!q.options || q.options.length === 0) {
      return '<p class="error">Keine Antwortoptionen vorhanden</p>';
    }

    return `
      <div class="options">
        ${q.options.map((opt, i) => `
          <label class="option">
            <input type="radio" name="q_${q.id}" value="${i}">
            <span class="option-text">${this.escapeHtml(opt.text)}</span>
          </label>
        `).join('')}
      </div>
    `;
  }

  renderMultipleSelect(q) {
    if (!q.options || q.options.length === 0) {
      return '<p class="error">Keine Antwortoptionen vorhanden</p>';
    }

    return `
      <div class="options">
        ${q.options.map((opt, i) => `
          <label class="option">
            <input type="checkbox" name="q_${q.id}" value="${i}">
            <span class="option-text">${this.escapeHtml(opt.text)}</span>
          </label>
        `).join('')}
      </div>
    `;
  }

  renderTextInput(q) {
    return `
      <input type="text" name="q_${q.id}" class="text-input" placeholder="Ihre Antwort...">
    `;
  }

  renderSelfRating(q) {
    const ratings = [
      { value: 1, emoji: '1', label: 'Stimmt gar nicht' },
      { value: 2, emoji: '2', label: '' },
      { value: 3, emoji: '3', label: 'Teils/teils' },
      { value: 4, emoji: '4', label: '' },
      { value: 5, emoji: '5', label: 'Stimmt völlig' }
    ];

    // If question has custom options (star-based), use those
    if (q.options && q.options.length > 0) {
      return `
        <div class="rating-options">
          ${q.options.map((opt, i) => `
            <label class="rating-option">
              <input type="radio" name="q_${q.id}" value="${i}">
              <span class="rating-label">${this.escapeHtml(opt.text)}</span>
            </label>
          `).join('')}
        </div>
      `;
    }

    return `
      <div class="rating-scale">
        ${ratings.map(r => `
          <label class="rating-item" title="${r.label}">
            <input type="radio" name="q_${q.id}" value="${r.value}">
            <span class="rating-number">${r.emoji}</span>
          </label>
        `).join('')}
      </div>
      <div class="rating-labels">
        <span>Stimmt gar nicht</span>
        <span>Stimmt völlig</span>
      </div>
    `;
  }

  async handleSubmit(e) {
    e.preventDefault();

    if (this.submitted) {
      return;
    }

    const submitBtn = document.getElementById('submit-btn');
    submitBtn.disabled = true;
    submitBtn.textContent = 'Wird ausgewertet...';

    // Collect answers
    const form = e.target;
    const formData = new FormData(form);
    const answers = {};

    for (const [key, value] of formData.entries()) {
      if (key.startsWith('q_')) {
        // Handle multiple select (checkboxes)
        if (answers[key]) {
          if (!Array.isArray(answers[key])) {
            answers[key] = [answers[key]];
          }
          answers[key].push(value);
        } else {
          answers[key] = value;
        }
      }
    }

    const duration = Math.round((Date.now() - this.startTime) / 1000);

    try {
      const response = await fetch(SUBMIT_URL, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          answers: answers,
          duration_seconds: duration,
          token: TOKEN
        })
      });

      const result = await response.json();

      if (response.ok) {
        this.submitted = true;
        this.showResult(result);
      } else {
        alert('Fehler: ' + (result.error || 'Unbekannter Fehler'));
        submitBtn.disabled = false;
        submitBtn.textContent = 'Abschicken';
      }
    } catch (err) {
      alert('Netzwerkfehler: ' + err.message);
      submitBtn.disabled = false;
      submitBtn.textContent = 'Abschicken';
    }
  }

  showResult(result) {
    document.getElementById('quiz-form').style.display = 'none';

    const resultDiv = document.getElementById('quiz-result');
    resultDiv.style.display = 'block';
    resultDiv.className = 'quiz-result ' + (result.passed ? 'passed' : 'failed');

    const scorePercent = Math.round(result.score * 100);
    const message = result.passed
      ? 'Bestanden! Herzlichen Glückwunsch!'
      : 'Nicht bestanden. Versuche es noch einmal.';

    resultDiv.innerHTML = `
      <div class="result-content">
        <p class="result-score">${scorePercent}%</p>
        <p class="result-message">${result.message || message}</p>
      </div>
    `;
  }

  escapeHtml(text) {
    if (!text) return '';
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
  }
}

// Auto-initialize if QUIZ_DATA is present
if (typeof QUIZ_DATA !== 'undefined') {
  document.addEventListener('DOMContentLoaded', () => {
    new QuizRunner(QUIZ_DATA, 'quiz-container').render();
  });
}

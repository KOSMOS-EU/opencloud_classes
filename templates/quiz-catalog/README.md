# Quiz-Template-Katalog

Dieser Ordner enthält Quiz-Vorlagen für verschiedene Quiz-Typen.

## Verwendung

1. Kopieren Sie den gewünschten Vorlagen-Ordner in Ihren Aufgaben-Ordner
2. Bearbeiten Sie die `.quiz`-Datei mit Ihren eigenen Fragen
3. Der `.quizx`-Renderer kann unverändert bleiben

## Verfügbare Vorlagen

### multiple-choice
Standard Multiple-Choice Quiz mit einer richtigen Antwort pro Frage.
Markieren Sie die richtige Antwort mit `*` am Ende.

### text-input
Freitext-Quiz für kurze Antworten.
Die erwartete Antwort wird mit `> Antwort` angegeben.

### self-rating
Selbsteinschätzungs-Quiz ohne richtig/falsch.
Ideal für Kompetenz-Selbstbewertung.

## Format

```markdown
# Quiz-Titel

**Typ:** multiple-choice
**Autor:** Name
**Fach:** Mathematik
**Klassenstufe:** 9
**Bestehensgrenze:** 60%

---

## Frage 1

Fragetext hier

- Falsche Antwort
- Richtige Antwort *
- Weitere Option
```

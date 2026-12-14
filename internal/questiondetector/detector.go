package questiondetector

import (
	"strings"
	"unicode"
)

// Question is a potential interview question inferred from a finalized
// system-audio utterance. It does not assert who spoke the utterance.
type Question struct {
	Text   string
	Reason string
}

// Detector assembles Deepgram final segments into utterances and applies
// lightweight, deterministic question heuristics.
type Detector struct {
	pending []string
	lastKey string
}

func New() *Detector { return &Detector{} }

// Add accepts only finalized segments. A completed utterance is evaluated
// when speechFinal is true; interim hypotheses never trigger detections.
func (d *Detector) Add(text string, isFinal, speechFinal bool) (Question, bool) {
	if !isFinal {
		return Question{}, false
	}
	text = strings.TrimSpace(text)
	if text != "" {
		d.pending = append(d.pending, text)
	}
	if !speechFinal {
		return Question{}, false
	}

	utterance := strings.TrimSpace(strings.Join(d.pending, " "))
	d.pending = d.pending[:0]
	if utterance == "" {
		return Question{}, false
	}

	key := normalize(utterance)
	if key == d.lastKey {
		return Question{}, false
	}
	d.lastKey = key

	reason, ok := classify(utterance)
	if !ok {
		return Question{}, false
	}
	return Question{Text: utterance, Reason: reason}, true
}

func classify(text string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	// The MVP intentionally supports Russian only. Requiring Cyrillic letters
	// also prevents English questions ending in '?' from being highlighted.
	if !containsCyrillic(trimmed) {
		return "", false
	}
	if strings.HasSuffix(trimmed, "?") || strings.HasSuffix(trimmed, "？") {
		return "question_mark", true
	}

	lower := strings.ToLower(trimmed)
	first := firstWords(lower, 4)
	questionStarts := []string{
		"кто", "что", "где", "когда", "почему", "зачем", "как", "какой",
		"какая", "какие", "какого", "какую", "каким", "сколько", "откуда",
		"куда", "чей", "чья", "чьё", "чьи",
	}
	if startsWithAny(first, questionStarts) {
		return "interrogative_word", true
	}

	promptStarts := []string{
		"расскажите", "опишите", "приведите пример", "объясните", "назовите",
		"вспомните", "поделитесь примером", "как бы вы",
	}
	if startsWithAny(lower, promptStarts) {
		return "interview_prompt", true
	}

	// Spoken questions often contain a short lead-in ("А если мы говорим...")
	// before the actual interrogative construction. Deepgram may also omit
	// terminal punctuation, so recognize common question phrases anywhere
	// in the finalized utterance.
	normalized := " " + normalize(lower) + " "
	embeddedQuestionPhrases := []string{
		"как лучше", "как правильно", "как настроить", "как нам",
		"как вы считаете", "что лучше", "что делать", "каким образом",
		"какие варианты", "когда лучше", "когда нужно", "когда стоит",
		"где лучше",
	}
	for _, phrase := range embeddedQuestionPhrases {
		if strings.Contains(normalized, " "+phrase+" ") {
			return "embedded_interrogative", true
		}
	}
	return "", false
}

func containsCyrillic(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Cyrillic, r) {
			return true
		}
	}
	return false
}

func firstWords(text string, count int) string {
	words := strings.Fields(text)
	if len(words) > count {
		words = words[:count]
	}
	return strings.Join(words, " ")
}

func startsWithAny(text string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if text == prefix || strings.HasPrefix(text, prefix+" ") || strings.HasPrefix(text, prefix+",") {
			return true
		}
	}
	return false
}

func normalize(text string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
			space = false
			continue
		}
		if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

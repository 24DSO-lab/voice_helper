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
// lightweight, deterministic question heuristics. The detailed result exposes
// every completed utterance so the caller can diagnose rejected detections.
type Detector struct {
	pending          []string
	lastKey          string
	recentSegments   []string
	lastSegmentKey   string
}

func New() *Detector { return &Detector{} }

// AddFinalSegment returns each stable Deepgram segment immediately, together
// with bounded prior context. It deliberately does not wait for speech_final:
// long continuous speech may never produce a speech boundary.
func (d *Detector) AddFinalSegment(text string, isFinal bool) (string, []string, bool) {
	if !isFinal {
		return "", nil, false
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil, false
	}
	key := normalize(text)
	if key == d.lastSegmentKey {
		return "", nil, false
	}
	recent := append([]string(nil), d.recentSegments...)
	d.recentSegments = append(d.recentSegments, text)
	if len(d.recentSegments) > 5 {
		d.recentSegments = append([]string(nil), d.recentSegments[len(d.recentSegments)-5:]...)
	}
	d.lastSegmentKey = key
	return text, recent, true
}

// UtteranceResult describes a completed utterance and the detector's decision.
// A nil Question means the utterance was not accepted by the current rules.
type UtteranceResult struct {
	Text         string
	SegmentCount int
	Duplicate    bool
	Question     *Question
}

// Add accepts only finalized segments. A completed utterance is evaluated
// when speechFinal is true; interim hypotheses never trigger detections.
func (d *Detector) Add(text string, isFinal, speechFinal bool) (Question, bool) {
	result, complete := d.AddDetailed(text, isFinal, speechFinal)
	if !complete || result.Question == nil {
		return Question{}, false
	}
	return *result.Question, true
}

// AddDetailed returns every completed utterance, including those rejected by
// the lexical detector, so callers can log the exact assembly and decision.
func (d *Detector) AddDetailed(text string, isFinal, speechFinal bool) (UtteranceResult, bool) {
	if !isFinal {
		return UtteranceResult{}, false
	}
	text = strings.TrimSpace(text)
	if text != "" {
		d.pending = append(d.pending, text)
	}
	if !speechFinal {
		return UtteranceResult{}, false
	}

	segmentCount := len(d.pending)
	utterance := strings.TrimSpace(strings.Join(d.pending, " "))
	d.pending = d.pending[:0]
	if utterance == "" {
		return UtteranceResult{}, true
	}

	result := UtteranceResult{Text: utterance, SegmentCount: segmentCount}
	key := normalize(utterance)
	if key == d.lastKey {
		result.Duplicate = true
		return result, true
	}
	d.lastKey = key

	reason, ok := classify(utterance)
	if ok {
		result.Question = &Question{Text: utterance, Reason: reason}
	}
	return result, true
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

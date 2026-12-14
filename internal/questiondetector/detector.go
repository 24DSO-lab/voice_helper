package questiondetector

import (
	"fmt"
	"strings"
)

// Detector tracks stable transcript segments and assembles complete utterances.
// It does not decide whether speech is a question; that decision belongs to the
// single-call semantic LLM pipeline in AppService.
type Detector struct {
	pending             []string
	lastUtteranceKey    string
	lastPendingKey      string
	recentSegments      []string
	lastSegmentKey      string
}

type UtteranceResult struct {
	Text         string
	SegmentCount int
	Duplicate    bool
}

func New() *Detector { return &Detector{} }

// AddFinalSegment returns each stable Deepgram segment immediately, together
// with bounded prior context. It deliberately does not wait for speech_final:
// long continuous speech may never produce a speech boundary.
func (d *Detector) AddFinalSegment(text string, isFinal bool, startSeconds float64) (string, []string, bool) {
	if !isFinal {
		return "", nil, false
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil, false
	}
	key := fmt.Sprintf("%.3f:%s", startSeconds, normalize(text))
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

// AddDetailed assembles a complete utterance for diagnostics and history.
// Stable segments are independently classified by AddFinalSegment.
func (d *Detector) AddDetailed(text string, isFinal, speechFinal bool) (UtteranceResult, bool) {
	if !isFinal {
		return UtteranceResult{}, false
	}
	text = strings.TrimSpace(text)
	if text != "" {
		key := normalize(text)
		if key != d.lastPendingKey {
			d.pending = append(d.pending, text)
			d.lastPendingKey = key
		}
	}
	if !speechFinal {
		return UtteranceResult{}, false
	}

	segmentCount := len(d.pending)
	utterance := strings.TrimSpace(strings.Join(d.pending, " "))
	d.pending = d.pending[:0]
	d.lastPendingKey = ""
	if utterance == "" {
		return UtteranceResult{}, true
	}

	result := UtteranceResult{Text: utterance, SegmentCount: segmentCount}
	key := normalize(utterance)
	if key == d.lastUtteranceKey {
		result.Duplicate = true
		return result, true
	}
	d.lastUtteranceKey = key
	return result, true
}

func normalize(text string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(text) {
		if r >= 'а' && r <= 'я' || r == 'ё' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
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

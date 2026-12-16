package llm

import (
	"strings"
	"unicode"
)

// normalizeTokens lowercases, maps ё->е and splits into letter/digit tokens.
func normalizeTokens(s string) []string {
	s = strings.ReplaceAll(strings.ToLower(s), "ё", "е")
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func normalizeJoined(s string) string { return strings.Join(normalizeTokens(s), " ") }

// ContainsNormalized replaces the strict strings.Contains(turn, question):
// the LLM may change case, punctuation or ё/е in a "verbatim" quote.
func ContainsNormalized(turn, question string) bool {
	q := normalizeJoined(question)
	if q == "" {
		return false
	}
	return strings.Contains(" "+normalizeJoined(turn)+" ", " "+q+" ")
}

// SameQuestion reports whether one question is a truncated/extended version
// of the other (the cumulative transcript grows word by word). The shorter
// question must appear as a contiguous token run in the longer one; its last
// token may be a partial word ("по" -> "потоками").
func SameQuestion(a, b string) bool {
	ta, tb := normalizeTokens(a), normalizeTokens(b)
	if len(ta) > len(tb) {
		ta, tb = tb, ta
	}
	if len(ta) < 3 {
		return false
	}
	for i := 0; i+len(ta) <= len(tb); i++ {
		ok := true
		for j := 0; j < len(ta); j++ {
			if j == len(ta)-1 {
				ok = strings.HasPrefix(tb[i+j], ta[j])
			} else {
				ok = tb[i+j] == ta[j]
			}
			if !ok {
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// CommittedPrefix returns the text up to and including the last sentence
// terminator. The trailing unfinished clause is excluded.
func CommittedPrefix(s string) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	for i := len(r) - 1; i >= 0; i-- {
		switch r[i] {
		case '.', '?', '!', '…':
			return strings.TrimSpace(string(r[:i+1]))
		}
	}
	return ""
}

// TokensAfterQuestion returns how many tokens of turn follow the first
// occurrence of question, or -1 if the question is not found. A small number
// means the turn has nothing left that could contain another question.
func TokensAfterQuestion(turn, question string) int {
	tt, tq := normalizeTokens(turn), normalizeTokens(question)
	if len(tq) == 0 {
		return -1
	}
	for i := 0; i+len(tq) <= len(tt); i++ {
		match := true
		for j := range tq {
			if tt[i+j] != tq[j] {
				match = false
				break
			}
		}
		if match {
			return len(tt) - (i + len(tq))
		}
	}
	return -1
}

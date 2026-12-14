package llm

import (
 "context"
 "encoding/json"
 "errors"
 "strings"
 "unicode/utf8"
)

const (
 ClassificationCandidateQuestion = "candidate_question"
 ClassificationOtherQuestion = "other_question"
 ClassificationStatement = "statement"
 ClassificationUncertain = "uncertain"
 maxClassificationUtteranceRunes = 4000
 maxClassificationContextRunes = 6000
	classificationMaxCompletionTokens = 1024
)

type UtteranceClassification struct {
 Kind string `json:"classification"`
 Question string `json:"question"`
}

// ClassifyInterviewUtterance uses semantic meaning only; it has no lexical fallback.
func ClassifyInterviewUtterance(ctx context.Context, provider Provider, utterance string, recent []string) (UtteranceClassification, error) {
 utterance = strings.TrimSpace(utterance)
 if utterance == "" { return UtteranceClassification{}, errors.New("utterance is required") }
 if utf8.RuneCountInString(utterance) > maxClassificationUtteranceRunes { return UtteranceClassification{}, errors.New("utterance exceeds the classification limit") }
 if provider == nil { return UtteranceClassification{}, errors.New("classifier provider is unavailable") }
 var contextBuilder strings.Builder
 remaining := maxClassificationContextRunes
 for i:=len(recent)-1; i>=0 && remaining>0; i-- {
  item:=strings.TrimSpace(recent[i]); if item=="" { continue }
  runes:=[]rune(item); if len(runes)>remaining { runes=runes[len(runes)-remaining:] }
  contextBuilder.WriteString(string(runes)); contextBuilder.WriteByte('\n'); remaining-=len(runes)
 }
 system := "Ты классификатор реплик технического собеседования. Верни только JSON: {\"classification\":\"candidate_question|other_question|statement|uncertain\",\"question\":\"...\"}. " +
  "candidate_question — интервьюер просит кандидата ответить, объяснить, рассказать, решить задачу или привести пример; это может быть просьба без вопросительного знака. " +
  "other_question — риторический вопрос или вопрос, не требующий ответа кандидата. statement — утверждение, ответ кандидата или служебная реплика. uncertain — недостаточно контекста. " +
  "Не определяй личность говорящего по источнику аудио и не додумывай содержание. Для candidate_question заполни question цитатой исходной реплики; иначе оставь пустым."
 user := "Последний стабильный фрагмент речи:\n"+utterance
 if contextBuilder.Len()>0 { user="Предыдущий контекст (только для понимания):\n"+contextBuilder.String()+"\n"+user }
 messages := []Message{{Role:"system",Content:system},{Role:"user",Content:user}}
	var raw string
	var err error
	if configured, ok := provider.(MaxTokenCompleter); ok {
		raw, err = configured.CompleteWithMaxTokens(ctx, messages, classificationMaxCompletionTokens)
	} else {
		raw, err = provider.Complete(ctx, messages)
	}
 if err!=nil { return UtteranceClassification{},err }
 raw=strings.TrimSpace(raw); raw=strings.TrimPrefix(raw,"```json"); raw=strings.TrimPrefix(raw,"```"); raw=strings.TrimSuffix(raw,"```")
 var result UtteranceClassification
 if err:=json.Unmarshal([]byte(strings.TrimSpace(raw)),&result); err!=nil { return UtteranceClassification{},errors.New("classifier returned malformed JSON") }
 switch result.Kind { case ClassificationCandidateQuestion,ClassificationOtherQuestion,ClassificationStatement,ClassificationUncertain: default: return UtteranceClassification{},errors.New("classifier returned an unsupported classification") }
 if result.Kind==ClassificationCandidateQuestion {
  result.Question = strings.TrimSpace(result.Question)
  if result.Question=="" { return UtteranceClassification{},errors.New("candidate question is empty") }
  // Accept a verbatim extract that includes the current stable segment. This
  // supports questions split across Deepgram segments without reusing a prior
  // question when the current segment is unrelated.
  if !strings.Contains(result.Question, utterance) && !strings.Contains(utterance, result.Question) {
   result.Question = utterance
  }
 } else { result.Question="" }
 return result,nil
}

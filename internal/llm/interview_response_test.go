package llm

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/24dso-lab/voice_helper/internal/profile"
)

type scriptedStreamProvider struct {
	response string
	completeCalls int
	streamCalls int
}

func (p *scriptedStreamProvider) Complete(context.Context, []Message) (string,error) {
	p.completeCalls++
	return p.response,nil
}

func (p *scriptedStreamProvider) StreamComplete(_ context.Context, _ []Message, onDelta func(string)) error {
	p.streamCalls++
	runes := []rune(p.response)
	for i:=0;i<len(runes);i+=3 {
		end:=i+3
		if end>len(runes) { end=len(runes) }
		onDelta(string(runes[i:end]))
	}
	return nil
}

func TestParseInterviewResponseCandidateQuestion(t *testing.T) {
	got,err:=ParseInterviewResponse("CLASSIFICATION: candidate_question\nQUESTION: Как работает Kubernetes?\nANSWER: Kubernetes управляет контейнеризованными приложениями.")
	if err!=nil { t.Fatal(err) }
	if got.Classification!=ClassificationCandidateQuestion || got.Question!="Как работает Kubernetes?" || !strings.Contains(got.Answer,"управляет") {
		t.Fatalf("unexpected response: %+v",got)
	}
}

func TestParseInterviewResponseNonQuestion(t *testing.T) {
	got,err:=ParseInterviewResponse("CLASSIFICATION: statement")
	if err!=nil { t.Fatal(err) }
	if got.Classification!=ClassificationStatement || got.Question!="" || got.Answer!="" {
		t.Fatalf("unexpected response: %+v",got)
	}
}

func TestParseInterviewResponseRejectsMalformedCandidateOutput(t *testing.T) {
	for _,raw:=range []string{
		"candidate_question\nQUESTION: test\nANSWER: text",
		"CLASSIFICATION: candidate_question\nQUESTION: \nANSWER: text",
		"CLASSIFICATION: candidate_question\nQUESTION: test\nANSWER:",
		"CLASSIFICATION: unexpected",
	} {
		if _,err:=ParseInterviewResponse(raw); err==nil {
			t.Fatalf("ParseInterviewResponse(%q) error = nil",raw)
		}
	}
}

func TestStreamInterviewResponseEmitsOnlyAnswerDeltas(t *testing.T) {
	provider:=&scriptedStreamProvider{response:"CLASSIFICATION: candidate_question\nQUESTION: Как работает Kubernetes?\nANSWER: Kubernetes управляет кластерами. Он поддерживает желаемое состояние."}
	var question string
	var answer strings.Builder
	got,err:=StreamInterviewResponse(context.Background(),provider,[]Message{{Role:"user",Content:"Как работает Kubernetes?"}},"Как работает Kubernetes?",
		func(value string){ question=value },
		func(delta string){ answer.WriteString(delta) },
	)
	if err!=nil { t.Fatal(err) }
	if provider.streamCalls!=1 || provider.completeCalls!=0 { t.Fatalf("provider calls: %+v",provider) }
	if question!=got.Question || answer.String()!=got.Answer { t.Fatalf("stream mismatch: question=%q answer=%q result=%+v",question,answer.String(),got) }
	if strings.Contains(answer.String(),"CLASSIFICATION") || strings.Contains(answer.String(),"QUESTION:") { t.Fatalf("protocol leaked into answer: %q",answer.String()) }
}

func TestStreamInterviewResponseDoesNotEmitAnswerForStatement(t *testing.T) {
	provider:=&scriptedStreamProvider{response:"CLASSIFICATION: statement"}
	var question,answer string
	got,err:=StreamInterviewResponse(context.Background(),provider,[]Message{{Role:"user",Content:"turn"}},"turn",
		func(value string){question=value},func(delta string){answer+=delta})
	if err!=nil { t.Fatal(err) }
	if got.Classification!=ClassificationStatement || question!="" || answer!="" { t.Fatalf("unexpected output: %+v %q %q",got,question,answer) }
}

func TestStreamInterviewResponseFallsBackToComplete(t *testing.T) {
	provider:=&completeOnlyProvider{response:"CLASSIFICATION: candidate_question\nQUESTION: Что такое Pod?\nANSWER: Pod — минимальная единица развертывания."}
	var answer string
	got,err:=StreamInterviewResponse(context.Background(),provider,[]Message{{Role:"user",Content:"Что такое Pod?"}},"Что такое Pod?",nil,func(delta string){answer+=delta})
	if err!=nil { t.Fatal(err) }
	if got.Question!="Что такое Pod?" || answer!=got.Answer { t.Fatalf("unexpected fallback: %+v answer=%q",got,answer) }
}

type completeOnlyProvider struct { response string }
func (p *completeOnlyProvider) Complete(context.Context,[]Message)(string,error){ return p.response,nil }

func TestBuildInterviewResponseMessagesBoundsContextAndProfile(t *testing.T) {
	messages,err:=BuildInterviewResponseMessages("Как работает Go?",[]string{strings.Repeat("C",6000)},profile.Profile{
		ResumeText:strings.Repeat("R",7000),VacancyText:strings.Repeat("V",5000),
	})
	if err!=nil { t.Fatal(err) }
	combined:=messages[0].Content+messages[1].Content
	if len([]rune(combined))>maxInterviewContextRunes+maxResumeContextRunes+maxVacancyContextRunes+6000 {
		t.Fatalf("prompt was not bounded: %d runes",len([]rune(combined)))
	}
	if !strings.Contains(messages[1].Content,"Как работает Go?") { t.Fatal("current turn missing") }
	if !strings.Contains(messages[0].Content,"не выдумывай") { t.Fatal("anti-fabrication policy missing") }
}

type failingStreamProvider struct{}
func (failingStreamProvider) Complete(context.Context,[]Message)(string,error){ return "",errors.New("unexpected Complete") }
func (failingStreamProvider) StreamComplete(context.Context,[]Message,func(string))error{return errors.New("stream failed")}

func TestStreamInterviewResponsePropagatesStreamFailure(t *testing.T) {
	_,err:=StreamInterviewResponse(context.Background(),failingStreamProvider{},[]Message{{Role:"user",Content:"turn"}},"turn",nil,nil)
	if err==nil || err.Error()!="stream failed" { t.Fatalf("error = %v",err) }
}

func TestStreamInterviewResponseExcludingPreviouslyAnsweredQuestionDoesNotLeakAnswer(t *testing.T) {
	provider := &scriptedStreamProvider{response:"CLASSIFICATION: candidate_question\nQUESTION: Что такое Pod?\nANSWER: Pod — минимальная единица развертывания."}
	var question, answer string
	got, err := StreamInterviewResponseExcluding(context.Background(), provider,
		[]Message{{Role:"user", Content:"Что такое Pod? И что такое Service?"}},
		"Что такое Pod? И что такое Service?", []string{"Что такое Pod?"},
		func(value string) { question = value }, func(delta string) { answer += delta })
	if err != nil { t.Fatal(err) }
	if got.Classification != ClassificationOtherQuestion || question != "" || answer != "" {
		t.Fatalf("previously answered question leaked: result=%+v question=%q answer=%q", got, question, answer)
	}
}

func TestBuildInterviewResponseMessagesIncludesExcludedQuestions(t *testing.T) {
	messages, err := BuildInterviewResponseMessagesExcluding("Что такое Pod? И что такое Service?", nil,
		profile.Profile{}, []string{"Что такое Pod?"})
	if err != nil { t.Fatal(err) }
	if !strings.Contains(messages[1].Content, "Что такое Pod?") || !strings.Contains(messages[1].Content, "Не выбирай их повторно") {
		t.Fatalf("excluded question instructions missing: %q", messages[1].Content)
	}
}

func TestStreamInterviewResponseTreatsQuestionFromPriorContextAsStatement(t *testing.T) {
	provider:=&scriptedStreamProvider{response:"CLASSIFICATION: candidate_question\nQUESTION: Что такое Pod?\nANSWER: Pod — минимальная единица развертывания."}
	var question,answer string
	got,err:=StreamInterviewResponse(context.Background(),provider,[]Message{{Role:"user",Content:"turn"}},"Следующий вопрос вытекает из предыдущего.",
		func(value string){question=value},func(delta string){answer+=delta})
	if err!=nil { t.Fatalf("out-of-turn question must not be a provider error: %v",err) }
	if got.Classification!=ClassificationStatement || got.RejectReason!=rejectNotInTurn || got.Raw=="" { t.Fatalf("unexpected result: %+v",got) }
	if question!="" || answer!="" { t.Fatalf("prior-context question leaked: question=%q answer=%q",question,answer) }
}

func TestStreamInterviewResponseAcceptsQuotedQuestionWithDifferentCaseAndPunctuation(t *testing.T) {
	provider:=&scriptedStreamProvider{response:"CLASSIFICATION: candidate_question\nQUESTION: Расскажите про Event Loop в Node.js?\nANSWER: Event loop обрабатывает очередь событий."}
	var answer string
	got,err:=StreamInterviewResponse(context.Background(),provider,[]Message{{Role:"user",Content:"turn"}},
		"Ну давайте начнём. расскажите про event loop в node js",nil,func(delta string){answer+=delta})
	if err!=nil { t.Fatal(err) }
	if got.Classification!=ClassificationCandidateQuestion || answer!=got.Answer || answer=="" { t.Fatalf("unexpected result: %+v answer=%q",got,answer) }
}

func TestStreamInterviewResponseSuppressesExtendedVersionOfAnsweredQuestion(t *testing.T) {
	provider:=&scriptedStreamProvider{response:"CLASSIFICATION: candidate_question\nQUESTION: Расскажи, в чём разница между горутинами и потоками?\nANSWER: Горутины легче потоков."}
	var question,answer string
	got,err:=StreamInterviewResponseExcluding(context.Background(),provider,[]Message{{Role:"user",Content:"turn"}},
		"Расскажи, в чём разница между горутинами и потоками?",[]string{"Расскажи, в чём разница между горутинами и"},
		func(value string){question=value},func(delta string){answer+=delta})
	if err!=nil { t.Fatal(err) }
	if got.Classification!=ClassificationOtherQuestion || got.RejectReason!=rejectAlreadyProcessed || question!="" || answer!="" {
		t.Fatalf("extended question produced a second answer: %+v question=%q answer=%q",got,question,answer)
	}
}

func TestStreamInterviewResponseMalformedOutputKeepsRawForDiagnostics(t *testing.T) {
	provider:=&scriptedStreamProvider{response:"что-то не по протоколу"}
	got,err:=StreamInterviewResponse(context.Background(),provider,[]Message{{Role:"user",Content:"turn"}},"turn",nil,nil)
	if err==nil || got.Raw!="что-то не по протоколу" { t.Fatalf("err=%v got=%+v",err,got) }
}

func TestBuildInterviewResponseMessagesPutsContextInChronologicalOrder(t *testing.T) {
	messages,err:=BuildInterviewResponseMessages("Текущий вопрос?",[]string{"самая старая","средняя","самая новая"},profile.Profile{})
	if err!=nil { t.Fatal(err) }
	c:=messages[1].Content
	i,j,k:=strings.Index(c,"самая старая"),strings.Index(c,"средняя"),strings.Index(c,"самая новая")
	if i<0 || !(i<j && j<k) { t.Fatalf("context is not oldest-first: %q",c) }
	if !strings.Contains(messages[0].Content,"ТЕКУЩЕГО накопленного фрагмента") { t.Fatal("system prompt must restrict QUESTION to the current fragment") }
}

type abortAwareProvider struct {
	chunks []string
	sent int
}
func (p *abortAwareProvider) Complete(context.Context,[]Message)(string,error){ return "",errors.New("unexpected Complete") }
func (p *abortAwareProvider) StreamComplete(ctx context.Context,_ []Message,onDelta func(string)) error {
	for _,chunk:=range p.chunks {
		if err:=ctx.Err(); err!=nil { return err }
		p.sent++
		onDelta(chunk)
	}
	return nil
}

func TestStreamInterviewResponseAbortsStreamWhenQuestionIsRejected(t *testing.T) {
	chunks:=[]string{"CLASSIFICATION: candidate_question\n","QUESTION: Что такое Pod?\n","ANSWER: Pod — ","минимальная единица ","развертывания. ","Он содержит контейнеры."}
	provider:=&abortAwareProvider{chunks:chunks}
	got,err:=StreamInterviewResponseExcluding(context.Background(),provider,[]Message{{Role:"user",Content:"turn"}},
		"Что такое Pod?",[]string{"Что такое Pod?"},nil,nil)
	if err!=nil { t.Fatalf("early abort must not be reported as an error: %v",err) }
	if got.Classification!=ClassificationOtherQuestion || got.RejectReason!=rejectAlreadyProcessed { t.Fatalf("unexpected result: %+v",got) }
	if provider.sent>=len(chunks) { t.Fatalf("stream was not aborted: %d of %d chunks consumed",provider.sent,len(chunks)) }
}

func TestStreamInterviewResponseStillReportsCallerCancellation(t *testing.T) {
	ctx,cancel:=context.WithCancel(context.Background())
	cancel()
	provider:=&abortAwareProvider{chunks:[]string{"CLASSIFICATION: statement"}}
	_,err:=StreamInterviewResponse(ctx,provider,[]Message{{Role:"user",Content:"turn"}},"turn",nil,nil)
	if !errors.Is(err,context.Canceled) { t.Fatalf("error = %v, want context.Canceled",err) }
}

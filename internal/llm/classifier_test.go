package llm

import ("context";"errors";"testing")

type classifierTestProvider struct { response string; err error; messages []Message }
func (p *classifierTestProvider) Complete(_ context.Context,m []Message)(string,error){p.messages=m;return p.response,p.err}

func TestClassifyInterviewUtteranceRecognizesTaskWithoutQuestionMark(t *testing.T){
 p:=&classifierTestProvider{response:`{"classification":"candidate_question","question":"объясни"}`}
 utterance:="Твоя задача рассказать, как запрос доберётся до приложения."
 got,err:=ClassifyInterviewUtterance(context.Background(),p,utterance,[]string{"Обсуждаем веб-приложение."})
 if err!=nil {t.Fatal(err)}
 if got.Kind!=ClassificationCandidateQuestion || got.Question!=utterance {t.Fatalf("unexpected result: %+v",got)}
 if len(p.messages)!=2 {t.Fatalf("messages=%d, want 2",len(p.messages))}
}
func TestClassifyInterviewUtteranceFailsClosed(t *testing.T){
 for _,response:=range []string{"not json",`{"classification":"maybe"}`,`{"classification":"candidate_question"}`} {
  p:=&classifierTestProvider{response:response}
  if _,err:=ClassifyInterviewUtterance(context.Background(),p,"Расскажи о DNS.",nil);err==nil {t.Fatalf("response %q should fail",response)}
 }
}
func TestClassifyInterviewUtterancePropagatesProviderError(t *testing.T){
 p:=&classifierTestProvider{err:errors.New("offline")}
 if _,err:=ClassifyInterviewUtterance(context.Background(),p,"Расскажи о DNS.",nil);err==nil {t.Fatal("expected provider error")}
}

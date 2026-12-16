package llm

import "testing"

func TestSameQuestionGrowingTranscript(t *testing.T) {
	partial := "Расскажи, в чём разница между горутинами и"
	full := "Расскажи, в чём разница между горутинами и потоками?"
	if !SameQuestion(partial, full) {
		t.Fatal("truncated and extended question must be one question")
	}
	if !SameQuestion("в чём разница между горутинами и по", full) {
		t.Fatal("partial last word must match")
	}
}

func TestSameQuestionDifferentQuestions(t *testing.T) {
	cases := [][2]string{
		{"Что такое интерфейс в Go?", "Что такое канал в Go?"},
		{"Расскажи про себя", "Расскажи про опыт работы с Kubernetes"},
		{"Расскажи, в чём разница между горутинами и потоками?", "А как работает сборщик мусора в Go?"},
	}
	for _, c := range cases {
		if SameQuestion(c[0], c[1]) {
			t.Fatalf("%q and %q must differ", c[0], c[1])
		}
	}
}

func TestContainsNormalized(t *testing.T) {
	turn := "Ну давайте начнём. Расскажите про event loop в Node js"
	if !ContainsNormalized(turn, "расскажите про Event Loop в Node.js?") {
		t.Fatal("case/punctuation differences must not break the check")
	}
	if ContainsNormalized(turn, "Расскажите про горутины") {
		t.Fatal("a question absent from the turn must not match")
	}
}

func TestCommittedPrefix(t *testing.T) {
	if got := CommittedPrefix("Что такое горутина? А чем она отличается от"); got != "Что такое горутина?" {
		t.Fatalf("got %q", got)
	}
	if CommittedPrefix("расскажи про горутины и") != "" {
		t.Fatal("no terminator -> empty")
	}
}

func TestTokensAfterQuestion(t *testing.T) {
	turn := "Смотри, ну, что ты можешь ответить?"
	if got := TokensAfterQuestion(turn, "что ты можешь ответить?"); got != 0 {
		t.Fatalf("question at the end: got %d, want 0", got)
	}
	turn = "Расскажи про лимиты, что это, зачем. Потом ещё скажи, а что с ними делает планировщик?"
	if got := TokensAfterQuestion(turn, "расскажи про лимиты, что это, зачем"); got < 8 {
		t.Fatalf("text after the first question: got %d, want >= 8", got)
	}
	if got := TokensAfterQuestion(turn, "совсем другой вопрос"); got != -1 {
		t.Fatalf("absent question: got %d, want -1", got)
	}
}

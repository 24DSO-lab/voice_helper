package questiondetector

import "testing"

func TestAddWaitsForFinalUtterance(t *testing.T) {
	d := New()
	if _, ok := d.Add("Как вы", false, false); ok {
		t.Fatal("interim result must not trigger detection")
	}
	if _, ok := d.Add("Как вы", true, false); ok {
		t.Fatal("partial final segment must wait for speech boundary")
	}
	got, ok := d.Add("решали эту задачу?", true, true)
	if !ok {
		t.Fatal("expected assembled question to be detected")
	}
	if got.Text != "Как вы решали эту задачу?" {
		t.Fatalf("assembled text = %q", got.Text)
	}
	if got.Reason != "question_mark" {
		t.Fatalf("reason = %q", got.Reason)
	}
}

func TestDetectsRussianInterviewPrompts(t *testing.T) {
	cases := []struct{ text, reason string }{
		{"Почему вы хотите сменить работу", "interrogative_word"},
		{"Расскажите о последнем проекте", "interview_prompt"},
	}
	for _, tc := range cases {
		d := New()
		got, ok := d.Add(tc.text, true, true)
		if !ok {
			t.Errorf("%q was not detected", tc.text)
			continue
		}
		if got.Reason != tc.reason {
			t.Errorf("%q reason = %q, want %q", tc.text, got.Reason, tc.reason)
		}
	}
}

func TestDoesNotClassifyOrdinaryStatement(t *testing.T) {
	d := New()
	if got, ok := d.Add("В прошлой компании мы использовали Go", true, true); ok {
		t.Fatalf("ordinary statement detected as question: %+v", got)
	}
}

func TestSuppressesConsecutiveDuplicateUtterance(t *testing.T) {
	d := New()
	if _, ok := d.Add("Как вы оцениваете риски?", true, true); !ok {
		t.Fatal("first question was not detected")
	}
	if _, ok := d.Add("Как вы оцениваете риски?", true, true); ok {
		t.Fatal("duplicate question was detected")
	}
}

func TestNonQuestionResetsDuplicateWindow(t *testing.T) {
	d := New()
	d.Add("Как вы оцениваете риски?", true, true)
	d.Add("Спасибо, понятно", true, true)
	if _, ok := d.Add("Как вы оцениваете риски?", true, true); !ok {
		t.Fatal("question after another utterance should be detected again")
	}
}

func TestIgnoresEnglishQuestions(t *testing.T) {
	d := New()
	cases := []string{
		"What was the biggest technical challenge?",
		"Walk me through your deployment process",
	}
	for _, text := range cases {
		if got, ok := d.Add(text, true, true); ok {
			t.Errorf("English utterance detected: %+v", got)
		}
	}
}

func TestDetectsRussianQuestionWithLatinTechnicalTerms(t *testing.T) {
	d := New()
	got, ok := d.Add("Как вы использовали Go в последнем проекте?", true, true)
	if !ok {
		t.Fatal("Russian question containing a Latin technical term was not detected")
	}
	if got.Reason != "question_mark" {
		t.Fatalf("reason = %q", got.Reason)
	}
}


func TestAddDetailedReturnsCompletedRejectedUtterance(t *testing.T) {
	d := New()
	if result, complete := d.AddDetailed("Расскажи мне про Linux", true, false); complete {
		t.Fatalf("partial utterance unexpectedly completed: %+v", result)
	}
	result, complete := d.AddDetailed("Linux это ядро", true, true)
	if !complete {
		t.Fatal("expected speech boundary to complete utterance")
	}
	if result.Text != "Расскажи мне про Linux Linux это ядро" {
		t.Fatalf("assembled text = %q", result.Text)
	}
	if result.SegmentCount != 2 {
		t.Fatalf("segment count = %d, want 2", result.SegmentCount)
	}
	if result.Question != nil {
		t.Fatalf("ordinary assembled statement unexpectedly detected: %+v", result.Question)
	}
}

func TestAddDetailedReportsDuplicateUtterance(t *testing.T) {
	d := New()
	first, complete := d.AddDetailed("Как вы решали эту задачу?", true, true)
	if !complete || first.Duplicate || first.Question == nil {
		t.Fatalf("unexpected first result: %+v, complete=%v", first, complete)
	}
	second, complete := d.AddDetailed("Как вы решали эту задачу?", true, true)
	if !complete || !second.Duplicate {
		t.Fatalf("expected duplicate result, got %+v, complete=%v", second, complete)
	}
}

func TestAddFinalSegmentDoesNotWaitForSpeechBoundary(t *testing.T) {
	d := New()
	if _, _, ok := d.AddFinalSegment("Какие контейнеры", false); ok {
		t.Fatal("interim hypothesis must not be classified")
	}
	first, recent, ok := d.AddFinalSegment("Следующий вопрос вытекает из первого.", true)
	if !ok || first != "Следующий вопрос вытекает из первого." || len(recent) != 0 {
		t.Fatalf("unexpected first stable segment: text=%q recent=%v ok=%v", first, recent, ok)
	}
	second, recent, ok := d.AddFinalSegment("Какие контейнеры бывают внутри одного пода?", true)
	if !ok || second != "Какие контейнеры бывают внутри одного пода?" {
		t.Fatalf("unexpected second stable segment: text=%q ok=%v", second, ok)
	}
	if len(recent) != 1 || recent[0] != first {
		t.Fatalf("recent context = %v, want previous stable segment", recent)
	}
}

func TestAddFinalSegmentSuppressesOnlyConsecutiveDuplicates(t *testing.T) {
	d := New()
	if _, _, ok := d.AddFinalSegment("Как работает DNS?", true); !ok {
		t.Fatal("first segment was not accepted")
	}
	if _, _, ok := d.AddFinalSegment("Как работает DNS?", true); ok {
		t.Fatal("consecutive duplicate segment was accepted")
	}
	if _, _, ok := d.AddFinalSegment("Продолжим.", true); !ok {
		t.Fatal("different segment was not accepted")
	}
	if _, _, ok := d.AddFinalSegment("Как работает DNS?", true); !ok {
		t.Fatal("same question after intervening speech should be accepted")
	}
}

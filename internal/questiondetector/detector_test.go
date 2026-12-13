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

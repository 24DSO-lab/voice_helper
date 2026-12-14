package questiondetector

import "testing"

func TestAddFinalSegmentDoesNotWaitForSpeechBoundary(t *testing.T) {
	d := New()
	if _, _, ok := d.AddFinalSegment("Какие контейнеры", false, 0); ok {
		t.Fatal("interim hypothesis must not be classified")
	}
	first, recent, ok := d.AddFinalSegment("Следующий вопрос вытекает из первого.", true, 0)
	if !ok || first != "Следующий вопрос вытекает из первого." || len(recent) != 0 {
		t.Fatalf("unexpected first stable segment: text=%q recent=%v ok=%v", first, recent, ok)
	}
	second, recent, ok := d.AddFinalSegment("Какие контейнеры бывают внутри одного пода?", true, 4.5)
	if !ok || second != "Какие контейнеры бывают внутри одного пода?" {
		t.Fatalf("unexpected second stable segment: text=%q ok=%v", second, ok)
	}
	if len(recent) != 1 || recent[0] != first {
		t.Fatalf("recent context = %v, want previous stable segment", recent)
	}
}

func TestAddFinalSegmentSuppressesOnlyConsecutiveDuplicates(t *testing.T) {
	d := New()
	if _, _, ok := d.AddFinalSegment("Как работает DNS?", true, 0); !ok {
		t.Fatal("first segment was not accepted")
	}
	if _, _, ok := d.AddFinalSegment("Как работает DNS?", true, 0); ok {
		t.Fatal("consecutive duplicate segment was accepted")
	}
	if _, _, ok := d.AddFinalSegment("Продолжим.", true, 2); !ok {
		t.Fatal("different segment was not accepted")
	}
	if _, _, ok := d.AddFinalSegment("Как работает DNS?", true, 4); !ok {
		t.Fatal("same question after intervening speech should be accepted")
	}
}

func TestAddDetailedAssemblesOnlyAtSpeechBoundary(t *testing.T) {
	d := New()
	if _, complete := d.AddDetailed("Расскажи про Kubernetes", true, false); complete {
		t.Fatal("utterance must not complete before speech_final")
	}
	result, complete := d.AddDetailed("Какие контейнеры бывают внутри пода?", true, true)
	if !complete {
		t.Fatal("expected completed utterance at speech_final")
	}
	if result.Text != "Расскажи про Kubernetes Какие контейнеры бывают внутри пода?" {
		t.Fatalf("assembled text = %q", result.Text)
	}
	if result.SegmentCount != 2 {
		t.Fatalf("segment count = %d, want 2", result.SegmentCount)
	}
}

func TestAddDetailedSuppressesConsecutiveDuplicateSegmentsAndUtterances(t *testing.T) {
	d := New()
	d.AddDetailed("Как работает DNS?", true, false)
	d.AddDetailed("Как работает DNS?", true, true)
	duplicate, complete := d.AddDetailed("Как работает DNS?", true, true)
	if !complete || !duplicate.Duplicate {
		t.Fatalf("expected duplicate utterance, got %+v complete=%v", duplicate, complete)
	}
}

func TestAddFinalSegmentKeepsBoundedContext(t *testing.T) {
	d := New()
	for i := 0; i < 7; i++ {
		d.AddFinalSegment(string(rune('A'+i)), true, float64(i))
	}
	_, recent, ok := d.AddFinalSegment("Последний сегмент", true, 10)
	if !ok || len(recent) != 5 {
		t.Fatalf("recent context length = %d, want 5", len(recent))
	}
	if recent[0] != "C" || recent[4] != "G" {
		t.Fatalf("unexpected bounded context: %v", recent)
	}
}

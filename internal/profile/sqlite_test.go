package profile

import (
	"path/filepath"
	"testing"

	"github.com/24dso-lab/voice_helper/internal/storage"
)

func TestSQLiteStoreSaveGetAndClear(t *testing.T) {
	db, err := storage.OpenSQLite(filepath.Join(t.TempDir(), "profile.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	store, err := NewSQLiteStore(db)
	if err != nil {
		t.Fatalf("create profile store: %v", err)
	}

	want := Profile{ResumeText: "Опыт Go", VacancyText: "Senior Go Developer"}
	if err := store.Save(want); err != nil {
		t.Fatalf("save profile: %v", err)
	}
	got, err := store.Get()
	if err != nil {
		t.Fatalf("get profile: %v", err)
	}
	if got.ResumeText != want.ResumeText || got.VacancyText != want.VacancyText {
		t.Fatalf("unexpected profile: %#v", got)
	}
	if got.UpdatedAt == "" {
		t.Fatal("expected updated timestamp")
	}

	if err := store.Clear(); err != nil {
		t.Fatalf("clear profile: %v", err)
	}
	got, err = store.Get()
	if err != nil {
		t.Fatalf("get cleared profile: %v", err)
	}
	if !got.Empty() {
		t.Fatalf("expected empty profile after clear, got %#v", got)
	}
}

func TestSQLiteStorePersistsAcrossStoreInstances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.db")
	db, err := storage.OpenSQLite(path)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	store, err := NewSQLiteStore(db)
	if err != nil {
		t.Fatalf("create profile store: %v", err)
	}
	if err := store.Save(Profile{ResumeText: "Кандидат"}); err != nil {
		t.Fatalf("save profile: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	db, err = storage.OpenSQLite(path)
	if err != nil {
		t.Fatalf("reopen database: %v", err)
	}
	defer db.Close()
	store, err = NewSQLiteStore(db)
	if err != nil {
		t.Fatalf("recreate profile store: %v", err)
	}
	got, err := store.Get()
	if err != nil {
		t.Fatalf("get profile: %v", err)
	}
	if got.ResumeText != "Кандидат" {
		t.Fatalf("profile did not persist: %#v", got)
	}
}

func TestProfileValidation(t *testing.T) {
	if err := (Profile{ResumeText: string(make([]byte, MaxFieldBytes+1))}).Validate(); err == nil {
		t.Fatal("expected oversized resume to be rejected")
	}
	if err := (Profile{VacancyText: string([]byte{0xff})}).Validate(); err == nil {
		t.Fatal("expected invalid UTF-8 to be rejected")
	}
}

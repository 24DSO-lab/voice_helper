package main

import "testing"

func TestAppServiceGetRuntimeStatus(t *testing.T) {
	service := &AppService{}

	if got := service.GetRuntimeStatus(); got != "ready" {
		t.Fatalf("GetRuntimeStatus() = %q, want %q", got, "ready")
	}
}

package main

// AppService exposes a small backend health check to the frontend.
// Keep this service free of UI and platform-specific implementation details.
type AppService struct{}

// GetRuntimeStatus confirms that the Go application service is reachable.
func (s *AppService) GetRuntimeStatus() string {
	return "ready"
}

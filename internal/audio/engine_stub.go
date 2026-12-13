//go:build !windows

package audio

import "context"

func NewEngine(Config, func(Snapshot)) (Engine, error) {
	return nil, ErrUnsupportedPlatform
}

type unsupportedEngine struct{}

func (unsupportedEngine) Start(context.Context) error { return ErrUnsupportedPlatform }
func (unsupportedEngine) Stop() error                  { return nil }
func (unsupportedEngine) Snapshot() Snapshot           { return InitialSnapshot() }
func (unsupportedEngine) SystemFrames() <-chan Frame   { return nil }
func (unsupportedEngine) MicrophoneFrames() <-chan Frame { return nil }

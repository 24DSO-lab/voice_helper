//go:build !windows

package audio

func NewEngine(Config, func(Snapshot)) (Engine, error) {
	return nil, ErrUnsupportedPlatform
}

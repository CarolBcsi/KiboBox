//go:build !windows

package wallpaper

import "sync"

type Manager struct {
	mu            sync.Mutex
	onStateChange func(Status)
	status        Status
}

func NewManager(onStateChange func(Status)) *Manager {
	return &Manager{
		onStateChange: onStateChange,
		status:        Status{State: StateStopped},
	}
}

func (m *Manager) SetOnStateChange(fn func(Status)) {
	m.mu.Lock()
	m.onStateChange = fn
	m.mu.Unlock()
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *Manager) Start(opts StartOptions) error {
	opts = opts.Normalize()
	m.mu.Lock()
	cb := m.onStateChange
	m.status = Status{
		State:       StateStopped,
		AccentTheme: opts.AccentTheme,
		SceneID:     opts.SceneID,
		BackendName: opts.BackendName,
		LastError:   ErrUnsupportedPlatform.Error(),
	}
	st := m.status
	m.mu.Unlock()
	if cb != nil {
		go cb(st)
	}
	return ErrUnsupportedPlatform
}

func (m *Manager) Stop() error                                { return nil }
func (m *Manager) ApplyOptions(opts StartOptions) error       { return ErrUnsupportedPlatform }
func (m *Manager) SetManualPaused(paused bool) error          { return ErrUnsupportedPlatform }
func (m *Manager) GetMetaJSON() (string, error)               { return "", ErrUnsupportedPlatform }
func (m *Manager) SetParamJSON(cmdJSON string) error          { return ErrUnsupportedPlatform }
func (m *Manager) Close()                                     { _ = m.Stop() }

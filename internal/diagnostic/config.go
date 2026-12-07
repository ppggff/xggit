package diagnostic

import "strings"

type Config struct {
	Level      string
	Save       bool
	CaptureGit bool
	FileMiB    int
	Files      int
	Days       int
	OutputKiB  int
}

func Defaults() Config {
	return Config{Level: "info", Save: true, FileMiB: 1, Files: 3, Days: 7, OutputKiB: 64}
}
func Normalize(c Config) Config {
	switch strings.ToLower(c.Level) {
	case "off", "error", "warn", "info", "debug":
		c.Level = strings.ToLower(c.Level)
	default:
		c.Level = "info"
	}
	if c.FileMiB < 1 || c.FileMiB > 8 {
		c.FileMiB = 1
	}
	if c.Files < 1 || c.Files > 8 {
		c.Files = 3
	}
	if c.Days < 0 || c.Days > 365 {
		c.Days = 7
	}
	if c.OutputKiB < 8 || c.OutputKiB > 1024 {
		c.OutputKiB = 64
	}
	c.OutputKiB = min(c.OutputKiB, c.FileMiB*128)
	return c
}
func (c Config) FileBytes() int   { return c.FileMiB << 20 }
func (c Config) OutputBytes() int { return min(c.OutputKiB<<10, c.FileBytes()/8) }
func (c Config) Detailed() bool   { return c.Level == "debug" && c.CaptureGit }
func (c Config) permits(e Entry) bool {
	switch c.Level {
	case "off":
		return false
	case "debug", "info":
		return true
	}
	switch Level(e) {
	case "ERROR":
		return true
	case "WARN":
		return c.Level == "warn"
	}
	return false
}
func (s *Store) Config() Config { s.mu.Lock(); defer s.mu.Unlock(); return s.config }
func (s *Store) Configure(c Config) {
	c = Normalize(c)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config = c
	if s.sink != nil {
		s.sink.config.Store(c)
		s.sink.generation.Add(1)
		s.sink.offer(diskMessage{})
	}
}

// Capture reservations bound all in-flight detailed output buffers together.
const DetailBudget = 8 << 20

func (s *Store) CaptureLimit() (int, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.config.Detailed() {
		return 0, func() {}
	}
	limit := s.config.OutputBytes()
	need := 3*limit + (128 << 10)
	if s.captureBytes+need > DetailBudget {
		return 0, func() {}
	}
	s.captureBytes += need
	return limit, func() { s.mu.Lock(); s.captureBytes -= need; s.mu.Unlock() }
}

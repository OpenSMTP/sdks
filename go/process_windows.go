//go:build windows

package opensmtp

// signalStop is a no-op on Windows, which has no SIGTERM. The engine treats a
// closed stdin as its shutdown signal instead; the caller closes it after this
// returns.
func (p *process) signalStop() {}

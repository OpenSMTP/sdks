//go:build !windows

package opensmtp

import "syscall"

// signalStop sends SIGTERM so the engine can drain in-flight sends before
// exiting. Closing stdin (done by the caller) is the portable complement.
func (p *process) signalStop() {
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Signal(syscall.SIGTERM)
	}
}

//go:build !darwin && !linux

package session

// socketPeerPID is 0: this system has no way to ask.
func socketPeerPID(int) int { return 0 }

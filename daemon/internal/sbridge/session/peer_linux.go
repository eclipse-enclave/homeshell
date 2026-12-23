package session

import "syscall"

// socketPeerPID is the process connected to the Unix socket fd, 0 when the
// system does not say.
func socketPeerPID(fd int) int {
	credentials, err := syscall.GetsockoptUcred(fd, syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	if err != nil || credentials.Pid < 0 {
		return 0
	}
	return int(credentials.Pid)
}

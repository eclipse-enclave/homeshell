package session

import "syscall"

// SOL_LOCAL and LOCAL_PEERPID of <sys/un.h>, which package syscall leaves out.
const (
	solLocal     = 0
	localPeerPID = 2
)

// socketPeerPID is the process connected to the Unix socket fd, 0 when the
// system does not say.
func socketPeerPID(fd int) int {
	pid, err := syscall.GetsockoptInt(fd, solLocal, localPeerPID)
	if err != nil || pid < 0 {
		return 0
	}
	return pid
}

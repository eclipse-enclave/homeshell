package session

import (
	"net"
	"syscall"
)

// peerPID is the process at the other end of conn, 0 when conn is no Unix
// socket or the system does not say.
func peerPID(conn net.Conn) int {
	socket, ok := conn.(syscall.Conn)
	if !ok {
		return 0
	}
	raw, err := socket.SyscallConn()
	if err != nil {
		return 0
	}
	pid := 0
	if err := raw.Control(func(fd uintptr) { pid = socketPeerPID(int(fd)) }); err != nil {
		return 0
	}
	return pid
}

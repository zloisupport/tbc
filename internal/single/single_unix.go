//go:build unix && !android && !ios

package single

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"time"
)

// socketPath is a Unix socket in the user's runtime folder.
func socketPath(key string) string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, key+".sock")
}

func acquire(key string) (bool, <-chan struct{}) {
	return acquireAt(socketPath(key))
}

func acquireAt(path string) (bool, <-chan struct{}) {
	if conn, err := net.DialTimeout("unix", path, time.Second); err == nil {
		conn.Write([]byte("show\n"))
		conn.Close()
		return false, nil
	}
	// Nobody answers: a socket left by a crashed copy can be replaced.
	os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return true, nil
	}
	os.Chmod(path, 0o600)
	show := make(chan struct{}, 1)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			line, _ := bufio.NewReader(conn).ReadString('\n')
			conn.Close()
			if line == "show\n" {
				select {
				case show <- struct{}{}:
				default:
				}
			}
		}
	}()
	return true, show
}

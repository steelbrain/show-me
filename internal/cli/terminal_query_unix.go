//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly || solaris || illumos || aix

package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/steelbrain/show-me/internal/kitty"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

const (
	kittySupportQueryID      = 31
	kittySupportProbeTimeout = 2 * time.Second
	maxKittySupportResponse  = 4096
)

var errKittySupportProbeTimeout = errors.New("no response to Kitty graphics support probe")

func queryKittySupport(output *os.File) (bool, error) {
	if output == nil {
		return false, nil
	}

	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false, fmt.Errorf("open /dev/tty: %w", err)
	}
	defer tty.Close()

	fd := int(tty.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return false, fmt.Errorf("enable terminal raw mode: %w", err)
	}
	defer term.Restore(fd, state)

	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFL, 0)
	if err != nil {
		return false, fmt.Errorf("get terminal flags: %w", err)
	}
	if err := unix.SetNonblock(fd, true); err != nil {
		return false, fmt.Errorf("set terminal non-blocking: %w", err)
	}
	defer unix.FcntlInt(uintptr(fd), unix.F_SETFL, flags)

	if _, err := io.WriteString(tty, kitty.SupportQuery(kittySupportQueryID)); err != nil {
		return false, fmt.Errorf("write Kitty graphics support probe: %w", err)
	}

	supported, detected, err := readKittySupportProbe(fd, kittySupportProbeTimeout)
	if err != nil {
		return false, err
	}
	if !detected {
		return false, errKittySupportProbeTimeout
	}
	return supported, nil
}

type kittySupportProbeState struct {
	data        []byte
	supportSeen bool
	daSeen      bool
}

func (s *kittySupportProbeState) append(chunk []byte) {
	s.data = append(s.data, chunk...)
	if len(s.data) > maxKittySupportResponse {
		s.data = s.data[len(s.data)-maxKittySupportResponse:]
	}
	s.supportSeen = kitty.SupportResponseSeen(s.data, kittySupportQueryID)
	s.daSeen = kitty.PrimaryDeviceAttributesSeen(s.data)
}

func (s kittySupportProbeState) result() (bool, bool) {
	switch {
	case s.supportSeen:
		return true, s.daSeen
	case s.daSeen:
		return false, true
	default:
		return false, false
	}
}

func readKittySupportProbe(fd int, timeout time.Duration) (bool, bool, error) {
	var state kittySupportProbeState
	buffer := make([]byte, 256)
	deadline := time.Now().Add(timeout)

	for {
		if supported, done := state.result(); done {
			return supported, true, nil
		}

		now := time.Now()
		if !deadline.After(now) {
			// If graphics support was seen, stay in raw mode until the DA
			// sentinel is consumed or the overall timeout expires. Restoring
			// cooked mode earlier can echo delayed probe replies to the screen.
			if state.supportSeen {
				return true, true, nil
			}
			return false, false, nil
		}

		ready, err := waitForTerminalInput(fd, time.Until(deadline))
		if err != nil {
			return false, false, err
		}
		if !ready {
			if state.supportSeen {
				return true, true, nil
			}
			continue
		}

		for {
			n, err := unix.Read(fd, buffer)
			if n > 0 {
				state.append(buffer[:n])
				if supported, done := state.result(); done {
					return supported, true, nil
				}
				continue
			}
			if err == nil || errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EWOULDBLOCK) {
				break
			}
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return false, false, fmt.Errorf("read terminal response: %w", err)
		}
	}
}

func waitForTerminalInput(fd int, timeout time.Duration) (bool, error) {
	timeoutMillis := int(timeout / time.Millisecond)
	if timeout > 0 && timeoutMillis == 0 {
		timeoutMillis = 1
	}

	for {
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		n, err := unix.Poll(fds, timeoutMillis)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("poll terminal response: %w", err)
		}
		return n > 0 && fds[0].Revents&unix.POLLIN != 0, nil
	}
}

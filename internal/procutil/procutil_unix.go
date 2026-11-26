//go:build !windows

package procutil

import "syscall"

type tree struct{}

func (c *Cmd) setup() {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error {
		return syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	}
}

func (c *Cmd) attach()  {}
func (c *Cmd) release() {}

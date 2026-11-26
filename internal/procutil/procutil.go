package procutil

import (
	"bytes"
	"context"
	"os/exec"
	"sync"
	"time"
)

type Cmd struct {
	*exec.Cmd
	mu   sync.Mutex
	tree tree
}

func CommandContext(ctx context.Context, name string, args ...string) *Cmd {
	c := &Cmd{Cmd: exec.CommandContext(ctx, name, args...)}
	c.WaitDelay = 5 * time.Second
	c.setup()
	return c
}

func (c *Cmd) Start() error {
	if err := c.Cmd.Start(); err != nil {
		return err
	}
	c.mu.Lock()
	c.attach()
	c.mu.Unlock()
	return nil
}

func (c *Cmd) Wait() error {
	err := c.Cmd.Wait()
	c.mu.Lock()
	c.release()
	c.mu.Unlock()
	return err
}

func (c *Cmd) Run() error {
	if err := c.Start(); err != nil {
		return err
	}
	return c.Wait()
}

func (c *Cmd) Output() (stdout, stderr []byte, err error) {
	var out, errOut bytes.Buffer
	c.Stdout = &out
	c.Stderr = &errOut
	err = c.Run()
	return out.Bytes(), errOut.Bytes(), err
}

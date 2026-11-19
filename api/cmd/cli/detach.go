package main

import (
	"fmt"
	"os"
	"os/exec"
)

// detachSpec describes the background child of hook mode.
type detachSpec struct {
	Args    []string
	Env     []string
	Payload []byte
}

// spawnDetached re-runs this binary in its own session (Setsid on unix) with
// the event body on its stdin, then returns without waiting. The body goes
// through an os.Pipe written synchronously before returning, so the parent can
// exit at once; hook bodies are capped well under the pipe buffer.
func spawnDetached(spec detachSpec) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate executable: %w", err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		return fmt.Errorf("create pipe: %w", err)
	}
	defer r.Close()
	defer w.Close()

	c := exec.Command(exe, spec.Args...)
	c.Stdin = r
	c.Env = append(os.Environ(), spec.Env...)
	c.SysProcAttr = detachAttr()
	if err := c.Start(); err != nil {
		return fmt.Errorf("start child: %w", err)
	}
	if _, err := w.Write(spec.Payload); err != nil {
		return fmt.Errorf("write payload: %w", err)
	}
	return c.Process.Release()
}

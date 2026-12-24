// Package run executes system query tools with a time limit and bounded output.
package run

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

const maxOutput = 8 << 20

type limited struct {
	bytes.Buffer
}

func (l *limited) Write(p []byte) (int, error) {
	if room := maxOutput - l.Len(); room > 0 {
		l.Buffer.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// Output runs a program and returns its standard output. A missing program is
// reported as errors.ErrUnsupported.
func Output(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return nil, errors.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	Hide(cmd)
	var out limited
	cmd.Stdout = &out
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	return out.Bytes(), err
}

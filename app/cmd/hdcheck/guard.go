// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

// The program runs as two processes. The worker does everything; the
// guardian started it, touches nothing while it lives, and puts the
// registers back when it dies, hangs or runs far too long without having
// done that itself. The unit has no hardware watchdog (spec 01).

// The worker's messages to the guardian, one byte each.
const (
	msgTaken    = 'T' // the hardware is ours from here on
	msgBeat     = '.'
	msgRestored = 'R'
)

// limits are how long the guardian waits.
type limits struct {
	silent time.Duration // between two messages
	total  time.Duration
	grace  time.Duration // from the request to stop to the kill
}

// unitLimits are the guardian's on a scope: the bring-up is the longest
// silence.
var unitLimits = limits{silent: 2 * time.Minute, total: 60 * time.Minute, grace: 10 * time.Second}

// outcome is how the worker ended.
type outcome struct {
	Taken, Restored bool
	Why             string // "" when it ended by itself
	Code            int
}

// guard watches the started worker cmd, whose messages arrive on pipe,
// until it has ended. stop asks it to end.
// TRLC-LINKS: REQ-HD-020
func guard(cmd *exec.Cmd, pipe io.Reader, l limits, stop <-chan os.Signal) outcome {
	msgs := make(chan byte, 64)
	go func() {
		defer close(msgs)
		var b [1]byte
		for {
			if _, err := io.ReadFull(pipe, b[:]); err != nil {
				return
			}
			msgs <- b[0]
		}
	}()
	var o outcome
	silent, total := time.NewTimer(l.silent), time.NewTimer(l.total)
	defer silent.Stop()
	defer total.Stop()
	var kill <-chan time.Time
	end := func(why string) {
		if o.Why == "" {
			o.Why = why
			_ = cmd.Process.Signal(syscall.SIGTERM)
			kill = time.After(l.grace)
		}
	}
	for open := true; open; {
		select {
		case m, ok := <-msgs:
			open = ok
			silent.Reset(l.silent)
			switch m {
			case msgTaken:
				o.Taken = true
			case msgRestored:
				o.Restored = true
			}
		case <-silent.C:
			end("the program hung")
		case <-total.C:
			end("the program ran too long")
		case <-stop:
			end("the program was told to stop")
		case <-kill:
			_ = cmd.Process.Kill()
			kill = nil
		}
	}
	// The pipe is closed: the worker is gone or going.
	last := time.AfterFunc(l.grace, func() { _ = cmd.Process.Kill() })
	defer last.Stop()
	if err := cmd.Wait(); err != nil {
		o.Code = 1
		if ee, ok := errors.AsType[*exec.ExitError](err); ok && ee.Exited() {
			o.Code = ee.ExitCode()
		} else if o.Why == "" {
			o.Why = "the program died: " + err.Error()
		}
	}
	return o
}

// supervise starts the worker, guards it, and has recovery put the
// registers back when the worker did not.
// TRLC-LINKS: REQ-HD-020
func supervise(cmd *exec.Cmd, l limits, recovery func(why string)) (int, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return 1, err
	}
	cmd.ExtraFiles = []*os.File{w} // the worker's descriptor 3
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(stop)
	// The terminal that started the program may go: the takeover stops the
	// vendor firmware's network services.
	signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE)
	if err := cmd.Start(); err != nil {
		return 1, errors.Join(err, w.Close(), r.Close())
	}
	if err := w.Close(); err != nil {
		return 1, err
	}
	o := guard(cmd, r, l, stop)
	_ = r.Close()
	if o.Taken && !o.Restored {
		why := o.Why
		if why == "" {
			why = "the program ended without putting the registers back"
		}
		recovery(why)
	}
	return o.Code, nil
}

// messages sends to the guardian; a nil or broken pipe is ignored.
// TRLC-LINKS: REQ-HD-020
func messages(w io.Writer) func(byte) {
	return func(b byte) {
		if w != nil {
			_, _ = w.Write([]byte{b})
		}
	}
}

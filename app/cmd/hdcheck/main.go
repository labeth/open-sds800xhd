// Command hdcheck lets the owner of an SDS800X HD check what the touch
// interface needs from the scope: where the FPGA's waveform plane stands,
// whether it can draw ten divisions in 804 columns, how the touch panel
// behaves, how fast the processor draws. It is not part of the installed
// firmware: the owner starts it by hand (handover/hd/UNIT-CHECK.md), it asks
// its questions on the screen, writes one result file and stores nothing
// else. Registers are written only through the app's own board code and the
// table in regs.go.
//
// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-sds800xhd/app/hdguard"
	"github.com/labeth/open-sds800xhd/app/internal/board"
	"github.com/labeth/open-sds800xhd/app/internal/platform"
	"github.com/labeth/open-sds800xhd/app/internal/scopeboard"
)

// options are the command line.
type options struct {
	auto   bool
	worker bool
	only   string
	quick  bool
}

// TRLC-LINKS: REQ-HD-020
func main() {
	var o options
	flag.BoolVar(&o.auto, "auto", false, "run only the checks that need nobody at the scope, and ask nothing")
	flag.BoolVar(&o.quick, "quick", false, "short exercises and waits, for the simulator")
	flag.StringVar(&o.only, "only", "", "comma-separated `checks` to run (U1…U10, Z); empty: all")
	flag.BoolVar(&o.worker, "worker", false, "internal: the checking process, started by the guarding one")
	flag.Parse()
	os.Exit(run(o))
}

// run is the guardian, or with -worker the checks.
// TRLC-LINKS: REQ-HD-020
func run(o options) int {
	only, err := onlySet(o.only)
	if err != nil {
		fmt.Fprintln(os.Stderr, "hdcheck:", err)
		return 2
	}
	if o.worker {
		return work(o, only)
	}
	if p := openFirmware("/proc"); p != "" {
		fmt.Fprintf(os.Stderr, "hdcheck: the open firmware runs (%s). Switch the scope off, hold the Acquire key, switch it on: "+
			"the vendor firmware starts. Then start hdcheck again. Nothing was touched.\n", p)
		return 1
	}
	// One at a time: the name is free again when this process ends.
	lock, err := net.Listen("unix", "@"+lockName) //nolint:noctx // a lock, not a service: nobody connects
	if err != nil {
		fmt.Fprintln(os.Stderr, "hdcheck: it runs already:", err)
		return 1
	}
	defer func() { _ = lock.Close() }() // the process ends anyway
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "hdcheck:", err)
		return 1
	}
	cmd := exec.Command(exe, append([]string{"-worker"}, os.Args[1:]...)...) //nolint:gosec,noctx // G204: this program itself; the guardian ends it by signals
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	code, err := supervise(cmd, unitLimits, recoverUnit)
	if err != nil {
		fmt.Fprintln(os.Stderr, "hdcheck:", err)
	}
	return code
}

// lockName is the abstract socket that keeps a second copy away.
const lockName = "hdcheck"

// onlySet reads the -only flag.
// TRLC-LINKS: REQ-HD-020
func onlySet(s string) (map[string]bool, error) {
	set := map[string]bool{}
	for f := range strings.FieldsFuncSeq(strings.ToUpper(s), func(r rune) bool { return r == ',' || r == ' ' }) {
		known := false
		for _, c := range checks {
			known = known || c.id == f
		}
		if !known {
			return nil, fmt.Errorf("no check named %q", f)
		}
		set[f] = true
	}
	return set, nil
}

// openFirmware is the running program of the open firmware, "" for none:
// two programs must not drive the hardware, and its supervisor would start
// the app again.
// TRLC-LINKS: REQ-HD-020
func openFirmware(proc string) string {
	dirs, _ := filepath.Glob(proc + "/[0-9]*/cmdline")
	for _, d := range dirs {
		b, err := os.ReadFile(d) //nolint:gosec // G304: the glob's own names
		if err != nil {
			continue
		}
		arg0, _, _ := strings.Cut(string(b), "\x00")
		if strings.HasPrefix(arg0, hdguard.OpenDir+"/") && filepath.Base(arg0) != "hdcheck" {
			return arg0
		}
	}
	return ""
}

// recoverUnit is the guardian's: the worker is gone and left the hardware.
// It stops the acquisition and the sample DMA as the app's takeover does
// and restores the plane's registers.
// TRLC-LINKS: REQ-HD-020
func recoverUnit(why string) {
	fmt.Fprintf(os.Stderr, "hdcheck: %s; putting the registers back\n", why)
	b, err := board.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, "hdcheck:", err)
		return
	}
	defer func() { _ = b.Close() }() // the mappings end with the process anyway
	b.Quiesce()
	r := newRegisters(b.ACQ, b.MAP)
	r.do("guardian", writeRestore)
	platform.Mark("hdcheck recovered")
	note := fmt.Sprintf("hdcheck: %s. The guardian stopped the acquisition and put the registers back.\nThe result file beside this one holds what was finished before.\n", why)
	if where, err := store("hdcheck-stopped.txt", []byte(note)); err != nil {
		fmt.Fprintln(os.Stderr, "hdcheck:", err)
	} else {
		fmt.Fprintln(os.Stderr, "hdcheck: noted in", where)
	}
}

// work is the checking process.
// TRLC-LINKS: REQ-HD-020
func work(o options, only map[string]bool) int {
	send := messages(pipeTo(3))
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE)
	platform.Mark("hdcheck start")
	send(msgTaken)
	b, err := openScope(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "hdcheck:", err)
		if errors.Is(err, scopeboard.ErrNotTaken) {
			fmt.Fprintln(os.Stderr, "hdcheck: nothing was touched; the vendor firmware goes on")
			send(msgRestored)
		}
		return 1
	}
	mode, p := "with the owner", unitPace
	if o.auto {
		mode = "automatic"
	}
	if o.quick {
		p.touch, p.rest, p.answer = time.Second, 2*time.Second, 5*time.Second
		p.scene, p.least, p.scenes = 10*time.Second, 1, 1 // long enough for a record in the simulator
		mode += ", quick"
	}
	rep := newReport(mode)
	name := "hdcheck-" + rep.Started.UTC().Format("20060102-150405") + ".zip"
	where := ""
	r := newRunner(ctx, b, rep, p, o.auto, func() { send(msgBeat) }, func(rep *report) {
		w, err := saveReport(rep, name)
		if err != nil {
			fmt.Fprintln(os.Stderr, "hdcheck: result file:", err)
			return
		}
		where = w
	})
	r.step = func(what string) { fmt.Fprintln(os.Stderr, "hdcheck: check", what) }
	r.run(only)
	send(msgRestored)
	rep.End = "complete"
	if ctx.Err() != nil {
		rep.End = "stopped early"
	}
	r.update()
	fmt.Print(rep.text())
	fmt.Println("result file:", where)
	platform.Mark("hdcheck end")
	r.show(summary(rep, where))
	return 0
}

// pipeTo is the inherited descriptor fd, nil when it is not a pipe (the
// worker started by hand).
// TRLC-LINKS: REQ-HD-020
func pipeTo(fd uintptr) io.Writer {
	f := os.NewFile(fd, "guardian")
	if st, err := f.Stat(); err != nil || st.Mode()&os.ModeNamedPipe == 0 {
		return nil
	}
	return f
}

// stick is the USB stick's directory for our files, "" without one; the
// tests replace it.
var stick = func() (string, error) { return scopeboard.New(&platform.Log{}).Storage().Captures() }

// saveReport writes the result file: with the pictures to a USB stick,
// without them to the unit's user partition.
// TRLC-LINKS: REQ-HD-020
func saveReport(rep *report, name string) (string, error) {
	dir, err := stick()
	z, zerr := rep.zip(err == nil && dir != "")
	if zerr != nil {
		return "", zerr
	}
	return store(name, z)
}

// store writes a file to the stick, or to open/log on p12 through the
// write guard, and returns its path.
// TRLC-LINKS: REQ-HD-020
func store(name string, data []byte) (string, error) {
	if dir, err := stick(); err == nil && dir != "" {
		to := filepath.Join(dir, name)
		err := errors.Join(os.MkdirAll(dir, 0o755), writeSynced(to, data)) //nolint:gosec // G301: a stick's directory, for everyone
		if err == nil {
			return to, nil
		}
		fmt.Fprintln(os.Stderr, "hdcheck: the USB stick:", err)
	}
	to := filepath.Join(hdguard.FS.Root(), "open", "log", name)
	return to, errors.Join(hdguard.FS.MkdirAll(filepath.Dir(to)), hdguard.FS.WriteFile(to, data, 0o644))
}

// writeSynced writes a file through a temporary one and waits until it is
// on the medium: the owner pulls the stick or the plug next.
// TRLC-LINKS: REQ-HD-020
func writeSynced(to string, data []byte) error {
	f, err := os.Create(to + ".new") //nolint:gosec // G304: the stick's directory and our own name
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(to+".new", to)
}

// summary is the last page: the results, for a photograph too.
// TRLC-LINKS: REQ-HD-020
func summary(rep *report, where string) page {
	p := page{Title: "Unit check: " + rep.End}
	for _, c := range rep.Results {
		p.Lines = append(p.Lines, fmt.Sprintf("%s  %s: %s", c.ID, c.Title, c.Verdict))
	}
	p.Lines = append(p.Lines, "", "Result file: "+where,
		"Wait ten seconds, then switch the scope off and on: the vendor firmware starts as before.")
	return p
}

// The board the bench drives is the HAL's.
var _ hal.Board = (*scopeboard.Board)(nil)

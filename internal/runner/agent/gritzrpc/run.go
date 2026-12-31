package gritzrpc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/gritzapp/gritz/internal/x/lines"
)

const (
	// cancelGrace is how long a cancelled or failed run waits after
	// run/cancel before it sends SIGTERM to the agent's process group.
	cancelGrace = 10 * time.Second
	// exitGrace is how long the agent may keep running after it responded to
	// run/start before it is sent SIGTERM.
	exitGrace = 5 * time.Second
	// killGrace is how long SIGTERM has before SIGKILL, and how long stdout
	// and stderr are drained after the agent exits.
	killGrace = 5 * time.Second
	// maxLineInError bounds the invalid stdout line quoted in an error.
	maxLineInError = 256
)

// startID is the id of the only request gritz sends, run/start.
const startID = int64(1)

// Options configure one run of an agent process.
type Options struct {
	Command string
	Args    []string
	Dir     string
	Env     []string
	// Params are the encoded params of run/start.
	Params json.RawMessage
	// Log receives gritz's own lines about the run: warnings and errors.
	Log *slog.Logger
	// Stderr receives the agent's stderr as written.
	Stderr io.Writer
	// Notify handles a notification from the agent; nil treats every one as
	// unknown.
	Notify NotificationHandler

	// cancelGrace overrides the package's cancelGrace; tests shorten it.
	cancelGrace time.Duration
}

// NotificationHandler handles one notification and reports whether it knew
// the method.
type NotificationHandler func(ctx context.Context, method string, params json.RawMessage) bool

// Run spawns the agent, sends run/start and returns once the process has
// exited.
//
// One process runs per run. It receives one run/start request on stdin, may
// send notifications on stdout, and its response to run/start ends the run.
// When ctx is cancelled the agent is sent run/cancel and, if it does not exit
// in time, SIGTERM and then SIGKILL; the run then counts as cancelled whatever
// the agent answered.
func Run(ctx context.Context, opts Options) error {
	id := startID
	start := Message{JSONRPC: "2.0", ID: &id, Method: MethodRunStart, Params: opts.Params}
	grace := opts.cancelGrace
	if grace == 0 {
		grace = cancelGrace
	}

	// exec.Command, not CommandContext: cancellation is the two-stage stop
	// below, which exec's one-shot Cancel hook cannot express.
	cmd := exec.Command(opts.Command, opts.Args...)
	cmd.Dir = opts.Dir
	cmd.Env = opts.Env
	cmd.Stderr = opts.Stderr
	// Create a new process group so the stop reaches the agent's children.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Bounds Wait on the stderr copy when a child outlives the agent.
	cmd.WaitDelay = killGrace

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	// Stdout is an os.Pipe rather than cmd.StdoutPipe, whose read end Wait
	// closes on exit: the response may still be unread in the pipe by then.
	stdout, stdoutW, err := os.Pipe()
	if err != nil {
		return err
	}
	defer stdout.Close()
	cmd.Stdout = stdoutW
	err = cmd.Start()
	stdoutW.Close()
	if err != nil {
		return fmt.Errorf("failed to start gritzrpc agent: %w", err)
	}

	r := &run{log: opts.Log, notify: opts.Notify, stdin: stdin}
	// Take the write lock before anything else can send, so run/start is the
	// first message on stdin. The goroutine writing it releases the lock.
	r.mu.Lock()
	go func() {
		defer r.mu.Unlock()
		r.write(start)
	}()

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	lineCh := make(chan []byte)
	go func() {
		defer close(lineCh)
		for line, err := range lines.Read(stdout) {
			if err != nil {
				// Closed below after the drain deadline, or a real read error;
				// drain the rest either way so the agent never blocks on a full
				// pipe.
				if !errors.Is(err, os.ErrClosed) {
					opts.Log.Error("failed to read gritzrpc agent output", "err", err)
				}
				_, _ = io.Copy(io.Discard, stdout)
				return
			}
			lineCh <- line
		}
	}()

	pid := cmd.Process.Pid
	var (
		timer   *time.Timer
		timerC  <-chan time.Time
		onTimer func()
	)
	after := func(d time.Duration, f func()) {
		if timer != nil {
			timer.Stop()
		}
		timer = time.NewTimer(d)
		timerC = timer.C
		onTimer = f
	}
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	kill := func() {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
	term := func() {
		_ = syscall.Kill(-pid, syscall.SIGTERM)
		after(killGrace, kill)
	}
	// stopping is set once the process is being stopped, by its response or
	// by gritz, so the stop starts once.
	stopping := false
	stop := func() {
		if stopping {
			return
		}
		stopping = true
		go r.send(Message{JSONRPC: "2.0", Method: MethodRunCancel})
		after(grace, term)
	}

	ctxDone := ctx.Done()
	hasExited := false
	var waitErr error
	for lineCh != nil || !hasExited {
		select {
		case line, ok := <-lineCh:
			if !ok {
				lineCh = nil
				continue
			}
			responded := r.resp != nil
			r.handle(ctx, line)
			if r.fail != nil {
				stop()
			} else if !responded && r.resp != nil && !stopping {
				// The agent answered: close stdin so it knows to exit.
				stopping = true
				_ = stdin.Close()
				after(exitGrace, term)
			}
		case waitErr = <-exited:
			hasExited = true
			// The process is gone, so the stop is moot. Bound the drain of
			// stdout, which a child that inherited it may hold open.
			after(killGrace, func() { _ = stdout.Close() })
		case <-ctxDone:
			ctxDone = nil
			if !hasExited {
				stop()
			}
		case <-timerC:
			timerC = nil
			onTimer()
		}
	}

	if ctx.Err() != nil {
		return fmt.Errorf("gritzrpc agent cancelled: %w", ctx.Err())
	}
	if r.fail != nil {
		return r.fail
	}
	if r.resp == nil {
		return fmt.Errorf("gritzrpc agent exited without responding: %s", cmd.ProcessState)
	}
	if waitErr != nil {
		opts.Log.Warn("gritzrpc agent exited after responding", "err", waitErr)
	}
	if rpcErr := r.resp.Error; rpcErr != nil {
		if rpcErr.Data != nil {
			opts.Log.Error("gritzrpc agent failed", "err", rpcErr, "data", string(rpcErr.Data))
		}
		return fmt.Errorf("gritzrpc agent: %w", rpcErr)
	}
	return nil
}

// run is the state of one agent process.
type run struct {
	log    *slog.Logger
	notify NotificationHandler

	// mu serialises writes to stdin.
	mu    sync.Mutex
	stdin io.Writer

	// resp is the run/start response, once received.
	resp *Message
	// fail is set by the first invalid stdout line.
	fail error
}

// send writes msg to the agent's stdin.
func (r *run) send(msg Message) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.write(msg)
}

// write writes msg to the agent's stdin; r.mu must be held.
func (r *run) write(msg Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		panic(fmt.Sprintf("gritzrpc: marshal %s message: %v", msg.Method, err))
	}
	// A failed write means the agent closed stdin or exited; exit handling
	// reports the outcome.
	_, _ = r.stdin.Write(append(data, '\n'))
}

// handle processes one stdout line.
func (r *run) handle(ctx context.Context, line []byte) {
	var msg Message
	if err := json.Unmarshal(line, &msg); err != nil || msg.JSONRPC != "2.0" {
		if len(line) > maxLineInError {
			line = line[:maxLineInError]
		}
		if r.resp != nil || r.fail != nil {
			// The outcome is already decided; the line cannot change it.
			r.log.Warn("gritzrpc agent: invalid stdout line", "line", string(line))
			return
		}
		r.fail = fmt.Errorf("gritzrpc agent: invalid stdout line: %s", line)
		return
	}
	switch {
	case msg.Method != "" && msg.ID != nil:
		// gritz exposes no methods.
		go r.send(Message{
			JSONRPC: "2.0",
			ID:      msg.ID,
			Error: &Error{
				Code:    CodeMethodNotFound,
				Message: "method not found: " + msg.Method,
			},
		})
	case msg.Method != "":
		if r.notify == nil || !r.notify(ctx, msg.Method, msg.Params) {
			r.log.Warn("gritzrpc agent: unknown notification", "method", msg.Method)
		}
	case msg.ID == nil || *msg.ID != startID || r.resp != nil:
		r.log.Warn("gritzrpc agent: unexpected response", "line", string(line))
	default:
		r.resp = &msg
	}
}

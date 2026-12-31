package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gritzapp/gritz/internal/gritzclient"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc/gritzrpcv1"
	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc/gritzrpcv2"
	"github.com/gritzapp/gritz/internal/runner/eventfile"
	"github.com/gritzapp/gritz/internal/runner/logship"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// testTaskVersion is the version returned by setupDriver's GetTask mock. The
// driver reads it once at the top of Run and stamps it on every runner event.
const testTaskVersion = 7

// setupDriver writes cfg for task 1 in a temporary config dir and returns a
// driver backed by an empty event file and a mock client whose
// SubmitRunnerEvents always acks.
func setupDriver(t *testing.T, cfg *Config) (*Driver, *gritzclient.ClientMock) {
	t.Helper()
	store := ConfigStore(t.TempDir())
	assert.NilError(t, store.Save(1, cfg))
	events, err := eventfile.Open(filepath.Join(t.TempDir(), "events.jsonl"))
	assert.NilError(t, err)
	mock := &gritzclient.ClientMock{
		SubmitRunnerEventsFunc: func(_ context.Context, req *gritzv1.SubmitRunnerEventsRequest) (*gritzv1.SubmitRunnerEventsResponse, error) {
			return &gritzv1.SubmitRunnerEventsResponse{}, nil
		},
		// run() forks on shell_session; an empty one takes the normal agent path.
		GetTaskFunc: func(_ context.Context, req *gritzv1.GetTaskRequest) (*gritzv1.GetTaskResponse, error) {
			return &gritzv1.GetTaskResponse{
				Task: &gritzv1.Task{Id: req.Id, Version: testTaskVersion},
			}, nil
		},
		// A first (non-wake) run fetches the task's standing links for the prompt.
		ListLinksFunc: func(_ context.Context, req *gritzv1.ListLinksRequest) (*gritzv1.ListLinksResponse, error) {
			return &gritzv1.ListLinksResponse{}, nil
		},
	}
	// Log is required; tests that don't inspect output use the discard log,
	// and those that do replace it with a file-backed one.
	return &Driver{TaskID: 1, Client: mock, Log: DiscardDriverLog, Config: store, Events: events}, mock
}

// message returns a message event with id, text and actor.
func message(id int64, text string, actor model.Actor) *gritzv1.Event {
	return &gritzv1.Event{
		Id:      id,
		Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{Text: text, Actor: &gritzv1.Actor{Kind: actor.Kind, Name: actor.Name}}},
	}
}

// runPrompt runs driver once with a fresh log file and returns the prompt the
// dummy agent logged.
func runPrompt(t *testing.T, driver *Driver) string {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "log")
	driver.Log = OpenDriverLog(logPath, nil)
	assert.NilError(t, driver.Run(t.Context()))
	assert.NilError(t, driver.Log.Close())
	got, err := os.ReadFile(logPath)
	assert.NilError(t, err)
	_, prompt, ok := strings.Cut(string(got), "dummy agent received prompt")
	assert.Assert(t, ok, "no prompt in log: %s", got)
	return prompt
}

func TestDriverRun_PromptFromEventFile(t *testing.T) {
	t.Parallel()
	// Arrange - the first run's file holds a message of every actor kind and a
	// command event
	driver, _ := setupDriver(t, &Config{Type: TypeDummy})
	_, err := driver.Events.Append([]*gritzv1.Event{
		message(6, "user-message", model.UserActor("alice")),
		message(7, "router-message", model.RouterActor),
		message(8, "runner-message", model.RunnerActor),
		message(9, "unspecified-message", model.Actor{}),
		message(10, "task-reply", model.TaskActor),
		{Id: 11, Payload: &gritzv1.Event_Command{Command: &gritzv1.CommandPayload{Command: gritzv1.TaskCommand_START}}},
	})
	assert.NilError(t, err)

	// Act - the first run
	first := runPrompt(t, driver)

	// Assert - the brief carries the inbound messages by their actor (the log quotes the prompt, so its newlines read \n), but
	// not the task's own reply, and the cursor is the last stored event, of
	// any type
	assert.Assert(t, cmp.Contains(first, "### Message from alice — 1970-01-01 00:00 UTC\\nuser-message"))
	assert.Assert(t, cmp.Contains(first, "### Message from trigger — 1970-01-01 00:00 UTC\\nrouter-message"))
	assert.Assert(t, cmp.Contains(first, "### Message — 1970-01-01 00:00 UTC\\nrunner-message"))
	assert.Assert(t, cmp.Contains(first, "### Message — 1970-01-01 00:00 UTC\\nunspecified-message"))
	assert.Assert(t, !strings.Contains(first, "task-reply"), "brief carries the task's reply: %s", first)
	cfg, err := driver.Config.Load(1)
	assert.NilError(t, err)
	assert.Equal(t, cfg.PromptedEventID, int64(11))

	// Arrange - a message committed late is stored after the prompted events,
	// with an id below them
	_, err = driver.Events.Append([]*gritzv1.Event{message(4, "late-message", model.UserActor("bob"))})
	assert.NilError(t, err)

	// Act - the wake
	wake := runPrompt(t, driver)

	// Assert - the wake carries only the late message
	assert.Assert(t, cmp.Contains(wake, "late-message"))
	assert.Assert(t, !strings.Contains(wake, "user-message"), "wake re-prompted an event: %s", wake)
	cfg, err = driver.Config.Load(1)
	assert.NilError(t, err)
	assert.Equal(t, cfg.PromptedEventID, int64(4))
}

func TestDriverRun_PromptLinkKinds(t *testing.T) {
	t.Parallel()
	// Arrange - the task's agent has a link kind
	driver, mock := setupDriver(t, &Config{Type: TypeDummy})
	mock.ListLinksFunc = func(_ context.Context, req *gritzv1.ListLinksRequest) (*gritzv1.ListLinksResponse, error) {
		return &gritzv1.ListLinksResponse{
			Kinds: []*gritzv1.AgentLink{{Type: "github.pr", Kind: "owned-pr", Claim: "pr-owner"}},
		}, nil
	}
	_, err := driver.Events.Append([]*gritzv1.Event{message(5, "do the thing", model.UserActor("alice"))})
	assert.NilError(t, err)

	// Act
	prompt := runPrompt(t, driver)

	// Assert - the brief lists it
	assert.Assert(t, cmp.Contains(prompt, "- `owned-pr`: github.pr, claim `pr-owner`"))
}

func TestDriverRun_PromptedEventNotAdvancedOnError(t *testing.T) {
	t.Parallel()
	// Arrange - a run whose agent errors. The read advances the cursor in
	// memory, but a failed run must leave the saved cursor untouched
	// (at-least-once: the next run reads from the same position).
	driver, _ := setupDriver(t, &Config{
		Type:  TypeDummy,
		Dummy: &DummyOptions{Error: "dummy agent failed on purpose"},
	})
	_, err := driver.Events.Append([]*gritzv1.Event{message(1, "do the thing", model.UserActor("alice"))})
	assert.NilError(t, err)

	// Act - the driver reports the failure and exits 0, but the run did not succeed.
	assert.NilError(t, driver.Run(t.Context()))

	// Assert - the cursor was NOT advanced past its pre-run value.
	cfg, err := driver.Config.Load(1)
	assert.NilError(t, err)
	assert.Equal(t, cfg.PromptedEventID, int64(0))
}

func TestDriverRun_SetupCommandError(t *testing.T) {
	t.Parallel()
	// Arrange
	driver, mock := setupDriver(t, &Config{
		Type:     TypeDummy,
		Commands: []Command{{Run: "false", Attempts: 1}},
	})

	// Act
	err := driver.Run(t.Context())

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t,
		mock.SubmittedRunnerEvents(),
		[]*gritzv1.RunnerEvent{
			{TaskId: 1, Version: testTaskVersion, Event: "started"},
			{TaskId: 1, Version: testTaskVersion, Event: "failed", Reason: "setup command 0 failed: exit status 1"},
		},
		protocmp.Transform(),
	)
}

func TestDriverRun_SetupCommandRetried(t *testing.T) {
	t.Parallel()
	// Arrange - a command that fails until its marker file exists
	marker := filepath.Join(t.TempDir(), "marker")
	driver, mock := setupDriver(t, &Config{
		Type: TypeDummy,
		Commands: []Command{{
			Run:      "if [ -e " + marker + " ]; then echo attempt-ok; else touch " + marker + "; echo attempt-failed; false; fi",
			Attempts: 3,
			Delay:    time.Millisecond,
		}},
	})
	logPath := filepath.Join(t.TempDir(), "log")
	driver.Log = OpenDriverLog(logPath, nil)
	t.Cleanup(func() { _ = driver.Log.Close() })

	// Act
	err := driver.Run(t.Context())

	// Assert - the second attempt succeeds and the run goes on to the agent
	assert.NilError(t, err)
	assert.DeepEqual(t,
		mock.SubmittedRunnerEvents(),
		[]*gritzv1.RunnerEvent{
			{TaskId: 1, Version: testTaskVersion, Event: "started"},
			{TaskId: 1, Version: testTaskVersion, Event: "stopped"},
		},
		protocmp.Transform(),
	)
	cfg, err := driver.Config.Load(1)
	assert.NilError(t, err)
	assert.Equal(t, cfg.SetupCommandsCompleted, 1)
	got, err := os.ReadFile(logPath)
	assert.NilError(t, err)
	assert.Assert(t, cmp.Regexp(`(?s)attempt-failed.*Setup command failed, retrying.*attempt=1 attempts=3.*attempt-ok`, string(got)))
}

func TestDriverRun_SetupCommandAttemptsExhausted(t *testing.T) {
	t.Parallel()
	// Arrange - a command that always fails, printing its attempt number
	counter := filepath.Join(t.TempDir(), "counter")
	driver, mock := setupDriver(t, &Config{
		Type: TypeDummy,
		Commands: []Command{{
			Run:      "echo x >> " + counter + "; echo attempt-$(wc -l < " + counter + "); false",
			Attempts: 3,
			Delay:    time.Millisecond,
		}},
	})
	logPath := filepath.Join(t.TempDir(), "log")
	driver.Log = OpenDriverLog(logPath, nil)
	t.Cleanup(func() { _ = driver.Log.Close() })

	// Act
	err := driver.Run(t.Context())

	// Assert - the reason names the attempts
	assert.NilError(t, err)
	assert.DeepEqual(t,
		mock.SubmittedRunnerEvents(),
		[]*gritzv1.RunnerEvent{
			{TaskId: 1, Version: testTaskVersion, Event: "started"},
			{TaskId: 1, Version: testTaskVersion, Event: "failed", Reason: "setup command 0 failed after 3 attempts: exit status 1"},
		},
		protocmp.Transform(),
	)
	cfg, err := driver.Config.Load(1)
	assert.NilError(t, err)
	assert.Equal(t, cfg.SetupCommandsCompleted, 0)

	// Assert - every attempt's output is in the log, each failed one but the
	// last followed by the retry line
	got, err := os.ReadFile(logPath)
	assert.NilError(t, err)
	assert.Assert(t, cmp.Regexp(`(?s)attempt-1.*attempt=1 attempts=3.*attempt-2.*attempt=2 attempts=3.*attempt-3`, string(got)))
	assert.Equal(t, strings.Count(string(got), "Setup command failed, retrying"), 2)
}

func TestDriverRun_SetupCommandStoppedDuringDelay(t *testing.T) {
	t.Parallel()
	// Arrange - a failing command with a delay far longer than the test
	counter := filepath.Join(t.TempDir(), "counter")
	driver, mock := setupDriver(t, &Config{
		Type: TypeDummy,
		Commands: []Command{{
			Run:      "echo x >> " + counter + "; false",
			Attempts: 3,
			Delay:    time.Hour,
		}},
	})
	logPath := filepath.Join(t.TempDir(), "log")
	driver.Log = OpenDriverLog(logPath, nil)
	t.Cleanup(func() { _ = driver.Log.Close() })
	ctx, cancel := context.WithCancelCause(t.Context())
	// Stop the run once the driver logs the retry, i.e. while it waits.
	go func() {
		for {
			got, _ := os.ReadFile(logPath)
			if strings.Contains(string(got), "Setup command failed, retrying") {
				cancel(ErrStop)
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()

	// Act
	err := driver.Run(ctx)

	// Assert - the run is stopped without another attempt
	assert.NilError(t, err)
	assert.DeepEqual(t,
		mock.SubmittedRunnerEvents(),
		[]*gritzv1.RunnerEvent{
			{TaskId: 1, Version: testTaskVersion, Event: "started"},
			{TaskId: 1, Version: testTaskVersion, Event: "stopped"},
		},
		protocmp.Transform(),
	)
	attempts, err := os.ReadFile(counter)
	assert.NilError(t, err)
	assert.Equal(t, string(attempts), "x\n")
}

func TestDriverRun_StartedSubmitError(t *testing.T) {
	t.Parallel()
	// Arrange
	driver, mock := setupDriver(t, &Config{Type: TypeDummy})
	mock.SubmitRunnerEventsFunc = func(_ context.Context, req *gritzv1.SubmitRunnerEventsRequest) (*gritzv1.SubmitRunnerEventsResponse, error) {
		return nil, errors.New("server unreachable")
	}

	// Act
	err := driver.Run(t.Context())

	// Assert
	assert.ErrorContains(t, err, "failed to submit started event")
}

func TestDriverRun_FailedSubmitError(t *testing.T) {
	t.Parallel()
	// Arrange
	driver, mock := setupDriver(t, &Config{
		Type:  TypeDummy,
		Dummy: &DummyOptions{Commands: []string{"false"}},
	})
	mock.SubmitRunnerEventsFunc = func(_ context.Context, req *gritzv1.SubmitRunnerEventsRequest) (*gritzv1.SubmitRunnerEventsResponse, error) {
		if req.Events[0].Event == "failed" {
			return nil, errors.New("server unreachable")
		}
		return &gritzv1.SubmitRunnerEventsResponse{}, nil
	}

	// Act
	err := driver.Run(t.Context())

	// Assert - both the agent error and the lost report surface
	assert.ErrorContains(t, err, "dummy command failed")
	assert.ErrorContains(t, err, "failed to submit failed event")
}

func TestDriverRun_GetTaskError(t *testing.T) {
	t.Parallel()
	// Arrange - GetTask (hoisted to the top of Run) fails before any event
	driver, mock := setupDriver(t, &Config{Type: TypeDummy})
	mock.GetTaskFunc = func(_ context.Context, req *gritzv1.GetTaskRequest) (*gritzv1.GetTaskResponse, error) {
		return nil, errors.New("server unreachable")
	}

	// Act
	err := driver.Run(t.Context())

	// Assert - the error is returned and no events were emitted; the runner's
	// TaskRunner.Run backstop reports the lost run via the non-zero exit code.
	assert.ErrorContains(t, err, "failed to get task")
	assert.Assert(t, cmp.Len(mock.SubmittedRunnerEvents(), 0))
}

func TestDriverRun_SetupCommandOutputTeed(t *testing.T) {
	t.Parallel()
	// Arrange - a setup command that writes to stdout and stderr then fails,
	// with the driver teeing into a real append-only log file.
	driver, _ := setupDriver(t, &Config{
		Type:     TypeDummy,
		Commands: []Command{{Run: "echo out-marker; echo err-marker >&2; false", Attempts: 1}},
	})
	logPath := filepath.Join(t.TempDir(), "log")
	driver.Log = OpenDriverLog(logPath, nil)
	t.Cleanup(func() { _ = driver.Log.Close() })

	// Act
	assert.NilError(t, driver.Run(t.Context()))

	// Assert - the failing command's stdout and stderr land in the log next to
	// the setup-failure the operator would otherwise see with no output.
	got, err := os.ReadFile(logPath)
	assert.NilError(t, err)
	assert.Assert(t, cmp.Contains(string(got), "out-marker"))
	assert.Assert(t, cmp.Contains(string(got), "err-marker"))
}

func TestDriverRun_ShipsLogToServer(t *testing.T) {
	t.Parallel()
	// Arrange - a failing dummy agent teeing into a real append-only log file
	// with a shipper spliced into the sink, wired as the command does in
	// production. The shipper's background sender is deliberately left
	// unstarted, so the only thing that ships anything is Run's own end-of-run
	// flush — which is what is under test.
	driver, mock := setupDriver(t, &Config{
		Type:  TypeDummy,
		Dummy: &DummyOptions{Error: "dummy agent failed on purpose"},
	})
	mock.AppendLogChunkFunc = func(_ context.Context, _ *gritzv1.AppendLogChunkRequest) (*gritzv1.AppendLogChunkResponse, error) {
		return &gritzv1.AppendLogChunkResponse{}, nil
	}
	logPath := filepath.Join(t.TempDir(), "log")
	driver.Log = OpenDriverLog(logPath, logship.New(mock, logship.Options{TaskID: 1}))
	t.Cleanup(func() { _ = driver.Log.Close() })
	// A line emitted before the run, while the version is still unknown.
	_, err := io.WriteString(driver.Log.Sink(), "preamble\n")
	assert.NilError(t, err)

	// Act
	assert.NilError(t, driver.Run(t.Context()))

	// Assert - the server received /gritz/log byte for byte, including the
	// terminal failure line the flush deliberately runs after.
	file, err := os.ReadFile(logPath)
	assert.NilError(t, err)
	assert.Assert(t, cmp.Contains(string(file), "task failed"))
	assert.Equal(t, mock.ShippedLog(), string(file))

	// Assert - chunks are stamped with the version current when the drain cut
	// them. Nothing drained before StartRun here, so the pre-run preamble
	// shares the run's first chunk and is stamped with it.
	chunks := mock.AppendedLogChunks()
	assert.Assert(t, strings.HasPrefix(string(chunks[0].GetData()), "preamble\n"))
	assert.Assert(t, cmp.Contains(string(chunks[0].GetData()), "run version="))
	for _, chunk := range chunks {
		assert.Equal(t, chunk.GetVersion(), int64(testTaskVersion))
	}
}

// TestDriverRun_MasksSecretsInShippedLog asserts the declared secret's value
// reaches /gritz/log raw but never leaves the sandbox: the shipped copy carries
// only the marker. The setup command echoes the value the way a failed
// authenticated clone or a `set -x` step would.
func TestDriverRun_MasksSecretsInShippedLog(t *testing.T) {
	t.Parallel()
	// Arrange
	const secret = "ghp_S3CR3TV4LU3"
	driver, mock := setupDriver(t, &Config{
		Type:     TypeDummy,
		Commands: []Command{{Run: "echo cloning with " + secret, Attempts: 1}},
	})
	mock.AppendLogChunkFunc = func(_ context.Context, _ *gritzv1.AppendLogChunkRequest) (*gritzv1.AppendLogChunkResponse, error) {
		return &gritzv1.AppendLogChunkResponse{}, nil
	}
	logPath := filepath.Join(t.TempDir(), "log")
	driver.Log = OpenDriverLog(logPath, logship.New(mock, logship.Options{
		TaskID:  1,
		Secrets: map[string]string{"GH_TOKEN": secret},
	}))

	// Act - Close as the driver command defers it, draining the shipper
	assert.NilError(t, driver.Run(t.Context()))
	assert.NilError(t, driver.Log.Close())

	// Assert - the in-sandbox log keeps full fidelity
	file, err := os.ReadFile(logPath)
	assert.NilError(t, err)
	assert.Assert(t, cmp.Contains(string(file), secret))

	// Assert - the server got the same lines with the value masked
	shipped := mock.ShippedLog()
	assert.Assert(t, cmp.Contains(shipped, "cloning with [gritz:masked GH_TOKEN]"))
	assert.Assert(t, !strings.Contains(shipped, secret), "shipped log leaked the secret")
}

// gritzRPCRun is the result of runGritzRPC: the raw run/start params the
// test agent recorded and the driver log.
type gritzRPCRun struct {
	params []byte
	log    string
}

// runGritzRPC runs the test binary as the ok gritzrpc agent speaking protocol,
// with the gritz MCP server, a message from alice, an external event and the
// links ListLinks returns: an enabled one and a disabled one. started makes it
// a resumed run.
func runGritzRPC(t *testing.T, protocol int, started bool) gritzRPCRun {
	t.Helper()
	exe, err := os.Executable()
	assert.NilError(t, err)
	out := filepath.Join(t.TempDir(), "start.json")
	driver, mock := setupDriver(t, &Config{
		Type:       TypeGritzRPC,
		Cwd:        gritzRPCCwd,
		McpServers: map[string]McpServer{"gritz": gritzRPCMcpServer},
		GritzRPC:   &GritzRPCOptions{Command: exe, Protocol: protocol},
		Started:    started,
	})
	driver.Env = []string{"GRITZRPC_TEST_AGENT=ok", "GRITZRPC_TEST_OUT=" + out}
	mock.ListLinksFunc = func(_ context.Context, req *gritzv1.ListLinksRequest) (*gritzv1.ListLinksResponse, error) {
		return &gritzv1.ListLinksResponse{Links: []*gritzv1.TaskLink{
			{Id: 881, TaskId: 1, Relevance: "PR", Url: "https://github.com/acme/repo/pull/1", Kind: "github.pr", Title: "Bump"},
			{
				Id: 882, TaskId: 1, Relevance: "Old PR", Url: "https://github.com/acme/repo/pull/2", Kind: "github.pr",
				DisabledAt: timestamppb.Now(),
			},
		}}, nil
	}
	msg := message(5, "do the thing", model.UserActor("alice"))
	msg.CreatedAt = timestamppb.New(gritzRPCCreatedAt)
	external := &gritzv1.Event{
		Id:        6,
		CreatedAt: timestamppb.New(gritzRPCCreatedAt),
		Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
			Url:     "https://github.com/acme/repo/pull/1#discussion_r1",
			Source:  "github",
			Type:    "pull_request_review_comment",
			Details: map[string]string{"path": "main.go"},
		}},
	}
	_, err = driver.Events.Append([]*gritzv1.Event{msg, external})
	assert.NilError(t, err)
	logPath := filepath.Join(t.TempDir(), "log")
	driver.Log = OpenDriverLog(logPath, nil)

	assert.NilError(t, driver.Run(t.Context()))
	assert.NilError(t, driver.Log.Close())

	assert.DeepEqual(t,
		mock.SubmittedRunnerEvents(),
		[]*gritzv1.RunnerEvent{
			{TaskId: 1, Version: testTaskVersion, Event: "started"},
			{TaskId: 1, Version: testTaskVersion, Event: "stopped"},
		},
		protocmp.Transform(),
	)
	params, err := os.ReadFile(out)
	assert.NilError(t, err)
	log, err := os.ReadFile(logPath)
	assert.NilError(t, err)
	return gritzRPCRun{params: params, log: string(log)}
}

const gritzRPCCwd = "/"

var (
	gritzRPCCreatedAt = time.Date(2026, 11, 2, 19, 50, 0, 0, time.UTC)
	gritzRPCMcpServer = McpServer{Type: "stdio", Command: "gritz", Args: []string{"tool", "agent-mcp"}}
)

// gritzRPCEventsV2 are the v2 events runGritzRPC's agent receives.
var gritzRPCEventsV2 = []gritzrpcv2.Event{
	{
		ID: 5, CreatedAt: gritzRPCCreatedAt, Type: gritzrpcv2.EventTypeMessage,
		Message: &gritzrpcv2.Message{Text: "do the thing", From: &gritzrpcv2.From{Kind: model.ActorKindUser, Name: "alice"}},
	},
	{
		ID: 6, CreatedAt: gritzRPCCreatedAt, Type: gritzrpcv2.EventTypeExternal,
		External: &gritzrpcv2.External{
			Source:  "github",
			Type:    "pull_request_review_comment",
			URL:     "https://github.com/acme/repo/pull/1#discussion_r1",
			Details: map[string]string{"path": "main.go"},
		},
	},
}

func TestDriverRun_GritzRPC(t *testing.T) {
	t.Parallel()

	// Act - a first run, on the default protocol
	run := runGritzRPC(t, 0, false)

	// Assert - the agent received v2 params: the message with its author, the
	// external event, the enabled links, its cwd and the MCP servers
	var got gritzrpcv2.StartParams
	assert.NilError(t, json.Unmarshal(run.params, &got))
	assert.DeepEqual(t,
		got,
		gritzrpcv2.StartParams{
			ProtocolVersion: 2,
			Cwd:             gritzRPCCwd,
			Task:            gritzrpcv2.Task{ID: 1, Variables: map[string]string{}},
			Events:          gritzRPCEventsV2,
			Links: []gritzrpcv2.Link{
				{ID: 881, Kind: "github.pr", URL: "https://github.com/acme/repo/pull/1", Title: "Bump", Relevance: "PR"},
			},
			McpServers: map[string]gritzrpcv2.McpServer{"gritz": gritzrpcv2.McpServer(gritzRPCMcpServer)},
		},
	)
	params := string(run.params)
	assert.Assert(t, cmp.Contains(params, `{"id":5,"createdAt":"2026-11-02T19:50:00Z","type":"message","message":{"text":"do the thing","from":{"kind":"user","name":"alice"}}}`))
	assert.Assert(t, cmp.Contains(params, `"links":[{"id":881,`))
	// v2 has no log method: the agent's log notification is unknown
	assert.Assert(t, cmp.Contains(run.log, `level=WARN msg="gritzrpc agent: unknown notification" method=log`))
	assert.Assert(t, !strings.Contains(run.log, "step finished"))
}

func TestDriverRun_GritzRPCResume(t *testing.T) {
	t.Parallel()

	// Act - a resumed run, on protocol 2
	run := runGritzRPC(t, 2, true)

	// Assert - the events, and no links
	var got gritzrpcv2.StartParams
	assert.NilError(t, json.Unmarshal(run.params, &got))
	assert.DeepEqual(t,
		got,
		gritzrpcv2.StartParams{
			ProtocolVersion: 2,
			Resume:          true,
			Cwd:             gritzRPCCwd,
			Task:            gritzrpcv2.Task{ID: 1, Variables: map[string]string{}},
			Events:          gritzRPCEventsV2,
			McpServers:      map[string]gritzrpcv2.McpServer{"gritz": gritzrpcv2.McpServer(gritzRPCMcpServer)},
		},
	)
	var raw map[string]json.RawMessage
	assert.NilError(t, json.Unmarshal(run.params, &raw))
	_, ok := raw["links"]
	assert.Assert(t, !ok, "links sent on a resumed run: %s", run.params)
}

func TestDriverRun_GritzRPCProtocolV1(t *testing.T) {
	t.Parallel()

	// Act - a first run, on protocol 1
	run := runGritzRPC(t, 1, false)

	// Assert - the agent received v1 params: the message as an instruction,
	// the external event, the enabled links, its cwd and the MCP servers
	var got gritzrpcv1.StartParams
	assert.NilError(t, json.Unmarshal(run.params, &got))
	assert.DeepEqual(t,
		got,
		gritzrpcv1.StartParams{
			ProtocolVersion: 1,
			Cwd:             gritzRPCCwd,
			Task:            gritzrpcv1.Task{ID: 1, Version: testTaskVersion},
			Events: []gritzrpcv1.Event{
				{ID: 5, CreatedAt: "2026-11-02T19:50:00Z", Instruction: &gritzrpcv1.Instruction{Text: "do the thing"}},
				{ID: 6, CreatedAt: "2026-11-02T19:50:00Z", External: &gritzrpcv1.External{
					URL:     "https://github.com/acme/repo/pull/1#discussion_r1",
					Details: map[string]string{"path": "main.go"},
					Source:  "github",
					Type:    "pull_request_review_comment",
				}},
			},
			Links: []gritzrpcv1.Link{
				{ID: 881, TaskID: 1, Relevance: "PR", URL: "https://github.com/acme/repo/pull/1", Kind: "github.pr", Title: "Bump"},
			},
			McpServers: map[string]gritzrpcv1.McpServer{"gritz": gritzrpcv1.McpServer(gritzRPCMcpServer)},
		},
	)
	assert.Assert(t, cmp.Contains(string(run.params), `"id":"5"`), "ids are JSON strings: %s", run.params)
	// The agent's log line reached the driver log
	assert.Assert(t, cmp.Contains(run.log, `level=WARN msg="step finished" agent=gritzrpc ms=1532 step=plan`))
}

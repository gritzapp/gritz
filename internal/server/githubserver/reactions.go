package githubserver

import (
	"context"
	"encoding/json"
	"time"

	"github.com/riverqueue/river"
	"github.com/shurcooL/githubv4"

	"github.com/gritzapp/gritz/internal/server/eventqueue"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/x/githubx"
)

const (
	// reactionMaxAttempts is a reaction job's retry budget. With River's
	// default backoff (attempt^4 seconds) the last attempt runs about 6
	// minutes after the first; a later reaction is noise.
	reactionMaxAttempts = 5
	// reactionTimeout caps each attempt: a token mint and one GraphQL call.
	reactionTimeout = 30 * time.Second
)

// ReactionArgs adds one reaction to one GitHub node, as the App's
// installation. It is unique by its installation, node and content, so the
// orgs one event reaches through a shared installation react once.
type ReactionArgs struct {
	// OrgID is the org whose routing earned the reaction.
	OrgID          int64                    `json:"org_id"`
	InstallationID int64                    `json:"installation_id" river:"unique"`
	NodeID         string                   `json:"node_id" river:"unique"`
	Content        githubv4.ReactionContent `json:"content" river:"unique"`
}

// Kind names the job kind.
func (ReactionArgs) Kind() string { return "github_reaction" }

// InsertOpts puts reaction jobs on the reactions queue, unique by their args,
// with their retry budget.
func (ReactionArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:       eventqueue.QueueReactions,
		MaxAttempts: reactionMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true},
	}
}

// OutcomeHook inserts the reaction a routed GitHub event earns, in the
// routing transaction, so the reaction job exists exactly when the routing
// commits.
//
// Every reactable GitHub event carries the global node ID of its reactable
// target in GitHubMeta.NodeID: the comment for comment events, the review
// summary for review submissions, the issue or PR for assignments. A created
// task earns 🚀 and a woken task 👀. Anything else stays silent: a trigger that
// yielded is passive by design, so reacting to it would just be noise. An
// event with no reactable target earns nothing, and neither does one with no
// Meta: a test event fired from TestEvent carries none.
func (s *Server) OutcomeHook(ctx context.Context, tx *taskservice.Tx, o eventrouter.RouteOutcome) error {
	if len(o.Input.Meta) == 0 {
		return nil
	}
	var meta GitHubMeta
	if err := json.Unmarshal(o.Input.Meta, &meta); err != nil {
		return err
	}
	if meta.NodeID == "" {
		return nil
	}
	var content githubv4.ReactionContent
	switch {
	case o.Created():
		content = githubv4.ReactionContentRocket
	case o.Woke():
		content = githubv4.ReactionContentEyes
	default:
		return nil
	}
	return s.events.InsertTx(ctx, tx.SQL(), ReactionArgs{
		OrgID:          o.OrgID,
		InstallationID: meta.InstallationID,
		NodeID:         meta.NodeID,
		Content:        content,
	}, nil)
}

// ReactionWorker adds reactions as the App's installation.
type ReactionWorker struct {
	river.WorkerDefaults[ReactionArgs]
	tokens *githubx.AppTokenCache
}

// ReactionWorker returns the worker for the reaction jobs OutcomeHook inserts.
func (s *Server) ReactionWorker() *ReactionWorker {
	return &ReactionWorker{tokens: s.tokens}
}

// Work adds the reaction over the GraphQL addReaction mutation, which accepts
// any reactable node. The client is authenticated as the installation's bot,
// so the reaction is attributed to the App, and the token cache spares
// retries and later reactions a new token. An error is left to River's
// retries.
func (w *ReactionWorker) Work(ctx context.Context, job *river.Job[ReactionArgs]) error {
	client := githubv4.NewClient(w.tokens.Client(job.Args.InstallationID))
	return githubx.AddReaction(ctx, client, job.Args.NodeID, job.Args.Content)
}

// Timeout caps each attempt.
func (w *ReactionWorker) Timeout(*river.Job[ReactionArgs]) time.Duration { return reactionTimeout }

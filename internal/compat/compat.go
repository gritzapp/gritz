// Package compat holds the compat numbers of gritz's client components and
// the server's check of the Gritz-Compat request header.
package compat

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/version"
)

// Component names a kind of gritz client.
type Component string

const (
	CLI    Component = "cli"    // the CLI commands, gritz mcp, gritz notify
	Runner Component = "runner" // gritz runner
	Driver Component = "driver" // gritz driver and the in-sandbox tools
)

// Level is a component's compat numbers.
type Level struct {
	// Current is the number this build speaks.
	Current int
	// Min is the oldest number accepted from that component.
	Min int
}

// Levels holds every component's numbers. The PR that makes an incompatible
// change bumps Current and Min of every component that uses what it breaks.
var Levels = map[Component]Level{
	CLI:    {Current: 1, Min: 1},
	Runner: {Current: 1, Min: 1},
	Driver: {Current: 1, Min: 1},
}

// Compat is a component and its compat number, written "driver/3".
type Compat struct {
	Component Component
	Number    int
}

// Current returns c's current compat value, e.g. driver/3.
func Current(c Component) Compat {
	return Compat{Component: c, Number: Levels[c].Current}
}

// Parse parses "<component>/<number>"; an unknown component or a number that
// is not a decimal integer is an error.
func Parse(s string) (Compat, error) {
	name, num, ok := strings.Cut(s, "/")
	if !ok {
		return Compat{}, fmt.Errorf("malformed gritz compat %q: want <component>/<number>", s)
	}
	c := Component(name)
	if _, ok := Levels[c]; !ok {
		return Compat{}, fmt.Errorf("malformed gritz compat %q: unknown component %q", s, name)
	}
	n, err := strconv.Atoi(num)
	if err != nil || strings.TrimLeft(num, "0123456789") != "" {
		return Compat{}, fmt.Errorf("malformed gritz compat %q: number %q is not a decimal integer", s, num)
	}
	return Compat{Component: c, Number: n}, nil
}

// String returns "<component>/<number>".
func (c Compat) String() string {
	return fmt.Sprintf("%s/%d", c.Component, c.Number)
}

// Check returns an error when c is below its component's minimum.
func (c Compat) Check() error {
	minimum := Levels[c.Component].Min
	if c.Number >= minimum {
		return nil
	}
	return fmt.Errorf("this gritz client (%s) is too old for the server (%s, requires %s): upgrade gritz",
		c, version.String(), Compat{Component: c.Component, Number: minimum})
}

// Header is the request header carrying the client's Compat.
const Header = "Gritz-Compat"

// UserAgent returns the User-Agent for c, e.g. "gritz/v5.6.0 (cli)".
func UserAgent(c Component) string {
	return fmt.Sprintf("gritz/%s (%s)", version.String(), c)
}

// SetHeaders sets Gritz-Compat and User-Agent on h for a client of
// component c.
func SetHeaders(h http.Header, c Component) {
	h.Set(Header, Current(c).String())
	h.Set("User-Agent", UserAgent(c))
}

// Check applies the server's rule to a request's headers: it returns an
// error for a Gritz-Compat below its component's minimum, a malformed
// header, or a gritz binary released before clients sent the header, and
// nil otherwise, including for any other request without the header.
func Check(h http.Header) error {
	v := h.Get(Header)
	if v == "" {
		// TODO: remove once gritz binaries released before Gritz-Compat are
		// gone. They send connect-go's default User-Agent, so this rejects
		// any connect-go client that doesn't set its own User-Agent, not
		// only gritz.
		if strings.HasPrefix(h.Get("User-Agent"), "connect-go/") {
			return fmt.Errorf("this gritz client is too old for the server (%s, requires a client that sends %s): upgrade gritz",
				version.String(), Header)
		}
		return nil
	}
	c, err := Parse(v)
	if err != nil {
		return err
	}
	return c.Check()
}

// Middleware answers 400 with Check's message to a request that fails Check.
// It guards the server's routes outside the Connect API that gritz binaries
// call, and must run before any SSE stream or WebSocket upgrade starts so the
// client can read the response.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := Check(r.Header); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ServerInterceptor rejects Connect requests that fail Check with a
// FailedPrecondition carrying Check's message.
func ServerInterceptor() connect.Interceptor {
	return interceptor{}
}

type interceptor struct{}

func (interceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if err := Check(req.Header()); err != nil {
			return nil, connect.NewError(connect.CodeFailedPrecondition, err)
		}
		return next(ctx, req)
	}
}

func (interceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (interceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		if err := Check(conn.RequestHeader()); err != nil {
			return connect.NewError(connect.CodeFailedPrecondition, err)
		}
		return next(ctx, conn)
	}
}

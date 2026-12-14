package ratelimit

import (
	"context"
	"errors"
	"testing"

	internalratelimit "github.com/go-kratos/kratos/v3/internal/ratelimit"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
)

type (
	ratelimitMock struct {
		reached bool
	}
	ratelimitReachedMock struct {
		reached bool
	}
)

func (r *ratelimitMock) Allow() (DoneFunc, error) {
	return func(_ DoneInfo) {
		r.reached = true
	}, nil
}

func (r *ratelimitReachedMock) Allow() (DoneFunc, error) {
	return func(_ DoneInfo) {
		r.reached = true
	}, errors.New("errored")
}

func Test_WithLimiter(t *testing.T) {
	o := options{
		limiter: &ratelimitMock{},
	}

	WithLimiter(nil)(&o)
	if o.limiter != nil {
		t.Error("The limiter property must be updated.")
	}
}

func TestServer(t *testing.T) {
	nextValid := func(context.Context, any) (any, error) {
		return "Hello valid", nil
	}

	rlm := &ratelimitMock{}
	rlrm := &ratelimitReachedMock{}

	_, _ = Server(func(o *options) {
		o.limiter = rlm
	})(nextValid)(context.Background(), nil)
	if !rlm.reached {
		t.Error("The ratelimit must run the done function.")
	}

	_, _ = Server(func(o *options) {
		o.limiter = rlrm
	})(nextValid)(context.Background(), nil)
	if rlrm.reached {
		t.Error("The ratelimit must not run the done function and should be denied.")
	}
}

func TestServerReleasesLimiterWhenHandlerPanics(t *testing.T) {
	// A CPU threshold of 0 makes the limiter behave as if the CPU were busy,
	// so it drops requests once too many are in flight.
	limiter := internalratelimit.NewLimiter(internalratelimit.WithCPUThreshold(0))
	panicking := middleware.Chain(
		recovery.Recovery(),
		Server(WithLimiter(limiter)),
	)(func(context.Context, any) (any, error) {
		panic("boom")
	})

	for range 3 {
		_, _ = panicking(context.Background(), nil)
	}

	if got := limiter.Stat().InFlight; got != 0 {
		t.Errorf("in-flight requests = %d after the handler panicked, want 0", got)
	}

	ok := Server(WithLimiter(limiter))(func(context.Context, any) (any, error) {
		return "ok", nil
	})
	if _, err := ok(context.Background(), nil); err != nil {
		t.Errorf("request after the panics was rejected: %v", err)
	}
}

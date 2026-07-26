package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/proxy/pipeline"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type planRuntime struct{}

func (planRuntime) Invoke(context.Context, core.InvocationRequest) (core.InvocationResult, error) {
	return core.InvocationResult{Outcome: core.OutcomeContinue}, nil
}
func (planRuntime) Preload(context.Context, core.ModuleRef) error { return nil }
func (planRuntime) Evict(context.Context, core.ModuleRef) error   { return nil }
func (planRuntime) Close(context.Context) error                   { return nil }

type planBuilderStub struct{ body string }

func (p *planBuilderStub) CompileRoutePlan(_ context.Context, _ uuid.UUID, upstream http.Handler, _ pipeline.Authenticator, limit int64) (*pipeline.Pipeline, error) {
	terminal := pipeline.Terminal(pipeline.HandlerTerminal{Handler: upstream, BodyLimit: limit})
	if upstream == nil {
		body := p.body
		terminal = terminalFuncProxy(func(_ context.Context, exchange *pipeline.Exchange) error {
			exchange.Response = &pipeline.Response{StatusCode: http.StatusOK, Headers: make(http.Header), Body: []byte(body)}
			return nil
		})
	}
	return &pipeline.Pipeline{Runtime: planRuntime{}, Terminal: terminal}, nil
}

type terminalFuncProxy func(context.Context, *pipeline.Exchange) error

func (f terminalFuncProxy) Execute(ctx context.Context, exchange *pipeline.Exchange) error {
	return f(ctx, exchange)
}

func TestPipelineFactoryRegistersAndAtomicallyRebuildsRoute(t *testing.T) {
	builder := NewBuilder()
	plans := &planBuilderStub{body: "first"}
	factory := NewPipelineFactory(builder, plans, 1024)
	route := &routemodel.Route{ID: uuid.New(), Path: "/app"}
	require.NoError(t, factory.Assemble(context.Background(), route, nil))

	first := httptest.NewRecorder()
	builder.Director().ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/app", nil))
	assert.Equal(t, "first", first.Body.String())

	plans.body = "second"
	require.NoError(t, factory.Assemble(context.Background(), route, nil))
	second := httptest.NewRecorder()
	builder.Director().ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/app", nil))
	assert.Equal(t, "second", second.Body.String())
}

func TestPipelineFactoryBuildsBufferedReverseProxyTerminal(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/base/", r.URL.Path)
		_, _ = w.Write([]byte("proxied"))
	}))
	defer upstream.Close()
	builder := NewBuilder()
	factory := NewPipelineFactory(builder, &planBuilderStub{}, 1024)
	route := &routemodel.Route{ID: uuid.New(), Path: "/api", TargetURL: upstream.URL + "/base"}
	require.NoError(t, factory.Assemble(context.Background(), route, nil))

	recorder := httptest.NewRecorder()
	builder.Director().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api", nil))
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "proxied", recorder.Body.String())
}

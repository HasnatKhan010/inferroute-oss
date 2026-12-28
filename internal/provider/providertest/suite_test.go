package providertest

import (
	"context"
	"encoding/json"
	"errors"
	"inferroute/internal/provider"
	"sync"
	"testing"
	"time"
)

type brokenMode uint8

const (
	brokenNone brokenMode = iota
	brokenField
	brokenClassification
	brokenRetry
	brokenCapabilities
	brokenHealth
	changedScenario Scenario = "changed"
)

type contractAdapter struct {
	mu       sync.Mutex
	scenario Scenario
	broken   brokenMode
	observed Observation
}

func TestConformingAdapterPasses(t *testing.T) {
	t.Parallel()
	Run(t, testHarness(brokenNone))
}

func TestDeliberatelyBrokenAdaptersFail(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		mode brokenMode
		want Scenario
	}{
		"mis-normalized field":  {mode: brokenField, want: ScenarioSimpleCompletion},
		"misclassified error":   {mode: brokenClassification, want: ScenarioUnauthorized},
		"internal retry":        {mode: brokenRetry, want: ScenarioConnectionReset},
		"capability mismatch":   {mode: brokenCapabilities, want: ScenarioCapabilities},
		"health classification": {mode: brokenHealth, want: ScenarioHealthUnavailable},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			failures := Check(context.Background(), testHarness(test.mode))
			for _, failure := range failures {
				if failure.Scenario == test.want {
					return
				}
			}
			t.Fatalf("broken adapter was not rejected for %s; failures = %v", test.want, failures)
		})
	}
}

func TestAssertionFailurePaths(t *testing.T) {
	t.Parallel()
	wrongFinish := completionResponse(provider.FinishReasonUnknown, contractText)
	missingUsage := completionResponse(provider.FinishReasonStop, contractText)
	missingUsage.Usage = provider.Usage{}
	wrongTool := toolResponse()
	wrongTool.Choices[0].Message.ToolCalls[0].ID = "wrong"
	canaryError := &provider.Error{Kind: provider.KindAuth, Message: CredentialCanary}

	tests := map[string][]Violation{
		"missing simple response": checkSimpleResponse(ScenarioSimpleCompletion, nil, nil),
		"missing reported usage":  checkSimpleResponse(ScenarioSimpleCompletion, missingUsage, nil),
		"missing tool response":   checkToolCall(ScenarioToolCall, nil, nil),
		"wrong tool field":        checkToolCall(ScenarioToolCall, wrongTool, nil),
		"wrong finish reason":     checkFinishReason(ScenarioMaxTokens, wrongFinish, nil, provider.FinishReasonLength),
		"unnormalized error":      checkError(ScenarioUnauthorized, errors.New("safe"), provider.KindAuth, 0, false),
		"wrong error policy":      checkError(ScenarioUnauthorized, contractError(provider.KindPermission, 0), provider.KindAuth, 0, false),
		"unexpected error":        checkSuccess(ScenarioLogSafety, errors.New("safe")),
		"wire message mismatch":   checkMessages(ScenarioSystemMultiTurn, nil, requestFor(ScenarioSystemMultiTurn).Messages),
		"unset parameter sent":    checkUnset(ScenarioUnsetParameters, map[string]bool{"temperature": true}),
		"connection left open":    checkClosed(ScenarioCanceled, &Observation{}),
		"invalid response limit":  checkBound(ScenarioOversized, &Observation{}, 0),
		"response limit exceeded": checkBound(ScenarioOversized, &Observation{BytesRead: 18}, 16),
		"missing redaction error": checkNotContains(ScenarioCredential, nil, CredentialCanary),
		"error string canary":     checkNotContains(ScenarioCredential, errors.New(CredentialCanary), CredentialCanary),
		"error field canary":      checkNotContains(ScenarioCredential, canaryError, CredentialCanary),
		"high level log":          checkLogs(ScenarioLogSafety, []LogRecord{{Level: 0, Text: "safe"}}),
		"log canary":              checkLogs(ScenarioLogSafety, []LogRecord{{Level: -4, Text: contentCanary}}),
	}
	for name, violations := range tests {
		if len(violations) == 0 {
			t.Errorf("%s did not produce a violation", name)
		}
	}

	subject, err := testHarness(brokenNone).Factory(ScenarioUnauthorized)
	if err != nil {
		t.Fatal(err)
	}
	if violations := checkConcurrency(context.Background(), ScenarioConcurrency, subject); len(violations) == 0 {
		t.Fatal("parallel adapter errors did not produce a violation")
	}
	if observation := observe(Subject{}); observation.Attempts != 0 {
		t.Fatalf("nil observer returned attempts = %d", observation.Attempts)
	}
}

func TestScenarioCataloguesAreDefensiveAndDisjoint(t *testing.T) {
	t.Parallel()
	phase2 := Phase2Scenarios()
	streaming := StreamingScenarios()
	seen := make(map[Scenario]struct{}, len(phase2)+len(streaming))
	for _, scenario := range append(phase2, streaming...) {
		if _, exists := seen[scenario]; exists {
			t.Fatalf("duplicate scenario %q", scenario)
		}
		seen[scenario] = struct{}{}
	}
	phase2[0] = changedScenario
	streaming[0] = changedScenario
	if Phase2Scenarios()[0] == changedScenario || StreamingScenarios()[0] == changedScenario {
		t.Fatal("scenario catalogue returned mutable package state")
	}
}

func TestInvalidHarnessFailsClosed(t *testing.T) {
	t.Parallel()
	tests := map[string]Harness{
		"nil factory": {},
		"factory error": {Factory: func(Scenario) (Subject, error) {
			return Subject{}, errors.New("fixture unavailable")
		}},
		"nil adapter": {Factory: func(Scenario) (Subject, error) {
			return Subject{}, nil
		}},
		"missing observer": {Factory: func(scenario Scenario) (Subject, error) {
			return Subject{Adapter: &contractAdapter{scenario: scenario}}, nil
		}},
	}
	for name, harness := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if failures := Check(context.Background(), harness); len(failures) == 0 {
				t.Fatal("invalid harness passed")
			}
		})
	}
}

func FuzzSharedResponseParser(f *testing.F) {
	FuzzResponseParser(f, func(data []byte) {
		if len(data) > 1<<20 {
			panic("shared fuzz harness did not enforce its input bound")
		}
	})
}

func testHarness(mode brokenMode) Harness {
	return Harness{Factory: func(scenario Scenario) (Subject, error) {
		adapter := &contractAdapter{scenario: scenario, broken: mode}
		return Subject{
			Adapter:          adapter,
			Observe:          adapter.observe,
			CapabilitiesWant: contractCapabilities(),
			ResponseLimit:    16,
		}, nil
	}}
}

func (a *contractAdapter) Name() string { return "contract" }

func (a *contractAdapter) Capabilities(string) (provider.Capabilities, error) {
	if a.broken == brokenCapabilities {
		return provider.Capabilities{}, nil
	}
	return contractCapabilities(), nil
}

func (a *contractAdapter) ChatCompletion(ctx context.Context, request *provider.Request) (*provider.Response, error) {
	a.mu.Lock()
	a.observed.Attempts++
	a.observed.WireMessages = append([]provider.Message(nil), request.Messages...)
	a.mu.Unlock()

	if err := ctx.Err(); err != nil {
		a.mu.Lock()
		a.observed.ConnectionClosed = true
		a.mu.Unlock()
		return nil, provider.ClassifyTransport(a.Name(), contractModel, err)
	}

	switch a.scenario {
	case ScenarioContentFilter:
		return nil, contractError(provider.KindContentFilter, 0)
	case ScenarioUnauthorized:
		kind := provider.KindAuth
		if a.broken == brokenClassification {
			kind = provider.KindPermission
		}
		return nil, contractError(kind, 0)
	case ScenarioRateLimitHint:
		return nil, contractError(provider.KindRateLimit, 3*time.Second)
	case ScenarioRateLimitNoHint:
		return nil, contractError(provider.KindRateLimit, 0)
	case ScenarioServerError:
		return nil, contractError(provider.KindUpstreamError, 0)
	case ScenarioUnavailable, ScenarioOverloaded:
		return nil, contractError(provider.KindOverloaded, 0)
	case ScenarioContextLength:
		return nil, contractError(provider.KindContextLength, 0)
	case ScenarioMalformed, ScenarioOversized:
		a.mu.Lock()
		if a.scenario == ScenarioOversized {
			a.observed.BytesRead = 17
		}
		a.mu.Unlock()
		return nil, contractError(provider.KindMalformedResponse, 0)
	case ScenarioConnectionReset:
		if a.broken == brokenRetry {
			a.mu.Lock()
			a.observed.Attempts++
			a.mu.Unlock()
		}
		return nil, contractError(provider.KindNetwork, 0)
	case ScenarioCredential:
		return nil, &provider.Error{Kind: provider.KindAuth, Provider: a.Name(), Message: "credential rejected"}
	case ScenarioUnknownError:
		return nil, contractError(provider.KindUnknown, 0)
	case ScenarioToolCall:
		return toolResponse(), nil
	case ScenarioMaxTokens:
		return completionResponse(provider.FinishReasonLength, contractText), nil
	default:
		text := contractText
		if a.scenario == ScenarioSimpleCompletion && a.broken == brokenField {
			text = "incorrect"
		}
		return completionResponse(provider.FinishReasonStop, text), nil
	}
}

func (a *contractAdapter) StreamChatCompletion(context.Context, *provider.Request) (provider.Stream, error) {
	return nil, contractError(provider.KindUnsupported, 0)
}

func (a *contractAdapter) HealthCheck(context.Context) error {
	if a.scenario == ScenarioHealthAuth {
		return contractError(provider.KindAuth, 0)
	}
	if a.scenario == ScenarioHealthUnavailable {
		if a.broken == brokenHealth {
			return contractError(provider.KindAuth, 0)
		}
		return contractError(provider.KindOverloaded, 0)
	}
	return nil
}

func (a *contractAdapter) Close() error { return nil }

func (a *contractAdapter) observe() Observation {
	a.mu.Lock()
	defer a.mu.Unlock()
	return Observation{
		Attempts:         a.observed.Attempts,
		WireMessages:     append([]provider.Message(nil), a.observed.WireMessages...),
		SentParameters:   map[string]bool{},
		ConnectionClosed: a.observed.ConnectionClosed,
		BytesRead:        a.observed.BytesRead,
		Logs:             append([]LogRecord(nil), a.observed.Logs...),
	}
}

func contractError(kind provider.Kind, retryAfter time.Duration) *provider.Error {
	return &provider.Error{
		Kind:       kind,
		Provider:   "contract",
		RetryAfter: retryAfter,
		Retryable:  provider.Retryable(kind, retryAfter),
	}
}

func completionResponse(reason provider.FinishReason, text string) *provider.Response {
	total := 3
	return &provider.Response{
		Choices: []provider.Choice{{
			Message:      provider.Message{Role: provider.RoleAssistant, Content: []provider.ContentPart{{Type: provider.PartTypeText, Text: text}}},
			FinishReason: reason,
		}},
		Usage: provider.Usage{TotalTokens: &total, Source: provider.UsageSourceReported},
	}
}

func toolResponse() *provider.Response {
	return &provider.Response{Choices: []provider.Choice{{
		FinishReason: provider.FinishReasonToolCalls,
		Message: provider.Message{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{
			ID: "call_1", Type: "function", Function: provider.ToolCallFunction{Name: "lookup", Arguments: `{\"key\":\"value\"}`},
		}}},
	}}}
}

func contractCapabilities() provider.Capabilities {
	return provider.Capabilities{Tools: true, JSONMode: true, ContextWindow: 4096, MaxOutputTokens: 1024}
}

func TestToolArgumentsAreJSON(t *testing.T) {
	t.Parallel()
	args := requestFor(ScenarioToolResult).Messages[0].ToolCalls[0].Function.Arguments
	if !json.Valid([]byte(args)) {
		t.Fatal("contract tool arguments must be valid JSON")
	}
}

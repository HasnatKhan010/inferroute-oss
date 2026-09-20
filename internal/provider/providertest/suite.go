package providertest

import (
	"context"
	"errors"
	"inferroute/internal/provider"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	// CredentialCanary is the inert value adapter fixtures must configure as their credential.
	CredentialCanary = "contract-credential-canary"
	contentCanary    = "contract-content-canary"
	contractModel    = "contract-model"
	contractText     = "contract response"
	contractToolID   = "call_1"
	concurrentCalls  = 100
)

// Factory constructs an independently configured adapter and fixture for one scenario.
// The returned adapter must use CredentialCanary as its credential.
type Factory func(Scenario) (Subject, error)

// Harness provides the adapter-specific fixture loader. Assertions remain in this package.
type Harness struct {
	Factory Factory
}

// Subject is one adapter instance backed by one recorded fixture.
type Subject struct {
	Adapter          provider.Provider
	Observe          func() Observation
	CapabilitiesWant provider.Capabilities
	ResponseLimit    int64
}

// Observation is the vendor-neutral view produced by an adapter's test transport.
// WireMessages are decoded from the actual outbound request, not copied from the input.
type Observation struct {
	Attempts         int
	WireMessages     []provider.Message
	SentParameters   map[string]bool
	ConnectionClosed bool
	BytesRead        int64
	Logs             []LogRecord
}

// LogRecord is the portion of an adapter log record relevant to the contract.
type LogRecord struct {
	Level slog.Level
	Text  string
}

// Violation describes one contract failure without exposing fixture bodies or credentials.
type Violation struct {
	Scenario Scenario
	Message  string
}

// Run executes every mandatory Phase 2 scenario and reports all violations.
func Run(tb testing.TB, harness Harness) {
	tb.Helper()
	for _, failure := range Check(context.Background(), harness) {
		tb.Errorf("%s: %s", failure.Scenario, failure.Message)
	}
}

// Check executes the Phase 2 suite and returns all violations. It is also used to
// prove that a deliberately broken adapter is rejected without committing a failing test.
func Check(ctx context.Context, harness Harness) []Violation {
	if harness.Factory == nil {
		return []Violation{{Message: "nil fixture factory"}}
	}
	var failures []Violation
	for _, scenario := range phase2Scenarios {
		failures = append(failures, checkScenario(ctx, harness.Factory, scenario)...)
	}
	return failures
}

func checkScenario(ctx context.Context, factory Factory, scenario Scenario) []Violation {
	subject, err := factory(scenario)
	if err != nil {
		return fail(scenario, "fixture construction failed")
	}
	if subject.Adapter == nil {
		return fail(scenario, "fixture returned a nil adapter")
	}
	if needsObservation(scenario) && subject.Observe == nil {
		return fail(scenario, "fixture returned no wire/log observer")
	}
	defer func() { _ = subject.Adapter.Close() }()

	switch scenario {
	case ScenarioCapabilities:
		got, callErr := subject.Adapter.Capabilities(contractModel)
		if callErr != nil || !reflect.DeepEqual(got, subject.CapabilitiesWant) {
			return fail(scenario, "capabilities differ from the fixture-backed declaration")
		}
		return nil
	case ScenarioHealthAuth:
		return checkError(scenario, subject.Adapter.HealthCheck(ctx), provider.KindAuth, 0, false)
	case ScenarioHealthUnavailable:
		err := subject.Adapter.HealthCheck(ctx)
		var providerErr *provider.Error
		if !errors.As(err, &providerErr) || (providerErr.Kind != provider.KindOverloaded && providerErr.Kind != provider.KindNetwork) {
			return fail(scenario, "health failure is neither overloaded nor network")
		}
		return nil
	case ScenarioConcurrency:
		return checkConcurrency(ctx, scenario, subject)
	}

	callCtx := ctx
	var cancel context.CancelFunc
	switch scenario {
	case ScenarioCanceled:
		callCtx, cancel = context.WithCancel(ctx)
		cancel()
	case ScenarioDeadline:
		callCtx, cancel = context.WithDeadline(ctx, time.Unix(0, 0))
		defer cancel()
	}
	response, callErr := subject.Adapter.ChatCompletion(callCtx, requestFor(scenario))
	observation := observe(subject)

	switch scenario {
	case ScenarioSimpleCompletion:
		return checkSimpleResponse(scenario, response, callErr)
	case ScenarioSystemMultiTurn:
		return join(checkSuccess(scenario, callErr), checkMessages(scenario, observation.WireMessages, requestFor(scenario).Messages))
	case ScenarioUnsetParameters:
		return join(checkSuccess(scenario, callErr), checkUnset(scenario, observation.SentParameters))
	case ScenarioToolCall:
		return checkToolCall(scenario, response, callErr)
	case ScenarioToolResult:
		return join(checkSuccess(scenario, callErr), checkMessages(scenario, observation.WireMessages, requestFor(scenario).Messages))
	case ScenarioMaxTokens:
		return checkFinishReason(scenario, response, callErr, provider.FinishReasonLength)
	case ScenarioContentFilter:
		return checkError(scenario, callErr, provider.KindContentFilter, 0, false)
	case ScenarioUnauthorized:
		return checkError(scenario, callErr, provider.KindAuth, 0, false)
	case ScenarioRateLimitHint:
		return checkError(scenario, callErr, provider.KindRateLimit, 3*time.Second, true)
	case ScenarioRateLimitNoHint:
		return checkError(scenario, callErr, provider.KindRateLimit, 0, false)
	case ScenarioServerError:
		return checkError(scenario, callErr, provider.KindUpstreamError, 0, true)
	case ScenarioUnavailable, ScenarioOverloaded:
		return checkError(scenario, callErr, provider.KindOverloaded, 0, false)
	case ScenarioContextLength:
		return checkError(scenario, callErr, provider.KindContextLength, 0, false)
	case ScenarioMalformed:
		return join(checkError(scenario, callErr, provider.KindMalformedResponse, 0, false), checkNotContains(scenario, callErr, contentCanary))
	case ScenarioConnectionReset:
		return join(checkError(scenario, callErr, provider.KindNetwork, 0, true), checkAttempts(scenario, &observation, 1))
	case ScenarioCanceled:
		return join(checkError(scenario, callErr, provider.KindCanceled, 0, false), checkClosed(scenario, &observation))
	case ScenarioDeadline:
		return join(checkError(scenario, callErr, provider.KindTimeout, 0, false), checkClosed(scenario, &observation))
	case ScenarioOversized:
		return join(checkError(scenario, callErr, provider.KindMalformedResponse, 0, false), checkBound(scenario, &observation, subject.ResponseLimit))
	case ScenarioCredential:
		return join(checkNotContains(scenario, callErr, CredentialCanary), checkLogs(scenario, observation.Logs))
	case ScenarioLogSafety:
		return join(checkSuccess(scenario, callErr), checkLogs(scenario, observation.Logs))
	case ScenarioUnknownError:
		return checkError(scenario, callErr, provider.KindUnknown, 0, false)
	default:
		return fail(scenario, "scenario has no contract assertion")
	}
}

func needsObservation(scenario Scenario) bool {
	switch scenario {
	case ScenarioSystemMultiTurn, ScenarioUnsetParameters, ScenarioToolResult,
		ScenarioConnectionReset, ScenarioCanceled, ScenarioDeadline, ScenarioOversized,
		ScenarioCredential, ScenarioLogSafety, ScenarioConcurrency:
		return true
	default:
		return false
	}
}

func requestFor(scenario Scenario) *provider.Request {
	request := &provider.Request{
		RequestID:     "contract-request",
		UpstreamModel: contractModel,
		LogicalModel:  "contract-logical-model",
		Messages:      []provider.Message{{Role: provider.RoleUser, Content: []provider.ContentPart{{Type: provider.PartTypeText, Text: contentCanary}}}},
	}
	switch scenario {
	case ScenarioSystemMultiTurn:
		request.Messages = []provider.Message{
			{Role: provider.RoleSystem, Content: []provider.ContentPart{{Type: provider.PartTypeText, Text: "system"}}},
			{Role: provider.RoleUser, Content: []provider.ContentPart{{Type: provider.PartTypeText, Text: "first"}}},
			{Role: provider.RoleAssistant, Content: []provider.ContentPart{{Type: provider.PartTypeText, Text: "reply"}}},
			{Role: provider.RoleUser, Content: []provider.ContentPart{{Type: provider.PartTypeText, Text: "second"}}},
		}
	case ScenarioToolResult:
		request.Messages = []provider.Message{
			{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: contractToolID, Type: "function", Function: provider.ToolCallFunction{Name: "lookup", Arguments: `{\"key\":\"value\"}`}}}},
			{Role: provider.RoleTool, ToolCallID: contractToolID, Content: []provider.ContentPart{{Type: provider.PartTypeText, Text: "result"}}},
		}
	case ScenarioMaxTokens:
		value := 1
		request.MaxTokens = &value
	}
	return request
}

func checkSimpleResponse(scenario Scenario, response *provider.Response, err error) []Violation {
	if err != nil || response == nil || len(response.Choices) != 1 {
		return fail(scenario, "did not return one normalized choice")
	}
	choice := response.Choices[0]
	if choice.FinishReason != provider.FinishReasonStop || len(choice.Message.Content) != 1 || choice.Message.Content[0].Text != contractText {
		return fail(scenario, "text or finish reason was normalized incorrectly")
	}
	if response.Usage.Source != provider.UsageSourceReported || response.Usage.TotalTokens == nil {
		return fail(scenario, "reported usage is missing")
	}
	return nil
}

func checkToolCall(scenario Scenario, response *provider.Response, err error) []Violation {
	if err != nil || response == nil || len(response.Choices) != 1 {
		return fail(scenario, "tool response is missing")
	}
	choice := response.Choices[0]
	if choice.FinishReason != provider.FinishReasonToolCalls || len(choice.Message.ToolCalls) != 1 {
		return fail(scenario, "tool finish reason or call count is incorrect")
	}
	call := choice.Message.ToolCalls[0]
	if call.ID != contractToolID || call.Function.Name != "lookup" || call.Function.Arguments != `{\"key\":\"value\"}` {
		return fail(scenario, "tool call fields were normalized incorrectly")
	}
	return nil
}

func checkFinishReason(scenario Scenario, response *provider.Response, err error, want provider.FinishReason) []Violation {
	if err != nil || response == nil || len(response.Choices) != 1 || response.Choices[0].FinishReason != want {
		return fail(scenario, "finish reason is incorrect")
	}
	return nil
}

func checkError(scenario Scenario, err error, kind provider.Kind, retryAfter time.Duration, retryable bool) []Violation {
	var providerErr *provider.Error
	if !errors.As(err, &providerErr) {
		return fail(scenario, "error is not a normalized provider error")
	}
	if providerErr.Kind != kind || providerErr.RetryAfter != retryAfter || providerErr.Retryable != retryable {
		return fail(scenario, "normalized kind or retry policy is incorrect")
	}
	return nil
}

func checkSuccess(scenario Scenario, err error) []Violation {
	if err != nil {
		return fail(scenario, "adapter returned an unexpected error")
	}
	return nil
}

func checkMessages(scenario Scenario, got, want []provider.Message) []Violation {
	if !reflect.DeepEqual(got, want) {
		return fail(scenario, "wire message order or shape differs from the normalized request")
	}
	return nil
}

func checkUnset(scenario Scenario, parameters map[string]bool) []Violation {
	for _, name := range []string{"max_tokens", "temperature", "top_p", "presence_penalty", "frequency_penalty", "seed", "response_format"} {
		if parameters[name] {
			return fail(scenario, "an unset generation parameter was sent upstream")
		}
	}
	return nil
}

func checkAttempts(scenario Scenario, observation *Observation, want int) []Violation {
	if observation.Attempts != want {
		return fail(scenario, "adapter retried internally")
	}
	return nil
}

func checkClosed(scenario Scenario, observation *Observation) []Violation {
	if !observation.ConnectionClosed {
		return fail(scenario, "upstream connection was not closed")
	}
	return nil
}

func checkBound(scenario Scenario, observation *Observation, limit int64) []Violation {
	if limit <= 0 || observation.BytesRead > limit+1 {
		return fail(scenario, "response read exceeded the configured bound")
	}
	return nil
}

func checkNotContains(scenario Scenario, err error, canary string) []Violation {
	if err == nil {
		return fail(scenario, "expected an error for redaction verification")
	}
	if strings.Contains(err.Error(), canary) {
		return fail(scenario, "returned error contains a canary")
	}
	var providerErr *provider.Error
	if errors.As(err, &providerErr) && (strings.Contains(providerErr.Message, canary) || strings.Contains(providerErr.Code, canary)) {
		return fail(scenario, "normalized error fields contain a canary")
	}
	return nil
}

func checkLogs(scenario Scenario, records []LogRecord) []Violation {
	for _, record := range records {
		if record.Level >= slog.LevelInfo {
			return fail(scenario, "adapter logged at info or above")
		}
		if strings.Contains(record.Text, CredentialCanary) || strings.Contains(record.Text, contentCanary) {
			return fail(scenario, "adapter log contains a canary")
		}
	}
	return nil
}

func checkConcurrency(ctx context.Context, scenario Scenario, subject Subject) []Violation {
	var wait sync.WaitGroup
	errorsFound := make(chan error, concurrentCalls)
	for range concurrentCalls {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, err := subject.Adapter.ChatCompletion(ctx, requestFor(ScenarioSimpleCompletion))
			if err != nil {
				errorsFound <- err
			}
		}()
	}
	wait.Wait()
	close(errorsFound)
	if len(errorsFound) != 0 {
		return fail(scenario, "parallel call returned an error")
	}
	observation := observe(subject)
	return checkAttempts(scenario, &observation, concurrentCalls)
}

func observe(subject Subject) Observation {
	if subject.Observe == nil {
		return Observation{}
	}
	return subject.Observe()
}

func fail(scenario Scenario, message string) []Violation {
	return []Violation{{Scenario: scenario, Message: message}}
}

func join(groups ...[]Violation) []Violation {
	var result []Violation
	for _, group := range groups {
		result = append(result, group...)
	}
	return result
}

// FuzzResponseParser installs the shared bounded corpus around an adapter's response parser.
// Adapter packages call it from their own FuzzResponseParser entry point so the vendor parser,
// rather than a generic substitute, is exercised. Any panic fails the fuzz test.
func FuzzResponseParser(f *testing.F, parser func([]byte)) {
	f.Helper()
	if parser == nil {
		f.Fatal("nil response parser")
	}
	for _, seed := range [][]byte{nil, []byte("{}"), []byte("null"), []byte(`{\"error\":`), {0xff, 0x00, 0xfe}} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		t.Helper()
		const maxFuzzBytes = 1 << 20
		if len(data) > maxFuzzBytes {
			data = data[:maxFuzzBytes]
		}
		parser(data)
	})
}

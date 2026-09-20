// Package providertest supplies the contract suite every provider adapter must pass.
package providertest

// Scenario identifies one fixture-driven provider behavior. Adapter tests map these
// stable names to files in their own testdata directory; adapters do not select cases.
type Scenario string

const (
	ScenarioSimpleCompletion  Scenario = "simple_completion"
	ScenarioSystemMultiTurn   Scenario = "system_multi_turn"
	ScenarioUnsetParameters   Scenario = "unset_parameters"
	ScenarioToolCall          Scenario = "tool_call"
	ScenarioToolResult        Scenario = "tool_result"
	ScenarioMaxTokens         Scenario = "max_tokens"
	ScenarioContentFilter     Scenario = "content_filter"
	ScenarioUnauthorized      Scenario = "unauthorized"
	ScenarioRateLimitHint     Scenario = "rate_limit_with_hint"
	ScenarioRateLimitNoHint   Scenario = "rate_limit_without_hint"
	ScenarioServerError       Scenario = "server_error"
	ScenarioUnavailable       Scenario = "unavailable"
	ScenarioOverloaded        Scenario = "overloaded"
	ScenarioContextLength     Scenario = "context_length"
	ScenarioMalformed         Scenario = "malformed_response"
	ScenarioConnectionReset   Scenario = "connection_reset"
	ScenarioCanceled          Scenario = "canceled"
	ScenarioDeadline          Scenario = "deadline"
	ScenarioOversized         Scenario = "oversized_response"
	ScenarioCapabilities      Scenario = "capabilities"
	ScenarioCredential        Scenario = "credential_redaction" //nolint:gosec // Test scenario identifier, not a credential.
	ScenarioLogSafety         Scenario = "log_safety"
	ScenarioUnknownError      Scenario = "unknown_error"
	ScenarioHealthAuth        Scenario = "health_auth"
	ScenarioHealthUnavailable Scenario = "health_unavailable"
	ScenarioConcurrency       Scenario = "concurrency"

	ScenarioStreamNormal    Scenario = "stream_normal"
	ScenarioStreamTruncated Scenario = "stream_truncated"
	ScenarioStreamError     Scenario = "stream_error"
)

var phase2Scenarios = []Scenario{ //nolint:gochecknoglobals // Immutable contract catalogue returned only through defensive copies.
	ScenarioSimpleCompletion,
	ScenarioSystemMultiTurn,
	ScenarioUnsetParameters,
	ScenarioToolCall,
	ScenarioToolResult,
	ScenarioMaxTokens,
	ScenarioContentFilter,
	ScenarioUnauthorized,
	ScenarioRateLimitHint,
	ScenarioRateLimitNoHint,
	ScenarioServerError,
	ScenarioUnavailable,
	ScenarioOverloaded,
	ScenarioContextLength,
	ScenarioMalformed,
	ScenarioConnectionReset,
	ScenarioCanceled,
	ScenarioDeadline,
	ScenarioOversized,
	ScenarioCapabilities,
	ScenarioCredential,
	ScenarioLogSafety,
	ScenarioUnknownError,
	ScenarioHealthAuth,
	ScenarioHealthUnavailable,
	ScenarioConcurrency,
}

var streamingScenarios = []Scenario{ //nolint:gochecknoglobals // Immutable Phase 9 catalogue returned only through defensive copies.
	ScenarioStreamNormal,
	ScenarioStreamTruncated,
	ScenarioStreamError,
}

// Phase2Scenarios returns the mandatory non-streaming contract catalogue.
func Phase2Scenarios() []Scenario { return append([]Scenario(nil), phase2Scenarios...) }

// StreamingScenarios returns the mandatory streaming catalogue activated in Phase 9.
func StreamingScenarios() []Scenario { return append([]Scenario(nil), streamingScenarios...) }

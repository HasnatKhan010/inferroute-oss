package apperr

import (
	"errors"
	"testing"
	"time"
)

func TestTypedConstructorsCoverCatalogue(t *testing.T) {
	t.Parallel()
	cause := errors.New("private cause")
	retryAfter := 3 * time.Second
	constructed := []*Error{
		InvalidJSON(), UnknownParameter("field"), UnsupportedParameter("field"), MissingParameter("field"),
		InvalidParam("field", "Invalid value."), MessagesEmpty(), InvalidRole("messages[0].role"),
		InvalidMessageContent("messages[0].content"), InvalidToolDefinition("tools[0]"),
		InvalidResponseFormat("response_format"), TooManyItems("messages", "Too many messages."),
		ContextLengthExceeded("Context length exceeded."), MaxTokensTooLarge("max_tokens", "Too large."),
		UnsupportedCapability("tools", "Unsupported capability."), StreamingNotEnabled(), ContentFilter(),
		ConflictingCredentials(), InvalidModelFormat("model"), InvalidAPIKey(), InsufficientScope(),
		ModelAccessDenied(), AdminRequired(), ModelNotFound(), NotFound(), MethodNotAllowed(), PayloadTooLarge(),
		UnsupportedMediaType(), RateLimitExceeded(retryAfter), QuotaExceeded(retryAfter),
		ProviderRateLimited(retryAfter), Internal(cause), Upstream(cause), UpstreamUnavailable(cause), UpstreamInvalidResponse(cause),
		ProviderConfiguration(cause), NoProviderAvailable(retryAfter), ServiceUnavailable(retryAfter), GatewayTimeout(cause),
	}
	want := make(map[Code]struct{}, len(AllCodes()))
	for _, code := range AllCodes() {
		want[code] = struct{}{}
	}
	for _, err := range constructed {
		if err == nil {
			t.Fatal("typed constructor returned nil")
		}
		delete(want, err.Code)
	}
	if len(want) != 0 {
		t.Fatalf("codes without typed constructors: %v", want)
	}
}

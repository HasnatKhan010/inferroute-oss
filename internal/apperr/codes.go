package apperr

import "net/http"

// Code is the stable client-facing error identifier documented in docs/api/errors.md.
type Code string

const (
	CodeInvalidJSON             Code = "invalid_json"
	CodeUnknownParameter        Code = "unknown_parameter"
	CodeUnsupportedParameter    Code = "unsupported_parameter"
	CodeMissingParameter        Code = "missing_parameter"
	CodeInvalidParameterValue   Code = "invalid_parameter_value"
	CodeMessagesEmpty           Code = "messages_empty"
	CodeInvalidRole             Code = "invalid_role"
	CodeInvalidMessageContent   Code = "invalid_message_content"
	CodeInvalidToolDefinition   Code = "invalid_tool_definition"
	CodeInvalidResponseFormat   Code = "invalid_response_format"
	CodeTooManyItems            Code = "too_many_items"
	CodeContextLengthExceeded   Code = "context_length_exceeded"
	CodeMaxTokensTooLarge       Code = "max_tokens_too_large" // #nosec G101 -- API field name, not a credential.
	CodeUnsupportedCapability   Code = "unsupported_capability"
	CodeStreamingNotEnabled     Code = "streaming_not_enabled"
	CodeContentFilter           Code = "content_filter"
	CodeConflictingCredentials  Code = "conflicting_credentials"
	CodeInvalidModelFormat      Code = "invalid_model_format"
	CodeInvalidAPIKey           Code = "invalid_api_key"
	CodeInsufficientScope       Code = "insufficient_scope"
	CodeModelAccessDenied       Code = "model_access_denied"
	CodeAdminRequired           Code = "admin_required"
	CodeModelNotFound           Code = "model_not_found"
	CodeNotFound                Code = "not_found"
	CodeMethodNotAllowed        Code = "method_not_allowed"
	CodePayloadTooLarge         Code = "payload_too_large"
	CodeUnsupportedMediaType    Code = "unsupported_media_type"
	CodeRateLimitExceeded       Code = "rate_limit_exceeded"
	CodeQuotaExceeded           Code = "quota_exceeded"
	CodeProviderRateLimited     Code = "provider_rate_limited"
	CodeInternal                Code = "internal_error"
	CodeUpstream                Code = "upstream_error"
	CodeUpstreamInvalidResponse Code = "upstream_invalid_response"
	CodeProviderConfiguration   Code = "provider_configuration_error"
	CodeNoProviderAvailable     Code = "no_provider_available"
	CodeServiceUnavailable      Code = "service_unavailable"
	CodeGatewayTimeout          Code = "gateway_timeout"
)

// Type is the OpenAI-compatible error class.
type Type string

const (
	TypeInvalidRequest Type = "invalid_request_error"
	TypeAuthentication Type = "authentication_error"
	TypePermission     Type = "permission_error"
	TypeNotFound       Type = "not_found_error"
	TypeRateLimit      Type = "rate_limit_error"
	TypeAPI            Type = "api_error"
)

type specification struct {
	typeName Type
	status   int
	message  string
}

//nolint:gochecknoglobals // This immutable catalogue is the one source for all client error codes.
var specifications = map[Code]specification{
	CodeInvalidJSON:             {TypeInvalidRequest, http.StatusBadRequest, "Invalid JSON in request body."},
	CodeUnknownParameter:        {TypeInvalidRequest, http.StatusBadRequest, "Unknown parameter."},
	CodeUnsupportedParameter:    {TypeInvalidRequest, http.StatusBadRequest, "Unsupported parameter."},
	CodeMissingParameter:        {TypeInvalidRequest, http.StatusBadRequest, "Missing required parameter."},
	CodeInvalidParameterValue:   {TypeInvalidRequest, http.StatusBadRequest, "Invalid parameter value."},
	CodeMessagesEmpty:           {TypeInvalidRequest, http.StatusBadRequest, "messages must not be empty."},
	CodeInvalidRole:             {TypeInvalidRequest, http.StatusBadRequest, "Invalid message role."},
	CodeInvalidMessageContent:   {TypeInvalidRequest, http.StatusBadRequest, "Invalid message content."},
	CodeInvalidToolDefinition:   {TypeInvalidRequest, http.StatusBadRequest, "Invalid tool definition."},
	CodeInvalidResponseFormat:   {TypeInvalidRequest, http.StatusBadRequest, "Invalid response format."},
	CodeTooManyItems:            {TypeInvalidRequest, http.StatusBadRequest, "Too many items."},
	CodeContextLengthExceeded:   {TypeInvalidRequest, http.StatusBadRequest, "Context length exceeded."},
	CodeMaxTokensTooLarge:       {TypeInvalidRequest, http.StatusBadRequest, "max_tokens exceeds the model limit."},
	CodeUnsupportedCapability:   {TypeInvalidRequest, http.StatusBadRequest, "Requested capability is not supported."},
	CodeStreamingNotEnabled:     {TypeInvalidRequest, http.StatusBadRequest, "Streaming is not enabled."},
	CodeContentFilter:           {TypeInvalidRequest, http.StatusBadRequest, "Request was rejected by content filtering."},
	CodeConflictingCredentials:  {TypeInvalidRequest, http.StatusBadRequest, "Conflicting credentials."},
	CodeInvalidModelFormat:      {TypeInvalidRequest, http.StatusBadRequest, "Invalid model format."},
	CodeInvalidAPIKey:           {TypeAuthentication, http.StatusUnauthorized, "Incorrect API key provided."},
	CodeInsufficientScope:       {TypePermission, http.StatusForbidden, "Insufficient scope."},
	CodeModelAccessDenied:       {TypePermission, http.StatusForbidden, "Access to this model is denied."},
	CodeAdminRequired:           {TypePermission, http.StatusForbidden, "Administrator access is required."},
	CodeModelNotFound:           {TypeNotFound, http.StatusNotFound, "Model not found."},
	CodeNotFound:                {TypeNotFound, http.StatusNotFound, "Not found."},
	CodeMethodNotAllowed:        {TypeInvalidRequest, http.StatusMethodNotAllowed, "Method not allowed."},
	CodePayloadTooLarge:         {TypeInvalidRequest, http.StatusRequestEntityTooLarge, "Request body is too large."},
	CodeUnsupportedMediaType:    {TypeInvalidRequest, http.StatusUnsupportedMediaType, "Unsupported media type."},
	CodeRateLimitExceeded:       {TypeRateLimit, http.StatusTooManyRequests, "Rate limit exceeded."},
	CodeQuotaExceeded:           {TypeRateLimit, http.StatusTooManyRequests, "Quota exceeded."},
	CodeProviderRateLimited:     {TypeRateLimit, http.StatusTooManyRequests, "Provider rate limit exceeded."},
	CodeInternal:                {TypeAPI, http.StatusInternalServerError, "An internal error occurred."},
	CodeUpstream:                {TypeAPI, http.StatusBadGateway, "Upstream service error."},
	CodeUpstreamInvalidResponse: {TypeAPI, http.StatusBadGateway, "Upstream service returned an invalid response."},
	CodeProviderConfiguration:   {TypeAPI, http.StatusBadGateway, "Upstream service configuration error."},
	CodeNoProviderAvailable:     {TypeAPI, http.StatusServiceUnavailable, "No provider is currently available."},
	CodeServiceUnavailable:      {TypeAPI, http.StatusServiceUnavailable, "Service is unavailable."},
	CodeGatewayTimeout:          {TypeAPI, http.StatusGatewayTimeout, "Gateway request timed out."},
}

// AllCodes returns every code the renderer may emit.
func AllCodes() []Code {
	codes := make([]Code, 0, len(specifications))
	for code := range specifications {
		codes = append(codes, code)
	}
	return codes
}

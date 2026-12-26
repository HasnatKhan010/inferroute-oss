package provider

import "inferroute/internal/apperr"

// ClientError maps an exhausted provider failure to the canonical client-facing error.
func ClientError(err *Error) *apperr.Error {
	if err == nil {
		return apperr.Upstream(nil)
	}
	switch err.Kind {
	case KindInvalidRequest:
		return apperr.InvalidParam("", "")
	case KindContextLength:
		return apperr.ContextLengthExceeded("")
	case KindContentFilter:
		return apperr.ContentFilter()
	case KindUnsupported:
		return apperr.UnsupportedCapability("", "")
	case KindRateLimit:
		return apperr.ProviderRateLimited(err.RetryAfter)
	case KindQuotaExceeded, KindAuth, KindPermission, KindNotFound:
		return apperr.ProviderConfiguration(err)
	case KindMalformedResponse:
		return apperr.UpstreamInvalidResponse(err)
	case KindTimeout:
		return apperr.GatewayTimeout(err)
	case KindOverloaded:
		return apperr.UpstreamUnavailable(err)
	case KindUpstreamError, KindNetwork, KindUnknown:
		return apperr.Upstream(err)
	case KindCanceled:
		return nil
	default:
		return apperr.Upstream(err)
	}
}

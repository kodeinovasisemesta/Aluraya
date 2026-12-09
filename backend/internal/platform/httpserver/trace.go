package httpserver

// Wire-format reference: https://www.w3.org/TR/trace-context/#traceparent-header
// This implements version-00 request context and local log correlation only;
// no external trace exporter or opaque tracestate logging is enabled.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

type traceKey struct{}
type TraceContext struct{ TraceID, SpanID, ParentSpanID, Flags string }

func TraceFromContext(ctx context.Context) (TraceContext, bool) {
	v, ok := ctx.Value(traceKey{}).(TraceContext)
	return v, ok
}

var traceParentPattern = regexp.MustCompile(`^00-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})$`)

func newTrace(headers http.Header) (TraceContext, error) {
	var result TraceContext
	values := headers.Values("traceparent")
	if len(values) == 1 {
		parts := traceParentPattern.FindStringSubmatch(values[0])
		if len(parts) == 4 && parts[1] != strings.Repeat("0", 32) && parts[2] != strings.Repeat("0", 16) {
			result.TraceID = parts[1]
			result.ParentSpanID = parts[2]
			flags, _ := strconv.ParseUint(parts[3], 16, 8)
			result.Flags = "00"
			if flags&1 == 1 {
				result.Flags = "01"
			}
		}
	}
	if result.TraceID == "" {
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return TraceContext{}, errors.New("trace identifier unavailable")
		}
		result.TraceID = hex.EncodeToString(id[:])
		if result.TraceID == strings.Repeat("0", 32) {
			return TraceContext{}, errors.New("trace identifier unavailable")
		}
		result.Flags = "00"
	}
	var span [8]byte
	if _, err := rand.Read(span[:]); err != nil {
		return TraceContext{}, errors.New("span identifier unavailable")
	}
	result.SpanID = hex.EncodeToString(span[:])
	if result.SpanID == strings.Repeat("0", 16) || result.SpanID == result.ParentSpanID {
		return TraceContext{}, errors.New("span identifier unavailable")
	}
	return result, nil
}

func (t TraceContext) ParentHeader() string {
	return "00-" + t.TraceID + "-" + t.SpanID + "-" + t.Flags
}

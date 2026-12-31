package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/config"
	"go.laravel.com/date"
)

type ctxKey string

const (
	requestIDKey   ctxKey = "halo_request_id"
	traceParentKey ctxKey = "halo_traceparent"
	reporterKey    ctxKey = "halo_error_reporter"

	maxRecentReports = 50
	defaultTimeout   = 2 * time.Second
)

var (
	requestIDPattern   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
	traceParentPattern = regexp.MustCompile(`^[0-9a-f]{2}-[0-9a-f]{32}-[0-9a-f]{16}-[0-9a-f]{2}$`)
	bearerPattern      = regexp.MustCompile(`(?i)\b(Bearer|Basic)\s+[A-Za-z0-9._~+/=-]+`)
	urlUserInfoPattern = regexp.MustCompile(`(https?://)([^/\s@]+)@`)
	inlineKVPattern    = regexp.MustCompile(`(?i)\b(password|passwd|secret|token|api[_-]?key|authorization|cookie|access[_-]?key|private[_-]?key)\s*([=:])\s*([^\s,;'"&]+)`)
)

var sensitiveKeyFragments = []string{
	"password",
	"passwd",
	"secret",
	"token",
	"authorization",
	"cookie",
	"apikey",
	"credential",
	"privatekey",
	"accesskey",
	"bearer",
	"signature",
	"body",
	"card",
	"cvv",
	"ssn",
	"email",
	"phone",
}

// ErrorReport is a redacted, correlated diagnostic payload sent to an optional sink.
type ErrorReport struct {
	Timestamp   string         `json:"timestamp"`
	RequestID   string         `json:"requestId,omitempty"`
	TraceParent string         `json:"traceparent,omitempty"`
	Component   string         `json:"component"`
	Operation   string         `json:"operation"`
	Message     string         `json:"message"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

// Sink delivers redacted error reports to an external or in-memory destination.
type Sink interface {
	Send(ctx context.Context, report ErrorReport) error
}

// SinkFunc adapts a function to Sink.
type SinkFunc func(ctx context.Context, report ErrorReport) error

func (f SinkFunc) Send(ctx context.Context, report ErrorReport) error {
	return f(ctx, report)
}

// HTTPSink posts JSON ErrorReports to a configured endpoint with bounded timeouts.
type HTTPSink struct {
	Endpoint string
	Client   *http.Client
}

func (s *HTTPSink) Send(ctx context.Context, report ErrorReport) error {
	if strings.TrimSpace(s.Endpoint) == "" {
		return nil
	}
	payload, err := json.Marshal(report)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if report.RequestID != "" {
		req.Header.Set("X-Request-ID", report.RequestID)
	}
	if report.TraceParent != "" {
		req.Header.Set("traceparent", report.TraceParent)
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: defaultTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("error reporting provider returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// Options configures a Reporter instance.
type Options struct {
	Enabled bool
	Sink    Sink
	Timeout time.Duration
}

// ReporterStats captures operational telemetry for the error reporter itself.
type ReporterStats struct {
	Enabled bool          `json:"enabled"`
	Sent    int           `json:"sent"`
	Failed  int           `json:"failed"`
	Dropped int           `json:"dropped"`
	Recent  []ErrorReport `json:"recent"`
}

// Reporter records and forwards redacted errors without ever failing callers.
type Reporter struct {
	mu      sync.Mutex
	enabled bool
	sink    Sink
	timeout time.Duration
	sent    int
	failed  int
	dropped int
	recent  []ErrorReport
}

// New constructs a Reporter with bounded sink timeouts.
func New(opts Options) *Reporter {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	return &Reporter{
		enabled: opts.Enabled,
		sink:    opts.Sink,
		timeout: timeout,
	}
}

// NewFromEnv configures the default application Reporter from environment settings.
func NewFromEnv(env *config.Env) *Reporter {
	enabled := true
	if env != nil {
		optOut := strings.ToLower(strings.TrimSpace(env.String("OBSERVABILITY_OPT_OUT")))
		if optOut == "true" || optOut == "1" || optOut == "yes" {
			enabled = false
		}
		explicit := strings.ToLower(strings.TrimSpace(env.String("ERROR_REPORTING_ENABLED")))
		if explicit == "false" || explicit == "0" || explicit == "no" {
			enabled = false
		}
	}
	var sink Sink
	if env != nil {
		if endpoint := strings.TrimSpace(env.String("ERROR_REPORTING_ENDPOINT")); endpoint != "" {
			sink = &HTTPSink{Endpoint: endpoint}
		}
	}
	return New(Options{
		Enabled: enabled,
		Sink:    sink,
		Timeout: defaultTimeout,
	})
}

// SetSink swaps the delivery sink safely (useful for tests or isolated providers).
func (r *Reporter) SetSink(sink Sink) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.sink = sink
	r.mu.Unlock()
}

// SetEnabled toggles reporting on or off (opt-out support for X12).
func (r *Reporter) SetEnabled(enabled bool) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.enabled = enabled
	r.mu.Unlock()
}

// Report redacts and forwards an application error with strict provider-outage isolation.
// It never returns an error and never panics so caller workflows (such as publishing)
// cannot fail or retry due to telemetry outages (X12).
func (r *Reporter) Report(ctx context.Context, component, operation string, err error, metadata map[string]any) {
	if r == nil || err == nil {
		return
	}
	r.mu.Lock()
	enabled := r.enabled
	sink := r.sink
	timeout := r.timeout
	if !enabled {
		r.dropped++
		r.mu.Unlock()
		return
	}
	r.mu.Unlock()

	now := nowFromContext(ctx)
	report := ErrorReport{
		Timestamp:   now.Format(time.RFC3339Nano),
		RequestID:   RequestID(ctx),
		TraceParent: TraceParent(ctx),
		Component:   strings.TrimSpace(component),
		Operation:   strings.TrimSpace(operation),
		Message:     RedactString(err.Error()),
		Metadata:    RedactMap(metadata),
	}

	var sendErr error
	if sink != nil {
		sendErr = invokeSinkSafely(ctx, sink, report, timeout)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if sendErr != nil {
		r.failed++
		return
	}
	r.sent++
	r.recent = append(r.recent, report)
	if len(r.recent) > maxRecentReports {
		r.recent = r.recent[len(r.recent)-maxRecentReports:]
	}
}

func nowFromContext(ctx context.Context) (ts time.Time) {
	ts = time.Now().UTC()
	if ctx == nil {
		return ts
	}
	defer func() {
		if recover() != nil {
			ts = time.Now().UTC()
		}
	}()
	return date.Now(ctx).UTC()
}

func invokeSinkSafely(ctx context.Context, sink Sink, report ErrorReport, timeout time.Duration) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = errors.New("error reporting sink panicked")
		}
	}()
	baseCtx := context.Background()
	if ctx != nil {
		baseCtx = context.WithoutCancel(ctx)
	}
	sendCtx, cancel := context.WithTimeout(baseCtx, timeout)
	defer cancel()
	return sink.Send(sendCtx, report)
}

// Stats returns a snapshot of reporter counters and recent redacted reports.
func (r *Reporter) Stats() ReporterStats {
	if r == nil {
		return ReporterStats{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	recentCopy := make([]ErrorReport, len(r.recent))
	copy(recentCopy, r.recent)
	return ReporterStats{
		Enabled: r.enabled,
		Sent:    r.sent,
		Failed:  r.failed,
		Dropped: r.dropped,
		Recent:  recentCopy,
	}
}

// SanitizeRequestID accepts a safe caller-supplied request ID or generates a new one.
func SanitizeRequestID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if requestIDPattern.MatchString(trimmed) {
		return trimmed
	}
	id, err := nanoid.New()
	if err != nil {
		return fmt.Sprintf("req-%d", time.Now().UTC().UnixNano())
	}
	return "req_" + id
}

// SanitizeTraceParent preserves valid W3C traceparent headers and drops malformed values.
func SanitizeTraceParent(raw string) string {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if traceParentPattern.MatchString(trimmed) {
		return trimmed
	}
	return ""
}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

func RequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

func WithTraceParent(ctx context.Context, tp string) context.Context {
	if tp == "" {
		return ctx
	}
	return context.WithValue(ctx, traceParentKey, tp)
}

func TraceParent(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	tp, _ := ctx.Value(traceParentKey).(string)
	return tp
}

func WithReporter(ctx context.Context, rep *Reporter) context.Context {
	if rep == nil {
		return ctx
	}
	return context.WithValue(ctx, reporterKey, rep)
}

func FromContext(ctx context.Context) *Reporter {
	if ctx == nil {
		return nil
	}
	rep, _ := ctx.Value(reporterKey).(*Reporter)
	return rep
}

// ReportError sends a non-blocking, redacted error report using the context's Reporter.
func ReportError(ctx context.Context, component, operation string, err error, metadata map[string]any) {
	if rep := FromContext(ctx); rep != nil {
		rep.Report(ctx, component, operation, err, metadata)
	}
}

// RedactString scrubs bearer/basic tokens, URL credentials, and inline secrets.
func RedactString(raw string) string {
	if raw == "" {
		return ""
	}
	clean := urlUserInfoPattern.ReplaceAllString(raw, "${1}[REDACTED]@")
	clean = bearerPattern.ReplaceAllString(clean, "${1} [REDACTED]")
	clean = inlineKVPattern.ReplaceAllString(clean, "${1}${2}[REDACTED]")
	return clean
}

// RedactMap returns a deep copy of metadata with sensitive keys and secret strings redacted.
func RedactMap(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if isSensitiveKey(k) {
			out[k] = "[REDACTED]"
			continue
		}
		out[k] = redactValue(v)
	}
	return out
}

func isSensitiveKey(key string) bool {
	normalized := strings.ToLower(strings.TrimSpace(key))
	normalized = strings.ReplaceAll(normalized, "-", "")
	normalized = strings.ReplaceAll(normalized, "_", "")
	for _, frag := range sensitiveKeyFragments {
		if strings.Contains(normalized, frag) {
			return true
		}
	}
	return false
}

func redactValue(v any) any {
	switch val := v.(type) {
	case string:
		return RedactString(val)
	case map[string]any:
		return RedactMap(val)
	case map[string]string:
		out := make(map[string]any, len(val))
		for k, s := range val {
			if isSensitiveKey(k) {
				out[k] = "[REDACTED]"
			} else {
				out[k] = RedactString(s)
			}
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = redactValue(item)
		}
		return out
	case []string:
		out := make([]string, len(val))
		for i, item := range val {
			out[i] = RedactString(item)
		}
		return out
	default:
		return v
	}
}

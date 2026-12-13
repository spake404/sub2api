package requesttiming

import (
	"context"
	"io"
	"math"
	"net/http"
	"sync"
	"time"
)

type inboundBodyMeterKey struct{}

func WithInboundBodyMeter(base, parent context.Context) context.Context {
	if meter := InboundBodyMeterFromContext(parent); meter != nil {
		return context.WithValue(base, inboundBodyMeterKey{}, meter)
	}
	return base
}

// InboundBodyObservation captures server-observed inbound request body size and
// socket read/upload duration before any gateway preread or decompression.
type InboundBodyObservation struct {
	Bytes  int64
	ReadMs float64
}

// InboundBodyMeter tracks wire bytes and elapsed Read duration for an inbound
// HTTP request body.
type InboundBodyMeter struct {
	mu           sync.Mutex
	started      bool
	complete     bool
	expected     int64
	bytes        int64
	readDuration time.Duration
}

type meteredReadCloser struct {
	io.ReadCloser
	req   *http.Request
	meter *InboundBodyMeter
}

// MeterRequestBody wraps req.Body once and stores the meter in req.Context().
// Subsequent calls on the same request are no-ops so outer router and route-group
// middlewares never double-count.
func MeterRequestBody(req *http.Request) {
	if req == nil {
		return
	}
	switch req.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return
	}
	if InboundBodyMeterFromContext(req.Context()) != nil {
		return
	}
	meter := &InboundBodyMeter{expected: req.ContentLength}
	if req.Body == nil || req.Body == http.NoBody {
		if req.Method == http.MethodPost || req.Method == http.MethodPut || req.Method == http.MethodPatch {
			meter.started = true
			meter.complete = true
			*req = *req.WithContext(context.WithValue(req.Context(), inboundBodyMeterKey{}, meter))
		}
		return
	}
	*req = *req.WithContext(context.WithValue(req.Context(), inboundBodyMeterKey{}, meter))
	req.Body = &meteredReadCloser{
		ReadCloser: req.Body,
		req:        req,
		meter:      meter,
	}
}

// InboundBodyMeterFromContext retrieves the request-scoped InboundBodyMeter.
func InboundBodyMeterFromContext(ctx context.Context) *InboundBodyMeter {
	if ctx == nil {
		return nil
	}
	m, _ := ctx.Value(inboundBodyMeterKey{}).(*InboundBodyMeter)
	return m
}

// ObserveInboundBody returns the observed inbound body byte size and read
// duration in milliseconds when at least one read occurred (or an explicit empty
// POST/PUT/PATCH body was observed).
func ObserveInboundBody(ctx context.Context) (InboundBodyObservation, bool) {
	m := InboundBodyMeterFromContext(ctx)
	if m == nil {
		return InboundBodyObservation{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.complete {
		return InboundBodyObservation{}, false
	}
	ms := float64(m.readDuration) / float64(time.Millisecond)
	if ms < 0 {
		ms = 0
	}
	ms = math.Round(ms*100) / 100
	return InboundBodyObservation{
		Bytes:  m.bytes,
		ReadMs: ms,
	}, true
}

func (b *meteredReadCloser) Read(p []byte) (int, error) {
	var ctx context.Context
	if b.req != nil {
		ctx = b.req.Context()
	}
	start := Now(ctx)
	n, err := b.ReadCloser.Read(p)
	end := Now(ctx)

	b.meter.mu.Lock()
	b.meter.started = true
	if n > 0 {
		b.meter.bytes += int64(n)
	}
	if elapsed := end.Sub(start); elapsed > 0 {
		b.meter.readDuration += elapsed
	}
	b.meter.complete = (err == nil || err == io.EOF) && (b.meter.expected >= 0 && b.meter.bytes == b.meter.expected || b.meter.expected < 0 && err == io.EOF)
	b.meter.mu.Unlock()
	return n, err
}

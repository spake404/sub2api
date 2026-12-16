package service

import (
	"context"
	"errors"
	"io"
	"math"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/Wei-Shaw/sub2api/internal/requestcapture"
	coderws "github.com/coder/websocket"
)

// Track unexpanded client payloads. Sum durations before rounding, excluding
// waits for the next message, local acknowledgements and media expansion.
type wsClientUpload struct {
	bytes   int64
	elapsed time.Duration
	arrival time.Time
}

func (u *wsClientUpload) add(part wsClientUpload) {
	u.bytes += part.bytes
	u.elapsed += part.elapsed
}

func (u wsClientUpload) milliseconds() float64 {
	return math.Round(float64(u.elapsed)/float64(time.Millisecond)*100) / 100
}

type openAIWSClientReadResult struct {
	openAIWSClientRead
	err error
}

func readOpenAIWSClientFrameTimed(readCtx, clockCtx context.Context, conn *coderws.Conn) (openAIWSClientRead, error) {
	kind, reader, err := conn.Reader(readCtx)
	if err != nil {
		return openAIWSClientRead{}, err
	}
	started := requesttiming.Now(clockCtx)
	payload, err := io.ReadAll(reader)
	if err != nil {
		return openAIWSClientRead{}, err
	}
	arrival := requesttiming.Now(clockCtx)
	elapsed := arrival.Sub(started)
	if elapsed < 0 {
		elapsed = 0
	}
	return openAIWSClientRead{messageType: kind, payload: payload, upload: wsClientUpload{
		bytes: int64(len(payload)), elapsed: elapsed, arrival: arrival,
	}}, nil
}

// ReadOpenAIWSClientMessage keeps one reader alive while control events send
// their close frame, then closes the transport and joins that reader.
func ReadOpenAIWSClientMessage(
	controlCtx context.Context,
	conn *coderws.Conn,
	timeout time.Duration,
	timeoutStatus coderws.StatusCode,
	timeoutReason string,
) (coderws.MessageType, []byte, error) {
	return readOpenAIWSClientMessageWithTimeoutStart(
		controlCtx,
		conn,
		timeout,
		timeoutStatus,
		timeoutReason,
		nil,
		nil,
	)
}

type openAIWSUploadKey struct{}

// ReadOpenAIWSClientMessageWithArrival samples receipt before capture/preflight
// work. Existing callers keep the original read API and legacy timer baseline.
func ReadOpenAIWSClientMessageWithArrival(controlCtx context.Context, conn *coderws.Conn, timeout time.Duration, status coderws.StatusCode, reason string) (coderws.MessageType, []byte, time.Time, error) {
	kind, payload, arrival, _, err := ReadOpenAIWSClientMessageWithTiming(controlCtx, conn, timeout, status, reason)
	return kind, payload, arrival, err
}

// ReadOpenAIWSClientMessageWithTiming also reports the payload read duration
// after the WebSocket message header arrives (excluding inter-turn idle wait).
func ReadOpenAIWSClientMessageWithTiming(controlCtx context.Context, conn *coderws.Conn, timeout time.Duration, status coderws.StatusCode, reason string) (coderws.MessageType, []byte, time.Time, float64, error) {
	kind, payload, arrival, ms, _, err := ReadOpenAIWSClientMessageWithUpload(controlCtx, conn, timeout, status, reason)
	return kind, payload, arrival, ms, err
}

// ReadOpenAIWSClientMessageWithUpload returns the original body size even when
// a buffered audio reference is replaced with an inline data URL.
func ReadOpenAIWSClientMessageWithUpload(ctx context.Context, conn *coderws.Conn, timeout time.Duration, status coderws.StatusCode, reason string) (coderws.MessageType, []byte, time.Time, float64, int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var upload wsClientUpload
	kind, payload, err := ReadOpenAIWSClientMessage(context.WithValue(ctx, openAIWSUploadKey{}, &upload), conn, timeout, status, reason)
	return kind, payload, upload.arrival, upload.milliseconds(), upload.bytes, err
}

// readOpenAIWSClientMessageWithTimeoutStart supports readers whose timeout
// starts after a state transition, such as a completed passthrough turn. When
// timeoutActive is nil, a positive timeout starts immediately.
func readOpenAIWSClientMessageWithTimeoutStart(
	controlCtx context.Context,
	conn *coderws.Conn,
	timeout time.Duration,
	timeoutStatus coderws.StatusCode,
	timeoutReason string,
	timeoutStart <-chan struct{},
	timeoutActive func() bool,
) (coderws.MessageType, []byte, error) {
	if conn == nil {
		return 0, nil, errors.New("openai websocket client connection is nil")
	}
	if controlCtx == nil {
		controlCtx = context.Background()
	}

	readDone := make(chan openAIWSClientReadResult, 1)
	go func() {
		frame, err := readOpenAIWSMediaFrame(controlCtx, conn)
		readDone <- openAIWSClientReadResult{openAIWSClientRead: frame, err: err}
	}()

	var timer *time.Timer
	var timeoutCh <-chan time.Time
	startTimeout := func() {
		if timeout <= 0 || (timeoutActive != nil && !timeoutActive()) {
			return
		}
		if timer == nil {
			timer = time.NewTimer(timeout)
		} else {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(timeout)
		}
		timeoutCh = timer.C
	}
	if timeoutActive == nil || timeoutActive() {
		startTimeout()
	}
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	closeAndJoin := func(status coderws.StatusCode, reason string, cause error) (coderws.MessageType, []byte, error) {
		_ = conn.Close(status, reason)
		_ = conn.CloseNow()
		<-readDone
		return 0, nil, NewOpenAIWSClientCloseError(status, reason, cause)
	}

	for {
		select {
		case result := <-readDone:
			if result.err == nil {
				if upload, ok := controlCtx.Value(openAIWSUploadKey{}).(*wsClientUpload); ok {
					*upload = result.upload
				}
				capture := requestcapture.FromContext(controlCtx)
				capture.SetProtocol("websocket")
				capture.ClientFrame(result.payload)
			}
			return result.messageType, result.payload, result.err
		case <-timeoutStart:
			startTimeout()
		case <-timeoutCh:
			return closeAndJoin(timeoutStatus, timeoutReason, context.DeadlineExceeded)
		case <-controlCtx.Done():
			cause := context.Cause(controlCtx)
			if errors.Is(cause, ErrOpenAIWSIngressLeaseLost) || errors.Is(cause, ErrAPIKeySlotLeaseLost) {
				return closeAndJoin(
					coderws.StatusTryAgainLater,
					"websocket ingress capacity lease lost; please reconnect",
					cause,
				)
			}
			return closeAndJoin(coderws.StatusGoingAway, "websocket request canceled", cause)
		}
	}
}

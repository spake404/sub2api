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

type openAIWSClientReadResult struct {
	receivedAt  time.Time
	readMs      float64
	messageType coderws.MessageType
	payload     []byte
	err         error
}

func readOpenAIWSClientFrameTimed(readCtx, clockCtx context.Context, conn *coderws.Conn) (coderws.MessageType, []byte, float64, error) {
	messageType, reader, err := conn.Reader(readCtx)
	if err != nil {
		return 0, nil, 0, err
	}
	readStart := requesttiming.Now(clockCtx)
	payload, err := io.ReadAll(reader)
	elapsedMs := float64(requesttiming.Now(clockCtx).Sub(readStart)) / float64(time.Millisecond)
	if elapsedMs < 0 {
		elapsedMs = 0
	}
	readMs := math.Round(elapsedMs*100) / 100
	if err != nil {
		return 0, nil, 0, err
	}
	return messageType, payload, readMs, nil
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

type openAIWSFrameArrivalKey struct{}
type openAIWSFrameReadMsKey struct{}

// ReadOpenAIWSClientMessageWithArrival samples receipt before capture/preflight
// work. Existing callers keep the original read API and legacy timer baseline.
func ReadOpenAIWSClientMessageWithArrival(controlCtx context.Context, conn *coderws.Conn, timeout time.Duration, status coderws.StatusCode, reason string) (coderws.MessageType, []byte, time.Time, error) {
	if controlCtx == nil {
		controlCtx = context.Background()
	}
	var arrival time.Time
	kind, payload, err := ReadOpenAIWSClientMessage(context.WithValue(controlCtx, openAIWSFrameArrivalKey{}, &arrival), conn, timeout, status, reason)
	return kind, payload, arrival, err
}

// ReadOpenAIWSClientMessageWithTiming also reports the payload read duration
// after the WebSocket message header arrives (excluding inter-turn idle wait).
func ReadOpenAIWSClientMessageWithTiming(controlCtx context.Context, conn *coderws.Conn, timeout time.Duration, status coderws.StatusCode, reason string) (coderws.MessageType, []byte, time.Time, float64, error) {
	if controlCtx == nil {
		controlCtx = context.Background()
	}
	var arrival time.Time
	var readMs float64
	timedCtx := context.WithValue(context.WithValue(controlCtx, openAIWSFrameArrivalKey{}, &arrival), openAIWSFrameReadMsKey{}, &readMs)
	kind, payload, err := ReadOpenAIWSClientMessage(timedCtx, conn, timeout, status, reason)
	return kind, payload, arrival, readMs, err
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
		messageType, payload, readMs, err := readOpenAIWSClientFrameTimed(context.Background(), controlCtx, conn)
		readDone <- openAIWSClientReadResult{messageType: messageType, payload: payload, err: err, receivedAt: requesttiming.Now(controlCtx), readMs: readMs}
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
				if arrival, ok := controlCtx.Value(openAIWSFrameArrivalKey{}).(*time.Time); ok {
					*arrival = result.receivedAt
				}
				if readMsPtr, ok := controlCtx.Value(openAIWSFrameReadMsKey{}).(*float64); ok {
					*readMsPtr = result.readMs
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

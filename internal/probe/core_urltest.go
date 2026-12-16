//go:build probe_mihomo || probe_singbox

package probe

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

type urlTestTarget struct {
	raw     string
	address string
}

type urlTestOptions struct {
	dialer              Dialer
	timeout             time.Duration
	connectTimeout      time.Duration
	expectedStatus      expectedStatusMatcher
	tlsClientConfig     *tls.Config
	resetStartAfterDial func(net.Conn) bool
	now                 func() time.Time
}

func runURLTest(ctx context.Context, target urlTestTarget, options urlTestOptions) (time.Duration, error) {
	if options.dialer == nil {
		return 0, errors.New("url test dialer is required")
	}
	now := options.now
	if now == nil {
		now = time.Now
	}
	reqCtx := ctx
	var cancelReq context.CancelFunc
	if options.connectTimeout <= 0 && options.timeout > 0 {
		reqCtx, cancelReq = context.WithTimeout(ctx, options.timeout)
		defer cancelReq()
	}
	start := now()
	dialCtx := reqCtx
	var cancelDial context.CancelFunc
	if options.connectTimeout > 0 {
		dialCtx, cancelDial = context.WithTimeout(ctx, options.connectTimeout)
	}
	conn, err := options.dialer.DialContext(dialCtx, "tcp", target.address)
	if cancelDial != nil {
		cancelDial()
	}
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()
	if options.resetStartAfterDial != nil && options.resetStartAfterDial(conn) {
		start = now()
	}
	if options.connectTimeout > 0 && options.timeout > 0 {
		reqCtx, cancelReq = context.WithTimeout(ctx, options.timeout)
		defer cancelReq()
	}

	tlsConfig := options.tlsClientConfig
	if tlsConfig != nil {
		tlsConfig = tlsConfig.Clone()
	}
	var connConsumed atomic.Bool
	transport := &http.Transport{
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			if connConsumed.Swap(true) {
				return nil, errors.New("url test connection already consumed")
			}
			return conn, nil
		},
		TLSClientConfig: tlsConfig,
	}
	defer transport.CloseIdleConnections()
	client := http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	request, err := http.NewRequestWithContext(reqCtx, http.MethodHead, target.raw, nil)
	if err != nil {
		return 0, err
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, err
	}
	defer func() { _ = response.Body.Close() }()
	duration := now().Sub(start)
	if !options.expectedStatus.Match(response.StatusCode) {
		return duration, fmt.Errorf(
			"response status %d did not match expected_status %s",
			response.StatusCode,
			options.expectedStatus.String(),
		)
	}
	return duration, nil
}

package httpserver

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeBuilds stands in for the API server: Shutdown returns once its "build" has run.
type fakeBuilds struct {
	buildTime time.Duration
}

func (f fakeBuilds) Shutdown(ctx context.Context) {
	select {
	case <-time.After(f.buildTime):
	case <-ctx.Done():
	}
}

// startStreamingServer serves a handler that keeps every response open until the client
// goes away, like an event stream.
func startStreamingServer(t *testing.T) (*http.Server, string) {
	t.Helper()

	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := &http.Server{
		ReadHeaderTimeout: time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	return srv, "http://" + ln.Addr().String()
}

// openStream starts a long-lived request and returns once its headers have arrived.
func openStream(t *testing.T, url string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func timeShutdown(srv *http.Server, builds buildWaiter) time.Duration {
	start := time.Now()
	shutdown(srv, builds)
	return time.Since(start)
}

func TestShutdownIdleWithOpenStreamIsPrompt(t *testing.T) {
	srv, url := startStreamingServer(t)
	openStream(t, url)

	elapsed := timeShutdown(srv, fakeBuilds{})

	assert.Less(t, elapsed, 2*time.Second, "an open stream must not hold shutdown for the build grace period")
}

func TestShutdownWaitsForBuildInProgress(t *testing.T) {
	srv, url := startStreamingServer(t)
	openStream(t, url)

	build := 1500 * time.Millisecond
	elapsed := timeShutdown(srv, fakeBuilds{buildTime: build})

	assert.GreaterOrEqual(t, elapsed, build, "shutdown must wait for the build")
	assert.Less(t, elapsed, build+2*time.Second)
}

// TestSigtermExitsPromptly builds the real binary, holds a request open, sends SIGTERM and
// times the exit.
func TestSigtermExitsPromptly(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}

	addr := freeAddr(t)
	cmd := startBinary(t, buildBinary(t), addr)
	holdRequestOpen(t, addr)

	start := time.Now()
	require.NoError(t, cmd.Process.Signal(syscall.SIGTERM))
	err := cmd.Wait()
	elapsed := time.Since(start)

	require.NoError(t, err, "StencilBox should exit cleanly on SIGTERM")
	assert.Less(t, elapsed, 3*time.Second, "an idle server should exit well within the container stop timeout")
}

func buildBinary(t *testing.T) string {
	t.Helper()

	bin := filepath.Join(t.TempDir(), "StencilBox")
	out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "../..").CombinedOutput()
	require.NoError(t, err, string(out))
	return bin
}

func freeAddr(t *testing.T) string {
	t.Helper()

	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())
	return addr
}

func startBinary(t *testing.T, bin, addr string) *exec.Cmd {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "buildconfigs"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("configVersion: 1\ndatabase:\n  enabled: false\n"), 0o600))

	cmd := exec.CommandContext(t.Context(), bin, "-configdir", dir)
	cmd.Env = append(os.Environ(),
		"PORT="+addr,
		"STENCILBOX_OUTPUT_DIR="+filepath.Join(dir, "output"),
		"STENCILBOX_STATE_DIR="+filepath.Join(dir, "state"),
	)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	waitForListener(t, addr)
	return cmd
}

func waitForListener(t *testing.T, addr string) {
	t.Helper()

	require.Eventually(t, func() bool {
		conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", addr)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	}, 30*time.Second, 50*time.Millisecond)
}

// holdRequestOpen sends a request whose body never finishes, so its handler stays busy.
func holdRequestOpen(t *testing.T, addr string) {
	t.Helper()

	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", addr)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	w := bufio.NewWriter(conn)
	_, err = w.WriteString("POST /api/StencilBox.clientapi.v1.StencilBoxApiService/GetStatus HTTP/1.1\r\n" +
		"Host: localhost\r\nContent-Type: application/json\r\nContent-Length: 1000\r\n\r\n{")
	require.NoError(t, err)
	require.NoError(t, w.Flush())

	// Let the server start handling it before the signal arrives.
	time.Sleep(200 * time.Millisecond)
}

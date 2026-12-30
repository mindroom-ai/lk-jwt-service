// Copyright 2026 Element Creations Ltd.
//
// SPDX-License-Identifier: AGPL-3.0-only OR LicenseRef-Element-Commercial
// Please see LICENSE files in the repository root for full details.

package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func TestHealthcheck(t *testing.T) {
	const child = "TEST_HEALTHCHECK_PROCESS"
	if os.Getenv(child) == "1" {
		main()
		return
	}

	runProbe := func(t *testing.T, bind, legacy string, exitCode int, diagnostic string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestHealthcheck$")
		cmd.Env = []string{child + "=1", "LIVEKIT_JWT_BIND=" + bind, "LIVEKIT_JWT_PORT=" + legacy}
		output, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != exitCode {
			t.Errorf("probe should exit %d, got %v: %s", exitCode, err, output)
		}
		if !strings.Contains(string(output), diagnostic) {
			t.Errorf("probe did not report %q: %s", diagnostic, output)
		}
	}

	for _, tt := range []struct {
		name, bind, legacy string
		status, exitCode   int
	}{
		{"port-only bind", ":PORT", "", http.StatusOK, 0},
		{"IPv6 wildcard with IPv4 listener", "[::]:PORT", "", http.StatusOK, 0},
		{"explicit bind", "HOST", "", http.StatusOK, 0},
		{"legacy port", "", "PORT", http.StatusOK, 0},
		{"conflicting settings", "HOST", "PORT", http.StatusOK, 1},
		{"bare bind is invalid", "PORT", "", http.StatusOK, 1},
		{"unavailable", "HOST", "", http.StatusServiceUnavailable, 1},
		{"redirect to healthy endpoint", "HOST", "", http.StatusFound, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/healthz":
					if tt.status == http.StatusFound {
						http.Redirect(w, r, "/other", tt.status)
					} else {
						w.WriteHeader(tt.status)
					}
				case "/other":
					w.WriteHeader(http.StatusOK)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			addr := server.Listener.Addr().String()
			_, port, err := net.SplitHostPort(addr)
			if err != nil {
				t.Fatal(err)
			}
			resolve := strings.NewReplacer("HOST", addr, "PORT", port)
			var diagnostic string
			if tt.status != http.StatusOK {
				diagnostic = fmt.Sprintf("status code %d", tt.status)
			}
			runProbe(t, resolve.Replace(tt.bind), resolve.Replace(tt.legacy), tt.exitCode, diagnostic)
		})
	}

	t.Run("dual-stack localhost with a healthy IPv6 decoy", func(t *testing.T) {
		listener, err := net.Listen("tcp", "localhost:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := listener.Addr().(*net.TCPAddr)
		if !addr.IP.Equal(net.IPv4(127, 0, 0, 1)) {
			_ = listener.Close()
			t.Skip("localhost does not bind on IPv4 loopback")
		}
		serve := func(listener net.Listener, status int) *http.Server {
			server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
			})}
			go func() { _ = server.Serve(listener) }()
			t.Cleanup(func() { _ = server.Close() })
			return server
		}
		server := serve(listener, http.StatusServiceUnavailable)

		port := strconv.Itoa(addr.Port)
		decoyListener, err := net.Listen("tcp6", net.JoinHostPort("::1", port))
		if err != nil {
			t.Skipf("IPv6 loopback unavailable: %v", err)
		}
		serve(decoyListener, http.StatusOK)

		runProbe(t, "localhost:"+port, "", 1, "status code 503")
		runProbe(t, ":"+port, "", 1, "status code 503")
		if err := server.Close(); err != nil {
			t.Fatal(err)
		}
		runProbe(t, "localhost:"+port, "", 1, "connection error")
	})
}

func TestProbeAddressesIPv6(t *testing.T) {
	for _, tt := range []struct{ bind, primary, fallback string }{
		{"[::]:8080", "[::1]:8080", "127.0.0.1:8080"},
		{"[2001:db8::2]:8080", "[2001:db8::2]:8080", ""},
	} {
		primary, fallback, err := probeAddresses(t.Context(), tt.bind)
		if err != nil || primary != tt.primary || fallback != tt.fallback {
			t.Errorf("probeAddresses(%q) = %q, %q, %v; want %q, %q", tt.bind, primary, fallback, err, tt.primary, tt.fallback)
		}
	}
}

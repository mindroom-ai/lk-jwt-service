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
	"strings"
	"testing"
)

func TestHealthcheck(t *testing.T) {
	const child = "TEST_HEALTHCHECK_PROCESS"
	if os.Getenv(child) == "1" {
		main()
		return
	}

	for _, tt := range []struct {
		name, bind, legacy string
		status, exitCode   int
	}{
		{"port-only bind", ":PORT", "", http.StatusOK, 0},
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
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestHealthcheck$")
			cmd.Env = []string{child + "=1", "LIVEKIT_JWT_BIND=" + resolve.Replace(tt.bind), "LIVEKIT_JWT_PORT=" + resolve.Replace(tt.legacy)}
			output, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tt.exitCode {
				t.Fatalf("probe should exit %d, got %v: %s", tt.exitCode, err, output)
			}
			if tt.status != http.StatusOK && !strings.Contains(string(output), fmt.Sprintf("status code %d", tt.status)) {
				t.Fatalf("probe did not report HTTP %d: %s", tt.status, output)
			}
		})
	}
}

func TestProbeURLIPv6(t *testing.T) {
	for _, tt := range []struct{ bind, want string }{
		{"[::]:8080", "http://[::1]:8080/healthz"},
		{"[2001:db8::2]:8080", "http://[2001:db8::2]:8080/healthz"},
	} {
		got, err := probeURL(t.Context(), tt.bind)
		if err != nil || got != tt.want {
			t.Errorf("probeURL(%q) = %q, %v; want %q", tt.bind, got, err, tt.want)
		}
	}
}

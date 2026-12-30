// Copyright 2025 Element Creations Ltd.
// Copyright 2023 - 2025 New Vector Ltd.
//
// SPDX-License-Identifier: AGPL-3.0-only OR LicenseRef-Element-Commercial
// Please see LICENSE files in the repository root for full details.

package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"lk-jwt-service/internal/bind"
)

func main() {
	if err := checkHealth(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// probeAddresses pins a concrete host to the same single address as Go's TCP listener.
// Only a wildcard bind may use both loopback families.
func probeAddresses(ctx context.Context, address string) (string, string, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", "", fmt.Errorf("invalid JWT bind address: %w", err)
	}
	portNumber, err := net.DefaultResolver.LookupPort(ctx, "tcp", port)
	if err != nil {
		return "", "", fmt.Errorf("invalid JWT bind port: %w", err)
	}
	if portNumber == 0 {
		return "", "", errors.New("cannot probe an ephemeral JWT bind port")
	}
	port = strconv.Itoa(portNumber)

	first, second := "127.0.0.1", "::1"
	if host != "" {
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return "", "", fmt.Errorf("invalid JWT bind host: %w", err)
		}
		// net.Listen("tcp", ...) uses the first IPv4 result, or the first IPv6 result if none exist.
		ip := ips[0]
		for _, candidate := range ips {
			if candidate.IP.To4() != nil {
				ip = net.IPAddr{IP: candidate.IP}
				break
			}
		}
		if !ip.IP.IsUnspecified() {
			return net.JoinHostPort(ip.String(), port), "", nil
		}
		if ip.IP.To4() == nil {
			first, second = second, first
		}
	}
	return net.JoinHostPort(first, port), net.JoinHostPort(second, port), nil
}

func checkHealth() error {
	address, err := bind.Address()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	primary, fallback, err := probeAddresses(ctx, address)
	if err != nil {
		return err
	}
	endpoint := url.URL{Scheme: "http", Host: primary, Path: "/healthz"}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return err
	}
	dialer := &net.Dialer{}
	client := &http.Client{
		// Probe the issuer directly; a proxy or redirect could report another server's health.
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				conn, err := dialer.DialContext(ctx, network, addr)
				if err != nil && fallback != "" {
					// Try the other family only before connecting, never after an HTTP failure.
					return dialer.DialContext(ctx, network, fallback)
				}
				return conn, err
			},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("connection error: %w", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck failed with status code %d", resp.StatusCode)
	}
	return nil
}

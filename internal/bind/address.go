// Copyright 2025 Element Creations Ltd.
// Copyright 2023 - 2025 New Vector Ltd.
//
// SPDX-License-Identifier: AGPL-3.0-only OR LicenseRef-Element-Commercial
// Please see LICENSE files in the repository root for full details.

package bind

import (
	"errors"
	"log/slog"
	"os"
)

// Address resolves the listener address shared by the issuer and its health checker.
func Address() (string, error) {
	address := os.Getenv("LIVEKIT_JWT_BIND")
	port := os.Getenv("LIVEKIT_JWT_PORT")
	if address != "" {
		if port != "" {
			return "", errors.New("LIVEKIT_JWT_BIND and LIVEKIT_JWT_PORT must not be set together")
		}
		return address, nil
	}
	if port == "" {
		return ":8080", nil
	}
	slog.Warn("!!! LIVEKIT_JWT_PORT is deprecated, use LIVEKIT_JWT_BIND !!!")
	return ":" + port, nil
}

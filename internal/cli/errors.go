// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

const (
	ExitSuccess     = 0
	ExitOperational = 1
	ExitUsage       = 2
	ExitAuth        = 3
	ExitBackend     = 4

	Success          = ExitSuccess
	Operational      = ExitOperational
	Usage            = ExitUsage
	Auth             = ExitAuth
	Backend          = ExitBackend
	OperationalError = ExitOperational
	UsageError       = ExitUsage
	AuthError        = ExitAuth
	BackendError     = ExitBackend
)

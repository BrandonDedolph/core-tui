//go:build tools

// The core CLI is built from core-lib at the version go.mod pins and
// shipped beside core-tui, which runs it for elevated writes. Importing it
// here keeps its dependencies (cobra) in go.mod and go.sum, so
// `go build github.com/BrandonDedolph/core-lib/cmd/core` works from this
// module without a go.work.
package tools

import _ "github.com/BrandonDedolph/core-lib/cmd/core"

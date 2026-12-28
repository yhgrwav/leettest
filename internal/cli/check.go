package cli

import (
	"io"
)

// RunCheck validates a scenario file offline: it parses the config, compiles
// the local schema, resolves every call, step and flow part against it and
// checks every dataset record and template — without contacting the target,
// listening on a port or writing a report. It claims nothing about
// connectivity, credentials or the deployed schema: that is what -dry-run is
// for. Stub while the tests are being written.
func RunCheck(args []string, stdout, stderr io.Writer) error {
	return nil
}

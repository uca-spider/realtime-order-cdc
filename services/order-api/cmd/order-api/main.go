// Command order-api is the HTTP API for the real-time order platform.
//
// Phase 1, step 1: this is intentionally a placeholder entrypoint so that the
// repository compiles and runs end-to-end from the very first commit. The real
// configuration loading, HTTP server, routing, database and Redis wiring are
// added in later steps of Phase 1.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stdout, "order-api: scaffolding OK (Phase 1, step 1 — server not wired yet)")
}

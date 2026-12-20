// Command openai-usage-exporter reads an OpenAI organization's usage and costs once, pushes them
// to Prometheus with remote_write, and exits. Configuration is environment only:
// OPENAI_ADMIN_KEY and OPENAI_BASE_URL here, the shared variables in llm-usage-kit.
package main

import (
	"os"

	kit "github.com/vinitu/llm-usage-kit"
)

// version is set at build time with -ldflags "-X main.version=...", else read from the build info.
var version = ""

// exit is os.Exit; a test replaces it.
var exit = os.Exit

func main() {
	exit(kit.Run(exporter(), kit.Options{}))
}

// exporter describes this exporter to the kit.
func exporter() kit.Exporter {
	return kit.Exporter{Provider: Provider, Version: kit.BuildVersion(version), Setup: setup}
}

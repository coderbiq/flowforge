package main

import (
	"context"
	"fmt"
	"os"

	"flowforge/internal/command"
)

func main() {
	if err := command.NewRootCmd().ExecuteContext(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		// ExitCode preserves richer command contracts (2 = verification command
		// failed, 3 = circuit breaker tripped) and falls back to 1 for every
		// other error, keeping existing behavior intact.
		os.Exit(command.ExitCode(err))
	}
}

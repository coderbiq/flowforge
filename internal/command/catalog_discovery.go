package command

import (
	"fmt"
	"os"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
)

// trackerOptionsFromConfig translates loaded project configuration into
// tracker.Options so `check`, `frontier`, and `verify` share one threshold
// projection with identical zero-value fallbacks.
func trackerOptionsFromConfig(cfg *config.Config) tracker.Options {
	if cfg == nil {
		return tracker.Options{}
	}
	return tracker.Options{
		ExemptProposals:          cfg.Evidence.ExemptProposals,
		StandardsExemptProposals: cfg.Standards.ExemptProposals,
		JournalMigrated:          cfg.Journal.Migrated,
		MaxReviewRounds:          cfg.Review.MaxRounds,
		MaxRound0Rechecks:        cfg.Review.MaxRound0Rechecks,
		MaxFixChanges:            cfg.Review.MaxFixChanges,
		MaxFixChangesHard:        cfg.Review.MaxFixChangesHard,
		MaxArtifactBytes:         cfg.Review.MaxArtifactBytes,
		MaxTicketBytes:           cfg.Review.MaxTicketBytes,
		MaxActiveTickets:         cfg.Plan.MaxActiveTickets,
	}
}

// discoverProposalCatalog discovers proposal artifacts for a scan directory,
// applying project-level evidence exemptions when a FlowForge project config
// is discoverable. The project root is resolved from the scanned directory
// itself (so `check --dir <other-project>` applies that project's exemptions
// and out-of-project directories never inherit the cwd repo's config).
// A missing config keeps legacy zero-option semantics; a corrupt config warns
// on stderr and degrades to zero options rather than failing the scan.
func discoverProposalCatalog(dir string) (*tracker.Catalog, error) {
	opts := tracker.Options{}
	if projectRoot, err := config.FindProjectRoot(dir); err == nil {
		if cfg, err := config.Load(projectRoot); err == nil {
			opts = trackerOptionsFromConfig(cfg)
		} else if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "warning: loading %s: %v (evidence exemptions ignored)\n", config.ConfigPath(projectRoot), err)
		}
	}
	return tracker.DiscoverArtifactsWithConfig(dir, opts)
}

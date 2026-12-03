package command

import (
	"fmt"
	"os"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
)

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
			opts.ExemptProposals = cfg.Evidence.ExemptProposals
			opts.StandardsExemptProposals = cfg.Standards.ExemptProposals
			opts.JournalMigrated = cfg.Journal.Migrated
			opts.MaxReviewRounds = cfg.Review.MaxRounds
			opts.MaxFixChanges = cfg.Review.MaxFixChanges
			opts.MaxArtifactBytes = cfg.Review.MaxArtifactBytes
			opts.MaxActiveTickets = cfg.Plan.MaxActiveTickets
		} else if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "warning: loading %s: %v (evidence exemptions ignored)\n", config.ConfigPath(projectRoot), err)
		}
	}
	return tracker.DiscoverArtifactsWithConfig(dir, opts)
}

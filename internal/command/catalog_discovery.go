package command

import (
	"fmt"
	"os"

	"flowforge/internal/config"
	"flowforge/internal/tracker"
)

func trackerOptionsFromConfig(cfg *config.Config) tracker.Options {
	if cfg == nil {
		return tracker.Options{}
	}
	return tracker.Options{
		MaxActiveTickets:      cfg.Plan.MaxActiveTickets,
		ValidCapabilities:     cfg.ValidCapabilities(),
		RequireStandardsCheck: len(cfg.Routing) > 0,
	}
}

func discoverProposalCatalog(dir string) (*tracker.Catalog, error) {
	return discoverProposalCatalogWithOpts(dir, false)
}

func discoverProposalCatalogWithOpts(dir string, includeAll bool) (*tracker.Catalog, error) {
	opts := tracker.Options{
		IncludeAllProposals: includeAll,
	}
	if projectRoot, err := config.FindProjectRoot(dir); err == nil {
		if cfg, err := config.Load(projectRoot); err == nil {
			opts = trackerOptionsFromConfig(cfg)
			opts.IncludeAllProposals = includeAll
		} else if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "warning: loading %s: %v\n", config.ConfigPath(projectRoot), err)
		}
	}
	return tracker.DiscoverArtifactsWithConfig(dir, opts)
}

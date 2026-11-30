package main

import (
	"github.com/Bush2021/pitstop/internal/netcfg"
	"github.com/Bush2021/pitstop/internal/pitstop"
)

// applyNetwork tells the engine where GitHub's files are: github.com when no
// mirror is set, or the mirror's base.
func applyNetwork(engine *pitstop.Engine, cfg netcfg.Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	engine.SetMirrorBase(cfg.GitHubBase())
	return nil
}

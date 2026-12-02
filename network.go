package main

import (
	"github.com/Bush2021/pitstop/internal/netcfg"
	"github.com/Bush2021/pitstop/internal/pitstop"
)

// applyNetwork points Chrome++ and Pitstop updates at the mirror, or at
// GitHub when none is set.
func applyNetwork(engine *pitstop.Engine, cfg netcfg.Config) {
	engine.SetMirrorBase(cfg.MirrorBase)
	configureUpdates(cfg)
}

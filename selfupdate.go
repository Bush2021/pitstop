package main

import (
	"context"
	"log"
	"net/http"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
	"github.com/egoist/mygo/plugins/updater"

	"github.com/Bush2021/pitstop/internal/netcfg"
)

// configureUpdates tells mygo's updater which versions to offer, and the
// mirror to read them through when one is set. mygo's own client keeps its
// rules over the mirror: HTTPS only, its redirects and deadlines.
func configureUpdates(cfg netcfg.Config) {
	version, _, _ := strings.Cut(mygo.App.Version(), "+")
	mygo.Updater.SetPrereleases(strings.Contains(version, "-"))
	if cfg.MirrorBase == "" {
		updater.SetHTTPClient(nil)
		return
	}
	updater.SetHTTPClient(&http.Client{Transport: cfg.Transport(netproxy.Transport())})
}

type selfUpdater struct {
	installed bool
}

func (s *selfUpdater) install(ctx context.Context) error {
	if s.installed {
		return nil
	}
	u, err := mygo.Updater.Check(ctx)
	if err != nil || u == nil {
		return err
	}
	if err := u.Install(ctx, nil); err != nil {
		return err
	}
	s.installed = true
	log.Printf("installed Pitstop %s; effective at next launch", u.Version)
	return nil
}

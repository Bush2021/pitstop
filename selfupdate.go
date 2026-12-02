package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"

	"github.com/Bush2021/pitstop/internal/netcfg"
)

// selfUpdateClient follows the system's proxy, as every update request does.
// One client serves every manifest and archive, rather than one per request.
var selfUpdateClient = &http.Client{Transport: netproxy.Transport()}

// configureUpdates tells mygo's updater which versions to offer, and the
// mirror to read them through when one is set.
func configureUpdates(cfg netcfg.Config) {
	version, _, _ := strings.Cut(mygo.App.Version(), "+")
	mygo.Updater.SetPrereleases(strings.Contains(version, "-"))
	if cfg.MirrorBase == "" {
		mygo.Updater.SetSource(nil)
		return
	}
	mygo.Updater.SetSource(&selfSource{cfg: cfg})
}

// pitstopRepo is the repository mygo.json's updates.github names.
const pitstopRepo = "Bush2021/pitstop"

// selfSource reads Pitstop's updates through the mirror. mygo still checks
// their signatures.
type selfSource struct {
	cfg netcfg.Config
	// client is what fetches the files, for tests; nil means selfUpdateClient.
	client *http.Client
}

func (s *selfSource) httpClient() *http.Client {
	if s.client != nil {
		return s.client
	}
	return selfUpdateClient
}

// Manifest reads the latest release's manifest. Finding a prerelease takes
// the GitHub API, which a mirror does not serve, and none is published.
func (s *selfSource) Manifest(ctx context.Context, _ bool) (io.ReadCloser, error) {
	name := "update-" + runtime.GOOS + "-" + runtime.GOARCH + ".json"
	return s.get(ctx, s.cfg.RewriteGitHub("https://github.com/"+pitstopRepo+"/releases/latest/download/"+url.PathEscape(name)))
}

func (s *selfSource) Open(ctx context.Context, u string) (io.ReadCloser, error) {
	return s.get(ctx, s.cfg.RewriteGitHub(u))
}

func (s *selfSource) get(ctx context.Context, u string) (io.ReadCloser, error) {
	client := s.httpClient()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s answered %s", u, resp.Status)
	}
	return resp.Body, nil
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

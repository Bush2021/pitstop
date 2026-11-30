package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"

	"github.com/Bush2021/pitstop/internal/ghrelease"
	"github.com/Bush2021/pitstop/internal/netcfg"
)

// selfUpdateClient follows the system's proxy, as every update request does.
// One client serves every manifest and archive, rather than one per request.
var selfUpdateClient = &http.Client{Transport: netproxy.Transport()}

// configureUpdates tells mygo's updater which versions to offer, and, when
// the network settings are not the defaults, where to read them from.
func configureUpdates(cfg netcfg.Config) {
	version, _, _ := strings.Cut(mygo.App.Version(), "+")
	mygo.Updater.SetPrereleases(strings.Contains(version, "-"))
	if cfg.IsDefault() {
		mygo.Updater.SetSource(nil)
		return
	}
	mygo.Updater.SetSource(&selfSource{cfg: cfg})
}

// pitstopRepo is the repository mygo.json's updates.github names.
const pitstopRepo = "Bush2021/pitstop"

const (
	githubAPI       = "https://api.github.com"
	releasesPerPage = 100
	maxReleasePages = 10
)

// selfSource reads Pitstop's signed updates through the configured proxy,
// and through the mirror when one is selected. mygo still checks every
// archive's signature.
type selfSource struct {
	cfg netcfg.Config
	// api is where the GitHub API is, for tests; "" means githubAPI.
	api string
	// client is what fetches the files, for tests; nil means selfUpdateClient.
	client *http.Client
}

func (s *selfSource) httpClient() *http.Client {
	if s.client != nil {
		return s.client
	}
	return selfUpdateClient
}

func (s *selfSource) apiBase() string {
	if s.api != "" {
		return strings.TrimSuffix(s.api, "/")
	}
	return githubAPI
}

func (s *selfSource) Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error) {
	target := runtime.GOOS + "-" + runtime.GOARCH
	name := "update-" + target + ".json"
	if !prereleases {
		return s.get(ctx, s.cfg.RewriteGitHub("https://github.com/"+pitstopRepo+"/releases/latest/download/"+url.PathEscape(name)))
	}
	tag, err := s.latestTag(ctx)
	if err != nil {
		return nil, err
	}
	return s.get(ctx, s.cfg.RewriteGitHub("https://github.com/"+pitstopRepo+"/releases/download/"+url.PathEscape(tag)+"/"+url.PathEscape(name)))
}

func (s *selfSource) Open(ctx context.Context, u string) (io.ReadCloser, error) {
	return s.get(ctx, s.cfg.RewriteGitHub(u))
}

// latestTag finds the highest version among the releases, prereleases
// included, through the GitHub API, which the mirror does not serve.
func (s *selfSource) latestTag(ctx context.Context) (string, error) {
	var best, bestVersion string
	for page := 1; page <= maxReleasePages; page++ {
		u := fmt.Sprintf("%s/repos/%s/releases?per_page=%d&page=%d", s.apiBase(), pitstopRepo, releasesPerPage, page)
		body, err := s.get(ctx, u)
		if err != nil {
			return "", err
		}
		var releases []struct {
			TagName string `json:"tag_name"`
			Draft   bool   `json:"draft"`
		}
		err = json.NewDecoder(io.LimitReader(body, 64<<20)).Decode(&releases)
		body.Close()
		if err != nil {
			return "", fmt.Errorf("reading the releases of %s: %w", u, err)
		}
		for _, r := range releases {
			v, ok := strings.CutPrefix(r.TagName, "v")
			if r.Draft || !ok || v == "" || v[0] < '0' || v[0] > '9' {
				continue
			}
			if best == "" || ghrelease.Compare(v, bestVersion) > 0 {
				best, bestVersion = r.TagName, v
			}
		}
		if len(releases) < releasesPerPage {
			break
		}
	}
	if best == "" {
		return "", fmt.Errorf("no Pitstop release is published in %s", pitstopRepo)
	}
	return best, nil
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

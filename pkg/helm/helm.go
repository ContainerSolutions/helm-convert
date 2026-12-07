// Package helm handle helm resources
package helm

import (
	"errors"
	"fmt"
	"io"
	"io/ioutil"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/ghodss/yaml"
	"github.com/golang/glog"
	"helm.sh/helm/v4/pkg/chart"
	"helm.sh/helm/v4/pkg/chart/common"
	commonutil "helm.sh/helm/v4/pkg/chart/common/util"
	"helm.sh/helm/v4/pkg/chart/loader"
	"helm.sh/helm/v4/pkg/cli"
	"helm.sh/helm/v4/pkg/cli/values"
	"helm.sh/helm/v4/pkg/downloader"
	"helm.sh/helm/v4/pkg/engine"
	"helm.sh/helm/v4/pkg/getter"
	"helm.sh/helm/v4/pkg/strvals"
)

var defaultKubeVersion = common.DefaultCapabilities.KubeVersion.String()

// Helm type
type Helm struct {
	settings *cli.EnvSettings
	out      io.Writer
}

// LoadChartConfig define the configuration to load a chart
type LoadChartConfig struct {
	RepoURL  string
	Username string
	Password string
	Chart    string
	Version  string
	DepUp    bool
	Verify   bool
	Keyring  string
	CertFile string
	KeyFile  string
	CaFile   string
}

// RenderChartConfig define the configuration to render a chart
type RenderChartConfig struct {
	ChartRequested chart.Charter
	Name           string
	Namespace      string
	ValueFiles     ValueFiles
	Values         []string
	StringValues   []string
	FileValues     []string
}

// NewHelm constructs helm
func NewHelm(settings *cli.EnvSettings, out io.Writer) *Helm {
	return &Helm{
		settings,
		out,
	}
}

// LoadChart download a chart or load it from cache
type Manifest struct {
	Name    string
	Content string
}

func (h *Helm) LoadChart(c *LoadChartConfig) (chart.Charter, error) {
	glog.V(8).Infof("Loading chart with settings %#v", c)

	chartPath, err := h.LocateChartPath(
		c.RepoURL,
		c.Username,
		c.Password,
		c.Chart,
		c.Version,
		c.Verify,
		c.Keyring,
		c.CertFile,
		c.KeyFile,
		c.CaFile,
	)
	if err != nil {
		return nil, err
	}
	glog.V(8).Infof("Using chart path %v", chartPath)

	// Check chart requirements to make sure all dependencies are present in /charts
	chartRequested, err := loader.Load(chartPath)
	if err != nil {
		return nil, err
	}

	return chartRequested, nil
}

// RenderChart manifest
func (h *Helm) RenderChart(c *RenderChartConfig) ([]Manifest, error) {
	// get combined values and create config
	opts := values.Options{
		ValueFiles:   c.ValueFiles,
		Values:       c.Values,
		StringValues: c.StringValues,
		FileValues:   c.FileValues,
	}
	rawVals, err := opts.MergeValues(getter.All(h.settings))
	if err != nil {
		return nil, err
	}
	renderVals, err := commonutil.ToRenderValues(
		c.ChartRequested,
		rawVals,
		common.ReleaseOptions{Name: c.Name, Namespace: c.Namespace, IsInstall: true, Revision: 1},
		common.DefaultCapabilities,
	)
	if err != nil {
		return nil, err
	}
	renderedTemplates, err := engine.Render(c.ChartRequested, renderVals)
	if err != nil {
		return nil, err
	}

	result := make([]Manifest, 0, len(renderedTemplates))
	for name, content := range renderedTemplates {
		result = append(result, Manifest{Name: name, Content: content})
	}
	return result, nil
}

// LocateChartPath looks for a chart directory in known places, and returns either the full path or an error.
//
// This does not ensure that the chart is well-formed; only that the requested filename exists.
//
// Order of resolution:
// - current working directory
// - if path is absolute or begins with '.', error out here
// - chart repos in $HELM_HOME
// - URL
//
// If 'verify' is true, this will attempt to also verify the chart.
func (h *Helm) LocateChartPath(repoURL, username, password, name, version string, verify bool, keyring,
	certFile, keyFile, caFile string) (string, error) {
	name = strings.TrimSpace(name)
	version = strings.TrimSpace(version)
	if fi, err := os.Stat(name); err == nil {
		abs, err := filepath.Abs(name)
		if err != nil {
			return abs, err
		}
		if verify {
			if fi.IsDir() {
				return "", errors.New("cannot verify a directory")
			}
			if _, err := downloader.VerifyChart(abs, abs+".prov", keyring); err != nil {
				return "", err
			}
		}
		return abs, nil
	}

	if filepath.IsAbs(name) || strings.HasPrefix(name, ".") {
		return name, fmt.Errorf("path %q not found", name)
	}

	dl := downloader.ChartDownloader{
		Out:     h.out,
		Keyring: keyring,
		Getters: getter.All(h.settings),
		Options: []getter.Option{
			getter.WithBasicAuth(username, password),
		},
		RepositoryConfig: h.settings.RepositoryConfig,
		RepositoryCache:  h.settings.RepositoryCache,
		ContentCache:     h.settings.ContentCache,
	}

	if verify {
		dl.Verify = downloader.VerifyAlways
	}

	if repoURL != "" {
		name = strings.TrimRight(repoURL, "/") + "/" + name
	}

	cache := h.settings.RepositoryCache
	if cache == "" {
		cache = os.TempDir()
	}
	os.MkdirAll(cache, 0744)

	glog.V(8).Infof("Downloading chart '%s' version '%s' with parameters: %#v\n", name, version, dl)
	filename, _, err := dl.DownloadTo(name, version, cache)

	if err != nil {
		return filename, err
	}

	lname, err := filepath.Abs(filename)
	if err != nil {
		return filename, err
	}
	glog.V(4).Infof("Fetched %s to %s\n", name, filename)

	return lname, nil
}

// Vals merges values from files specified via -f/--values and
// directly via --set or --set-string or --set-file, marshaling them to YAML
func (h *Helm) Vals(valueFiles ValueFiles, values []string, stringValues []string, fileValues []string, CertFile, KeyFile, CAFile string) ([]byte, error) {
	base := map[string]interface{}{}

	// User specified a values files via -f/--values
	for _, filePath := range valueFiles {
		currentMap := map[string]interface{}{}

		var bytes []byte
		var err error
		if strings.TrimSpace(filePath) == "-" {
			bytes, err = ioutil.ReadAll(os.Stdin)
		} else {
			bytes, err = h.readFile(filePath, CertFile, KeyFile, CAFile)
		}

		if err != nil {
			return []byte{}, err
		}

		if err := yaml.Unmarshal(bytes, &currentMap); err != nil {
			return []byte{}, fmt.Errorf("failed to parse %s: %s", filePath, err)
		}
		// Merge with the previous map
		base = mergeValues(base, currentMap)
	}

	// User specified a value via --set
	for _, value := range values {
		if err := strvals.ParseInto(value, base); err != nil {
			return []byte{}, fmt.Errorf("failed parsing --set data: %s", err)
		}
	}

	// User specified a value via --set-string
	for _, value := range stringValues {
		if err := strvals.ParseIntoString(value, base); err != nil {
			return []byte{}, fmt.Errorf("failed parsing --set-string data: %s", err)
		}
	}

	// User specified a value via --set-file
	for _, value := range fileValues {
		reader := func(rs []rune) (interface{}, error) {
			bytes, err := h.readFile(string(rs), CertFile, KeyFile, CAFile)
			return string(bytes), err
		}
		if err := strvals.ParseIntoFile(value, base, reader); err != nil {
			return []byte{}, fmt.Errorf("failed parsing --set-file data: %s", err)
		}
	}

	return yaml.Marshal(base)
}

// readFile load a file from the local directory or a remote file with a url.
func (h *Helm) readFile(filePath, CertFile, KeyFile, CAFile string) ([]byte, error) {
	u, _ := url.Parse(filePath)
	p := getter.All(h.settings)

	// FIXME: maybe someone handle other protocols like ftp.
	g, err := p.ByScheme(u.Scheme)

	if err != nil {
		return ioutil.ReadFile(filePath)
	}

	options := []getter.Option{}
	if CertFile != "" || KeyFile != "" || CAFile != "" {
		options = append(options, getter.WithTLSClientConfig(CertFile, KeyFile, CAFile))
	}
	data, err := g.Get(filePath, options...)
	return data.Bytes(), err
}

// Merges source and destination map, preferring values from the source map
func mergeValues(dest map[string]interface{}, src map[string]interface{}) map[string]interface{} {
	for k, v := range src {
		// If the key doesn't exist already, then just set the key to that value
		if _, exists := dest[k]; !exists {
			dest[k] = v
			continue
		}
		nextMap, ok := v.(map[string]interface{})
		// If it isn't another map, overwrite the value
		if !ok {
			dest[k] = v
			continue
		}
		// Edge case: If the key exists in the destination, but isn't a map
		destMap, isMap := dest[k].(map[string]interface{})
		// If the source map has a map for this key, prefer it
		if !isMap {
			dest[k] = v
			continue
		}
		// If we got to this point, it is a map in both, so merge them
		dest[k] = mergeValues(destMap, nextMap)
	}
	return dest
}

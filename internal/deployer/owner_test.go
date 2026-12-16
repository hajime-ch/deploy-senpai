package deployer

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/hajime-ch/deploy-senpai/internal/config"
)

const ownerTestTemplate = `services:
  app:
    image: {{.Image}}
    labels:
      owner: {{.Owner}}
      registry: {{.Registry}}
`

func newOwnerTestDeployer(t *testing.T) *Deployer {
	t.Helper()
	cfg := &config.Config{
		Storage: config.StorageConfig{DataDir: t.TempDir()},
		Domain:  config.DomainConfig{BaseDomain: "example.com"},
		GitHub:  config.GitHubConfig{Owner: "hajime-ch"},
		Docker:  config.DockerConfig{Registry: "ghcr.io", Network: "web"},
		Apps: map[string]config.AppConfig{
			"schaluppe": {Repo: "schaluppe", Image: "schaluppe", Owner: "andreabettich"},
			"myapp":     {Repo: "myapp", Image: "myapp-img"},
		},
	}
	return New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func renderFor(t *testing.T, d *Deployer, appName string) string {
	t.Helper()
	dir := t.TempDir()
	tpl := filepath.Join(dir, "compose.yml.tpl")
	if err := os.WriteFile(tpl, []byte(ownerTestTemplate), 0o600); err != nil {
		t.Fatal(err)
	}
	app := d.cfg.Apps[appName]
	data := d.templateData(appName, &app, "main", "main", appName+"-main", "abc1234")
	out := filepath.Join(dir, "docker-compose.yml")
	if _, err := d.templateRenderer.RenderTemplate(tpl, data, nil, out); err != nil {
		t.Fatalf("RenderTemplate: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestImageRefUsesAppOwner(t *testing.T) {
	d := newOwnerTestDeployer(t)

	tests := []struct{ app, want string }{
		{"schaluppe", "ghcr.io/andreabettich/schaluppe:abc1234"},
		{"myapp", "ghcr.io/hajime-ch/myapp-img:abc1234"},
	}
	for _, tt := range tests {
		app := d.cfg.Apps[tt.app]
		if got := d.imageRef(tt.app, &app, "abc1234"); got != tt.want {
			t.Errorf("imageRef(%s) = %q, want %q", tt.app, got, tt.want)
		}
		// Deploy pulls templateData.Image, so it must be the same reference.
		data := d.templateData(tt.app, &app, "main", "main", "x", "abc1234")
		if data.Image != tt.want {
			t.Errorf("templateData(%s).Image = %q, want %q", tt.app, data.Image, tt.want)
		}
	}
}

func TestRenderedComposeUsesAppOwner(t *testing.T) {
	d := newOwnerTestDeployer(t)
	want := `services:
  app:
    image: ghcr.io/andreabettich/schaluppe:abc1234
    labels:
      owner: andreabettich
      registry: ghcr.io
`
	if got := renderFor(t, d, "schaluppe"); got != want {
		t.Errorf("rendered compose:\n%s\nwant:\n%s", got, want)
	}
}

// Without an owner, the rendered compose file must match what 0.6.0 produced,
// i.e. the global github.owner in both {{.Image}} and {{.Owner}}.
func TestRenderedComposeWithoutOwnerUnchanged(t *testing.T) {
	d := newOwnerTestDeployer(t)
	want := `services:
  app:
    image: ghcr.io/hajime-ch/myapp-img:abc1234
    labels:
      owner: hajime-ch
      registry: ghcr.io
`
	if got := renderFor(t, d, "myapp"); got != want {
		t.Errorf("rendered compose:\n%s\nwant:\n%s", got, want)
	}
}

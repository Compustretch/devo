package services

import "testing"

// Every service ships with a smoke test for each supported language. Adding a
// service, or a language to SmokeLanguages, fails this until the tests exist.
func TestEveryServiceHasSmokeTests(t *testing.T) {
	for _, name := range Names() {
		svc, _ := Get(name)
		for _, lang := range SmokeLanguages {
			if len(svc.Smoke[lang]) == 0 {
				t.Errorf("service %q has no %s smoke test; every service must ship one", name, lang)
			}
		}
	}
}


// The generated toolserver image tag comes from the shared makeconfig so the
// CLI registry, local build, and CI publish workflow cannot drift independently.
func TestToolserverImageUsesConfiguredVersion(t *testing.T) {
	resolved, err := ResolveFor(map[string]bool{"toolserver": true}, nil, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved) != 1 {
		t.Fatalf("resolved %d services, want 1", len(resolved))
	}
	version := configuredValue("TOOLSERVER_VERSION")
	if version == "" {
		t.Fatal("TOOLSERVER_VERSION is missing from embedded makeconfig")
	}
	image, _ := resolved[0].Compose["image"].(string)
	want := "ghcr.io/compustretch/toolserver:" + version
	if image != want {
		t.Fatalf("toolserver image = %q, want %q", image, want)
	}
}

// The generated toolserver project must expose its repository target in .env
// and its GitHub credential in .auth; Compose forwards both to the container.
func TestToolserverGitHubConfigurationStubs(t *testing.T) {
	resolved, err := ResolveFor(map[string]bool{"toolserver": true}, nil, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved) != 1 {
		t.Fatalf("resolved %d services, want 1", len(resolved))
	}
	if got, want := resolved[0].Env["GH_REPO"], "your-github-owner/your-repo"; got != want {
		t.Errorf(".env GH_REPO = %q, want stub %q", got, want)
	}
	if got, want := resolved[0].Auth["GITHUB_TOKEN"], "your-github-token"; got != want {
		t.Errorf(".auth GITHUB_TOKEN = %q, want stub %q", got, want)
	}
	environment, ok := resolved[0].Compose["environment"].(map[string]any)
	if !ok {
		t.Fatal("toolserver compose environment is missing")
	}
	if got, want := environment["GH_REPO"], "${GH_REPO:-}"; got != want {
		t.Errorf("Compose GH_REPO = %q, want interpolation %q", got, want)
	}
	if got, want := environment["GITHUB_TOKEN"], "${GITHUB_TOKEN:-}"; got != want {
		t.Errorf("Compose GITHUB_TOKEN = %q, want interpolation %q", got, want)
	}
}

func TestAdoptedProjectKeepsOnlyToolserverSmokeTests(t *testing.T) {
	toolserver, err := ResolveFor(map[string]bool{"toolserver": true}, nil, "test", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(toolserver) != 1 {
		t.Fatalf("resolved %d services, want 1", len(toolserver))
	}
	if len(toolserver[0].Smoke["typescript"]) == 0 {
		t.Fatal("adopted TypeScript project lost the toolserver smoke test")
	}
	clickhouse, err := ResolveFor(map[string]bool{"clickhouse": true}, nil, "test", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(clickhouse) != 1 {
		t.Fatalf("resolved %d services, want 1", len(clickhouse))
	}
	if len(clickhouse[0].Smoke) != 0 {
		t.Error("adopted project should not receive ClickHouse demo smoke tests")
	}
}

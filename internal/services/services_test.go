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

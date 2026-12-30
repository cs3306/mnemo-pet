package pluginhost

import (
	"strings"
	"testing"

	"mnemo-pet/internal/config"
)

func envMap(env []string) map[string]string {
	m := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return m
}

func TestPluginEnvIsWhitelisted(t *testing.T) {
	t.Setenv("BRAIN_KEY", "secret-key")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "other")
	t.Setenv("LC_ALL", "C.UTF-8")
	t.Setenv("TZ", "UTC")
	cfg := &config.Config{DataDir: t.TempDir(), Socket: "/run/x/pet.sock"}
	cfg.Plugins.Env = map[string]map[string]string{"brain": {"BRAIN_KEY": "given"}, "other": {"X": "1"}}
	h := New(cfg)

	got := envMap(h.env(Manifest{Name: "reminder", Env: map[string]string{"A": "b"}}))
	if _, leaked := got["BRAIN_KEY"]; leaked {
		t.Fatal("petd's own environment must not leak into plugins")
	}
	if _, leaked := got["AWS_SECRET_ACCESS_KEY"]; leaked {
		t.Fatal("unlisted variable leaked")
	}
	if got["PET_SOCKET"] != "/run/x/pet.sock" || got["PET_PLUGIN"] != "reminder" || got["A"] != "b" {
		t.Fatalf("%v", got)
	}
	if got["TZ"] != "UTC" || got["LC_ALL"] != "C.UTF-8" {
		t.Fatalf("locale/timezone must pass through: %v", got)
	}
	if _, ok := got["PET_TOKEN"]; ok {
		t.Fatal("there is no token any more")
	}

	got = envMap(h.env(Manifest{Name: "brain"}))
	if got["BRAIN_KEY"] != "given" {
		t.Fatalf("config plugins.env must reach only its own plugin: %v", got)
	}
	if got["X"] != "" {
		t.Fatal("another plugin's env leaked")
	}
}

package updater

import (
	"os"
	"path/filepath"
	"testing"
)

func withFirstbootPaths(t *testing.T, unitPath, configPath, defaultMarker string, evidence []string) {
	t.Helper()
	origUnit := firstbootUnitPath
	origConfig := smoothisoConfigPath
	origDefault := defaultFirstbootMarkerPath
	origEvidence := firstbootEvidencePaths

	firstbootUnitPath = unitPath
	smoothisoConfigPath = configPath
	defaultFirstbootMarkerPath = defaultMarker
	firstbootEvidencePaths = evidence

	t.Cleanup(func() {
		firstbootUnitPath = origUnit
		smoothisoConfigPath = origConfig
		defaultFirstbootMarkerPath = origDefault
		firstbootEvidencePaths = origEvidence
	})
}

func TestEnsureFirstbootMarker_NoUnitIsNoOp(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "usr/local/lib/smoothiso/config.sh")
	markerPath := filepath.Join(dir, "var/lib/tierd/firstboot-done")
	evidencePath := filepath.Join(dir, "var/lib/linux/firstboot-done")
	if err := os.MkdirAll(filepath.Dir(evidencePath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(evidencePath, []byte("done\n"), 0644); err != nil {
		t.Fatal(err)
	}

	withFirstbootPaths(t, filepath.Join(dir, "missing.service"), cfgPath, markerPath, []string{evidencePath})
	EnsureFirstbootMarker()

	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Fatalf("expected config.sh not to be created when unit is absent")
	}
	if _, err := os.Stat(markerPath); !os.IsNotExist(err) {
		t.Fatalf("expected marker not to be created when unit is absent")
	}
}

func TestEnsureFirstbootMarker_BackfillsConfigAndParsedMarker(t *testing.T) {
	dir := t.TempDir()
	unitPath := filepath.Join(dir, "smoothnas-firstboot.service")
	cfgPath := filepath.Join(dir, "usr/local/lib/smoothiso/config.sh")
	unitMarker := filepath.Join(dir, "var/lib/tierd/firstboot-done")
	fallbackMarker := filepath.Join(dir, "var/lib/tierd/other-marker")
	legacyEvidence := filepath.Join(dir, "var/lib/linux/firstboot-done")

	unitContent := "[Unit]\nDescription=SmoothNAS firstboot\nConditionPathExists=!" + unitMarker + "\n"
	if err := os.WriteFile(unitPath, []byte(unitContent), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(legacyEvidence), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyEvidence, []byte("done\n"), 0644); err != nil {
		t.Fatal(err)
	}

	withFirstbootPaths(t, unitPath, cfgPath, fallbackMarker, []string{legacyEvidence})
	EnsureFirstbootMarker()

	gotCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("expected config.sh to be created: %v", err)
	}
	if string(gotCfg) != smoothisoConfigContent {
		t.Fatalf("config.sh = %q, want %q", string(gotCfg), smoothisoConfigContent)
	}
	if _, err := os.Stat(unitMarker); err != nil {
		t.Fatalf("expected unit marker %s to be created: %v", unitMarker, err)
	}
	if _, err := os.Stat(fallbackMarker); !os.IsNotExist(err) {
		t.Fatalf("expected fallback marker not to be created when unit specifies ConditionPathExists")
	}
}

func TestEnsureFirstbootMarker_SkipsMarkerWithoutEvidence(t *testing.T) {
	dir := t.TempDir()
	unitPath := filepath.Join(dir, "smoothnas-firstboot.service")
	cfgPath := filepath.Join(dir, "usr/local/lib/smoothiso/config.sh")
	unitMarker := filepath.Join(dir, "var/lib/tierd/firstboot-done")

	unitContent := "[Unit]\nConditionPathExists=!" + unitMarker + "\n"
	if err := os.WriteFile(unitPath, []byte(unitContent), 0644); err != nil {
		t.Fatal(err)
	}

	withFirstbootPaths(t, unitPath, cfgPath, unitMarker, []string{filepath.Join(dir, "nonexistent")})
	EnsureFirstbootMarker()

	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("expected config.sh to be backfilled even without evidence: %v", err)
	}
	if _, err := os.Stat(unitMarker); !os.IsNotExist(err) {
		t.Fatalf("expected marker NOT to be created without firstboot evidence")
	}
}

func TestEnsureFirstbootMarker_PreservesExistingConfigAndMarker(t *testing.T) {
	dir := t.TempDir()
	unitPath := filepath.Join(dir, "smoothnas-firstboot.service")
	cfgPath := filepath.Join(dir, "usr/local/lib/smoothiso/config.sh")
	unitMarker := filepath.Join(dir, "var/lib/tierd/firstboot-done")

	unitContent := "[Unit]\nConditionPathExists=!" + unitMarker + "\n"
	if err := os.WriteFile(unitPath, []byte(unitContent), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("CUSTOM=1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(unitMarker), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unitMarker, []byte("original\n"), 0644); err != nil {
		t.Fatal(err)
	}

	withFirstbootPaths(t, unitPath, cfgPath, unitMarker, []string{unitMarker})
	EnsureFirstbootMarker()

	gotCfg, _ := os.ReadFile(cfgPath)
	if string(gotCfg) != "CUSTOM=1\n" {
		t.Fatalf("existing config.sh was overwritten: %q", string(gotCfg))
	}
	gotMarker, _ := os.ReadFile(unitMarker)
	if string(gotMarker) != "original\n" {
		t.Fatalf("existing marker was overwritten: %q", string(gotMarker))
	}
}

func TestEnsureFirstbootMarker_FallsBackToDefaultMarkerPath(t *testing.T) {
	dir := t.TempDir()
	unitPath := filepath.Join(dir, "smoothnas-firstboot.service")
	cfgPath := filepath.Join(dir, "usr/local/lib/smoothiso/config.sh")
	defaultMarker := filepath.Join(dir, "var/lib/tierd/firstboot-done")
	evidence := filepath.Join(dir, "var/lib/tierd/tierd.db")

	if err := os.WriteFile(unitPath, []byte("[Unit]\nDescription=no condition\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(evidence), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(evidence, []byte("db"), 0644); err != nil {
		t.Fatal(err)
	}

	withFirstbootPaths(t, unitPath, cfgPath, defaultMarker, []string{evidence})
	EnsureFirstbootMarker()

	if _, err := os.Stat(defaultMarker); err != nil {
		t.Fatalf("expected default marker to be created: %v", err)
	}
}

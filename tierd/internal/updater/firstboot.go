package updater

import (
	"log"
	"os"
	"path/filepath"
	"strings"
)

var (
	firstbootUnitPath = "/etc/systemd/system/smoothnas-firstboot.service"
	// Matches iso/hooks/configure.sh so smoothiso/firstboot.sh resolves
	// PRODUCT_ID and DATA_DIR identically to a fresh ISO install.
	smoothisoConfigPath = "/usr/local/lib/smoothiso/config.sh"
	firstbootEvidencePaths = []string{
		"/var/lib/linux/firstboot-done",
		"/var/lib/linux/.firstboot-done",
		"/var/lib/tierd/initial-credentials",
		"/var/lib/tierd/tierd.db",
	}
	defaultFirstbootMarkerPath = "/var/lib/tierd/firstboot-done"
)

const smoothisoConfigContent = "PRODUCT_ID='smoothnas'\nDATA_DIR='/var/lib/tierd'\n"

// EnsureFirstbootMarker repairs SmoothNAS installations built before commit
// 91e2cf2 where /usr/local/lib/smoothiso/config.sh was never written during
// installation. Without that file, smoothiso's firstboot.sh fell back to
// writing its completion marker under /var/lib/linux instead of /var/lib/tierd,
// causing smoothnas-firstboot.service to re-run on every reboot.
func EnsureFirstbootMarker() {
	unitBytes, err := os.ReadFile(firstbootUnitPath)
	if err != nil {
		// Not an appliance installed via smoothiso (e.g. dev host or container).
		return
	}

	if _, err := os.Stat(smoothisoConfigPath); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(smoothisoConfigPath), 0755); err != nil {
			log.Printf("firstboot guard: create %s dir: %v", smoothisoConfigPath, err)
		} else if err := os.WriteFile(smoothisoConfigPath, []byte(smoothisoConfigContent), 0644); err != nil {
			log.Printf("firstboot guard: write %s: %v", smoothisoConfigPath, err)
		} else {
			log.Printf("firstboot guard: backfilled %s", smoothisoConfigPath)
		}
	}

	markerPath := parseFirstbootMarkerPath(string(unitBytes))
	if markerPath == "" {
		markerPath = defaultFirstbootMarkerPath
	}

	if _, err := os.Stat(markerPath); err == nil {
		return
	}

	if !hasFirstbootEvidence() {
		return
	}

	if err := os.MkdirAll(filepath.Dir(markerPath), 0755); err != nil {
		log.Printf("firstboot guard: create %s dir: %v", markerPath, err)
		return
	}
	if err := os.WriteFile(markerPath, []byte("backfilled by tierd\n"), 0644); err != nil {
		log.Printf("firstboot guard: write %s: %v", markerPath, err)
		return
	}
	log.Printf("firstboot guard: backfilled completion marker %s", markerPath)
}

func parseFirstbootMarkerPath(unitContent string) string {
	for _, line := range strings.Split(unitContent, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "ConditionPathExists=") {
			continue
		}
		val := strings.TrimSpace(strings.TrimPrefix(line, "ConditionPathExists="))
		if strings.HasPrefix(val, "!") {
			p := strings.TrimSpace(strings.TrimPrefix(val, "!"))
			if filepath.IsAbs(p) {
				return p
			}
		}
	}
	return ""
}

func hasFirstbootEvidence() bool {
	for _, p := range firstbootEvidencePaths {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

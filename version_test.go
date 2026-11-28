package filetrove

import "testing"

func TestNormalizeVersion(t *testing.T) {
	tests := map[string]string{
		"1.0.0-beta.11+abc123": "1.0.0-beta.11",
		"1.0.0-BETA-10+abc123": "1.0.0-beta.10",
		"1.0.0-BETA-10":        "1.0.0-beta.10",
		"1.0.0-beta.12":        "1.0.0-beta.12",
		"1.0.0-DEV-16":         "1.0.0-dev-16",
		" 1.0.0-beta.9 ":       "1.0.0-beta.9",
	}
	for in, want := range tests {
		if got := NormalizeVersion(in); got != want {
			t.Errorf("NormalizeVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUpgradeDBVersion(t *testing.T) {
	tests := []struct {
		name        string
		dbversion   string
		wantVersion string
	}{
		{"release build beta.11", "1.0.0-beta.11+abc123", "1.0.0-beta.12"},
		{"release build beta.10", "1.0.0-beta.10+abc123", "1.0.0-beta.12"},
		{"local build old spelling", "1.0.0-BETA-10+abc123", "1.0.0-beta.12"},
		{"no build suffix", "1.0.0-BETA-10", "1.0.0-beta.12"},
		{"schema change required", "1.0.0-beta.9+abc123", ""},
		{"already current", "1.0.0-beta.12+abc123", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := CreateFileTroveDB(dir, tt.dbversion, "2026-11-28T00:00:00Z"); err != nil {
				t.Fatalf("CreateFileTroveDB: %v", err)
			}
			db, err := ConnectFileTroveDB(dir)
			if err != nil {
				t.Fatalf("ConnectFileTroveDB: %v", err)
			}
			defer db.Close()

			got, err := UpgradeDBVersion(db, tt.dbversion, "2026-11-28T12:00:00Z")
			if err != nil {
				t.Fatalf("UpgradeDBVersion: %v", err)
			}
			if got != tt.wantVersion {
				t.Fatalf("UpgradeDBVersion() = %q, want %q", got, tt.wantVersion)
			}

			var stored, lastupdate string
			if err := db.QueryRow("SELECT version, COALESCE(lastupdate,'') FROM filetrove").Scan(&stored, &lastupdate); err != nil {
				t.Fatalf("read back: %v", err)
			}
			if tt.wantVersion == "" {
				if stored != tt.dbversion || lastupdate != "" {
					t.Fatalf("database changed without upgrade: version %q, lastupdate %q", stored, lastupdate)
				}
				return
			}
			if stored != tt.wantVersion || lastupdate != "2026-11-28T12:00:00Z" {
				t.Fatalf("stored version %q, lastupdate %q", stored, lastupdate)
			}

			// A beta.12 release binary must now accept the database.
			ok, _, err := CheckVersion(db, "1.0.0-beta.12+def456")
			if err != nil || !ok {
				t.Fatalf("CheckVersion after upgrade: ok=%v err=%v", ok, err)
			}
		})
	}
}

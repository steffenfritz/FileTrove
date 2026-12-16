package filetrove

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
)

// CheckVersion checks if the binary version is compatible with the database.
// Only the base version (the part before '+') is compared, so that builds
// from different commits but the same release (e.g. 1.0.0-BETA-4+abc vs
// 1.0.0-BETA-4+def) are treated as compatible.
func CheckVersion(db *sql.DB, version string) (bool, string, error) {
	var dbversion string

	query := "SELECT version FROM filetrove;"
	resultrow := db.QueryRow(query)

	err := resultrow.Scan(&dbversion)
	if err != nil {
		return false, "", err
	}

	baseVersion := strings.SplitN(version, "+", 2)[0]
	baseDbVersion := strings.SplitN(dbversion, "+", 2)[0]

	if baseDbVersion == baseVersion {
		return true, "", nil
	}

	return false, dbversion, nil
}

// PrintLicense prints a short license text
// func PrintLicense(version string, build string) {
func PrintLicense(version string) {
	fmt.Println("\n" +
		"FileTrove Copyright (C) 2023-2026  Steffen Fritz <steffen@fritz.wtf> \n\n    " +
		"This program is free software: you can redistribute it and/or modify\n    " +
		"it under the terms of the GNU Affero General Public License as published\n    " +
		"by the Free Software Foundation, either version 3 of the License, or\n    " +
		"(at your option) any later version.\n\n    " +
		"This program is distributed in the hope that it will be useful,\n    " +
		"but WITHOUT ANY WARRANTY; without even the implied warranty of\n    " +
		"MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the\n    " +
		"GNU Affero General Public License for more details.\n\n    " +
		"You should have received a copy of the GNU Affero General Public License\n    " +
		"along with this program.  If not, see <https://www.gnu.org/licenses/>.\n\n" +
		"Version: " + version + "\n",
	)
}

// PrintBanner prints a pre-generated ascii banner with the program name
func PrintBanner() {
	fmt.Fprintln(os.Stderr, "\no--o   o     o-O-o                   \n|    o |       |                     \nO-o    | o-o   |   o-o o-o o   o o-o \n|    | | |-'   |   |   | |  \\ /  |-' \no    | o o-o   o   o   o-o   o   o-o \n                                     \n                                     ")
}

// NormalizeVersion reduces a FileTrove version string to a canonical form for
// comparisons: the build suffix after '+' is dropped, the string is lowercased
// and the old "BETA-n" spelling is mapped to "beta.n". Local Taskfile builds
// read the VERSION file ("1.0.0-BETA-10"), while release builds derive the
// version from the git tag ("1.0.0-beta.10"), so both spellings occur in
// existing databases.
func NormalizeVersion(version string) string {
	base := strings.SplitN(version, "+", 2)[0]
	base = strings.ToLower(strings.TrimSpace(base))
	return strings.Replace(base, "-beta-", "-beta.", 1)
}

// SchemaCompatibleUpgrades maps database versions to the version they can be
// moved to by updating the version string alone, because the schema did not
// change in between.
var SchemaCompatibleUpgrades = map[string]string{
	"1.0.0-beta.10": "1.0.0-beta.12",
	"1.0.0-beta.11": "1.0.0-beta.12",
}

// UpgradeDBVersion sets the version of a FileTrove database to the target in
// SchemaCompatibleUpgrades, if one exists for the database's current version.
// It returns the new version, or an empty string if there is no such upgrade.
func UpgradeDBVersion(db *sql.DB, currentVersion string, updatetime string) (string, error) {
	target, ok := SchemaCompatibleUpgrades[NormalizeVersion(currentVersion)]
	if !ok {
		return "", nil
	}

	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	res, err := tx.Exec("UPDATE filetrove SET version = ?, lastupdate = ? WHERE version = ?", target, updatetime, currentVersion)
	if err != nil {
		return "", err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return "", err
	}
	if n != 1 {
		return "", fmt.Errorf("expected to update 1 row, updated %d", n)
	}

	return target, tx.Commit()
}

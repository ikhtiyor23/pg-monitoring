// Package pgstat holds the version-aware SQL catalog and pure-Go helpers used
// by the collector and API to monitor target PostgreSQL instances (PG 13-17).
//
// This package is intentionally self-contained: it imports no other internal
// package and never touches a database. It only exports SQL strings, result-row
// structs, and pure functions. All query execution and row scanning happens in
// callers.
package pgstat

// VersionNumSQL returns the numeric server version (e.g. 170004 for 17.4).
// Reads the GUC server_version_num via current_setting().
const VersionNumSQL = "SELECT current_setting('server_version_num')::int"

// AtLeast reports whether serverVersionNum corresponds to at least the given
// PostgreSQL major version. server_version_num encodes the version as
// major*10000 + minor, so PG17 is 170000, PG16 is 160000, etc.
//
// Example: AtLeast(170004, 17) == true, AtLeast(160003, 17) == false.
func AtLeast(serverVersionNum, major int) bool {
	return serverVersionNum >= major*10000
}

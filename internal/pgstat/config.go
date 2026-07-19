package pgstat

// SettingsSQL returns the server's runtime configuration parameters. Reads
// pg_settings. The non_default flag is derived from source <> 'default', i.e.
// the parameter has been changed from its built-in default by any means
// (config file, ALTER SYSTEM, command line, session, etc.).
const SettingsSQL = `SELECT
    name,
    setting,
    unit,
    category,
    context,
    source,
    boot_val,
    short_desc,
    (source <> 'default') AS non_default
FROM pg_settings
ORDER BY category, name`

// Setting is one row of SettingsSQL. Unit is nullable (many settings have none).
type Setting struct {
	Name       string
	Setting    string
	Unit       *string
	Category   string
	Context    string
	Source     string
	BootVal    string
	ShortDesc  string
	NonDefault bool
}

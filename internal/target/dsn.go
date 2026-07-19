package target

import (
	"net/url"
	"strconv"
)

// DSN builds a properly escaped libpq/pgx connection URL of the form
// postgres://user:pass@host:port/dbname?sslmode=... . Userinfo and query
// values are escaped via net/url so passwords containing special characters
// (@, /, :, spaces, etc.) survive round-tripping.
func DSN(host string, port int, dbname, user, password, sslmode string) string {
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, password),
		Host:   host + ":" + strconv.Itoa(port),
		Path:   "/" + dbname,
	}
	if sslmode != "" {
		q := url.Values{}
		q.Set("sslmode", sslmode)
		u.RawQuery = q.Encode()
	}
	return u.String()
}

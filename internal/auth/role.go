package auth

// Role is an application role. The stored value in app_users.role is exactly
// one of the three constants below; the database enforces that with a check
// constraint, and ParseRole enforces it again on the way in.
type Role string

const (
	RoleViewer   Role = "viewer"
	RoleOperator Role = "operator"
	RoleAdmin    Role = "admin"
)

// rank orders the roles. Anything absent from this map ranks 0, which is below
// every real role, so an unrecognised value grants nothing.
var rank = map[Role]int{
	RoleViewer:   1,
	RoleOperator: 2,
	RoleAdmin:    3,
}

// ParseRole converts a stored or submitted string into a Role, reporting
// whether it is one of the known values.
func ParseRole(s string) (Role, bool) {
	r := Role(s)
	if _, ok := rank[r]; !ok {
		return "", false
	}
	return r, true
}

// AtLeast reports whether r is min or higher.
func (r Role) AtLeast(min Role) bool {
	return rank[r] >= rank[min] && rank[r] > 0
}

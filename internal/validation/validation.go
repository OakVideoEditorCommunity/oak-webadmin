package validation

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	usernamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{2,31}$`)
	groupPattern    = regexp.MustCompile(`^[\p{L}][\p{L}\p{N} _.-]{1,47}$`)
	databasePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
)

var reservedUsers = map[string]bool{
	"postgres": true, "oak_users": true, "users": true, "owner": true,
	"template0": true, "template1": true, "psql": true, "pgadmin": true,
}

func Username(name string, allowAdmin bool) bool {
	if !usernamePattern.MatchString(name) || strings.HasPrefix(name, "pg_") {
		return false
	}
	if allowAdmin && name == "admin" {
		return true
	}
	return !reservedUsers[name]
}

func Password(password, username string) bool {
	length := utf8.RuneCountInString(password)
	return length >= 8 && length <= 128 && !strings.Contains(password, "\x00") &&
		(username == "" || !strings.Contains(strings.ToLower(password), strings.ToLower(username)))
}

func Group(name string) bool {
	return groupPattern.MatchString(name)
}

func Database(name string) bool {
	return databasePattern.MatchString(name) && name != "postgres" && name != "template0" && name != "template1"
}

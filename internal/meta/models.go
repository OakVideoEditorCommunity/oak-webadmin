package meta

import "time"

type User struct {
	Username  string    `json:"username"`
	IsAdmin   bool      `json:"is_admin"`
	Disabled  bool      `json:"disabled"`
	Groups    []string  `json:"groups"`
	CreatedAt time.Time `json:"created_at"`
}

type Group struct {
	Name    string   `json:"name"`
	Members []string `json:"members"`
}

type Database struct {
	Name          string     `json:"name"`
	Migrated      bool       `json:"migrated"`
	SchemaVersion int        `json:"schema_version"`
	CreatedAt     time.Time  `json:"created_at"`
	MigratedAt    *time.Time `json:"migrated_at,omitempty"`
}

type Grants struct {
	Users  []string `json:"users"`
	Groups []string `json:"groups"`
}

type Session struct {
	Username string
	CSRF     string
	Expires  time.Time
	User     *User
}

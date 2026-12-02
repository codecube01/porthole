// Package state holds the persisted porthole model: sources, profiles and
// browser bindings, plus validation, node resolution and masked views.
package state

import (
	"time"

	"github.com/codecube01/porthole/internal/links"
)

// Source is where nodes come from. Raw is a secret and must never leave the
// server; use ViewSource for anything user-facing.
type Source struct {
	ID           string       `json:"id"`
	Kind         string       `json:"kind"` // link|wireguard|subscription
	Raw          string       `json:"raw"`
	Name         string       `json:"name"`
	RefreshHours int          `json:"refresh_hours"`
	UpdatedAt    time.Time    `json:"updated_at"`
	LastError    string       `json:"last_error"`
	Nodes        []links.Node `json:"nodes"`
}

// NodeRef pins a node of a source. Server/Port disambiguate duplicate or
// empty names.
type NodeRef struct {
	SourceID string `json:"source_id"`
	Name     string `json:"name"`
	Server   string `json:"server"`
	Port     int    `json:"port"`
}

// LaunchPrefs are per-browser launch settings of a profile.
type LaunchPrefs struct {
	UserDataDir string `json:"user_data_dir"`
	ExtraArgs   string `json:"extra_args"`
}

// Profile binds ports to an exit (one node or an auto-selected set).
type Profile struct {
	Name       string                 `json:"name"`
	Ports      []int                  `json:"ports"`
	Mode       string                 `json:"mode"` // node|auto
	Nodes      []NodeRef              `json:"nodes"`
	Cached     []links.Node           `json:"cached"` // last known version of Nodes[i], same order
	ExpectedIP []string               `json:"expected_ip"`
	NoProxy    []string               `json:"no_proxy"`
	Launch     map[string]LaunchPrefs `json:"launch"` // key: browser id
}

// BrowserBinding is a mark from the extension: browser profile label -> porthole profile.
type BrowserBinding struct {
	Label   string    `json:"label"`
	Profile string    `json:"profile"`
	SeenAt  time.Time `json:"seen_at"`
}

// FolderMark is a project folder the terminal hook (or `porthole link`)
// reported: the folder holding a .porthole and the profile it names. The
// server can't see the host's files, so this is only what was last reported.
type FolderMark struct {
	Path    string    `json:"path"`
	Profile string    `json:"profile"`
	SeenAt  time.Time `json:"seen_at"`
	Source  string    `json:"source"` // terminal
}

// State is the whole persisted document.
type State struct {
	Version  int              `json:"version"`
	Sources  []Source         `json:"sources"`
	Profiles []Profile        `json:"profiles"`
	Browsers []BrowserBinding `json:"browsers"`
	Folders  []FolderMark     `json:"folders"`
	// Sites are the PAC rules; SitesDefault is where other sites go ("" = direct).
	Sites        []Site `json:"sites"`
	SitesDefault string `json:"sites_default"`
	// PACSeenAt is when /proxy.pac was last fetched (saved at most hourly).
	PACSeenAt time.Time `json:"pac_seen_at"`
}

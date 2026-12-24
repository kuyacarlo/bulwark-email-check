package emailcheck

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

//go:embed data/caniemail.json
var embeddedCaniEmail []byte

// ProviderTarget describes an email client compatibility profile backed by
// caniemail data.
type ProviderTarget struct {
	ID   string
	Name string
}

// ProviderTargets lists the supported email-client profiles in display order:
// the four largest inbox clients first, then popular secondary clients.
var ProviderTargets = []ProviderTarget{
	{ID: "gmail", Name: "Gmail"},
	{ID: "outlook", Name: "Outlook"},
	{ID: "apple-mail", Name: "Apple Mail"},
	{ID: "yahoo", Name: "Yahoo Mail"},
	{ID: "samsung-email", Name: "Samsung Email"},
	{ID: "thunderbird", Name: "Thunderbird"},
	{ID: "protonmail", Name: "Proton Mail"},
	{ID: "fastmail", Name: "Fastmail"},
}

var providerTargetAliases = map[string]string{
	"apple":       "apple-mail",
	"icloud":      "apple-mail",
	"office365":   "outlook",
	"o365":        "outlook",
	"outlookcom":  "outlook",
	"outlook.com": "outlook",
	"gmail.com":   "gmail",
	"proton":      "protonmail",
	"proton.me":   "protonmail",
	"gmx":         "gmx",
	"web.de":      "web-de",
}

var providerTargetByID = func() map[string]ProviderTarget {
	m := make(map[string]ProviderTarget, len(ProviderTargets))
	for _, t := range ProviderTargets {
		m[t.ID] = t
	}
	return m
}()

// ParseTargets resolves a comma-separated --targets value into canonical
// target IDs. The empty string defaults to bulwark. "all" means bulwark plus
// every provider target. Unknown names return an error.
func ParseTargets(spec string) ([]string, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return []string{"bulwark"}, nil
	}
	requested := map[string]bool{}
	for _, raw := range strings.Split(spec, ",") {
		token := strings.ToLower(strings.TrimSpace(raw))
		if token == "" {
			continue
		}
		switch token {
		case "all":
			requested["bulwark"] = true
			for _, t := range ProviderTargets {
				requested[t.ID] = true
			}
		case "bulwark":
			requested["bulwark"] = true
		default:
			if alias, ok := providerTargetAliases[token]; ok {
				token = alias
			}
			if _, ok := providerTargetByID[token]; ok {
				requested[token] = true
				continue
			}
			// caniemail also tracks clients outside the curated profile set
			// (aol, gmx, hey, mail-ru, orange, sfr, laposte, t-online-de,
			// web-de, ionos-1and1, free-fr, wp-pl, rainloop) — accept those too.
			if isCaniEmailClient(token) {
				requested[token] = true
				continue
			}
			return nil, fmt.Errorf("unknown target %q (want bulwark, all, or one of: %s)", raw, strings.Join(validTargetNames(), ", "))
		}
	}
	if len(requested) == 0 {
		return []string{"bulwark"}, nil
	}
	var out []string
	if requested["bulwark"] {
		out = append(out, "bulwark")
	}
	seen := map[string]bool{"bulwark": true}
	for _, t := range ProviderTargets {
		if requested[t.ID] && !seen[t.ID] {
			seen[t.ID] = true
			out = append(out, t.ID)
		}
	}
	var extras []string
	for id := range requested {
		if !seen[id] {
			extras = append(extras, id)
		}
	}
	sort.Strings(extras)
	return append(out, extras...), nil
}

func validTargetNames() []string {
	names := make([]string, 0, len(ProviderTargets)+1)
	names = append(names, "bulwark")
	for _, t := range ProviderTargets {
		names = append(names, t.ID)
	}
	return names
}

// resolveTargets splits target IDs into Bulwark and caniemail client checks.
func resolveTargets(ids []string) (bulwark bool, clients []string) {
	if len(ids) == 0 {
		return true, nil
	}
	want := map[string]bool{}
	for _, raw := range ids {
		token := strings.ToLower(strings.TrimSpace(raw))
		if token == "" {
			continue
		}
		switch token {
		case "all":
			want["bulwark"] = true
			for _, t := range ProviderTargets {
				want[t.ID] = true
			}
			continue
		case "bulwark":
			want["bulwark"] = true
			continue
		}
		if alias, ok := providerTargetAliases[token]; ok {
			token = alias
		}
		want[token] = true
	}
	bulwark = want["bulwark"]
	seen := map[string]bool{}
	for _, t := range ProviderTargets {
		if want[t.ID] {
			clients = append(clients, t.ID)
			seen[t.ID] = true
		}
	}
	var extras []string
	for id := range want {
		if id != "bulwark" && !seen[id] && isCaniEmailClient(id) {
			extras = append(extras, id)
		}
	}
	sort.Strings(extras)
	return bulwark, append(clients, extras...)
}

// ProviderTargetName returns the display name for a client ID.
func ProviderTargetName(id string) string {
	if t, ok := providerTargetByID[id]; ok {
		return t.Name
	}
	return id
}

type caniEmailFeature struct {
	Slug  string                                  `json:"slug"`
	Title string                                  `json:"title"`
	URL   string                                  `json:"url"`
	Stats map[string]map[string]map[string]string `json:"stats"`
}

type caniEmailDataset struct {
	APIVersion     string             `json:"api_version"`
	LastUpdateDate string             `json:"last_update_date"`
	Data           []caniEmailFeature `json:"data"`
}

var (
	caniEmailOnce     sync.Once
	caniEmailFeatures map[string]*caniEmailFeature
	caniEmailClients  map[string]bool
)

func loadCaniEmail() {
	caniEmailOnce.Do(func() {
		var ds caniEmailDataset
		if err := json.Unmarshal(embeddedCaniEmail, &ds); err != nil {
			panic(fmt.Sprintf("embedded caniemail data is invalid: %v", err))
		}
		caniEmailFeatures = make(map[string]*caniEmailFeature, len(ds.Data))
		caniEmailClients = map[string]bool{}
		for i := range ds.Data {
			f := &ds.Data[i]
			caniEmailFeatures[f.Slug] = f
			for client := range f.Stats {
				caniEmailClients[client] = true
			}
		}
	})
}

func isCaniEmailClient(id string) bool {
	loadCaniEmail()
	return caniEmailClients[id]
}

func caniEmailFeatureFor(slug string) *caniEmailFeature {
	loadCaniEmail()
	return caniEmailFeatures[slug]
}

// platformSupport is the latest recorded status for one client platform.
type platformSupport struct {
	Platform string
	Version  string
	Code     byte // y=supported, a=partial, n=unsupported, u=unknown
}

// clientSupport summarizes how one client supports a feature.
type clientSupport struct {
	Client      string
	Unsupported []string // platform display names
	Partial     []string
	Unknown     []string
}

func (c clientSupport) fullySupported() bool {
	return len(c.Unsupported) == 0 && len(c.Partial) == 0 && len(c.Unknown) == 0
}

// supportFor returns the per-platform latest support for client, or nil when
// caniemail has no data for that client/feature pair.
func (f *caniEmailFeature) supportFor(client string) *clientSupport {
	platforms, ok := f.Stats[client]
	if !ok {
		return nil
	}
	cs := &clientSupport{Client: client}
	for platform, versions := range platforms {
		if len(versions) == 0 {
			continue
		}
		latest := ""
		for v := range versions {
			if latest == "" || versionLess(latest, v) {
				latest = v
			}
		}
		raw := strings.TrimSpace(versions[latest])
		code := byte('u')
		if raw != "" {
			code = raw[0]
		}
		label := platformDisplayName(platform)
		switch code {
		case 'y':
		case 'a':
			cs.Partial = append(cs.Partial, label)
		case 'n':
			cs.Unsupported = append(cs.Unsupported, label)
		default:
			cs.Unknown = append(cs.Unknown, label)
		}
	}
	if len(cs.Unsupported) == 0 && len(cs.Partial) == 0 && len(cs.Unknown) == 0 {
		return &clientSupport{Client: client} // fully supported
	}
	sort.Strings(cs.Unsupported)
	sort.Strings(cs.Partial)
	sort.Strings(cs.Unknown)
	return cs
}

func platformDisplayName(p string) string {
	switch p {
	case "desktop-webmail":
		return "desktop webmail"
	case "mobile-webmail":
		return "mobile webmail"
	case "windows":
		return "Windows"
	case "windows-mail":
		return "Windows Mail"
	case "macos":
		return "macOS"
	case "outlook-com":
		return "Outlook.com"
	case "ios":
		return "iOS"
	case "android":
		return "Android"
	default:
		return p
	}
}

// versionLess reports whether version a is older than b using natural numeric
// ordering (so 9.0 < 10.0 and 2024-04 < 2025-04).
func versionLess(a, b string) bool {
	as, bs := versionTokens(a), versionTokens(b)
	for i := 0; i < len(as) && i < len(bs); i++ {
		an, aErr := strconv.Atoi(as[i])
		bn, bErr := strconv.Atoi(bs[i])
		if aErr == nil && bErr == nil {
			if an != bn {
				return an < bn
			}
			continue
		}
		if as[i] != bs[i] {
			return as[i] < bs[i]
		}
	}
	if len(as) != len(bs) {
		return len(as) < len(bs)
	}
	return a < b
}

func versionTokens(v string) []string {
	var out []string
	var cur strings.Builder
	curDigit := false
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range v {
		switch {
		case unicode.IsDigit(r):
			if cur.Len() > 0 && !curDigit {
				flush()
			}
			curDigit = true
			cur.WriteRune(r)
		case unicode.IsLetter(r):
			if cur.Len() > 0 && curDigit {
				flush()
			}
			curDigit = false
			cur.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	return out
}

// describeSupportProblems renders a finding message fragment for the target
// clients that do not fully support feature, e.g.
// "Outlook (Windows: unsupported); Gmail (iOS: partial, Android: partial)".
// It returns "" when every requested client fully supports the feature or has
// no data.
func describeSupportProblems(f *caniEmailFeature, clients []string) string {
	var parts []string
	for _, client := range clients {
		cs := f.supportFor(client)
		if cs == nil || cs.fullySupported() {
			continue
		}
		var notes []string
		if len(cs.Unsupported) > 0 {
			notes = append(notes, "unsupported on "+strings.Join(cs.Unsupported, ", "))
		}
		if len(cs.Partial) > 0 {
			notes = append(notes, "partial on "+strings.Join(cs.Partial, ", "))
		}
		if len(cs.Unknown) > 0 {
			notes = append(notes, "unknown on "+strings.Join(cs.Unknown, ", "))
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", ProviderTargetName(client), strings.Join(notes, "; ")))
	}
	return strings.Join(parts, "; ")
}

// affectedClients returns the requested clients that do not fully support f.
func affectedClients(f *caniEmailFeature, clients []string) []string {
	var out []string
	for _, client := range clients {
		cs := f.supportFor(client)
		if cs != nil && !cs.fullySupported() {
			out = append(out, client)
		}
	}
	return out
}

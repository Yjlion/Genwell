package backend

import (
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"
)

// Target is where a typed address leads.
type Target struct {
	Horde    bool
	URLs     []string // koboldcpp base URLs to try, in order, without trailing slash
	Password string   // password carried in a Kobold Lite link
}

// Pages koboldcpp serves itself, which people naturally paste in.
var uiPath = regexp.MustCompile(`(?i)/(lite|sdui|musicui|lcpp|noscript|index\.html|api|v1|sdapi|sdcpp|docs)(/.*)?$`)

// ParseAddress accepts anything a person might reasonably paste.
func ParseAddress(in string) (Target, error) {
	s := strings.Trim(strings.TrimSpace(in), `"'<>`)
	if s == "" {
		return Target{}, errors.New("enter the address of your koboldcpp server")
	}
	hasScheme := strings.Contains(s, "://")
	if !hasScheme {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return Target{}, errors.New("that does not look like a web address")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return Target{}, errors.New("the address should start with http:// or https://")
	}

	host := strings.ToLower(u.Hostname())
	switch host {
	case "lite.koboldai.net":
		return parseLite(u)
	case "aihorde.net", "www.aihorde.net", "stablehorde.net", "www.stablehorde.net", "oai.aihorde.net":
		return Target{Horde: true}, nil
	}

	path := strings.TrimRight(uiPath.ReplaceAllString(u.Path, ""), "/")
	build := func(scheme, hostport string) string { return scheme + "://" + hostport + path }

	if host == "0.0.0.0" { // what koboldcpp prints when it listens everywhere
		host = "127.0.0.1"
	}
	if u.Port() != "" {
		hp := net.JoinHostPort(host, u.Port())
		if hasScheme {
			return Target{URLs: []string{build(u.Scheme, hp)}}, nil
		}
		return Target{URLs: []string{build("http", hp), build("https", hp)}}, nil
	}

	bare := host
	if strings.Contains(host, ":") {
		bare = "[" + host + "]"
	}
	if IsLocalName(host) {
		scheme := "http"
		if hasScheme {
			scheme = u.Scheme
		}
		return Target{URLs: []string{build(scheme, net.JoinHostPort(host, "5001")), build(scheme, bare)}}, nil
	}
	if hasScheme {
		return Target{URLs: []string{build(u.Scheme, bare)}}, nil
	}
	return Target{URLs: []string{build("https", bare), build("http", bare), build("http", net.JoinHostPort(host, "5001"))}}, nil
}

// Kobold Lite is a web page. On its own it uses AI Horde, but its links can
// also name a koboldcpp server.
func parseLite(u *url.URL) (Target, error) {
	q := u.Query()
	host, port := q.Get("host"), q.Get("port")
	if host == "" && port == "" && q.Get("local") == "" {
		return Target{Horde: true}, nil
	}
	if host == "" {
		host = "127.0.0.1"
	}
	if port != "" && !strings.Contains(host, "://") {
		host = net.JoinHostPort(strings.Trim(host, "[]"), port)
	}
	if strings.Contains(strings.ToLower(host), "lite.koboldai.net") {
		return Target{Horde: true}, nil
	}
	t, err := ParseAddress(host)
	t.Password = q.Get("key")
	return t, err
}

// IsLocalName reports whether host is this PC or something on the home network.
func IsLocalName(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return true
	}
	return !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".lan") || strings.HasSuffix(host, ".home")
}

// IsLoopback reports whether a base URL points at this PC.
func IsLoopback(base string) bool {
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
}

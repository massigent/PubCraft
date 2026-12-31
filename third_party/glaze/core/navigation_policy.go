package core

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// NavigationPolicy confines a web view to one exact loopback origin. It is
// enforced by the Linux WebKitGTK backend in the engine's decide-policy
// signal, before content can commit.
type NavigationPolicy struct {
	// Origin is the exact allowed origin, scheme and host:port, for example
	// "http://127.0.0.1:4567". Only http://127.0.0.1:<port> is accepted.
	Origin string
	// InitialURL is the one URL the main frame may load, and only for its
	// first navigation. It must be Origin + "/" or Origin + "/watch".
	InitialURL string
	// FramePrefixes lists same-origin path prefixes that subframes (preview
	// panes) may load. Main-frame navigation is never allowed to these URLs.
	FramePrefixes []string
	// OnExternalRequest is called on the UI thread for a user-gesture link
	// click or new-window request after the engine has refused to navigate or
	// open a popup. The policy always cancels popups and blocked navigations;
	// the callback decides whether the URL is handed to the system browser.
	OnExternalRequest func(url string) bool
}

type navigationPolicy struct {
	origin        string // canonical "http://127.0.0.1:<port>"
	host          string // "127.0.0.1:<port>"
	initialURL    string // canonical origin + "/"
	framePrefixes []string
	onExternal    func(string) bool
}

func newNavigationPolicy(p *NavigationPolicy) (*navigationPolicy, error) {
	if p == nil {
		return nil, errors.New("webview: navigation policy is nil")
	}
	u, err := url.Parse(p.Origin)
	if err != nil {
		return nil, fmt.Errorf("webview: navigation policy origin: %w", err)
	}
	if u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" ||
		u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("webview: navigation policy origin must be http://127.0.0.1:<port>, got %q", p.Origin)
	}
	origin := "http://" + u.Host
	if p.Origin != origin {
		return nil, fmt.Errorf("webview: navigation policy origin must be canonical %q, got %q", origin, p.Origin)
	}
	if p.InitialURL != origin+"/" && p.InitialURL != origin+"/watch" {
		return nil, fmt.Errorf("webview: navigation policy initial URL must be %q or %q, got %q", origin+"/", origin+"/watch", p.InitialURL)
	}
	prefixes := make([]string, 0, len(p.FramePrefixes))
	for _, prefix := range p.FramePrefixes {
		if !strings.HasPrefix(prefix, "/") || prefix == "/" || strings.Contains(prefix, "://") ||
			strings.ContainsAny(prefix, "?#") || strings.Contains(prefix, "..") {
			return nil, fmt.Errorf("webview: invalid frame prefix %q", prefix)
		}
		prefixes = append(prefixes, prefix)
	}
	if len(prefixes) == 0 {
		return nil, errors.New("webview: navigation policy needs at least one frame prefix")
	}
	return &navigationPolicy{
		origin:        origin,
		host:          u.Host,
		initialURL:    p.InitialURL,
		framePrefixes: prefixes,
		onExternal:    p.OnExternalRequest,
	}, nil
}

func (p *navigationPolicy) sameOrigin(u *url.URL) bool {
	return u.Scheme == "http" && u.Host == p.host && u.User == nil
}

// isInitial reports whether raw is exactly the policy initial URL at the exact
// origin, with no credentials, query or fragment.
func (p *navigationPolicy) isInitial(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !p.sameOrigin(u) {
		return false
	}
	return u.RawQuery == "" && u.Fragment == "" && u.String() == p.initialURL
}

// isAllowedFrameURL reports whether raw is a same-origin URL under one of the
// preview-frame path prefixes.
func (p *navigationPolicy) isAllowedFrameURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !p.sameOrigin(u) || u.Opaque != "" {
		return false
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == "." || seg == ".." {
			return false
		}
	}
	for _, prefix := range p.framePrefixes {
		if strings.HasPrefix(u.Path, prefix) {
			return true
		}
	}
	return false
}

// isFrameAboutURL permits the srcdoc document of a preview frame. about:blank
// is deliberately not permitted: WebKitGTK's action phase does not identify
// the target frame, so allowing it would let a top-level navigation blank the
// editor. An empty iframe can still receive content through an allowed URL or
// a srcdoc document.
func (p *navigationPolicy) isFrameAboutURL(raw string) bool {
	return raw == "about:srcdoc"
}

func callExternalRequest(f func(string) bool, raw string) (handled bool) {
	if f == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			handled = false
		}
	}()
	return f(raw)
}

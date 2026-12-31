package core

import "testing"

func TestNavigationPolicyValidation(t *testing.T) {
	valid := func() *NavigationPolicy {
		return &NavigationPolicy{
			Origin:        "http://127.0.0.1:4567",
			InitialURL:    "http://127.0.0.1:4567/",
			FramePrefixes: []string{"/api/publication-preview/"},
		}
	}
	for _, tc := range []struct {
		name string
		edit func(*NavigationPolicy)
	}{
		{"nil", nil},
		{"https", func(p *NavigationPolicy) { p.Origin = "https://127.0.0.1:4567" }},
		{"localhost", func(p *NavigationPolicy) { p.Origin = "http://localhost:4567" }},
		{"other loopback", func(p *NavigationPolicy) { p.Origin = "http://127.0.0.2:4567" }},
		{"no port", func(p *NavigationPolicy) { p.Origin = "http://127.0.0.1" }},
		{"origin path", func(p *NavigationPolicy) { p.Origin = "http://127.0.0.1:4567/" }},
		{"initial not allowed", func(p *NavigationPolicy) { p.InitialURL = "http://127.0.0.1:4567/other" }},
		{"initial other origin", func(p *NavigationPolicy) { p.InitialURL = "http://127.0.0.1:4568/" }},
		{"no frame prefix", func(p *NavigationPolicy) { p.FramePrefixes = nil }},
		{"root frame prefix", func(p *NavigationPolicy) { p.FramePrefixes = []string{"/"} }},
		{"relative frame prefix", func(p *NavigationPolicy) { p.FramePrefixes = []string{"api/view/"} }},
		{"scheme frame prefix", func(p *NavigationPolicy) { p.FramePrefixes = []string{"http://x/"} }},
		{"dotdot frame prefix", func(p *NavigationPolicy) { p.FramePrefixes = []string{"/api/../"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var p *NavigationPolicy
			if tc.edit != nil {
				p = valid()
				tc.edit(p)
			}
			if _, err := newNavigationPolicy(p); err == nil {
				t.Fatal("invalid policy accepted")
			}
		})
	}
	p, err := newNavigationPolicy(valid())
	if err != nil {
		t.Fatal(err)
	}
	if !p.isInitial("http://127.0.0.1:4567/") {
		t.Fatal("initial editor URL rejected")
	}
	for _, raw := range []string{
		"http://127.0.0.1:4567",
		"http://127.0.0.1:4567/?x=1",
		"http://127.0.0.1:4567/#frag",
		"http://127.0.0.1:4567/watch",
		"http://127.0.0.1:4568/",
		"http://localhost:4567/",
		"http://user@127.0.0.1:4567/",
		"https://127.0.0.1:4567/",
		"file:///etc/passwd",
		"data:text/html,hi",
	} {
		if p.isInitial(raw) {
			t.Errorf("isInitial(%q) = true", raw)
		}
	}
	for _, raw := range []string{
		"http://127.0.0.1:4567/api/publication-preview/x/epub/ch.xhtml",
		"http://127.0.0.1:4567/api/publication-preview/x/epub/ch.xhtml?q=1",
	} {
		if !p.isAllowedFrameURL(raw) {
			t.Errorf("isAllowedFrameURL(%q) = false", raw)
		}
	}
	for _, raw := range []string{
		"http://127.0.0.1:4567/",
		"http://127.0.0.1:4567/watch",
		"http://127.0.0.1:4567/api/publication-preview",
		"http://127.0.0.1:4567/api/publication-preview/../watch",
		"http://127.0.0.1:4567/api/publication-preview/x/./ch.xhtml",
		"http://127.0.0.1:4568/api/publication-preview/x/epub/ch.xhtml",
		"http://localhost:4567/api/publication-preview/x/epub/ch.xhtml",
		"file:///tmp/ch.xhtml",
		"data:text/html,hi",
	} {
		if p.isAllowedFrameURL(raw) {
			t.Errorf("isAllowedFrameURL(%q) = true", raw)
		}
	}
	if !p.isFrameAboutURL("about:srcdoc") || p.isFrameAboutURL("about:blank") {
		t.Fatal("unexpected about frame policy")
	}
	watch := valid()
	watch.InitialURL = "http://127.0.0.1:4567/watch"
	wp, err := newNavigationPolicy(watch)
	if err != nil {
		t.Fatal(err)
	}
	if !wp.isInitial("http://127.0.0.1:4567/watch") || wp.isInitial("http://127.0.0.1:4567/") || wp.isInitial("http://127.0.0.1:4567/watch/") {
		t.Fatal("watch initial URL policy mismatch")
	}
}

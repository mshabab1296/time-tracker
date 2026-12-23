package jira

import (
	"testing"
)

func TestValidSignature(t *testing.T) {
	// Atlassian's published webhook signature example.
	const secret = "It's a Secret to Everybody"
	const signature = "sha256=a4771c39fbe90f317c7824e83ddef3caae9cb3d976c214ace1f2937e133263c9"
	if !validSignature(secret, []byte("Hello World!"), signature) {
		t.Fatal("expected Atlassian's SHA-256 example to verify")
	}
	for _, input := range []struct {
		name, secret, body, signature string
	}{
		{"changed body", secret, "Hello world!", signature},
		{"changed secret", "wrong", "Hello World!", signature},
		{"wrong algorithm", secret, "Hello World!", "sha1=" + signature[7:]},
		{"bad digest", secret, "Hello World!", "sha256=garbage"},
		{"missing signature", secret, "Hello World!", ""},
	} {
		t.Run(input.name, func(t *testing.T) {
			if validSignature(input.secret, []byte(input.body), input.signature) {
				t.Fatal("invalid signature accepted")
			}
		})
	}
}

func TestNormalizeSiteURL(t *testing.T) {
	for _, input := range []struct {
		url, want string
	}{
		{"https://lavalogic.atlassian.net", "https://lavalogic.atlassian.net"},
		{"https://LAVALOGIC.atlassian.net/", "https://lavalogic.atlassian.net"},
		{"https://lavalogic.atlassian.net/jira/software/projects", ""},
		{"http://lavalogic.atlassian.net", ""},
		{"https://atlassian.net.evil.test", ""},
		{"https://lavalogic.atlassian.net:444", ""},
	} {
		got, ok := normalizeSiteURL(input.url)
		if got != input.want || ok != (input.want != "") {
			t.Errorf("normalizeSiteURL(%q) = %q, %t; want %q", input.url, got, ok, input.want)
		}
	}
}

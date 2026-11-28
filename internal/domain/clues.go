package domain

import (
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"unicode"
)

var clueLocalPart = regexp.MustCompile(`^[A-Za-z0-9_%+-][A-Za-z0-9._%+-]{0,63}$`)
var clueDomainLabel = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

func NormalizeEmailClue(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	local, host, found := strings.Cut(raw, "@")
	parsed, err := mail.ParseAddress(raw)
	if !found || err != nil || parsed.Address != raw || len(raw) > 254 || !clueLocalPart.MatchString(local) || strings.HasSuffix(local, ".") || strings.Contains(local, "..") || !strings.Contains(host, ".") {
		return "", fmt.Errorf("-email requires a plain public email address, without display names, quotes or search operators")
	}
	for _, label := range strings.Split(host, ".") {
		if !clueDomainLabel.MatchString(label) {
			return "", fmt.Errorf("-email has an invalid domain")
		}
	}
	return local + "@" + strings.ToLower(host), nil
}

func NormalizeOrganizations(raw []string) ([]string, error) {
	if len(raw) > 8 {
		return nil, fmt.Errorf("at most four distinct organization clues are supported")
	}
	var out []string
	seen := map[string]bool{}
	for _, value := range raw {
		for _, r := range value {
			if unicode.IsControl(r) {
				return nil, fmt.Errorf("organization clues cannot contain control characters")
			}
		}
		value = strings.Join(strings.Fields(value), " ")
		if value == "" || len(value) > 150 {
			return nil, fmt.Errorf("organization clues must contain 1-150 bytes")
		}
		key := strings.ToLower(value)
		if !seen[key] {
			out = append(out, value)
			seen[key] = true
		}
	}
	if len(out) > 4 {
		return nil, fmt.Errorf("at most four distinct organization clues are supported")
	}
	return out, nil
}

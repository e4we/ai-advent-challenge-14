package config

import "strings"

// Profile describes agent personality and constraints for LLM prompts.
type Profile struct {
	Language    string   `json:"language"`
	Style       string   `json:"style"`
	Constraints []string `json:"constraints"`
}

// String returns a formatted representation suitable for embedding in prompts.
// Returns an empty string if all fields are empty.
func (p Profile) String() string {
	if p.Language == "" && p.Style == "" && len(p.Constraints) == 0 {
		return ""
	}

	var b strings.Builder

	if p.Language != "" {
		b.WriteString("Language: ")
		b.WriteString(p.Language)
		b.WriteByte('\n')
	}

	if p.Style != "" {
		b.WriteString("Style: ")
		b.WriteString(p.Style)
		b.WriteByte('\n')
	}

	if len(p.Constraints) > 0 {
		b.WriteString("Constraints:\n")
		for _, c := range p.Constraints {
			b.WriteString("  - ")
			b.WriteString(c)
			b.WriteByte('\n')
		}
	}

	return b.String()
}

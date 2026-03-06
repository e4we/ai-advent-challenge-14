package invariant

import (
	"fmt"
	"regexp"
)

// Rule represents a single invariant check backed by a regex pattern.
type Rule struct {
	Description string `json:"description"`
	Severity    string `json:"severity"`
	Pattern     string `json:"pattern"`
	compiled    *regexp.Regexp
}

// Compile compiles the regex pattern. Must be called before Check.
func (r *Rule) Compile() error {
	re, err := regexp.Compile(r.Pattern)
	if err != nil {
		return fmt.Errorf("invariant: compile %q: %w", r.Pattern, err)
	}
	r.compiled = re
	return nil
}

// Check возвращает true, если инвариант соблюдён (паттерн НЕ найден в контенте).
// Логика инвертирована: regex описывает запрещённый паттерн.
// Например, паттерн "fmt\.Println" запрещает использование fmt.Println в коде.
// Паникует, если Compile не был вызван — это ошибка программиста.
func (r *Rule) Check(content string) bool {
	if r.compiled == nil {
		panic("invariant: Check called before Compile")
	}
	return !r.compiled.MatchString(content)
}

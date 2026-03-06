package invariant

import "fmt"

// Checker runs a set of compiled Rules against content.
type Checker struct {
	Rules []Rule
}

// Check прогоняет все правила по содержимому. Инвариант считается нарушенным,
// если regex-паттерн НАЙДЕН в тексте (правило Rule.Check возвращает false).
// Разделяет нарушения на errors и warnings по полю Severity.
// passed = true только если нет ошибок (warnings не влияют).
func (c *Checker) Check(content string) (passed bool, errors []string, warnings []string) {
	for _, r := range c.Rules {
		if r.Check(content) {
			continue
		}

		msg := fmt.Sprintf("invariant violated: %s (pattern: %s)", r.Description, r.Pattern)

		if r.Severity == "error" {
			errors = append(errors, msg)
		} else {
			warnings = append(warnings, msg)
		}
	}

	passed = len(errors) == 0
	return
}

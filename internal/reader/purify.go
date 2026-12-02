package reader

import (
	"regexp"
	"strings"

	"github.com/Aacaja/fish-work/internal/api"
)

// CompiledRule holds a pre-compiled Reader3 ReplaceRule for fast repeated purification.
type CompiledRule struct {
	Rule api.ReplaceRule
	Re   *regexp.Regexp
}

// CompileRules compiles enabled ReplaceRules while safely skipping invalid regex patterns.
func CompileRules(rules []api.ReplaceRule) []CompiledRule {
	out := make([]CompiledRule, 0, len(rules))
	for _, r := range rules {
		if !r.IsEnabled || r.Pattern == "" {
			continue
		}
		cr := CompiledRule{Rule: r}
		if r.IsRegex {
			re, err := regexp.Compile(r.Pattern)
			if err != nil {
				// Some Legado rules use Java-specific lookbehind/lookahead; skip safely.
				continue
			}
			cr.Re = re
		}
		out = append(out, cr)
	}
	return out
}

// Purify applies matching ReplaceRules to chapter title or body text.
func Purify(text string, bookName, origin string, isTitle bool, rules []CompiledRule) string {
	if text == "" || len(rules) == 0 {
		return text
	}
	result := text
	for _, cr := range rules {
		r := cr.Rule
		if isTitle && !r.ScopeTitle {
			continue
		}
		if !isTitle && !r.ScopeContent && r.ScopeTitle {
			continue
		}
		if !scopeMatches(r.Scope, bookName, origin) {
			continue
		}
		if r.ExcludeScope != "" && scopeContains(r.ExcludeScope, bookName, origin) {
			continue
		}
		if r.IsRegex && cr.Re != nil {
			result = cr.Re.ReplaceAllString(result, r.Replacement)
		} else {
			result = strings.ReplaceAll(result, r.Pattern, r.Replacement)
		}
	}
	return result
}

func scopeMatches(scope, bookName, origin string) bool {
	scope = strings.TrimSpace(scope)
	if scope == "" {
		return true
	}
	return scopeContains(scope, bookName, origin)
}

func scopeContains(scope, bookName, origin string) bool {
	parts := strings.FieldsFunc(scope, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '\n'
	})
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if (bookName != "" && strings.Contains(bookName, p)) ||
			(origin != "" && strings.Contains(origin, p)) {
			return true
		}
	}
	return false
}

package mdx

import (
	"regexp"
	"strings"
)

var greekMap = map[string]string{
	"alpha": "α", "beta": "β", "gamma": "γ", "Gamma": "Γ",
	"delta": "δ", "Delta": "Δ", "epsilon": "ε", "varepsilon": "ε",
	"zeta": "ζ", "eta": "η", "theta": "θ", "vartheta": "ϑ", "Theta": "Θ",
	"iota": "ι", "kappa": "κ", "lambda": "λ", "Lambda": "Λ",
	"mu": "μ", "nu": "ν", "xi": "ξ", "Xi": "Ξ",
	"pi": "π", "Pi": "Π", "rho": "ρ", "varrho": "ϱ",
	"sigma": "σ", "Sigma": "Σ", "tau": "τ", "upsilon": "υ", "Upsilon": "Υ",
	"phi": "φ", "varphi": "ϕ", "Phi": "Φ", "chi": "χ",
	"psi": "ψ", "Psi": "Ψ", "omega": "ω", "Omega": "Ω",
}

var operatorMap = map[string]string{
	"times": "×", "cdot": "·", "bullet": "•", "div": "÷",
	"pm": "±", "mp": "∓",
	"leq": "≤", "le": "≤", "geq": "≥", "ge": "≥",
	"neq": "≠", "ne": "≠", "approx": "≈", "equiv": "≡",
	"propto": "∝", "sim": "∼", "infty": "∞", "inf": "∞",
	"partial": "∂", "nabla": "∇",
	"in": "∈", "notin": "∉", "subset": "⊂", "subseteq": "⊆",
	"cup": "∪", "cap": "∩", "setminus": "\\",
	"forall": "∀", "exists": "∃", "nexists": "∄",
	"int": "∫", "iint": "∬", "iiint": "∭", "oint": "∮",
	"sum": "∑", "prod": "∏",
	"rightarrow": "→", "to": "→", "leftarrow": "←", "gets": "←",
	"Rightarrow": "⇒", "implies": "⇒", "Leftarrow": "⇐",
	"leftrightarrow": "↔", "Leftrightarrow": "⇔", "iff": "⇔",
	"degree": "°", "circ": "°",
	"therefore": "∴", "because": "∵",
	"angle": "∠", "perp": "⊥", "parallel": "∥",
	"hbar": "ℏ", "ell": "ℓ",
}

var (
	escapedPunctRx = regexp.MustCompile(`\\([%&_\$#{}\\])`)
	fracRx         = regexp.MustCompile(`\\frac\{([^{}]*)\}\{([^{}]*)\}`)
	sqrtNthRx      = regexp.MustCompile(`\\sqrt\[([^\]]*)\]\{([^{}]*)\}`)
	sqrtRx         = regexp.MustCompile(`\\sqrt\{([^{}]*)\}`)
	macroArgRx     = regexp.MustCompile(`\\[a-zA-Z]+(?:\[[^\]]*\])?\{([^{}]*)\}`)
	wordCmdRx      = regexp.MustCompile(`\\([a-zA-Z]+)`)
	multiSpaceRx   = regexp.MustCompile(`[ \t]{2,}`)
)

// SanitizeLaTeX converts LaTeX math notation into clean, readable Unicode plain text.
// Useful for notifications, plain-text previews, PDFs, TTS, and search indexing.
func SanitizeLaTeX(raw string) string {
	if raw == "" || !strings.Contains(raw, `\`) {
		return raw
	}

	s := raw
	s = escapedPunctRx.ReplaceAllString(s, `$1`)

	replacer := strings.NewReplacer(
		`\qquad`, "  ",
		`\quad`, " ",
		`\,`, " ",
		`\;`, " ",
		`\:`, " ",
		`\!`, "",
		`\ `, " ",
		`\left`, "",
		`\right`, "",
		`\displaystyle`, "",
	)
	s = replacer.Replace(s)

	// Run twice to handle 1-level nested \frac or \sqrt.
	for i := 0; i < 2; i++ {
		s = fracRx.ReplaceAllString(s, `($1 / $2)`)
		s = sqrtNthRx.ReplaceAllString(s, `$1√($2)`)
		s = sqrtRx.ReplaceAllString(s, `√($1)`)
	}

	s = macroArgRx.ReplaceAllString(s, `$1`)

	s = wordCmdRx.ReplaceAllStringFunc(s, func(match string) string {
		cmd := match[1:]
		if sym, ok := greekMap[cmd]; ok {
			return sym
		}
		if sym, ok := operatorMap[cmd]; ok {
			return sym
		}
		return cmd
	})

	s = strings.ReplaceAll(s, "{", "")
	s = strings.ReplaceAll(s, "}", "")
	s = multiSpaceRx.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// NormalizeDelimiters converts LaTeX \(...\) and \[...\] delimiters into KaTeX/Markdown
// compatible $...$ and $$...$$ delimiters while leaving fenced code blocks untouched.
func NormalizeDelimiters(raw string) string {
	if raw == "" || (!strings.Contains(raw, `\(`) && !strings.Contains(raw, `\[`)) {
		return raw
	}

	lines := strings.Split(raw, "\n")
	inFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		line = strings.ReplaceAll(line, `\[`, "$$")
		line = strings.ReplaceAll(line, `\]`, "$$")
		line = strings.ReplaceAll(line, `\(`, "$")
		line = strings.ReplaceAll(line, `\)`, "$")
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

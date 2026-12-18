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
	"hat": "^", "tilde": "~",
}

var (
	escapedPunctRx = regexp.MustCompile(`\\([%&_\$#{}\\])`)
	fracRx         = regexp.MustCompile(`\\frac\{([^{}]*)\}\{([^{}]*)\}`)
	binomRx        = regexp.MustCompile(`\\binom\{([^{}]*)\}\{([^{}]*)\}`)
	sqrtNthRx      = regexp.MustCompile(`\\sqrt\[([^\]]*)\]\{([^{}]*)\}`)
	sqrtRx         = regexp.MustCompile(`\\sqrt\{([^{}]*)\}`)
	vecCombiningRx = regexp.MustCompile(`\\vec\{([^{}]*)\}`)
	macroArgRx     = regexp.MustCompile(`\\[a-zA-Z]+(?:\[[^\]]*\])?\{([^{}]*)\}`)
	wordCmdRx      = regexp.MustCompile(`\\([a-zA-Z]+)`)
	multiSpaceRx   = regexp.MustCompile(`\s{2,}`)

	latexSpacingReplacer = strings.NewReplacer(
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
	katexDelimStripReplacer = strings.NewReplacer(`\(`, "", `\)`, "", `\[`, "", `\]`, "", `$$`, "")
	mathDelimNormReplacer   = strings.NewReplacer(`\[`, "$$", `\]`, "$$", `\(`, "$", `\)`, "$")
)

// SanitizeLaTeX universally cleans raw text containing LaTeX commands,
// mathematical notation, or accidental backslashes into clean Unicode text.
// Unpredicted words (e.g., \cent, \example) have their backslashes stripped.
func SanitizeLaTeX(raw string) string {
	if raw == "" || !strings.Contains(raw, `\`) {
		return raw
	}

	s := raw

	// 1. Un-escape common punctuation: \%, \&, \$, \_, \#, \{, \}
	s = escapedPunctRx.ReplaceAllString(s, `$1`)

	// 2. Remove LaTeX spacing commands and keywords
	s = latexSpacingReplacer.Replace(s)

	// 3. Compound structures: Fractions, Binomials & Roots
	s = fracRx.ReplaceAllString(s, `($1 / $2)`)
	s = binomRx.ReplaceAllString(s, `C($1, $2)`)
	s = sqrtNthRx.ReplaceAllString(s, `$1√($2)`)
	s = sqrtRx.ReplaceAllString(s, `√($1)`)
	s = strings.ReplaceAll(s, `\sqrt`, "√")

	// 4. Vectors
	s = vecCombiningRx.ReplaceAllString(s, `$1⃗`)

	// 5. Unpack any macro with arguments: \text{...}, \example{...}, \bold{...}
	for i := 0; i < 5; i++ {
		if !macroArgRx.MatchString(s) {
			break
		}
		s = macroArgRx.ReplaceAllString(s, `$1`)
	}

	// 6. Universal Word Command Resolver
	s = wordCmdRx.ReplaceAllStringFunc(s, func(match string) string {
		word := match[1:]
		if sym, ok := greekMap[word]; ok {
			return sym
		}
		if op, ok := operatorMap[word]; ok {
			return op
		}
		return word
	})

	// 7. Strip isolated KaTeX delimiters
	s = katexDelimStripReplacer.Replace(s)

	// 8. Clean up spaces
	s = multiSpaceRx.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// NormalizeDelimiters converts LaTeX \(...\) and \[...\] delimiters into KaTeX/Markdown
// compatible $...$ and $$...$$ delimiters while leaving fenced and inline code blocks untouched.
func NormalizeDelimiters(raw string) string {
	if raw == "" || (!strings.Contains(raw, `\(`) && !strings.Contains(raw, `\[`)) {
		return raw
	}

	lines := strings.Split(raw, "\n")
	inFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		lines[i] = replaceDelimitersOutsideInlineCode(line)
	}
	return strings.Join(lines, "\n")
}

func replaceDelimitersOutsideInlineCode(line string) string {
	if !strings.Contains(line, "`") {
		return replaceMathDelims(line)
	}
	var b strings.Builder
	b.Grow(len(line))
	inCode := false
	segStart := 0
	for i := 0; i < len(line); i++ {
		if line[i] == '`' {
			seg := line[segStart:i]
			if inCode {
				b.WriteString(seg)
			} else {
				b.WriteString(replaceMathDelims(seg))
			}
			b.WriteByte('`')
			inCode = !inCode
			segStart = i + 1
		}
	}
	tail := line[segStart:]
	if inCode {
		b.WriteString(tail)
	} else {
		b.WriteString(replaceMathDelims(tail))
	}
	return b.String()
}

func replaceMathDelims(s string) string {
	return mathDelimNormReplacer.Replace(s)
}

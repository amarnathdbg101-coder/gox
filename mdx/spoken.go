package mdx

import (
	"regexp"
	"strings"
)

var (
	codeBlockRx      = regexp.MustCompile("(?s)```(?:[a-zA-Z0-9_-]+)?\n.*?```")
	inlineCodeRx     = regexp.MustCompile("`([^`]+)`")
	stepPauseRx      = regexp.MustCompile(`(?i)\bStep\s*([0-9]+)\s*:\s*`)
	pedagogicalRx    = regexp.MustCompile(`(?i)\b(Therefore|Hence|Furthermore|In other words|Notice that|Keep in mind|Remember|Specifically|First|Secondly|Finally)\s*:\s*`)
	tableSeparatorRx = regexp.MustCompile(`\|[-:\s|]+\|`)
	percentageRx     = regexp.MustCompile(`([0-9.]+)\s*%`)

	blockquoteRx     = regexp.MustCompile(`(?m)^\s*>+\s*(?:\[[!a-zA-Z_-]+\])?\s*`)
	headerRx         = regexp.MustCompile(`(?m)^#{1,6}\s+`)
	bulletRx         = regexp.MustCompile(`(?m)^\s*[-*+•]\s+`)
	numberedListRx   = regexp.MustCompile(`(?m)^\s*([0-9]+)\.\s+`)
	boldRx           = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	italicRx         = regexp.MustCompile(`\*([^*]+)\*`)
	strikethroughRx  = regexp.MustCompile(`~~([^~]+)~~`)
	htmlTagRx        = regexp.MustCompile(`<[^>]+>`)
	katexDelimiterRx = regexp.MustCompile(`(\$\$|\$|\\\(|\\\)|\\\[|\\\])`)
	latexEnvRx       = regexp.MustCompile(`\\(?:begin|end)\{[a-zA-Z0-9*]+\}`)

	limWithCondRx  = regexp.MustCompile(`\\lim_\{([^}]+)\}`)
	intDefiniteRx  = regexp.MustCompile(`\\int_\{([^}]+)\}\^\{([^}]+)\}`)
	intSingleDefRx = regexp.MustCompile(`\\int_([0-9a-zA-Z])\^([0-9a-zA-Z])`)
	sumDefiniteRx  = regexp.MustCompile(`\\sum_\{([^}]+)\}\^\{([^}]+)\}`)
	sumSingleDefRx = regexp.MustCompile(`\\sum_([0-9a-zA-Z])\^([0-9a-zA-Z])`)

	squaredRx     = regexp.MustCompile(`([a-zA-Z0-9)\]])\^\{?2\}?`)
	cubedRx       = regexp.MustCompile(`([a-zA-Z0-9)\]])\^\{?3\}?`)
	powerRx       = regexp.MustCompile(`([a-zA-Z0-9)\]])\^\{([^}]+)\}`)
	powerSingleRx = regexp.MustCompile(`([a-zA-Z0-9)\]])\^([a-zA-Z0-9+\-])`)
	subscriptRx   = regexp.MustCompile(`([a-zA-Z])_\{?([0-9a-zA-Z]+)\}?`)

	accelUnitRx = regexp.MustCompile(`(?i)\b(?:m/s\s*\^?\s*2|m/s²|m\s*s\s*\^?-2)\b`)
	speedUnitRx = regexp.MustCompile(`\b(?:m/s|km/h|km/hr)\b`)

	bigOComplexRx = regexp.MustCompile(`(?i)O\(\s*(?:\\log|log)\s*N\s*\)`)
	bigONlogNRx   = regexp.MustCompile(`(?i)O\(\s*N\s*(?:\\log|log)\s*N\s*\)`)
	bigO1Rx       = regexp.MustCompile(`(?i)O\(\s*1\s*\)`)
	bigONRx       = regexp.MustCompile(`(?i)O\(\s*N\s*\)`)
	bigON2Rx      = regexp.MustCompile(`(?i)O\(\s*N\s*\^?\s*2\s*\)`)
	bigO2nRx      = regexp.MustCompile(`(?i)O\(\s*2\s*\^\s*[nN]\s*\)`)
	bigONFactRx   = regexp.MustCompile(`(?i)O\(\s*[nN]!\s*\)`)

	heatRx        = regexp.MustCompile(`(?i)\\xrightarrow\{(?:\\Delta|heat)\}`)
	vecSpokenRx   = regexp.MustCompile(`\\vec\{?([a-zA-Z0-9]+)\}?`)
	multiDotRx    = regexp.MustCompile(`\s*(\.\s*)+`)
	multiCommaRx  = regexp.MustCompile(`\s*(,\s*)+`)
	leadingPunct  = regexp.MustCompile(`^[\s.,;:]+`)

	spokenEmojiAbbrevReplacer = strings.NewReplacer(
		"💡", " Pro tip: ",
		"⚠️", " Watch out, exam trap warning: ",
		"🎯", " Key exam takeaway: ",
		"🧠", " Intuition: ",
		"📌", " Key concept: ",
		"✅", " Correct: ",
		"❌", " Misconception: ",
		"🔥", " High yield topic: ",
		"🚀", " Fast shortcut: ",
		"⭐", " Important: ",
		"✨", " ",
		"w.r.t.", "with respect to ",
		"w.r.t", "with respect to ",
		"e.g.,", "for example, ",
		"e.g.", "for example, ",
		"i.e.,", "that is, ",
		"i.e.", "that is, ",
		"etc.", "etcetera ",
		"approx.", "approximately ",
		"eqn.", "equation ",
		"eq.", "equation ",
		"soln.", "solution ",
		"vs.", "versus ",
		"max.", "maximum ",
		"min.", "minimum ",
		"const.", "constant ",
		"temp.", "temperature ",
		"diff.", "differentiation ",
	)
	spokenSimpleFracReplacer = strings.NewReplacer(
		"1/2", "one half",
		"1/4", "one fourth",
		"3/4", "three fourths",
		"1/3", "one third",
		"2/3", "two thirds",
	)
	spokenIntegralReplacer = strings.NewReplacer(
		`\iint`, "double integral of ",
		`\iiint`, "triple integral of ",
		`\oint`, "contour integral of ",
		`\int`, "integral of ",
	)
	spokenSumReplacer = strings.NewReplacer(
		`\sum`, "summation of ",
		`\prod`, "product of ",
		`\partial`, "partial derivative of ",
		`\nabla`, "del ",
	)
	spokenChemPhysReplacer = strings.NewReplacer(
		`\rightleftharpoons`, " is in dynamic reversible equilibrium with ",
		`⇌`, " is in dynamic reversible equilibrium with ",
		"(aq)", " aqueous ",
		"(s)", " solid ",
		"(l)", " liquid ",
		"(g)", " gas ",
		"CaCO3", "calcium carbonate",
		"CaCO_3", "calcium carbonate",
		"CaO", "calcium oxide",
		"NaCl", "sodium chloride",
		"HCl", "hydrochloric acid",
		"H2SO4", "sulfuric acid",
		"H_2SO_4", "sulfuric acid",
		"HNO3", "nitric acid",
		"NaOH", "sodium hydroxide",
		"KOH", "potassium hydroxide",
		"CH4", "methane",
		"NH3", "ammonia",
		"CO2", "carbon dioxide",
		"CO_2", "carbon dioxide",
		"H2O", "water",
		"H_2O", "water",
		"v_0", "v zero",
		"v_o", "v zero",
		"v_i", "v initial",
		"v_f", "v final",
		"x_0", "x zero",
		"t_0", "t zero",
		"a_net", "net acceleration",
		"F_net", "net force",
		"m_total", "total mass",
	)
	spokenUnitVecReplacer = strings.NewReplacer(
		`\hat{i}`, "unit vector i ",
		`\hat{j}`, "unit vector j ",
		`\hat{k}`, "unit vector k ",
	)
	spokenSIUnitReplacer = strings.NewReplacer(
		`\Omega`, " ohms ",
		`k\Omega`, " kiloohms ",
		`M\Omega`, " megaohms ",
		`\mu F`, " microfarads ",
		`\mu C`, " microcoulombs ",
		"kJ/mol", " kilojoules per mole ",
		"J/mol", " joules per mole ",
		"mol/L", " moles per liter ",
		"°C", " degrees Celsius ",
		"°F", " degrees Fahrenheit ",
	)
	spokenStrictStripReplacer = strings.NewReplacer(
		`\`, "",
		`$`, "",
		`*`, "",
		`#`, "",
		`{`, " ",
		`}`, " ",
		`~`, " ",
		`^`, " to the power of ",
		`_`, " ",
	)
)

func extractBracedContent(s string, startIdx int) (string, int) {
	if startIdx < 0 || startIdx >= len(s) || s[startIdx] != '{' {
		return "", -1
	}
	depth := 0
	for i := startIdx; i < len(s); i++ {
		if s[i] == '{' {
			depth++
		} else if s[i] == '}' {
			depth--
			if depth == 0 {
				return s[startIdx+1 : i], i + 1
			}
		}
	}
	return "", -1
}

func replaceBalancedFrac(s string) string {
	limit := 10
	for limit > 0 {
		idx := strings.Index(s, `\frac{`)
		if idx == -1 {
			idx = strings.Index(s, `\frac {`)
			if idx == -1 {
				break
			}
		}
		open1 := strings.Index(s[idx:], "{") + idx
		num, after1 := extractBracedContent(s, open1)
		if after1 == -1 {
			break
		}
		open2 := after1
		for open2 < len(s) && (s[open2] == ' ' || s[open2] == '\t') {
			open2++
		}
		if open2 >= len(s) || s[open2] != '{' {
			break
		}
		den, after2 := extractBracedContent(s, open2)
		if after2 == -1 {
			break
		}

		cleanNum := replaceBalancedFrac(num)
		cleanDen := replaceBalancedFrac(den)
		replacement := " " + strings.TrimSpace(cleanNum) + " divided by " + strings.TrimSpace(cleanDen) + " "
		s = s[:idx] + replacement + s[after2:]
		limit--
	}
	return s
}

func replaceBalancedSqrt(s string) string {
	limit := 10
	for limit > 0 {
		idx := strings.Index(s, `\sqrt`)
		if idx == -1 {
			break
		}
		afterCmd := idx + 5
		rootDegree := ""
		if afterCmd < len(s) && s[afterCmd] == '[' {
			closeBracket := strings.Index(s[afterCmd:], "]")
			if closeBracket != -1 {
				rootDegree = s[afterCmd+1 : afterCmd+closeBracket]
				afterCmd = afterCmd + closeBracket + 1
			}
		}
		for afterCmd < len(s) && (s[afterCmd] == ' ' || s[afterCmd] == '\t') {
			afterCmd++
		}
		if afterCmd < len(s) && s[afterCmd] == '{' {
			content, afterBrace := extractBracedContent(s, afterCmd)
			if afterBrace != -1 {
				cleanContent := replaceBalancedSqrt(content)
				var replacement string
				if rootDegree == "3" || rootDegree == "cube" {
					replacement = " cube root of " + strings.TrimSpace(cleanContent) + " "
				} else if rootDegree != "" {
					replacement = " " + rootDegree + " root of " + strings.TrimSpace(cleanContent) + " "
				} else {
					replacement = " square root of " + strings.TrimSpace(cleanContent) + " "
				}
				s = s[:idx] + replacement + s[afterBrace:]
				limit--
				continue
			}
		}
		s = s[:idx] + "square root of " + s[afterCmd:]
		limit--
	}
	return s
}

func unwrapMacros(s string) string {
	macros := []string{
		`\text{`, `\textbf{`, `\textit{`, `\mathrm{`, `\mathbf{`, `\mathit{`,
		`\operatorname{`, `\cancel{`, `\boxed{`, `\underline{`, `\overline{`,
		`\displaystyle{`, `\large{`, `\huge{`, `\small{`, `\bold{`,
	}
	for _, m := range macros {
		for {
			idx := strings.Index(s, m)
			if idx == -1 {
				break
			}
			openBrace := idx + len(m) - 1
			content, after := extractBracedContent(s, openBrace)
			if after == -1 {
				break
			}
			s = s[:idx] + " " + content + " " + s[after:]
		}
	}
	return s
}

// GenerateSpokenTranscript converts complex academic markdown, formulas, LaTeX commands,
// chemistry reactions, physics units, and tables into a smooth natural spoken transcript.
func GenerateSpokenTranscript(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	s := text

	s = codeBlockRx.ReplaceAllString(s, " Here is the code implementation. ")
	s = stepPauseRx.ReplaceAllString(s, " Step $1. ")
	s = pedagogicalRx.ReplaceAllString(s, "$1, ")
	s = blockquoteRx.ReplaceAllString(s, "")

	s = spokenEmojiAbbrevReplacer.Replace(s)

	s = tableSeparatorRx.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "|", ", ")

	s = latexEnvRx.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, `\\`, ". ")
	s = strings.ReplaceAll(s, `&=`, " = ")
	s = strings.ReplaceAll(s, `&`, " ")

	s = unwrapMacros(s)

	s = spokenSimpleFracReplacer.Replace(s)
	s = percentageRx.ReplaceAllString(s, "$1 percent")

	s = limWithCondRx.ReplaceAllStringFunc(s, func(m string) string {
		sub := limWithCondRx.FindStringSubmatch(m)
		if len(sub) > 1 {
			cond := strings.ReplaceAll(sub[1], `\to`, " approaches ")
			cond = strings.ReplaceAll(cond, `\rightarrow`, " approaches ")
			cond = strings.ReplaceAll(cond, "→", " approaches ")
			return "limit as " + cond + " of "
		}
		return "limit of "
	})
	s = strings.ReplaceAll(s, `\lim`, "limit of ")

	s = intDefiniteRx.ReplaceAllString(s, "definite integral from $1 to $2 of ")
	s = intSingleDefRx.ReplaceAllString(s, "definite integral from $1 to $2 of ")
	s = spokenIntegralReplacer.Replace(s)

	s = sumDefiniteRx.ReplaceAllString(s, "summation from $1 to $2 of ")
	s = sumSingleDefRx.ReplaceAllString(s, "summation from $1 to $2 of ")
	s = spokenSumReplacer.Replace(s)

	s = replaceBalancedFrac(s)
	s = replaceBalancedSqrt(s)

	s = squaredRx.ReplaceAllString(s, "$1 squared")
	s = cubedRx.ReplaceAllString(s, "$1 cubed")
	s = powerRx.ReplaceAllString(s, "$1 to the power $2")
	s = powerSingleRx.ReplaceAllString(s, "$1 to the power $2")

	s = heatRx.ReplaceAllString(s, " reacts under heat to form ")
	s = spokenChemPhysReplacer.Replace(s)
	s = subscriptRx.ReplaceAllString(s, "$1 $2")

	s = vecSpokenRx.ReplaceAllString(s, "vector $1 ")
	s = spokenUnitVecReplacer.Replace(s)

	s = bigONlogNRx.ReplaceAllString(s, "O of N log N linearithmic time")
	s = bigOComplexRx.ReplaceAllString(s, "O of log N logarithmic time")
	s = bigO1Rx.ReplaceAllString(s, "O of 1 constant time")
	s = bigONRx.ReplaceAllString(s, "O of N linear time")
	s = bigON2Rx.ReplaceAllString(s, "O of N squared quadratic time")
	s = bigO2nRx.ReplaceAllString(s, "O of 2 to the power n exponential time")
	s = bigONFactRx.ReplaceAllString(s, "O of n factorial time")

	s = accelUnitRx.ReplaceAllString(s, " meters per second squared ")
	s = speedUnitRx.ReplaceAllString(s, " meters per second ")
	s = spokenSIUnitReplacer.Replace(s)

	s = wordCmdRx.ReplaceAllStringFunc(s, func(match string) string {
		word := match[1:]
		switch word {
		case "alpha", "beta", "gamma", "delta", "epsilon", "theta", "lambda", "mu", "pi", "sigma", "tau", "omega", "phi", "psi":
			return word + " "
		case "leq", "le":
			return " is less than or equal to "
		case "geq", "ge":
			return " is greater than or equal to "
		case "neq", "ne":
			return " is not equal to "
		case "pm":
			return " plus or minus "
		case "mp":
			return " minus or plus "
		case "times", "cdot":
			return " times "
		case "div":
			return " divided by "
		case "approx":
			return " is approximately equal to "
		case "equiv":
			return " is equivalent to "
		case "propto":
			return " is directly proportional to "
		case "infty", "inf":
			return " infinity "
		case "to", "rightarrow":
			return " approaches "
		case "leftarrow":
			return " from "
		case "Rightarrow", "implies":
			return " implies that "
		case "therefore":
			return " therefore, "
		case "because":
			return " because "
		case "degree", "circ":
			return " degrees "
		case "hat":
			return " unit vector "
		case "vec":
			return " vector "
		case "nabla":
			return " del "
		case "partial":
			return " partial derivative of "
		case "text", "mathrm", "mathbf", "displaystyle", "left", "right":
			return ""
		default:
			return word + " "
		}
	})

	s = headerRx.ReplaceAllString(s, " ")
	s = bulletRx.ReplaceAllString(s, " ")
	s = numberedListRx.ReplaceAllString(s, ". Step $1. ")
	s = boldRx.ReplaceAllString(s, " $1 ")
	s = italicRx.ReplaceAllString(s, " $1 ")
	s = strikethroughRx.ReplaceAllString(s, " $1 ")
	s = inlineCodeRx.ReplaceAllString(s, " $1 ")
	s = htmlTagRx.ReplaceAllString(s, " ")
	s = katexDelimiterRx.ReplaceAllString(s, " ")

	s = spokenStrictStripReplacer.Replace(s)

	s = multiSpaceRx.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, " .", ".")
	s = strings.ReplaceAll(s, " ,", ",")
	s = multiDotRx.ReplaceAllString(s, ". ")
	s = multiCommaRx.ReplaceAllString(s, ", ")
	s = leadingPunct.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

// ExtractSpokenSummary extracts a 1-3 sentence spoken summary (max 350 chars).
func ExtractSpokenSummary(text string) string {
	full := GenerateSpokenTranscript(text)
	if full == "" || len(full) <= 350 {
		return full
	}
	sub := full[:350]
	if lastPeriod := strings.LastIndexAny(sub, ".!?"); lastPeriod > 100 {
		return strings.TrimSpace(sub[:lastPeriod+1])
	}
	return strings.TrimSpace(sub) + "..."
}

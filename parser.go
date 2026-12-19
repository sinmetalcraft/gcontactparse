package gcontactparse

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	reLeadingTag     = regexp.MustCompile(`^\s*\[([^\]]+)\]\s*`)
	reBillingID      = regexp.MustCompile(`\b[0-9A-F]{6}-[0-9A-F]{6}-[0-9A-F]{6}\b`)
	reProjectID      = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?:)?[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	reParenNumber    = regexp.MustCompile(`\s*\(\d{6,15}\)\s*$`)
	reBulletPrefix   = regexp.MustCompile(`^\s*[-*•・]\s+`)
	reFootnoteLine   = regexp.MustCompile(`^\s*\[\d+\]\s*$`)
	reFootnoteInline = regexp.MustCompile(`^\s*\[\d+\]\s+(https?://\S+)`)
	reInlineURL      = regexp.MustCompile(`https?://[^\s<>)"'\]]+`)
	reDateEN         = regexp.MustCompile(`\b(?:Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|Jun(?:e)?|Jul(?:y)?|Aug(?:ust)?|Sep(?:tember)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?)\s+(?:\d{1,2},\s+)?20\d{2}\b`)
	reDateJA         = regexp.MustCompile(`20\d{2}\s*年\s*\d{1,2}\s*月(?:\s*\d{1,2}\s*日)?`)
	reJapaneseChar   = regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`)
	reProjectKVLine  = regexp.MustCompile(`(?i)^(?:project\s+ids?|プロジェクト\s*id)\s*[:：]\s*(.+)$`)
	reBillingKVLine  = regexp.MustCompile(`(?i)^[-*•・]?\s*(?:billing\s+account(?:\s+id)?|請求先アカウント(?:\s*id)?)\s*[:：]\s*(.+)$`)
	reProjectIntroEN = regexp.MustCompile(`(?i)(?:affected\s+projects?(?:\s+associated\s+with\s+your\s+account)?\s+are\s+listed\s+below|affected\s+projects?\s*:|impacted\s+projects?\s*:|in\s+the\s+following\s+projects?\s*:|the\s+following\s+projects?\b)`)
	reProjectIntroJA = regexp.MustCompile(`(?:影響を受けるプロジェクト(?:は以下のとおりです|は次のとおりです|一覧)|(?:対象|該当する)プロジェクト(?:は以下のとおりです|は次のとおりです)|(?:次の|以下の)プロジェクトで)`)
)

// Parse parses a single RawEmail into a structured ParsedNotification.
func Parse(email RawEmail) (*ParsedNotification, error) {
	subject := normalizeSubject(email.Subject)
	tags, cleanSubject, isReminder, isCorrection := parseSubjectTags(subject)

	rawText := normalizeRawText(email.TextBody)
	if rawText == "" && email.HTMLBody != "" {
		rawText = normalizeRawText(htmlToPlainText(email.HTMLBody))
	}

	lang := detectLanguage(cleanSubject, rawText)
	category, categories, categorySource := classifyCategory(email, rawText, tags, cleanSubject)

	links := extractLinks(rawText)
	projects, projectGroups, billingFromProj := extractProjects(rawText)
	billingAccounts := extractBillingAccounts(rawText, billingFromProj)
	content := extractContent(cleanSubject, rawText, links)

	if projects == nil {
		projects = []string{}
	}

	return &ParsedNotification{
		MessageID:       email.ID,
		Subject:         subject,
		CleanSubject:    cleanSubject,
		From:            strings.TrimSpace(email.From),
		Date:            email.Date,
		Language:        lang,
		Category:        category,
		Categories:      categories,
		CategorySource:  categorySource,
		SubjectTags:     tags,
		IsReminder:      isReminder,
		IsCorrection:    isCorrection,
		Content:         content,
		Projects:        projects,
		ProjectGroups:   projectGroups,
		BillingAccounts: billingAccounts,
	}, nil
}

// ParseAll parses a slice of RawEmail values.
func ParseAll(emails []RawEmail) ([]*ParsedNotification, error) {
	out := make([]*ParsedNotification, 0, len(emails))
	for _, e := range emails {
		n, err := Parse(e)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

func normalizeSubject(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

func parseSubjectTags(subject string) (tags []string, clean string, isReminder, isCorrection bool) {
	rest := subject
	for {
		m := reLeadingTag.FindStringSubmatchIndex(rest)
		if m == nil {
			break
		}
		tag := strings.TrimSpace(rest[m[2]:m[3]])
		if tag != "" {
			tags = append(tags, tag)
			tl := strings.ToLower(tag)
			if tl == "reminder" || tag == "リマインダー" {
				isReminder = true
			}
			if tl == "correction" || tag == "訂正" {
				isCorrection = true
			}
		}
		rest = rest[m[1]:]
	}
	clean = strings.TrimSpace(rest)
	return tags, clean, isReminder, isCorrection
}

func normalizeRawText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return strings.TrimSpace(s)
}

func detectLanguage(subject, body string) string {
	if reJapaneseChar.MatchString(subject) {
		return "ja"
	}
	sample := body
	if len(sample) > 600 {
		sample = sample[:600]
	}
	// Check proportion of Japanese characters to ignore the single "こちらのメールの翻訳版..." notice on English emails.
	jaCount := len(reJapaneseChar.FindAllString(sample, -1))
	if jaCount > 40 && !strings.Contains(sample, "Hello ") {
		return "ja"
	}
	return "en"
}

func extractLinks(rawText string) []string {
	lines := strings.Split(rawText, "\n")
	var urls []string
	seen := make(map[string]bool)

	addURL := func(u string) {
		u = strings.TrimRight(u, ".,;:)>]\"'")
		if u == "" || seen[u] || isBoilerplateURL(u) {
			return
		}
		seen[u] = true
		urls = append(urls, u)
	}

	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if m := reFootnoteInline.FindStringSubmatch(trimmed); len(m) == 2 {
			addURL(m[1])
			continue
		}
		if reFootnoteLine.MatchString(trimmed) && i+1 < len(lines) {
			next := strings.TrimSpace(lines[i+1])
			if strings.HasPrefix(next, "http://") || strings.HasPrefix(next, "https://") {
				addURL(next)
				i++
				continue
			}
		}
		for _, u := range reInlineURL.FindAllString(trimmed, -1) {
			addURL(u)
		}
	}
	return urls
}

func isBoilerplateURL(u string) bool {
	lu := strings.ToLower(u)
	return strings.Contains(lu, "github.com/googlecloudplatform") ||
		strings.Contains(lu, "linkedin.com/") ||
		strings.Contains(lu, "twitter.com/") ||
		strings.Contains(lu, "x.com/") ||
		lu == "https://console.cloud.google.com/" ||
		lu == "https://console.cloud.google.com" ||
		lu == "https://cloud.google.com/docs/" ||
		lu == "https://cloud.google.com/docs" ||
		lu == "https://support.google.com/" ||
		lu == "https://support.google.com"
}

func extractBillingAccounts(rawText string, extra []string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(id string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	for _, id := range extra {
		add(id)
	}
	for _, id := range reBillingID.FindAllString(rawText, -1) {
		add(id)
	}
	return out
}

func extractProjects(rawText string) ([]string, []ProjectGroup, []string) {
	lines := strings.Split(rawText, "\n")

	var allProjects []string
	seenProjects := make(map[string]bool)
	var groups []ProjectGroup
	var billingAccounts []string
	seenBilling := make(map[string]bool)

	addBilling := func(id string) {
		if id != "" && !seenBilling[id] {
			seenBilling[id] = true
			billingAccounts = append(billingAccounts, id)
		}
	}
	addProject := func(id string, currentGroup *ProjectGroup) {
		if !seenProjects[id] {
			seenProjects[id] = true
			allProjects = append(allProjects, id)
		}
		if currentGroup != nil {
			for _, existing := range currentGroup.Projects {
				if existing == id {
					return
				}
			}
			currentGroup.Projects = append(currentGroup.Projects, id)
		}
	}

	// Pass 1: Explicit key-value lines like "Project ID: example-project-1" anywhere in body.
	for _, ln := range lines {
		trimmed := strings.TrimSpace(ln)
		if m := reProjectKVLine.FindStringSubmatch(trimmed); len(m) == 2 {
			for _, id := range parseProjectIDsFromLine(m[1]) {
				addProject(id, nil)
			}
		}
	}

	// Pass 2: Affected-project list sections.
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" {
			continue
		}
		if !isProjectListIntro(trimmed) {
			continue
		}

		// Verify that at least one project ID follows within a reasonable lookahead window
		// so prose sentences like "現時点で以下のプロジェクトに依存している..." don't falsely trigger.
		if !hasUpcomingProjectID(lines, i+1, 10) {
			continue
		}

		var currentGroup *ProjectGroup
		startedIDs := false
		skippedIntroCont := 0

		j := i + 1
		for ; j < len(lines); j++ {
			s := strings.TrimSpace(lines[j])
			if s == "" {
				continue
			}
			if isSectionStopHeading(s) || reFootnoteLine.MatchString(s) || reFootnoteInline.MatchString(s) {
				break
			}

			// Interleaved billing account line, e.g. "- Billing Account: 012345-6789AB-CDEF01".
			if m := reBillingKVLine.FindStringSubmatch(s); len(m) == 2 {
				for _, bid := range reBillingID.FindAllString(m[1], -1) {
					addBilling(bid)
				}
				continue
			}

			// Check for project ID(s) on this line.
			if ids := parseProjectIDsFromLine(s); len(ids) > 0 {
				startedIDs = true
				for _, id := range ids {
					addProject(id, currentGroup)
				}
				continue
			}

			// Allow wrapped continuation of the intro sentence before the first ID or group heading
			// (e.g. "have enabled the App Optimize API:" or "Memcached インスタンスが有効になっています。").
			if !startedIDs && currentGroup == nil && skippedIntroCont < 2 && isIntroContinuation(s) {
				skippedIntroCont++
				continue
			}

			// Check if this is a group subheading (e.g. "Gemini 2.5 Flash", "Gemini 2.5 Pro")
			// followed by project IDs.
			if isPotentialGroupHeading(s) && hasUpcomingProjectID(lines, j+1, 5) {
				if currentGroup != nil && len(currentGroup.Projects) > 0 {
					groups = append(groups, *currentGroup)
				}
				currentGroup = &ProjectGroup{Name: s}
				continue
			}

			// Otherwise we have exited the project list block (e.g., hit a prose paragraph).
			break
		}

		if currentGroup != nil && len(currentGroup.Projects) > 0 {
			groups = append(groups, *currentGroup)
		}
		i = j - 1
	}

	return allProjects, groups, billingAccounts
}

func isProjectListIntro(line string) bool {
	return reProjectIntroEN.MatchString(line) || reProjectIntroJA.MatchString(line)
}

func isIntroContinuation(line string) bool {
	if isSectionStopHeading(line) {
		return false
	}
	return strings.HasSuffix(line, ":") ||
		strings.HasSuffix(line, "：") ||
		strings.HasSuffix(line, "。")
}

func hasUpcomingProjectID(lines []string, start, maxNonEmpty int) bool {
	nonEmpty := 0
	for k := start; k < len(lines) && nonEmpty < maxNonEmpty; k++ {
		s := strings.TrimSpace(lines[k])
		if s == "" {
			continue
		}
		if isSectionStopHeading(s) || reFootnoteLine.MatchString(s) || reFootnoteInline.MatchString(s) {
			return false
		}
		nonEmpty++
		if reBillingKVLine.MatchString(s) {
			continue
		}
		if len(parseProjectIDsFromLine(s)) > 0 {
			return true
		}
	}
	return false
}

func isPotentialGroupHeading(line string) bool {
	if isSectionStopHeading(line) {
		return false
	}
	if utf8.RuneCountInString(line) > 64 {
		return false
	}
	if strings.HasSuffix(line, ".") || strings.HasSuffix(line, "。") ||
		strings.HasSuffix(line, "?") || strings.HasSuffix(line, "？") ||
		strings.HasSuffix(line, "!") {
		return false
	}
	if strings.Contains(line, "http://") || strings.Contains(line, "https://") {
		return false
	}
	return true
}

func parseProjectIDsFromLine(line string) []string {
	s := reBulletPrefix.ReplaceAllString(strings.TrimSpace(line), "")
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}

	// Single project ID, optionally with project number in parentheses: "my-proj-1 (123456789012)".
	single := strings.TrimSpace(reParenNumber.ReplaceAllString(s, ""))
	if isValidProjectID(single) {
		return []string{single}
	}

	// Comma-separated project IDs on a single line: "proj-one, proj-two, proj-three".
	if strings.Contains(s, ",") {
		parts := strings.Split(s, ",")
		var ids []string
		for _, p := range parts {
			cand := strings.TrimSpace(reParenNumber.ReplaceAllString(strings.TrimSpace(p), ""))
			if cand == "" {
				continue
			}
			if !isValidProjectID(cand) {
				return nil
			}
			ids = append(ids, cand)
		}
		if len(ids) > 0 {
			return ids
		}
	}

	return nil
}

var nonProjectStopwords = map[string]bool{
	"support":       true,
	"console":       true,
	"documentation": true,
	"overview":      true,
	"details":       true,
	"billing":       true,
	"pricing":       true,
	"summary":       true,
	"timeline":      true,
	"timelines":     true,
	"resources":     true,
	"actions":       true,
	"impact":        true,
	"changes":       true,
	"updates":       true,
	"projects":      true,
	"accounts":      true,
	"thanks":        true,
}

func isValidProjectID(s string) bool {
	if len(s) < 6 || len(s) > 64 {
		return false
	}
	if nonProjectStopwords[s] {
		return false
	}
	// Reject billing account IDs or uppercase strings.
	if reBillingID.MatchString(s) {
		return false
	}
	return reProjectID.MatchString(s)
}

func isSectionStopHeading(line string) bool {
	l := strings.ToLower(strings.TrimSpace(line))
	// Normalize curly apostrophes for matching.
	l = strings.ReplaceAll(l, "’", "'")
	switch {
	case l == "we are here to help",
		l == "we're here to help",
		l == "what you need to do",
		l == "what you need to know",
		l == "additional information",
		l == "additional resources",
		l == "need more information?",
		l == "documentation",
		l == "support",
		strings.HasPrefix(l, "thanks for choosing"),
		strings.HasPrefix(l, "thank you for choosing"),
		strings.HasPrefix(l, "thanks,"),
		strings.HasPrefix(l, "sincerely,"),
		strings.HasPrefix(l, "– the google cloud"),
		strings.HasPrefix(l, "- the google cloud"),
		strings.HasPrefix(l, "© "),
		strings.Contains(l, "google llc"):
		return true
	}

	switch strings.TrimSpace(line) {
	case "お問い合わせ",
		"サポートのご案内",
		"各種リソースのご案内",
		"ご対応のお願い",
		"ご注意いただきたい点",
		"ドキュメント",
		"サポート":
		return true
	}
	if strings.HasPrefix(line, "今後とも") ||
		strings.HasPrefix(line, "– Google Cloud") ||
		strings.HasPrefix(line, "- Google Cloud") {
		return true
	}
	return false
}

func extractContent(cleanSubject, rawText string, links []string) Content {
	bodyLines := stripBoilerplate(strings.Split(rawText, "\n"))
	body := unwrapLines(bodyLines)

	summary, know, todo := extractSections(bodyLines)
	deadlines := extractDeadlines(cleanSubject + "\n" + body)

	return Content{
		Summary:           summary,
		WhatYouNeedToKnow: know,
		WhatYouNeedToDo:   todo,
		Deadlines:         deadlines,
		Body:              body,
		Links:             links,
	}
}

func stripBoilerplate(lines []string) []string {
	// Trim leading header chrome (preheader nav items like "Google Cloud Platform", "MY CONSOLE", "コンソール").
	start := 0
	for i := 0; i < len(lines) && i < 20; i++ {
		s := strings.TrimSpace(lines[i])
		if s == "" {
			continue
		}
		if isHeaderChrome(s) {
			start = i + 1
			continue
		}
		// If we see a greeting right after preheader/chrome, keep from the greeting or right after chrome.
		if isGreetingLine(s) {
			start = i + 1
			break
		}
	}

	// Trim trailing footer (signature, nav links, footnote URLs, copyright, MSA disclaimer).
	end := len(lines)
	for i := start; i < len(lines); i++ {
		s := strings.TrimSpace(lines[i])
		if isFooterStart(s) {
			end = i
			break
		}
	}

	// Remove standalone translation-notice paragraph at top of English emails sent to JA accounts.
	trimmed := lines[start:end]
	trimmed = dropLeadingTranslationNotice(trimmed)

	// Trim leading/trailing blank lines.
	for len(trimmed) > 0 && strings.TrimSpace(trimmed[0]) == "" {
		trimmed = trimmed[1:]
	}
	for len(trimmed) > 0 && strings.TrimSpace(trimmed[len(trimmed)-1]) == "" {
		trimmed = trimmed[:len(trimmed)-1]
	}
	return trimmed
}

func isHeaderChrome(s string) bool {
	switch strings.ToLower(s) {
	case "google cloud platform",
		"google cloud",
		"google logo",
		"my console",
		"open console",
		"console",
		"コンソール":
		return true
	}
	return false
}

func isGreetingLine(s string) bool {
	if strings.HasPrefix(s, "Hello ") && strings.HasSuffix(s, ",") && len(s) < 60 {
		return true
	}
	if strings.HasPrefix(s, "Hi ") && strings.HasSuffix(s, ",") && len(s) < 60 {
		return true
	}
	if strings.HasSuffix(s, " 様") && utf8.RuneCountInString(s) < 30 {
		return true
	}
	return false
}

func isFooterStart(s string) bool {
	l := strings.ToLower(s)
	l = strings.ReplaceAll(l, "’", "'")
	switch {
	case strings.HasPrefix(l, "– the google cloud"),
		strings.HasPrefix(l, "- the google cloud"),
		strings.HasPrefix(s, "– Google Cloud チーム"),
		strings.HasPrefix(s, "- Google Cloud チーム"),
		strings.HasPrefix(l, "© 20"),
		strings.Contains(l, "google llc 1600"),
		strings.HasPrefix(l, "you've received this mandatory service announcement"),
		strings.HasPrefix(l, "you have received this mandatory service announcement"),
		strings.HasPrefix(s, "このメールは google cloud やアカウントの重要な変更"),
		strings.HasPrefix(s, "このメールは Google Cloud やアカウントの重要な変更"),
		l == "view budget details",
		l == "documentation",
		l == "support",
		s == "ドキュメント",
		s == "サポート",
		reFootnoteLine.MatchString(s),
		reFootnoteInline.MatchString(s):
		return true
	}
	return false
}

func dropLeadingTranslationNotice(lines []string) []string {
	// Some English MSA emails start with a 2-3 line Japanese notice saying a translated version will arrive soon.
	i := 0
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i < len(lines) && strings.Contains(lines[i], "こちらのメールの翻訳版") {
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
			i++
		}
		for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
			i++
		}
		// If followed by greeting ("Hello ...,"), skip that too.
		if i < len(lines) && isGreetingLine(strings.TrimSpace(lines[i])) {
			i++
		}
		return lines[i:]
	}
	return lines
}

func extractSections(lines []string) (summary, know, todo string) {
	type secKind int
	const (
		secLead secKind = iota
		secKnow
		secTodo
		secOther
	)

	cur := secLead
	var leadLines, knowLines, todoLines []string

	for _, ln := range lines {
		s := strings.TrimSpace(ln)
		switch normalizeHeadingKey(s) {
		case "what you need to know", "ご注意いただきたい点":
			cur = secKnow
			continue
		case "what you need to do", "ご対応のお願い":
			cur = secTodo
			continue
		case "we are here to help", "we're here to help",
			"お問い合わせ", "サポートのご案内", "各種リソースのご案内",
			"impacted customers/accounts:", "impacted accounts:",
			"影響を受けるお客様 / アカウント:",
			"your affected projects are listed below:",
			"影響を受けるプロジェクトは以下のとおりです。":
			cur = secOther
			continue
		}

		switch cur {
		case secLead:
			leadLines = append(leadLines, ln)
		case secKnow:
			knowLines = append(knowLines, ln)
		case secTodo:
			todoLines = append(todoLines, ln)
		}
	}

	return unwrapLines(leadLines), unwrapLines(knowLines), unwrapLines(todoLines)
}

func normalizeHeadingKey(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "’", "'")
	return strings.ToLower(s)
}

// unwrapLines joins hard-wrapped prose lines inside paragraphs while preserving
// paragraph breaks, bullet items, and standalone list/project lines.
func unwrapLines(lines []string) string {
	var paragraphs []string
	var cur strings.Builder
	var prevLine string

	flush := func() {
		if cur.Len() > 0 {
			paragraphs = append(paragraphs, strings.TrimSpace(cur.String()))
			cur.Reset()
		}
		prevLine = ""
	}

	for _, raw := range lines {
		s := strings.TrimSpace(raw)
		if s == "" {
			flush()
			continue
		}

		// Keep bullets and project IDs on their own lines.
		isBullet := reBulletPrefix.MatchString(raw) || isNumberedListItem(s)
		isProj := len(parseProjectIDsFromLine(s)) > 0
		if isBullet || isProj {
			flush()
			cur.WriteString(s)
			prevLine = s
			if isProj {
				flush()
			}
			continue
		}

		if cur.Len() == 0 {
			cur.WriteString(s)
			prevLine = s
			continue
		}

		// Decide whether to join without space (CJK-to-CJK wrap) or with a single space.
		if needsNoSpaceBetween(prevLine, s) {
			cur.WriteString(s)
		} else {
			cur.WriteByte(' ')
			cur.WriteString(s)
		}
		prevLine = s
	}
	flush()

	return strings.Join(paragraphs, "\n\n")
}

func isNumberedListItem(s string) bool {
	if len(s) < 3 {
		return false
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i > 0 && i < len(s)-1 && s[i] == '.' && s[i+1] == ' '
}

func needsNoSpaceBetween(prev, next string) bool {
	lastRune, _ := utf8.DecodeLastRuneInString(prev)
	firstRune, _ := utf8.DecodeRuneInString(next)
	return isCJK(lastRune) && isCJK(firstRune)
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) ||
		(r >= 0x3000 && r <= 0x303F) || // CJK punctuation
		(r >= 0xFF00 && r <= 0xFFEF) // Fullwidth forms
}

func extractDeadlines(text string) []string {
	var out []string
	seen := make(map[string]bool)
	add := func(d string) {
		norm := strings.Join(strings.Fields(d), " ")
		if norm == "" || seen[norm] {
			return
		}
		seen[norm] = true
		out = append(out, norm)
	}

	for _, m := range reDateEN.FindAllString(text, -1) {
		add(m)
	}
	for _, m := range reDateJA.FindAllString(text, -1) {
		// Normalize spaces inside Japanese dates like "2027 年 2 月 1 日" -> "2027年2月1日".
		compact := strings.ReplaceAll(m, " ", "")
		add(compact)
	}
	return out
}

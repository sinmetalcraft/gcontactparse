package gcontactparse

import (
	"regexp"
	"strings"
)

// Category represents a Google Cloud Essential Contacts notification category.
// See: https://docs.cloud.google.com/resource-manager/docs/managing-notification-contacts#notification-categories
type Category string

const (
	CategoryAll                Category = "ALL"
	CategoryBilling            Category = "BILLING"
	CategoryLegal              Category = "LEGAL"
	CategoryProductUpdates     Category = "PRODUCT_UPDATES"
	CategorySecurity           Category = "SECURITY"
	CategorySuspension         Category = "SUSPENSION"
	CategoryTechnical          Category = "TECHNICAL"
	CategoryTechnicalIncidents Category = "TECHNICAL_INCIDENTS"
	CategoryUnknown            Category = "UNKNOWN"
)

// CategorySource explains how Category was determined.
const (
	CategorySourceFooterEssentialContact = "footer_essential_contact"
	CategorySourceSenderBillingAlert     = "sender_billing_alert"
	CategorySourceSubjectTag             = "subject_tag"
	CategorySourceContentHeuristic       = "content_heuristic"
	CategorySourceUnknown                = "unknown"
)

var (
	reEssentialContactEN = regexp.MustCompile(`(?i)as the listed\s+(.+?)\s+Essential Contact`)
	reEssentialContactJA = regexp.MustCompile(`重要な連絡先[（(]([^）)]+)[）)]`)
)

// classifyCategory determines the primary Essential Contacts category and all applicable categories.
func classifyCategory(email RawEmail, rawText string, subjectTags []string, cleanSubject string) (Category, []Category, string) {
	// 1. Explicit Essential Contacts notice in email footer/body (highest confidence).
	if cats := extractEssentialContactCategories(rawText); len(cats) > 0 {
		primary := cats[0]
		if tagCat := categoryFromSubjectTags(subjectTags, cleanSubject, rawText); tagCat != CategoryUnknown {
			for _, c := range cats {
				if c == tagCat {
					primary = c
					break
				}
			}
		}
		return primary, cats, CategorySourceFooterEssentialContact
	}

	// 2. Google Cloud Billing Alerts (budget alerts, etc.).
	fromLower := strings.ToLower(email.From)
	if strings.Contains(fromLower, "billing alert") ||
		strings.Contains(rawText, "Billing Budget Alert") ||
		strings.Contains(strings.ToLower(cleanSubject), "of budget reached") {
		return CategoryBilling, []Category{CategoryBilling}, CategorySourceSenderBillingAlert
	}

	// 3. Explicit category tags in subject.
	if cat, explicit := explicitCategoryFromTags(subjectTags); explicit {
		return cat, []Category{cat}, CategorySourceSubjectTag
	}

	// 4. Action / urgency tags combined with subject & body content heuristics.
	if cat := categoryFromContentHeuristic(subjectTags, cleanSubject, rawText); cat != CategoryUnknown {
		return cat, []Category{cat}, CategorySourceContentHeuristic
	}

	return CategoryUnknown, nil, CategorySourceUnknown
}

func extractEssentialContactCategories(rawText string) []Category {
	normalized := collapseWhitespace(rawText)

	var phrase string
	if m := reEssentialContactEN.FindStringSubmatch(normalized); len(m) == 2 {
		phrase = m[1]
	} else if m := reEssentialContactJA.FindStringSubmatch(normalized); len(m) == 2 {
		phrase = m[1]
	} else {
		return nil
	}

	return parseEssentialContactPhrase(phrase)
}

func parseEssentialContactPhrase(phrase string) []Category {
	lower := strings.ToLower(phrase)
	type matcher struct {
		needle string
		cat    Category
	}
	// Check more specific multi-word phrases before shorter substrings.
	matchers := []matcher{
		{"technical incidents", CategoryTechnicalIncidents},
		{"技術的インシデント", CategoryTechnicalIncidents},
		{"product updates", CategoryProductUpdates},
		{"プロダクトの更新情報", CategoryProductUpdates},
		{"プロダクト アップデート", CategoryProductUpdates},
		{"billing", CategoryBilling},
		{"課金", CategoryBilling},
		{"請求", CategoryBilling},
		{"legal", CategoryLegal},
		{"法務", CategoryLegal},
		{"security", CategorySecurity},
		{"セキュリティ", CategorySecurity},
		{"suspension", CategorySuspension},
		{"停止", CategorySuspension},
		{"technical", CategoryTechnical},
		{"技術", CategoryTechnical},
	}

	type foundPos struct {
		pos int
		cat Category
	}
	var found []foundPos
	seen := make(map[Category]bool)

	// Track consumed ranges so "technical incidents" doesn't also match "technical".
	covered := make([]bool, len(lower))

	for _, m := range matchers {
		idx := strings.Index(lower, m.needle)
		if idx < 0 {
			continue
		}
		alreadyCovered := false
		for i := idx; i < idx+len(m.needle); i++ {
			if covered[i] {
				alreadyCovered = true
				break
			}
		}
		if alreadyCovered {
			continue
		}
		for i := idx; i < idx+len(m.needle); i++ {
			covered[i] = true
		}
		if !seen[m.cat] {
			seen[m.cat] = true
			found = append(found, foundPos{pos: idx, cat: m.cat})
		}
	}

	if len(found) == 0 && (strings.Contains(lower, "all") || strings.Contains(lower, "すべて")) {
		return []Category{CategoryAll}
	}

	// Preserve left-to-right order from the email text.
	for i := 0; i < len(found); i++ {
		for j := i + 1; j < len(found); j++ {
			if found[j].pos < found[i].pos {
				found[i], found[j] = found[j], found[i]
			}
		}
	}

	cats := make([]Category, 0, len(found))
	for _, f := range found {
		cats = append(cats, f.cat)
	}
	return cats
}

func explicitCategoryFromTags(tags []string) (Category, bool) {
	for _, tag := range tags {
		t := strings.ToLower(strings.TrimSpace(tag))
		switch {
		case strings.Contains(t, "pricing") ||
			strings.Contains(t, "billing") ||
			strings.Contains(t, "料金") ||
			strings.Contains(t, "請求") ||
			strings.Contains(t, "課金") ||
			strings.Contains(t, "お支払い"):
			return CategoryBilling, true

		case strings.Contains(t, "legal") ||
			strings.Contains(t, "法的") ||
			strings.Contains(t, "法務"):
			return CategoryLegal, true

		case strings.Contains(t, "security") ||
			strings.Contains(t, "セキュリティ"):
			return CategorySecurity, true

		case strings.Contains(t, "suspension") ||
			strings.Contains(t, "停止"):
			return CategorySuspension, true

		case strings.Contains(t, "incident") ||
			strings.Contains(t, "outage") ||
			strings.Contains(t, "インシデント") ||
			strings.Contains(t, "障害"):
			return CategoryTechnicalIncidents, true

		case strings.Contains(t, "product update") ||
			strings.Contains(t, "プロダクト アップデート") ||
			strings.Contains(t, "プロダクトの最新情報") ||
			strings.Contains(t, "プロダクトの更新"):
			return CategoryProductUpdates, true
		}
	}
	return CategoryUnknown, false
}

func categoryFromSubjectTags(tags []string, cleanSubject, rawText string) Category {
	if cat, ok := explicitCategoryFromTags(tags); ok {
		return cat
	}
	return categoryFromContentHeuristic(tags, cleanSubject, rawText)
}

func categoryFromContentHeuristic(tags []string, cleanSubject, rawText string) Category {
	subjLower := strings.ToLower(cleanSubject)
	// Focus heuristic signals on the subject + first part of body to avoid footer false positives.
	bodyLead := rawText
	if len(bodyLead) > 2500 {
		bodyLead = bodyLead[:2500]
	}
	leadLower := strings.ToLower(bodyLead)

	// Suspension signals (urgent account/project suspension).
	if containsAny(subjLower,
		"suspended", "suspension", "will be suspended", "policy violation", "abuse",
		"停止されました", "一時停止", "アカウントの停止", "プロジェクトの停止", "ポリシー違反",
	) {
		return CategorySuspension
	}

	// Security signals.
	if containsAny(subjLower,
		"security", "vulnerability", "cve-", "critical security", "compromised", "unauthorized",
		"セキュリティ", "脆弱性", "不正アクセス",
	) {
		return CategorySecurity
	}

	// Technical incidents / outages.
	if containsAny(subjLower,
		"service disruption", "outage", "incident", "service issue",
		"障害のお知らせ", "サービス障害", "インシデント",
	) {
		return CategoryTechnicalIncidents
	}

	// Legal signals.
	if containsAny(subjLower,
		"terms of service", "service specific terms", "legal", "privacy policy", "subprocessor",
		"利用規約", "法的", "サービス固有の規約", "ガイドライン",
	) {
		if containsAny(subjLower, "subprocessor") {
			return CategoryProductUpdates
		}
		return CategoryLegal
	}

	// Billing / pricing / entitlement signals.
	if containsAny(subjLower,
		"billing", "pricing", "price ", "invoice", "payment", "budget", "sku ", "free tier", "entitlement",
		"請求", "料金", "課金", "無料枠", "利用資格", "お支払い",
	) {
		return CategoryBilling
	}

	// If the email has an action/urgency tag (Action Required, Action Advised, Act Now, 要対応, ご対応のお願い, 推奨処理),
	// check strong body signals for billing/security/suspension, otherwise default to TECHNICAL.
	if hasActionTag(tags) {
		if containsAny(leadLower, "account suspension", "project will be suspended", "アカウントが停止") {
			return CategorySuspension
		}
		if containsAny(leadLower, "security vulnerability", "critical security fix", "セキュリティ脆弱性") {
			return CategorySecurity
		}
		if containsAny(leadLower, "billing account", "invoiced cloud billing", "請求先アカウント") &&
			containsAny(leadLower, "billing", "pricing", "charge", "entitlement", "料金", "課金", "利用資格") &&
			!containsAny(subjLower, "snapshot", "dns", "iam", "bigquery", "kubernetes", "memorystore", "gsutil", "cloud build") {
			return CategoryBilling
		}
		return CategoryTechnical
	}

	// Fallback check on lead body when no subject tags were present.
	if containsAny(leadLower, "mandatory service announcement", "google cloud やアカウントの重要な変更") {
		if containsAny(leadLower, "security", "セキュリティ") {
			return CategorySecurity
		}
		if containsAny(leadLower, "billing", "pricing", "料金", "請求") {
			return CategoryBilling
		}
		return CategoryTechnical
	}

	return CategoryUnknown
}

func hasActionTag(tags []string) bool {
	for _, tag := range tags {
		t := strings.ToLower(strings.TrimSpace(tag))
		switch {
		case strings.Contains(t, "action required"),
			strings.Contains(t, "action advised"),
			strings.Contains(t, "act now"),
			strings.Contains(t, "要対応"),
			strings.Contains(t, "ご対応のお願い"),
			strings.Contains(t, "推奨処理"):
			return true
		}
	}
	return false
}

func containsAny(s string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

func collapseWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

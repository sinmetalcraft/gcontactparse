package gcontactparse

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParse_FooterEssentialContacts_SingleAndMulti(t *testing.T) {
	t.Run("single Security Essential Contact", func(t *testing.T) {
		email := RawEmail{
			ID:      "msg-sec-1",
			Subject: "[Act Now] How Google Cloud will communicate critical security fixes",
			From:    "Google Cloud <CloudPlatform-noreply@google.com>",
			Date:    time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC),
			TextBody: `Hello Jane,

Following our December 8, 2026, notice asking organizations to verify their
Essential Contacts, we are sharing updates on mandatory security fixes.

What you need to know

Critical fixes will be delivered via Advisory Notifications[1].

What you need to do

Verify your Security Essential Contacts[2].

– The Google Cloud Team

[1] https://docs.cloud.google.com/advisory-notifications/docs/quickstart
[2] https://cloud.google.com/resource-manager/docs/managing-notification-contacts

© 2026 Google LLC 1600 Amphitheatre Parkway, Mountain View, CA 94043
You’ve received this mandatory service announcement to update you about
important changes to Google Cloud or your account. You are receiving this
announcement as the listed Security Essential Contact for your organization.`,
		}

		got, err := Parse(email)
		if err != nil {
			t.Fatalf("Parse() error = %v", err)
		}
		if got.Category != CategorySecurity {
			t.Errorf("Category = %q, want %q", got.Category, CategorySecurity)
		}
		if !reflect.DeepEqual(got.Categories, []Category{CategorySecurity}) {
			t.Errorf("Categories = %v, want [%s]", got.Categories, CategorySecurity)
		}
		if got.CategorySource != CategorySourceFooterEssentialContact {
			t.Errorf("CategorySource = %q, want %q", got.CategorySource, CategorySourceFooterEssentialContact)
		}
		if got.Language != "en" {
			t.Errorf("Language = %q, want en", got.Language)
		}
		if len(got.Projects) != 0 {
			t.Errorf("Projects = %v, want empty", got.Projects)
		}
		if len(got.Content.Links) != 2 {
			t.Errorf("Links = %v, want 2 links", got.Content.Links)
		}
		if !strings.Contains(got.Content.WhatYouNeedToKnow, "Advisory Notifications") {
			t.Errorf("WhatYouNeedToKnow = %q", got.Content.WhatYouNeedToKnow)
		}
		if !strings.Contains(got.Content.WhatYouNeedToDo, "Security Essential Contacts") {
			t.Errorf("WhatYouNeedToDo = %q", got.Content.WhatYouNeedToDo)
		}
	})

	t.Run("multi category Product Updates or Billing with Correction tag", func(t *testing.T) {
		email := RawEmail{
			ID:      "msg-multi-1",
			Subject: "[Correction] [Action Required] Billing for Data Cloud agents postponed until further notice",
			From:    "Google Cloud <CloudPlatform-noreply@google.com>",
			TextBody: `Hello Jane,

Billing for Data Cloud agents is postponed beyond January 1, 2027.

Your affected projects are listed below:

- alpha-service-prod
- beta-analytics-dev

We are here to help

© 2026 Google LLC 1600 Amphitheatre Parkway, Mountain View, CA 94043
You are receiving this announcement as the listed Product Updates or Billing Essential Contact for your organization.`,
		}

		got, err := Parse(email)
		if err != nil {
			t.Fatalf("Parse() error = %v", err)
		}
		if got.Category != CategoryBilling {
			t.Errorf("Category = %q, want %q", got.Category, CategoryBilling)
		}
		wantCats := []Category{CategoryProductUpdates, CategoryBilling}
		if !reflect.DeepEqual(got.Categories, wantCats) {
			t.Errorf("Categories = %v, want %v", got.Categories, wantCats)
		}
		if !got.IsCorrection {
			t.Errorf("IsCorrection = false, want true")
		}
		wantProjects := []string{"alpha-service-prod", "beta-analytics-dev"}
		if !reflect.DeepEqual(got.Projects, wantProjects) {
			t.Errorf("Projects = %v, want %v", got.Projects, wantProjects)
		}
	})

	t.Run("footer Technical overrides Product Update subject tag", func(t *testing.T) {
		email := RawEmail{
			ID:      "msg-tech-override",
			Subject: "[Product Update] Terraform Provider for Google Cloud - Delayed releases",
			From:    "Google Cloud <CloudPlatform-noreply@google.com>",
			TextBody: `Hello Jane,

Upcoming provider releases are delayed.

Your affected projects are listed below:


example-tf-prod
sampleproj2026

We are here to help

© 2026 Google LLC
You are receiving this announcement as the listed Technical Essential Contact for your organization.`,
		}

		got, err := Parse(email)
		if err != nil {
			t.Fatalf("Parse() error = %v", err)
		}
		if got.Category != CategoryTechnical {
			t.Errorf("Category = %q, want %q", got.Category, CategoryTechnical)
		}
		wantProjects := []string{"example-tf-prod", "sampleproj2026"}
		if !reflect.DeepEqual(got.Projects, wantProjects) {
			t.Errorf("Projects = %v, want %v", got.Projects, wantProjects)
		}
	})
}

func TestParse_JapanesePricingAndUnwrapping(t *testing.T) {
	email := RawEmail{
		ID:      "msg-ja-1",
		Subject: " [料金の改定] Cloud SQL: 2027 年 2 月 1 日より 3 年目の延長サポート料金が適用されます\n",
		From:    "Google Cloud <CloudPlatform-noreply@google.com>",
		TextBody: `Google Cloud Platform

コンソール

Jane 様

平素より Google のサービスをご利用いただきありがとうございます。このお知 
らせは、延長サポートをご利用のお客様にお送りしています。2027 年 2 月 1 日 
より料金が改定されます。

ご注意いただきたい点

3 年目の延長サポート料金は、MySQL 5.7 のインスタンスに自動的に適用されます。

ご対応のお願い

2027 年 2 月 1 日より前に MySQL 8.4 以降へアップグレードしてください。

影響を受けるプロジェクトは以下のとおりです。


example-sql-prod
example-sql-prod
example-sql-staging

サポートのご案内

ご不明な点がある場合はサポートまでお問い合わせください。

– Google Cloud チーム

© 2026 Google LLC 1600 Amphitheatre Parkway, Mountain View, CA 94043
このメールは Google Cloud やアカウントの重要な変更についてお知らせするもの
で、お客様のメール通知の設定に関わらずお送りしています。`,
	}

	got, err := Parse(email)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got.Category != CategoryBilling {
		t.Errorf("Category = %q, want %q", got.Category, CategoryBilling)
	}
	if got.Language != "ja" {
		t.Errorf("Language = %q, want ja", got.Language)
	}
	if !strings.Contains(got.Content.Summary, "このお知らせは") {
		t.Errorf("Japanese CJK wrap was not cleanly joined: %q", got.Content.Summary)
	}
	wantProjects := []string{"example-sql-prod", "example-sql-staging"}
	if !reflect.DeepEqual(got.Projects, wantProjects) {
		t.Errorf("Projects = %v, want %v", got.Projects, wantProjects)
	}
	if !reflect.DeepEqual(got.Content.Deadlines, []string{"2027年2月1日"}) {
		t.Errorf("Deadlines = %v, want [2027年2月1日]", got.Content.Deadlines)
	}
}

func TestParse_GroupedProjects(t *testing.T) {
	email := RawEmail{
		ID:      "msg-groups-1",
		Subject: "[Reminder] [Action Required] Review Gemini 2.5 model retirement schedules",
		From:    "Google Cloud <CloudPlatform-noreply@google.com>",
		TextBody: `Hello Jane,

Please migrate your Gemini 2.5 model traffic before Oct 20, 2026.

Your affected projects are listed below:

Gemini 2.5 Flash


alpha-ai-prod
beta-ai-dev

Gemini 2.5 Pro


alpha-ai-prod
gamma-ai-staging

We are here to help

Contact Google Cloud Support.`,
	}

	got, err := Parse(email)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got.Category != CategoryTechnical {
		t.Errorf("Category = %q, want %q", got.Category, CategoryTechnical)
	}
	if !got.IsReminder {
		t.Errorf("IsReminder = false, want true")
	}
	wantProjects := []string{"alpha-ai-prod", "beta-ai-dev", "gamma-ai-staging"}
	if !reflect.DeepEqual(got.Projects, wantProjects) {
		t.Errorf("Projects = %v, want %v", got.Projects, wantProjects)
	}
	wantGroups := []ProjectGroup{
		{Name: "Gemini 2.5 Flash", Projects: []string{"alpha-ai-prod", "beta-ai-dev"}},
		{Name: "Gemini 2.5 Pro", Projects: []string{"alpha-ai-prod", "gamma-ai-staging"}},
	}
	if !reflect.DeepEqual(got.ProjectGroups, wantGroups) {
		t.Errorf("ProjectGroups = %+v, want %+v", got.ProjectGroups, wantGroups)
	}
}

func TestParse_InterleavedProjectsAndBillingAccounts(t *testing.T) {
	email := RawEmail{
		ID:      "msg-mixed-billing",
		Subject: "[Reminder] [Action Advised] Compute Engine: Review Snapshot Recycle Bin retention before Jan 2027",
		From:    "Google Cloud <CloudPlatform-noreply@google.com>",
		TextBody: `Hello Jane,

Review your Snapshot Recycle Bin retention policies before Jan 2027.

Your affected projects are listed below:

- compute-prod-01
  - Billing Account: 012345-6789AB-CDEF01
- compute-dev-02
  - Billing Account: 012345-6789AB-CDEF01

We are here to help`,
	}

	got, err := Parse(email)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	wantProjects := []string{"compute-prod-01", "compute-dev-02"}
	if !reflect.DeepEqual(got.Projects, wantProjects) {
		t.Errorf("Projects = %v, want %v", got.Projects, wantProjects)
	}
	wantBilling := []string{"012345-6789AB-CDEF01"}
	if !reflect.DeepEqual(got.BillingAccounts, wantBilling) {
		t.Errorf("BillingAccounts = %v, want %v", got.BillingAccounts, wantBilling)
	}
}

func TestParse_BillingBudgetAlertAndBillingOnlyMSA(t *testing.T) {
	t.Run("billing budget alert", func(t *testing.T) {
		email := RawEmail{
			ID:      "msg-budget-1",
			Subject: "50% of budget reached",
			From:    "Google Cloud Billing Alerts <CloudPlatform-noreply@google.com>",
			TextBody: `Warning Billing Budget Alert

50% of budget reached

Billing account: example-billing

Nov 18, 2026, 10:54 AM

Your billing account "example-billing" has reached 50% of the budget of
¥20,000, for the budget period Nov 1, 2026 – Nov 30, 2026.

Billing Account ID
012345-6789AB-CDEF01

VIEW BUDGET DETAILS`,
		}

		got, err := Parse(email)
		if err != nil {
			t.Fatalf("Parse() error = %v", err)
		}
		if got.Category != CategoryBilling {
			t.Errorf("Category = %q, want %q", got.Category, CategoryBilling)
		}
		if got.CategorySource != CategorySourceSenderBillingAlert {
			t.Errorf("CategorySource = %q, want %q", got.CategorySource, CategorySourceSenderBillingAlert)
		}
		if len(got.Projects) != 0 {
			t.Errorf("Projects = %v, want empty", got.Projects)
		}
		if !reflect.DeepEqual(got.BillingAccounts, []string{"012345-6789AB-CDEF01"}) {
			t.Errorf("BillingAccounts = %v", got.BillingAccounts)
		}
	})

	t.Run("billing account only MSA", func(t *testing.T) {
		email := RawEmail{
			ID:      "msg-entitlement-1",
			Subject: "[Action Required] Prepare for Gemini Code Assist entitlement removal by Mar 31, 2027",
			From:    "Google Cloud <CloudPlatform-noreply@google.com>",
			TextBody: `Hello Jane,

Entitlements for invoiced Cloud Billing accounts will end on Mar 31, 2027.

Impacted customers/accounts:
Your affected accounts are listed below:

012345-6789AB-CDEF01

We are here to help`,
		}

		got, err := Parse(email)
		if err != nil {
			t.Fatalf("Parse() error = %v", err)
		}
		if got.Category != CategoryBilling {
			t.Errorf("Category = %q, want %q", got.Category, CategoryBilling)
		}
		if len(got.Projects) != 0 {
			t.Errorf("Projects = %v, want empty", got.Projects)
		}
		if !reflect.DeepEqual(got.BillingAccounts, []string{"012345-6789AB-CDEF01"}) {
			t.Errorf("BillingAccounts = %v", got.BillingAccounts)
		}
	})
}

func TestParse_MidBodyProjectListAndModelFalsePositiveGuard(t *testing.T) {
	email := RawEmail{
		ID:      "msg-midbody-1",
		Subject: "[プロダクト アップデート] 新規または非アクティブのプロジェクトからの Gemini モデルへのアクセスを制限します",
		From:    "Google Cloud <CloudPlatform-noreply@google.com>",
		TextBody: `Jane 様

2026 年 6 月 15 日をもって、以下の生成 AI モデルへのアクセス権を削除します。

gemini-2.5-flash
gemini-2.5-flash-lite
gemini-3-flash-preview

ご注意いただきたい点

アクティブなプロジェクトのアクセスは維持されます。

影響を受けるプロジェクトは以下のとおりです。


example-genai-app

この変更は Gemini Enterprise Agent Platform にのみ適用されます。

ご対応のお願い

2026 年 6 月 15 日までに API 呼び出しを行ってください。`,
	}

	got, err := Parse(email)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got.Category != CategoryProductUpdates {
		t.Errorf("Category = %q, want %q", got.Category, CategoryProductUpdates)
	}
	wantProjects := []string{"example-genai-app"}
	if !reflect.DeepEqual(got.Projects, wantProjects) {
		t.Errorf("Projects = %v, want %v", got.Projects, wantProjects)
	}
	if !strings.Contains(got.Content.WhatYouNeedToDo, "API 呼び出し") {
		t.Errorf("WhatYouNeedToDo = %q", got.Content.WhatYouNeedToDo)
	}
}

func TestParse_WrappedJapaneseIntroAndNonMatchingProse(t *testing.T) {
	email := RawEmail{
		ID:      "msg-ja-wrapped",
		Subject: "[リマインダー] [ご対応のお願い] インメモリ ユースケースを Memorystore for Valkey に移行してください",
		From:    "Google Cloud <CloudPlatform-noreply@google.com>",
		TextBody: `Jane 様

ご対応のお願い

現時点で以下のプロジェクトに依存しているアプリケーションを評価する
Valkey 互換のクライアント ライブラリを使用するように移行する

弊社の記録によりますと、お客様は次のプロジェクトで Memorystore for
Memcached インスタンスが有効になっています。


cache-prod-01
cache-dev-02

お問い合わせ

移行ガイドをご参照ください。`,
	}

	got, err := Parse(email)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got.Category != CategoryTechnical {
		t.Errorf("Category = %q, want %q", got.Category, CategoryTechnical)
	}
	if !got.IsReminder {
		t.Errorf("IsReminder = false, want true")
	}
	wantProjects := []string{"cache-prod-01", "cache-dev-02"}
	if !reflect.DeepEqual(got.Projects, wantProjects) {
		t.Errorf("Projects = %v, want %v", got.Projects, wantProjects)
	}
}

func TestParse_HTMLOnlyFallbackAndSpecialProjectFormats(t *testing.T) {
	email := RawEmail{
		ID:      "msg-html-only",
		Subject: "[Legal Update] Updates to Google Cloud Service Specific Terms",
		From:    "Google Cloud <CloudPlatform-noreply@google.com>",
		HTMLBody: `<html><body>
			<p>Hello Jane,</p>
			<p>We are updating our Service Specific Terms effective Jan 15, 2027.</p>
			<p>Your affected projects are listed below:</p>
			<ul>
				<li>example-proj-a (123456789012)</li>
				<li>example.com:legacy-proj-b</li>
			</ul>
			<p>Project ID: explicit-kv-proj-c, explicit-kv-proj-d</p>
			<p>We are here to help</p>
		</body></html>`,
	}

	got, err := Parse(email)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got.Category != CategoryLegal {
		t.Errorf("Category = %q, want %q", got.Category, CategoryLegal)
	}
	wantProjects := []string{"explicit-kv-proj-c", "explicit-kv-proj-d", "example-proj-a", "example.com:legacy-proj-b"}
	if !reflect.DeepEqual(got.Projects, wantProjects) {
		t.Errorf("Projects = %v, want %v", got.Projects, wantProjects)
	}
}

func TestParse_CategoryCoverageAndExceptionUnknown(t *testing.T) {
	cases := []struct {
		name     string
		email    RawEmail
		wantCat  Category
		wantCats []Category
	}{
		{
			name: "suspension",
			email: RawEmail{
				Subject:  "[Action Required] Your project will be suspended due to policy violation",
				TextBody: "Hello Jane,\nYour project faces account suspension.",
			},
			wantCat:  CategorySuspension,
			wantCats: []Category{CategorySuspension},
		},
		{
			name: "technical incidents from footer",
			email: RawEmail{
				Subject:  "Service Disruption Notice",
				TextBody: "Hello Jane,\nWe are investigating an issue.\nYou are receiving this announcement as the listed Technical Incidents Essential Contact for your organization.",
			},
			wantCat:  CategoryTechnicalIncidents,
			wantCats: []Category{CategoryTechnicalIncidents},
		},
		{
			name: "japanese essential contact footer",
			email: RawEmail{
				Subject:  "重要なセキュリティ通知",
				TextBody: "Jane 様\n重要な連絡先（セキュリティ）としてこの通知をお送りしています。",
			},
			wantCat:  CategorySecurity,
			wantCats: []Category{CategorySecurity},
		},
		{
			name: "unknown exception email",
			email: RawEmail{
				Subject:  "Welcome to our newsletter",
				From:     "news@example.com",
				TextBody: "Hello,\nHere is our monthly digest.",
			},
			wantCat:  CategoryUnknown,
			wantCats: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.email)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			if got.Category != tc.wantCat {
				t.Errorf("Category = %q, want %q", got.Category, tc.wantCat)
			}
			if !reflect.DeepEqual(got.Categories, tc.wantCats) {
				t.Errorf("Categories = %v, want %v", got.Categories, tc.wantCats)
			}
		})
	}
}

func TestParse_JSONCamelCaseAndNonNilProjects(t *testing.T) {
	got, err := Parse(RawEmail{
		ID:       "msg-json-1",
		Subject:  "[Legal Update] Service Specific Terms",
		TextBody: "Hello Jane,\nSummary text.",
	})
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	b, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	s := string(b)

	for _, key := range []string{`"messageId"`, `"cleanSubject"`, `"categorySource"`, `"subjectTags"`, `"projects":[]`} {
		if !strings.Contains(s, key) {
			t.Errorf("expected JSON to contain %s, got: %s", key, s)
		}
	}
}

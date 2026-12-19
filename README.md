# gcontactparse

Google Cloud の MSA（Mandatory Service Announcements）や Billing Alerts などの通知メールを Gmail API で取得し、**カテゴリ（Essential Contacts 通知カテゴリ準拠）**・**構造化した内容**・**対象 Project 一覧（および Billing Account 一覧）** を抽出する Go ライブラリおよび CLI です。

## 抽出する情報

- **カテゴリ (`category` / `categories`)**: [Essential Contacts 通知カテゴリ](https://docs.cloud.google.com/resource-manager/docs/managing-notification-contacts?hl=ja#notification-categories) に準拠
  - `BILLING`
  - `LEGAL`
  - `PRODUCT_UPDATES`
  - `SECURITY`
  - `SUSPENSION`
  - `TECHNICAL`
  - `TECHNICAL_INCIDENTS`
  - `ALL`
  - `UNKNOWN`（該当しない例外メール）
  - メール末尾の Essential Contacts 明記（複数カテゴリ併記を含む）→ Billing Alerts 判定 → 件名タグ（日英両対応）→ 本文ヒューリスティクスの優先順で判定し、根拠を `categorySource` に記録します。
- **内容 (`content`)**:
  - `summary`: 冒頭の概要テキスト
  - `whatYouNeedToKnow`: 「What you need to know」/「ご注意いただきたい点」
  - `whatYouNeedToDo`: 「What you need to do」/「ご対応のお願い」
  - `deadlines`: 件名・本文から抽出した主要日付（日英両対応）
  - `body`: ヘッダ・フッタ装飾を除去し、折り返しを整形したプレーンテキスト本文
  - `links`: 脚注・本文中の参照 URL
- **対象リソース**:
  - `projects`: 影響を受ける Google Cloud Project ID 一覧（重複排除済み）
  - `projectGroups`: モデル別などにグルーピングされた Project 一覧（例: `Gemini 2.5 Flash` / `Gemini 2.5 Pro`）
  - `billingAccounts`: 影響を受ける請求先アカウント ID 一覧

## Google Cloud 通知メールの主な送信元アドレス

Google Cloud からの運用通知・MSA・請求・停止関連メールは、`CloudPlatform-noreply@google.com` 以外にも複数のアドレスから送信されます。Gmail のフィルタでラベル付けする際の参考にしてください。

| 送信元アドレス | 届く通知の例 | Essential Contacts 相当カテゴリ |
|---|---|---|
| `CloudPlatform-noreply@google.com` | MSA（Mandatory Service Announcements）、料金改定、規約更新、プロダクト更新、Billing Budget Alerts | `BILLING`, `LEGAL`, `PRODUCT_UPDATES`, `SECURITY`, `TECHNICAL` 等 |
| `PlatformNotifications-noreply@google.com` | プロジェクトのシャットダウン・削除通知など | `TECHNICAL` / `SUSPENSION` |
| `google-cloud-compliance@google.com` / `google-cloud-compliance-reply+*@google.com` | ポリシー違反・アカウント/プロジェクト停止警告、クォータ審査など | `SUSPENSION` / `LEGAL` / `TECHNICAL` |
| `payments-noreply@google.com` | Google Cloud の請求書発行、基準額請求への移行など | `BILLING` |
| `googledevelopers-noreply@google.com` | GCP プロジェクトの未使用 OAuth クライアント保護など（`[Action Advised]` 等） | `SECURITY` / `TECHNICAL` |
| `logging-noreply@google.com` | Cloud Logging sink 設定エラー通知（`[ACTION REQUIRED]`） | `TECHNICAL` |
| `gcp-essential-contacts-noreply@google.com` | Essential Contacts の登録確認・テスト通知 | Essential Contacts 管理 |
| `advisorynotifications-noreply@google.com` | Advisory Notifications 経由の重要なセキュリティ・プライバシー通知 | `SECURITY` |
| `firebase-noreply@google.com` | Firebase 関連の重要通知 | `TECHNICAL` / `PRODUCT_UPDATES` 等 |
| `ErrorReportingNotifications-noreply@google.com` | Cloud Error Reporting の新規エラー通知（アプリ監視系） | 個別監視アラート |

### Gmail フィルタ設定例

MSA・請求・停止・セキュリティ等の主要通知をまとめてラベル付けする場合のクエリ例（高頻度になりやすい `logging-noreply` / `ErrorReportingNotifications-noreply` を除いた例）：

```text
from:(CloudPlatform-noreply@google.com OR PlatformNotifications-noreply@google.com OR google-cloud-compliance@google.com OR google-cloud-compliance-reply OR gcp-essential-contacts-noreply@google.com OR advisorynotifications-noreply@google.com OR (payments-noreply@google.com AND "Google Cloud") OR (googledevelopers-noreply@google.com AND "Google Cloud"))
```

## 認証方式（DWD 不要・Cloud Run 対応）

Google Workspace 環境でドメイン全体の委任（DWD）を使わずに運用するため、**内部（Internal）OAuth クライアントから生成した `authorized_user` JSON** による認証を推奨しています。

1. GCP プロジェクトで Gmail API を有効化し、Google Auth Platform で対象を「内部（Internal）」に設定して **デスクトップ アプリ** の OAuth クライアント JSON（`client_secret.json`）をダウンロードします。
2. ローカルで `auth` サブコマンドを実行して `authorized_user.json` を生成します：
   ```bash
   go run ./cmd/gcontactparse auth \
     --client-secret /path/to/client_secret.json \
     --out authorized_user.json \
     --quota-project YOUR_PROJECT_ID
   ```
3. **Cloud Run での利用**:
   生成した `authorized_user.json` を Secret Manager に保存し、Cloud Run にファイルマウントして `GOOGLE_APPLICATION_CREDENTIALS` に指定（または環境変数から `gmail.WithCredentialsJSON` で渡す）すれば、Cloud Run の Service Account には Secret 読み取り権限だけで動作します。

## CLI の使い方

```bash
# 1. ラベル付きメールを取得して JSON 保存
go run ./cmd/gcontactparse fetch \
  --label google-cloud-notify \
  --credentials authorized_user.json \
  --max 50 \
  --out emails.json

# 2. Gmail から直接取得してパース（JSON 出力）
go run ./cmd/gcontactparse parse \
  --label google-cloud-notify \
  --credentials authorized_user.json \
  --max 50

# 3. BigQuery Load 用の NEWLINE_DELIMITED_JSON (NDJSON) 形式で出力
go run ./cmd/gcontactparse parse \
  --label google-cloud-notify \
  --credentials authorized_user.json \
  --max 50 \
  --format ndjson \
  --out notifications.ndjson

# BigQuery へのロード例（--format NEWLINE_DELIMITED_JSON / jsonl も指定可能）
bq load \
  --source_format=NEWLINE_DELIMITED_JSON \
  --autodetect \
  your_dataset.cloud_notifications \
  notifications.ndjson

# 4. 取得済み JSON / NDJSON ファイルをパースしてサマリー表示
go run ./cmd/gcontactparse parse --in emails.json --summary
```

> `--format` オプションは `fetch` / `parse` の両方で利用でき、`json`（デフォルト）・`ndjson`（別名: `jsonl`, `NEWLINE_DELIMITED_JSON`）・`summary` を指定できます。Go ライブラリからは `gcontactparse.WriteNDJSON(w, notifications)` で同じ形式を書き出せます。

## Web ビューア (`cmd/gcontactviewer`)

パース結果（または生メール JSON/NDJSON）をブラウザで検索・絞り込み・確認するための別バイナリを用意しています。

```bash
# パース済みファイル（JSON / NDJSON）または取得済みメールファイルを開く
go run ./cmd/gcontactviewer --addr 127.0.0.1:18080 --in notifications.ndjson

# 空きポートを自動割り当てする場合
go run ./cmd/gcontactviewer --addr 127.0.0.1:0 --in notifications.ndjson

# Gmail から直接取得して起動する場合
go run ./cmd/gcontactviewer --addr 127.0.0.1:18080 --label google-cloud-notify --credentials authorized_user.json --max 100

# ファイル未指定で起動し、ブラウザにドラッグ＆ドロップして開く場合
go run ./cmd/gcontactviewer --addr 127.0.0.1:18080 --empty
```

> `PORT` 環境変数にも対応しており、カテゴリ絞り込み・Project ID 絞り込み・全文検索・ソート・詳細モーダル（Project ID ワンクリックコピー）・フィルタ済み結果の NDJSON エクスポート機能を備えています。

## Go ライブラリとしての利用

```go
client, err := gmail.NewClient(ctx, gmail.WithCredentialsFile("authorized_user.json"))
if err != nil {
    return err
}

emails, err := client.FetchMessages(ctx, gmail.FetchOptions{
    Label:      "google-cloud-notify",
    MaxResults: 50,
})
if err != nil {
    return err
}

notifications, err := gcontactparse.ParseAll(emails)
if err != nil {
    return err
}
```

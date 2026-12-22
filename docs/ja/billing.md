# Billing API

[English](../en/billing.md)

## 概要

個人アカウントが対象です。確認日は 2026-12-20 です。各画面で月次データを共有する計画です。月全体の取得失敗を使用量ゼロとして扱いません。

| Status | 根拠 |
| --- | --- |
| Verified | 実際の API で検証済み |
| Documented | 公式ドキュメントで確認済み |
| Derived | 検証済みの取得値から算出可能 |
| Unavailable | 調査した公式資料で対応する取得手段を確認できない |
| Unverified | 権限や証拠が不足しており未検証 |

## 認証

- **Verified** — 既存の GitHub CLI の OAuth 認証で `GET /user` はログイン名を返し、`plan` は省略されました。下記の月次 API はどちらも **404** で、`X-Accepted-OAuth-Scopes` に `user` を示しました。CLI はスコープ不足と診断しました。レポートの公式ステータス一覧には 404 がありません。以前の連携認証では両方とも 403 でした。
- **Verified** — 検証した GitHub CLI の認証で `read:user` を追加すると `plan.name` を取得できましたが、課金 API は両方とも 404 のままでした。`user` 追加後は既存の OAuth 認証で両方とも 200 になり、別途 PAT を用意する必要はありませんでした。スコープ不足を確認した場合に限り、権限範囲を説明して `gh auth refresh -h github.com -s user` を案内します。自動実行はしません。
- **Documented** — `gh auth status` で状態を確認し、`gh api user --jq .login` で現在のログイン名を取得します。非公開プロフィールを含む応答（OAuth・classic PAT では `read:user` または `user`）には `plan.name` が含まれ得ます。レポートは拡張課金プラットフォームが条件です。GitHub は新課金基盤を全ユーザー向けに提供しています。
- **Documented** — 両 API とも **Plan の読み取り**を持つ fine-grained PAT と GitHub App の**ユーザー**トークンに対応します。インストールトークンの記載はありません。OAuth の `user` はプロフィール書き込みも含みます。権限拡大には事前に同意を得ます。
- **Verified** — 2026-12-22 に、追加した権限が Plan の読み取りだけの fine-grained PAT をアカウント所有者が検証し、締まった月に対する両方の月次 API が 200 を返しました。確認したのはステータスコードだけで、合計値は照合していません。OAuth の `user` と違い、プロフィールの書き込み権限は不要です。`GH_TOKEN` は保存済みの GitHub CLI の認証より優先されます。
- **Unverified** — classic PAT での検証は未実施です。403 ではレート制限ヘッダー、トークン種別、権限、アカウントの対象条件を、404 ではログイン名と受け付けるスコープも確認します。認証情報やレポートをログに残しません。

## API エンドポイント

**Documented** — 認証中のログイン名と UTC の年月を明示します。

```http
GET /users/{username}/settings/billing/usage?year=YYYY&month=M
GET /users/{username}/settings/billing/usage/summary?year=YYYY&month=M&product=Actions
```

両方とも `day` を指定できます。Summary は公開プレビューで過去24か月が対象です。`repository=owner/repo`、`product`、`sku` で絞り込めます。大文字小文字を区別しないと明記されているのは product だけです。レポートの取得可能期間は **Unverified** です。

## レスポンスの構造

**Documented** — 公式例はどちらも `usageItems` 配列を持つ JSON オブジェクトです。Summary には `timePeriod` と `user` もあります。型は例に基づきます。

| フィールド | JSON 型 | 意味 |
| --- | --- | --- |
| `date`, `repositoryName` | string | レポートの課金日と対象リポジトリ |
| `product`, `sku`, `unitType` | string | 製品、課金区分、単位 |
| `quantity` | number | レポートの計測量 |
| `pricePerUnit` | number | 単位あたりの米ドル額 |
| `grossAmount`, `discountAmount`, `netAmount` | number | 割引前、割引総額、課金対象利用額（米ドル） |
| `grossQuantity`, `discountQuantity`, `netQuantity` | number | Summary の SKU ごとの総量、割引対象量、差引課金対象量 |

公式例では SKU の表記が異なります（`Actions Linux` と `actions_linux`）。元の表記を保持し、欠損値と null は不明として扱います。

## データ取得状況

**Documented** — GitHub.com の OpenAPI 仕様（`2022-11-28` と `2026-03-10`）では、レポートの明細で上表のうち任意なのは `repositoryName` です。Summary のトップレベルの `repository`、`product`、`sku` は任意です。両版ともレポートの `quantity` は整数と定義されています。

**Verified** — 両 API バージョンでストレージの数量に小数が含まれていました。分数のサンプルが整数でも `quantity` は小数として読み取ります。Summary の公式例にない絞り込み項目はスキーマに合致します。

**Verified** — 月指定の両応答では上記の項目と型を確認し、サンプルの明細に欠損や null はありませんでした。`product=Actions` 指定時の Summary には公式例にないトップレベルの `product` もありました。当月・前月のレポートを取得できました。**Unverified** — その他の省略条件と Billing 使用量画面との全面的な照合。

## 月間無料枠

**Verified** — 認証済みプロフィールの `plan` からプラン名を取得できましたが、Actions の枠は含まれませんでした。公開リポジトリの標準ランナーでも、割引前金額が正で全額割引となる行がありました。こうした行は共有枠を消費せずにレポートの分数と割引額を増やし得ます。どちらの応答にも行ごとの充当元はありませんでした。

**Derived** — プラン名から公式表の参考上限を選べます。表の確認日を保持し、個人の残高と区別します。Actions の割引合計には独立して無料の利用が含まれ得る一方、他製品による共有枠の消費が抜けるため、枠の残高は確定できません。

**Documented** — 計算資源のプラン内利用枠は米ドル建ての共有枠です。確認時の公式表では GitHub Free は月12ドル、Pro は月18ドルです。利用時に最新表を確認してください。従量課金期間は UTC 月初 0 時から翌月初直前までで、枠は周期の開始時にリセットされます。支払日は異なる場合があります。

- 非公開リポジトリの標準ホストランナーは所有者の枠を消費します。クラウドサンドボックスの計算資源・メモリと優先順位なしで共有します。ストレージには別規則があります。
- 公開リポジトリの標準ホストランナーとセルフホストランナーは枠を消費しません。公開リポジトリの大型ランナーは課金対象です。大型ランナーに枠を適用できるのは公式説明では Team と Enterprise Cloud です。
- ワークフローの経過時間には待機や並列実行が影響します。GitHub は非公開のホスト実行で課金対象分数をジョブごとに切り上げて表示します。レポートの数量は SKU の単位に従います。対象の計算費は OS やサイズ別の単価で変わり、固定の OS 倍率から共有枠の消費額は復元できません。

**Unavailable** — 両応答から個人の枠上限、実消費額、残高を直接得る方法は確認できません。上限と消費額を別途確認できれば、残額は上限－消費額、消費率は 100 × 消費額 ÷ 正の上限です。それ以外は N/A とします。**Unverified** — ランナー・OS 別の実際の枠消費。

## 日別使用量

**Verified** — 公式例では日付のみですが、月次明細では末尾が `Z` の UTC タイムスタンプでした。使用実績のある完了日を1日選び、月次から UTC で抽出すると日指定と全行一致しました。前月の月初・月末と当日の行も確認できました。数量ゼロの明細は観測されませんでした。

**Verified** — 過去の月次レポートに Actions の行がない日を選ぶと、両 API の日指定でも Actions の行はありませんでした。空の結果と明示的なゼロを区別します。Summary は当月の23か月前を受け付け、24・25か月前は HTTP 400 でした。レポートは3件とも成功しましたが、Actions の行が空だったため保持期間の証明にはなりません。

**Unverified** — 欠落の一般的な意味、正確な締め時刻、反映遅延。集計でゼロ補完しても元データの欠落は保持します。

## リポジトリ別内訳

**Verified** — UTC の完了日単位で、リポジトリ別分数と完了したワークフローのジョブを比較しました。各ジョブの `started_at` から `completed_at` までの秒数の合計と、各ジョブを分単位に切り上げた合計を別々に計算しました。実時間の合計はレポートと異なりました。切り上げ後は公開リポジトリの標準 Linux の例で一致し、成功以外のジョブを含む非公開の例では一致しませんでした。原因は特定できていません。レポートにはジョブを結合するキーがありません。使用量には課金レポートを使い、ジョブ時間を別に扱います。

**Verified** — 公式例の所有者付き表記に対し、レポートはリポジトリ名のみを返しました。Summary に `owner/repository` を指定した結果は対象リポジトリのローカル集計と一致しました。名称欠損時は帰属不明分を別枠に保持します。両方の例にワークフロー情報はありません。Runs・Jobs は別途実行時間を分析する段階まで保留します。

## 追加クレジット

**Documented** — 調査した REST 2版で個人の課金設定配下にあるのは利用レポート、サマリー、AI クレジット使用量、プレミアムリクエスト使用量です。AI 用の取得先は別製品を計測します。両仕様で個人の Actions 用クレジット台帳、予算、請求書の取得先は確認できませんでした。GraphQL の `User` のフィールド名も実際に確認しましたが、対応する直接の項目は見つかりませんでした（**Verified**、この型に限定）。

**Unavailable** — 個人の Actions に使える汎用の追加ドルクレジット制度や公式の明細取得手段は確認できません。付与額、残高、期限、月別・日別・リポジトリ別充当額、共有範囲、プラン枠との適用順は **Unverified** です。Copilot AI credits は別制度です。同じ機能が AI credits と Actions 計算資源の両方を使う場合があります。割引総額を追加クレジットに帰属させません。

## 予算

**Documented** — 個人予算の対象はアカウント全体またはリポジトリです。75%、90%、100% で通知できます。同じ支出が製品予算と SKU 予算の両方に計上され得ます。停止設定のある対象予算のどれかが尽きると、ほかに余裕があっても利用が制限され得ます。残額を合算して利用可能額を予測しません。

**Documented** — 個人所有者は Billing 画面で予算を設定できます。確認した REST 予算 API は組織向けで、ユーザー単位の対象は Copilot AI credits です。製品・SKU を対象にでき、対応する場合はリポジトリ単位に設定できます。通知のみなら利用は継続し、停止設定ではしきい値到達時に Actions の追加従量利用を制限できます。作成前の支出は対象外になり得ます。

**Unavailable** — 個人の Actions の月間予算、消化額、残額、消化率を取得する API は確認できません。手入力の目標はローカル比較用で GitHub の支出を制限できません。

**Verified** — アカウント全体の Actions 予算について、画面の消化額と月間の `netAmount` 合計が表示精度で一致した例を確認しました。予算が重なる場合や対象が月の一部の場合も含め、常に一致する保証はありません。設定した上限は両 API の応答にありませんでした。

**Derived** — [コスト画面](specification.md#任意のローカル予算)では Actions の月間割引後利用額を手入力の米ドル予算と比較できます。予算が正なら消化率は 100 × 割引後利用額 ÷ 予算です。差額を残額または超過額として表示します。プラン枠を再度差し引きません。

## 実際の請求額

**Verified** — 終了月の Actions レポートと Summary は SKU・単位ごとの総量と金額3項目が一致しました。その月のレポートの集計結果は REST 2版でも一致しました。

**Documented** — Billing との照合では製品別詳細で Actions を選択します。概要の Current metered usage はアカウント全体の割引前金額です。UTC の期間をそろえ、Actions 全体ならストレージも含めます。割引前、割引額、割引後を個別に比較し、共有計算枠は専用の表示で確認します。支払済みの金額は Payment history、税や調整の明細は記載があれば領収書で確認します。**Unverified** — 製品別詳細・領収書との照合。

**Documented** — 課金レポートの対応列では同じ対象・精度で `grossAmount - discountAmount = netAmount` が成立します。割引にはプラン枠、公開標準、セルフホストの利用が含まれ得ます。差引額は対象範囲の従量利用額です。当月途中の値は暫定です。税、他製品、クレジット、調整額には別の根拠が必要です。**Unavailable** — これらの列からの確定支払額の取得。Payment history と発行済み領収書で照合します。

## 集計規則

**Verified** — SKU と単位の表記差（`GigabyteHours` と `gigabyte-hours` など）を対応付けると、月・選択日・選択リポジトリでレポートの数量と Summary の総量、金額3項目が SKU 別に一致しました。SKU 指定でも Summary の対応部分と一致しました。検証した金額と月次 Summary の数量は総計から割引分を引くと差引値に一致しました。数量と単価の積は割引前金額と完全には一致しない場合があり、返された金額を使用します。

1. Actions をローカル抽出します。分数は分単位の行だけを合計し、SKU と単位を保持します。Actions 総額には分以外も含め、米ドルの各列を個別に合計し、表示時だけ丸めます。
2. Summary は範囲、単位、SKU を合わせて比較し、両 API の値を加算しません。金額の等式は丸め前に確認します。
3. [予測と補完の規則](specification.md#暫定値と欠損)を適用します。ゼロ補完は集計上の方針で、上記の実測結果とは区別します。

## レート制限とキャッシュ

**Documented** — 通常の認証ユーザーは原則毎時5,000件の枠を共有します。制限・再試行ヘッダーを監視します。両 API のパラメータにページ指定はありません。次ページの Link を確認し、検証子があれば条件付き GET を使います。認証済みの 304 は一次制限を消費しません。

**Verified** — 両 API とも ETag と private・60秒のキャッシュ指定があり、次ページの Link はありませんでした。変化のない前月レポートを `If-None-Match` で再検証すると 304 でした。大規模応答のページ分割は **Unverified** です。

**Derived** — 1ページで十分な明細を取得できれば、最少で初回2件（本人とレポート）、未取得月1件、日・リポジトリのローカル選択0件です。任意の Summary 照合は1件追加です。ホスト・アカウント・期間ごとのメモリキャッシュを当月15分、過去月24時間とし、手動更新と古い結果の明示を推奨します。

## 既知の制約

**Unverified** — 無料枠やクレジットの表示前に、製品、タイムゾーン、単位をそろえて終了月と完了日を Billing と独立に照合します。公開例は架空のものだけにします。

## 参考資料

確認日 2026-12-20。

- [Billing](https://docs.github.com/en/billing) · [Actions](https://docs.github.com/en/actions) · [Usage REST](https://docs.github.com/en/rest/billing/usage) · [Budgets REST](https://docs.github.com/en/rest/billing/budgets)
- [Authenticated user](https://docs.github.com/en/rest/users/users#get-the-authenticated-user) · [OAuth scopes](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps)
- [Actions billing](https://docs.github.com/en/billing/concepts/product-billing/github-actions) · [Job time](https://docs.github.com/en/actions/how-tos/monitor-workflows/view-job-execution-time) · [Billing cycles](https://docs.github.com/en/billing/concepts/billing-cycles)
- [Reports](https://docs.github.com/en/billing/reference/billing-reports) · [Budget behavior](https://docs.github.com/en/billing/concepts/budgets-and-alerts) · [Spending](https://docs.github.com/en/billing/how-tos/products/estimate-spending) · [Payment history](https://docs.github.com/en/billing/how-tos/set-up-payment/manage-payment-info)
- [Rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api) · [Conditional requests](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api)
- [GitHub.com OpenAPI](https://github.com/github/rest-api-description/tree/main/descriptions/api.github.com) · [Workflow runs](https://docs.github.com/en/rest/actions/workflow-runs) · [Workflow jobs](https://docs.github.com/en/rest/actions/workflow-jobs)
- [Personal budget setup](https://docs.github.com/en/billing/how-tos/set-up-budgets) · [Shared compute](https://docs.github.com/en/billing/concepts/product-billing/cloud-and-local-sandboxes)

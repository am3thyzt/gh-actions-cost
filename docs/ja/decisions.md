# 設計判断

[English](../en/decisions.md)

## 採用方針

- OS・CPU ごとに単一バイナリを配布します。HTML、CSS、素の JavaScript、SVG グラフ、英日共通の翻訳ファイルを同梱し、実行時のパッケージ管理と CDN 通信を省きます。
- 階層化した `config` コマンド、ヘルプ、フラグ検証に Cobra を使います。明示指定を判別し、予算の省略と `--budget 0` を区別します。
- GitHub CLI の認証と連携するため公式の go-gh を継続します。課金情報の取得可否はトークンの権限によります。
- Web が必要になるまで HTTP の起動を遅らせます。空き確認と確保の間に競合しないよう `net.Listen` の戻り値を直接サーバーに渡します。

## 課金に関する方針

- 4画面とも月次レポートを使います。[検証](billing.md)では日別・リポジトリ別の合計が一致しました。ワークフロー時間から計測分数を正確に復元できるとは限りません。
- 4番目のタブは**コスト**です。ランナー分数、割引前金額、割引額、割引後利用額を分けます。割引には独立して無料の利用も含まれ、他製品も共有枠を消費し得ます。無料枠残高、クレジット充当の内訳、確定請求額は保留します。
- Actions の割引後利用額を任意のローカル予算と比較します。GitHub の個人予算設定を取得する公開 API は確認できません。アカウント全体の月次比較は、対象を絞った予算や月途中で作成した予算と結果が異なり得ます。
- スコープは自動変更しません。アクセス失敗時に応答がスコープ不足を示した場合だけ、必要な OAuth 権限を説明します。

## 依存関係の方針

初回リリースの直接依存は認証用の go-gh、コマンド用の Cobra、キー入力・画面サイズ変更・端末復元用の Bubble Tea の3つを目標にします。導入するたびに間接依存とバイナリサイズの変化を記録します。

- **Cobra v1.10.2**（Apache-2.0）により、ビルドに `spf13/pflag`（BSD-3-Clause）と、Windows のみ `inconshreveable/mousetrap`（Apache-2.0）が加わりました。CLI、設定、API クライアント、出力を含めて、シンボルを除いた linux/amd64 バイナリはひな形の約 7.7 MB から 10.2 MB になりました。

- **Bubble Tea v2.4.1**（`charm.land/bubbletea/v2`、最新の安定版と公式のモジュールパス。MIT）により、Charm の端末用モジュール `ultraviolet`、`colorprofile`、`x/ansi`、`x/term`、`x/termios`、`x/windows` と、`muesli/cancelreader`、`xo/terminfo`、`clipperhouse/displaywidth`、`clipperhouse/uax29`、`mattn/go-runewidth`（いずれも MIT）、`bits-and-blooms/bitset` と `golang.org/x/sync`（BSD-3-Clause）が加わりました。TUI の `b` キーは go-gh の `browser` パッケージを使い、`cli/browser`（BSD-2-Clause）と `google/shlex`（Apache-2.0）が加わります。これ以外の直接依存は追加していません。Lip Gloss と Bubbles は使わず、文字幅は幅計算ライブラリの代わりに小さな表で求めます。シンボルを除いた linux/amd64 バイナリは 10.2 MB から 12.3 MB になりました。既知の脆弱性は `govulncheck` ワークフローで確認します。

設定項目は2つなので Viper の追加は見送り、JSON 設定と HTTP には標準ライブラリを使います。Web 画面のサーバー（`net/http`、`go:embed`）ではモジュールを追加しておらず、シンボルを除いた linux/amd64 バイナリは 12.3 MB から 13.4 MB になりました。グラフは端末では Unicode、Web では SVG で自前描画し、プラットフォームごとに単一バイナリで配布します。

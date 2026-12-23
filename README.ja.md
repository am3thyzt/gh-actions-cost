# gh-actions-cost

[English](README.md)

個人アカウントの GitHub Actions でランナーを何分使い、どのリポジトリで使用量が増え、割引後にいくらかかったかを確認するツールです。

ターミナル画面、ローカルの Web 画面、JSON・CSV の出力があり、日本語と英語に対応しています。1.0 までは、マイナーリリースでフラグや出力が変わることがあります。

![サンプルデータを使ったターミナル画面のデモ：使用量が急に増えた日を選び、リポジトリとランナーの内訳を開いてから、リポジトリ・コスト・月を比べる](docs/assets/tui-ja.gif)

*サンプルデータで録画しています。*

## インストール

[GitHub CLI](https://cli.github.com/)（`gh`）と GitHub の個人アカウントが必要です。macOS、Linux、Windows 向けのビルド済みバイナリがあるので、Go は不要です。

課金情報を読めるトークンが必要ですが、GitHub CLI の標準のログインでは読めません。次のどちらかの方法で進めてください。

### GitHub CLI のログインを使う

一度設定すれば、どのシェルでも使えます。`user` スコープはプロフィールの書き込み権限も含むので、確認してから実行してください。

```sh
gh auth login   # 未ログインの場合
gh auth refresh -h github.com -s user
gh extension install am3thyzt/gh-actions-cost
gh actions-cost
```

### PAT を使う（読み取りのみ）

書き込み権限を与えずに使えます。`gh auth login` も不要です。

1. [fine-grained PAT を作成](https://github.com/settings/personal-access-tokens/new)します。Resource owner は自分のアカウントにし、**Account permissions** の **Plan** を **Read-only** にします。ほかの権限は不要です。
2. 次のコマンドを実行し、トークンを貼り付けて Enter を押します。トークンは画面に表示されず、シェルの履歴にも残りません。

   ```sh
   read -rs GH_TOKEN && export GH_TOKEN
   ```

   PowerShell 7.1 以降では `$env:GH_TOKEN = Read-Host -MaskInput` を使います。
3. 同じシェルでインストールして実行します。

   ```sh
   gh extension install am3thyzt/gh-actions-cost
   gh actions-cost
   ```

`GH_TOKEN` を設定している間、そのシェルの `gh` コマンドはすべて、保存済みのログインではなくこのトークンを使います。元に戻すには `unset GH_TOKEN` を実行します。新しいシェルで使うときは、もう一度設定してください。

### 更新と削除

```sh
gh extension upgrade actions-cost
gh extension remove actions-cost
```

拡張機能を削除しても、保存した設定は残ります。設定も消す場合は、先に `gh actions-cost config reset` を実行してください。

## 使い方

```sh
gh actions-cost
gh actions-cost --web
gh actions-cost --lang ja --month 2026-06
gh actions-cost --format json
gh actions-cost --month 2026-06 --format csv > usage.csv
gh actions-cost config set lang ja
gh actions-cost config set budget 25
```

`--format` を付けなければターミナル画面が起動します。←/→ でタブ、Tab でパネル、↑/↓ で選択、Enter で詳細、`[` と `]` で月を切り替え、`?` ですべてのキーを表示します。出力は標準出力に、警告は標準エラーに出します。フラグの誤りは終了コード 2、それ以外のエラーは 1 です。詳しくは[出力仕様](docs/ja/specification.md#出力仕様)を参照してください。

`--web` は `127.0.0.1` で Web 画面を起動してブラウザーで開き、Ctrl+C まで動作します。ターミナル画面で `o` を押すと後から起動でき、`q` で両方を終了します。`--port 9876` でポートを指定し（既定は OS が選択）、`--no-open` では URL の表示だけにします。`config set port` と `config set no-open true` で保存できます。ページはターミナル画面と同じ 4 つの画面を持ち、設定を保存せずに言語を切り替えられ、ネットワークから何も読み込みません。必要なファイルはバイナリに同梱します。

![サンプルデータを使った Web 画面のデモ：使用量が急に増えた日を選び、リポジトリを割引後利用額の順に並べ替えて推移を開いてから、コスト・前の月・言語の切り替えを見る](docs/assets/web-ja.gif)

*サンプルデータで録画しています。*

## レポートの見方

**概要**では UTC の暦月ごとにランナーの計測分数と Actions の割引後利用額を表示し、グラフで日を選ぶとその日の合計とリポジトリを確認できます。**日別**で日付を選ぶとリポジトリ別と SKU 別の内訳を、**リポジトリ**でプロジェクトを選ぶと日別の推移を確認できます。**コスト**では日別の割引前金額と割引後利用額を比べ、割引率と、ストレージも含めた課金区分と SKU 別の月の内訳を表示します。行を選ぶとそのリポジトリ別の内訳を確認できます。公開リポジトリの無料実行も分数に含まれることがあります。

任意で `gh actions-cost --budget 25` のように月間予算を米ドルで指定すると、Actions の割引後利用額と比較できます。金額は架空の例です。予算を指定しなくても利用でき、GitHub の予算設定やワークフローの実行には影響しません。

`config set lang ja` で日本語を、`config set budget 25` で現在のアカウントのローカル予算を保存します。フラグによる上書きは今回限りです。保存先と削除方法は[ローカル設定](docs/ja/specification.md#ローカル設定)を参照してください。

## 課金情報へのアクセス

対象は個人アカウントだけで、Organization には対応していません。OAuth の `user` スコープを追加した GitHub CLI のログインか、**Plan** を **Read-only** にした fine-grained PAT を使います。どちらの手順も[インストール](#インストール)にあります。範囲の狭い `read:user` スコープでは読めません。classic PAT は未検証です。

このツールが認証情報を変更したり、レポートを保存したりすることはありません。[認証の詳細と課金情報の制約](docs/ja/billing.md)も参照してください。

[機能仕様](docs/ja/specification.md) · [アーキテクチャ](docs/ja/architecture.md) · [設計判断](docs/ja/decisions.md) · [開発への参加](CONTRIBUTING.md) · [セキュリティ](SECURITY.md)

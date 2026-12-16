# 東京のLightsailで家計管理を動かす場合の見積もり

2026-12-16、D2・E1-04。**検証の第一候補は公開IPv4付きのLinux 1GB**。契約、サーバー作成、保管先、保持期間は未決定。AWS環境への変更は行っていない。

## 月額試算

本人1人、東京、1ドル150円、消費税10%と仮定し、無料枠やクレジットを使わず円単位で四捨五入した。保管ありの列は、写真を同じリージョンのS3 Standardに合計5GB保管し、圧縮したDBのバックアップを毎晩0.1GBずつ保存する例。月130回のPUTと1,000回のGETを含む。写真を毎日複製しない前提で、7日と30日はDBの保持日数を示す。

| メモリ | SSD | 本体の月額 | 本体のみ税込 | 写真＋7日分込み | 写真＋30日分込み |
| --- | --- | --- | ---: | ---: | ---: |
| 0.5GB | 20GB | 5ドル | 825円 | 849円 | 858円 |
| 1GB | 40GB | 7ドル | 1,155円 | 1,179円 | 1,188円 |
| 2GB | 60GB | 12ドル | 1,980円 | 2,004円 | 2,013円 |

[Lightsailの公開料金](https://aws.amazon.com/lightsail/pricing/)と[プラン仕様](https://docs.aws.amazon.com/lightsail/latest/userguide/amazon-lightsail-bundles.html)を使用。[東京のLightsail料金表](https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonLightsail/current/ap-northeast-1/index.json)で地域を照合。[東京のS3料金表](https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonS3/current/ap-northeast-1/index.json)ではStandardの最初の50TBは月0.025ドル/GB、PUTは1,000回0.0047ドル、GETは10,000回0.0037ドル。再計算は `python3 scripts/sizing/estimate.py`。

ドメイン、通信料、転送枠超過、スナップショット、暗号鍵の追加費用、写真の旧版、監視、復旧作業時の追加サーバー、AI利用料を含まない。写真の誤削除対策に旧版を残す場合は、その保管量を別途加える。S3に写真を1部保存するだけでは誤削除から復旧できない。

## 同時負荷と復元のローカル試験

Docker Desktop、cgroup v2で3回実施。PostgreSQL 16 AlpineとGoはARM64、Caddy 2はAMD64。Caddy経由でGoの架空の資金繰り相談を2並列で各200回実行し、その間にPostgreSQLで架空の10万行を `pg_dump -Fc` で退避した。照会後に同じDBサーバーの別DBに復元した。3回とも400件の応答に支出案があり、復元後の行数と行番号・内容から計算したハッシュが一致した。メモリ不足による強制終了は観測しなかった。

| 各時点までのメモリ使用量 | 1回目 | 2回目 | 3回目 |
| --- | ---: | ---: | ---: |
| 起動とデータ準備 | 197.9 MiB | 199.5 MiB | 195.0 MiB |
| 照会とバックアップ | 220.2 MiB | 221.0 MiB | 216.7 MiB |
| 復元と照合 | 327.9 MiB | 328.0 MiB | 324.5 MiB |

値は各コンテナの起動からその時点までの `memory.peak` の合計。各ピークの時刻は異なり得る。試験用メモリ上限はPostgreSQL 320MiB、Go 160MiB、Caddy 96MiBで計576MiB。0.5GBではこの配分とOS分を同時に確保できない。1GBを1,024MiBとして同じ配分にすると、OSやDockerなどには448MiBを残せる計算になる。

**限界**　Goのデモはメモリ内の架空家計を参照し、DBは別の負荷として同時に動かした。元テーブルは約29MiB、圧縮後は約2.3MiB。実際のSQL、写真処理、TLS、外部転送、OSとDockerの常駐分、LightsailのCPU性能は未測定。別DBへの復元はサーバー消失後の復旧を証明しない。

**次の判定**　GoとPostgreSQLの接続後、写真処理とバックアップが重なる条件でホスト全体の空きメモリ、スワップ、強制終了、応答時間、復元時間を測る。1GBで安定しなければ2GBで同じ試験を繰り返す。実サービス上の検証には別途承認が必要。

## 再現方法

ローカルのDocker Compose、cgroup v2、手元の `postgres:16-alpine` と `caddy:2`、Goの依存キャッシュを使い、リポジトリのルートで `bash scripts/sizing/run.sh` を実行する。外部ネットワークと公開ポートを使わず、DBはコンテナ内のUnixソケットだけで受付する。終了時は試験用のComposeプロジェクトとその一時ボリュームを片付ける。検証専用設定を本番に転用しない。

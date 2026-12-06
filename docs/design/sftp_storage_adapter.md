# Design: SFTP Storage Adapter

## 1. 目的
surfin バッチフレームワークにおいて、外部システムとのファイル連携を強化するため、SFTP（SSH File Transfer Protocol）によるファイル転送機能を追加する。

## 2. 要件
* **SFTP転送**: SFTPサーバーへのファイルアップロード（Push）およびダウンロード（Pull）をサポートする。
* **オンデマンド接続**: 接続の維持（コネクションプール）は行わず、操作単位で接続・認証・転送・切断を行う。
* **セキュリティ**: SSH Host Key Verification を必須とし、安全な通信を保証する。
* **アトミック転送**: 転送中の不完全なファイルが公開されることを防ぐため、一時ファイル経由の Rename 処理をサポートする。
* **コンテキスト対応**: `context.Context` によるタイムアウトおよびキャンセル処理をサポートする。

## 3. 設計方針
* **ライブラリ**: `golang.org/x/crypto/ssh` および `github.com/pkg/sftp` を採用する。
* **ステートレスな操作**: 接続のライフサイクルを Adapter 内部に隠蔽し、利用側（Tasklet等）は接続状態を意識せずに操作できる API を提供する。
* **設定管理**: 認証情報やホスト情報は `application.yaml` で管理し、環境変数展開をサポートする。

## 4. 設定仕様 (StorageConfig)
`application.yaml` における設定構造は以下の通りとする。

```yaml
surfin:
  sftp:
    connections:
      partner-a:
        host: "sftp.example.com"
        port: 22
        username: "batch-user"
        authentication:
          type: "private-key" # or "password"
          private-key: "${SFTP_PRIVATE_KEY}"
        host-key:
          known-hosts: "/etc/surfin/known_hosts"
        timeout: "30s"
```

## 5. 実装詳細

### 5.1 接続ライフサイクル（なぜオンデマンド接続か）
各操作（Push/Pull）において、以下の順序でリソースを確保・解放する。

1. `ssh.Dial` による SSH 接続確立。
2. `ssh.ParseKnownHosts` による Host Key 検証。
3. 認証（Private Key または Password）。
4. `sftp.NewClient` による SFTP セッション確立。
5. ファイル操作（Upload/Download）。
6. `sftp.Client.Close()` および `ssh.Client.Close()` によるリソース解放。

**【設計の理由】**
* SFTPはステートフルなプロトコルであり、長時間接続を維持すると、ファイアウォールによるアイドルタイムアウトやサーバー側の強制切断が発生しやすくなります。
* バッチ処理において、これらの「切断された接続」を検知して再接続するロジックを実装・維持するのは複雑でバグの温床となります。操作単位で接続・切断を完結させることで、接続状態の管理を不要にし、バッチ処理の堅牢性を高めます。

### 5.2 Atomic Transfer（なぜ一時ファイル経由のRenameか）
アップロード時は以下の手順でアトミック性を担保する。

1. `remotePath + ".tmp." + uuid` で一時ファイルを作成。
2. データを転送。
3. `sftp.Rename(tmpPath, remotePath)` を実行して確定させる。

**【設計の理由】**
* SFTP転送は時間がかかる場合があり、転送中のファイルを後続のシステムが読み込んでしまうと、不完全なデータ（Partial Read）を処理してしまいます。
* ファイルシステムレベルでアトミック（不可分）な操作である `Rename` を最後に実行することで、「転送が完全に完了したファイルのみ」を後続システムに公開することが可能になります。

### 5.3 セキュリティ（なぜ Host Key Verification が必須か）
* `InsecureIgnoreHostKey` は使用禁止とする。
* `known_hosts` ファイルの読み込みに失敗した場合は接続を拒否する。

**【設計の理由】**
* SFTP接続において Host Key Verification を行わない場合、中間者攻撃（MITM: Man-in-the-Middle Attack）に対して脆弱になります。
* バッチ処理で扱うデータには機密情報が含まれることが多いため、接続先サーバーが意図したものであることを検証することは、セキュリティ上の必須要件です。

### 5.4 Context Cancellation / Timeout（なぜ手動実装が必要か）
Go の `context.Context` を尊重し、接続・認証・転送の各フェーズでキャンセルを伝播させる。

**【設計の理由】**
* 標準的な SSH/SFTP ライブラリは、`context.Context` を渡すだけではネットワーク I/O のキャンセルを自動的に行わない場合があります。
* バッチ処理が停止した際に、ネットワーク待ちでプロセスがハングアップすることを防ぐため、I/O 操作の各段階で Context の状態をチェックし、必要に応じて接続を強制終了させる仕組みを実装します。

## 6. JSL との統合
Tasklet として `sftp-push` および `sftp-pull` を提供する。

```yaml
steps:
  - name: download
    tasklet:
      type: sftp-pull
      connection: "partner-a"
      remote-path: "/outbound/"
      local-path: "/data/input/"
```

## 7. 今後の拡張性
* **ディレクトリ走査**:
    * `ListObjects` 実装によるディレクトリ内のファイル一括取得。
* **接続の最適化**:
    * パフォーマンス要件が厳しくなった場合、接続を維持するコネクションプール機能の追加を検討する（ただし、まずはオンデマンド方式で安定性を優先する）。

# Design: SFTP Storage Adapter

## 1. 目的
surfin バッチフレームワークにおいて、外部システムとのファイル連携を強化するため、SFTP（SSH File Transfer Protocol）によるファイル転送機能を追加する。

## 2. 要件
* **SFTP転送**: SFTPサーバーへのファイルアップロード（Push）およびダウンロード（Pull）をサポートする。
* **接続管理**: 接続の維持（コネクションプール）は行わず、Execution Scope（JobExecution/PartitionExecution）単位で接続を管理・再利用する。
* **セキュリティ**: SSH Host Key Verification を必須とし、安全な通信を保証する。
* **アトミック転送**: 転送中の不完全なファイルが公開されることを防ぐため、一時ファイル経由の Rename 処理をサポートする。
* **コンテキスト対応**: `context.Context` によるタイムアウトおよびキャンセル処理をサポートする。

## 3. 設計方針
* **ライブラリ**: `golang.org/x/crypto/ssh` および `github.com/pkg/sftp` を採用する。
* **Chunk-oriented モデル**: ファイル転送を Tasklet ではなく `ItemReader` / `ItemWriter` として実装する。これにより、ストリーミング処理によるメモリ効率の向上と、Surfin のトランザクション・チェックポイント機能との統合を実現する。
* **ステートレスな操作**: 接続のライフサイクルを Adapter 内部に隠蔽し、利用側は接続状態を意識せずに操作できる API を提供する。
* **設定管理**: 認証情報やホスト情報は `application.yaml` で管理し、環境変数展開をサポートする。

## 4. 設定仕様 (StorageConfig)
`application.yaml` における設定構造は以下の通りとする。

```yaml
surfin:
  sftp:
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

### 5.1 接続ライフサイクル（なぜ Execution Scope 単位か）
SFTP Adapter 内部に Connection Manager を配置し、以下のライフサイクルで管理する。

1. **Lazy Connection**: Adapter 初期化時には接続せず、最初の操作要求時に接続を確立する。
2. **Connection Reuse**: 同一 Execution Scope 内で有効な SSH Connection が存在する場合は再利用する。
3. **Invalidation**: 通信障害や認証エラーが発生した場合は接続を破棄し、必要に応じて再接続する。
4. **Runtime Shutdown**: Runtime 終了時に管理しているすべての接続を適切に Close する。

**【設計の理由】**
操作ごとの使い捨て接続では、連続するファイル転送において毎回 SSH ハンドシェイクが発生し、パフォーマンス上のボトルネックとなります。Surfin の実行モデル（JobExecution/PartitionExecution）に接続の寿命を紐付けることで、並行実行時の独立性を保ちつつ、同一スコープ内での効率的な再利用を実現します。

### 5.2 Atomic Transfer（なぜ一時ファイル経由のRenameか）
アップロード時は以下の手順でアトミック性を担保する。

1. `remotePath + ".tmp." + uuid` で一時ファイルを作成。
2. データを転送。
3. `sftp.Rename(tmpPath, remotePath)` を実行して確定させる。

**【設計の理由】**
SFTP転送は時間がかかる場合があり、転送中のファイルを後続のシステムが読み込んでしまうと、不完全なデータ（Partial Read）を処理してしまいます。ファイルシステムレベルでアトミック（不可分）な操作である `Rename` を最後に実行することで、「転送が完全に完了したファイルのみ」を後続システムに公開することが可能になります。

### 5.3 セキュリティ（なぜ Host Key Verification が必須か）
* `InsecureIgnoreHostKey` は使用禁止とする。
* `known_hosts` ファイルの読み込みに失敗した場合は接続を拒否する。

**【設計の理由】**
SFTP接続において Host Key Verification を行わない場合、中間者攻撃（MITM: Man-in-the-Middle Attack）に対して脆弱になります。バッチ処理で扱うデータには機密情報が含まれることが多いため、接続先サーバーが意図したものであることを検証することは、セキュリティ上の必須要件です。

### 5.4 Context Cancellation / Timeout（なぜ手動実装が必要か）
Go の `context.Context` を尊重し、接続・認証・転送の各フェーズでキャンセルを伝播させる。

**【設計の理由】**
標準的な SSH/SFTP ライブラリは、`context.Context` を渡すだけではネットワーク I/O のキャンセルを自動的に行わない場合があります。バッチ処理が停止した際に、ネットワーク待ちでプロセスがハングアップすることを防ぐため、I/O 操作の各段階で Context の状態をチェックし、必要に応じて接続を強制終了させる仕組みを実装します。

## 6. JSL との統合
SFTP は `ItemReader` および `ItemWriter` として実装し、Chunk 構成で利用する。

```yaml
steps:
  - name: sftp-copy-step
    chunk:
      reader:
        type: sftp-reader
        connection: "partner-a"
        remote-path: "/outbound/data.csv"
      writer:
        type: sftp-writer
        connection: "partner-a"
        remote-path: "/inbound/result.csv"
```

## 7. 今後の拡張性
* **ディレクトリ走査**: `ListObjects` 実装によるディレクトリ内のファイル一括取得。
* **接続の最適化**: パフォーマンス要件が厳しくなった場合、接続を維持するコネクションプール機能の追加を検討する（ただし、まずは Execution Scope 単位の管理で安定性を優先する）。

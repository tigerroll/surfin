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
* **汎用的なコンポーネント**: SFTP 専用の Reader/Writer ではなく、既存の `StorageAdapter` インターフェースを利用した汎用的な `fileCopyItemReader` / `fileCopyItemWriter` を実装する。これにより、SFTP、S3、GCS を透過的に扱う。
* **接続管理の抽象化**: `StorageProvider` を介して接続を解決し、Adapter 内部で Execution Scope に紐づく接続ライフサイクルを管理する。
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

### 5.1 接続ライフサイクル（Execution Scope 単位）
SFTP Adapter 内部に Connection Manager を配置し、以下のライフサイクルで管理する。

1. **Lazy Connection**: Adapter 初期化時には接続せず、最初の操作要求時に接続を確立する。
2. **Connection Reuse**: 同一 Execution Scope 内で有効な SSH Connection が存在する場合は再利用する。
3. **Invalidation**: 通信障害や認証エラーが発生した場合は接続を破棄し、必要に応じて再接続する。
4. **Runtime Shutdown**: Runtime 終了時に管理しているすべての接続を適切に Close する。

### 5.2 Atomic Transfer（一時ファイル経由のRename）
アップロード時は以下の手順でアトミック性を担保する。

1. `remotePath + ".tmp." + uuid` で一時ファイルを作成。
2. データを転送。
3. `sftp.Rename(tmpPath, remotePath)` を実行して確定させる。

### 5.3 セキュリティ（Host Key Verification）
* `InsecureIgnoreHostKey` は使用禁止とする。
* `known_hosts` ファイルの読み込みに失敗した場合は接続を拒否する。

### 5.4 Context Cancellation / Timeout
Go の `context.Context` を尊重し、接続・認証・転送の各フェーズでキャンセルを伝播させる。

## 6. JSL との統合
SFTP 固有の Reader/Writer ではなく、汎用的な `fileCopyItemReader` および `fileCopyItemWriter` を利用する。これらは `StorageProvider` を通じて `StorageAdapter` を取得し、プロトコルを意識せずにファイル操作を行う。

```yaml
steps:
  - name: sftp-copy-step
    chunk:
      reader:
        ref: fileCopyItemReader
        properties:
          storageRef: "partner-a"
          sourceDir: "/outbound/"
      writer:
        ref: fileCopyItemWriter
        properties:
          storageRef: "partner-a"
          destDir: "/inbound/"
```

*   **`ref`**: 汎用的なファイルコピーコンポーネントを指定する。
*   **`properties.storageRef`**: `StorageProvider` が解決する接続名を指定する。
*   **`properties.sourceDir`**: 読み込み対象のディレクトリを指定する。
*   **`properties.destDir`**: 書き込み先のディレクトリを指定する。

## 7. 今後の拡張性
*   **ディレクトリ走査**: `ListObjects` 実装によるディレクトリ内のファイル一括取得。
*   **接続の最適化**: パフォーマンス要件が厳しくなった場合、接続を維持するコネクションプール機能の追加を検討する。
*   **データ検証（Processor）**: `Processor` を追加することで、メモリ上にロードされたファイル内容に対してハッシュチェックやフォーマット検証を行い、整合性を担保する処理をパイプラインに組み込むことが可能である。

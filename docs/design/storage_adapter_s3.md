# Design: S3 Compatible Storage Adapter

## 1. 目的
現在、`surfin` バッチフレームワークでは `local` および `gcs` ストレージアダプタを提供している。<br/>これに加え、AWS S3、Cloudflare R2、および MinIO などのS3互換ストレージをサポートする汎用的なS3アダプタを実装し、ストレージの選択肢を拡大する。

## 2. 要件
*   **S3互換性**: AWS S3だけでなく、Cloudflare R2やMinIOなどのS3互換ストレージへの接続をサポートする。
*   **認証の柔軟性**:
    *   本番環境（AWS ECS/EKS等）では IAM Role を使用した認証を優先する。
    *   開発環境やR2などでは、アクセスキーとシークレットキーによる静的認証をサポートする。
*   **エミュレータ対応**: ローカル開発環境でのエミュレータ利用を想定し、カスタムエンドポイントおよび Path Style アクセスをサポートする。

## 3. 設計方針
AWS SDK for Go v2 を採用する。同SDKはデフォルトで認証プロバイダーチェーン（環境変数、共有設定、IAM Role等）を自動的に解決するため、IAM Roleのサポートを容易に実現できる。

### 3.1 設定仕様 (`StorageConfig`)
`pkg/batch/adapter/storage/config/config.go` に以下のフィールドを追加済み。

```yaml
storage:
  my-s3-bucket:
    type: "s3"
    bucket_name: "my-bucket"
    # S3互換用設定
    endpoint: "http://localhost:9000" # エミュレータ用（AWS S3の場合は空で良い）
    region: "us-east-1"
    access_key: "..."                 # R2や開発環境用（IAM Role時は空で良い）
    secret_key: "..."                 # R2や開発環境用（IAM Role時は空で良い）
    use_path_style: true              # エミュレータ用（R2/MinIOで必要）
```

## 4. 実装詳細

### 4.1 パッケージ構成
`pkg/batch/adapter/storage/s3/` 配下に以下のファイルを配置する。
*   `adapter.go`: `s3Adapter` 構造体および `S3Provider` の実装。
*   `module.go`: Fx モジュールの定義。

### 4.2 認証戦略
`NewS3Adapter` において、認証情報は以下のように解決する。

1.  `config.LoadDefaultConfig` を使用し、SDKのデフォルトプロバイダーチェーンをロードする。
2.  設定ファイルに `access_key` と `secret_key` が明示されている場合のみ、`credentials.NewStaticCredentialsProvider` をオプションとして追加する。
3.  キーが未指定の場合、SDKは自動的に環境変数やIAM Role（インスタンスプロファイル）を探索する。

### 4.3 クライアント初期化
`s3.NewFromConfig` のオプション引数を利用して、エンドポイントとパススタイルを制御する。

```go
s3Options := func(o *s3.Options) {
    if cfg.Endpoint != "" {
        o.BaseEndpoint = aws.String(cfg.Endpoint)
    }
    o.UsePathStyle = cfg.UsePathStyle
}
client := s3.NewFromConfig(awsCfg, s3Options)
```

### 4.4 インターフェースの実装
`s3Adapter` は `storage.StorageAdapter` インターフェースを実装する。
*   `Upload`: `manager.Uploader` を使用し、マルチパートアップロードをサポートする。
*   `Download`: `client.GetObject` を使用し、`io.ReadCloser` を返す。
*   `ListObjects`: `s3.ListObjectsV2` を使用し、ページネーションを処理する。
*   `DeleteObject`: `s3.DeleteObject` を使用する。
*   `Exists`: `s3.HeadObject` を使用して確認する。

## 5. 今後の拡張性
*   **署名付きURL**: 必要に応じて、一時的なアクセス権限を発行する機能の追加を検討する。
*   **バケット自動作成**: 設定に応じて、存在しないバケットを自動的に作成するオプションの追加。

# km-wechat-api

Minimal Go API scaffold using Gin.

## Run

```bash
go run .
```

## Build for Ubuntu

```bash
./build.sh
```

The default output is `dist/km-wechat-api`, built for `linux/amd64` with `CGO_ENABLED=0`.

## Health check

```bash
curl http://localhost:8080/healthz
```

## WeChat Official Account Callback

Configure these environment variables before enabling the callback in WeChat Public Platform:

```bash
export WECHAT_TOKEN="your-token"
export WECHAT_APP_ID="your-app-id"
export WECHAT_AES_KEY="your-encoding-aes-key"
```

Callback endpoint:

```text
/wechat/callback
```

It supports:
- `GET` verification in plain or secure mode
- `POST` encrypted message receiving, decryption, and encrypted echo reply

## Fast Note Sync Write-Back

Incoming WeChat messages can be appended into a Fast Note Sync note after the callback decrypts them.

Configure the Fast Note Sync target in `fast_note_sync.json`:

```json
{
  "base_url": "http://localhost:9000",
  "token": "your-fast-note-sync-token",
  "vault": "MyVault",
  "note": "wechat-inbox.md"
}
```

Set `FAST_NOTE_SYNC_CONFIG_FILE` if you want to use a different file path.

At startup the service will verify the configured token once and log the result.
When the append call succeeds, the callback replies with `保存成功`.

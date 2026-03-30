# CLAUDE.md

## What this is

An MCP server that lets AI assistants search and download Android APKs from the Google Play Store. It uses anonymous authentication via the Aurora Store token dispenser (no Google account needed) and communicates with the Google Play FDFE API over protobuf.

## Package responsibilities

- **auth** — Anonymous token acquisition from the Aurora Store token dispenser. Rotates through device profiles on failure. Caches tokens to `~/.config/apkdl-mcp/auth-{arch}.json`. Tokens are refreshed after 50 minutes (before the ~1h Google expiry).
- **client** — HTTP client for the Google Play FDFE API. Handles auth header construction, 401 retry with token invalidation, and the four API operations: Details, Search, Purchase, Delivery.
- **tools** — MCP tool definitions grouped by domain (apps: search + info; download: download + splits). This is where new user-facing capabilities go.
- **internal/api** — FDFE URL constants, header names, and default values. No logic.
- **internal/config** — Reads and persists `~/.config/apkdl-mcp/config.json` (arch preference, output directory, optional custom dispenser URL). Created with defaults on first run.
- **internal/debug** — HTTP traffic logging with credential redaction. Enabled via `APKDL_DEBUG`.
- **internal/proto** — Pure-Go protobuf wire-format decoder using `google.golang.org/protobuf/encoding/protowire`. Parses Google Play API responses (search results, app details, delivery URLs) without needing .proto definitions.
- **internal/profiles** — Embeds 23 device profile `.properties` files (copied from Aurora Store). Loaded at startup and rotated during token acquisition.

## Authentication model

No Google account is required. Tokens are obtained from the Aurora Store public token dispenser:

1. A device profile (one of 23 `.properties` files from Aurora Store) is posted as JSON to `https://auroraoss.com/api/auth`.
2. The dispenser returns `authToken`, `gsfId`, `dfeCookie`, and other fields.
3. These are injected as HTTP headers (`Authorization: Bearer`, `X-DFE-Device-Id`, `X-DFE-Cookie`) into every FDFE API call.
4. If one profile is rejected, the next is tried automatically.
5. Tokens are cached on disk for 50 minutes.

## FDFE API flow for downloads

1. `Details` — fetch app metadata including version code
2. `Purchase` — mark the app as "installed" (non-fatal if it fails)
3. `Delivery` — get download URLs for base APK, split APKs, OBB files, asset packs
4. Stream each URL to disk

## Protobuf decoding

Google Play returns binary protobuf. Field paths (by number):

- **Details**: `ResponseWrapper[1] → Payload[2] → DetailsResponse[4] → DocV2`
  - DocV2: `1`=package, `5`=title, `6`=developer, `13`=DocDetails, `14`=rating
  - DocDetails → AppDetails: `3`=versionCode, `4`=versionString, `61`=downloads
- **Search**: recursive tree walk — a DocV2 is identified by `f1` containing "." without spaces and a non-empty `f5`
- **Delivery**: `ResponseWrapper[1] → Payload[21|5|4|6] → DeliveryResponse[2] → AppDeliveryData`
  - AppDeliveryData: `3`=downloadUrl, `15`=splits (repeated), `4`=cookies/OBBs (repeated)

## Building

```bash
make build      # current platform
make build-all  # cross-compile
make install    # install to /usr/local/bin
```

## Configuration

Config file: `~/.config/apkdl-mcp/config.json`

```json
{
  "default_arch": "arm64",
  "output_dir": ".",
  "dispenser_url": ""
}
```

- `default_arch`: `"arm64"` or `"armv7"`
- `output_dir`: default download directory
- `dispenser_url`: optional custom dispenser (leave empty for Aurora Store default)

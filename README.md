# Samuel Portal references

This repository contains the portal's project catalog, curated Markdown and Go reference synchronizer. Go 1.26 or later builds the sync executable.

```sh
go build -o /tmp/portal-sync ./cmd/portal-sync
/tmp/portal-sync -root . -only Armorial-Core
/tmp/portal-sync -root . -pack /tmp/portal-references
```

Set `GITHUB_TOKEN` in the environment for full sync. The token is sent to the GitHub API. Generated files, state and the lock live in `content/references/generated/`. Hand-maintained `*.en.md` files in that directory are canonical. On a failed topic refresh, the last successful shard remains available.

Publish packs only from data approved for the intended audience. Packs contain the catalog, Markdown shards and sync status plus `references-manifest.json`. The manifest records the format version and an ordered per-file SHA-256 index. Its content version is derived from that index. Pass the unpacked directory to the portal via `PORTAL_DATA_ROOT`.

Use `-canonical-only` to package tracked canonical sources without the generated snapshots or their sync state. The pack destination must be a new directory.

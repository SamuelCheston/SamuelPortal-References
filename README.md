# Samuel Portal references

This repository contains the portal's project catalog, curated Markdown and Go reference synchronizer. Go 1.26 or later builds the sync executable.

This repository supplies the catalog and hand-maintained references used by [the Go portal](https://github.com/SamuelCheston/SamuelPortal-Chat/tree/go-migration). The [Next.js branch](https://github.com/SamuelCheston/SamuelPortal-Chat/tree/main) keeps its own content and sync script. The private SamuelPortal-ModelLab repository owns the ongoing Go evaluation and routing experiments. The same source paths can hold different branch-specific material, including the visitor model settings and health API notes.

```sh
go build -o /tmp/portal-sync ./cmd/portal-sync
/tmp/portal-sync -root . -only Armorial-Core
/tmp/portal-sync -root . -pack /tmp/portal-references
```

Set `GITHUB_TOKEN` in the environment for full sync. The token is sent to the GitHub API. Generated files, state and the lock live in `content/references/generated/`. Hand-maintained `*.en.md` files in that directory are canonical. On a failed topic refresh, the last successful shard remains available.

Publish packs only from data approved for the intended audience. Packs contain the catalog, Markdown shards and sync status plus `references-manifest.json`. The manifest records the format version and an ordered per-file SHA-256 index. Its content version is derived from that index. Repacking the same snapshot produces the same version. A later sync can update bookkeeping in the state and translation queue even when the project shards match. Pass the unpacked directory to the portal via `PORTAL_DATA_ROOT`.

Use `-canonical-only` to package the root references and the `*.en.md` canonical files under `generated/`. It skips the other generated snapshots and their sync state. The pack destination must be a new directory.

For periodic updates, install the units in `deploy/systemd/` with the source checkout at `~/portal-references/work` and its sync executable at `~/portal-references/bin/portal-sync`. The daily service calls `-publish`, which syncs first and updates `~/portal-references/packs/latest` when a refresh writes new material. Partial refreshes keep the last successful copy of each failed shard and exit with a failure status. A refresh that produces no material leaves the published pack in place. The application release tool can follow that symlink while pinning each deployed release to its resolved version.

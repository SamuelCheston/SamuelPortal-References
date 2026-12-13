# SamuelPortal-References 工作规则

- 此仓提供 Go 门户的项目目录、人工资料和版本化资料包。项目目录见 [content/config/projects.json](content/config/projects.json)，同步和打包入口见 [README](README.md)。
- `content/references/` 中的人工资料及 `content/references/generated/` 下人工维护的 `*.en.md` 是正本。其他生成分片和同步状态通过 `portal-sync` 更新。修改同步流程时，保留失败来源的最后一份成功分片。
- 使用 `go test ./...` 验证同步和打包逻辑。用 `portal-sync -canonical-only -pack` 在一个尚不存在的临时路径验证人工资料包。修改包格式时检查 `references-manifest.json`、同一快照的版本稳定性、Go 门户读取和既有资料包的兼容性。
- `-pack` 用于生成待验收的资料包，`-publish` 用于发布并更新共享的 `latest`。发布前核对资料适用的受众。

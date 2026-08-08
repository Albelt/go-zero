# AGENTS.md

## 仓库目的

本仓库是基于官方 [zeromicro/go-zero](https://github.com/zeromicro/go-zero) 的定制化 fork。

维护目标：

- 持续跟随官方仓库的最新代码，及时获得官方新增的 feature、bug fix、依赖升级和安全修复。
- 在 `custom` 分支保留官方仓库暂未提供、但本项目需要的定制化功能。
- 定期将官方 `master` 的更新同步到本仓库，并重新验证定制功能与官方变更的兼容性。

远程仓库约定：

```text
origin   git@github.com:Albelt/go-zero.git
upstream https://github.com/zeromicro/go-zero.git
```

其中 `origin` 是本项目维护的 fork，`upstream` 是官方仓库。涉及官方最新代码时，以 `upstream/master` 为准，不以长期未同步的本地分支为准。

## 分支职责

### `master`

`master` 是官方代码同步基线，只应保持与 `upstream/master` 一致，不在此分支直接开发定制功能。

维护要求：

- 定期从 `upstream/master` 快进同步。
- 不直接提交业务或框架定制代码。
- 同步完成后可推送到 `origin/master`，作为本仓库的官方代码基线。
- 同步后检查 `git diff master...upstream/master`，确认没有本地独有改动。

### `custom`

`custom` 是面向本项目的定制开发分支，基于最新的 `master` 开发，允许包含官方仓库没有的功能或行为调整。

维护要求：

- 所有定制化修改都提交到 `custom` 或从 `custom` 派生的个人开发分支，不直接提交到 `master`。
- 定期把最新 `master` 同步到 `custom`。
- 定制提交应保持职责单一、提交说明清晰，便于后续重新应用、审查和定位与官方代码的差异。
- 每次同步官方代码后，必须重新运行受影响模块的测试，并检查定制功能是否仍然有效。

## 官方代码同步流程

开始同步前，先确认工作区干净并记录当前分支：

```bash
git status --short
git branch --show-current
```

### 更新官方基线

```bash
git fetch upstream
git switch master
git merge --ff-only upstream/master
```

如果需要更新自己的 fork：

```bash
git push origin master
```

### 更新定制分支

`custom` 为个人维护或允许改写历史时，优先使用 rebase，使定制提交保持在最新官方代码之后：

```bash
git switch custom
git rebase master
```

如果 `custom` 已被多人共享，或不希望改写远程历史，则使用 merge：

```bash
git switch custom
git merge master
```

发生冲突时，只解决能够明确判断的官方代码与定制代码冲突；无法确认业务语义时，暂停并人工确认，不要直接选择一侧覆盖另一侧。

同步完成后检查提交和差异：

```bash
git log --graph --decorate --oneline --all -n 30
git log --oneline master..custom
git diff --stat master...custom
git diff --check
```

完成代码验证后，再根据分支协作约定推送。rebase 改写远程 `custom` 历史时，必须确认没有其他人基于该分支开发，并优先使用 `--force-with-lease`；未获得明确授权时，不执行强制推送。

## 当前分支基线

截至本文档更新时：

```text
upstream/master = 2bd5b849
origin/master   = 2bd5b849
master          = 2bd5b849
custom          = 6340c87e
```

当前 `custom` 相比 `master` 包含 2 个定制提交。官方同步后，应重新验证路由信息注入与 Redis Sentinel 故障转移两项定制功能。

## 定制化提交清单

以下提交是当前 `custom` 相比官方同步基线 `master` 的独有提交。新增或修改定制功能时，应同步更新本清单，说明其目的和影响范围。

### `d7711e8f` feat: 新增获取 HTTP 路由信息的中间件，通过配置开启（默认开启）

- 修改 `rest/config.go`：增加路由信息中间件配置。
- 修改 `rest/engine.go`：根据配置注册路由信息中间件。
- 新增 `rest/handler/injecthandler.go`：实现路由信息注入逻辑。
- 当前差异：3 个文件，新增 56 行。
- 目的：为请求处理链提供 HTTP 路由信息，并允许通过配置控制是否启用。

### `6340c87e` feat(redis): 支持 Sentinel 故障转移客户端

- 修改 `core/stores/redis/conf.go` 与 `redis.go`：增加 `SentinelType`、`MasterName`、`SentinelUser`、`SentinelPass`，并保持 node、cluster 的既有入口与命令 API 不变。
- 新增 `core/stores/redis/redissentinelmanager.go`：通过 `redis.NewFailoverClient` 发现当前 master；缓存键和连接池指标标签使用安全摘要，不泄露 Redis 或 Sentinel 密码。
- 修改 `redisblockingnode.go`：Sentinel 阻塞命令使用独立 `PoolSize=1` 的 FailoverClient，避免占满普通连接池。
- 修改 `durationhook.go`：慢日志脱敏 `AUTH`、`HELLO ... AUTH`、`CONFIG SET requirepass` 与 `ACL` 密码参数。
- 增加 Sentinel 配置、认证映射、地址去重、TLS/Protocol/Identity、hook、资源缓存隔离、阻塞连接和密码脱敏测试。
- 当前差异：10 个文件，新增 605 行、删除 40 行。
- 兼容边界：当前 go-redis v9.21.0 的 `FailoverOptions` 不支持 `MaintNotificationsConfig`；该配置无法传给 Sentinel 客户端，其他已有 Redis 客户端行为保持传递。
- 验证：`go test ./core/stores/redis/...`、`go test ./core/stores/...`、`go test ./...` 通过；使用 Telepresence 代理 `10.244.0.0/16` 后，已验证 Sentinel 发现 master、SET/GET，以及切主后自动切换到新 master。

查看当前全部定制提交：

```bash
git log --oneline master..custom
```

查看定制代码与官方基线的文件差异：

```bash
git diff --stat master...custom
git diff master...custom
```

## Tag 维护

Tag 用于标记可复现的定制版本，不应移动已发布的 tag。当前历史上存在 `v1.8.3-custom` 和 `v1.8.5-custom`，二者曾指向同一个旧的定制提交；后续发布应基于同步后的官方版本使用新的、与实际基线一致的版本号创建 tag。

创建新 tag 前确认：

```bash
git switch custom
git log -1 --oneline
git log --oneline master..custom
```

确认无误后再创建并推送 annotated tag：

```bash
git tag -a <custom-version> -m "基于 go-zero <upstream-version> 的定制版本"
git push origin <custom-version>
```

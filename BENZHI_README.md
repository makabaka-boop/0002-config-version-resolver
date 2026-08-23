# Config Version Resolver

配置版本依赖解析与冲突检测服务。面向发布工程师、SRE 与配置平台使用者，在
上线前对多个版本化配置包之间的依赖约束进行解析，输出确定性的锁定结果；当
多个包对同一依赖提出不相容约束时，明确拒绝并返回冲突明细。

## 功能概览

- SemVer 解析与比较（忽略构建元数据，预发布版本低于正式版）
- 约束语法解析与归一化（`>=`、`<=`、`>`、`<`、`=` 及逗号分隔合取范围）
- 依赖解析、冲突检测、确定性排序
- 基于 SHA-256 输入哈希的幂等、可复现结果
- SQLite（WAL 模式）持久化 + 审计留痕
- lockfile 导出/导入校验（确定性字节输出）
- 依赖图接口（节点 + 边，供前端渲染）
- 两次解析结果的差异对比（diff）
- 审批流（RESOLVED 后可发起审批，批准/拒绝）
- 终态 webhook 通知（可选，`WEBHOOK_URL`）
- REST API + 内嵌可操作前端页面（`go:embed` 嵌入，无独立前端构建）

## 目录结构

```
cmd/server/main.go           入口与装配
internal/config               环境配置（端口、SQLite 路径、webhook）
internal/model                领域实体
internal/semver               SemVer 解析与比较
internal/parser               约束语法解析与归一化
internal/resolver             依赖解析、冲突检测、确定性排序
internal/store                SQLite 访问层
internal/httpapi              路由、DTO 绑定、错误映射、中间件
internal/httpapi/web/static   内嵌前端资源（embed）
scripts/smoke_test.sh         启动冒烟测试
```

## 标准构建 / 运行 / 测试命令

```bash
go build ./...          # 编译全部包
go run ./cmd/server     # 启动服务（默认监听 :8080）
go test ./...           # 运行全部测试（如有）
bash scripts/smoke_test.sh  # 端到端冒烟测试（真实启动服务并用 curl 验证）
```

## 环境变量

| 变量          | 默认值       | 说明                                   |
| ------------- | ------------ | -------------------------------------- |
| `PORT`        | `8080`       | HTTP 服务监听端口                      |
| `SQLITE_PATH` | `resolver.db`| SQLite 数据库文件路径                  |
| `WEBHOOK_URL` | 空（禁用）   | 设置后，终态事件将 POST 到该地址        |

## 主要 API

| Method | Path                                  | 说明                     |
| ------ | ------------------------------------- | ------------------------ |
| POST   | `/api/v1/parses`                      | 提交配置包清单           |
| GET    | `/api/v1/parses/{id}`                 | 查询解析状态             |
| GET    | `/api/v1/parses/{id}/result`          | 锁定结果（仅 RESOLVED）  |
| GET    | `/api/v1/parses/{id}/conflicts`       | 冲突明细（仅 CONFLICTED）|
| GET    | `/api/v1/parses/{id}/audit`           | 审计留痕                 |
| GET/POST | `/api/v1/parses/{id}/lockfile`      | 导出/校验锁定文件        |
| GET    | `/api/v1/parses/{id}/graph`           | 依赖图（节点 + 边）      |
| GET    | `/api/v1/parses/{left}/diff/{right}`  | 两次解析结果差异对比     |
| POST/GET | `/api/v1/parses/{id}/approval`      | 发起/查询审批            |
| POST   | `/api/v1/approvals/{id}/approve`      | 批准审批                 |
| POST   | `/api/v1/approvals/{id}/reject`       | 拒绝审批                 |
| GET    | `/api/v1/parses?page=&size=&status=`  | 分页历史                 |
| GET    | `/healthz`                            | 健康检查（`status:ok`）  |

## 示例请求

```bash
curl -X POST http://localhost:8080/api/v1/parses \
  -H 'Content-Type: application/json' \
  -d '{"packages":[{"name":"app","version":"1.0.0","dependencies":[{"name":"lib","constraint":">=1.2.0,<2.0.0"}]},{"name":"lib","version":"1.5.0"}]}'
```

## 评测镜像说明

- 构建：`./build_benzhi_docker.sh my-go-task`（默认 `linux/amd64`）
- 另一架构：`./build_benzhi_docker.sh my-go-task linux/arm64`
- 进入容器：`docker run -it my-go-task:latest`（启动后进入 bash）
- 容器内保留完整 Go 工具链，依赖已在构建阶段 `go mod download` 预下载，
  离线即可 `go build ./...` / `go test ./...`。

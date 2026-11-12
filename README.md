<h1 align="center">LGO-Cache</h1>

<p align="center">
  <b>Go 分布式缓存原型</b> · 从本地 LRU 到跨节点取值，串起一条可读、可测的缓存链路
</p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.24.4+-00ADD8?style=flat-square&logo=go&logoColor=white" />
  <img alt="gRPC" src="https://img.shields.io/badge/RPC-gRPC-244C5A?style=flat-square" />
  <img alt="Protobuf" src="https://img.shields.io/badge/Serialization-Protobuf-4285F4?style=flat-square" />
  <img alt="MySQL" src="https://img.shields.io/badge/Storage-MySQL-4479A1?style=flat-square&logo=mysql&logoColor=white" />
</p>

<p align="center">
  <a href="#-功能">功能</a> ·
  <a href="#-架构">架构</a> ·
  <a href="#-快速开始">快速开始</a> ·
  <a href="#-开发与测试">开发与测试</a> ·
  <a href="#-当前边界">当前边界</a>
</p>

---

LGO-Cache 是一个基于 Go 的分布式缓存学习项目。围绕 **HTTP 请求 → Bloom 过滤 → 本地缓存 → 一致性哈希选节点 → gRPC 取值 → 数据源回源**，实现缓存淘汰、同 key 并发请求合并和节点间通信。

缓存核心通过 `Getter` 接口接入数据源；当前示例使用 GORM 读取 MySQL 中的 key/value。各模块独立组织，适合逐步阅读源码、编写对照实验，理解缓存命中、回源和远端请求之间的关系。

> 当前定位是可研究和改进的原型，而非生产缓存产品。仓库仍有待修复的边界问题，尚未提供经过验证的生产吞吐、尾延迟或可用性指标。请在隔离环境中运行。

## ✨ 功能

| 能力 | 说明 |
| --- | --- |
| 🗃️ **本地 LRU** | 使用 map 与双向链表组织缓存，按 key/value 字节数估算容量，支持淘汰回调 |
| 🔀 **一致性哈希** | 使用 CRC32 哈希环与虚拟节点选择归属节点；RPC 示例每个节点配置 50 个虚拟节点 |
| 🔗 **节点间 RPC** | 使用 gRPC + Protobuf 请求指定 Group 与 key，返回字节值 |
| 🧵 **并发请求合并** | 自实现 singleflight，合并同一 Group 实例中正在进行的同 key 加载；不是跨进程全局锁 |
| 🛡️ **Bloom 过滤** | HTTP 服务启动时读取数据库 key，构建过滤器，提前拒绝确定不在该快照中的 key |
| 🔌 **可替换数据源** | 用 `Getter` / `GetterFunc` 注入回源逻辑，可替换为内存 mock 或数据库查询 |
| 📦 **值隔离** | `ByteView` 在输入和字节切片输出时复制数据，减少外部修改缓存值的风险 |
| 🧪 **分模块验证** | 提供 Group、LRU、一致性哈希和 Bloom 的基础测试，配有分阶段测试计划 |

**实现细节**

- `Group.Get` 先查本地缓存，未命中才进入 singleflight 加载路径。
- 命中远端节点后直接返回结果，当前不会在请求节点额外保存一份远端缓存。
- 远端请求返回错误后，会尝试从请求节点的数据源回源，并填入本地缓存。
- Bloom 的目标误判率参数是 `1e-4`，这是配置参数，不是实测结果；过滤器只位于示例 HTTP 入口。

## 🧭 架构

```mermaid
flowchart LR
  U["HTTP 客户端"] --> H["HTTP API<br/>localhost:9999"]
  H --> B{"Bloom 快照"}
  B -->|"确定不存在"| N["404"]
  B -->|"可能存在"| G["Group.Get"]
  G --> C{"本地 LRU"}
  C -->|"命中"| R["返回 ByteView"]
  C -->|"未命中"| S["singleflight<br/>同 key 加载合并"]
  S --> P{"一致性哈希选节点"}
  P -->|"本节点"| DB[("Getter / MySQL")]
  P -->|"远端节点"| RPC["gRPC + Protobuf<br/>远端 Group"]
  RPC -->|"成功"| R
  RPC -->|"返回错误"| DB
  DB -->|"成功后写入本地缓存"| R
```

**本地演示拓扑**

| 角色 | 地址 | 说明 |
| --- | --- | --- |
| 缓存节点 1 | `localhost:8001` | gRPC 服务 |
| 缓存节点 2 | `localhost:8002` | gRPC 服务 |
| 缓存节点 3 | `localhost:8003` | gRPC 服务；示例在此节点开启 HTTP API |
| HTTP 入口 | `http://localhost:9999/api?key=Jack` | 返回原始字节内容 |
| 数据源 | `variables.env` 配置的 MySQL | 演示使用独立测试库 |

三个进程共享同一台机器的资源。它们可以展示跨进程路由，不代表已经验证真实多机扩展性。节点地址目前写在 `main.go` 中，不会自动发现或增删节点。

## 🚀 快速开始

### 环境要求

- Go **1.24.4 或更高版本**，以各模块的 `go.mod` 为准
- 用于演示的独立 MySQL 测试库和账号
- 本地空闲端口：8001、8002、8003、9999

> 不要直接执行现有的 `run.bat` / `run.sh`。它们包含初始化清表及进程清理操作；`-load` 会执行 `TRUNCATE TABLE data`。以下流程使用手工准备的独立演示数据，不调用 `-load`。

### 1. 获取代码并关联本地模块

```powershell
git clone https://github.com/AaYang0312/LGO-Cache.git
cd LGO-Cache

# 首次使用，且根目录尚无 go.work 时执行
go work init . ./cache ./database ./middlewares
```

项目包含四个 Go 模块，根模块通过本地 workspace 引用另外三个模块。如果已有 `go.work`，先核对它是否包含上述目录，不要重复初始化。

### 2. 准备独立 MySQL 数据

在专门用于本项目的空测试实例或测试库中建表。应用不会自动创建表，下面的 SQL 只作为隔离环境的建表与合成数据示例，**不要在业务库执行**：

```sql
CREATE DATABASE lgo_cache_demo CHARACTER SET utf8mb4;
USE lgo_cache_demo;

CREATE TABLE data (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    created_at DATETIME(3) NULL,
    updated_at DATETIME(3) NULL,
    deleted_at DATETIME(3) NULL,
    `key` VARCHAR(191) NOT NULL,
    `value` LONGBLOB,
    UNIQUE KEY uk_data_key (`key`),
    KEY idx_data_deleted_at (deleted_at)
);

INSERT INTO data (`key`, `value`) VALUES
    ('Jack', 'Admin'),
    ('Lucy', 'User'),
    ('David', 'User');
```

由数据库管理员准备仅能读取这个测试库的应用账号。根目录新建 `variables.env`，填写你自己的本地测试配置：

```dotenv
DB_USER=lgo_demo_reader
DB_PASSWORD=replace_with_your_local_test_password
DB_HOST=127.0.0.1
DB_PORT=3306
DB_NAME=lgo_cache_demo
```

`variables.env` 必须存在，程序启动时会读取它。该文件已由 `.gitignore` 排除，切勿将真实凭据放进 README、日志或提交记录。

### 3. 构建并启动三个节点

在项目根目录构建：

```powershell
go build -o lgo-cache.exe .
```

随后打开三个终端，均进入项目根目录，分别执行：

```powershell
# 终端 1
.\lgo-cache.exe -port=8001

# 终端 2
.\lgo-cache.exe -port=8002

# 终端 3
.\lgo-cache.exe -port=8003 -api=true
```

必须显式传入 8001、8002 或 8003。当前默认 `-port=8000` 不在示例地址表中，不能直接省略。HTTP 端口固定为 9999，本地演示只在一个节点开启 API。

### 4. 发起查询

```powershell
curl.exe --max-time 10 "http://localhost:9999/api?key=Jack"
curl.exe --max-time 10 "http://localhost:9999/api?key=Lucy"
curl.exe --max-time 10 "http://localhost:9999/api?key=Jack"
```

按上述示例数据，响应应分别为 `Admin`、`User`、`Admin`。结合节点日志观察本地命中、远端取值和回源；不要仅凭重复请求就断言所有请求都命中入口节点的缓存。

结束时，在三个终端中分别按 `Ctrl+C`。不要按程序名称批量结束系统中其他进程。

> 这些命令根据当前源码整理，本次文档更新没有启动服务或连接 MySQL，也未将这套演示标记为端到端验收通过。

## 📁 项目结构

```text
LGO-Cache/
├── main.go                         # HTTP 入口、静态节点拓扑、MySQL Getter
├── go.mod                          # 主程序模块
├── cache/                          # 缓存核心模块
│   ├── group.go                    # Group、回源和并发合并链路
│   ├── cache.go                    # 带互斥锁的 LRU 包装
│   ├── byteview.go                 # 缓存值与字节切片复制
│   ├── peers.go                    # 节点选择与取值接口
│   ├── rpc.go                      # gRPC 客户端和服务端
│   ├── cachepb/                    # Protobuf 定义及生成代码
│   ├── consistenthash/             # 一致性哈希与虚拟节点
│   ├── lru/                        # 容量统计和 LRU 淘汰
│   └── singleflight/               # 同 key in-flight 请求合并
├── database/mysql/                 # GORM 数据访问与演示初始化
├── middlewares/bloomfilter/         # Bloom 过滤器
├── TEST_PLAN_2026-11-12.md           # 隔离测试与压测计划
├── run.bat / run.sh                 # 旧演示脚本，运行前须审查
└── variables.env                   # 本地配置，自行创建，不入库
```

## 🧪 开发与测试

### 不连接 MySQL 的基础测试

从项目根目录进入各自模块运行：

```powershell
cd cache
go test ./... -count=1 -timeout=60s
cd ../middlewares
go test ./... -count=1 -timeout=60s
cd ..
```

`cache/group_test.go` 使用内存 map 模拟数据源。现有测试覆盖基础读取、部分 LRU 淘汰、一致性哈希和 Bloom 已加入 key 查询，但不能替代并发、故障及容量边界验证。

- 不要直接运行数据库测试：`database/mysql/mysql_test.go` 含固定连接配置及写入操作，需先改为独立测试库。
- 根目录 `go test ./...` 不会自动遍历所有嵌套模块；根包还会在初始化时读取 `variables.env`。
- `go test -race` 需要平台、CGO 和 C 工具链支持；未运行或不支持时，应记录为未验证，不能记为通过。

### 分阶段验证

完整步骤见 [Windows 测试计划](TEST_PLAN_2026-11-12.md)。

| 阶段 | 验证重点 | 主要证据 |
| --- | --- | --- |
| 正确性回归 | LRU 更新、缺失 key、并发加载、失败与 panic 清理 | 断言结果、错误、race 记录 |
| 模拟数据源 | singleflight / Bloom 对照、可控回源延迟 | 实际加载次数、结果正确性、延迟分布 |
| 独立 MySQL | 缓存与直接查询的公平对照 | 实际 SQL 次数、命中率、成功吞吐、P95/P99 |
| HTTP 与三节点 | 冷热数据、本地和远端路径、失效与恢复 | 端到端延迟、错误率、CPU/内存、配置与原始日志 |

当前不公布性能数字：历史隔离修复版本的模拟结果不能直接算作此工作区的通过记录，模拟回源次数也不能换算成真实数据库 QPS。测试计划是后续工作的入口，不是测试报告。

## ⚠️ 当前边界

当前源码有以下限制，建议在扩大压测或用于真实业务前逐项修复、验证：

| 项目 | 当前情况 |
| --- | --- |
| LRU 同 key 更新 | 更新分支与链表节点类型约定不一致，后续读取或淘汰存在类型断言失败风险 |
| 数据源缺失 key | 示例 Getter 直接访问查询结果的第一个元素，空结果需先判断 |
| 并发加载 | singleflight 尚无 panic 清理与等待取消；加载闭包内缺少第二次缓存检查 |
| RPC 生命周期 | 每次请求建立并关闭连接，未设置调用 deadline；远端故障不能保证快速回退 |
| Bloom 数据新鲜度 | 只在 HTTP 服务启动时加载快照，数据库新增 key 后不会自动更新 |
| 缓存一致性 | 无 TTL、主动失效、写入传播或数据复制；示例适合静态或只读数据 |
| 容量与部署 | 演示每个 Group 的预算仅 2 KiB，按 key/value 长度计数，不是进程内存上限 |
| 安全 | 没有 HTTP 鉴权和 gRPC TLS；仅用于受控本地环境，不应直接暴露公网 |

## 🗺️ Roadmap

- [ ] 补齐 LRU 更新、缺失 key、panic 清理和并发加载回归
- [ ] 增加 context / deadline 传递与 gRPC 连接复用
- [ ] 将节点地址、容量和 API 地址改为配置项
- [ ] 为 Bloom 增量更新与缓存失效定义一致的语义
- [ ] 建立隔离测试入口、指标采集和可复现压测报告
- [ ] 在明确故障语义后验证真实多机部署

以上为改进方向，不表示已经实现或安排发布时间。

## 🤝 参与贡献

欢迎通过 Issue 讨论问题，或提交包含复现步骤与测试的 Pull Request。提交性能结果时，请同时提供代码版本、机器配置、数据规模、负载模式和原始结果，便于复查。

请勿在 Issue、日志或示例中提交数据库凭据及真实业务数据。

## 📄 License

当前仓库尚未提供 LICENSE 文件，因此不标注 MIT 或其他开源授权。使用与分发前，请先与仓库维护者确认许可范围。

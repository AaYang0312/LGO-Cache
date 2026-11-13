# LGO 修复与复测报告（2026-11-13）

基线：45153a76ae2d36cfdecb490c039f6ba469defaaa，初始工作区干净。
环境：Windows amd64 / Go 1.27.0；受控实验 GOMAXPROCS=4。
本次未提交、未推送；未调用生产数据库或旧启动脚本。

## 两处修复
1. LRU 同键更新将 list.Element.Value 错换成裸 Value，后续读取断言 *entry 导致 panic。改为仅更新 entry.value。
   测试先复现 panic，修复后覆盖更新读取、字节增长/缩小、淘汰顺序、超容量更新。
2. Group.Load 在 singleflight 回调内再次检查缓存，处理首次 miss 后其他请求已填充的窗口。
   确定性交错测试模拟“先 miss、其他请求填充、再 Load”；修复前多 1 次回源并返回错误，修复后 0 次回源、正确返回缓存。
   这是确定性交错模拟，不是线程调度级竞态复现。

## 验证
- cache：go test ./... -count=1 通过；-count=100 连续通过。
- cache：go vet ./... 通过。
- middlewares：go test ./... -count=1 通过。
- Windows race 未完成：CGO_ENABLED=0，未找到 gcc/clang。未安装编译器，不声称 race clean。
- 根目录 GOWORK=off 的 go test ./... 失败：缺少本地多模块 workspace/replace 解析，不能声称全项目测试通过。
- database/mysql 原测试含硬编码连接并插入数据，明确未执行。
- 只读代码复核未发现两处补丁的阻断问题。

## 受控 mock 验证
cache 目录，PowerShell：
$env:GOWORK='off'; $env:GOMAXPROCS='4'; $env:LGO_RUN_BENCH='1'
go test -run '^TestControlledColdBurst$' -count=1 -v -timeout=60s
Remove-Item Env:LGO_RUN_BENCH

10 轮，每轮 100 个同 key 冷启动并发请求，返回 1 KiB；两个模式采用相同的 4 槽模拟源服务，每次服务 sleep 10 ms；各轮交替执行顺序，cache 模式使用新 Group。
direct：1000 请求、1000 次源调用、0 错误。
cache：1000 请求、10 次源调用、0 错误。
2000 个响应均校验完整字节内容，回源减少 99%。

这是已有缓存/singleflight 相对直连的机制收益，不是本次修复带来的 99% 提升，更不是真实 MySQL/RPC 压测。
程序单独记录每请求延迟和总耗时，但缓存侧分位值与总耗时完全相同，计时分辨率/环境尚未独立核验，因此不采用延迟、QPS 或“倍数提升”数字。
固定源池与服务时间是人为控制条件，不能外推生产性能。

## 简历建议
“实现基于 singleflight 的热点请求合并；在 100 并发同键、10 轮冷启动 mock 验证中，将回源调用从 1000 次降至 10 次（减少 99%），完成 LRU 更新及并发加载窗口修复与回归测试。”
必须保留 mock、并发规模、轮数和回源口径；不写真实数据库 QPS/P99 或 race 已通过。

## 证据
原始日志：C:\Users\26479\lgo-retest-20261113
red-lru.txt、red-recheck.txt、final-cache.txt、final-repeat100.txt、final-vet.txt、middlewares.txt、race.txt、root.txt、controlled-benchmark.txt、controlled-results.json、test-events.jsonl、source-hashes.json。

后续：配置可复现多模块构建；具备 cgo 编译器后执行 race；使用全新专用测试数据库再测 HTTP/RPC + MySQL 端到端负载与故障。

补充构建验证：使用项目外临时 go.work，并通过 go work use 规范化路径后，根模块 go test -run '^$' 通过（无测试文件，仅编译）。临时 workspace 位于证据目录；未修改项目模块配置。默认 GOWORK=off 根模块失败的问题仍存在，数据库集成测试仍未执行。

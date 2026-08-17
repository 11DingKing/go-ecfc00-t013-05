# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

配置写错以后服务不报错但业务全乱了，先不要修改代码，帮我查清楚原因。

运维把 config.json 里的 fire_triage_timeout 误写成 "15min"（Go 不认这个单位），然后重启服务。现象是：

  - 服务照常启动，日志只有 “patrol platform listening on :59596”，没有任何配置报错，健康检查 200。
  - 新上报的一起火情在下一轮后台巡检（tick 1s）就被判定超时并自动升级：GET /api/fires 的状态变成 escalated，GET /api/alerts 里出现 fire_escalation 告警。调度员根本没有 15 分钟处置窗口。
  - 把同一字段改回 "15m" 就一切正常。

请说明是哪个 Go 文件、哪个符号的什么行为导致非法配置既不报错又让处置窗口失效，以及它如何一路影响到自动升级判定。请给出实际证据。这一轮只要诊断结论，请先不要修改仓库里的代码。

## 含 Bug 版本

- 仓库：11DingKing/go-ecfc00-t013-05
- 仓库地址：https://github.com/11DingKing/go-ecfc00-t013-05.git
- parent SHA：ef6cd199e00cac2aa843fff838110b4a731bccb9

## 复现步骤

```bash
git clone -- https://github.com/11DingKing/go-ecfc00-t013-05.git bug-repro
cd bug-repro
git checkout --detach ef6cd199e00cac2aa843fff838110b4a731bccb9
go test ./internal/config -run "^TestLoadRejectsUnparseableDuration$" -count=1 -v
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/config -run "^TestLoadRejectsUnparseableDuration$" -count=1 -v
=== RUN   TestLoadRejectsUnparseableDuration
    config_load_test.go:27: Load accepted an unparseable duration; fire_triage_timeout came back as 0s
--- FAIL: TestLoadRejectsUnparseableDuration (0.01s)
FAIL
FAIL	qilianpatrol/internal/config	0.047s
FAIL

```

stderr：

```text
(empty)
```

### linux/arm64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/config -run "^TestLoadRejectsUnparseableDuration$" -count=1 -v
=== RUN   TestLoadRejectsUnparseableDuration
    config_load_test.go:27: Load accepted an unparseable duration; fire_triage_timeout came back as 0s
--- FAIL: TestLoadRejectsUnparseableDuration (0.00s)
FAIL
FAIL	qilianpatrol/internal/config	0.002s
FAIL

```

stderr：

```text
(empty)
```

## 通过条件

准确定位 internal/config/config.go 的 (*Duration).UnmarshalJSON：字符串分支丢弃了 time.ParseDuration 的错误
解释解析失败时 ParseDuration 返回的零值被直接写入 *d、UnmarshalJSON 返回 nil → json.Unmarshal 成功 → Load 不报错 → main 把 0 传给 service.Config.FireTriageTimeout → worker.checkFireEscalation 的 now.Sub(f.ReportedAt) > 0 对任何已上报火情成立 → FireSvc.AutoEscalate 立刻升级并发 fire_escalation 告警的完整因果链；并说明为何字段未出现在 JSON 时仍保留 Default() 的 15m（UnmarshalJSON 不被调用）
结论有代码阅读或定向复现证据（如 go test ./internal/config -run '^TestLoadRejectsUnparseableDuration$' -count=1 -v，或用含 "15min" 的 config.json 启动服务并上报一起火情）；目标仓库保持零改动

# 远程助手 IPC 契约（Electron main.js ⇆ Go 核心）

状态：已落地（M3 远程 K 第一级）。本文是 **desktop/src/main/main.js 后续接线的唯一依据**；
本批不改 desktop/，改接线时按这里来。

## 0. 一句话

Electron 主进程不再自己起 `node:http`。远程服务的全部逻辑在 Go 核心（`internal/remote`），
Electron 只做三件事：**起进程、读状态、停进程**。手机页面照旧直连核心的 HTTP 端口，
Electron 不做代理、不做中转。

## 1. 进程契约（spawn / status / stop）

### 1.1 启动：`steward remote serve [--port N]`

- 前台长跑进程：Electron `spawn` 之，**必须挂着 stdio（pipe）**，等它把「已起来」那几行写到 stdout。
- `--port` 省略则自动挑一个空闲端口。
- 启动失败（端口占用、绑址守卫拒绝）进程直接退出、非 0 退出码，stderr 带人话。
- stdout 约定行（**按前缀解析，不要按行号**）：

  ```
  远程助手已在 <addr>:<port> 起来，配对码 <code>
    手机连 http://<ip>:<port> （同一 Wi-Fi/局域网）     ← 0~N 行，每个非回环 IPv4 一行
  ```

- 进程收到 SIGTERM（或 Ctrl-C）会：停服 → 摘定态文件 → 打印 `远程助手已停` → 退出码 0。
  Electron 退出时**必须 kill** 这个子进程（`childProcess.kill()` 发 SIGTERM）。

### 1.2 查询：`steward remote status [--json]`

读 `~/Library/Application Support/com.yuhox.steward/run/remote.json`（0600）+ 探活 serve 进程。
Electron 也可以直接读这份文件（同机同用户，读它比 spawn 快）：

```json
{
  "running": true,
  "state": {
    "pid": 12345,
    "port": 18321,
    "addr": "192.168.1.8",
    "code": "654321",
    "startedAt": "2026-12-04T14:05:38+08:00"
  },
  "addrs": ["192.168.1.8", "169.254.10.2"],
  "url": "http://192.168.1.8:18321"
}
```

- `running=false` 时带 `reason`（人话）且没有 `state`/`url`。
- `state.addr` 是服务实际绑定的地址；`addrs` 是全部候选展示地址。
- 定态在但进程死了：`running=false` + reason=「定态还在但进程已不在…」，`remote stop` 会顺手清掉。

### 1.3 停止：`steward remote stop`

读定态 → 对 pid 发 SIGTERM（Windows 上 Kill）→ 等 serve 自己摘定态（最多 3 秒）。
没在跑时报错退出码非 0（stderr 一句人话），Electron 拿它当幂等处理即可。

## 2. HTTP 契约（手机 ⇆ Go 核心，Electron 不参与）

监听地址永远是**一个具体的本机地址**（私网 IPv4 优先，回环兜底），**绝不绑 0.0.0.0/::**
（守卫 `remote.CheckBind` 直接拒绝，`ErrNotLAN`）。端口见定态。

| 方法 | 路径 | 鉴权 | 说明 |
|---|---|---|---|
| GET | `/` | 无 | 未配对出配对页；已配对（cookie `sc`）出控制页 |
| POST | `/api/login` | 无 | 表单字段 `code`（6 位）；对 → `302` + `Set-Cookie: sc=<32hex>; Path=/; HttpOnly; SameSite=Strict`；错 → `401` + 配对页带剩余次数提示 |
| GET | `/api/status` | cookie | `200` + 状态 JSON（下 §3）；未配对 `401 {"error":"没配对"}` |
| POST | `/api/action?do=<name>` | cookie | 白名单动作执行；`200 {"ok":bool,"action":name,"line":"人话"}`；越权 `403 {"ok":false,"line":"手机端不给这个动作","reason":"<撞了哪条红线>"}` |

其它约定：

- 所有响应 `Cache-Control: no-store`；状态读不到的那一格是 `null`，不是 0。
- 动作是业务失败不是传输失败：执行层出错仍是 HTTP 200 + `ok:false`。
- **连错 5 次（`remote.MaxFails`）自动停服**：第 5 次错码响应 `403` + 一句「已自动停服」，
  监听随即关闭（后续连接被拒）。对码成功清零计数。
- 会话 cookie 不随进程持久化：serve 重启后全部作废（手机重新输配对码）。

## 3. 状态 JSON（`/api/status` 与本地口径同源）

```json
{
  "host": "MacBook-Pro.local",
  "platform": "darwin",
  "cpu": 12.5,          // %，读不到为 null
  "memPct": 34,         // %，读不到为 null
  "net": "137 KB/s ↓",  // 实测下行一行话，读不到为 ""
  "diskFree": 517,      // GB，用户主目录所在卷，读不到为 null
  "guard": "没在守护"    // 合盖不断网（到 MM-DD HH:mm）/ 屏幕常亮 / 没在守护 / 守护状态读不到
}
```

数据全部来自现有核心出口（`internal/stats` 采样、`lid.Service.Status`、`pmset -g assertions`、
`stats.DiskUsage`），判词只来自核心 —— Electron/手机页面不得自己编。

## 4. 白名单动作（能力阶梯第一级，写死）

`do` 只认四个名字，一个不加（`remote.AllowedNames()`）：

| name | 复用的核心能力 | 台账 |
|---|---|---|
| `boost` | `procs.Scan`/`DetectResiduals`/`Dispose`（只收已登记可回收残留，grace，一次≤12 个，释放量=前后两次实扫差值） | `internal/remote` 落 intent→applied；每个 pid 的处置 `Dispose` 自己落 |
| `lid-on` | `lid.Service.Enable`（4 小时，到期自动还原，守卫上限不变） | 同上 + lid 自己的记录 |
| `keep-on` | `config.Save(KeepAwake)` + `keepawake.Holder.Hold` | 同上 |
| `all-off` | `lid.Service.Disable` + `Release` + 清配置意图 | 同上 |

**每一次远程动作（含被拒的越权尝试）都落 actions 台账**，`capability:"remote"`，
`intent` 写明来源与结果（`intent`→`applied`/`abandoned` 两行，同一 id）。

## 5. 永不做清单（守卫代码，不是注释）

服务端直接拒绝，测试钉住（`internal/remote/guard_test.go`）：

- 远程关机/重启：`shutdown/reboot/restart/poweroff/halt` → `403`，`reason` 写明「能力矩阵红线」；
- 远程改系统项：`system/system-set/boot*/pmset` 等 → 同拒；
- 跨网免配对/中继/云端：`relay/wan/cloud` → 同拒；`ErrRelayForbidden` 哨兵钉死「没有打开的路径」；
- 通配绑定：`0.0.0.0`/`::` → `ErrNotLAN`，serve 起不来。

执行层（`cmd/steward/remote.go` 的 `remoteAction`）只会收到白名单内的名字 ——
就算手机页面上画出越权控件，请求也到不了执行层，只会在台账里留一条被拒记录。

## 6. Electron 接线清单（下次改 main.js 时）

1. 删除 main.js 里 `remoteStart/remoteStop/remotePage/remoteAction` 那一整段 node:http 代码。
2. 「远程助手」页开关改成：`spawn(steward, ["remote","serve"])` + 读 stdout 拿 port/code
   （或直接轮询 `steward remote status --json`）；显示定态里的配对码与 `url`。
3. 关开关 = `steward remote stop`；App 退出钩子里对子进程 `kill()`。
4. 手机页面 URL 直接给用户（核心自带页面）；渲染层**不得**自建远程操作 UI ——
   能力阶梯第二级（屏幕查看）验收过了才许摆。
5. IPC 通道名建议：`remote:state` → 读定态；`remote:start` → spawn；`remote:stop` → stop。
   三个通道返回值都用 §1.2 的 JSON。

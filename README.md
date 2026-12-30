# mnemo-pet

Linux（GNOME Shell）桌面宠物。**一个独立可用的宠物本体 + 插件系统**，大模型只是众多插件之一：不接任何模型，它照样会待机、眨眼、散步、睡觉、被拖动、响应点击、按时间换装、定时提醒、对通知做出反应；想要对话时再接上 [mnemo](https://github.com/cs3306/mnemo) 或任何 OpenAI 兼容后端即可。

- 只有**动作 + 文字气泡 + 提示音**，没有语音。
- **全部跑在你自己的这台电脑上**：核心 `petd`（Go，仅标准库）是一个用户级后台服务，GNOME Shell 扩展只管渲染；两者通过**只有当前用户能访问的 Unix socket** 通信，不监听任何网络端口，没有 token，也不需要 Docker。
- 以 `.deb` 包分发（systemd 用户服务 + GNOME 扩展 + 默认皮肤 + 内置插件）。
- 插件是独立进程，任何语言都能写（协议是按行 JSON）；也可以不写代码，只改 `rules.json`。

```
 GNOME Shell 扩展 ──Unix socket (NDJSON)── petd（systemd 用户服务）── 插件
 渲染 · 拖动 · 气泡 · 菜单                 状态机 · 事件总线 · 规则引擎     reminder · sysmon
 提示音 · 传感器(空闲/窗口/通知)           动作仲裁 · 换装 · 插件托管       brain-mnemo(可选) · 你的插件
```

> **验证状态（请先读）** 核心、规则引擎、换装、菜单、插件和协议有单元测试（含 `-race`）并做过端到端测试（真实启动 petd + 模拟渲染器 + 内置插件）。**GNOME 扩展只做了语法检查，没有在真实 GNOME Shell 里运行过；`.deb` 能生成，但没有在真机上安装测试过，systemd 单元也没有在真实用户会话里跑过。** 第一次运行如遇问题，见文末[故障排查](#故障排查)。

## 安装

需要：GNOME Shell 46–50（Ubuntu 24.04+ 默认即是）和 python3（内置插件用）。

```bash
sudo apt install ./mnemo-pet_<版本>_amd64.deb      # 自己构建：make deb，产物在 dist/
systemctl --user enable --now mnemo-pet.service    # 启动核心（之后随图形会话自启）
gnome-extensions enable mnemo-pet@cs3306           # Wayland：先注销再登录一次，让 GNOME 发现扩展
```

桌面底部出现宠物即成功。右键它打开菜单（外观 / 提醒 / 系统 / 工具）；拖起来再放下会落回底部；点它会有反应。

```bash
systemctl --user status mnemo-pet                          # 核心状态
journalctl --user -u mnemo-pet -f                          # 日志
curl -s --unix-socket $XDG_RUNTIME_DIR/mnemo-pet/api.sock http://pet/api/state | python3 -m json.tool
```

卸载：`sudo apt remove mnemo-pet`。用户数据在 `~/.local/share/mnemo-pet/`，不会被删。

### 从源码开发（不装包）

```bash
make run        # 本机直接跑 petd（配置和状态在 ./data，插件和皮肤取自仓库）。先 systemctl --user stop mnemo-pet
make fake       # 另一个终端：模拟渲染器，打印 petd 的指令，可输入 click / idle 700 / text 你好 …
make dev-ext    # 把 extension/ 软链进 ~/.local/share/gnome-shell/extensions，再 gnome-extensions enable
make test       # go vet + go test -race + python/js 语法检查
make deb        # 构建 dist/mnemo-pet_<版本>_<架构>.deb（需要 go 和 dpkg-deb）
```

## 接上大模型（可选）

不接也完全可用。接 mnemo 或任何 OpenAI 兼容服务，在 `~/.local/share/mnemo-pet/config.json` 里给 `brain-mnemo` 插件配环境变量（密钥只会传给这个插件）：

```json
{ "plugins": { "env": { "brain-mnemo": {
    "BRAIN_URL": "http://127.0.0.1:8080/v1",
    "BRAIN_KEY": "",
    "BRAIN_MODEL": "default",
    "BRAIN_SEND_SYSTEM": "0"
} } } }
```

`BRAIN_URL` 含 `/v1`，留空 = 不启用大脑；mnemo 自带人设时 `BRAIN_SEND_SYSTEM` 设 `"0"`，通用模型保持默认。改完 `systemctl --user restart mnemo-pet`。右键菜单会多出"聊天…"，输入文字，回复显示在气泡里。回复开头可带动作标签（如 `[happy] 你好呀`），标签决定动作并从气泡中去掉。

## 配置

### `~/.local/share/mnemo-pet/config.json`（首次启动自动生成，改完重启核心）

| 字段 | 默认 | 说明 |
|---|---|---|
| `skin` / `scale` | `default` / `1.4` | 默认皮肤（决定默认主题；没有任何换装计划匹配时穿所属主题的基础款）/ 缩放 |
| `location` | `null` | `{"lat":53.9,"lon":-122.7}`；换装用到 `sunrise`/`sunset` 时必须填。时钟用系统时区 |
| `gravity` / `floor_margin` | `true` / `0` | 放下后落回桌面底部 / 离底部的距离(px) |
| `bubble_ttl` | `6000` | 气泡默认时长(ms)，长文本会自动延长 |
| `idle_marks` | `[120, 600]` | 用户空闲多少秒时上报 `idle` 事件 |
| `sensors` | 见文件 | `focus`(聚焦应用) `focus_title`(含窗口标题) `notify`(通知) `notify_body`(含通知标题/正文) |
| `sounds` | 见文件 | 逻辑名 → 系统主题音名，或以 `/` 开头的音频文件绝对路径 |
| `behavior` | 见文件 | `wander` 是否散步、`min/max_gap_sec` 自主动作间隔、`walk_speed`、`sleep_after_sec`、`weights`(blink/wander/sit 权重) |
| `no_brain_replies` | 两句 | 没有大脑插件时，用户输入文字得到的回应 |
| `plugins.disabled` | `[]` | 不启动的插件名 |
| `plugins.env` | `{}` | 给某个插件额外的环境变量，如 `{"brain-mnemo": {"BRAIN_MODEL": "x"}}` |

隐私：`focus_title`、`notify_body` 默认关闭，默认只上报应用名。事件只发往你自己的 petd 和你启用的插件。

### `~/.config/mnemo-pet/extension.json`（扩展侧，可选）

`{"render": "auto"}`。`render` 取 `auto`/`content`/`style`，决定帧图的显示方式，画面异常时可试 `style`。扩展自动连接 `$XDG_RUNTIME_DIR/mnemo-pet/pet.sock`，没有地址、端口或密钥要配。

## 规则引擎：不写代码就能扩展

数据目录下的 `rules.json`（`~/.local/share/mnemo-pet/`）是一个规则列表，“事件 → 动作”。首次启动会写入默认文件（含两条默认关闭的示例规则），直接改它：

```json
[
  { "name": "click-react", "on": "click", "cooldown": 1,
    "do": { "anim": "react", "prio": 40 } },

  { "name": "welcome-back", "on": "active", "match": { "idle_sec>=": 600 },
    "do": { "anim": "wave", "say": "欢迎回来~" } },

  { "name": "lunch", "on": "time", "match": { "hm": "12:00" },
    "do": { "anim": "wave", "say": "中午啦，该吃饭了", "sound": "alarm", "prio": 70 } },

  { "name": "firefox", "on": "focus", "match": { "app~": "firefox" },
    "cooldown": 300, "prob": 0.3,
    "do": [ { "anim": "think", "hold": 4000 }, { "say_any": ["在查资料吗？", "又是网页~"] } ] }
]
```

- `on`：事件名，支持 `time.*` / `*` 这样的前缀通配。
- `match`：对事件数据的条件，键名后缀即运算符：无后缀=相等，`~` 包含(忽略大小写)，`!=`，`>=` `<=` `>` `<`。
- `cooldown`（秒）、`prob`（0–1）、`enabled: false` 可选。
- `channel`（可选，另有 `label`、`group`）：给规则加一个名字，它就会出现在右键菜单"说话内容"里，用户可以随时开关（`group` 默认"互动"；`enabled:false` 表示开关初始为关）。
- `do`：一个动作或动作数组；`say` 里可用 `{字段}` 引用事件数据（如 `{app}`），`say_any` 随机选一句。

**动作字段**：`anim`（动作名）、`loop`、`hold`(ms，锁定该动作多久)、`say`/`say_any`、`ttl`(气泡 ms)、`sound`、`move`（`{"to":"left|right|center|random"}` 或 `{"x":600}`，可加 `speed`）、`prio`。

**事件**

| 事件 | 来源 | 数据 |
|---|---|---|
| `click` `double_click` | 扩展 | `x,y` |
| `drag_start` `drag_end` | 扩展 | `x,y` |
| `idle` / `active` | 扩展 | `sec` / `idle_sec` |
| `focus` | 扩展 | `app,id[,title]` |
| `notify` | 扩展 | `app[,title,body]` |
| `user_text` | 扩展 | `text` |
| `menu.click` | 扩展 | `id`（`skin:*` 和 `channel:*` 由核心自己处理，不会转发给规则和插件） |
| `time` | 核心，每分钟 | `hour,minute,hm,weekday` |
| `plugin.<名>.<事件>` | 插件 | 自定义 |

**优先级仲裁**：多个来源同时想动时，高优先级的赢；低优先级的在锁定期间被丢弃。默认优先级：自主行为 10 < 睡觉 20 < 规则 40 < 插件 50 < HTTP 60 < 回复用户 65 < 拖动 100。气泡只在刚出现的 1.5 秒内受保护，之后新消息一律替换，不会卡住。

## 外观：主题与换装

皮肤按**主题**组织：一个主题 = 一个角色的基础款 + 若干变体（夜晚、圣诞……），变体各自带时间/节日计划。随仓库带两个主题：**麻糬**（常规、夜晚、圣诞、万圣节）和**鲸鱼女仆**（常规、夜晚、圣诞、万圣节、中秋、新年、春节）。

右键宠物 → **外观**：

- **自动换装（按时间/节日）**：默认模式。在当前主题内，按变体的计划自动穿（夜晚穿夜晚款，圣诞穿圣诞款），没有变体命中时穿主题的基础款。
- **主题**：选一个主题（有两个以上主题时出现）；选完回到自动换装，之后只在这个主题里换款。
- **手动选款式**：按主题分组，点一个就固定穿它（重启后保留）；再点"自动换装"回到按计划换。固定某款时会记住它所属的主题，回到自动后继续在这个主题里换。

当前穿的那套前面有 `●`。API 见下文 `POST /api/skin`。

自动换装有两个来源，合并后按 `priority` 高的优先（同优先级按先后顺序）：

1. **皮肤自带计划**：在皮肤的 `pet.json` 里写 `when`（可选 `priority`，默认 10）。把皮肤文件夹丢进去就会在对应时间自己穿上——一套皮肤就是"一个文件夹，自带关联"。**只在该皮肤所属的主题被选中时生效。**
2. **`wardrobe.json`**（与 config.json 同目录）：集中管理，可以给任何皮肤加计划，**不受主题限制**（默认优先级 50，所以能盖过皮肤自带的）。文件改动后一分钟内自动生效，不用重启。首次启动生成的示例都是关闭的。

```json
{
  "enabled": true,
  "entries": [
    { "name": "夜晚", "skin": "night", "priority": 60,
      "when": { "from": "sunset", "to": "sunrise" } },
    { "name": "周末上午", "skin": "default",
      "when": { "weekdays": [6, 7], "from": "09:00", "to": "12:00" } },
    { "name": "我的生日", "skin": "christmas", "priority": 90,
      "when": { "dates": ["06-15"] } }
  ]
}
```

`enabled:false` 彻底关闭自动换装；`"use_skin_schedules": false` 只忽略皮肤自带的计划。

**`when` 的条件**（不同类型之间是"且"，同一个列表里是"或"，至少写一种）：

| 字段 | 写法 |
|---|---|
| `from` / `to` | 必须成对。`"HH:MM"`、`"sunrise"`、`"sunset"`，可加偏移如 `"sunset+30m"`、`"sunrise-1h30m"`。`from` 比 `to` 晚表示跨午夜（`22:00`→`07:00`）。`to` 为开区间 |
| `dates` | `"MM-DD"`（每年）、`"YYYY-MM-DD"`（仅那天）、区间 `"12-20..01-05"`（可跨年） |
| `holidays` | 内置节日名，见下 |
| `weekdays` | `1`=周一 … `7`=周日 |
| `months` | `1`–`12` |

日出日落用标准公式按 `location` 和当天日期计算，误差几分钟；极昼/极夜时 `sunrise`→`sunset` 视为全天/全无。**没填 `location` 时，用到 sun 的条目会被跳过**（日志只提示一次），不会误触发。

**内置节日**：`new_year`(12-31..01-02) `valentine`(02-13..14) `labour_day`(05-01) `children_day`(06-01) `canada_day`(07-01) `halloween`(10-25..31) `christmas`(12-24..26) `national_day_cn`(10-01..07) `easter`(耶稣受难日到复活节星期一) `thanksgiving_ca`(10 月第 2 个周一) `thanksgiving_us`(11 月第 4 个周四) `lunar_new_year`(除夕到初六) `mid_autumn` `dragon_boat`。

> 农历节日（春节、中秋、端午）靠内置对照表：**春节、中秋覆盖 2026–2035，端午覆盖 2026–2032**，表外的年份不会匹配。2032 年端午的日期只有单一来源，可信度较低。表外年份（或你想核对时）请直接在 `dates` 里写明确日期，例如 `"2036-01-28..2036-02-03"`。

## 提醒与播报：多，但默认只开几个

右键宠物 → **提醒** 和 **系统**：每个会主动开口的来源都是一个开关，按类别分成子菜单，子菜单标题里的 `（2/3）` 是"已开/总数"。关掉的来源整条动作（动画、气泡、提示音）都不会触发。选择保存在 `state.json`，重启、插件重连后仍然有效。

**默认开启的只有这几个**：互动里的"久别回来打招呼"和"有新通知探头"、番茄钟播报（你点了番茄钟才会说话），以及三条系统告警（负载、内存、温度过高才说）。其余全部默认关，按需打开：

| 菜单 | 内容 |
|---|---|
| 提醒 ▸ 互动 | 久别回来打招呼、有新通知探头（你自己写的规则加 `channel` 也出现在这里） |
| 提醒 ▸ 生活 | 早安 08:00、午饭 12:00、晚饭 18:30、睡觉 23:30 |
| 提醒 ▸ 健康 | 喝水（60 分钟）、久坐活动（50 分钟）、护眼（20 分钟） |
| 提醒 ▸ 工作与学习 | 番茄钟播报 |
| 系统 ▸ 播报 | 资源概况、CPU、内存、磁盘、温度、负载、开机时长、电池（`sysmon`，全关） |
| 系统 ▸ 告警 | 负载/内存/温度过高时提醒（默认开） |
| 工具 | 番茄钟开始/停止、立即汇报资源概况（插件加的动作都放这里） |

提醒的时间、台词、间隔在 `plugins/reminder/reminders.json`（位于数据目录下，热加载）；每项可以加 `"group"` 指定菜单分组，写成 `"分类/子分类"`。系统播报的间隔和台词在 `plugins/sysmon/sysmon.json` 的 `reports` 里改。机器上没有的指标（没有电池、没有温度传感器）自动跳过。

`sysmon.json` 示例（想改成每 5 分钟报一次 CPU）：

```json
{ "reports": { "cpu": { "label": "CPU 使用率", "every_min": 5,
                        "say": "CPU 使用率 {cpu:.0f}%", "anim": "think" } } }
```

台词模板可用字段：`{cpu}` `{mem}` `{mem_used_gb}` `{mem_total_gb}` `{disk}` `{disk_free_gb}` `{temp}` `{load}` `{uptime}` `{battery}`；用到的字段本机读不到时这条播报会被跳过。`disk_paths`（默认 `["/"]`）决定磁盘看哪个路径。若你是从旧版本升级，旧的 `sysmon.json` 没有 `reports`，会自动补上默认的。

## 内置插件

放在 `plugins/<名>/`，核心自动拉起并监督（崩溃后退避重启（1s、2s、4s…最长约 1 分钟）；正常退出码 0 不重启）。

| 插件 | 作用 | 配置文件（数据目录下 `plugins/<名>/`） |
|---|---|---|
| `reminder` | 每日定点提醒、间隔提醒（默认全关）、番茄钟（在"工具"菜单里） | `reminders.json`（每项有 `id`/`label`/`group`，对应一个开关） |
| `sysmon` | 周期性汇报 CPU/内存/磁盘/温度等（可选，默认关）+ 过高时告警 | `sysmon.json` |
| `brain-mnemo` | 可选大脑，见上文；`BRAIN_URL` 为空时安静退出 | `config.json` 的 `plugins.env` |

写自己的插件见 [docs/PLUGINS.md](docs/PLUGINS.md)；线路协议见 [docs/PROTOCOL.md](docs/PROTOCOL.md)。最小例子：

```python
import sys; sys.path.insert(0, "plugins/_sdk")
from petplugin import Plugin
p = Plugin("hello", subscribe=["click"])

@p.on("click")
def _(data):
    p.act(say="摸摸~", anim="happy", prio=60)

p.run()
```

## HTTP API（Unix socket `$XDG_RUNTIME_DIR/mnemo-pet/api.sock`，没有 token，权限 0600）

curl 用 `--unix-socket` 访问，主机名随便写：`curl --unix-socket $XDG_RUNTIME_DIR/mnemo-pet/api.sock http://pet/api/state`。

| 接口 | 说明 |
|---|---|
| `GET /healthz` | 健康检查 |
| `GET /api/state` | 宠物状态、已连接插件、托管插件进程状态 |
| `POST /api/act` | 让宠物做动作：`{"say":"hi","anim":"wave"}` |
| `POST /api/event` | 注入事件（会触发规则和插件）：`{"name":"time","data":{"hm":"12:00"}}` |
| `GET /api/skins` | 当前皮肤、主题、模式（`auto`/`manual`）、主题列表、已安装皮肤列表 |
| `POST /api/skin` | `{"skin":"night"}` 固定某套皮肤；`{"theme":"whale"}` 选主题并回到自动；`{"auto":true}` 回到自动。不存在返回 404 |
| `GET /api/channels` | 所有提醒/播报开关及当前状态 |
| `POST /api/channel` | `{"id":"report.cpu","enabled":true}`；id 不存在返回 404 |
| `GET /api/stream` | SSE，实时查看发给渲染器的所有指令（调试用） |

shell 脚本、cron、CI 完成通知都可以直接 `curl --unix-socket … /api/act`，不需要写插件。

## 皮肤

随仓库带 11 套皮肤、两个主题（`tools/gen_default_skin.py`、`tools/gen_whale_skin.py` 程序生成）。自定义皮肤放到 `~/.local/share/mnemo-pet/skins/<名>/`，同名时这里的优先；它出现在右键菜单"外观"里，不需要改配置。`pet.json` 里写 `"theme": "<主题id>"` 把它归到某个主题（不写就归 `default` 主题），写 `when` 让它在主题内按时间/节日自动穿，在主题的基础款里写 `"theme_label"` 给主题起显示名。格式见 [docs/SKINS.md](docs/SKINS.md)。

## 安全

- 没有任何网络监听：petd 只创建两个 Unix socket（协议和 HTTP API），放在权限 0700 的 `$XDG_RUNTIME_DIR/mnemo-pet/` 里，socket 本身 0600，只有你的用户能连。petd 启动时会拒绝覆盖别人的目录或非 socket 文件，也不会启动第二个实例。
- 托管插件作为你的用户运行任意代码，只放你信任的插件。插件拿不到 petd 的环境变量，只收到白名单（PATH、HOME、语言和时区等）加它自己的 `plugins.env`，所以 `BRAIN_KEY` 不会泄给别的插件。
- 扩展只上报应用名、空闲时长等；窗口标题和通知正文需要显式打开。
- 远程使用不再是支持的场景：前端和后端必须在同一台机器上。

## 故障排查

- **看扩展日志**：`journalctl -f -o cat /usr/bin/gnome-shell | grep -i mnemo-pet`；Alt+F2 输入 `lg` 打开 Looking Glass 看错误。
- **`gnome-extensions enable` 提示找不到**：Wayland 下装完必须注销重登一次。
- **宠物出现但不动/没反应**：`systemctl --user status mnemo-pet` 看核心是否在跑；`curl --unix-socket $XDG_RUNTIME_DIR/mnemo-pet/api.sock http://pet/api/state` 看 `render_connected`。
- **画面是空白或花的**：把 `extension.json` 的 `render` 改成 `style`（或 `content`）后重新启用扩展。
- **提醒时间不对**：宠物用系统时区，检查 `timedatectl`。
- **透明区域也会挡住鼠标**：宠物窗口是整个帧大小（128×缩放）的方框，目前没有做像素级穿透。
- **全屏时看不到宠物**：这是设计行为（全屏应用上不显示）。
- **Wayland 限制**：GNOME 不允许普通程序置顶/定位窗口，所以本项目做成 Shell 扩展，宠物画在合成器里；这也意味着它只适用于 GNOME Shell。

## 开发

```bash
make test        # go vet + go test -race + python/js 语法检查
make deb         # 构建 .deb
make skin        # 重新生成内置皮肤（default 主题；鲸鱼女仆用 tools/gen_whale_skin.py）
```

```
mnemo-pet/
├─ petd/               核心（Go，仅标准库）
│  └─ internal/        proto hub core rules skin wardrobe state config pluginhost api sock
├─ extension/          GNOME Shell 扩展（ESM，GNOME 46+）
├─ plugins/            _sdk reminder sysmon brain-mnemo（Python，仅标准库）
├─ skins/              两个主题共 11 套皮肤（pet.json + PNG）
├─ packaging/          systemd 用户服务、.deb 构建脚本
├─ tools/              fake_render.py  gen_default_skin.py  gen_whale_skin.py
├─ docs/               PROTOCOL.md PLUGINS.md SKINS.md
└─ Makefile  .github/workflows/ci.yml
```

## 路线图

- 扩展：像素级点击穿透、多显示器、记住上次位置
- 皮肤：精灵表、骨骼动画（Live2D/Spine）作为可选渲染后端
- 更多插件：日历/任务提醒、git/CI 状态、天气

## License

MIT

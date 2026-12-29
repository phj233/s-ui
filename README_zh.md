# S-UI（多地区节点增强版）

**基于 SagerNet/Sing-Box 的高级 Web 面板 · 支持多地区节点管理、共享流量配额与聚合订阅**

[English](README.md) | [简体中文](README_zh.md)

[![Release](https://img.shields.io/github/v/release/phj233/s-ui.svg)](https://github.com/phj233/s-ui/releases/latest)
[![License](https://img.shields.io/badge/license-GPL%20V3-blue.svg?longCache=true)](https://www.gnu.org/licenses/gpl-3.0.en.html)

> 本仓库基于上游 [alireza0/s-ui](https://github.com/alireza0/s-ui) 维护，`main` 分支默认集成**多地区节点管理**功能，并通过 GitHub Actions 定期自动同步上游更新（当前同步至 `v1.7.2` / `sing-box v1.14.12`）。
>
> **免责声明：** 本项目仅用于个人学习与交流，请勿用于任何非法用途，请勿直接用于违规生产环境。

## 功能概览

| 功能 | 支持 |
| --- | :---: |
| 多协议支持（VLESS / VMess / Trojan / Hysteria2 / TUIC / Shadowsocks / Naive 等） | :heavy_check_mark: |
| 多语言界面（简体中文 / 繁体中文 / English / Русский / Tiếng Việt / فارسی） | :heavy_check_mark: |
| 多客户端 / 多入站管理 | :heavy_check_mark: |
| 高级流量路由与 DNS 规则（支持表格编辑、拖拽排序、独立开关与热重载） | :heavy_check_mark: |
| 在线客户端、流量统计与系统状态监控 | :heavy_check_mark: |
| 订阅服务（Link / JSON / Clash.Meta + 流量/到期响应头） | :heavy_check_mark: |
| 深色 / 浅色主题 | :heavy_check_mark: |
| REST API 接口（`/apiv2`） | :heavy_check_mark: |
| **多地区节点管理、用户同步、共享流量配额与聚合订阅** | :heavy_check_mark: |

## 界面截图

### 主面板总览
![S-UI 主面板](docs/screenshots/main-zh.png)

### 多地区节点管理
![S-UI 多地区节点管理](docs/screenshots/nodes-zh.png)

更多上游基础页面截图可参考 [screenshots.md](https://github.com/alireza0/s-ui-frontend/blob/main/screenshots.md)。

## 多地区节点管理

多地区节点功能**默认关闭，按需开启**：关闭状态下不显示节点菜单、不发起任何远程请求，客户端流量与配额保持纯本地统计。开启后（**设置 → 多地区节点**），面板会启用 `nodes` 与 `node_clients` 数据表，并启动 10 秒周期的同步任务。

### 使用方式
1. 在需要接入的远程服务器上安装兼容版本的 S-UI，进入 **管理员 → API 令牌 → 添加** 生成令牌。
2. 在中心面板开启 **设置 → 多地区节点** 并保存。
3. 打开左侧 **多地区节点** 页面，填写远程面板地址与 API 令牌，点击 **测试连接并读取入站**，勾选要同步用户的入站。
4. 节点卡片会展示远程面板连通性、Sing-Box 运行状态、主机名、面板版本以及最近检查/同步时间。

### 同步与配额说明
- 已启用的远程节点会自动接收中心面板托管用户，并将其节点信息合并进中心订阅。
- 若远程面板已存在同名用户，会自动接管并同步中心凭据与指定入站；其他非托管用户不受影响。
- 删除节点前会先停用由中心面板托管的账号，但保留远程面板上的账号记录。
- 流量用量按所有已启用节点求和，每 10 秒协调一次共享配额（节点离线或上报延迟期间可能出现短暂超额）。

## 支持平台

| 平台 | 架构 | 状态 |
| --- | --- | --- |
| Linux | amd64, arm64, armv7, armv6, armv5, 386, s390x | ✅ 支持 |
| Windows | amd64, 386, arm64 | ✅ 支持 |
| macOS | amd64, arm64 | 🚧 实验性 |

## 默认安装信息
- 面板端口：`2095`
- 面板路径：`/app/`
- 订阅端口：`2096`
- 订阅路径：`/sub/`
- 默认账号 / 密码：`admin` / `admin`

## 安装与升级

### 从 Releases 手动安装（推荐）

#### Linux
1. 前往 [phj233/s-ui Releases](https://github.com/phj233/s-ui/releases/latest) 下载对应架构压缩包（如 `s-ui-linux-amd64.tar.gz`、`s-ui-linux-arm64.tar.gz`）及 `SHA256SUMS`。
2. 校验并解压后部署到 `/usr/local/s-ui/`（覆盖二进制与 `libcronet.so` 前请先停止 `s-ui` 并备份 `db/`）。
3. 升级后执行 `/usr/local/s-ui/sui migrate` 完成数据库迁移，再启动服务：
   ```sh
   systemctl stop s-ui
   # 替换 sui 后执行迁移
   /usr/local/s-ui/sui migrate
   systemctl start s-ui
   ```

#### Windows
1. 从 [phj233/s-ui Releases](https://github.com/phj233/s-ui/releases/latest) 下载对应压缩包（如 `s-ui-windows-amd64.zip`）。
2. 解压后以管理员身份运行 `install-windows.bat`。
3. 浏览器访问 `http://localhost:2095/app`。

### 上游一键安装脚本（不含本仓库多地区节点定制）
```sh
SUI_LANG=zhcn bash <(curl -Ls https://raw.githubusercontent.com/alireza0/s-ui/master/install.sh)
```

## 从源码构建

```sh
git clone https://github.com/phj233/s-ui.git
cd s-ui
git -c submodule.frontend.url=https://github.com/phj233/s-ui-frontend.git submodule update --init

# 构建前端
cd frontend
npm ci && npm run build
cd ..

# 嵌入前端并构建后端
rm -rf web/html && mkdir -p web/html
cp -R frontend/dist/. web/html/
. ./build-tags.sh
CGO_ENABLED=1 go build -ldflags "$(ldflags_for docker)" -tags "$(tags_for docker)" -o sui main.go
```

## 常用环境变量

| 变量名 | 类型 | 默认值 |
| --- | :---: | :---: |
| `SUI_LOG_LEVEL` | `"debug"` \| `"info"` \| `"warn"` \| `"error"` | `"info"` |
| `SUI_DEBUG` | `boolean` | `false` |
| `SUI_BIN_FOLDER` | `string` | `"bin"` |
| `SUI_DB_FOLDER` | `string` | `"db"` |
| `SINGBOX_API` | `string` | - |

## 文档与致谢
- 上游项目：[alireza0/s-ui](https://github.com/alireza0/s-ui) · [alireza0/s-ui-frontend](https://github.com/alireza0/s-ui-frontend)
- 上游官方文档：[docs.alireza0.dev](https://docs.alireza0.dev/docs/s-ui/) · [Wiki](https://github.com/alireza0/s-ui/wiki)
- 贡献指南：[CONTRIBUTING.md](CONTRIBUTING.md)
- 安全政策：[SECURITY.md](SECURITY.md)

## 开源协议
本项目遵循 [GPL-3.0](LICENSE) 开源协议。

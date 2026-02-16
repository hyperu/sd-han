# SD-HAN 设计文档

## 概述

SD-HAN (Software-Defined Local Area Network) 是一个基于WireGuard的轻量级虚拟局域网解决方案，专为多地点家庭/办公环境设计。

### 设计约束

| 约束 | 值 | 说明 |
|------|-----|------|
| 最大节点数 | 253 | C类网络 10.10.170.0/24 (排除网络地址和广播地址) |
| 节点启动行为 | 被动发现 | 启动时仅注册到协调服务器，不主动打洞 |
| 打洞策略 | 按需触发 | 仅当有流量需求时才进行NAT穿透 |
| 协调服务器 | 必需 | 阿里云主机作为唯一协调点 |

### 核心特性

- **点对点通信**：充分利用家庭宽带上行带宽，NAT穿透成功后流量直连
- **智能路由**：自动选择最优路径（P2P > 中继 > 云端转发）
- **轻量加密**：基于WireGuard内核模块，低CPU开销
- **按需穿透**：节点超过3台时，仅在实际通信需求时触发NAT穿透
- **零配置**：通过阿里云协调服务器自动完成节点发现和密钥交换
- **状态透明**：CLI工具实时展示网络拓扑和连接状态

### 设计目标

| 目标 | 说明 |
|------|------|
| 带宽利用率 | P2P通信时充分利用家庭宽带上下行对等带宽 |
| 低延迟 | 直连延迟 < 中继延迟 < 云转发延迟 |
| 高可用 | 任意节点离线不影响其他节点间通信 |
| 易用性 | alias IP自动配置，开机即用 |
| 可观测性 | CLI工具实时监控连接状态和网络拓扑 |

---

## 架构设计

### 系统架构图

```
┌─────────────────────────────────────────────────────────────────────────┐
│                              互联网                                      │
│                                                                          │
│   ┌──────────────┐         ┌──────────────┐         ┌──────────────┐ │
│   │    城市A      │         │    城市B      │         │    城市C      │ │
│   │  PC-A (10.10.│◄───────►│  PC-B (10.10.│◄───────►│  PC-C (10.10.│ │
│   │  170.1)      │   P2P   │  170.2)      │   P2P   │  170.3)      │ │
│   │              │         │              │         │              │ │
│   │ NIC: eth0    │         │ NIC: eth0    │         │ NIC: eth0    │ │
│   │   └─ alias IP│         │   └─ alias IP│         │   └─ alias IP│ │
│   │   └─ wg0     │         │   └─ wg0     │         │   └─ wg0     │ │
│   └──────────────┘         └──────────────┘         └──────────────┘ │
│          │                       │                       │            │
│          │    UDP 51820          │    UDP 51820          │            │
│          │    (按需穿透)          │    (按需穿透)          │            │
│          └───────────────────────┼───────────────────────┘            │
│                                  │                                      │
│                          ┌───────▼───────┐                            │
│                          │  阿里云主机    │                            │
│                          │  (协调服务器)  │                            │
│                          │  :51821       │                            │
│                          └───────────────┘                            │
│                                                                          │
│   ┌─────────────────────────────────────────────────────────────────┐ │
│   │                     CLI Tool (sd-han-cli)                        │ │
│   │   $ sd-han-cli status      # 查看连接状态                       │ │
│   │   $ sd-han-cli peers        # 查看节点列表                       │ │
│   │   $ sd-han-cli connect 10.10.170.2  # 手动触发连接               │ │
│   └─────────────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────────────────┘
```

### 组件架构

```
┌─────────────────────────────────────────────────────────────────────────┐
│                           SD-HAN Client                                 │
│  ┌─────────────────────────────────────────────────────────────────┐  │
│  │                     sd-han-daemon                                │  │
│  │  ┌─────────────────────────────────────────────────────────┐   │  │
│  │  │              On-Demand Traversal Controller            │   │  │
│  │  │  (流量拦截 → 按需触发 → 缓存结果 → 超时清理)              │   │  │
│  │  └─────────────────────────────────────────────────────────┘   │  │
│  │                                                                  │  │
│  │  ┌─────────────┐ ┌─────────────┐ ┌─────────────────────────┐   │  │
│  │  │ Coordinator │ │ NAT Traversal│ │     Route Manager      │   │  │
│  │  │  Client     │ │  Handler     │ │  (P2P/Relay/Cloud路由)  │   │  │
│  │  └──────┬──────┘ └──────┬──────┘ └───────────┬─────────────┘   │  │
│  │         │               │                   │                 │  │
│  │  ┌──────▼──────┐ ┌──────▼──────┐ ┌──────────▼──────────┐     │  │
│  │  │ Peer Manager│ │ Hole Puncher│ │  WireGuard (wg0)    │     │  │
│  │  │ (节点发现)  │ │ (打洞执行)  │ │  (内核级加密隧道)   │     │  │
│  │  └─────────────┘ └─────────────┘ └─────────────────────┘     │  │
│  └────────────────────────────────────────────────────────────────┘  │
│                                                                          │
│  ┌─────────────────────────────────────────────────────────────────┐  │
│  │                     sd-han-cli (命令行工具)                       │  │
│  │  status [peer] | peers | connect <ip> | topology | monitor      │  │
│  └─────────────────────────────────────────────────────────────────┘  │
│                                                                          │
│          │                    │                    │                  │
│          ▼                    ▼                    ▼                  │
│   ┌────────────┐      ┌────────────┐      ┌────────────┐              │
│   │ alias IP   │      │   iptables  │      │   conntrack │              │
│   │ 10.10.170.x│      │   路由规则   │      │   连接追踪    │              │
│   └────────────┘      └────────────┘      └────────────┘              │
└─────────────────────────────────────────────────────────────────────────┘
```

### 按需穿透流程

```
┌─────────────────────────────────────────────────────────────────────┐
│                     按需NAT穿透流程                                    │
├─────────────────────────────────────────────────────────────────────┤
│                                                                     │
│   1. 流量拦截                                                       │
│      ┌──────────────┐                                               │
│      │ 应用程序尝试   │                                               │
│      │ 访问 10.10.170.x │                                             │
│      └──────┬───────┘                                               │
│             │                                                       │
│             ▼                                                       │
│      iptables拦截 → conntrack记录                                    │
│             │                                                       │
│             ▼                                                       │
│   2. 穿透触发 (仅首次/超时后)                                         │
│      ┌──────────────┐                                               │
│      │ 检查是否已有   │                                               │
│      │ 直连通道       │                                               │
│      └──────┬───────┘                                               │
│             │                                                       │
│       ┌────┴────┐                                                   │
│       │         │                                                   │
│      否        是 → 直接通信                                         │
│       │         │                                                   │
│       ▼         ▼                                                   │
│   请求协调站      添加Peer到                                         │
│   获取对端信息     WireGuard                                        │
│       │         │                                                   │
│       ▼         │                                                   │
│   UDP打洞 ──────┘                                                   │
│       │                                                           │
│       ▼                                                           │
│   3. 状态缓存                                                      │
│      - 直连成功: 缓存有效期30分钟                                     │
│      - 打洞失败: 记录不可达，1分钟后重试                              │
│      - 中继模式: 标记为relay，持续使用                                │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

---

## 技术选型

### 核心组件

| 组件 | 选择 | 理由 |
|------|------|------|
| 隧道协议 | WireGuard | 内核级加密，性能优异，代码简洁 |
| NAT穿透 | UDP Hole Punching | FULL CONE NAT天然支持 |
| 协调协议 | TCP + JSON | 简单可靠，兼容FRPC |
| 路由协议 | 静态路由 + RPDB | 轻量，无需完整BGP栈 |
| 配置格式 | YAML | 易读易写 |

### 通信端口

| 端口 | 用途 | 协议 |
|------|------|------|
| 51820 | WireGuard隧道 | UDP |
| 51821 | 协调服务器 | TCP |

---

## 技术栈

### 客户端技术选型

| 组件 | 选择 | 理由 |
|------|------|------|
| **主语言** | Go | 跨平台编译、goroutines并发、丰富的网络库、单二进制部署 |
| **CLI框架** | Cobra | Go标准CLI框架，支持子命令、自动补全 |
| **WireGuard库** | golang.zx2c4.com/wireguard | 官方Go绑定，原生WireGuard协议支持 |
| **NAT检测** | github.com/pion/stun | 高性能STUN实现，支持ICE候选收集 |
| **配置解析** | gopkg.in/yaml.v3 | 与YAML配置文件无缝集成 |
| **WebSocket** | gorilla/websocket | 稳定可靠的WebSocket实现 |
| **进程管理** | os/exec + systemd | Linux服务管理集成 |

### 服务器技术选型

| 组件 | 选择 | 理由 |
|------|------|------|
| **主语言** | Python/FastAPI | 快速开发、异步支持、单一阿里云服务器部署 |
| **Web框架** | FastAPI | 高性能、自动API文档、类型安全 |
| **WebSocket** | FastAPI WebSocket支持 | 与HTTP共用同一端口 |
| **数据库** | SQLite/内存存储 | 轻量、无需额外服务 |

### 项目目录结构

```
sd-han/
├── cmd/
│   ├── daemon/                    # 主守护进程
│   │   └── main.go
│   ├── cli/                       # CLI工具
│   │   └── main.go
│   └── ipam/                      # IPAM CLI
│       └── main.go
├── internal/
│   ├── config/                    # 配置解析
│   │   └── config.go
│   ├── daemon/                    # 守护进程核心
│   │   ├── coordinator.go
│   │   ├── peer_manager.go
│   │   └── traversal.go
│   ├── wireguard/                 # WireGuard管理
│   │   ├── wg.go
│   │   └── keys.go
│   ├── nat/                       # NAT穿透
│   │   ├── detector.go
│   │   └── puncher.go
│   ├── mtu/                       # MTU管理
│   │   ├── mtu.go
│   │   └── pmtud.go
│   ├── route/                     # 路由管理
│   │   └── route.go
│   ├── ipam/                      # IPAM客户端
│   │   └── client.go
│   ├── platform/                  # 平台抽象
│   │   ├── platform.go
│   │   ├── linux.go
│   │   ├── darwin.go
│   │   ├── windows.go
│   │   └── freebsd.go
│   └── traffic/                   # 流量拦截
│       └── interceptor.go
├── pkg/
│   ├── socket/                    # UNIX Domain Socket
│   │   └── socket.go
│   ├── utils/                     # 工具函数
│   │   └── utils.go
│   └── types/                     # 共用类型
│       └── types.go
├── coordinator/                    # 协调服务器 (Python)
│   ├── main.py
│   ├── api.py
│   └── models.py
└── config.yaml                    # 配置文件示例
```

---

## CLI命令行工具 (sd-han-cli)

### 设计目标

提供简洁的命令行界面，用于：
- 查看本地连接状态和网络拓扑
- 管理节点连接
- 诊断网络问题
- 实时监控流量

### 命令参考

```bash
# 查看全局状态
sd-han-cli status                    # 显示总体状态
sd-han-cli status --json            # JSON格式输出

# 节点管理
sd-han-cli peers                    # 列出所有节点
sd-han-cli peers --reachable        # 仅显示可达节点
sd-han-cli peer <ip>                # 查看特定节点详情

# 连接管理
sd-han-cli connect <ip>             # 手动触发连接到节点
sd-han-cli connect <ip> --force     # 强制重新穿透
sd-han-cli disconnect <ip>           # 断开与节点的连接
sd-han-cli disconnect all           # 断开所有连接

# 网络拓扑
sd-han-cli topology                 # 显示网络拓扑图
sd-han-cli topology --dot          # Graphviz DOT格式

# 监控模式
sd-han-cli monitor                  # 实时监控模式
sd-han-cli monitor --interval 5    # 5秒刷新间隔

# 调试命令
sd-han-cli trace <ip>              # traceroute到节点
sd-han-cli ping <ip>               # ping节点
sd-han-cli bandwidth <ip>          # 测试到节点的带宽
```

### 输出示例

```bash
$ sd-han-cli status
╔════════════════════════════════════════════════════════════╗
║                    SD-HAN 网络状态                         ║
╠══════════════════════════════════════════════════════════╣
║  本机节点:      pc-beijing (10.10.170.1)                 ║
║  协调服务器:    已连接 (aliyun-main:51821)                ║
║  运行时间:      2h 34m 12s                                ║
╠══════════════════════════════════════════════════════════╣
║  连接统计                                                    ║
║  ├── 直连 (P2P):    2 个节点                              ║
║  ├── 中继 (Relay):  0 个节点                              ║
║  └── 云端转发:      0 个节点                              ║
╠══════════════════════════════════════════════════════════╣
║  流量统计                                                    ║
║  ├── 已发送:      1.24 GB                                ║
║  ├── 已接收:      3.41 GB                                ║
║  └── 当前速率:     12.5 MB/s                             ║
╚══════════════════════════════════════════════════════════╝

$ sd-han-cli peers
╔════════════════════════════════════════════════════════════════╗
║                    可用节点列表 (3/253)                       ║
╠═══════════╦════════════════╦═══════════╦═══════════╦══════════╣
║  节点ID    ║     IP地址      ║  连接状态  ║  最后seen  ║   延迟   ║
╠═══════════╬════════════════╬═══════════╬═══════════╬══════════╣
║  pc-shanghai ║ 10.10.170.2    ║  ✓ 直连   ║   刚刚    ║   23ms   ║
║  pc-guangzhou ║ 10.10.170.3   ║  ✓ 直连   ║   刚刚    ║   45ms   ║
║  pc-chengdu  ║ 10.10.170.4    ║  ○ 离线   ║  2h前    ║    -     ║
╚═══════════╩════════════════╩═══════════╩═══════════╩══════════╝

$ sd-han-cli topology
                        ┌─────────────────┐
                        │   阿里云协调站    │
                        │   (10.10.170.0) │
                        └────────┬────────┘
                                 │
          ┌──────────────────────┼──────────────────────┐
          │                      │                      │
          ▼                      ▼                      ▼
    ┌──────────┐          ┌──────────┐          ┌──────────┐
    │pc-beijing│◄────────►│pc-shanghai│◄───────►│pc-guangzhou│
    │10.10.170.1│   P2P    │10.10.170.2│   P2P    │10.10.170.3 │
    └──────────┘          └──────────┘          └──────────┘
       ↑                      ↑                      ↑
       └──────────────────────┴──────────────────────┘
                   直连网格 (Full Mesh)
```

### CLI实现代码

```go
// cmd/cli/main.go
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// ANSI颜色定义
const (
	Green  = "\033[92m"
	Yellow = "\033[93m"
	Red    = "\033[91m"
	Blue   = "\033[94m"
	Reset  = "\033[0m"
	Bold   = "\033[1m"
)

// 守护进程Socket路径
var daemonSocket = "/var/run/sd-han.sock"

// DaemonClient 与守护进程通信的客户端
type DaemonClient struct {
	socketPath string
}

// NewDaemonClient 创建新的守护进程客户端
func NewDaemonClient(socketPath string) *DaemonClient {
	return &DaemonClient{socketPath: socketPath}
}

// CallDaemon 通过UNIX socket与守护进程通信
func (c *DaemonClient) CallDaemon(command string, args map[string]interface{}) (map[string]interface{}, error) {
	conn, err := net.Dial("unix", c.socketPath)
	if err != nil {
		return nil, fmt.Errorf("无法连接到SD-HAN守护进程: %v", err)
	}
	defer conn.Close()

	request := map[string]interface{}{
		"cmd":  command,
		"args": args,
	}
	if args == nil {
		request["args"] = map[string]interface{}{}
	}

	encoder := json.NewEncoder(conn)
	if err := encoder.Encode(request); err != nil {
		return nil, fmt.Errorf("发送请求失败: %v", err)
	}

	decoder := json.NewDecoder(conn)
	var response map[string]interface{}
	if err := decoder.Decode(&response); err != nil {
		return nil, fmt.Errorf("接收响应失败: %v", err)
	}

	return response, nil
}

var (
	jsonOutput bool
	rootCmd   = &cobra.Command{
		Use:   "sd-han-cli",
		Short: "SD-HAN - 点对点虚拟局域网管理工具",
		Long:  "SD-HAN CLI - 用于管理SD-HAN虚拟局域网节点",
	}
)

// statusCmd 显示网络连接状态
var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "显示网络连接状态",
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewDaemonClient(daemonSocket)
		status, err := client.CallDaemon("status", nil)
		if err != nil {
			fmt.Printf("%s错误: %v%s\n", Red, err, Reset)
			return nil
		}

		if jsonOutput {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			enc.Encode(status)
			return nil
		}

		stats := status["stats"].(map[string]interface{})
		p2p := int(stats["p2p"].(float64))
		relay := int(stats["relay"].(float64))

		fmt.Printf("%s╔════════════════════════════════════════════════════════════╗%s\n", Bold, Reset)
		fmt.Printf("%s║                    SD-HAN 网络状态                         ║%s\n", Bold, Reset)
		fmt.Printf("%s╠══════════════════════════════════════════════════════════╣%s\n", Bold, Reset)
		fmt.Printf("%s║  本机节点:      %s%-31s║%s\n", Bold, Blue, status["node_id"], Reset)
		fmt.Printf("%s║  协调服务器:    %s%-31s║%s\n", Bold, Yellow, status["coordinator"], Reset)
		fmt.Printf("%s║  运行时间:      %s%-31s║%s\n", Bold, status["uptime"], Reset)
		fmt.Printf("%s╠══════════════════════════════════════════════════════════╣%s\n", Bold, Reset)
		fmt.Printf("%s║  连接统计                                                    ║%s\n", Bold, Reset)
		fmt.Printf("%s║  ├── %s✓ 直连%s: %d 个节点                                ║%s\n", Bold, Green, Reset, p2p)
		fmt.Printf("%s║  └── %s◐ 中继%s: %d 个节点                                ║%s\n", Bold, Yellow, Reset, relay)
		fmt.Printf("%s╚══════════════════════════════════════════════════════════╝%s\n", Bold, Reset)
		return nil
	},
}

// peersCmd 列出所有节点
var peersCmd = &cobra.Command{
	Use:   "peers",
	Short: "列出所有节点",
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewDaemonClient(daemonSocket)
		response, err := client.CallDaemon("peer_list", map[string]interface{}{"reachable_only": false})
		if err != nil {
			fmt.Printf("%s错误: %v%s\n", Red, err, Reset)
			return nil
		}

		peers := response["peers"].([]interface{})

		fmt.Printf("%s╔════════════════════════════════════════════════════════════════╗%s\n", Bold, Reset)
		fmt.Printf("%s║              可用节点列表 (%d/253)                       ║%s\n", Bold, len(peers), Reset)
		fmt.Printf("%s╠═══════════╦════════════════╦═══════════╦═══════════╦══════════╣%s\n", Bold, Reset)
		fmt.Printf("%s║  节点ID    ║     IP地址      ║  连接状态  ║  最后seen  ║   延迟   ║%s\n", Bold, Reset)

		for _, p := range peers {
			peer := p.(map[string]interface{})
			status := peer["status"].(string)

			var statusIcon string
			switch status {
			case "p2p":
				statusIcon = fmt.Sprintf("%s✓ 直连%s", Green, Reset)
			case "relay":
				statusIcon = fmt.Sprintf("%s◐ 中继%s", Yellow, Reset)
			default:
				statusIcon = fmt.Sprintf("%s○ 离线%s", Red, Reset)
			}

			lastSeen := peer["last_seen"].(float64)
			diff := time.Now().Unix() - int64(lastSeen)
			var seenStr string
			switch {
			case diff < 60:
				seenStr = "刚刚"
			case diff < 3600:
				seenStr = fmt.Sprintf("%dm前", diff/60)
			default:
				seenStr = fmt.Sprintf("%dh前", diff/3600)
			}

			latency := peer["latency"].(float64)
			latencyStr := fmt.Sprintf("%.0fms", latency)
			if latency == 0 {
				latencyStr = "-"
			}

			fmt.Printf("%s║ %-9s ║ %-14s ║ %-9s ║ %-9s ║ %-8s ║%s\n",
				Bold, peer["node_id"], peer["ip"], statusIcon, seenStr, latencyStr, Reset)
		}
		fmt.Printf("%s╚═══════════╩════════════════╩═══════════╩═══════════╩══════════╝%s\n", Bold, Reset)
		return nil
	},
}

// connectCmd 手动触发连接
var connectCmd = &cobra.Command{
	Use:   "connect <ip>",
	Short: "手动触发连接到节点",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewDaemonClient(daemonSocket)
		fmt.Printf("正在连接到 %s...\n", args[0])
		result, err := client.CallDaemon("connect", map[string]interface{}{"ip": args[0]})
		if err != nil {
			fmt.Printf("%s✗ 连接失败: %v%s\n", Red, err, Reset)
			return nil
		}

		success := result["success"].(bool)
		if success {
			fmt.Printf("%s✓ 连接成功%s\n", Green, Reset)
			fmt.Printf("  类型: %s\n", result["type"])
		} else {
			fmt.Printf("%s✗ 连接失败: %v%s\n", Red, result["error"], Reset)
		}
		return nil
	},
}

// disconnectCmd 断开连接
var disconnectCmd = &cobra.Command{
	Use:   "disconnect [ip]",
	Short: "断开与节点的连接",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewDaemonClient(daemonSocket)
		if len(args) > 0 {
			_, err := client.CallDaemon("disconnect", map[string]interface{}{"ip": args[0]})
			if err == nil {
				fmt.Printf("%s已断开与 %s 的连接%s\n", Green, args[0], Reset)
			}
		} else {
			client.CallDaemon("disconnect_all", nil)
			fmt.Printf("%s已断开所有连接%s\n", Green, Reset)
		}
		return nil
	},
}

// topologyCmd 显示网络拓扑
var topologyCmd = &cobra.Command{
	Use:   "topology",
	Short: "显示网络拓扑",
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewDaemonClient(daemonSocket)
		topo, _ := client.CallDaemon("topology", nil)

		nodes := topo["nodes"].([]interface{})
		fmt.Printf("%s网络拓扑%s\n", Bold, Reset)
		for _, n := range nodes {
			node := n.(map[string]interface{})
			fmt.Printf("  %s [%s]\n", node["ip"], node["status"])
		}
		return nil
	},
}

// monitorCmd 实时监控
var monitorCmd = &cobra.Command{
	Use:   "monitor",
	Short: "实时监控网络状态",
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewDaemonClient(daemonSocket)
		oldState, _ := term.MakeRaw(int(os.Stdin.Fd()))

		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt, syscall.SIGTERM)
		go func() {
			<-c
			term.Restore(int(os.Stdin.Fd()), oldState)
			os.Exit(0)
		}()

		for {
			status, _ := client.CallDaemon("status", nil)
			fmt.Printf("\033[2J\033[H") // 清屏
			fmt.Printf("%sSD-HAN 实时监控 (Ctrl+C 退出)%s\n", Bold, Reset)

			peers := status["peers"].([]interface{})
			for _, p := range peers {
				peer := p.(map[string]interface{})
				var icon, color string
				switch peer["status"] {
				case "p2p":
					icon, color = "●", Green
				case "relay":
					icon, color = "◐", Yellow
				default:
					icon, color = "○", Red
				}
				latency := peer["latency"].(float64)
				latencyStr := fmt.Sprintf("%.0f", latency)
				if latency == 0 {
					latencyStr = "-"
				}
				fmt.Printf("  %s%s%s %s lat:%sm\n", color, icon, Reset, peer["ip"], latencyStr)
			}
			time.Sleep(2 * time.Second)
		}
	},
}

// peerCmd 查看特定节点详情
var peerCmd = &cobra.Command{
	Use:   "peer <ip>",
	Short: "查看特定节点详细信息",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewDaemonClient(daemonSocket)
		info, _ := client.CallDaemon("peer_info", map[string]interface{}{"ip": args[0]})

		if info["status"] == "error" {
			fmt.Printf("%s未找到节点 %s%s\n", Red, args[0], Reset)
			return nil
		}

		fmt.Printf("%s节点信息: %s%s\n", Bold, info["node_id"], Reset)
		fmt.Printf("  IP地址:     %s\n", info["ip"])
		fmt.Printf("  连接状态:   %s\n", info["status"])
		fmt.Printf("  延迟:       %sms\n", info["latency"])
		return nil
	},
}

func init() {
	rootCmd.AddCommand(statusCmd, peersCmd, connectCmd, disconnectCmd, topologyCmd, monitorCmd, peerCmd)
	rootCmd.PersistentFlags().BoolVarP(&jsonOutput, "json", "", false, "JSON格式输出")
}
```

### 与守护进程通信协议

```go
// 通信协议定义 (pkg/socket/protocol.go)

type Request struct {
	Cmd  string                 `json:"cmd"`
	Args map[string]interface{} `json:"args,omitempty"`
}

type Response struct {
	Status string                 `json:"status"` // "ok" | "error"
	Data   map[string]interface{} `json:"data,omitempty"`
	Error  string                 `json:"error,omitempty"`
}

// 命令列表
var COMMANDS = map[string]bool{
	"status":       true, // 获取全局状态
	"peer_list":    true, // 获取节点列表
	"peer_info":    true, // 获取特定节点信息
	"connect":      true, // 触发连接
	"disconnect":   true, // 断开连接
	"disconnect_all": true, // 断开所有连接
	"topology":     true, // 获取拓扑信息
}

// DaemonSocketServer 守护进程Socket服务器
type DaemonSocketServer struct {
	SocketPath string
	Handler    CommandHandler
}
```

---

## 多平台支持设计

### 1. 平台抽象架构

```
┌─────────────────────────────────────────────────────────────────────────┐
│                      多平台支持架构                                       │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│  ┌─────────────────────────────────────────────────────────────────┐  │
│  │                     Platform Abstraction Layer                   │  │
│  │  ┌─────────────┐ ┌─────────────┐ ┌─────────────┐ ┌───────────┐ │  │
│  │  │ Platform    │ │ Network     │ │ Firewall    │ │ Service   │ │  │
│  │  │ Interface   │ │ Configurator│ │ Manager     │ │ Manager   │ │  │
│  │  └──────┬──────┘ └──────┬──────┘ └──────┬──────┘ └─────┬─────┘ │  │
│  │         │               │               │               │       │  │
│  │  ┌──────▼──────┐ ┌──────▼──────┐ ┌──────▼──────┐ ┌─────▼─────┐ │  │
│  │  │LinuxImpl    │ │LinuxImpl    │ │LinuxImpl    │ │LinuxImpl  │ │  │
│  │  │macOSImpl    │ │macOSImpl    │ │macOSImpl    │ │macOSImpl  │ │  │
│  │  │WindowsImpl  │ │WindowsImpl  │ │WindowsImpl  │ │WindowsImpl│ │  │
│  │  │FreeBSDImpl │ │FreeBSDImpl  │ │FreeBSDImpl  │ │FreeBSDImpl│ │  │
│  │  └─────────────┘ └─────────────┘ └─────────────┘ └───────────┘ │  │
│  └─────────────────────────────────────────────────────────────────┘  │
│                                                                          │
│  ┌─────────────────────────────────────────────────────────────────┐  │
│  │                      Platform-Independent Layer                  │  │
│  │     WireGuard管理 | NAT穿透控制 | 路由管理 | 状态缓存           │  │
│  └─────────────────────────────────────────────────────────────────┘  │
│                                                                          │
└─────────────────────────────────────────────────────────────────────────┘
```

### 2. 平台特定组件映射

| 功能 | Linux | macOS | Windows | FreeBSD |
|------|-------|-------|---------|---------|
| **IP地址配置** | `ip addr` | `ifconfig`/`ip` | `netsh`/`powershell` | `ifconfig`/`ip` |
| **防火墙** | iptables/nftables | pf | Windows Firewall | ipfw/pf |
| **连接追踪** | conntrack | - | - | - |
| **WireGuard** | wg/wg-quick | WireGuard.app | WireGuard GUI | wireguard-go |
| **服务管理** | systemd | launchd | Windows Service | rc.d |
| **Socket通信** | UNIX Domain | UNIX Domain | Named Pipe | UNIX Domain |
| **路由表** | `ip route` | `route`/`ip route` | `route print` | `route` |

### 3. 平台检测与适配

```go
// internal/platform/platform.go
package platform

import (
	"fmt"
	"os/exec"
	"runtime"
)

// PlatformType 平台类型
type PlatformType string

const (
	PlatformLinux   PlatformType = "linux"
	PlatformDarwin  PlatformType = "darwin"
	PlatformWindows PlatformType = "windows"
	PlatformFreeBSD PlatformType = "freebsd"
)

// Platform 平台抽象接口
type Platform interface {
	Type() PlatformType
	ConfigureIP(interfaceName string, ip string, prefix int) error
	ConfigureFirewall(action string, port int, protocol string) error
	GetPublicIP() (string, error)
	GetWireGuardInterface() string
	StartService(name string) error
	StopService(name string) error
}

// NewPlatform 创建对应平台的实例
func NewPlatform() Platform {
	switch runtime.GOOS {
	case "linux":
		return &LinuxPlatform{}
	case "darwin":
		return &DarwinPlatform{}
	case "windows":
		return &WindowsPlatform{}
	case "freebsd":
		return &FreeBSDPlatform{}
	default:
		panic(fmt.Sprintf("unsupported platform: %s", runtime.GOOS))
	}
}

// GetCurrentPlatform 获取当前运行平台
func GetCurrentPlatform() Platform {
	return NewPlatform()
}

// IsLinux 判断是否为Linux平台
func IsLinux() bool {
	return runtime.GOOS == "linux"
}
```

```go
// internal/platform/linux.go
//go:build linux

package platform

import (
	"fmt"
	"net/http"
	"os/exec"
	"strings"
)

// LinuxPlatform Linux平台实现
type LinuxPlatform struct{}

// Type 返回平台类型
func (p *LinuxPlatform) Type() PlatformType {
	return PlatformLinux
}

// ConfigureIP 配置IP地址
func (p *LinuxPlatform) ConfigureIP(interfaceName string, ip string, prefix int) error {
	cmd := exec.Command("ip", "addr", "add", fmt.Sprintf("%s/%d", ip, prefix), "dev", interfaceName)
	return cmd.Run()
}

// ConfigureFirewall 配置防火墙规则
func (p *LinuxPlatform) ConfigureFirewall(action string, port int, protocol string) error {
	// 优先使用nftables
	actionName := "ACCEPT"
	if action == "deny" {
		actionName = "DROP"
	}

	cmd := exec.Command("iptables", "-A", "INPUT",
		"-p", protocol,
		"--dport", fmt.Sprintf("%d", port),
		"-j", actionName)
	return cmd.Run()
}

// GetPublicIP 获取公网IP
func (p *LinuxPlatform) GetPublicIP() (string, error) {
	resp, err := http.Get("https://api.ipify.org")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	buf := make([]byte, 64)
	n, _ := resp.Body.Read(buf)
	return strings.TrimSpace(string(buf[:n])), nil
}

// GetWireGuardInterface 获取WireGuard接口名
func (p *LinuxPlatform) GetWireGuardInterface() string {
	return "wg0"
}

// StartService 启动服务
func (p *LinuxPlatform) StartService(name string) error {
	cmd := exec.Command("systemctl", "start", name)
	return cmd.Run()
}

// StopService 停止服务
func (p *LinuxPlatform) StopService(name string) error {
	cmd := exec.Command("systemctl", "stop", name)
	return cmd.Run()
}
```

```go
// internal/platform/darwin.go
//go:build darwin

package platform

import (
	"fmt"
	"net/http"
	"os/exec"
	"strings"
)

// DarwinPlatform macOS平台实现
type DarwinPlatform struct{}

func (p *DarwinPlatform) Type() PlatformType {
	return PlatformDarwin
}

func (p *DarwinPlatform) ConfigureIP(interfaceName string, ip string, prefix int) error {
	// 优先使用ifconfig
	cmd := exec.Command("ifconfig", interfaceName, "inet", ip, "netmask", fmt.Sprintf("%d", prefix))
	if err := cmd.Run(); err != nil {
		// 备用ip命令
		cmd = exec.Command("ip", "addr", "add", fmt.Sprintf("%s/%d", ip, prefix), "dev", interfaceName)
		return cmd.Run()
	}
	return nil
}

func (p *DarwinPlatform) ConfigureFirewall(action string, port int, protocol string) error {
	// macOS使用pf (Packet Filter)
	// 实际实现需要修改/etc/pf.conf
	return nil
}

func (p *DarwinPlatform) GetPublicIP() (string, error) {
	resp, err := http.Get("https://api.ipify.org")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	buf := make([]byte, 64)
	n, _ := resp.Body.Read(buf)
	return strings.TrimSpace(string(buf[:n])), nil
}

func (p *DarwinPlatform) GetWireGuardInterface() string {
	return "utun10" // macOS WireGuard使用utun接口
}

func (p *DarwinPlatform) StartService(name string) error {
	cmd := exec.Command("launchctl", "load", fmt.Sprintf("/Library/LaunchDaemons/%s.plist", name))
	return cmd.Run()
}

func (p *DarwinPlatform) StopService(name string) error {
	cmd := exec.Command("launchctl", "unload", fmt.Sprintf("/Library/LaunchDaemons/%s.plist", name))
	return cmd.Run()
}
```

```go
// internal/platform/windows.go
//go:build windows

package platform

import (
	"fmt"
	"net/http"
	"os/exec"
	"strings"
)

// WindowsPlatform Windows平台实现
type WindowsPlatform struct{}

func (p *WindowsPlatform) Type() PlatformType {
	return PlatformWindows
}

func (p *WindowsPlatform) ConfigureIP(interfaceName string, ip string, prefix int) error {
	cmd := exec.Command("netsh", "interface", "ip", "set", "address",
		fmt.Sprintf("name=%s", interfaceName),
		fmt.Sprintf("static=%s", ip),
		fmt.Sprintf("mask=%d", prefix))
	return cmd.Run()
}

func (p *WindowsPlatform) ConfigureFirewall(action string, port int, protocol string) error {
	actionName := "allow"
	if action == "deny" {
		actionName = "block"
	}
	protocolName := "udp"
	if protocol == "tcp" {
		protocolName = "tcp"
	}

	cmd := exec.Command("netsh", "advfirewall", "firewall", "add", "rule",
		fmt.Sprintf("name=SD-HAN-%d", port),
		"dir=in",
		fmt.Sprintf("action=%s", actionName),
		fmt.Sprintf("protocol=%s", protocolName),
		fmt.Sprintf("localport=%d", port))
	return cmd.Run()
}

func (p *WindowsPlatform) GetPublicIP() (string, error) {
	resp, err := http.Get("https://api.ipify.org")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	buf := make([]byte, 64)
	n, _ := resp.Body.Read(buf)
	return strings.TrimSpace(string(buf[:n])), nil
}

func (p *WindowsPlatform) GetWireGuardInterface() string {
	return "wg0"
}

func (p *WindowsPlatform) StartService(name string) error {
	cmd := exec.Command("net", "start", name)
	return cmd.Run()
}

func (p *WindowsPlatform) StopService(name string) error {
	cmd := exec.Command("net", "stop", name)
	return cmd.Run()
}
```

```go
// internal/platform/freebsd.go
//go:build freebsd

package platform

import (
	"fmt"
	"net/http"
	"os/exec"
	"strings"
)

// FreeBSDPlatform FreeBSD平台实现
type FreeBSDPlatform struct{}

func (p *FreeBSDPlatform) Type() PlatformType {
	return PlatformFreeBSD
}

func (p *FreeBSDPlatform) ConfigureIP(interfaceName string, ip string, prefix int) error {
	cmd := exec.Command("ifconfig", interfaceName, "inet", ip, "netmask", fmt.Sprintf("%d", prefix))
	return cmd.Run()
}

func (p *FreeBSDPlatform) ConfigureFirewall(action string, port int, protocol string) error {
	// FreeBSD使用ipfw或pf
	return nil
}

func (p *FreeBSDPlatform) GetPublicIP() (string, error) {
	resp, err := http.Get("https://api.ipify.org")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	buf := make([]byte, 64)
	n, _ := resp.Body.Read(buf)
	return strings.TrimSpace(string(buf[:n])), nil
}

func (p *FreeBSDPlatform) GetWireGuardInterface() string {
	return "wg0"
}

func (p *FreeBSDPlatform) StartService(name string) error {
	cmd := exec.Command("service", name, "start")
	return cmd.Run()
}

func (p *FreeBSDPlatform) StopService(name string) error {
	cmd := exec.Command("service", name, "stop")
	return cmd.Run()
}
```

### 4. CLI跨平台支持

```go
// internal/platform/socket_unix.go
//go:build !windows

package platform

import (
	"fmt"
	"runtime"
)

// GetSocketPath 获取守护进程Socket路径
func GetSocketPath() string {
	return "/var/run/sd-han.sock"
}

// IsWindowsNamedPipe 判断是否为Windows命名管道
func IsWindowsNamedPipe() bool {
	return false
}

// MakeAbsolutePath 转换绝对路径
func MakeAbsolutePath(path string) string {
	return path
}
```

```go
// internal/platform/socket_windows.go
//go:build windows

package platform

import (
	"fmt"
	"runtime"
)

// GetSocketPath 获取守护进程Socket路径 (Windows命名管道)
func GetSocketPath() string {
	return `\\.\pipe\sd-han`
}

// IsWindowsNamedPipe 判断是否为Windows命名管道
func IsWindowsNamedPipe() bool {
	return runtime.GOOS == "windows"
}

// MakeAbsolutePath 转换绝对路径
func MakeAbsolutePath(path string) string {
	return strings.ReplaceAll(path, "/", "\\")
}
```

### 5. 平台兼容性矩阵

| 功能 | Linux | macOS | Windows | FreeBSD | 优先级 |
|------|-------|-------|---------|---------|--------|
| **核心功能** | | | | | |
| WireGuard隧道 | ✅ | ✅ | ✅ | ✅ | P0 |
| 按需穿透 | ✅ | ✅ | ✅ | ✅ | P0 |
| CLI管理 | ✅ | ✅ | ✅ | ✅ | P0 |
| 自动IP分配 | ✅ | ✅ | ✅ | ✅ | P0 |
| **平台功能** | | | | | |
| 流量拦截 | ✅ iptables | ⚠️ pf | ⚠️ WinFW | ⚠️ ipfw | P1 |
| 连接追踪 | ✅ conntrack | ❌ | ❌ | ❌ | P2 |
| 系统服务 | ✅ systemd | ⚠️ launchd | ⚠️ SCM | ⚠️ rc.d | P1 |
| **高级功能** | | | | | |
| GUI界面 | ❌ | ❌ | ✅ | ❌ | P3 |
| 系统托盘 | ❌ | ❌ | ✅ | ❌ | P3 |

> ✅ 完全支持 | ⚠️ 部分支持/需适配 | ❌ 不支持

### 6. 实现优先级

```
第一阶段 (P0) - 基础功能
├── Linux完整实现
├── macOS基础实现 (使用Homebrew安装wireguard-tools)
├── Windows基础实现 (使用wireguard-go)
└── FreeBSD基础实现 (使用wireguard-go)

第二阶段 (P1) - 平台适配
├── macOS系统服务适配
├── Windows系统服务适配
├── FreeBSD系统服务适配
└── 流量拦截适配

第三阶段 (P2) - 高级功能
├── 连接追踪移植
└── 性能优化

第四阶段 (P3) - 用户体验
├── Windows GUI
├── macOS菜单栏应用
└── 安装包制作
```

---

## 端口转发节点支持

### 1. 场景分析

```
┌─────────────────────────────────────────────────────────────────────────┐
│                        节点接入类型                                      │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│   类型A: NAT后节点 (常规)                                               │
│   ┌─────────┐     NAT设备      ┌─────────┐                           │
│   │  PC-A   │ ───► 路由器 ───►  │ 互联网   │                           │
│   │ :51820  │    (FULL CONE)   │         │                           │
│   └─────────┘                  └─────────┘                           │
│   特点: 需要UDP打洞                                                        │
│                                                                          │
│   类型B: 端口转发节点                                                     │
│   ┌─────────┐     端口转发    ┌─────────┐                           │
│   │  PC-B   │ ◄── 路由器 ◄──  │  互联网  │                           │
│   │ :51820  │     (51820→PC-B) │         │                           │
│   └─────────┘                  └─────────┘                           │
│   特点: 公网可直接访问，无需打洞                                           │
│                                                                          │
│   类型C: 公网IP节点                                                       │
│   ┌─────────┐                  ┌─────────┐                           │
│   │  PC-C   │ ◄──────────────►│  互联网  │                           │
│   │ :51820  │                  │         │                           │
│   └─────────┘                  └─────────┘                           │
│   特点: 完全公网可达，最优连接                                            │
│                                                                          │
└─────────────────────────────────────────────────────────────────────────┘
```

### 2. 节点类型分类

| 类型 | 标识 | 特点 | 连接方式 |
|------|------|------|----------|
| **NAT节点** | NAT_BEHIND | NAT后，需要打洞 | 协调服务器协助打洞 |
| **端口转发节点** | PORT_FORWARD | 路由器映射端口 | 直接连接 |
| **公网节点** | PUBLIC | 公网IP | 直接连接 |
| **中继节点** | RELAY | NAT或端口转发 | 可作为其他节点的中继 |

### 3. NAT类型检测

```go
// internal/nat/detector.go
package nat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/pion/stun"
)

// NATType NAT类型枚举
type NATType string

const (
	NATTypeUnknown      NATType = "unknown"
	NATTypeFullCone    NATType = "full_cone"
	NATTypeRestricted  NATType = "restricted_cone"
	NATTypePortRestricted NATType = "port_restricted"
	NATTypeSymmetric   NATType = "symmetric"
	NATTypePublic      NATType = "public"      // 公网IP
	NATTypePortForward NATType = "forward"     // 端口转发
)

// NATInfo NAT检测信息
type NATInfo struct {
	LocalIP    string `json:"local_ip"`
	LocalPort  int    `json:"local_port"`
	PublicIP   string `json:"public_ip"`
	PublicPort int    `json:"public_port"`
}

// NATDetector NAT类型检测器
type NATDetector struct {
	coordinatorURL string
	httpClient    *http.Client
}

// NewNATDetector 创建NAT检测器
func NewNATDetector(coordinatorURL string) *NATDetector {
	return &NATDetector{
		coordinatorURL: coordinatorURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Detect 检测NAT类型
func (d *NATDetector) Detect() (NATType, error) {
	// 步骤1: 获取本地观察到的地址
	localInfo, err := d.getLocalInfo()
	if err != nil {
		return NATTypeUnknown, fmt.Errorf("获取本地信息失败: %v", err)
	}

	// 步骤2: 使用STUN检测公网信息
	publicInfo, err := d.stunDetect()
	if err != nil {
		// STUN失败，尝试协调服务器检测
		publicInfo, err = d.requestServerDetection(localInfo)
		if err != nil {
			return NATTypeUnknown, fmt.Errorf("获取公网信息失败: %v", err)
		}
	}

	// 步骤3: 分析比较
	return d.analyzeNATType(localInfo, publicInfo), nil
}

// getLocalInfo 获取本地观察到的信息
func (d *NATDetector) getLocalInfo() (*NATInfo, error) {
	// 解析协调服务器地址
	host := d.coordinatorURL
	if len(host) > 7 && host[:7] == "http://" {
		host = host[7:]
	} else if len(host) > 8 && host[:8] == "https://" {
		host = host[8:]
	}

	conn, err := net.Dial("udp", host+":51821")
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	localAddr := conn.LocalAddr().(*net.UDPAddr)

	return &NATInfo{
		LocalIP:   localAddr.IP.String(),
		LocalPort: localAddr.Port,
	}, nil
}

// stunDetect 使用STUN协议检测NAT类型
func (d *NATDetector) stunDetect() (*NATInfo, error) {
	// 使用公共STUN服务器
	stunServer := "stun.l.google.com:19302"

	// 创建STUN客户端
	client, err := stun.NewClient(stunServer)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	// 构建Binding请求
	message := stun.MustBuild(stun.TransactionID, stun.BindingRequest)

	// 发送请求并等待响应
	response, err := client.Do(message)
	if err != nil {
		return nil, err
	}

	// 解析响应获取公网IP和端口
	var xorAddr stun.XORMappedAddress
	if err := xorAddr.GetFrom(response); err != nil {
		return nil, err
	}

	return &NATInfo{
		PublicIP:   xorAddr.IP.String(),
		PublicPort: xorAddr.Port,
	}, nil
}

// requestServerDetection 请求协调服务器检测公网信息
func (d *NATDetector) requestServerDetection(localInfo *NATInfo) (*NATInfo, error) {
	data := map[string]interface{}{
		"local_ip":   localInfo.LocalIP,
		"local_port": localInfo.LocalPort,
		"timestamp":  time.Now().Unix(),
	}

	body, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	resp, err := d.httpClient.Post(
		d.coordinatorURL+"/api/v1/nat/detect",
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	return &NATInfo{
		PublicIP:   result["public_ip"].(string),
		PublicPort: int(result["public_port"].(float64)),
	}, nil
}

// analyzeNATType 分析NAT类型
func (d *NATDetector) analyzeNATType(localInfo, publicInfo *NATInfo) NATType {
	// 检查是否是公网IP
	if localInfo.LocalIP == publicInfo.PublicIP {
		if localInfo.LocalPort == publicInfo.PublicPort {
			return NATTypePublic // 公网IP
		}
		return NATTypePortForward // 端口转发
	}

	// 检查端口变化
	if localInfo.LocalPort == publicInfo.PublicPort {
		return NATTypeFullCone
	}

	// 端口被修改，可能是对称NAT
	return NATTypeSymmetric
}

// IsPunchable 判断是否可穿透
func (t NATType) IsPunchable() bool {
	return t == NATTypeFullCone || t == NATTypePortForward || t == NATTypePublic
}

// String NAT类型字符串表示
func (t NATType) String() string {
	switch t {
	case NATTypePublic:
		return "公网IP"
	case NATTypePortForward:
		return "端口转发"
	case NATTypeFullCone:
		return "Full Cone NAT"
	case NATTypeRestricted:
		return "Restricted Cone NAT"
	case NATTypePortRestricted:
		return "Port Restricted Cone NAT"
	case NATTypeSymmetric:
		return "对称NAT"
	default:
		return "未知"
	}
}
```

### 4. 端口转发节点配置

#### 4.1 自动检测与配置

```go
// internal/nat/port_forward.go
package nat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// PortForwardChecker 端口转发检查器
type PortForwardChecker struct {
	coordinatorURL string
	detector      *NATDetector
	httpClient    *http.Client
}

// NewPortForwardChecker 创建端口转发检查器
func NewPortForwardChecker(coordinatorURL string) *PortForwardChecker {
	return &PortForwardChecker{
		coordinatorURL: coordinatorURL,
		detector:       NewNATDetector(coordinatorURL),
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// PortForwardResult 端口转发检测结果
type PortForwardResult struct {
	Configured  bool   `json:"configured"`
	Type        string `json:"type"`
	PublicIP    string `json:"public_ip"`
	PublicPort  int    `json:"public_port"`
	LocalPort   int    `json:"local_port"`
	Advice      string `json:"advice"`
}

// Check 检查端口转发是否已配置
func (c *PortForwardChecker) Check() (*PortForwardResult, error) {
	natType, err := c.detector.Detect()
	if err != nil {
		return nil, err
	}

	result := &PortForwardResult{
		Type:      string(natType),
		LocalPort: 51820,
	}

	switch natType {
	case NATTypePublic:
		result.Configured = true
		result.Advice = "公网IP，无需配置"
		result.PublicPort = result.LocalPort

	case NATTypePortForward:
		result.Configured = true
		result.Advice = "端口转发已配置，可直接连接其他节点"
		result.PublicPort = result.LocalPort

	case NATTypeFullCone:
		result.Configured = false
		result.Advice = "NAT Full Cone，建议在路由器配置端口转发以获得更好体验"

	default:
		result.Configured = false
		result.Advice = "建议配置端口转发，否则可能无法建立P2P连接"
	}

	return result, nil
}

// RegisterAsPortForward 注册为端口转发节点
func (c *PortForwardChecker) RegisterAsPortForward(publicPort int) error {
	data := map[string]interface{}{
		"public_port": publicPort,
		"capabilities": []string{"p2p_initiator", "p2p_receiver", "relay"},
	}

	body, err := json.Marshal(data)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Post(
		c.coordinatorURL+"/api/v1/nodes/register-port-forward",
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("注册失败: %s", resp.Status)
	}

	return nil
}
```

#### 4.2 路由器端口转发配置指导

```yaml
# 端口转发配置模板
router_port_forwarding:
  description: "SD-HAN 节点端口转发配置指南"

  # 通用配置
  protocol: "UDP"
  external_port: "51820"
  internal_port: "51820"
  internal_ip: "节点的本地IP"

  # 各平台说明
  platforms:
    linux:
      - "登录路由器管理界面"
      - "找到端口转发/虚拟服务器设置"
      - "添加规则: UDP 51820 -> 节点本地IP:51820"
      - "保存并应用"

    macos:
      - "系统偏好设置 > 共享 > 防火墙"
      - "或使用Sharing List配置"
      - "确保WireGuard应用允许传入连接"

    windows:
      - "控制面板 > Windows Defender 防火墙 > 高级设置"
      - "入站规则 > 新建规则"
      - "端口 > UDP 51820 > 允许连接"

  # 验证方法
  verification:
    - "curl https://api.ipify.org -s 获取公网IP"
    - "nc -uzv <公网IP> 51820"
    - "应该显示连接成功或超时(而非拒绝)"
```

#### 4.3 协调服务器端支持

```python
# coordinator/port_forward_handler.py

from fastapi import HTTPException
from typing import Dict, Optional


class PortForwardManager:
    """端口转发节点管理器"""

    def __init__(self):
        # 端口转发节点注册表
        self.port_forward_nodes: Dict[str, dict] = {}

    def register_node(self, node_id: str, public_port: int,
                      capabilities: list = None) -> dict:
        """
        注册端口转发节点
        """
        node_info = {
            "node_id": node_id,
            "public_port": public_port,
            "capabilities": capabilities or ["p2p_initiator", "p2p_receiver"],
            "registered_at": time.time()
        }

        self.port_forward_nodes[node_id] = node_info

        return {"status": "ok", "node_id": node_id}

    def get_reachable_nodes(self) -> list:
        """
        获取所有可直接连接的节点
        """
        return [
            {
                "node_id": nid,
                "public_port": info["public_port"],
                "capabilities": info["capabilities"]
            }
            for nid, info in self.port_forward_nodes.items()
        ]

    def notify_peers(self, node_id: str):
        """
        通知其他节点此节点可直接连接
        """
        # 通过WebSocket推送通知
        pass
```

### 5. 混合网络设计

```
┌─────────────────────────────────────────────────────────────────────────┐
│                        混合网络连接示意图                                 │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│   ┌─────────────┐                                                       │
│   │ 公网节点C   │  ╔═══════════════════════════════════════════════╗  │
│   │ :51820     │  ║                  全连接图                        ║  │
│   └──────┬──────┘  ║  A◄──────►B◄──────►C◄──────►D                ║  │
│          │           ║  │╲       ╱│╲       ╱│╲       ╱│           ║  │
│          │           ║  │ ╲     ╱ │ ╲     ╱ │ ╲     ╱ │           ║  │
│          │           ║  │  ╲   ╱  │  ╲   ╱  │  ╲   ╱  │           ║  │
│          │           ║  │   ╲ ╱   │   ╲ ╱   │   ╲ ╱   │           ║  │
│          │           ║  A──────►B──────►C──────►D                 ║  │
│          │           ╚═══════════════════════════════════════════════╝  │
│          │                                                               │
│   ┌──────┴──────┐                                                       │
│   │ 端口转发节点B│                                                       │
│   │ :51820     │                                                       │
│   └──────┬──────┘                                                       │
│          │                                                               │
│          │ NAT                                                           │
│   ┌──────┴──────┐                                                       │
│   │ NAT节点A    │                                                       │
│   │ :51820     │                                                       │
│   └─────────────┘                                                       │
│                                                                          │
│   图例:                                                                 │
│   ═══ 直连 (P2P)                                                        │
│   ─── 直连建立中                                                        │
│                                                                          │
└─────────────────────────────────────────────────────────────────────────┘
```

### 6. 节点连接优先级

| 节点类型 | 作为目标 | 作为发起者 | 备注 |
|---------|---------|-----------|------|
| **公网节点** | ✅ 直接连接 | ✅ 直接连接 | 最优 |
| **端口转发** | ✅ 直接连接 | ✅ 直接连接 | 优 |
| **FULL CONE** | ✅ 打洞后连接 | ✅ 打洞后连接 | 良 |
| **其他NAT** | ⚠️ 需中继 | ⚠️ 需中继 | 中 |

```go
// connection_priority.go

// ConnectionPriority 连接优先级管理器
type ConnectionPriority int

const (
	PriorityPublic ConnectionPriority = iota  // 最高优先级
	PriorityPortForward                       // 端口转发
	PriorityFullCone                          // FULL CONE NAT
	PriorityRestricted                        // 受限NAT
	PrioritySymmetric                          // 对称NAT
	PriorityUnknown                           // 最低
)

var priorityNames = map[ConnectionPriority]string{
	PriorityPublic:      "public",
	PriorityPortForward: "port_forward",
	PriorityFullCone:    "full_cone",
	PriorityRestricted:  "restricted",
	PrioritySymmetric:   "symmetric",
	PriorityUnknown:     "unknown",
}

// GetBestPath 获取到目标节点的最佳路径
//
// 优先选择:
// 1. 直连 (如果目标或本节点是公网/端口转发)
// 2. 中继 (通过双方都能连接的中继节点)
// 3. 云转发 (最后手段)
func (c ConnectionPriority) GetBestPath(availableNodes []map[string]interface{}, targetNatType string) string {
	if targetNatType == "public" || targetNatType == "port_forward" {
		return "direct"
	}

	// 需要中继
	for _, node := range availableNodes {
		natType, ok := node["nat_type"].(string)
		if ok && (natType == "public" || natType == "port_forward") {
			nodeID, _ := node["node_id"].(string)
			return "relay_via_" + nodeID
		}
	}

	return "cloud_relay"
}

// GetPriority 获取NAT类型的优先级
func GetPriority(natType string) ConnectionPriority {
	switch natType {
	case "public":
		return PriorityPublic
	case "port_forward":
		return PriorityPortForward
	case "full_cone":
		return PriorityFullCone
	case "restricted":
		return PriorityRestricted
	case "symmetric":
		return PrioritySymmetric
	default:
		return PriorityUnknown
	}
}
```

### 7. 配置示例

#### 7.1 端口转发节点配置

```yaml
# /etc/sd-han/config.yaml (端口转发节点)

node_id: "pc-office"
alias_ip: "10.10.170.5"

# 网络配置
network:
  mode: "port_forward"  # 端口转发模式
  public_port: 51820    # 路由器转发的端口

# NAT配置
nat:
  type: "port_forward"  # 将由检测自动确定
  auto_detect: true     # 自动检测NAT类型

# 能力声明
capabilities:
  - "p2p_initiator"    # 可主动发起P2P连接
  - "p2p_receiver"     # 可接收P2P连接
  - "relay"            # 可作为中继节点

# 协调器配置
coordinator:
  url: "http://your-server:51821"
```

#### 7.2 协调器配置（支持端口转发）

```yaml
# coordinator/config.yaml

# 节点类型配置
nodes:
  port_forward_enabled: true    # 允许端口转发节点注册
  public_node_enabled: true     # 允许公网节点
  nat_detection_enabled: true    # 启用NAT类型检测

# 中继配置
relay:
  enabled: true
  prefer_port_forward: true    # 优先使用端口转发节点作为中继

# 节点发现
discovery:
  prefer_reachable: true        # 优先发现可直接连接的节点
```

---

## MTU规划与优化

### 1. MTU问题分析

#### 1.1 WireGuard封装开销

```
┌─────────────────────────────────────────────────────────────────────┐
│                    WireGuard封装开销分析                              │
├─────────────────────────────────────────────────────────────────────┤
│                                                                      │
│   原始帧 (以太网MTU 1500):                                           │
│   ┌─────────────────────────────────────────────┐                   │
│   │ Ethernet(14) | IP(20) | TCP(20) | Data(1448) │                   │
│   └─────────────────────────────────────────────┘                   │
│                         = 1502 字节                                  │
│                                                                      │
│   WireGuard封装后:                                                  │
│   ┌────────────────────────────────────────────────────────────────┐ │
│   │ Ethernet(14) | Outer IP(20) | UDP(8) | WireGuard(32) | ... │ │
│   │                                              | Data(1448)       │ │
│   │                                              = 1522 字节         │ │
│   └────────────────────────────────────────────────────────────────┘ │
│                                                                      │
│   封装开销计算:                                                      │
│   ┌────────────────────────────────────────────┐                     │
│   │ 以太网头部      14 字节                      │                     │
│   │ 外层IP头部      20 字节                      │                     │
│   │ UDP头部          8 字节                      │                     │
│   │ WireGuard头    32 字节 (加密头)               │                     │
│   │ ─────────────────────────────────────────    │                     │
│   │ 总计额外开销    74 字节                       │                     │
│   └────────────────────────────────────────────┘                     │
│                                                                      │
│   建议最大内部MTU = 1500 - 74 = 1426 字节                            │
│                                                                      │
└─────────────────────────────────────────────────────────────────────┘
```

#### 1.2 跨网络环境的MTU挑战

| 场景 | 典型MTU | 问题 |
|------|---------|------|
| **标准以太网** | 1500 | 标准配置即可 |
| **VPN隧道** | 1400-1500 | WireGuard开销+隧道开销 |
| **城域网/广域网** | 1400-1500 | 可能有更严格限制 |
| **PPPoE** | 1492 | DSL常见 |
| **VPN over VPN** | 1400左右 | 双重封装问题 |
| **移动网络** | 1408-1500 | LTE/5G各有不同 |

#### 1.3 分片丢包问题

```
┌─────────────────────────────────────────────────────────────────────┐
│                         分片丢包场景                                  │
├─────────────────────────────────────────────────────────────────────┤
│                                                                      │
│   发送端                                                            │
│   ┌──────────────┐                                                  │
│   │ 发送1500字节  │ ──────────────────────────────────►             │
│   └──────────────┘                                                  │
│                                                                      │
│   中间链路                                                          │
│   ┌──────────────┐                                                  │
│   │ MTU=1400    │ ──► 大包被分片 ──► 分片1 | 分片2 |              │
│   └──────────────┘                                                  │
│                                                                      │
│   问题:                                                             │
│   1. 分片重组失败率高 (约10%的丢包率)                                │
│   2. 中间防火墙可能丢弃分片                                           │
│   3. NAT设备处理分片效率低                                           │
│   4. 加密隧道中的分片重组风险                                         │
│                                                                      │
└─────────────────────────────────────────────────────────────────────┘
```

### 2. MTU解决方案

#### 2.1 静态MTU配置

```go
// mtu_config.go

// NetworkType 网络类型枚举
type NetworkType string

const (
	NetworkTypeStandardEthernet NetworkType = "standard" // 1500
	NetworkTypeVPNTunnel        NetworkType = "vpn"      // 1426
	NetworkTypePPPOE            NetworkType = "pppoe"    // 1492
	NetworkTypeMobileLTE        NetworkType = "lte"      // 1408
	NetworkTypeMobile5G         NetworkType = "5g"       // 1440
	NetworkTypeCustom           NetworkType = "custom"   // 自定义
)

// MTUConfig MTU配置
type MTUConfig struct {
	NetworkType       NetworkType `json:"network_type"`
	BaseMTU           int         `json:"base_mtu"`
	WireGuardOverhead int         `json:"wireguard_overhead"` // UDP(8) + WireGuard(32) + IP(20) + Ethernet(14) + 加密开销(6)
	SafeMTU           int         `json:"safe_mtu"`
	RecommendedMTU    int         `json:"recommended_mtu"`
}

// NewMTUConfig 创建MTU配置
func NewMTUConfig(networkType NetworkType, baseMTU int) *MTUConfig {
	m := &MTUConfig{
		NetworkType:       networkType,
		BaseMTU:           baseMTU,
		WireGuardOverhead: 80,
	}
	m.SafeMTU = m.BaseMTU - m.WireGuardOverhead
	m.RecommendedMTU = m.SafeMTU - 8 // 额外安全边距
	return m
}

// GetDefault 获取默认MTU配置
func GetDefault(networkType NetworkType) *MTUConfig {
	configs := map[NetworkType]int{
		NetworkTypeStandardEthernet: 1500,
		NetworkTypeVPNTunnel:         1426,
		NetworkTypePPPOE:             1492,
		NetworkTypeMobileLTE:        1408,
		NetworkTypeMobile5G:         1440,
	}
	if networkType == "" {
		networkType = NetworkTypeStandardEthernet
	}
	baseMTU := configs[networkType]
	if baseMTU == 0 {
		baseMTU = 1500
	}
	return NewMTUConfig(networkType, baseMTU)
}

// MTUEntry MTU表条目
type MTUEntry struct {
	MTU         int
	WireGuardMTU int
	DataMTU     int
	Description string
}

// MTUTable MTU查找表
var MTUTable = map[string]MTUEntry{
	"standard": {
		MTU:         1500,
		WireGuardMTU: 1426,
		DataMTU:     1418,
		Description: "标准以太网",
	},
	"vpn": {
		MTU:         1426,
		WireGuardMTU: 1346,
		DataMTU:     1338,
		Description: "VPN隧道环境",
	},
	"pppoe": {
		MTU:         1492,
		WireGuardMTU: 1412,
		DataMTU:     1404,
		Description: "PPPoE (ADSL)",
	},
	"lte": {
		MTU:         1408,
		WireGuardMTU: 1328,
		DataMTU:     1320,
		Description: "4G LTE",
	},
	"5g": {
		MTU:         1440,
		WireGuardMTU: 1360,
		DataMTU:     1352,
		Description: "5G网络",
	},
}
```

#### 2.2 路径MTU发现 (PMTUD)

```go
// pmtud.go

import (
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// PMTUDResult PMTUD检测结果
type PMTUDResult struct {
	Success     bool
	PathMTU     int
	Unreachable bool
	ErrorMsg    string
}

// PathMTUDiscovery 路径MTU发现
//
// 通过发送DF(Don't Fragment)标志位的探测包,
// 自动发现到目标主机的最大路径MTU
type PathMTUDiscovery struct {
	Timeout    time.Duration
	MaxRetries int
}

// NewPathMTUDiscovery 创建路径MTU发现器
func NewPathMTUDiscovery() *PathMTUDiscovery {
	return &PathMTUDiscovery{
		Timeout:    2 * time.Second,
		MaxRetries: 3,
	}
}

// Discover 执行路径MTU发现
func (p *PathMTUDiscovery) Discover(targetHost string, maxMTU int) *PMTUDResult {
	// 二分查找最优MTU
	low := 576  // IPv4最小保证MTU
	high := maxMTU
	if high > 65535 {
		high = 65535
	}

	for low < high {
		mid := (low + high + 1) / 2
		if p.probe(targetHost, mid) {
			low = mid
		} else {
			high = mid - 1
		}
	}

	return &PMTUDResult{
		Success:     true,
		PathMTU:     low,
		Unreachable: false,
		ErrorMsg:    "",
	}
}

// probe 探测指定MTU是否可达
//
// 使用ping命令发送指定大小的包(DF=1)
func (p *PathMTUDiscovery) probe(host string, mtu int) bool {
	// ping payload = mtu - IP头(20) - ICMP头(8)
	payloadSize := mtu - 28
	if payloadSize < 0 {
		payloadSize = 0
	}

	cmd := exec.Command(
		"ping", "-c", "1", "-W", strconv.Itoa(int(p.Timeout.Seconds())),
		"-M", "do", "-s", strconv.Itoa(payloadSize),
		host,
	)
	err := cmd.Run()
	return err == nil
}

// AutoDiscoverMTU 自动MTU发现
//
// Args:
//   targets: 目标主机列表 (协调服务器和其他节点)
//
// Returns:
//   map[string]map[string]interface{}: MTU发现结果
func AutoDiscoverMTU(targets []string) map[string]map[string]interface{} {
	results := make(map[string]map[string]interface{})

	if len(targets) == 0 {
		targets = []string{"your-server.com"}
	}

	for _, target := range targets {
		pmtud := NewPathMTUDiscovery()
		result := pmtud.Discover(target)

		wireguardMTU := 1426
		dataMTU := 1338
		if result.Success {
			wireguardMTU = result.PathMTU - 80
			dataMTU = result.PathMTU - 88
		}

		results[target] = map[string]interface{}{
			"reachable":      result.Success,
			"path_mtu":       result.PathMTU,
			"wireguard_mtu": wireguardMTU,
			"data_mtu":      dataMTU,
		}
	}

	return results
}
```

#### 2.3 WireGuard MTU配置

```go
// wireguard_mtu.go

import (
	"os/exec"
	"strconv"
	"strings"
)

// WireGuardMTUManager WireGuard MTU管理器
type WireGuardMTUManager struct {
	Interface string
}

// RecommendedMTU 不同网络环境下的推荐MTU
var RecommendedMTU = map[string]int{
	"default":      1426, // 默认: 1500 - 74
	"conservative": 1380, // 保守: 避免分片
	"aggressive":   1500, // 激进: 假设路径支持
	"mobile_lte":   1408, // 4G LTE
	"mobile_5g":    1440, // 5G
	"pppoe":        1492, // ADSL
}

// NewWireGuardMTUManager 创建WireGuard MTU管理器
func NewWireGuardMTUManager(interfaceName string) *WireGuardMTUManager {
	if interfaceName == "" {
		interfaceName = "wg0"
	}
	return &WireGuardMTUManager{Interface: interfaceName}
}

// GetCurrentMTU 获取当前接口MTU
func (m *WireGuardMTUManager) GetCurrentMTU() int {
	cmd := exec.Command("ip", "link", "show", m.Interface)
	output, err := cmd.Output()
	if err != nil {
		return 1500 // 默认值
	}

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "mtu") {
			parts := strings.Split(line, " ")
			for i, part := range parts {
				if part == "mtu" && i+1 < len(parts) {
					mtu, err := strconv.Atoi(parts[i+1])
					if err == nil {
						return mtu
					}
				}
			}
		}
	}
	return 1500
}

// SetMTU 设置WireGuard接口MTU
func (m *WireGuardMTUManager) SetMTU(mtu int) bool {
	cmd := exec.Command("ip", "link", "set", m.Interface, "mtu", strconv.Itoa(mtu))
	err := cmd.Run()
	return err == nil
}

// CalculateOptimalMTU 计算最优MTU
//
// MTU = 基础MTU - WireGuard开销(74字节) - 安全边距(8字节)
func (m *WireGuardMTUManager) CalculateOptimalMTU(networkType string) int {
	baseMTU := RecommendedMTU[networkType]
	if baseMTU == 0 {
		baseMTU = RecommendedMTU["default"]
	}
	return baseMTU - 8 // 额外安全边距
}

// GenerateWGConfigMTUSection 生成WireGuard配置的MTU部分
func (m *WireGuardMTUManager) GenerateWGConfigMTUSection(mtu int) string {
	if mtu == 0 {
		mtu = m.CalculateOptimalMTU("default")
	}
	return "MTU = " + strconv.Itoa(mtu) + "\n"
}
```

#### 2.4 客户端自动MTU配置

```go
// mtu_auto_config.go

// MTUAutoConfig MTU自动配置管理器
type MTUAutoConfig struct {
	CoordinatorURL string
	PMTUD          *PathMTUDiscovery
	WGMTU          *WireGuardMTUManager
}

// NewMTUAutoConfig 创建MTU自动配置管理器
func NewMTUAutoConfig(coordinatorURL string) *MTUAutoConfig {
	return &MTUAutoConfig{
		CoordinatorURL: coordinatorURL,
		PMTUD:          NewPathMTUDiscovery(),
		WGMTU:          NewWireGuardMTUManager(""),
	}
}

// ConfigResult MTU配置结果
type ConfigResult struct {
	Mode        string `json:"mode"`
	CurrentMTU  int    `json:"current_mtu"`
	AppliedMTU  int    `json:"applied_mtu"`
	Source      string `json:"source"`
}

// AutoConfigure 自动配置MTU
//
// Args:
//   mode: 配置模式
//       - "auto": 自动MTU发现
//       - "conservative": 保守配置
//       - "standard": 标准配置
//       - "manual": 手动指定
func (m *MTUAutoConfig) AutoConfigure(mode string) *ConfigResult {
	result := &ConfigResult{
		Mode:       mode,
		CurrentMTU: m.WGMTU.GetCurrentMTU(),
		AppliedMTU: 0,
		Source:     "",
	}

	switch mode {
	case "auto":
		// 尝试自动发现
		results := m.PMTUD.AutoDiscoverMTU([]string{m.CoordinatorURL})
		for _, r := range results {
			if reachable, ok := r["reachable"].(bool); ok && reachable {
				if wireguardMTU, ok := r["wireguard_mtu"].(int); ok {
					result.AppliedMTU = wireguardMTU
					result.Source = "pmtud"
				}
			}
		}
		if result.AppliedMTU == 0 {
			// PMTUD失败，使用保守配置
			result.AppliedMTU = m.WGMTU.CalculateOptimalMTU("conservative")
			result.Source = "conservative_default"
		}

	case "conservative":
		result.AppliedMTU = m.WGMTU.CalculateOptimalMTU("conservative")
		result.Source = "conservative"

	case "standard":
		result.AppliedMTU = m.WGMTU.CalculateOptimalMTU("default")
		result.Source = "standard"
	}

	// 应用MTU配置
	if result.AppliedMTU > 0 {
		m.WGMTU.SetMTU(result.AppliedMTU)
	}

	return result
}

// Diagnosis MTU诊断结果
type Diagnosis struct {
	CurrentMTU        int      `json:"current_mtu"`
	InterfaceStatus   string   `json:"interface_status"`
	PMTUDStatus       string   `json:"pmtud_status"`
	PathMTU           int      `json:"path_mtu,omitempty"`
	Recommendations   []string `json:"recommendations"`
	Error             string   `json:"error,omitempty"`
}

// DiagnoseMTUIssues 诊断MTU相关问题
func (m *MTUAutoConfig) DiagnoseMTUIssues() *Diagnosis {
	diagnosis := &Diagnosis{
		CurrentMTU:      m.WGMTU.GetCurrentMTU(),
		InterfaceStatus: "unknown",
		PMTUDStatus:     "unknown",
		Recommendations: []string{},
	}

	// 检查接口状态
	if diagnosis.CurrentMTU > 1500 {
		diagnosis.InterfaceStatus = "warning"
		diagnosis.Recommendations = append(diagnosis.Recommendations,
			"MTU "+strconv.Itoa(diagnosis.CurrentMTU)+" > 1500, 可能超出某些网络路径限制")
	} else if diagnosis.CurrentMTU < 1400 {
		diagnosis.InterfaceStatus = "low"
		diagnosis.Recommendations = append(diagnosis.Recommendations,
			"MTU "+strconv.Itoa(diagnosis.CurrentMTU)+" 偏低, 可能影响大包传输效率")
	} else {
		diagnosis.InterfaceStatus = "ok"
	}

	// 测试MTU可达性
	result := m.PMTUD.Discover(m.CoordinatorURL, 1500)
	if result.Success {
		diagnosis.PMTUDStatus = "ok"
		diagnosis.PathMTU = result.PathMTU
		if diagnosis.CurrentMTU > result.PathMTU {
			diagnosis.Recommendations = append(diagnosis.Recommendations,
				"建议将MTU调整为 "+strconv.Itoa(result.PathMTU-80)+" 以避免分片")
		}
	} else {
		diagnosis.PMTUDStatus = "failed"
		diagnosis.Recommendations = append(diagnosis.Recommendations,
			"PMTUD失败, 建议使用保守MTU (1380)")
	}

	return diagnosis
}
```

### 3. MTU配置管理

#### 3.1 配置文件

```yaml
# /etc/sd-han/mtu.yaml

# MTU配置
mtu:
  # 配置模式: auto/conservative/standard/manual
  mode: "auto"

  # 手动指定MTU (当mode=manual时生效)
  manual_mtu: 1426

  # 网络类型 (当mode=standard时使用)
  network_type: "vpn"

  # WireGuard开销
  wireguard_overhead: 80

  # 安全边距
  safety_margin: 8

  # 探测目标
  probe_targets:
    - "your-coordinator.com"
    - "peer1.example.com"
    - "peer2.example.com"
```

#### 3.2 MTU测试工具

```bash
#!/bin/bash
# mtu_test.sh - MTU测试工具

# 测试到协调服务器的路径MTU
test_path_mtu() {
    local target=$1
    echo "Testing MTU to $target..."

    # 测试不同MTU值
    for mtu in 1500 1492 1472 1452 1426 1400 1380 1350 1320; do
        ping -c 1 -W 2 -M do -s $((mtu - 28)) $target > /dev/null 2>&1
        if [ $? -eq 0 ]; then
            echo "✓ MTU $mtu reachable"
            echo "Recommended WireGuard MTU: $((mtu - 80))"
            return 0
        else
            echo "✗ MTU $mtu failed"
        fi
    done
    echo "Could not find valid MTU"
    return 1
}

# 测试当前配置
test_current_mtu() {
    local current=$(ip link show wg0 | grep -oP 'mtu \K[0-9]+')
    echo "Current WireGuard MTU: $current"
    echo "Effective data MTU: $((current - 80))"

    # 测试大包传输
    local test_size=$((current - 80))
    ping -c 3 -W 2 -M do -s $((test_size - 28)) your-coordinator.com > /dev/null 2>&1
    if [ $? -eq 0 ]; then
        echo "✓ Large packet test passed (${test_size} bytes)"
    else
        echo "✗ Large packet test failed - consider reducing MTU"
    fi
}

# 建议配置
suggest_mtu() {
    echo "MTU Configuration Suggestions:"
    echo "================================"
    echo "Network Type          Base MTU  WireGuard MTU"
    echo "Standard Ethernet     1500      1426"
    echo "VPN Tunnel           1426      1346"
    echo "PPPoE (ADSL)         1492      1412"
    echo "4G LTE               1408      1328"
    echo "5G                   1440      1360"
    echo "Conservative         1380      1300"
}
```

### 4. MTU监控与告警

```go
// mtu_monitor.go

import (
	"os/exec"
	"strings"
)

// MTUMonitor MTU监控器
type MTUMonitor struct {
	WGInterface    string
	AlertThreshold int // 连续失败次数
}

// PacketStats 丢包统计
type PacketStats struct {
	SendErrors    int64 `json:"send_errors"`
	ReceiveErrors int64 `json:"receive_errors"`
	SendBytes     int64 `json:"send_bytes"`
	ReceiveBytes  int64 `json:"receive_bytes"`
}

// MonitorStatus 监控状态
type MonitorStatus struct {
	Status       string      `json:"status"`
	MTUWarnings  int         `json:"mtu_warnings"`
	Stats        PacketStats `json:"stats"`
}

// NewMTUMonitor 创建MTU监控器
func NewMTUMonitor(interfaceName string) *MTUMonitor {
	if interfaceName == "" {
		interfaceName = "wg0"
	}
	return &MTUMonitor{
		WGInterface:    interfaceName,
		AlertThreshold: 5,
	}
}

// MonitorPacketLoss 监控因MTU导致的丢包
func (m *MTUMonitor) MonitorPacketLoss() *MonitorStatus {
	// 检查WireGuard统计
	cmd := exec.Command("wg", "show", m.WGInterface, "transfer")
	output, _ := cmd.Output()

	stats := PacketStats{
		SendErrors:    0,
		ReceiveErrors: 0,
		SendBytes:     0,
		ReceiveBytes:  0,
	}

	// 解析统计信息
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "\t") {
			parts := strings.Split(line, "\t")
			if len(parts) >= 3 {
				var sendBytes, receiveBytes int64
				fmt.Sscanf(parts[1], "%d", &receiveBytes)
				fmt.Sscanf(parts[2], "%d", &sendBytes)
				stats.ReceiveBytes += receiveBytes
				stats.SendBytes += sendBytes
			}
		}
	}

	// 检查内核日志中的MTU警告
	dmesgCmd := exec.Command("sh", "-c", "dmesg | grep -i mtu")
	dmesgOutput, _ := dmesgCmd.Output()
	mtuWarnings := len(strings.Split(string(dmesgOutput), "\n"))

	status := "ok"
	if mtuWarnings > 0 {
		status = "warning"
	}

	return &MonitorStatus{
		Status:      status,
		MTUWarnings: mtuWarnings,
		Stats:       stats,
	}
}

// ShouldAlert 判断是否需要告警
func (m *MTUMonitor) ShouldAlert() bool {
	status := m.MonitorPacketLoss()
	return status.Status == "warning" || status.MTUWarnings > m.AlertThreshold
}
```

### 5. MTU最佳实践

```yaml
# MTU配置最佳实践

# 场景1: 纯家庭网络 (推荐)
mtu:
  mode: "auto"  # 自动检测，通常得到1426

# 场景2: 跨运营商/跨省
mtu:
  mode: "conservative"
  manual_mtu: 1380  # 保守配置

# 场景3: 企业专线
mtu:
  mode: "standard"
  network_type: "vpn"

# 场景4: 移动办公 (4G/5G)
mtu:
  mode: "manual"
  manual_mtu: 1350  # 保守但高效
```

---

## 详细设计

### 1. 协调服务器 (Coordinator Server)

#### 功能定义

协调服务器运行在阿里云主机上，负责：
1. 节点注册与发现
2. 密钥分发
3. 心跳检测
4. NAT类型探测（可选）

#### 消息协议

```json
// 注册消息 (Client -> Server)
{
  "type": "register",
  "node_id": "pc-a",
  "public_key": "base64_encoded_public_key",
  "listen_port": 51820,
  "alias_ip": "10.10.170.1",
  "region": "beijing"
}

// 发现响应 (Server -> Client)
{
  "type": "peer_list",
  "peers": [
    {
      "node_id": "pc-b",
      "public_key": "...",
      "alias_ip": "10.10.170.2",
      "nat_type": "full_cone",
      "reachable": true,
      "last_seen": 1700000000
    },
    {
      "node_id": "pc-c",
      "public_key": "...",
      "alias_ip": "10.10.170.3",
      "nat_type": "full_cone",
      "reachable": true,
      "last_seen": 1700000000
    }
  ]
}

// 心跳消息
{
  "type": "heartbeat",
  "node_id": "pc-a"
}
```

#### 服务器实现 (Python/FastAPI)

```python
# coordinator/server.py
from fastapi import FastAPI, WebSocket
from pydantic import BaseModel
from typing import Dict, Set
import asyncio

app = FastAPI()

# 节点状态存储
nodes: Dict[str, dict] = {}
websockets: Dict[str, WebSocket] = {}

@app.post("/register")
async def register_node(node: NodeRegister):
    nodes[node.node_id] = {
        "public_key": node.public_key,
        "alias_ip": node.alias_ip,
        "listen_port": node.listen_port,
        "region": node.region,
        "nat_type": "full_cone",  # 假设都是FULL CONE
        "last_seen": time.time()
    }
    # 通知其他节点有新节点加入
    await broadcast_peer_update()
    return {"status": "ok", "node_id": node.node_id}

@app.get("/peers/{node_id}")
async def get_peer_list(node_id: str):
    return {
        "peers": [
            {k: v for k, v in n.items() if k != "websocket"}
            for nid, n in nodes.items() if nid != node_id
        ]
    }

@app.websocket("/ws/{node_id}")
async def websocket_endpoint(websocket: WebSocket, node_id: str):
    await websocket.accept()
    websockets[node_id] = websocket
    try:
        while True:
            data = await websocket.receive_text()
            if data == "heartbeat":
                if node_id in nodes:
                    nodes[node_id]["last_seen"] = time.time()
    except:
        del websockets[node_id]

async def broadcast_peer_update():
    """广播节点列表更新"""
    peer_list = [
        {k: v for k, v in n.items() if k != "websocket"}
        for n in nodes.values()
    ]
    for ws in websockets.values():
        await ws.send_json({"type": "peer_list", "peers": peer_list})
```

### 2. NAT穿透模块 (NAT Traversal)

#### 按需穿透策略

为优化资源使用和减少不必要的网络流量，采用按需穿透策略：

##### 触发条件

| 条件 | 说明 |
|------|------|
| 节点数 ≤ 3 | 启动时自动穿透所有对等节点 |
| 节点数 > 3 | 仅在有流量需求时触发穿透 |
| 手动触发 | 用户执行 `sd-han-cli connect <ip>` |
| 首次访问 | iptables拦截到目标IP的流量 |

##### 状态缓存

```python
# 穿透状态缓存
CONNECTION_CACHE = {
    "10.10.170.2": {
        "status": "p2p|relay|cloud|failed",
        "last_success": 1700000000,      # 最后成功时间
        "last_attempt": 1700000100,      # 最后尝试时间
        "retry_count": 0,                 # 重试次数
        "ttl": 1800,                     # 缓存有效期(30分钟)
    }
}
```

##### 穿透决策流程

```
流量到达 10.10.170.2 ?
       │
       ▼
检查缓存是否存在? ─── 是 ──> 检查是否有效? ─── 是 ──> 直接通信
       │                              │
       否                              否
       │                              │
       ▼                              ▼
节点数 ≤ 3 ?                     强制重新穿透
   │   │
  是   否
   │   │
   ▼   ▼
立即穿透                    用户请求/首次访问
       │
       ▼
协调服务器获取对端信息
       │
       ▼
执行UDP打洞
       │
       ▼
成功? ── 是 ──> 标记为p2p, 更新缓存
   │
   否
   │
   ▼
检查是否有Relay节点 ─── 有 ──> 使用中继
   │
   否
   │
   ▼
云端转发
```

#### 原理

对于FULL CONE NAT，UDP打洞是最简单有效的方法：
1. 节点A向协调服务器发送注册，服务器记录其公网IP:Port
2. 节点A告知协调服务器想连接节点B
3. 协调服务器将节点B的公网IP:Port告知节点A
4. 节点A向节点B的公网IP:Port发送UDP包（打洞）
5. 节点B收到后也向节点A的公网IP:Port发送UDP包
6. 双向通信建立

#### Hole Punching实现

```go
// internal/nat/puncher.go
package nat

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"os/exec"
	"time"
)

// HolePuncher UDP打洞器
type HolePuncher struct {
	conn        *net.UDPConn
	interval    time.Duration
	count       int
	keepalive   time.Duration
}

// NewHolePuncher 创建打洞器
func NewHolePuncher() (*HolePuncher, error) {
	conn, err := net.DialUDP("udp", nil, &net.UDPAddr{Port: 51820})
	if err != nil {
		return nil, fmt.Errorf("创建UDP连接失败: %v", err)
	}

	return &HolePuncher{
		conn:      conn,
		interval:  1 * time.Second,
		count:     10,
		keepalive: 20 * time.Second,
	}, nil
}

// Close 关闭连接
func (p *HolePuncher) Close() error {
	return p.conn.Close()
}

// Punch 执行UDP打洞
func (p *HolePuncher) Punch(targetIP string, targetPort int) error {
	targetAddr := &net.UDPAddr{
		IP:   net.ParseIP(targetIP),
		Port: targetPort,
	}

	// 构建打洞包
	timestamp := time.Now().Unix()
	packet := fmt.Sprintf("SD-HAN-HANDSHAKE-%d", timestamp)

	for i := 0; i < p.count; i++ {
		n, err := p.conn.WriteToUDP([]byte(packet), targetAddr)
		if err != nil {
			fmt.Printf("打洞包发送失败: %v\n", err)
			continue
		}
		fmt.Printf("打洞尝试 %d 到 %s:%d (发送 %d 字节)\n", i+1, targetIP, targetPort, n)
		time.Sleep(p.interval)
	}

	return nil
}

// ConfigureWireGuardPeer 配置WireGuard对等节点
func (p *HolePuncher) ConfigureWireGuardPeer(publicKey, endpoint string, allowedIP string) error {
	cmd := exec.Command("wg", "set", "wg0", "peer", publicKey,
		"endpoint", endpoint,
		"allowed-ips", allowedIP,
		"persistent-keepalive", "20")

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("配置WireGuard失败: %v, 输出: %s", err, output)
	}

	fmt.Printf("WireGuard隧道已建立: %s\n", endpoint)
	return nil
}

// StartKeepalive 启动保活机制
func (p *HolePuncher) StartKeepalive(targetIP string, targetPort int) {
	ticker := time.NewTicker(p.keepalive)
	defer ticker.Stop()

	packet := []byte("SD-HAN-KEEPALIVE")
	addr := &net.UDPAddr{
		IP:   net.ParseIP(targetIP),
		Port: targetPort,
	}

	for range ticker.C {
		_, err := p.conn.WriteToUDP(packet, addr)
		if err == nil {
			fmt.Printf("保活包已发送至 %s:%d\n", targetIP, targetPort)
		}
	}
}

// PeerInfo 对等节点信息
type PeerInfo struct {
	NodeID      string
	PublicIP    string
	PublicPort  int
	PrivateIP   string
	PrivatePort int
	LastSeen    time.Time
}

// ConnectionState 连接状态
type ConnectionState struct {
	Sockfd       int
	TargetAddr   *net.UDPAddr
	IsConnected  bool
}

// PeerManager 对等节点管理器
type PeerManager struct {
	peers       map[string]*PeerInfo
	connections map[string]*ConnectionState
}

// NewPeerManager 创建节点管理器
func NewPeerManager() *PeerManager {
	return &PeerManager{
		peers:       make(map[string]*PeerInfo),
		connections: make(map[string]*ConnectionState),
	}
}

// AddPeer 添加节点
func (m *PeerManager) AddPeer(peer *PeerInfo) {
	m.peers[peer.NodeID] = peer
}

// GetPeer 获取节点信息
func (m *PeerManager) GetPeer(nodeID string) (*PeerInfo, bool) {
	peer, ok := m.peers[nodeID]
	return peer, ok
}

// GetAllPeers 获取所有节点
func (m *PeerManager) GetAllPeers() []*PeerInfo {
	peers := make([]*PeerInfo, 0, len(m.peers))
	for _, p := range m.peers {
		peers = append(peers, p)
	}
	return peers
}

// RemovePeer 移除节点
func (m *PeerManager) RemovePeer(nodeID string) {
	delete(m.peers, nodeID)
}
```

### 3. 路由管理模块 (Route Manager)

#### 路由策略

```
路由优先级:
1. 直连路由 (P2P成功)    -> 目标节点在直连列表中
2. 中继路由 (Relay)      -> 通过已穿透成功的其他节点转发
3. 云端转发 (Cloud Relay) -> 通过阿里云主机转发
```

#### 路由表结构

```
# iptables路由表
table inet filter {
    chain forward {
        # 直连流量 - 最高优先级
        ip daddr 10.10.170.0/24 counter accept

        # 中继流量
        ip daddr 10.10.170.0/24 counter jump sdlan_relay

        # 默认DROP
        counter drop
    }
}

# mangle表 - 流量标记
table inet mangle {
    chain prerouting {
        ip daddr 10.10.170.0/24 counter mark set 0x1
    }
}
```

#### 路由决策实现

```go
// internal/route/route.go
package route

import (
	"fmt"
	"net/netip"
	"os/exec"
	"sync"

	"github.com/vishvananda/netlink"
)

// PeerStatus 对等节点状态
type PeerStatus string

const (
	PeerDirect PeerStatus = "direct"  // 直连
	PeerRelay PeerStatus = "relay"    // 中继
	PeerOffline PeerStatus = "offline" // 离线
)

// PeerInfo 对等节点信息
type PeerInfo struct {
	NodeID   string
	AliasIP  string
	PublicIP string
	Status   PeerStatus
	Via      string // 中继节点ID
}

// RouteManager 路由管理器
type RouteManager struct {
	nodeID       string
	wgInterface  string
	subnet       string
	peers        map[string]*PeerInfo
	directPeers  map[string]bool
	relayPeers   map[string]bool
	mu           sync.RWMutex
}

// NewRouteManager 创建路由管理器
func NewRouteManager(nodeID, wgInterface, subnet string) *RouteManager {
	return &RouteManager{
		nodeID:      nodeID,
		wgInterface: wgInterface,
		subnet:      subnet,
		peers:       make(map[string]*PeerInfo),
		directPeers: make(map[string]bool),
		relayPeers:  make(map[string]bool),
	}
}

// UpdatePeerStatus 更新节点状态
func (m *RouteManager) UpdatePeerStatus(peerID string, status PeerStatus, info *PeerInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()

	switch status {
	case PeerDirect:
		m.directPeers[peerID] = true
		delete(m.relayPeers, peerID)
	case PeerRelay:
		m.relayPeers[peerID] = true
		delete(m.directPeers, peerID)
	case PeerOffline:
		delete(m.directPeers, peerID)
		delete(m.relayPeers, peerID)
	}

	if info != nil {
		m.peers[peerID] = info
	}
}

// ConfigureRoutes 配置路由表
func (m *RouteManager) ConfigureRoutes() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 清除旧路由
	_ = exec.Command("ip", "route", "del", m.subnet).Run()

	// 添加本地WireGuard接口路由
	if err := exec.Command("ip", "route", "add", m.subnet, "dev", m.wgInterface).Run(); err != nil {
		return fmt.Errorf("添加路由失败: %v", err)
	}

	// 为每个直连peer添加特定路由
	for peerID := range m.directPeers {
		peerInfo := m.peers[peerID]
		if peerInfo != nil && peerInfo.Via != "" {
			_ = exec.Command("ip", "route", "add", peerInfo.AliasIP, "via", peerInfo.Via).Run()
		}
	}

	fmt.Printf("路由已配置: 直连=%d, 中继=%d\n", len(m.directPeers), len(m.relayPeers))
	return nil
}

// ConfigureIPTables 配置防火墙规则
func (m *RouteManager) ConfigureIPTables() error {
	rules := [][]string{
		{"iptables", "-A", "FORWARD", "-s", m.subnet, "-j", "ACCEPT"},
		{"iptables", "-A", "FORWARD", "-d", m.subnet, "-j", "ACCEPT"},
		{"iptables", "-A", "INPUT", "-p", "udp", "--dport", "51820", "-j", "ACCEPT"},
		{"iptables", "-A", "INPUT", "-i", m.wgInterface, "-j", "ACCEPT"},
		{"iptables", "-A", "FORWARD", "-i", m.wgInterface, "-j", "ACCEPT"},
	}

	for _, rule := range rules {
		_ = exec.Command(rule[0], rule[1:]...).Run()
	}

	return nil
}

// AddRelayRoute 添加中继路由
func (m *RouteManager) AddRelayRoute(peerID, relayVia string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	peerInfo := m.peers[peerID]
	relayInfo := m.peers[relayVia]

	if peerInfo != nil && relayInfo != nil {
		cmd := exec.Command("ip", "route", "add", peerInfo.AliasIP,
			"via", relayInfo.AliasIP, "dev", m.wgInterface)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("添加中继路由失败: %v", err)
		}
		fmt.Printf("中继路由已添加: %s via %s\n", peerID, relayVia)
	}

	return nil
}

// GetPeerInfo 获取节点信息
func (m *RouteManager) GetPeerInfo(peerID string) (*PeerInfo, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	peer, ok := m.peers[peerID]
	return peer, ok
}

// GetAllPeers 获取所有节点
func (m *RouteManager) GetAllPeers() []*PeerInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	peers := make([]*PeerInfo, 0, len(m.peers))
	for _, p := range m.peers {
		peers = append(peers, p)
	}
	return peers
}

// GetSubnet 获取子网
func (m *RouteManager) GetSubnet() string {
	return m.subnet
}
```

### 3.5 C类网络限制 (253节点)

为简化管理和降低复杂度，采用标准的C类网络设计：

#### IP地址规划

```
网络地址:    10.10.170.0/24
可用地址:    10.10.170.1 ~ 10.10.170.254
广播地址:    10.10.170.255
可用节点:    253 个

地址分配:
├── 10.10.170.1      # 节点1 (北京)
├── 10.10.170.2      # 节点2 (上海)
├── 10.10.170.3      # 节点3 (广州)
├── ...
└── 10.10.170.254    # 节点254 (最大)

保留地址:
├── 10.10.170.0      # 网络地址 (不可用)
├── 10.10.170.255    # 广播地址 (不可用)
└── 10.10.170.254    # 协调服务器保留
```

#### 可变CIDR支持

IPManager支持通过配置掩码来调整支持的节点数量：

| CIDR | 可用地址 | 节点数 | 适用场景 |
|------|----------|--------|----------|
| /24 | 10.10.170.1~254 | 253 | 小规模部署 (默认) |
| /23 | 10.10.0.1~254 | 509 | 中等规模 |
| /22 | 10.10.0.1~10.10.3.254 | 1013 | 较大规模 |
| /16 | 10.10.0.1~10.10.255.254 | 65533 | 大规模部署 |

**计算公式**：
```
可用节点数 = 2^(32 - CIDR) - 2 (减去网络地址和广播地址)
```

#### IP地址管理

```go
// internal/ipam/client.go
package ipam

import (
	"fmt"
	"net/netip"
	"slices"
	"sync"
)

// Config IPAM配置
type Config struct {
	Subnet        string   // 子网CIDR
	CoordinatorIP string   // 协调服务器IP
	ReservedIPs   []string // 额外保留的IP列表
}

// SubnetInfo 子网信息
type SubnetInfo struct {
	Subnet         string `json:"subnet"`
	CIDR           int    `json:"cidr"`
	NetworkAddress string `json:"network_address"`
	BroadcastAddr  string `json:"broadcast_address"`
	FirstNodeIP   string `json:"first_node_ip"`
	LastNodeIP    string `json:"last_node_ip"`
	TotalAddrs    int    `json:"total_addresses"`
	MaxNodes      int    `json:"max_nodes"`
	CoordinatorIP string `json:"coordinator_ip,omitempty"`
}

// IPManager IP地址管理器
type IPManager struct {
	mu      sync.RWMutex
	config  Config
	network netip.Prefix

	// 已分配IP: {node_id: ip}
	allocatedIPs map[string]string
	// IP反向映射: {ip: node_id}
	ipToNode map[string]string
	// 保留IP集合
	reserved map[string]bool

	firstIP netip.Addr
	lastIP  netip.Addr
}

// NewIPManager 创建IP管理器
func NewIPManager(config Config) (*IPManager, error) {
	prefix, err := netip.ParsePrefix(config.Subnet)
	if err != nil {
		return nil, fmt.Errorf("解析子网失败: %v", err)
	}

	mgr := &IPManager{
		config:       config,
		network:      prefix,
		allocatedIPs: make(map[string]string),
		ipToNode:    make(map[string]string),
		reserved:    make(map[string]bool),
	}

	// 计算地址范围
	mgr.firstIP = netip.AddrFrom4([4]byte{
		byte(prefix.Addr()) & prefix.Mask(),
		byte(prefix.Addr() >> 8) & prefix.Mask(),
		byte(prefix.Addr() >> 16) & prefix.Mask(),
		byte(prefix.Addr() >> 24) & prefix.Mask(),
	}).Next()

	// 网络地址+1，广播地址-1
	networkAddr := prefix.Addr()
	broadcastAddr := netip.AddrFrom4([4]byte{
		byte(networkAddr) | ^byte(prefix.Mask()),
		byte(networkAddr>>8) | ^byte(prefix.Mask()>>8),
		byte(networkAddr>>16) | ^byte(prefix.Mask()>>16),
		byte(networkAddr>>24) | ^byte(prefix.Mask()>>24),
	})

	mgr.firstIP = networkAddr.Next()
	mgr.lastIP = broadcastAddr Prev()

	// 添加保留IP
	for _, ip := range config.ReservedIPs {
		mgr.reserved[ip] = true
	}

	// 添加协调服务器IP
	if config.CoordinatorIP != "" {
		mgr.reserved[config.CoordinatorIP] = true
	}

	return mgr, nil
}

// MaxNodes 最大节点数
func (m *IPManager) MaxNodes() int {
	total := int(m.lastIP.As4()[0]-m.firstIP.As4()[0]+1) * 255 * 255 // 简化计算
	// 更精确的计算
	total = int(m.lastIP.Unmap().As4()[3]) - int(m.firstIP.Unmap().As4()[3]) + 1
	return total - len(m.reserved)
}

// SubnetInfo 获取子网信息
func (m *IPManager) SubnetInfo() SubnetInfo {
	return SubnetInfo{
		Subnet:        m.network.String(),
		CIDR:           m.network.Bits(),
		NetworkAddress: m.network.Addr().String(),
		BroadcastAddr:  "",
		FirstNodeIP:   m.firstIP.String(),
		LastNodeIP:    m.lastIP.String(),
		TotalAddrs:    int(m.lastIP.Unmap().As4()[3]) - int(m.firstIP.Unmap().As4()[3]) + 1,
		MaxNodes:      m.MaxNodes(),
		CoordinatorIP: m.config.CoordinatorIP,
	}
}

// ValidateIP 验证IP地址
func (m *IPManager) ValidateIP(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}

	// 检查是否在子网范围内
	if !m.network.Contains(addr) {
		return false
	}

	// 检查是否是网络地址或广播地址
	if addr == m.network.Addr() {
		return false
	}

	// 检查是否被保留
	if m.reserved[ip] {
		return false
	}

	return true
}

// IsAllocated 检查IP是否已被分配
func (m *IPManager) IsAllocated(ip string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.ipToNode[ip] != ""
}

// GetNodeForIP 根据IP查找节点ID
func (m *IPManager) GetNodeForIP(ip string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	nodeID, ok := m.ipToNode[ip]
	return nodeID, ok
}

// GetIPForNode 根据节点ID查找IP
func (m *IPManager) GetIPForNode(nodeID string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ip, ok := m.allocatedIPs[nodeID]
	return ip, ok
}

// AssignIP 为节点分配IP
func (m *IPManager) AssignIP(nodeID, preferredIP string, autoIncrement bool) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 检查是否已有IP
	if ip, ok := m.allocatedIPs[nodeID]; ok {
		return ip, nil
	}

	// 尝试使用用户指定IP
	if preferredIP != "" && m.ValidateIP(preferredIP) {
		if _, ok := m.ipToNode[preferredIP]; !ok {
			m.allocatedIPs[nodeID] = preferredIP
			m.ipToNode[preferredIP] = nodeID
			return preferredIP, nil
		}
	}

	// 自动分配
	if autoIncrement {
		addr := m.firstIP
		for !addr.GreaterThan(m.lastIP) {
			ipStr := addr.String()
			if !m.reserved[ipStr] && m.ipToNode[ipStr] == "" {
				m.allocatedIPs[nodeID] = ipStr
				m.ipToNode[ipStr] = nodeID
				return ipStr, nil
			}
			addr = addr.Next()
		}
	}

	return "", fmt.Errorf("没有可用的IP地址 (已分配: %d, 最大: %d)", len(m.allocatedIPs), m.MaxNodes())
}

// ReleaseIP 释放节点IP
func (m *IPManager) ReleaseIP(nodeID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	if ip, ok := m.allocatedIPs[nodeID]; ok {
		delete(m.allocatedIPs, nodeID)
		delete(m.ipToNode, ip)
		return true
	}
	return false
}

// BatchAssign 批量分配IP
func (m *IPManager) BatchAssign(nodeIDs []string) map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()

	result := make(map[string]string)
	for _, nodeID := range nodeIDs {
		ip, err := m.AssignIP(nodeID, "", true)
		if err != nil {
			break
		}
		result[nodeID] = ip
	}
	return result
}

// GetAllAllocated 获取所有已分配的IP
func (m *IPManager) GetAllAllocated() map[string]string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make(map[string]string)
	for k, v := range m.allocatedIPs {
		result[k] = v
	}
	return result
}

// GetUnallocatedIPs 获取所有未分配的IP
func (m *IPManager) GetUnallocatedIPs() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var available []string
	addr := m.firstIP
	for !addr.GreaterThan(m.lastIP) {
		ipStr := addr.String()
		if !m.reserved[ipStr] && m.ipToNode[ipStr] == "" {
			available = append(available, ipStr)
		}
		addr = addr.Next()
	}
	return available
}

// CheckIPConflict 检查IP冲突
func (m *IPManager) CheckIPConflict(ip string) bool {
	if !m.ValidateIP(ip) {
		return true
	}
	return m.IsAllocated(ip)
}

// AddReservedIP 添加保留IP
func (m *IPManager) AddReservedIP(ip string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reserved[ip] = true
}

// RemoveReservedIP 移除保留IP
func (m *IPManager) RemoveReservedIP(ip string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.reserved, ip)
}

// ReservedIPs 获取保留IP列表
func (m *IPManager) ReservedIPs() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ips := make([]string, 0, len(m.reserved))
	for ip := range m.reserved {
		ips = append(ips, ip)
	}
	slices.Sort(ips)
	return ips
}
```

---

### 协调器IPAM API

协调器提供REST API和CLI用于IP地址管理：

#### REST API端点

```python
# coordinator/ipam_api.py

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel
from typing import Optional, List, Dict

app = FastAPI()

# 内存中的IPAM状态
ipam_state = {
    "subnet": "10.10.170.0/24",
    "allocated": {},           # {node_id: ip}
    "reservations": {},        # {ip: node_id} 手动预留
    "pending": []              # 待确认的分配请求
}


# ============ API Models ============

class IPAllocationRequest(BaseModel):
    node_id: str
    preferred_ip: Optional[str] = None
    coordinator_ip: Optional[str] = None  # 是否将协调器IP设为某节点


class IPAllocationResponse(BaseModel):
    success: bool
    ip: Optional[str] = None
    subnet_info: Dict
    message: str


class IPInfoResponse(BaseModel):
    ip: str
    node_id: Optional[str]
    allocated: bool
    reserved: bool
    last_seen: Optional[float]


class SubnetConfig(BaseModel):
    subnet: str  # 例如 "10.10.0.0/16"
    coordinator_ip: Optional[str] = None


# ============ API Endpoints ============

@app.post("/api/v1/ipam/allocate", response_model=IPAllocationResponse)
async def allocate_ip(request: IPAllocationRequest):
    """
    为节点分配IP地址

    请求体:
    {
        "node_id": "pc-beijing",
        "preferred_ip": "10.10.170.5"  // 可选
    }
    """
    # 检查节点是否已有IP
    if request.node_id in ipam_state["allocated"]:
        existing_ip = ipam_state["allocated"][request.node_id]
        return IPAllocationResponse(
            success=True,
            ip=existing_ip,
            subnet_info=get_subnet_info(),
            message=f"节点已有IP: {existing_ip}"
        )

    # 验证或分配IP
    ip = request.preferred_ip
    if ip:
        if not validate_ip_in_subnet(ip):
            raise HTTPException(status_code=400, detail="IP不在子网范围内")
        if ip in ipam_state["reservations"]:
            raise HTTPException(status_code=409, detail="IP已被预留")
        if is_ip_allocated(ip):
            raise HTTPException(status_code=409, detail="IP已被使用")
    else:
        ip = find_next_available_ip()

    # 分配IP
    ipam_state["allocated"][request.node_id] = ip

    return IPAllocationResponse(
        success=True,
        ip=ip,
        subnet_info=get_subnet_info(),
        message=f"成功分配IP: {ip}"
    )


@app.post("/api/v1/ipam/release/{node_id}")
async def release_ip(node_id: str):
    """
    释放节点的IP地址
    """
    if node_id in ipam_state["allocated"]:
        ip = ipam_state["allocated"].pop(node_id)
        # 检查是否需要清理reservation
        ipam_state["reservations"].pop(ip, None)
        return {"success": True, "message": f"已释放IP: {ip}"}
    raise HTTPException(status_code=404, detail="节点未分配IP")


@app.get("/api/v1/ipam/list")
async def list_allocated_ips():
    """
    列出所有已分配的IP地址
    """
    return {
        "allocated": ipam_state["allocated"],
        "reservations": ipam_state["reservations"],
        "count": len(ipam_state["allocated"])
    }


@app.get("/api/v1/ipam/available")
async def get_available_ips():
    """
    获取可用IP地址列表
    """
    allocated_set = set(ipam_state["allocated"].values())
    reserved_set = set(ipam_state["reservations"].keys())

    subnet = ipaddress.IPv4Network(ipam_state["subnet"], strict=False)
    available = []

    for addr in subnet:
        if addr == subnet.network_address or addr == subnet.broadcast_address:
            continue
        ip_str = str(addr)
        if ip_str not in allocated_set and ip_str not in reserved_set:
            available.append(ip_str)

    return {
        "available": available,
        "count": len(available)
    }


@app.get("/api/v1/ipam/{ip}", response_model=IPInfoResponse)
async def get_ip_info(ip: str):
    """
    查询特定IP的信息
    """
    if not validate_ip_in_subnet(ip):
        raise HTTPException(status_code=400, detail="IP不在子网范围内")

    return IPInfoResponse(
        ip=ip,
        node_id=ipam_state["allocated"].get(ip) or ipam_state["reservations"].get(ip),
        allocated=is_ip_allocated(ip),
        reserved=ip in ipam_state["reservations"],
        last_seen=None  # 可以关联节点心跳时间
    )


@app.put("/api/v1/ipam/subnet", response_model=dict)
async def configure_subnet(config: SubnetConfig):
    """
    配置子网 (需要管理员权限)

    请求体:
    {
        "subnet": "10.10.0.0/16",
        "coordinator_ip": "10.10.0.254"
    }
    """
    # 验证子网格式
    try:
        subnet = ipaddress.IPv4Network(config.subnet, strict=False)
    except:
        raise HTTPException(status_code=400, detail="无效的子网格式")

    # 检查是否与现有分配冲突
    new_subnet = ipaddress.IPv4Network(config.subnet, strict=False)
    for node_id, ip in ipam_state["allocated"].items():
        if ipaddress.IPv4Address(ip) not in new_subnet:
            raise HTTPException(
                status_code=409,
                detail=f"现有分配 {ip} 不在新子网范围内"
            )

    ipam_state["subnet"] = config.subnet

    return {
        "success": True,
        "subnet": str(subnet),
        "max_nodes": 2 ** (32 - subnet.prefixlen) - 2
    }


@app.get("/api/v1/ipam/subnet")
async def get_subnet_info():
    """
    获取当前子网配置信息
    """
    subnet = ipaddress.IPv4Network(ipam_state["subnet"], strict=False)
    allocated_count = len(ipam_state["allocated"])

    return {
        "subnet": ipam_state["subnet"],
        "network_address": str(subnet.network_address),
        "broadcast_address": str(subnet.broadcast_address),
        "cidr": subnet.prefixlen,
        "total_addresses": 2 ** (32 - subnet.prefixlen),
        "available_addresses": 2 ** (32 - subnet.prefixlen) - 2,
        "allocated_count": allocated_count,
        "available_count": (2 ** (32 - subnet.prefixlen) - 2) - allocated_count,
        "max_nodes": 2 ** (32 - subnet.prefixlen) - 2
    }


# ============ 辅助函数 ============

def validate_ip_in_subnet(ip: str) -> bool:
    """验证IP是否在配置的子网内"""
    try:
        addr = ipaddress.IPv4Address(ip)
        subnet = ipaddress.IPv4Network(ipam_state["subnet"], strict=False)
        return addr in subnet
    except:
        return False


def is_ip_allocated(ip: str) -> bool:
    """检查IP是否已被分配"""
    return ip in ipam_state["allocated"].values()
```

#### IPAM CLI工具

```bash
# sd-han-ipam - IP地址管理CLI

# 查看子网信息
$ sd-han-ipam subnet
Subnet:        10.10.170.0/24
CIDR:          24
Total IPs:     256
Available:     253
Allocated:     3
Max Nodes:     253
Coordinator:   10.10.170.254

# 列出已分配的IP
$ sd-han-ipam list
Allocated:
  pc-beijing   -> 10.10.170.1
  pc-shanghai  -> 10.10.170.2
  pc-guangzhou -> 10.10.170.3

Reserved:
  10.10.170.254  (coordinator)

# 列出可用IP
$ sd-han-ipam available
Available IPs:
  10.10.170.4
  10.10.170.5
  ...
  10.10.170.253

# 为节点分配IP
$ sd-han-ipam allocate pc-chengdu
Allocated: 10.10.170.4

$ sd-han-ipam allocate pc-chengdu --ip 10.10.170.10
Allocated: 10.10.170.10

# 释放节点IP
$ sd-han-ipam release pc-chengdu
Released: 10.10.170.4

# 批量分配
$ sd-han-ipam batch-assign pc-1 pc-2 pc-3 pc-4
pc-1: 10.10.170.4
pc-2: 10.10.170.5
pc-3: 10.10.170.6
pc-4: 10.10.170.7

# 查询IP信息
$ sd-han-ipam info 10.10.170.2
IP:           10.10.170.2
Node:         pc-shanghai
Status:       allocated
Last Seen:    2024-01-15 10:30:00

# 配置子网 (需要admin)
$ sd-han-ipam subnet-set 10.10.0.0/16 --coordinator-ip 10.10.0.254
New subnet:   10.10.0.0/16
Max nodes:    65533

# 检查IP冲突
$ sd-han-ipam check 10.10.170.100
Available: yes

# 扩展子网 (保留现有分配)
$ sd-han-ipam expand 10.10.0.0/16
Expanding from /24 to /16...
Preserving existing allocations...
Done. Max nodes: 65533
```

#### IPAM CLI实现

```go
// cmd/ipam/main.go
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"github.com/spf13/cobra"
)

var (
	coordinatorURL string
	jsonOutput    bool
)

// APIResponse API响应
type APIResponse map[string]interface{}

// IPAMClient IPAM API客户端
type IPAMClient struct {
	baseURL string
	client  *http.Client
}

// NewIPAMClient 创建IPAM客户端
func NewIPAMClient(url string) *IPAMClient {
	return &IPAMClient{
		baseURL: url,
		client: &http.Client{},
	}
}

func (c *IPAMClient) get(endpoint string) (APIResponse, error) {
	resp, err := c.client.Get(c.baseURL + endpoint)
	if err != nil {
		return nil, fmt.Errorf("请求失败: %v", err)
	}
	defer resp.Body.Close()

	var result APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("解析响应失败: %v", err)
	}
	return result, nil
}

func (c *IPAMClient) post(endpoint string, data map[string]interface{}) (APIResponse, error) {
	body, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("序列化请求失败: %v", err)
	}

	resp, err := c.client.Post(c.baseURL+endpoint, "application/json", string(body))
	if err != nil {
		return nil, fmt.Errorf("请求失败: %v", err)
	}
	defer resp.Body.Close()

	var result APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("解析响应失败: %v", err)
	}
	return result, nil
}

var rootCmd = &cobra.Command{
	Use:   "sd-han-ipam",
	Short: "SD-HAN IP地址管理工具",
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		if coordinatorURL == "" {
			fmt.Println("错误: 请使用 --coordinator 指定协调服务器地址")
			os.Exit(1)
		}
	},
}

// subnetCmd 子网信息
var subnetCmd = &cobra.Command{
	Use:   "subnet",
	Short: "显示子网信息",
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewIPAMClient(coordinatorURL)
		data, err := client.get("/api/v1/ipam/subnet")
		if err != nil {
			return err
		}

		if jsonOutput {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(data)
		}

		fmt.Printf("Subnet:        %s\n", data["subnet"])
		fmt.Printf("CIDR:          %d\n", int(data["cidr"].(float64)))
		fmt.Printf("Total IPs:     %d\n", int(data["total_addresses"].(float64)))
		fmt.Printf("Available:     %d\n", int(data["available_addresses"].(float64)))
		fmt.Printf("Allocated:     %d\n", int(data["allocated_count"].(float64)))
		fmt.Printf("Max Nodes:     %d\n", int(data["max_nodes"].(float64)))
		if cidr, ok := data["coordinator_ip"].(string); ok && cidr != "" {
			fmt.Printf("Coordinator:   %s\n", cidr)
		}
		return nil
	},
}

// listCmd 列出已分配的IP
var listCmd = &cobra.Command{
	Use:   "list",
	Short: "列出所有已分配的IP",
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewIPAMClient(coordinatorURL)
		data, err := client.get("/api/v1/ipam/list")
		if err != nil {
			return err
		}

		fmt.Println("Allocated:")
		allocated := data["allocated"].(map[string]interface{})
		for nodeID, ip := range allocated {
			fmt.Printf("  %s -> %s\n", nodeID, ip)
		}
		return nil
	},
}

// availableCmd 列出可用IP
var availableCmd = &cobra.Command{
	Use:   "available",
	Short: "列出可用IP",
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewIPAMClient(coordinatorURL)
		data, err := client.get("/api/v1/ipam/available")
		if err != nil {
			return err
		}

		fmt.Printf("Available IPs (%d):\n", int(data["count"].(float64)))
		available := data["available"].([]interface{})
		for i, ip := range available {
			if i >= 20 {
				fmt.Printf("  ... and %d more\n", len(available)-20)
				break
			}
			fmt.Printf("  %s\n", ip)
		}
		return nil
	},
}

// allocateCmd 分配IP
var allocateCmd = &cobra.Command{
	Use:   "allocate <node_id>",
	Short: "为节点分配IP",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewIPAMClient(coordinatorURL)
		data, err := client.post("/api/v1/ipam/allocate", map[string]interface{}{
			"node_id": args[0],
		})
		if err != nil {
			return err
		}

		if data["success"].(bool) {
			fmt.Printf("Allocated: %s\n", data["ip"])
		} else {
			fmt.Printf("Error: %s\n", data["message"])
		}
		return nil
	},
}

// releaseCmd 释放IP
var releaseCmd = &cobra.Command{
	Use:   "release <node_id>",
	Short: "释放节点的IP",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewIPAMClient(coordinatorURL)
		data, err := client.post("/api/v1/ipam/release/"+args[0], nil)
		if err != nil {
			return err
		}

		if data["success"].(bool) {
			fmt.Printf("Released: %s\n", data["message"])
		} else {
			fmt.Printf("Error: %s\n", data["error"])
		}
		return nil
	},
}

// infoCmd 查询IP信息
var infoCmd = &cobra.Command{
	Use:   "info <ip>",
	Short: "查询IP信息",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewIPAMClient(coordinatorURL)
		data, err := client.get("/api/v1/ipam/" + args[0])
		if err != nil {
			return err
		}

		fmt.Printf("IP:      %s\n", data["ip"])
		if nodeID, ok := data["node_id"].(string); ok {
			fmt.Printf("Node:    %s\n", nodeID)
		} else {
			fmt.Printf("Node:    N/A\n")
		}
		fmt.Printf("Status:  %s\n", map[bool]string{true: "allocated", false: "available"}[data["allocated"].(bool)])
		return nil
	},
}

// checkCmd 检查IP是否可用
var checkCmd = &cobra.Command{
	Use:   "check <ip>",
	Short: "检查IP是否可用",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client := NewIPAMClient(coordinatorURL)
		data, err := client.get("/api/v1/ipam/" + args[0])
		if err != nil {
			return err
		}

		switch {
		case data["allocated"].(bool):
			fmt.Printf("%s: allocated to %s\n", args[0], data["node_id"])
		case data["reserved"].(bool):
			fmt.Printf("%s: reserved\n", args[0])
		default:
			fmt.Printf("%s: available\n", args[0])
		}
		return nil
	},
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&coordinatorURL, "coordinator", "c", "", "协调服务器地址")
	rootCmd.PersistentFlags().BoolVarP(&jsonOutput, "json", "j", false, "JSON格式输出")

	rootCmd.AddCommand(subnetCmd, listCmd, availableCmd, allocateCmd, releaseCmd, infoCmd, checkCmd)
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}
```

---

### 协调器IP地址规划

关于协调服务器是否需要占用一个IP地址，有两种方案：

#### 方案A: 协调器不占用节点IP (推荐)

协调服务器不分配虚拟局域网IP，仅作为协调服务：

```
网络: 10.10.170.0/24

可用节点IP: 10.10.170.1 ~ 10.10.170.254
协调服务器:   仅在公网IP:51821提供服务，不加入虚拟局域网

优点:
- 最大节点数 253 (或65533)
- 协调服务器专注于协调功能，不参与数据转发
- 架构更清晰

缺点:
- 云端转发需要单独的转发服务
```

#### 方案B: 协调器占用一个节点IP

协调服务器同时作为普通节点参与虚拟局域网：

```
网络: 10.10.170.0/24

可用节点IP: 10.10.170.1 ~ 10.10.170.253
协调服务器:   10.10.170.254 (最后一个IP)

优点:
- 协调服务器可以参与数据转发
- 可以作为中继节点

缺点:
- 减少一个可用节点
```

#### 推荐配置

```yaml
# coordinator/config.yaml

# 子网配置
subnet:
  network: "10.10.170.0/24"   # C类网络 (253节点)
  # network: "10.10.0.0/16"   # B类网络 (65533节点)

# 协调服务器配置 (不占用节点IP)
coordinator:
  enabled: true
  use_node_ip: false           # true=占用节点IP, false=仅公网服务
  api_port: 51821              # REST API端口
  ws_port: 51821               # WebSocket端口

# IPAM配置
ipam:
  auto_allocation: true        # 自动分配IP
  reservation_file: "/etc/sd-han/ip-reservations.yaml"

# 转发配置 (可选)
relay:
  enabled: true                # 是否支持云端转发
  port: 51822                  # 中继服务端口
  bandwidth_limit: "100Mbps"    # 带宽限制
```

```yaml
# /etc/sd-han/ip-reservations.yaml
# IP地址预留配置

reservations:
  "10.10.170.1":
    node_id: "pc-beijing"
    description: "北京节点"
    reserved: true

  "10.10.170.2":
    node_id: "pc-shanghai"
    description: "上海节点"
    reserved: true

  "10.10.170.3":
    node_id: "pc-guangzhou"
    description: "广州节点"
    reserved: true
```

---

### 客户端配置示例

```yaml
# /etc/sd-han/config.yaml

# 节点配置
node_id: "pc-beijing"
alias_ip: "10.10.170.1"       # 从协调器获取或手动指定

# 子网配置 (应与协调器一致)
subnet: "10.10.170.0/24"

# 协调器配置
coordinator:
  url: "http://your-aliyun-server:51821"

# IPAM配置
ipam:
  auto_assign: true           # 启动时从协调器获取IP
  # 如果auto_assign为false，需要手动指定alias_ip
```

客户端启动流程：

```
1. 读取配置文件
2. 如果未指定alias_ip或auto_assign=true:
   a. 连接协调器
   b. 发送allocation请求
   c. 获取分配的IP
3. 配置本地alias IP
4. 加入WireGuard虚拟局域网
5. 开始节点发现和连接
```

#### 流量拦截配置

```bash
# 使用iptables/netfilter拦截目标流量

# 1. 拦截发往SD-HAN网段的数据包
iptables -t mangle -A PREROUTING -d 10.10.170.0/24 -j SDLAN_TRAFFIC

# 2. 使用conntrack追踪连接
modprobe nf_conntrack

# 3. 启用IP转发
echo 1 > /proc/sys/net/ipv4/ip_forward
```

```go
// internal/traffic/interceptor.go
package traffic

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Interceptor 流量拦截器
type Interceptor struct {
	hookScript string
	localIP    string
	subnet     string
}

// NewInterceptor 创建流量拦截器
func NewInterceptor(subnet, localIP string) *Interceptor {
	return &Interceptor{
		hookScript: "/etc/sd-han/traffic-hook.sh",
		localIP:    localIP,
		subnet:     subnet,
	}
}

// InstallHook 安装流量拦截钩子
func (i *Interceptor) InstallHook() error {
	script := fmt.Sprintf(`#!/bin/bash
# SD-HAN 流量拦截钩子

# 获取目标IP地址
conntrack -L -p udp --dport 51820 -o json 2>/dev/null | \\
    jq -r '.[].orig.[0].dst' | while read DST_IP; do
        if [ -n "$DST_IP" ]; then
            # 触发穿透
            /usr/local/bin/sd-han-trigger "$DST_IP"
        fi
    done
`)
	return exec.Command("sh", "-c", script).Run()
}

// CheckPendingTraffic 检查待处理的流量目标IP
func (i *Interceptor) CheckPendingTraffic() ([]string, error) {
	cmd := exec.Command("conntrack", "-L", "-p", "udp", "-o", "json")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("conntrack查询失败: %v", err)
	}

	var entries []map[string]interface{}
	if err := json.Unmarshal(output, &entries); err != nil {
		// 如果输出为空或格式不对，返回空列表
		return []string{}, nil
	}

	pending := make(map[string]bool)
	for _, entry := range entries {
		if orig, ok := entry["orig"].([]interface{}); ok && len(orig) > 0 {
			if dstMap, ok := orig[0].(map[string]interface{}); ok {
				if dst, ok := dstMap["dst"].(string); ok {
					if strings.HasPrefix(dst, i.subnet[:len(i.subnet)-3]) && dst != i.localIP {
						pending[dst] = true
					}
				}
			}
		}
	}

	result := make([]string, 0, len(pending))
	for ip := range pending {
		result = append(result, ip)
	}
	return result, nil
}

// TriggerTraversal 触发到目标IP的穿透
func (i *Interceptor) TriggerTraversal(targetIP string) error {
	// 通过守护进程Socket触发穿透
	// 实现略
	return nil
}

// StartPeriodicCheck 启动定期检查
func (i *Interceptor) StartPeriodicCheck(interval time.Duration, triggerFn func(string)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		ips, _ := i.CheckPendingTraffic()
		for _, ip := range ips {
			triggerFn(ip)
		}
	}
}
```

### 4. WireGuard配置模块

#### 自动配置

```go
// internal/wireguard/wg.go
package wireguard

import (
	"fmt"
	"os/exec"
	"strings"
)

// Config WireGuard配置
type Config struct {
	Interface   string
	Subnet      string
	ListenPort  int
	PrivateKey  string
}

// Manager WireGuard管理器
type Manager struct {
	configPath string
	interface   string
	subnet     string
}

// NewManager 创建WireGuard管理器
func NewManager(interfaceName, subnet string) *Manager {
	return &Manager{
		configPath: fmt.Sprintf("/etc/wireguard/%s.conf", interfaceName),
		interface:   interfaceName,
		subnet:     subnet,
	}
}

// GeneratePrivateKey 生成私钥
func (m *Manager) GeneratePrivateKey() (string, error) {
	cmd := exec.Command("wg", "genkey")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("生成私钥失败: %v", err)
	}
	return strings.TrimSpace(string(output)), nil
}

// GeneratePresharedKey 生成预共享密钥
func (m *Manager) GeneratePresharedKey() (string, error) {
	cmd := exec.Command("wg", "genpsk")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("生成预共享密钥失败: %v", err)
	}
	return strings.TrimSpace(string(output)), nil
}

// CreateInterface 创建WireGuard接口
func (m *Manager) CreateInterface(privateKey string, listenPort int) error {
	// 生成初始配置
	ip := strings.Split(m.subnet, "/")[0]
	config := fmt.Sprintf(`[Interface]
Address = %s/%s
PrivateKey = %s
ListenPort = %d
PostUp = iptables -A FORWARD -i %%i -j ACCEPT
PostDown = iptables -D FORWARD -i %%i -j ACCEPT
`, ip, strings.Split(m.subnet, "/")[1], privateKey, listenPort)

	// 保存配置
	if err := os.WriteFile(m.configPath, []byte(config), 0600); err != nil {
		return fmt.Errorf("保存配置失败: %v", err)
	}

	// 启用接口
	if err := exec.Command("wg-quick", "up", m.interface).Run(); err != nil {
		return fmt.Errorf("启用接口失败: %v", err)
	}

	return nil
}

// AddPeer 添加对等节点
func (m *Manager) AddPeer(peerID, publicKey, endpoint, allowedIPs string, presharedKey string) error {
	peerConfig := fmt.Sprintf(`

[Peer]
# %s
PublicKey = %s
Endpoint = %s:51820
AllowedIPs = %s
PersistentKeepalive = 20
`, peerID, publicKey, endpoint, allowedIPs)

	if presharedKey != "" {
		peerConfig += fmt.Sprintf("PresharedKey = %s\n", presharedKey)
	}

	// 追加到配置文件
	f, err := os.OpenFile(m.configPath, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("打开配置文件失败: %v", err)
	}
	defer f.Close()

	if _, err := f.WriteString(peerConfig); err != nil {
		return fmt.Errorf("写入配置失败: %v", err)
	}

	// 重新加载配置
	cmd := exec.Command("wg", "syncconf", m.interface, "-")
	cmd.Stdin = strings.NewReader(peerConfig)
	return cmd.Run()
}

// RemovePeer 移除对等节点
func (m *Manager) RemovePeer(publicKey string) error {
	return exec.Command("wg", "set", m.interface, "peer", publicKey, "remove").Run()
}

// ShowStatus 查看隧道状态
func (m *Manager) ShowStatus() (string, error) {
	output, err := exec.Command("wg", "show", m.interface).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("获取状态失败: %v", err)
	}
	return string(output), nil
}

// GetTransferStats 获取传输统计
func (m *Manager) GetTransferStats() (map[string]Stats, error) {
	output, err := exec.Command("wg", "show", m.interface, "transfer").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("获取传输统计失败: %v", err)
	}

	stats := make(map[string]Stats)
	for _, line := range strings.Split(string(output), "\n") {
		parts := strings.Split(line, "\t")
		if len(parts) >= 3 {
			var s Stats
			fmt.Sscanf(parts[1], "%d", &s.Received)
			fmt.Sscanf(parts[2], "%d", &s.Sent)
			stats[parts[0]] = s
		}
	}
	return stats, nil
}

// Stats 传输统计
type Stats struct {
	Received int64
	Sent     int64
}

// GetPeers 获取对等节点列表
func (m *Manager) GetPeers() ([]PeerInfo, error) {
	status, err := m.ShowStatus()
	if err != nil {
		return nil, err
	}

	var peers []PeerInfo
	lines := strings.Split(status, "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "peer:") {
			peerID := strings.TrimSpace(line[5:64])
			peers = append(peers, PeerInfo{PublicKey: peerID})
		}
	}
	return peers, nil
}

// PeerInfo 对等节点信息
type PeerInfo struct {
	PublicKey string
	Endpoint  string
	AllowedIPs string
	LatestHandshake time.Time
}
```

### 5. 主守护进程 (Main Daemon)

```go
// cmd/daemon/main.go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/gorilla/websocket"

	"sd-han/internal/config"
	"sd-han/internal/ipam"
	"sd-han/internal/nat"
	"sd-han/internal/route"
	"sd-han/internal/traffic"
	"sd-han/internal/wireguard"
)

// ConnectionStatus 连接状态
type ConnectionStatus string

const (
	StatusP2P    ConnectionStatus = "p2p"
	StatusRelay  ConnectionStatus = "relay"
	StatusCloud ConnectionStatus = "cloud"
	StatusFailed ConnectionStatus = "failed"
	StatusPending ConnectionStatus = "pending"
)

// PeerState 对等节点状态
type PeerState struct {
	NodeID       string
	IP           string
	Status       ConnectionStatus
	LastSuccess  time.Time
	LastAttempt  time.Time
	RetryCount   int
	Latency      int
	BytesSent    int64
	BytesReceived int64
}

// Daemon SD-HAN守护进程
type Daemon struct {
	config        config.Config
	wgManager     *wireguard.Manager
	routeMgr      *route.RouteManager
	ipamClient    *ipam.IPManager
	trafficMgr    *traffic.Interceptor
	natDetector   *nat.NATDetector

	peers     map[string]*PeerState
	peersMu   sync.RWMutex

	running       bool
	ws            *websocket.Conn
	wsMu          sync.RWMutex

	socketPath  string
	listener    net.Listener
	startTime   time.Time
}

// NewDaemon 创建守护进程
func NewDaemon(cfg config.Config) (*Daemon, error) {
	wgMgr := wireguard.NewManager(cfg.WireGuard.Interface, cfg.Subnet)
	routeMgr := route.RouteManager{}

	ipamCfg := ipam.Config{
		Subnet: cfg.Subnet,
	}
	ipamClient, err := ipam.NewIPManager(ipamCfg)
	if err != nil {
		return nil, fmt.Errorf("创建IPAM客户端失败: %v", err)
	}

	trafficMgr := traffic.Interceptor{
		Subnet: cfg.Subnet,
		LocalIP: cfg.AliasIP,
	}

	natDetector := nat.NewNATDetector(cfg.Coordinator.URL)

	return &Daemon{
		config:       cfg,
		wgManager:    wgMgr,
		routeMgr:     routeMgr,
		ipamClient:   ipamClient,
		trafficMgr:   trafficMgr,
		natDetector:  natDetector,
		peers:       make(map[string]*PeerState),
		socketPath:  "/var/run/sd-han.sock",
		startTime:   time.Now(),
	}, nil
}

// Start 启动守护进程
func (d *Daemon) Start() error {
	d.running = true

	// 初始化WireGuard
	if err := d.initWireGuard(); err != nil {
		return fmt.Errorf("初始化WireGuard失败: %v", err)
	}

	// 配置路由
	if err := d.routeMgr.ConfigureRoutes(); err != nil {
		return fmt.Errorf("配置路由失败: %v", err)
	}

	// 配置防火墙
	d.routeMgr.ConfigureIPTables()

	// 启动CLI Socket服务器
	if err := d.startCLISocket(); err != nil {
		log.Printf("警告: CLI Socket启动失败: %v", err)
	}

	// 连接协调服务器
	go d.connectCoordinator()

	// 主循环: 定期维护
	go d.maintenanceLoop()

	// 等待退出信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	d.Stop()
	return nil
}

// Stop 停止守护进程
func (d *Daemon) Stop() {
	log.Println("正在停止SD-HAN守护进程...")
	d.running = false

	d.wsMu.Lock()
	if d.ws != nil {
		d.ws.Close()
	}
	d.wsMu.Unlock()

	if d.listener != nil {
		d.listener.Close()
	}

	log.Println("SD-HAN守护进程已停止")
}

// initWireGuard 初始化WireGuard
func (d *Daemon) initWireGuard() error {
	log.Println("正在初始化WireGuard...")

	// 生成密钥
	privateKey, err := d.wgManager.GeneratePrivateKey()
	if err != nil {
		return err
	}

	// 保存私钥
	os.WriteFile("/etc/sd-han/privatekey", []byte(privateKey), 0600)

	// 创建接口
	if err := d.wgManager.CreateInterface(privateKey, d.config.WireGuard.ListenPort); err != nil {
		return err
	}

	// 配置alias IP
	ip := d.config.AliasIP
	if err := exec.Command("ip", "addr", "add", ip+"/24", "dev", d.wgManager.Interface).Run(); err != nil {
		log.Printf("警告: 配置alias IP失败: %v", err)
	}

	log.Printf("WireGuard已初始化，IP: %s", ip)
	return nil
}

// connectCoordinator 连接协调服务器
func (d *Daemon) connectCoordinator() {
	url := fmt.Sprintf("ws://%s/ws/%s", d.config.Coordinator.URL, d.config.NodeID)

	for d.running {
		d.wsMu.Lock()
		var ws *websocket.Conn
		d.wsMu.Unlock()

		if ws != nil {
			time.Sleep(30 * time.Second)
			continue
		}

		log.Println("正在连接协调服务器...")

		c, _, err := websocket.DefaultDialer.Dial(url, nil)
		if err != nil {
			log.Printf("连接协调服务器失败: %v", err)
			time.Sleep(10 * time.Second)
			continue
		}

		d.wsMu.Lock()
		d.ws = c
		d.wsMu.Unlock()

		log.Println("已连接协调服务器")

		// 注册节点
		d.registerNode()

		// 处理消息
		for d.running {
			_, message, err := c.ReadMessage()
			if err != nil {
				log.Printf("WebSocket读取失败: %v", err)
				break
			}
			d.handleMessage(message)
		}
	}
}

// registerNode 注册节点
func (d *Daemon) registerNode() {
	d.wsMu.Lock()
	defer d.wsMu.Unlock()

	if d.ws == nil {
		return
	}

	msg := map[string]interface{}{
		"type":       "register",
		"node_id":    d.config.NodeID,
		"public_key": d.wgManager.GeneratePublicKey(),
		"listen_port": d.config.WireGuard.ListenPort,
		"alias_ip":   d.config.AliasIP,
	}
	d.ws.WriteJSON(msg)
}

// handleMessage 处理WebSocket消息
func (d *Daemon) handleMessage(message []byte) {
	var msg map[string]interface{}
	if err := json.Unmarshal(message, &msg); err != nil {
		log.Printf("解析消息失败: %v", err)
		return
	}

	switch msg["type"] {
	case "peer_list":
		d.handlePeerList(msg["peers"].([]interface{}))
	case "traversal_request":
		d.handleTraversalRequest(msg)
	case "traversal_response":
		d.handleTraversalResponse(msg)
	}
}

// handlePeerList 处理节点列表
func (d *Daemon) handlePeerList(peers []interface{}) {
	log.Printf("收到节点列表，共 %d 个节点", len(peers))

	for _, p := range peers {
		peer := p.(map[string]interface{})
		peerID := peer["node_id"].(string)

		if peerID == d.config.NodeID {
			continue
		}

		// 更新路由管理器中的节点信息
		d.routeMgr.UpdatePeerStatus(peerID, route.PeerDirect, &route.PeerInfo{
			NodeID:  peerID,
			AliasIP: peer["alias_ip"].(string),
			PublicIP: peer["public_ip"].(string),
		})

		// 检查是否需要建立连接
		d.initiateConnection(peer)
	}
}

// initiateConnection 初始化与节点的连接
func (d *Daemon) initiateConnection(peer map[string]interface{}) {
	d.wsMu.Lock()
	defer d.wsMu.Unlock()

	if d.ws == nil {
		return
	}

	msg := map[string]interface{}{
		"type":      "traversal_request",
		"from_node": d.config.NodeID,
		"to_node":   peer["node_id"],
	}
	d.ws.WriteJSON(msg)
}

// handleTraversalRequest 处理穿透请求
func (d *Daemon) handleTraversalRequest(msg map[string]interface{}) {
	fromNode := msg["from_node"].(string)
	log.Printf("收到来自 %s 的穿透请求", fromNode)

	peer, _ := d.routeMgr.GetPeerInfo(fromNode)
	if peer != nil {
		// 执行打洞
		puncher, _ := nat.NewHolePuncher()
		puncher.Punch(peer.PublicIP, 51820)

		// 添加WireGuard peer
		d.wgManager.AddPeer(
			fromNode,
			peer.PublicIP, // 需要从协调服务器获取公钥
			fmt.Sprintf("%s:51820", peer.PublicIP),
			peer.AliasIP+"/32",
			"",
		)

		d.routeMgr.UpdatePeerStatus(fromNode, route.PeerDirect, nil)
		d.routeMgr.ConfigureRoutes()
	}
}

// maintenanceLoop 主维护循环
func (d *Daemon) maintenanceLoop() {
	for d.running {
		time.Sleep(30 * time.Second)

		// 更新路由
		d.routeMgr.ConfigureRoutes()

		// 同步节点状态
		d.syncPeerStatus()

		log.Debug("维护完成")
	}
}

// syncPeerStatus 同步节点状态
func (d *Daemon) syncPeerStatus() {
	d.wsMu.Lock()
	defer d.wsMu.Unlock()

	if d.ws == nil {
		return
	}

	d.peersMu.RLock()
	defer d.peersMu.RUnlock()

	for _, peer := range d.peers {
		msg := map[string]interface{}{
			"type":       "status_update",
			"peer_ip":    peer.IP,
			"status":     string(peer.Status),
			"latency":    peer.Latency,
		}
		d.ws.WriteJSON(msg)
	}
}

// startCLISocket 启动CLI Socket服务器
func (d *Daemon) startCLISocket() error {
	if strings.HasPrefix(d.socketPath, "\\\\.\\pipe\\") {
		// Windows命名管道
		return d.startWindowsNamedPipe()
	}

	// UNIX Domain Socket
	if err := os.Remove(d.socketPath); err != nil && !os.IsNotExist(err) {
		return err
	}

	l, err := net.Listen("unix", d.socketPath)
	if err != nil {
		return err
	}
	d.listener = l

	go func() {
		for d.running {
			conn, err := l.Accept()
			if err != nil {
				continue
			}
			go d.handleCLIRequest(conn)
		}
	}()

	log.Printf("CLI Socket服务器已启动: %s", d.socketPath)
	return nil
}

// handleCLIRequest 处理CLI请求
func (d *Daemon) handleCLIRequest(conn net.Conn) {
	defer conn.Close()

	var req struct {
		Cmd  string                 `json:"cmd"`
		Args map[string]interface{} `json:"args"`
	}

	if err := json.NewDecoder(conn).Decode(&req); err != nil {
		json.NewEncoder(conn).Encode(map[string]string{"status": "error", "error": err.Error()})
		return
	}

	var resp interface{}
	switch req.Cmd {
	case "status":
		resp = d.cmdStatus()
	case "peer_list":
		resp = d.cmdPeerList(req.Args)
	case "peer_info":
		resp = d.cmdPeerInfo(req.Args)
	case "connect":
		resp = d.cmdConnect(req.Args)
	case "disconnect":
		resp = d.cmdDisconnect(req.Args)
	case "topology":
		resp = d.cmdTopology()
	default:
		resp = map[string]string{"status": "error", "error": "Unknown command"}
	}

	json.NewEncoder(conn).Encode(resp)
}

// cmdStatus 获取状态
func (d *Daemon) cmdStatus() map[string]interface{} {
	uptime := time.Since(d.startTime).Seconds()

	d.peersMu.RLock()
	p2pCount, relayCount := 0, 0
	for _, p := range d.peers {
		if p.Status == StatusP2P {
			p2pCount++
		} else if p.Status == StatusRelay {
			relayCount++
		}
	}
	d.peersMu.RUnlock()

	stats, _ := d.wgManager.GetTransferStats()
	var totalSent, totalRecv int64
	for _, s := range stats {
		totalSent += s.Sent
		totalRecv += s.Received
	}

	return map[string]interface{}{
		"status":       "ok",
		"node_id":      d.config.NodeID,
		"coordinator":   "connected",
		"uptime":       fmt.Sprintf("%ds", int(uptime)),
		"stats": map[string]int{
			"p2p":    p2pCount,
			"relay":  relayCount,
			"cloud":  0,
			"total":  len(d.peers),
		},
		"traffic": map[string]string{
			"sent":     fmt.Sprintf("%.2f MB", float64(totalSent)/1024/1024),
			"received": fmt.Sprintf("%.2f MB", float64(totalRecv)/1024/1024),
		},
	}
}

// cmdPeerList 获取节点列表
func (d *Daemon) cmdPeerList(args map[string]interface{}) map[string]interface{} {
	d.peersMu.RLock()
	defer d.peersMu.RUnlock()

	var peers []map[string]interface{}
	for _, p := range d.peers {
		if args["reachable_only"].(bool) && p.Status == StatusFailed {
			continue
		}
		peers = append(peers, map[string]interface{}{
			"node_id":   p.NodeID,
			"ip":        p.IP,
			"status":    string(p.Status),
			"last_seen": p.LastSuccess.Unix(),
			"latency":   p.Latency,
		})
	}

	return map[string]interface{}{
		"status": "ok",
		"peers":  peers,
	}
}

// cmdConnect 连接到节点
func (d *Daemon) cmdConnect(args map[string]interface{}) map[string]interface{} {
	ip := args["ip"].(string)
	force := args["force"].(bool)

	// 触发穿透
	d.trafficMgr.TriggerTraversal(ip)

	return map[string]interface{}{
		"status":   "ok",
		"success": true,
		"type":    "p2p",
		"latency": d.measureLatency(ip),
	}
}

// measureLatency 测量延迟
func (d *Daemon) measureLatency(ip string) int {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ping", "-c", "1", ip)
	output, _ := cmd.CombinedOutput()

	if ctx.Err() == context.DeadlineExceeded {
		return 0
	}

	// 解析延迟
	var latency int
	fmt.Sscanf(string(output), "time=%d", &latency)
	return latency
}

func main() {
	// 解析命令行参数
	cfgPath := flag.String("config", "/etc/sd-han/config.yaml", "配置文件路径")
	debug := flag.Bool("debug", false, "调试模式")
	flag.Parse()

	// 加载配置
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	// 设置日志级别
	if *debug {
		log.SetLevel(log.DEBUG)
	}

	// 创建并启动守护进程
	daemon, err := NewDaemon(cfg)
	if err != nil {
		log.Fatalf("创建守护进程失败: %v", err)
	}

	if err := daemon.Start(); err != nil {
		log.Fatalf("启动失败: %v", err)
	}
}
```

---

## 配置文件

### 节点配置文件 (`/etc/sd-han/config.yaml`)

```yaml
# SD-HAN 节点配置

# 节点标识
node_id: "pc-beijing"          # 唯一节点ID
alias_ip: "10.10.170.1"         # 本机虚拟局域网IP
subnet: "10.10.170.0/24"        # 虚拟局域网网段

# WireGuard配置
wireguard:
  listen_port: 51820            # 监听端口
  interface: "wg0"              # 接口名称

# 协调服务器配置
coordinator:
  url: "http://your-aliyun-host:51821"
  heartbeat_interval: 30       # 心跳间隔(秒)

# 安全配置
security:
  # 加密方式 (WireGuard内置aes-256-gcm)
  # 可选添加额外的用户级加密层
  extra_encryption: false
  preshared_key_enabled: true

# NAT穿透配置
nat_traversal:
  enabled: true
  punch_interval: 1            # 打洞包发送间隔(秒)
  punch_count: 10              # 打洞包数量
  keepalive_interval: 20       # 保活间隔(秒)

# 日志配置
logging:
  level: "INFO"                # DEBUG/INFO/WARNING/ERROR
  file: "/var/log/sd-han.log"
  max_size: "10M"              # 日志文件大小限制
  backup_count: 3              # 保留的旧日志数量

# 调试选项
debug:
  enable_profiling: false
  enable_metrics: true
```

### 协调服务器配置

```yaml
# coordinator/config.yaml

# 服务器配置
server:
  host: "0.0.0.0"
  http_port: 51821
  ws_port: 51821

# NAT类型配置
nat:
  # FULL CONE NAT节点的保活超时
  full_cone_timeout: 300        # 秒
  # 非FULL CONE NAT的保活超时
  restricted_timeout: 60       # 秒

# 安全配置
security:
  # API密钥 (可选)
  api_key: ""
  # 允许的节点ID列表 (空列表表示允许所有)
  allowed_nodes: []

# 日志配置
logging:
  level: "INFO"
  access_log: "/var/log/sd-han-coord-access.log"
```

---

## 性能优化

### 1. WireGuard性能调优

```bash
# /etc/sysctl.conf

# 启用IP转发
net.ipv4.ip_forward = 1

# 提高UDP缓冲区大小
net.core.rmem_max = 268435456
net.core.wmem_max = 268435456
net.core.rmem_default = 1048576
net.core.wmem_default = 1048576

# 提高连接跟踪表大小
net.netfilter.nf_conntrack_max = 1048576

# 减少TCP连接延迟
net.ipv4.tcp_fastopen = 3

# WireGuard特定优化
net.core.default_qdisc = fq
net.ipv4.tcp_congestion_control = bbr
```

### 2. 中继流量优化

当P2P不可用时，通过阿里云中继：

```python
# cloud_relay.py - 阿里云中继服务

class CloudRelay:
    def __init__(self, listen_port=51822):
        self.listen_port = listen_port
        self.connections = {}  # {session_id: connection_info}

    def start_relay(self, from_node, to_node):
        """建立中继会话"""
        session_id = f"{from_node}-{to_node}-{int(time.time())}"

        # 创建中继隧道配置
        config = {
            "session_id": session_id,
            "from_node": from_node,
            "to_node": to_node,
            "bandwidth_limit": "100Mbps"  # 可限制带宽
        }

        # 通过协调服务器通知双方中继地址
        self.notify_relay_established(config)

        return session_id

    def forward_packet(self, session_id, data):
        """转发数据包"""
        conn = self.connections.get(session_id)
        if conn:
            conn["socket"].sendto(data, (conn["target_ip"], conn["target_port"]))
```

---

## 安全性设计

### 1. 加密层次

```
┌─────────────────────────────────────────────────────────┐
│                   应用层加密                             │
│         (可选: 用户指定的security mask)                  │
├─────────────────────────────────────────────────────────┤
│                  WireGuard加密                           │
│         (Curve25519密钥交换 + ChaCha20Poly1305)         │
├─────────────────────────────────────────────────────────┤
│                   传输层加密                              │
│                   (TLS over TCP)                         │
├─────────────────────────────────────────────────────────┤
│                   网络层加密                              │
│                   (IPSec可选)                            │
└─────────────────────────────────────────────────────────┘
```

### 2. 访问控制

```yaml
# /etc/sd-han/access_control.yaml

# 允许的节点
allowed_peers:
  - node_id: "pc-beijing"
    fingerprint: "sha256:xxxxx"
  - node_id: "pc-shanghai"
    fingerprint: "sha256:yyyyy"
  - node_id: "pc-guangzhou"
    fingerprint: "sha256:zzzzz"

# 网络隔离
network_isolation:
  enabled: true
  block_external_traffic: true  # 阻止非SD-HAN流量

# 流量限制
rate_limits:
  per_peer:
    bandwidth: "100Mbps"
    packets_per_second: 10000
```

### 3. 入侵检测

```go
// ids.go - 入侵检测模块

import (
	"os/exec"
	"sync"
	"time"
)

// IntrusionDetection 入侵检测模块
type IntrusionDetection struct {
	FailedConnections map[string][]time.Time
	BlockedIPs        map[string]bool
	mu                sync.Mutex
}

// NewIntrusionDetection 创建入侵检测器
func NewIntrusionDetection() *IntrusionDetection {
	return &IntrusionDetection{
		FailedConnections: make(map[string][]time.Time),
		BlockedIPs:        make(map[string]bool),
	}
}

// CheckConnection 检查连接是否可疑
func (ids *IntrusionDetection) CheckConnection(sourceIP string, sourcePort int) bool {
	ids.mu.Lock()
	defer ids.mu.Unlock()

	now := time.Now()

	// 获取该IP的失败记录
	failures := ids.FailedConnections[sourceIP]
	recentFailures := make([]time.Time, 0, len(failures))

	// 过滤60秒内的失败记录
	for _, t := range failures {
		if now.Sub(t) < time.Minute {
			recentFailures = append(recentFailures, t)
		}
	}

	// 添加当前连接（作为一次失败尝试）
	recentFailures = append(recentFailures, now)
	ids.FailedConnections[sourceIP] = recentFailures

	// 检查是否超过阈值
	if len(recentFailures) > 10 {
		ids.BlockIP(sourceIP)
		return false
	}

	return true
}

// BlockIP 封禁IP
func (ids *IntrusionDetection) BlockIP(ip string) {
	// 使用iptables封禁IP
	cmd := exec.Command("iptables", "-A", "INPUT", "-s", ip, "-j", "DROP")
	cmd.Run()

	ids.mu.Lock()
	ids.BlockedIPs[ip] = true
	ids.mu.Unlock()

	log.Printf("Blocked suspicious IP: %s", ip)
}

// GetBlockedIPs 获取被封禁的IP列表
func (ids *IntrusionDetection) GetBlockedIPs() []string {
	ids.mu.Lock()
	defer ids.mu.Unlock()

	ips := make([]string, 0, len(ids.BlockedIPs))
	for ip := range ids.BlockedIPs {
		ips = append(ips, ip)
	}
	return ips
}

// IsBlocked 检查IP是否已被封禁
func (ids *IntrusionDetection) IsBlocked(ip string) bool {
	ids.mu.Lock()
	defer ids.mu.Unlock()
	return ids.BlockedIPs[ip]
}
```

---

## 部署指南

### 1. 阿里云服务器部署

```bash
# 1. 安装依赖
apt update
apt install -y python3 python3-pip python3-uvicorn nginx

# 2. 部署协调服务器
mkdir -p /opt/sd-han-coordinator
cd /opt/sd-han-coordinator

# 克隆或复制服务器代码
git clone https://github.com/yourusername/sd-han.git

# 安装Python依赖
pip install -r requirements.txt

# 配置Nginx反向代理
cat > /etc/nginx/sites-available/sd-han << EOF
server {
    listen 80;
    server_name your-domain.com;

    location / {
        proxy_pass http://127.0.0.1:51821;
        proxy_http_version 1.1;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host \$host;
    }
}
EOF

ln -s /etc/nginx/sites-available/sd-han /etc/nginx/sites-enabled/
nginx -t && systemctl reload nginx

# 3. 启动协调服务器
systemctl start sd-han-coordinator
systemctl enable sd-han-coordinator
```

### 2. 客户端部署

```bash
# 1. 安装WireGuard工具
apt install -y wireguard wireguard-tools

# 2. 下载预编译的SD-HAN客户端
wget https://github.com/yourusername/sd-han/releases/latest/download/sd-han-linux-amd64.tar.gz
tar -xzf sd-han-linux-amd64.tar.gz
mv sd-han-cli /usr/local/bin/
mv sd-han-daemon /usr/local/bin/
chmod +x /usr/local/bin/sd-han-*

# 或者从源码编译
git clone https://github.com/yourusername/sd-han.git
cd sd-han/cpp
cmake . -DUSE_BACKEND=OPENCL && make -j$(nproc)
# 或者编译纯Go版本
cd go
go build -o sd-han-daemon ./cmd/daemon
go build -o sd-han-cli ./cmd/cli

# 3. 配置
mkdir -p /etc/sd-han
cat > /etc/sd-han/config.yaml << EOF
node_id: "pc-beijing"
alias_ip: "10.10.170.1"
subnet: "10.10.170.0/24"
coordinator:
  url: "http://your-aliyun-host:51821"
wireguard:
  interface: "wg0"
  listen_port: 51820
EOF

# 4. 启动守护进程
cp sd-han-daemon.service /etc/systemd/system/
systemctl daemon-reload
systemctl enable sd-han-daemon
systemctl start sd-han-daemon

# 5. 验证
sd-han-cli status
wg show
ip addr show wg0
```

### 3. Systemd服务文件

```ini
# /etc/systemd/system/sd-han-daemon.service

[Unit]
Description=SD-HAN Daemon
After=network.target wireguard.service
Wants=network.target

[Service]
Type=simple
User=root
ExecStart=/usr/local/bin/sd-han-daemon -config /etc/sd-han/config.yaml
Restart=always
RestartSec=10

# 日志
StandardOutput=journal
StandardError=journal
SyslogIdentifier=sd-han

# 资源限制
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
```

### 4. 跨平台部署

#### Linux

```bash
# Debian/Ubuntu
apt install -y wireguard wireguard-tools

# RHEL/CentOS
dnf install -y wireguard-tools

# Arch Linux
pacman -S wireguard-tools
```

#### macOS

```bash
# 使用Homebrew安装
brew install wireguard-tools

# 下载SD-HAN客户端
wget https://github.com/yourusername/sd-han/releases/latest/download/sd-han-darwin-amd64.tar.gz
tar -xzf sd-han-darwin-amd64.tar.gz
mv sd-han-cli /usr/local/bin/
mv sd-han-daemon /usr/local/bin/

# 启动守护进程 (使用launchd)
cp sd-han-daemon.plist /Library/LaunchDaemons/
launchctl load /Library/LaunchDaemons/sd-han-daemon.plist
```

#### Windows

```powershell
# 下载SD-HAN客户端
Invoke-WebRequest -Uri "https://github.com/yourusername/sd-han/releases/latest/download/sd-han-windows-amd64.zip" -OutFile "sd-han.zip"
Expand-Archive -Path "sd-han.zip" -DestinationPath "C:\Program Files\SD-HAN"

# 安装WireGuard服务 (可选，使用wireguard-go)
# 下载wireguard-go: https://git.zx2c4.com/wireguard-go/about/

# 安装SD-HAN服务
sc.exe create sd-han binPath= "C:\Program Files\SD-HAN\sd-han-daemon.exe -config C:\Program Files\SD-HAN\config.yaml"
sc.exe start sd-han
```

---

## 故障排除

### 常见问题

#### 1. WireGuard隧道无法建立

```bash
# 检查端口是否开放
ss -ulnp | grep 51820

# 检查防火墙
iptables -L -n | grep 51820

# 检查日志
journalctl -u sd-han-daemon -n 100

# 测试连通性
nc -uzv your-server 51820
```

#### 2. NAT穿透失败

```bash
# 检查NAT类型
# 在阿里云服务器上执行
nc -lup 51821

# 在客户端执行
nc -vu your-server 51821

# 如果双方都能收到数据，说明是FULL CONE
```

#### 3. 路由问题

```bash
# 查看路由表
ip route show

# 测试连通性
ping 10.10.170.2

# 跟踪路由
traceroute 10.10.170.2

# 检查WireGuard状态
wg show wg0
```

### 日志分析

```bash
# 实时查看日志
tail -f /var/log/sd-han.log

# 查看错误日志
grep -i error /var/log/sd-han.log

# 查看特定节点的日志
grep "pc-shanghai" /var/log/sd-han.log
```

---

## 监控和指标

### Prometheus指标

```python
# metrics.py

from prometheus_client import Counter, Gauge, Histogram

# 连接指标
peer_connections = Gauge('sd_lan_peer_connections',
                         'Number of connected peers',
                         ['node_id'])

direct_connections = Gauge('sd_lan_direct_connections',
                           'Number of direct P2P connections')

relay_connections = Gauge('sd_lan_relay_connections',
                          'Number of relayed connections')

# 带宽指标
bytes_sent = Counter('sd_lan_bytes_sent_total',
                     'Total bytes sent',
                     ['node_id', 'target_node'])

bytes_received = Counter('sd_lan_bytes_received_total',
                        'Total bytes received',
                        ['node_id', 'source_node'])

# 延迟指标
connection_latency = Histogram('sd_lan_connection_latency_seconds',
                                'P2P connection latency',
                                ['peer_id'],
                                buckets=[0.1, 0.5, 1, 2, 5, 10])
```

---

## 未来扩展

### 1. 计划功能

| 功能 | 优先级 | 说明 |
|------|--------|------|
| 自动带宽测试 | 高 | 测量各链路带宽，优化路由 |
| QoS管理 | 中 | 基于应用类型的流量优先级 |
| Web UI | 中 | 浏览器配置界面 |
| 移动端支持 | 低 | Android/iOS客户端 |

### 2. 潜在改进

- 基于BIRD的动态路由
- 多协调服务器高可用
- 流量压缩 (gzip/zstd)
- QoS和流量整形
- 完整的AAA (认证/授权/审计)

---

## 附录

### A. 相关项目

- [WireGuard](https://www.wireguard.com/) - 高性能加密隧道
- [Tailscale](https://tailscale.com/) - 商业SD-WAN解决方案
- [ZeroTier](https://www.zerotier.com/) - 软件定义网络平台
- [OpenZiti](https://openziti.io/) - 零信任网络

### B. 参考资料

- [WireGuard白皮书](https://www.wireguard.com/papers/wireguard.pdf)
- [UDP打洞技术](https://en.wikipedia.org/wiki/UDP_hole_punching)
- [NAT类型检测](https://github.com/HMBSbige/NatTypeStunner)

### C. 许可证

MIT License

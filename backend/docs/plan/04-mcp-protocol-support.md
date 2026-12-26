# MCP 协议支持设计方案

## 📋 目录
- [概述](#概述)
- [MCP 协议研究](#mcp-协议研究)
- [核心功能](#核心功能)
- [架构设计](#架构设计)
- [实现步骤](#实现步骤)
- [前端界面](#前端界面)

---

## 概述

### 什么是 MCP？

**MCP (Model Context Protocol)** 是 Anthropic 推出的开放标准，用于连接 AI 应用和外部数据源/工具。

**核心价值**：
- **标准化**：统一的工具发现和调用协议
- **安全性**：权限控制和授权机制
- **互操作性**：跨平台、跨语言的工具生态

### 目标

实现 MCP 协议支持，让用户可以：
1. **发现 MCP 服务器**：浏览可用的 MCP 工具
2. **连接 MCP 服务器**：配置和授权
3. **调用 MCP 工具**：在对话中使用外部工具
4. **管理权限**：控制工具访问权限

### 参考资源
1. **官方文档**：https://modelcontextprotocol.io/
2. **官方 SDK**：
   - Python: `mcp`
   - TypeScript: `@modelcontextprotocol/sdk`
3. **示例服务器**：
   - GitHub: `modelcontextprotocol/servers`
   - 包含：文件系统、数据库、天气等

---

## MCP 协议研究

### 1. 协议概览

**通信方式**：
```
Client (AI App) ←→ Server (Tool Provider)
     |                      |
     |-- Discovery -------->|
     |<-- Tools List -------|
     |                      |
     |-- Call Tool -------->|
     |<-- Result -----------|
```

**传输层**：
- **Stdio**：标准输入/输出（进程间通信）
- **HTTP/SSE**：Server-Sent Events（远程通信）
- **WebSocket**：双向通信（实时）

---

### 2. 核心概念

#### Server（服务器）
提供工具和资源的进程或服务。

```typescript
// MCP Server 示例
import { McpServer } from '@modelcontextprotocol/sdk';

const server = new McpServer({
  name: 'example-server',
  version: '1.0.0',
});

// 注册工具
server.tool({
  name: 'get_weather',
  description: 'Get weather for a location',
  inputSchema: {
    type: 'object',
    properties: {
      location: { type: 'string', description: 'City name' }
    },
    required: ['location']
  },
}, async (params) => {
  const weather = await fetchWeather(params.location);
  return { weather };
});

// 启动服务器
server.listen({ transport: 'stdio' });
```

---

#### Tool（工具）
Server 提供的可调用函数。

**Tool Schema**：
```json
{
  "name": "get_weather",
  "description": "Get current weather for a city",
  "inputSchema": {
    "type": "object",
    "properties": {
      "location": {
        "type": "string",
        "description": "City name, e.g. 'San Francisco'"
      },
      "unit": {
        "type": "string",
        "enum": ["celsius", "fahrenheit"],
        "default": "celsius"
      }
    },
    "required": ["location"]
  }
}
```

---

#### Resource（资源）
Server 提供的数据源（只读）。

```json
{
  "uri": "file:///path/to/document.txt",
  "name": "Document",
  "description": "A text document",
  "mimeType": "text/plain"
}
```

---

#### Prompt（提示词模板）
Server 提供的预定义提示词。

```json
{
  "name": "code_review",
  "description": "Review code for bugs",
  "arguments": [
    {
      "name": "code",
      "description": "The code to review",
      "required": true
    }
  ]
}
```

---

### 3. 通信协议

**JSON-RPC 2.0 格式**：

**请求**：
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/list",
  "params": {}
}
```

**响应**：
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "tools": [
      {
        "name": "get_weather",
        "description": "Get weather",
        "inputSchema": { ... }
      }
    ]
  }
}
```

**工具调用**：
```json
{
  "jsonrpc": "2.0",
  "id": 2,
  "method": "tools/call",
  "params": {
    "name": "get_weather",
    "arguments": {
      "location": "San Francisco"
    }
  }
}
```

---

### 4. 官方 SDK 使用

#### Python Client
```python
from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client

# 连接到 server
server_params = StdioServerParameters(
    command="python",
    args=["weather_server.py"],
)

async with stdio_client(server_params) as (read, write):
    async with ClientSession(read, write) as session:
        # 初始化
        await session.initialize()
        
        # 列出工具
        tools = await session.list_tools()
        print(f"Available tools: {[t.name for t in tools.tools]}")
        
        # 调用工具
        result = await session.call_tool(
            "get_weather",
            arguments={"location": "San Francisco"}
        )
        print(result.content)
```

---

#### TypeScript Client
```typescript
import { Client } from '@modelcontextprotocol/sdk/client/index.js';
import { StdioClientTransport } from '@modelcontextprotocol/sdk/client/stdio.js';

const transport = new StdioClientTransport({
  command: 'node',
  args: ['weather-server.js'],
});

const client = new Client({
  name: 'my-client',
  version: '1.0.0',
}, {
  capabilities: {},
});

await client.connect(transport);

// 列出工具
const { tools } = await client.listTools();

// 调用工具
const result = await client.callTool({
  name: 'get_weather',
  arguments: { location: 'San Francisco' },
});
```

---

## 核心功能

### 1. MCP 服务器管理

**功能**：
- 添加 MCP 服务器配置
- 启动/停止服务器进程
- 自动发现可用工具
- 健康检查

---

### 2. 工具发现与展示

**功能**：
- 列出所有可用工具
- 显示工具详细信息（描述、参数）
- 按分类/标签筛选工具
- 搜索工具

---

### 3. 工具调用

**功能**：
- 在对话中自动调用 MCP 工具
- 参数验证
- 错误处理和重试
- 结果格式化

---

### 4. 权限管理

**功能**：
- 用户授权工具访问
- 敏感操作需确认
- 记录工具使用日志
- 配额限制

---

## 架构设计

### 1. 整体架构

```
┌─────────────────────────────────────────┐
│ Frontend (React)                        │
│  - MCP Server 管理界面                  │
│  - 工具浏览器                           │
│  - 权限设置                             │
└──────────────┬──────────────────────────┘
               │ HTTP/REST API
┌──────────────▼──────────────────────────┐
│ Backend (Go)                            │
│  ┌────────────────────────────────────┐ │
│  │ MCP Manager                        │ │
│  │  - Server Lifecycle                │ │
│  │  - Connection Pool                 │ │
│  │  - Tool Registry                   │ │
│  └────────────────────────────────────┘ │
│  ┌────────────────────────────────────┐ │
│  │ MCP Client (per server)            │ │
│  │  - JSON-RPC Handler                │ │
│  │  - Transport (Stdio/HTTP/WS)       │ │
│  └────────────────────────────────────┘ │
└──────────────┬──────────────────────────┘
               │ Stdio/HTTP/WebSocket
┌──────────────▼──────────────────────────┐
│ MCP Servers (External Processes)        │
│  - Weather Server                       │
│  - Filesystem Server                    │
│  - Database Server                      │
│  - Custom Servers                       │
└─────────────────────────────────────────┘
```

---

### 2. 数据模型

#### MCP Server 配置表（mcp_servers）

```go
type MCPServer struct {
    ID              int64          `gorm:"primaryKey;autoIncrement"`
    UserID          string         `gorm:"type:varchar(64);index;not null"`
    
    // 基本信息
    Name            string         `gorm:"type:varchar(128);not null"`
    Description     string         `gorm:"type:text"`
    
    // 连接配置
    Transport       string         `gorm:"type:varchar(16);not null"` // "stdio", "http", "websocket"
    Command         string         `gorm:"type:varchar(256)"`         // stdio: 启动命令
    Args            datatypes.JSON `gorm:"type:json;default:'[]'"`    // stdio: 命令参数
    URL             string         `gorm:"type:varchar(512)"`         // http/ws: 服务器 URL
    
    // 认证
    AuthType        string         `gorm:"type:varchar(32)"`          // "none", "token", "oauth"
    AuthConfig      datatypes.JSON `gorm:"type:json"`                 // 认证配置
    
    // 状态
    Enabled         bool           `gorm:"not null;default:true"`
    Status          string         `gorm:"type:varchar(16)"`          // "stopped", "starting", "running", "error"
    LastError       string         `gorm:"type:text"`
    
    // 进程信息（stdio）
    ProcessID       int            `gorm:"default:0"`
    
    // 元数据
    Version         string         `gorm:"type:varchar(32)"`
    ToolCount       int            `gorm:"default:0"`
    
    // 时间
    CreatedAt       time.Time      `gorm:"not null"`
    UpdatedAt       time.Time      `gorm:"not null"`
    LastConnectedAt *time.Time
}
```

---

#### MCP Tool 注册表（mcp_tools）

```go
type MCPTool struct {
    ID              int64          `gorm:"primaryKey;autoIncrement"`
    ServerID        int64          `gorm:"index;not null"`
    
    // 工具信息
    Name            string         `gorm:"type:varchar(128);not null"`
    Description     string         `gorm:"type:text"`
    InputSchema     datatypes.JSON `gorm:"type:json;not null"`
    
    // 分类
    Category        string         `gorm:"type:varchar(32);index"`
    Tags            datatypes.JSON `gorm:"type:json;default:'[]'"`
    
    // 状态
    Enabled         bool           `gorm:"not null;default:true"`
    
    // 统计
    CallCount       int            `gorm:"default:0"`
    SuccessCount    int            `gorm:"default:0"`
    ErrorCount      int            `gorm:"default:0"`
    
    CreatedAt       time.Time      `gorm:"not null"`
    UpdatedAt       time.Time      `gorm:"not null"`
}
```

**复合索引**：`(server_id, name)`

---

#### MCP Tool 调用日志（mcp_tool_calls）

```go
type MCPToolCall struct {
    ID              int64          `gorm:"primaryKey;autoIncrement"`
    UserID          string         `gorm:"type:varchar(64);index;not null"`
    ServerID        int64          `gorm:"index;not null"`
    ToolName        string         `gorm:"type:varchar(128);not null"`
    
    // 调用上下文
    SessionID       string         `gorm:"type:varchar(36);index"`
    MessageID       int64          `gorm:"index"`
    
    // 请求
    Arguments       datatypes.JSON `gorm:"type:json"`
    
    // 响应
    Status          string         `gorm:"type:varchar(16);not null"` // "success", "error"
    Result          datatypes.JSON `gorm:"type:json"`
    ErrorMessage    string         `gorm:"type:text"`
    
    // 性能
    DurationMs      int            `gorm:"not null"`
    
    CreatedAt       time.Time      `gorm:"index;not null"`
}
```

---

### 3. Go 实现架构

#### MCP Manager
```go
// pkg/mcp/manager.go

type Manager struct {
    servers    map[int64]*ServerConnection
    mu         sync.RWMutex
    store      *store.Store
    logger     *log.Logger
}

func NewManager(store *store.Store) *Manager {
    return &Manager{
        servers: make(map[int64]*ServerConnection),
        store:   store,
    }
}

// StartServer 启动 MCP 服务器
func (m *Manager) StartServer(ctx context.Context, serverID int64) error {
    m.mu.Lock()
    defer m.mu.Unlock()
    
    // 检查是否已启动
    if _, exists := m.servers[serverID]; exists {
        return fmt.Errorf("server already running")
    }
    
    // 获取配置
    config, err := m.store.GetMCPServer(serverID)
    if err != nil {
        return err
    }
    
    // 创建连接
    conn, err := m.createConnection(ctx, config)
    if err != nil {
        return err
    }
    
    // 发现工具
    tools, err := conn.ListTools(ctx)
    if err != nil {
        conn.Close()
        return err
    }
    
    // 保存工具列表
    if err := m.syncTools(serverID, tools); err != nil {
        conn.Close()
        return err
    }
    
    m.servers[serverID] = conn
    
    // 更新状态
    _ = m.store.UpdateMCPServerStatus(serverID, "running", "")
    
    return nil
}

// StopServer 停止 MCP 服务器
func (m *Manager) StopServer(serverID int64) error {
    m.mu.Lock()
    defer m.mu.Unlock()
    
    conn, exists := m.servers[serverID]
    if !exists {
        return fmt.Errorf("server not running")
    }
    
    conn.Close()
    delete(m.servers, serverID)
    
    _ = m.store.UpdateMCPServerStatus(serverID, "stopped", "")
    
    return nil
}

// CallTool 调用 MCP 工具
func (m *Manager) CallTool(ctx context.Context, req ToolCallRequest) (*ToolCallResult, error) {
    m.mu.RLock()
    conn, exists := m.servers[req.ServerID]
    m.mu.RUnlock()
    
    if !exists {
        return nil, fmt.Errorf("server not connected")
    }
    
    startTime := time.Now()
    
    // 调用工具
    result, err := conn.CallTool(ctx, req.ToolName, req.Arguments)
    
    duration := time.Since(startTime)
    
    // 记录调用日志
    _ = m.logToolCall(req, result, err, duration)
    
    if err != nil {
        return nil, err
    }
    
    return result, nil
}
```

---

#### Server Connection（Stdio 实现）
```go
// pkg/mcp/stdio_connection.go

type StdioConnection struct {
    serverID  int64
    cmd       *exec.Cmd
    client    *jsonrpc.Client
    stdin     io.WriteCloser
    stdout    io.ReadCloser
    stderr    io.ReadCloser
    logger    *log.Logger
}

func NewStdioConnection(ctx context.Context, config *models.MCPServer) (*StdioConnection, error) {
    // 启动子进程
    cmd := exec.CommandContext(ctx, config.Command, parseArgs(config.Args)...)
    
    stdin, _ := cmd.StdinPipe()
    stdout, _ := cmd.StdoutPipe()
    stderr, _ := cmd.StderrPipe()
    
    if err := cmd.Start(); err != nil {
        return nil, fmt.Errorf("failed to start server: %w", err)
    }
    
    // 创建 JSON-RPC 客户端
    client := jsonrpc.NewClient(stdout, stdin)
    
    conn := &StdioConnection{
        serverID: config.ID,
        cmd:      cmd,
        client:   client,
        stdin:    stdin,
        stdout:   stdout,
        stderr:   stderr,
    }
    
    // 初始化握手
    if err := conn.initialize(ctx); err != nil {
        cmd.Process.Kill()
        return nil, err
    }
    
    return conn, nil
}

func (c *StdioConnection) initialize(ctx context.Context) error {
    var result map[string]interface{}
    err := c.client.Call(ctx, "initialize", map[string]interface{}{
        "protocolVersion": "2024-11-05",
        "clientInfo": map[string]string{
            "name":    "assistant",
            "version": "1.0.0",
        },
    }, &result)
    
    return err
}

func (c *StdioConnection) ListTools(ctx context.Context) ([]*MCPTool, error) {
    var result struct {
        Tools []struct {
            Name        string                 `json:"name"`
            Description string                 `json:"description"`
            InputSchema map[string]interface{} `json:"inputSchema"`
        } `json:"tools"`
    }
    
    err := c.client.Call(ctx, "tools/list", nil, &result)
    if err != nil {
        return nil, err
    }
    
    var tools []*MCPTool
    for _, t := range result.Tools {
        schema, _ := json.Marshal(t.InputSchema)
        tools = append(tools, &MCPTool{
            Name:        t.Name,
            Description: t.Description,
            InputSchema: schema,
        })
    }
    
    return tools, nil
}

func (c *StdioConnection) CallTool(ctx context.Context, name string, arguments map[string]interface{}) (*ToolCallResult, error) {
    var result struct {
        Content []struct {
            Type string `json:"type"`
            Text string `json:"text,omitempty"`
        } `json:"content"`
    }
    
    err := c.client.Call(ctx, "tools/call", map[string]interface{}{
        "name":      name,
        "arguments": arguments,
    }, &result)
    
    if err != nil {
        return nil, err
    }
    
    return &ToolCallResult{
        Content: result.Content,
    }, nil
}

func (c *StdioConnection) Close() error {
    c.stdin.Close()
    c.stdout.Close()
    c.stderr.Close()
    
    if c.cmd.Process != nil {
        return c.cmd.Process.Kill()
    }
    
    return nil
}
```

---

#### JSON-RPC Client
```go
// pkg/mcp/jsonrpc.go

type Client struct {
    reader io.Reader
    writer io.Writer
    mu     sync.Mutex
    nextID int64
}

func NewClient(reader io.Reader, writer io.Writer) *Client {
    return &Client{
        reader: reader,
        writer: writer,
        nextID: 1,
    }
}

func (c *Client) Call(ctx context.Context, method string, params, result interface{}) error {
    c.mu.Lock()
    id := c.nextID
    c.nextID++
    c.mu.Unlock()
    
    // 构造请求
    request := map[string]interface{}{
        "jsonrpc": "2.0",
        "id":      id,
        "method":  method,
        "params":  params,
    }
    
    // 发送请求
    requestBytes, _ := json.Marshal(request)
    _, err := c.writer.Write(append(requestBytes, '\n'))
    if err != nil {
        return err
    }
    
    // 读取响应
    scanner := bufio.NewScanner(c.reader)
    if !scanner.Scan() {
        return fmt.Errorf("failed to read response")
    }
    
    var response struct {
        JSONRPC string          `json:"jsonrpc"`
        ID      int64           `json:"id"`
        Result  json.RawMessage `json:"result"`
        Error   *struct {
            Code    int    `json:"code"`
            Message string `json:"message"`
        } `json:"error"`
    }
    
    if err := json.Unmarshal(scanner.Bytes(), &response); err != nil {
        return err
    }
    
    if response.Error != nil {
        return fmt.Errorf("RPC error %d: %s", response.Error.Code, response.Error.Message)
    }
    
    return json.Unmarshal(response.Result, result)
}
```

---

## 实现步骤

### Phase 1: 核心协议实现（3-4 天）

#### 1. JSON-RPC 客户端
- 实现 JSON-RPC 2.0 协议
- Stdio 传输层
- HTTP 传输层（可选）

#### 2. MCP Manager
- 服务器生命周期管理
- 连接池
- 工具注册表

#### 3. 数据模型
- 创建 3 张表的 migration
- Store 层实现

---

### Phase 2: Service 层（2-3 天）

#### 1. MCP Service
```go
// internal/services/mcp_service.go

type MCPService struct {
    manager *mcp.Manager
    store   *store.Store
}

// AddServer 添加 MCP 服务器
func (s *MCPService) AddServer(ctx context.Context, req AddServerRequest) (*models.MCPServer, error)

// ListServers 列出用户的 MCP 服务器
func (s *MCPService) ListServers(ctx context.Context, userID string) ([]*models.MCPServer, error)

// StartServer 启动服务器
func (s *MCPService) StartServer(ctx context.Context, serverID int64) error

// StopServer 停止服务器
func (s *MCPService) StopServer(ctx context.Context, serverID int64) error

// ListTools 列出服务器的工具
func (s *MCPService) ListTools(ctx context.Context, serverID int64) ([]*models.MCPTool, error)

// CallTool 调用工具
func (s *MCPService) CallTool(ctx context.Context, req ToolCallRequest) (*ToolCallResult, error)
```

---

### Phase 3: API 实现（2 天）

见下节 API 设计。

---

### Phase 4: 集成到对话流程（2-3 天）

#### 1. 修改 ChatService
```go
// internal/services/chat_service.go

func (s *ChatService) StreamChatCompletion(ctx context.Context, req ChatCompletionRequest) error {
    // 1. 获取可用工具（包括 MCP 工具）
    availableTools := s.getAvailableTools(ctx, req.UserID)
    
    // 2. 调用 LLM（带工具列表）
    response, err := s.llmClient.StreamCompletion(ctx, llm.CompletionRequest{
        Messages: req.Messages,
        Tools:    availableTools,
        Stream:   true,
    })
    
    // 3. 处理工具调用
    for chunk := range response.Stream {
        if chunk.ToolCall != nil {
            // 判断是否为 MCP 工具
            if isMCPTool(chunk.ToolCall.Name) {
                result, err := s.mcpService.CallTool(ctx, mcp.ToolCallRequest{
                    ServerID:  getServerID(chunk.ToolCall.Name),
                    ToolName:  getToolName(chunk.ToolCall.Name),
                    Arguments: chunk.ToolCall.Arguments,
                })
                
                // 将结果返回给 LLM
                // ...
            }
        }
    }
}

func (s *ChatService) getAvailableTools(ctx context.Context, userID string) []llm.Tool {
    var tools []llm.Tool
    
    // 1. 内置工具
    tools = append(tools, s.getBuiltinTools()...)
    
    // 2. MCP 工具
    mcpServers, _ := s.mcpService.ListServers(ctx, userID)
    for _, server := range mcpServers {
        if server.Status == "running" {
            mcpTools, _ := s.mcpService.ListTools(ctx, server.ID)
            for _, tool := range mcpTools {
                tools = append(tools, llm.Tool{
                    Name:        fmt.Sprintf("mcp_%d_%s", server.ID, tool.Name),
                    Description: tool.Description,
                    Parameters:  tool.InputSchema,
                })
            }
        }
    }
    
    return tools
}
```

---

### Phase 5: 前端实现（3-4 天）

见下节。

---

## API 设计

### 1. 添加 MCP 服务器

```
POST /api/v1/mcp/servers

Body:
{
  "name": "Weather Server",
  "description": "Get weather information",
  "transport": "stdio",
  "command": "python",
  "args": ["-m", "weather_server"],
  "auth_type": "none"
}

Response:
{
  "id": 1,
  "name": "Weather Server",
  "status": "stopped",
  "enabled": true
}
```

---

### 2. 列出 MCP 服务器

```
GET /api/v1/mcp/servers

Response:
{
  "servers": [
    {
      "id": 1,
      "name": "Weather Server",
      "description": "Get weather information",
      "transport": "stdio",
      "status": "running",
      "enabled": true,
      "tool_count": 3,
      "last_connected_at": "2024-01-20T10:00:00Z"
    }
  ]
}
```

---

### 3. 启动/停止服务器

```
POST /api/v1/mcp/servers/:server_id/start

Response:
{
  "success": true,
  "status": "running"
}
```

```
POST /api/v1/mcp/servers/:server_id/stop

Response:
{
  "success": true,
  "status": "stopped"
}
```

---

### 4. 列出工具

```
GET /api/v1/mcp/servers/:server_id/tools

Response:
{
  "tools": [
    {
      "id": 1,
      "name": "get_weather",
      "description": "Get current weather",
      "input_schema": {
        "type": "object",
        "properties": {
          "location": {"type": "string"}
        },
        "required": ["location"]
      },
      "enabled": true,
      "call_count": 10,
      "success_count": 9
    }
  ]
}
```

---

### 5. 手动调用工具（测试）

```
POST /api/v1/mcp/tools/call

Body:
{
  "server_id": 1,
  "tool_name": "get_weather",
  "arguments": {
    "location": "San Francisco"
  }
}

Response:
{
  "result": {
    "content": [
      {
        "type": "text",
        "text": "Weather in San Francisco: Sunny, 72°F"
      }
    ]
  },
  "duration_ms": 123
}
```

---

## 前端界面

### 1. MCP 服务器管理页面

**路径**: `frontend/src/pages/mcp/MCPPage.tsx`

**布局**：
```
┌─────────────────────────────────────────┐
│ MCP 服务器                               │
├─────────────────────────────────────────┤
│ [+ 添加服务器]                          │
├─────────────────────────────────────────┤
│ 📦 Weather Server              [运行中] │
│    工具: 3 | 最后连接: 10:00            │
│    [停止] [查看工具] [编辑] [删除]      │
├─────────────────────────────────────────┤
│ 📦 Filesystem Server           [已停止] │
│    工具: 5 | 最后连接: 昨天             │
│    [启动] [查看工具] [编辑] [删除]      │
└─────────────────────────────────────────┘
```

**核心组件**：
```tsx
const MCPPage: React.FC = () => {
  const { data: servers, refetch } = useQuery(
    ['mcp-servers'],
    () => api.get('/api/v1/mcp/servers')
  );
  
  const startMutation = useMutation(
    (serverId: number) => api.post(`/api/v1/mcp/servers/${serverId}/start`),
    { onSuccess: () => refetch() }
  );
  
  return (
    <div>
      <Button onClick={() => setAddModalVisible(true)}>
        添加服务器
      </Button>
      
      {servers?.map(server => (
        <ServerCard 
          key={server.id}
          server={server}
          onStart={() => startMutation.mutate(server.id)}
          onStop={() => stopMutation.mutate(server.id)}
        />
      ))}
    </div>
  );
};
```

---

### 2. 工具浏览器

```tsx
const MCPToolBrowser: React.FC<{serverId: number}> = ({serverId}) => {
  const { data: tools } = useQuery(
    ['mcp-tools', serverId],
    () => api.get(`/api/v1/mcp/servers/${serverId}/tools`)
  );
  
  return (
    <List
      dataSource={tools}
      renderItem={tool => (
        <List.Item
          actions={[
            <Button onClick={() => testTool(tool)}>测试</Button>,
            <Switch checked={tool.enabled} onChange={(checked) => toggleTool(tool.id, checked)} />
          ]}
        >
          <List.Item.Meta
            title={tool.name}
            description={tool.description}
          />
          <div>
            <Tag>调用: {tool.call_count}</Tag>
            <Tag>成功率: {((tool.success_count / tool.call_count) * 100).toFixed(0)}%</Tag>
          </div>
        </List.Item>
      )}
    />
  );
};
```

---

## 总结

### 核心设计要点

1. **标准协议**：完整实现 MCP 协议
2. **进程管理**：可靠的子进程生命周期管理
3. **工具发现**：自动发现和注册工具
4. **权限控制**：用户授权和日志记录
5. **易于集成**：无缝融入现有对话流程

### 预期效果

- **生态扩展**：接入 MCP 生态的海量工具
- **标准化**：统一的工具接口
- **用户友好**：可视化管理和配置
- **安全可控**：完整的权限和日志系统

### 后续优化

1. **工具市场**：浏览和安装社区工具
2. **远程服务器**：支持 HTTP/WebSocket 传输
3. **工具组合**：多个工具串联执行
4. **性能优化**：连接池、缓存优化

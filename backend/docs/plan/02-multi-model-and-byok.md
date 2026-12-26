# 多模型管理与 BYOK 设计方案

## 📋 目录
- [概述](#概述)
- [主流方案研究](#主流方案研究)
- [核心功能](#核心功能)
- [数据模型设计](#数据模型设计)
- [API 设计](#api-设计)
- [实现步骤](#实现步骤)
- [前端界面](#前端界面)

---

## 概述

### 目标
实现灵活的多模型管理系统，支持：
1. **平台提供默认模型**：有配额限制
2. **用户自带 API Key (BYOK)**：无限制或自定义配额
3. **多 Provider 支持**：OpenAI、Anthropic、Azure、本地模型等
4. **模型能力标注**：长度、速度、价格等
5. **智能模型选择**：根据任务自动推荐

### 参考项目
1. **Dify** - 企业级多模型管理
   - GitHub: `langgenius/dify`
   - 源码：`api/core/model_runtime/`
   
2. **Open WebUI** - 社区版多模型切换
   - GitHub: `open-webui/open-webui`
   - 源码：`backend/apps/ollama/`

3. **BerriAI/litellm** - 统一 LLM 接口
   - GitHub: `BerriAI/litellm`
   - 100+ 模型统一接口

4. **FastGPT** - 国内多模型实现
   - GitHub: `labring/FastGPT`
   - 源码：`packages/service/core/ai/`

---

## 主流方案研究

### 1. Dify 的多模型架构

**核心设计**：
```python
# 1. Provider 抽象层
class ModelProvider(ABC):
    @abstractmethod
    def get_models(self) -> List[AIModel]:
        """返回该 provider 支持的模型列表"""
    
    @abstractmethod
    def invoke(self, model: str, credentials: dict, **kwargs):
        """调用模型"""

# 2. 凭证管理
class ProviderCredentials:
    provider: str           # "openai", "anthropic"
    credentials_type: str   # "system" | "user"
    credentials: dict       # {"api_key": "sk-xxx"}
    quota: Optional[Quota]  # 配额（仅 system 类型）

# 3. 模型配置
class ModelConfig:
    provider: str
    model: str
    model_type: str         # "llm", "text-embedding", "rerank"
    features: List[str]     # ["function_call", "vision"]
    max_tokens: int
    support_streaming: bool
    pricing: ModelPricing
```

**使用流程**：
```python
# 1. 用户选择模型
model_instance = ModelFactory.get_model(
    provider="openai",
    model="gpt-4o",
    credentials=user_credentials or system_credentials
)

# 2. 检查配额（仅 system 凭证）
if credentials.credentials_type == "system":
    quota_manager.check_and_reserve(user_id, model, estimated_tokens)

# 3. 调用模型
response = model_instance.invoke(messages, **params)

# 4. 记录用量（仅 system 凭证）
if credentials.credentials_type == "system":
    usage_tracker.record(user_id, model, response.usage)
```

**优点**：
- Provider 层隔离，易于扩展
- 凭证类型明确（system/user）
- 配额管理清晰

---

### 2. litellm 的统一接口

**核心设计**：
```python
# 统一接口包装 100+ 模型
response = litellm.completion(
    model="gpt-4",          # 或 "claude-3-opus", "gemini-pro"
    messages=[...],
    api_key=api_key,
    api_base=api_base,      # 可选：自定义端点
    temperature=0.7,
)

# 自动转换
litellm.completion(
    model="azure/gpt-4",    # Azure OpenAI
    messages=[...],
    api_key=os.getenv("AZURE_API_KEY"),
    api_base="https://xxx.openai.azure.com",
    api_version="2024-02-01",
)
```

**模型标识规范**：
```
openai/gpt-4o
anthropic/claude-3-opus
azure/gpt-4
ollama/llama2
huggingface/mistral-7b
```

**优点**：
- 一行代码切换模型
- 自动处理请求格式差异
- 支持本地模型

---

### 3. Open WebUI 的用户配置

**用户级模型设置**：
```python
# 每个用户可配置多个 provider
class UserModelConfig:
    user_id: str
    configs: List[ModelEndpoint]

class ModelEndpoint:
    name: str               # 用户自定义名称，如 "我的 GPT-4"
    provider: str           # "openai", "ollama"
    base_url: str
    api_key: str
    models: List[str]       # 可用模型列表
    enabled: bool
```

**前端模型选择器**：
```tsx
<ModelSelector>
  <optgroup label="平台提供">
    <option value="system:gpt-3.5">GPT-3.5 (有限额)</option>
    <option value="system:gpt-4o-mini">GPT-4o Mini (有限额)</option>
  </optgroup>
  
  <optgroup label="我的模型">
    <option value="user:my-gpt4">我的 GPT-4 (无限制)</option>
    <option value="user:my-claude">我的 Claude (无限制)</option>
  </optgroup>
  
  <optgroup label="本地模型">
    <option value="ollama:llama2">Llama 2 (本地)</option>
  </optgroup>
</ModelSelector>
```

---

### 4. FastGPT 的模型能力标注

**能力矩阵**：
```typescript
interface ModelCapability {
  model: string;
  maxTokens: number;
  maxTemperature: number;
  
  // 功能支持
  supportFunctionCall: boolean;
  supportVision: boolean;
  supportSystemMessage: boolean;
  
  // 性能指标
  speed: 'fast' | 'medium' | 'slow';
  quality: 'high' | 'medium' | 'low';
  
  // 适用场景
  bestFor: string[];  // ['chat', 'long-context', 'code']
  
  // 定价
  pricing: {
    input: number;
    output: number;
    currency: string;
  };
}

// 示例
const GPT4O: ModelCapability = {
  model: "gpt-4o",
  maxTokens: 128000,
  supportFunctionCall: true,
  supportVision: true,
  speed: 'fast',
  quality: 'high',
  bestFor: ['chat', 'vision', 'reasoning'],
  pricing: { input: 5, output: 15, currency: 'USD' }
};
```

**智能推荐**：
```typescript
function recommendModel(task: Task): string {
  if (task.requiresVision) {
    return "gpt-4o";  // 或 claude-3-opus
  }
  
  if (task.requiresLongContext) {
    return "claude-3-opus";  // 200k context
  }
  
  if (task.requiresSpeed && !task.requiresHighQuality) {
    return "gpt-4o-mini";
  }
  
  return "gpt-4o";  // 默认
}
```

---

## 核心功能

### 1. 多 Provider 支持

**支持的 Provider**：

| Provider | 类型 | 认证方式 | 优先级 |
|----------|------|---------|--------|
| OpenAI | 商业 | API Key | P0 |
| Anthropic | 商业 | API Key | P0 |
| Azure OpenAI | 商业 | API Key + Endpoint | P1 |
| Google (Gemini) | 商业 | API Key | P1 |
| Ollama | 本地 | 无需认证 | P1 |
| LM Studio | 本地 | 无需认证 | P2 |
| 国内厂商 (通义/文心) | 商业 | API Key | P2 |

---

### 2. BYOK (Bring Your Own Key)

**两种凭证类型**：

**系统凭证（平台提供）**：
- 有配额限制
- 统一计费
- 对用户透明
- 适合免费/试用用户

**用户凭证（BYOK）**：
- 无配额限制（或自定义）
- 用户自己承担成本
- 完全控制
- 适合重度用户

---

### 3. 模型能力管理

**能力字段**：
```go
type ModelCapability struct {
    ModelID              string   `json:"model_id"`
    Provider             string   `json:"provider"`
    DisplayName          string   `json:"display_name"`
    
    // Token 限制
    MaxContextTokens     int      `json:"max_context_tokens"`
    MaxOutputTokens      int      `json:"max_output_tokens"`
    
    // 功能支持
    SupportFunctionCall  bool     `json:"support_function_call"`
    SupportVision        bool     `json:"support_vision"`
    SupportStreaming     bool     `json:"support_streaming"`
    SupportSystemMessage bool     `json:"support_system_message"`
    
    // 性能标注
    Speed                string   `json:"speed"`  // "fast", "medium", "slow"
    Quality              string   `json:"quality"` // "high", "medium", "low"
    
    // 适用场景
    BestFor              []string `json:"best_for"`
    
    // 定价
    InputPricePer1M      float64  `json:"input_price_per_1m"`
    OutputPricePer1M     float64  `json:"output_price_per_1m"`
    
    // 可用性
    Enabled              bool     `json:"enabled"`
    AvailableForFree     bool     `json:"available_for_free"`
}
```

---

### 4. 智能模型选择

**根据场景推荐**：
```go
type TaskRequirement struct {
    RequiresVision       bool
    RequiresLongContext  bool
    RequiresFunctionCall bool
    RequiresSpeed        bool
    MaxBudget            float64
}

func RecommendModel(req TaskRequirement, userModels []string) string {
    // 根据需求过滤可用模型
    candidates := filterModels(req)
    
    // 按优先级排序
    sort.Slice(candidates, func(i, j int) bool {
        return scoreModel(candidates[i], req) > scoreModel(candidates[j], req)
    })
    
    return candidates[0].ModelID
}
```

---

## 数据模型设计

### 1. Provider 配置表（model_providers）

```go
type ModelProvider struct {
    ID              int64     `gorm:"primaryKey;autoIncrement"`
    Provider        string    `gorm:"type:varchar(32);uniqueIndex;not null"` // "openai"
    DisplayName     string    `gorm:"type:varchar(64);not null"`             // "OpenAI"
    
    // 配置
    BaseURL         string    `gorm:"type:varchar(256)"`
    RequiresAuth    bool      `gorm:"not null;default:true"`
    AuthType        string    `gorm:"type:varchar(16)"`  // "api_key", "oauth"
    
    // 状态
    Enabled         bool      `gorm:"not null;default:true"`
    
    // 系统凭证（可选）
    SystemAPIKey    string    `gorm:"type:text"`  // 加密存储
    
    CreatedAt       time.Time `gorm:"not null"`
    UpdatedAt       time.Time `gorm:"not null"`
}
```

---

### 2. 模型能力表（model_capabilities）

```go
type ModelCapability struct {
    ID                   int64     `gorm:"primaryKey;autoIncrement"`
    Provider             string    `gorm:"type:varchar(32);not null;index"`
    ModelID              string    `gorm:"type:varchar(64);not null;index"`
    DisplayName          string    `gorm:"type:varchar(128);not null"`
    
    // Token 限制
    MaxContextTokens     int       `gorm:"not null"`
    MaxOutputTokens      int       `gorm:"not null"`
    
    // 功能支持
    SupportFunctionCall  bool      `gorm:"not null;default:false"`
    SupportVision        bool      `gorm:"not null;default:false"`
    SupportStreaming     bool      `gorm:"not null;default:true"`
    SupportSystemMessage bool      `gorm:"not null;default:true"`
    
    // 性能标注
    Speed                string    `gorm:"type:varchar(16)"`  // "fast", "medium", "slow"
    Quality              string    `gorm:"type:varchar(16)"`  // "high", "medium", "low"
    
    // 适用场景（JSON 数组）
    BestFor              datatypes.JSON `gorm:"type:json;default:'[]'"`
    
    // 定价
    InputPricePer1M      float64   `gorm:"type:double precision"`
    OutputPricePer1M     float64   `gorm:"type:double precision"`
    Currency             string    `gorm:"type:varchar(8);default:'USD'"`
    
    // 可用性
    Enabled              bool      `gorm:"not null;default:true"`
    AvailableForFree     bool      `gorm:"not null;default:false"`
    
    // 元数据
    Description          string    `gorm:"type:text"`
    ReleaseDate          *time.Time
    
    CreatedAt            time.Time `gorm:"not null"`
    UpdatedAt            time.Time `gorm:"not null"`
}
```

**唯一约束**：`(provider, model_id)`

---

### 3. 用户 API Key 表（user_api_keys）

```go
type UserAPIKey struct {
    ID              int64     `gorm:"primaryKey;autoIncrement"`
    UserID          string    `gorm:"type:varchar(64);not null;index"`
    
    // Provider 信息
    Provider        string    `gorm:"type:varchar(32);not null"`
    Name            string    `gorm:"type:varchar(64)"`  // 用户自定义名称
    
    // 凭证（加密存储）
    APIKey          string    `gorm:"type:text;not null"`
    APIBase         string    `gorm:"type:varchar(256)"`  // 可选，自定义端点
    
    // 额外配置（JSON）
    ExtraConfig     datatypes.JSON `gorm:"type:json;default:'{}'"`
    
    // 可用模型（JSON 数组，空表示全部）
    AllowedModels   datatypes.JSON `gorm:"type:json;default:'[]'"`
    
    // 配额（可选，覆盖默认）
    CustomQuota     *datatypes.JSON `gorm:"type:json"`
    
    // 状态
    Enabled         bool      `gorm:"not null;default:true"`
    
    // 验证
    LastValidated   *time.Time
    ValidationError string    `gorm:"type:text"`
    
    CreatedAt       time.Time `gorm:"not null"`
    UpdatedAt       time.Time `gorm:"not null"`
}
```

**复合索引**：`(user_id, provider, enabled)`

---

### 4. 用户默认模型配置表（user_model_preferences）

```go
type UserModelPreference struct {
    UserID                string    `gorm:"type:varchar(64);primaryKey"`
    
    // 默认模型
    DefaultChatModel      string    `gorm:"type:varchar(64)"`
    DefaultEmbeddingModel string    `gorm:"type:varchar(64)"`
    
    // 凭证来源优先级
    PreferUserKeys        bool      `gorm:"not null;default:true"`  // true=优先用户 key
    
    // 场景特定模型
    VisionModel           string    `gorm:"type:varchar(64)"`
    LongContextModel      string    `gorm:"type:varchar(64)"`
    FastModel             string    `gorm:"type:varchar(64)"`
    
    UpdatedAt             time.Time `gorm:"not null"`
}
```

---

## API 设计

### 1. 获取可用模型列表

```
GET /api/v1/models

Query:
  - type: string (optional) - "chat", "embedding", "rerank"
  - include_system: bool (default: true) - 包含平台提供的模型
  - include_user: bool (default: true) - 包含用户自己的模型

Response:
{
  "models": [
    {
      "id": "openai/gpt-4o",
      "provider": "openai",
      "display_name": "GPT-4o",
      "credentials_type": "system",
      "has_quota": true,
      "remaining_quota": {
        "daily_requests": 950,
        "monthly_budget_usd": 7.5
      },
      "capabilities": {
        "max_context_tokens": 128000,
        "support_function_call": true,
        "support_vision": true,
        "speed": "fast",
        "quality": "high"
      },
      "pricing": {
        "input_per_1m": 5.0,
        "output_per_1m": 15.0,
        "currency": "USD"
      }
    },
    {
      "id": "user:my-gpt4",
      "provider": "openai",
      "display_name": "我的 GPT-4",
      "credentials_type": "user",
      "has_quota": false,
      "user_key_id": 123,
      "capabilities": { ... }
    }
  ]
}
```

---

### 2. 添加用户 API Key

```
POST /api/v1/models/keys

Body:
{
  "provider": "openai",
  "name": "我的 OpenAI Key",
  "api_key": "sk-xxxxxxxxxxxxxxxx",
  "api_base": "https://api.openai.com/v1",  // optional
  "allowed_models": ["gpt-4o", "gpt-4"],    // optional, 空=全部
  "custom_quota": {                          // optional
    "daily_requests": 10000,
    "monthly_budget_usd": 100
  }
}

Response:
{
  "id": 123,
  "provider": "openai",
  "name": "我的 OpenAI Key",
  "enabled": true,
  "validation_status": "pending"  // "pending", "valid", "invalid"
}
```

---

### 3. 验证 API Key

```
POST /api/v1/models/keys/:key_id/validate

Response:
{
  "valid": true,
  "available_models": ["gpt-4o", "gpt-4", "gpt-3.5-turbo"],
  "error": null
}
```

**验证逻辑**：
```go
func (s *ModelService) ValidateAPIKey(ctx context.Context, keyID int64) (*ValidationResult, error) {
    key, err := s.store.GetUserAPIKey(keyID)
    if err != nil {
        return nil, err
    }
    
    // 调用 provider 的 models 接口测试
    client := s.getClient(key.Provider, key.APIKey, key.APIBase)
    models, err := client.ListModels(ctx)
    if err != nil {
        return &ValidationResult{
            Valid: false,
            Error: err.Error(),
        }, nil
    }
    
    // 更新验证状态
    now := time.Now()
    _ = s.store.UpdateAPIKeyValidation(keyID, &now, "")
    
    return &ValidationResult{
        Valid: true,
        AvailableModels: models,
    }, nil
}
```

---

### 4. 更新模型偏好

```
PUT /api/v1/models/preferences

Body:
{
  "default_chat_model": "openai/gpt-4o",
  "prefer_user_keys": true,
  "vision_model": "openai/gpt-4o",
  "fast_model": "openai/gpt-4o-mini"
}

Response:
{
  "success": true
}
```

---

### 5. 智能推荐模型

```
POST /api/v1/models/recommend

Body:
{
  "task": {
    "requires_vision": false,
    "requires_long_context": false,
    "requires_function_call": true,
    "requires_speed": true,
    "max_budget_per_request": 0.01
  }
}

Response:
{
  "recommended_model": "openai/gpt-4o-mini",
  "reason": "快速响应，支持函数调用，成本低",
  "alternatives": [
    {
      "model": "openai/gpt-4o",
      "reason": "质量更高，但成本稍高"
    }
  ]
}
```

---

## 实现步骤

### Phase 1: 基础架构（2-3 天）

#### 1. 数据模型
```bash
# 创建 migration
go run cmd/migrate/main.go create add_model_management_tables

# 编写 migration
# - model_providers
# - model_capabilities
# - user_api_keys
# - user_model_preferences

# 执行 migration
make migrate-up
```

#### 2. Provider 抽象层
```go
// pkg/llm/provider.go

type Provider interface {
    // 获取 provider 名称
    Name() string
    
    // 列出可用模型
    ListModels(ctx context.Context, credentials Credentials) ([]string, error)
    
    // 创建聊天客户端
    NewChatClient(credentials Credentials) (ChatClient, error)
    
    // 创建 Embedding 客户端
    NewEmbeddingClient(credentials Credentials) (EmbeddingClient, error)
    
    // 验证凭证
    ValidateCredentials(ctx context.Context, credentials Credentials) error
}

type Credentials struct {
    Type       string            // "system" | "user"
    APIKey     string
    APIBase    string
    ExtraConfig map[string]any
}

// 实现各 provider
type OpenAIProvider struct{}
type AnthropicProvider struct{}
type AzureProvider struct{}
```

#### 3. 模型注册表
```go
// pkg/llm/registry.go

var providerRegistry = map[string]Provider{
    "openai":    &OpenAIProvider{},
    "anthropic": &AnthropicProvider{},
    "azure":     &AzureProvider{},
}

func RegisterProvider(name string, provider Provider) {
    providerRegistry[name] = provider
}

func GetProvider(name string) (Provider, error) {
    p, ok := providerRegistry[name]
    if !ok {
        return nil, fmt.Errorf("unknown provider: %s", name)
    }
    return p, nil
}
```

---

### Phase 2: 凭证管理（2-3 天）

#### 1. 凭证加密
```go
// internal/crypto/crypto.go

// 使用 AES-256-GCM 加密 API Key
func EncryptAPIKey(plaintext, masterKey string) (string, error) {
    block, err := aes.NewCipher([]byte(masterKey))
    if err != nil {
        return "", err
    }
    
    gcm, err := cipher.NewGCM(block)
    if err != nil {
        return "", err
    }
    
    nonce := make([]byte, gcm.NonceSize())
    if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
        return "", err
    }
    
    ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
    return base64.StdEncoding.EncodeToString(ciphertext), nil
}

func DecryptAPIKey(ciphertext, masterKey string) (string, error) {
    // 解密实现
}
```

**配置**：
```yaml
# config.yaml
security:
  master_key: "${MASTER_KEY}"  # 从环境变量读取，32 字节
```

#### 2. Store 层实现
```go
// internal/store/model_management.go

type ModelManagementStoreMixin struct{}

// 添加用户 API Key
func (s *Store) CreateUserAPIKey(key *models.UserAPIKey) error {
    // 加密 API Key
    encrypted, err := crypto.EncryptAPIKey(key.APIKey, s.masterKey)
    if err != nil {
        return err
    }
    key.APIKey = encrypted
    
    return s.db.Create(key).Error
}

// 获取用户 API Key（解密）
func (s *Store) GetUserAPIKey(keyID int64) (*models.UserAPIKey, error) {
    var key models.UserAPIKey
    err := s.db.First(&key, keyID).Error
    if err != nil {
        return nil, err
    }
    
    // 解密
    decrypted, err := crypto.DecryptAPIKey(key.APIKey, s.masterKey)
    if err != nil {
        return nil, err
    }
    key.APIKey = decrypted
    
    return &key, nil
}

// 列出用户的 API Keys（不返回明文）
func (s *Store) ListUserAPIKeys(userID string) ([]*models.UserAPIKey, error) {
    var keys []*models.UserAPIKey
    err := s.db.Where("user_id = ? AND enabled = ?", userID, true).
        Find(&keys).Error
    if err != nil {
        return nil, err
    }
    
    // 隐藏 API Key
    for _, k := range keys {
        k.APIKey = maskAPIKey(k.APIKey)
    }
    
    return keys, nil
}

func maskAPIKey(key string) string {
    if len(key) <= 8 {
        return "****"
    }
    return key[:4] + "****" + key[len(key)-4:]
}
```

---

### Phase 3: 模型选择逻辑（2-3 天）

#### 1. Service 层
```go
// internal/services/model_service.go

type ModelService struct {
    store       *store.Store
    billing     *BillingService
    redis       *redis.Client
}

// GetAvailableModels 获取用户可用的模型列表
func (s *ModelService) GetAvailableModels(ctx context.Context, userID string, modelType string) ([]*AvailableModel, error) {
    var models []*AvailableModel
    
    // 1. 获取系统提供的模型
    systemModels, err := s.store.ListSystemModels(modelType)
    if err != nil {
        return nil, err
    }
    
    for _, m := range systemModels {
        // 检查配额
        quota, _ := s.billing.GetCurrentQuota(ctx, userID)
        
        models = append(models, &AvailableModel{
            ID:              fmt.Sprintf("system:%s/%s", m.Provider, m.ModelID),
            Provider:        m.Provider,
            DisplayName:     m.DisplayName,
            CredentialsType: "system",
            HasQuota:        true,
            RemainingQuota:  quota,
            Capabilities:    m,
        })
    }
    
    // 2. 获取用户自己的 API Keys
    userKeys, err := s.store.ListUserAPIKeys(userID)
    if err != nil {
        return nil, err
    }
    
    for _, key := range userKeys {
        keyModels, err := s.getModelsForUserKey(ctx, key)
        if err != nil {
            continue
        }
        
        for _, m := range keyModels {
            models = append(models, &AvailableModel{
                ID:              fmt.Sprintf("user:%d:%s", key.ID, m.ModelID),
                Provider:        key.Provider,
                DisplayName:     m.DisplayName,
                CredentialsType: "user",
                HasQuota:        false,
                UserKeyID:       key.ID,
                Capabilities:    m,
            })
        }
    }
    
    return models, nil
}

// ResolveModel 解析模型标识并返回凭证
func (s *ModelService) ResolveModel(ctx context.Context, userID, modelID string) (*ResolvedModel, error) {
    parts := strings.Split(modelID, ":")
    
    if parts[0] == "system" {
        // 系统提供的模型
        providerModel := strings.Split(parts[1], "/")
        
        return &ResolvedModel{
            Provider:        providerModel[0],
            Model:           providerModel[1],
            CredentialsType: "system",
            Credentials:     s.getSystemCredentials(providerModel[0]),
            HasQuota:        true,
        }, nil
    }
    
    if parts[0] == "user" {
        // 用户自己的 key
        keyID, _ := strconv.ParseInt(parts[1], 10, 64)
        key, err := s.store.GetUserAPIKey(keyID)
        if err != nil {
            return nil, err
        }
        
        // 验证所有权
        if key.UserID != userID {
            return nil, fmt.Errorf("unauthorized")
        }
        
        return &ResolvedModel{
            Provider:        key.Provider,
            Model:           parts[2],
            CredentialsType: "user",
            Credentials: Credentials{
                Type:    "user",
                APIKey:  key.APIKey,
                APIBase: key.APIBase,
            },
            HasQuota: false,
        }, nil
    }
    
    return nil, fmt.Errorf("invalid model id: %s", modelID)
}
```

---

#### 2. 集成到 ChatService
```go
// internal/services/chat_service.go

func (s *ChatService) StreamChatCompletion(ctx context.Context, req ChatCompletionRequest) error {
    // 1. 解析模型
    resolved, err := s.modelService.ResolveModel(ctx, req.UserID, req.ModelID)
    if err != nil {
        return err
    }
    
    // 2. 检查配额（仅系统凭证）
    if resolved.HasQuota {
        quotaOK, err := s.billingService.CheckQuota(ctx, billing.CheckQuotaRequest{
            UserID: req.UserID,
            Model:  resolved.Model,
            EstimatedTokens: estimateTokens(req.Messages),
        })
        if err != nil {
            return err
        }
        if !quotaOK.Allowed {
            return fmt.Errorf("配额不足: %s", quotaOK.DeniedReason)
        }
    }
    
    // 3. 获取 provider 客户端
    provider, err := llm.GetProvider(resolved.Provider)
    if err != nil {
        return err
    }
    
    client, err := provider.NewChatClient(resolved.Credentials)
    if err != nil {
        return err
    }
    
    // 4. 调用 LLM
    response, err := client.StreamCompletion(ctx, req.Messages, req.Options)
    if err != nil {
        return err
    }
    
    // 5. 记录用量（仅系统凭证）
    if resolved.HasQuota {
        _ = s.billingService.RecordUsage(ctx, billing.RecordUsageRequest{
            UserID:    req.UserID,
            Model:     resolved.Model,
            TokensIn:  response.Usage.PromptTokens,
            TokensOut: response.Usage.CompletionTokens,
        })
    }
    
    return nil
}
```

---

### Phase 4: 前端界面（3-4 天）

见下节。

---

## 前端界面

### 1. 模型设置页面

**路径**: `frontend/src/pages/models/ModelsPage.tsx`

**布局**：
```
┌─────────────────────────────────────────┐
│ 模型管理                                 │
├─────────────────────────────────────────┤
│ 📋 Tabs                                 │
│ [可用模型] [我的 API Keys] [偏好设置]    │
├─────────────────────────────────────────┤
│ Tab 1: 可用模型                          │
│ ┌──────────────────────────────────────┐│
│ │ 🏢 平台提供                          ││
│ │ ┌────────────────────────────────┐  ││
│ │ │ GPT-4o          剩余: 950/1000│  ││
│ │ │ 质量: 高 | 速度: 快 | $5/$15  │  ││
│ │ └────────────────────────────────┘  ││
│ │                                      ││
│ │ 👤 我的模型                          ││
│ │ ┌────────────────────────────────┐  ││
│ │ │ 我的 GPT-4      无限制         │  ││
│ │ │ [测试] [编辑] [删除]           │  ││
│ │ └────────────────────────────────┘  ││
│ └──────────────────────────────────────┘│
└─────────────────────────────────────────┘
```

---

### 2. 添加 API Key 对话框

**AddAPIKeyDialog.tsx**:
```tsx
interface AddAPIKeyDialogProps {
  open: boolean;
  onClose: () => void;
  onSuccess: () => void;
}

const AddAPIKeyDialog: React.FC<AddAPIKeyDialogProps> = ({open, onClose, onSuccess}) => {
  const [provider, setProvider] = useState('openai');
  const [name, setName] = useState('');
  const [apiKey, setAPIKey] = useState('');
  const [apiBase, setAPIBase] = useState('');
  const [validating, setValidating] = useState(false);
  
  const handleSubmit = async () => {
    setValidating(true);
    
    try {
      // 1. 添加 key
      const response = await api.post('/api/v1/models/keys', {
        provider,
        name,
        api_key: apiKey,
        api_base: apiBase || undefined,
      });
      
      // 2. 验证 key
      const validation = await api.post(`/api/v1/models/keys/${response.id}/validate`);
      
      if (validation.valid) {
        message.success('API Key 添加成功');
        onSuccess();
        onClose();
      } else {
        message.error(`验证失败: ${validation.error}`);
      }
    } catch (error) {
      message.error('添加失败');
    } finally {
      setValidating(false);
    }
  };
  
  return (
    <Dialog open={open} onClose={onClose}>
      <DialogTitle>添加 API Key</DialogTitle>
      <DialogContent>
        <Form>
          <FormItem label="Provider">
            <Select value={provider} onChange={setProvider}>
              <Option value="openai">OpenAI</Option>
              <Option value="anthropic">Anthropic</Option>
              <Option value="azure">Azure OpenAI</Option>
            </Select>
          </FormItem>
          
          <FormItem label="名称" help="给这个 key 起个名字，方便识别">
            <Input 
              value={name} 
              onChange={e => setName(e.target.value)}
              placeholder="例如：我的 GPT-4"
            />
          </FormItem>
          
          <FormItem label="API Key">
            <Input 
              type="password"
              value={apiKey} 
              onChange={e => setAPIKey(e.target.value)}
              placeholder="sk-xxxxxxxxxxxxxxxx"
            />
          </FormItem>
          
          <FormItem label="API Base" help="可选，留空使用默认">
            <Input 
              value={apiBase} 
              onChange={e => setAPIBase(e.target.value)}
              placeholder="https://api.openai.com/v1"
            />
          </FormItem>
        </Form>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>取消</Button>
        <Button 
          onClick={handleSubmit} 
          loading={validating}
          disabled={!provider || !apiKey}
        >
          添加并验证
        </Button>
      </DialogActions>
    </Dialog>
  );
};
```

---

### 3. 模型选择器组件

**ModelSelector.tsx**:
```tsx
interface ModelSelectorProps {
  value: string;
  onChange: (modelId: string) => void;
  taskType?: 'chat' | 'embedding';
}

const ModelSelector: React.FC<ModelSelectorProps> = ({value, onChange, taskType = 'chat'}) => {
  const { data: models, isLoading } = useQuery(
    ['models', taskType],
    () => api.get(`/api/v1/models?type=${taskType}`)
  );
  
  if (isLoading) {
    return <Skeleton />;
  }
  
  // 分组
  const systemModels = models.filter(m => m.credentials_type === 'system');
  const userModels = models.filter(m => m.credentials_type === 'user');
  
  return (
    <Select value={value} onChange={onChange} style={{width: 300}}>
      {systemModels.length > 0 && (
        <OptGroup label="平台提供（有限额）">
          {systemModels.map(model => (
            <Option key={model.id} value={model.id}>
              <div className="model-option">
                <span className="model-name">{model.display_name}</span>
                <span className="model-quota">
                  剩余: {model.remaining_quota.daily_requests}
                </span>
                <span className="model-tags">
                  {model.capabilities.speed === 'fast' && <Tag>快速</Tag>}
                  {model.capabilities.quality === 'high' && <Tag>高质量</Tag>}
                </span>
              </div>
            </Option>
          ))}
        </OptGroup>
      )}
      
      {userModels.length > 0 && (
        <OptGroup label="我的模型（无限制）">
          {userModels.map(model => (
            <Option key={model.id} value={model.id}>
              <div className="model-option">
                <span className="model-name">{model.display_name}</span>
                <Tag color="green">BYOK</Tag>
              </div>
            </Option>
          ))}
        </OptGroup>
      )}
      
      {systemModels.length === 0 && userModels.length === 0 && (
        <Option disabled>
          暂无可用模型，请添加 API Key
        </Option>
      )}
    </Select>
  );
};
```

---

### 4. 对话页面集成

**修改 AssistantPage.tsx**:
```tsx
const AssistantPage: React.FC = () => {
  const [selectedModel, setSelectedModel] = useState('system:openai/gpt-4o');
  
  return (
    <div className="assistant-page">
      <Header>
        <Title>AI 助手</Title>
        
        {/* 模型选择器 */}
        <ModelSelector 
          value={selectedModel}
          onChange={setSelectedModel}
        />
        
        {/* 配额提示 */}
        <QuotaIndicator model={selectedModel} />
      </Header>
      
      <ChatArea>
        {/* ... */}
      </ChatArea>
      
      <InputArea>
        <ChatInput 
          onSubmit={(message) => sendMessage(message, selectedModel)}
        />
      </InputArea>
    </div>
  );
};
```

---

### 5. 配额指示器

**QuotaIndicator.tsx**:
```tsx
const QuotaIndicator: React.FC<{model: string}> = ({model}) => {
  const { data: quota } = useQuery(
    ['quota', model],
    () => api.get('/api/v1/billing/quota')
  );
  
  if (!quota || !quota.has_quota) {
    return <Tag color="green">无限制</Tag>;
  }
  
  const percentage = (quota.current_usage.today_requests / quota.limits.daily_requests) * 100;
  
  return (
    <Tooltip title={`今日已使用 ${quota.current_usage.today_requests}/${quota.limits.daily_requests} 次`}>
      <Progress 
        percent={percentage}
        status={percentage > 90 ? 'exception' : 'normal'}
        size="small"
        style={{width: 100}}
      />
    </Tooltip>
  );
};
```

---

## 技术细节

### 1. API Key 加密存储

**加密方案**：AES-256-GCM

**Master Key 管理**：
```bash
# 生成 master key (32 字节)
openssl rand -hex 32

# 存入环境变量
export MASTER_KEY="xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"

# 在 Docker Compose 中
services:
  backend:
    environment:
      - MASTER_KEY=${MASTER_KEY}
```

**轮转机制**（高级）：
```go
// 支持多个 key，渐进式轮转
type KeyManager struct {
    currentKey  string
    previousKey string
}

func (km *KeyManager) Encrypt(plaintext string) (string, error) {
    return crypto.EncryptAPIKey(plaintext, km.currentKey)
}

func (km *KeyManager) Decrypt(ciphertext string) (string, error) {
    // 先尝试当前 key
    plaintext, err := crypto.DecryptAPIKey(ciphertext, km.currentKey)
    if err == nil {
        return plaintext, nil
    }
    
    // 再尝试旧 key
    return crypto.DecryptAPIKey(ciphertext, km.previousKey)
}
```

---

### 2. Provider 客户端缓存

**避免重复创建客户端**：
```go
type ClientCache struct {
    mu      sync.RWMutex
    clients map[string]ChatClient
}

func (s *ModelService) getChatClient(provider string, credentials Credentials) (ChatClient, error) {
    cacheKey := fmt.Sprintf("%s:%s", provider, hashCredentials(credentials))
    
    s.clientCache.mu.RLock()
    if client, ok := s.clientCache.clients[cacheKey]; ok {
        s.clientCache.mu.RUnlock()
        return client, nil
    }
    s.clientCache.mu.RUnlock()
    
    // 创建新客户端
    s.clientCache.mu.Lock()
    defer s.clientCache.mu.Unlock()
    
    // Double-check
    if client, ok := s.clientCache.clients[cacheKey]; ok {
        return client, nil
    }
    
    p, err := llm.GetProvider(provider)
    if err != nil {
        return nil, err
    }
    
    client, err := p.NewChatClient(credentials)
    if err != nil {
        return nil, err
    }
    
    s.clientCache.clients[cacheKey] = client
    return client, nil
}
```

---

### 3. 模型能力数据初始化

**seed.go**:
```go
func SeedModelCapabilities(db *gorm.DB) error {
    models := []models.ModelCapability{
        {
            Provider:            "openai",
            ModelID:             "gpt-4o",
            DisplayName:         "GPT-4o",
            MaxContextTokens:    128000,
            MaxOutputTokens:     4096,
            SupportFunctionCall: true,
            SupportVision:       true,
            SupportStreaming:    true,
            Speed:               "fast",
            Quality:             "high",
            BestFor:             datatypes.JSON([]byte(`["chat", "vision", "reasoning"]`)),
            InputPricePer1M:     5.0,
            OutputPricePer1M:    15.0,
            Enabled:             true,
            AvailableForFree:    true,
        },
        {
            Provider:            "openai",
            ModelID:             "gpt-4o-mini",
            DisplayName:         "GPT-4o Mini",
            MaxContextTokens:    128000,
            MaxOutputTokens:     4096,
            SupportFunctionCall: true,
            SupportVision:       false,
            SupportStreaming:    true,
            Speed:               "fast",
            Quality:             "medium",
            BestFor:             datatypes.JSON([]byte(`["chat", "speed"]`)),
            InputPricePer1M:     0.15,
            OutputPricePer1M:    0.60,
            Enabled:             true,
            AvailableForFree:    true,
        },
        {
            Provider:            "anthropic",
            ModelID:             "claude-3-opus",
            DisplayName:         "Claude 3 Opus",
            MaxContextTokens:    200000,
            MaxOutputTokens:     4096,
            SupportFunctionCall: true,
            SupportVision:       true,
            SupportStreaming:    true,
            Speed:               "medium",
            Quality:             "high",
            BestFor:             datatypes.JSON([]byte(`["long-context", "reasoning", "vision"]`)),
            InputPricePer1M:     15.0,
            OutputPricePer1M:    75.0,
            Enabled:             true,
            AvailableForFree:    false,
        },
        // ... 更多模型
    }
    
    return db.Create(&models).Error
}
```

---

## 测试计划

### 1. 单元测试

```go
func TestEncryptDecryptAPIKey(t *testing.T) {
    masterKey := "12345678901234567890123456789012"
    plaintext := "sk-test123"
    
    encrypted, err := crypto.EncryptAPIKey(plaintext, masterKey)
    require.NoError(t, err)
    require.NotEqual(t, plaintext, encrypted)
    
    decrypted, err := crypto.DecryptAPIKey(encrypted, masterKey)
    require.NoError(t, err)
    require.Equal(t, plaintext, decrypted)
}

func TestResolveModel(t *testing.T) {
    tests := []struct {
        name    string
        modelID string
        want    string
    }{
        {"系统模型", "system:openai/gpt-4o", "system"},
        {"用户模型", "user:123:gpt-4", "user"},
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            resolved, err := service.ResolveModel(ctx, "user_123", tt.modelID)
            require.NoError(t, err)
            require.Equal(t, tt.want, resolved.CredentialsType)
        })
    }
}
```

---

### 2. 集成测试

```go
func TestUserAPIKeyFlow(t *testing.T) {
    // 1. 添加 API Key
    key, err := service.AddUserAPIKey(ctx, AddAPIKeyRequest{
        UserID:   "user_123",
        Provider: "openai",
        Name:     "Test Key",
        APIKey:   "sk-test123",
    })
    require.NoError(t, err)
    
    // 2. 验证 key
    result, err := service.ValidateAPIKey(ctx, key.ID)
    require.NoError(t, err)
    require.True(t, result.Valid)
    
    // 3. 使用 key 调用模型
    resolved, err := service.ResolveModel(ctx, "user_123", fmt.Sprintf("user:%d:gpt-4o", key.ID))
    require.NoError(t, err)
    require.Equal(t, "user", resolved.CredentialsType)
    require.False(t, resolved.HasQuota)
    
    // 4. 删除 key
    err = service.DeleteUserAPIKey(ctx, key.ID)
    require.NoError(t, err)
}
```

---

## 配置项

**config.yaml**:
```yaml
models:
  # 默认提供的模型
  system_models:
    - provider: openai
      models: ["gpt-4o", "gpt-4o-mini"]
      enabled: true
    - provider: anthropic
      models: []
      enabled: false
  
  # 系统 API Keys（加密存储在数据库）
  system_credentials:
    openai:
      api_key: "${OPENAI_API_KEY}"
    anthropic:
      api_key: "${ANTHROPIC_API_KEY}"
  
  # 用户 key 验证
  validation:
    timeout: 10s
    retry: 3
  
  # 客户端缓存
  client_cache:
    max_size: 100
    ttl: 1h
```

---

## 迁移路径

### 现有系统集成

**Step 1**: 创建数据表
```bash
make migrate-up
```

**Step 2**: 初始化模型能力数据
```bash
go run cmd/seed/main.go seed-models
```

**Step 3**: 配置系统凭证
```bash
# 在数据库中加密存储系统 API Key
go run cmd/admin/main.go set-system-key openai "sk-xxxxxxxx"
```

**Step 4**: 修改现有调用点
```go
// 旧代码
response, err := openaiClient.ChatCompletion(ctx, messages)

// 新代码
resolved, err := modelService.ResolveModel(ctx, userID, selectedModel)
client, err := modelService.GetChatClient(resolved)
response, err := client.ChatCompletion(ctx, messages)
```

---

## 总结

### 核心设计要点

1. **灵活凭证管理**：系统/用户双轨制
2. **Provider 抽象**：易于扩展新 provider
3. **安全加密存储**：AES-256-GCM 加密 API Key
4. **模型能力标注**：帮助用户选择合适模型
5. **配额隔离**：BYOK 无配额限制

### 预期效果

- **用户体验**：自由选择模型，无限制使用自己的 key
- **平台成本**：免费用户限制在合理范围
- **扩展性**：轻松接入新 provider 和模型
- **安全性**：API Key 加密存储，权限隔离

### 后续优化

1. **模型路由**：根据成本/性能自动路由
2. **降级策略**：主模型不可用时自动切换
3. **使用分析**：统计用户偏好，推荐模型
4. **批量配置**：管理员批量配置用户权限

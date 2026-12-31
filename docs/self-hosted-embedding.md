# 线上自托管 Embedding

本项目使用线上服务器中的 Ollama 和 bge-m3，通过 OpenAI 兼容接口生成向量。开发电脑无需安装 Ollama。

## 服务连接

后端访问 http://ollama:11434/v1，请求路径为 /v1/embeddings。ollama 是同一 Docker 网络内的服务名。后端容器里的 localhost 指向后端容器自身。

11434 端口仅在 Docker 内网可用，不映射公网。模型保存在专用 Docker 卷中，容器重建保留模型。

主配置在 deploy/docker-compose.yml，发布后位于服务器项目根目录的 docker-compose.yml。embedding profile 按需启用 Ollama，原有云端配置仍可使用。

## 准备线上模型

先把最新 Compose 发布到服务器，再在本项目根目录执行脚本。脚本默认使用现有线上服务器，只在远端启动容器和下载模型，不在本机安装服务，也不修改线上 .env。

    ./deploy-ollama-embedding.sh

可覆盖部署目标。

    DEPLOY_HOST=root@your-server DEPLOY_DIR=/root/assistant ./deploy-ollama-embedding.sh

也可直接在服务器执行。

    cd /root/assistant
    docker compose --profile embedding up -d --no-deps ollama
    docker compose exec -T ollama ollama pull bge-m3

不使用不存在的 bge-large-zh Ollama 标签。BAAI/bge-large-zh-v1.5 与 bge-m3 是不同模型。

## 后端配置

在服务器现有 .env 中只更新以下项目，保留其他配置。

    EMBEDDING_PROVIDER=ollama
    EMBEDDING_BASE_URL=http://ollama:11434/v1
    EMBEDDING_API_KEY=ollama
    EMBEDDING_MODEL=bge-m3
    EMBEDDING_DIMENSIONS=1024
    EMBEDDING_TIMEOUT=180
    EMBEDDING_BATCH_SIZE=4

ollama 是占位值，不使用云端 LLM 密钥。CPU 服务器先使用小批次和单并发，再根据实际耗时调整。首次加载需要额外时间，不承诺固定延迟。

自托管不产生第三方 Embedding API 调用费用，仍消耗服务器计算、内存、磁盘和下载流量。

构建并更新后端，保留已运行的模型服务。

    docker compose build backend
    docker compose up -d --no-deps --no-build backend

本机只编译或测试代码时使用包目录，不能只指定 main.go。

    cd backend
    go test ./pkg/llm ./pkg/knowledge/... ./internal/services ./cmd/server
    go build -o /tmp/assistant ./cmd/server

## 索引迁移

模型维度相同不代表向量空间相同。旧模型索引必须重新生成，不能直接改模型标签。

重新索引时，新向量的模型标签会同步写入文档和片段。工具发现缓存包含端点、模型名和维度，不复用旧模型缓存。原始文件、清洗稿、知识库权限和文档 ID 保持不变。

先迁移一篇验证，再继续其余文档。每次仅处理失败、等待索引或使用旧模型的文档；已使用当前模型就绪的文档会跳过。失败立即停止。

    docker compose exec -T backend ./assistant reindex-pending --include-outdated --limit 1
    docker compose exec -T backend ./assistant reindex-pending --include-outdated --limit 1000

--include-outdated 明确允许迁移旧模型的已就绪文档。不带此参数时只处理失败和等待索引的文档。每个文件仍可通过知识库页面单独重新索引或从源文件重载。

## 验证

    docker compose ps backend ollama
    docker compose exec -T ollama ollama list
    docker compose exec -T backend wget -qO- http://127.0.0.1:8000/health

还需确认新模型标签下的向量数量、文档就绪状态，并使用实际问题测试语义检索。仅检查健康接口无法证明索引迁移完成。

## 参考

- [Ollama OpenAI 兼容接口](https://docs.ollama.com/api/openai-compatibility)
- [Ollama bge-m3](https://ollama.com/library/bge-m3)

## 后续发布

在 backend 目录执行正常发布命令即可。

    make deploy
    make deploy-backend
    make deploy-frontend

backend/.env 是本项目的生产配置来源，当前已与线上配置对齐。发布后端时单独上传该文件，先把服务器旧 .env 保存为权限 600 的 .env.backup.*，再替换配置。新配置也保持权限 600，不在日志中输出内容。

以后修改本地 backend/.env，会在下一次后端发布时同步到线上。不要把开发环境配置作为生产发布来源。配置文件与备份不提交 Git，也不进入镜像构建上下文。

仅发布前端时不修改后端 .env，前端目录中的环境文件仍保留线上版本。版本号通过构建参数注入。

后端和前端各自构建并只更新目标服务。前端发布不连带重启后端，正常应用发布不重启 Ollama，不删除模型卷。上传资料、数据库文件和运行数据排除在源码同步之外。

版本管理中的 docker-compose.yml 和 nginx.conf 仍会随发布同步。线上业务配置通过本地 backend/.env 管理；对这两个部署模板的修改需同步回项目，否则下次发布会使用项目版本。

发布流程的隔离回归测试不连接真实服务器。

    make test-deploy

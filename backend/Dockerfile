FROM golang:1.23-alpine AS builder

WORKDIR /app

# 安装必要的构建工具（apk 使用阿里云镜像，服务器直连 alpine CDN 慢）
RUN sed -i 's#https://dl-cdn.alpinelinux.org#https://mirrors.aliyun.com#g' /etc/apk/repositories \
	&& apk add --no-cache git gcc musl-dev sqlite-dev

# 复制 go.mod 和 go.sum
COPY go.mod go.sum ./
# Go 模块代理使用国内镜像，服务器直连 proxy.golang.org 不稳定
ENV GOPROXY=https://goproxy.cn,direct
RUN go mod download

# 复制源代码
COPY . .

# 版本信息（构建时注入，供前端左上角展示）
ARG GIT_COMMIT=unknown
ARG GIT_TAG=dev
ARG BUILD_TIME=unknown

# 编译
RUN CGO_ENABLED=1 GOOS=linux go build -a -installsuffix cgo \
    -ldflags "-X github.com/OWLGIANT/assistant/internal/version.GitCommit=${GIT_COMMIT} -X github.com/OWLGIANT/assistant/internal/version.GitTag=${GIT_TAG} -X github.com/OWLGIANT/assistant/internal/version.BuildTime=${BUILD_TIME}" \
    -o assistant ./cmd/server

# 运行阶段
FROM alpine:latest

RUN apk --no-cache add ca-certificates sqlite-libs

WORKDIR /root/

# 从构建阶段复制二进制文件
COPY --from=builder /app/assistant .

# 暴露端口
EXPOSE 8000

# 运行
CMD ["./assistant"]

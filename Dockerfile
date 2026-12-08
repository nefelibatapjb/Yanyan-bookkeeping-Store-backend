FROM golang:1.26-alpine AS builder
WORKDIR /app

# 核心修复：加入国内代理，解决 Docker 容器内下载依赖超时的问题
ENV GOPROXY=https://goproxy.cn,direct
ENV GOSUMDB=off

COPY go.mod go.sum ./
RUN go mod download
COPY . .

# 编译二进制文件（你原来的配置没问题，保留）
RUN CGO_ENABLED=0 GOOS=linux go build -o /server cmd/server/main.go

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /server .
EXPOSE 8080
CMD ["./server"]
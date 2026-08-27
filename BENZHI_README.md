基于 Go 实现的水体环境遗传物质靶标检测试验 Web 项目，一款后端服务，实现试验冻结、荧光曲线量化、质控裁决与证据重放。

# aquatic-genetic-target-evidence-vault

本 Git 项目来自模型完成任务后的 workspace，不包含嵌套 .git 记录或本地构建产物。

## 本地构建与测试

```bash
go mod download
npm --prefix web ci
npm --prefix web run build
go build ./...
go test ./...
./run_benzhi_smoke.sh
```

## Docker 构建与运行

```bash
docker build --platform linux/amd64 -t aquatic-genetic-target-evidence-vault:latest .
./build_benzhi_docker.sh aquatic-genetic-target-evidence-vault linux/arm64
docker run --rm -it --platform linux/arm64 aquatic-genetic-target-evidence-vault:latest
./build_benzhi_docker.sh aquatic-genetic-target-evidence-vault linux/amd64
docker run --rm -it --platform linux/amd64 aquatic-genetic-target-evidence-vault:latest
```

构建脚本第二个参数为目标平台，必须分别完成 linux/arm64 和 linux/amd64 构建与容器验证；未提供时按照规范默认使用 linux/amd64。系统 frontend-v2 模板通过 Go 原生交叉编译生成目标架构的 /usr/local/bin/benzhi-app，镜像默认直接运行该入口。

获取加密密钥：
go run gen.go -write-keys ~/.harness/dev-asset-keys.json

 默认 v0.0.1，四个平台：darwin/linux × amd64/arm64
VERSION=v0.0.1 make publish.cos

它实际执行 scripts/harness-cos.sh，流程是：

1. make generate -- 重新生成加密容器（assets.bin / assets_gen.go，以及 RAG 语料）。
2. make build.multiarch.public PLATFORMS="darwin_amd64 darwin_arm64 linux_amd64 linux_arm64" -- 生成四个
   release 产物（arm64 走 garble，amd64 用 -s -w）。`public` 标签把模板容器使用的确定性密钥编进二进制，
   这样用户下载后直接可用；私有分发请用 build.multiarch.release（没有密钥来源时 fail-closed）。
3. 打包为：
harness-v0.0.1-darwin-amd64.tar.gz
harness-v0.0.1-darwin-arm64.tar.gz
harness-v0.0.1-linux-amd64.tar.gz
harness-v0.0.1-linux-arm64.tar.gz
4. 上传到：
https://onex-prod-gz-oss-1254073058.cos.ap-guangzhou.myqcloud.com/downloads/harness-v0.0.1-<os>-<arch>.tar.gz
   上传时带 x-cos-acl: public-read，并回读 Content-Length 校验，防止截断。

常用参数：

# 只看将要做什么，不生成、不构建、不上传
./scripts/harness-cos.sh --dry-run

# 已经构建过，只打包上传
./scripts/harness-cos.sh --skip-build

# 已经生成过容器，只构建打包
./scripts/harness-cos.sh --skip-generate

# 只发一个平台
./scripts/harness-cos.sh -p linux_amd64

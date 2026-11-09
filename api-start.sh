#!/bin/bash

# 判断第一个传入参数是否为 "i"
if [ "$1" == "i" ]; then
    echo "⚡️ 检出参数 'i'，已跳过 make build 步骤，直接启动应用..."
else
    echo "🔨 正在编译 oai-apiserver..."
    make build BINS=oai-apiserver || exit 1
fi

# 启动服务
_output/platforms/darwin/arm64/oai-apiserver

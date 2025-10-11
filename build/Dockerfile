# 第一阶段：通用构建环境
FROM hub.bjuci.io/common/golang-builder:v1.25.0 AS builder
ARG BUILD_TIME
ARG BUILD_NO
ARG VERSION
ARG BRANCH
ARG COMMIT

WORKDIR /app
COPY . .
RUN BUILD_TIME=${BUILD_TIME} BUILD_NO=${BUILD_NO} VERSION=${VERSION} BRANCH=${BRANCH} COMMIT=${COMMIT} make pack_bins


# 最终阶段：运行时镜像
FROM hub.bjuci.io/library/alpine:3.10
ARG BUILD_TIME

LABEL name="AI Platform Services" \
      vendor="UCI" \
      maintainer="ai-platform@bjuci.com.cn" \
      description="The image which contains UCI AI platform services" \
      build_time="${BUILD_TIME}"

# 安装bash用于执行初始化数据库脚本
RUN apk add --no-cache bash

# 从构建阶段复制二进制文件
COPY --from=builder /app/output/platform/bin /opt/uci/ai-platform/bin
COPY --from=builder /app/output/platform/configs /opt/uci/ai-platform/configs
COPY --from=builder /app/output/platform/database /opt/uci/ai-platform/database
COPY --from=builder /app/output/platform/template /opt/uci/ai-platform/template

# 设置环境变量
ENV PATH="/opt/uci/ai-platform/bin:$PATH"

WORKDIR /opt/uci/ai-platform

# 暴露端口（按需调整）
EXPOSE 8080

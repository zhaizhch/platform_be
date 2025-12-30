# 第一阶段：通用构建环境
# 使用 ARG 设置 builder 平台，默认使用 amd64（因为只有 amd64 的 builder）
ARG BUILDERPLATFORM=linux/amd64
FROM --platform=$BUILDERPLATFORM hub.bjuci.io/common/golang-builder:v1.25.1 AS builder
ARG BUILD_TIME
ARG BUILD_NO
ARG VERSION
ARG BRANCH
ARG COMMIT
ARG TARGETPLATFORM=linux/amd64

WORKDIR /app
COPY . .
RUN GOOS=$(echo ${TARGETPLATFORM} | cut -d'/' -f1) && \
    GOARCH=$(echo ${TARGETPLATFORM} | cut -d'/' -f2) && \
    BUILD_TIME=${BUILD_TIME} BUILD_NO=${BUILD_NO} VERSION=${VERSION} BRANCH=${BRANCH} COMMIT=${COMMIT} \
    GOOS=$GOOS GOARCH=$GOARCH make build


# 最终阶段：运行时镜像
FROM hub.bjuci.io/common/aipilot-base:3.22
ARG BUILD_TIME
ARG COMMIT

LABEL name="AI Platform Services" \
      vendor="UCI" \
      maintainer="ai-platform@bjuci.com.cn" \
      description="The image which contains UCI AI platform services" \
      build_time="${BUILD_TIME}" \
      commit_id="${COMMIT}"

# 从构建阶段复制二进制文件
COPY --from=builder /app/output/platform/bin /opt/uci/ai-platform/bin
COPY --from=builder /app/output/platform/configs /opt/uci/ai-platform/configs
COPY --from=builder /app/output/platform/database /opt/uci/ai-platform/database
COPY --from=builder /app/output/platform/template /opt/uci/ai-platform/template
COPY --from=builder /app/output/platform/locales /opt/uci/ai-platform/locales

# 设置环境变量
ENV PATH="/opt/uci/ai-platform/bin:$PATH"

WORKDIR /opt/uci/ai-platform

# 将构建时的Git Commit ID写入文件以便追踪
RUN printf '%s\n' "$COMMIT" > COMMITID

# 暴露端口（按需调整）
EXPOSE 8080

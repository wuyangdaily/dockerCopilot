# Docker Copilot integrated image
FROM alpine
ARG VERSION
LABEL org.opencontainers.image.source="https://github.com/wuyangdaily/dockerCopilot" \
      org.opencontainers.image.version="${VERSION}"
WORKDIR /app

ARG TARGETOS
ARG TARGETARCH

COPY release/${TARGETOS}/${TARGETARCH}/dockerCopilot ./dockerCopilot
COPY release/etc/. ./etc
COPY start.sh ./start.sh
RUN apk add --no-cache tzdata \
    && chmod +x start.sh \
    && chmod +x dockerCopilot

# 设置环境变量
ENV secretKey="" \
    DOCKER_HOST="unix:///var/run/docker.sock" \
    BACKUP_DIR="/data/backups" \
    WORKDIR="/app" \
    TZ="Asia/Shanghai"

VOLUME ["/data"]
CMD ["./start.sh"]

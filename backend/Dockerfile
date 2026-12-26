# Общий образ для Go-сервисов. Сборка: podman build -f backend/Dockerfile --build-arg SERVICE=auth-service backend
# syntax=docker/dockerfile:1
FROM docker.io/library/golang:1.26-alpine AS build
ARG SERVICE
WORKDIR /src/${SERVICE}
COPY ${SERVICE}/go.mod ${SERVICE}/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY ${SERVICE}/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./$( [ -d cmd ] && echo cmd || echo . )

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/app /app
USER 65532:65532
ENTRYPOINT ["/app"]

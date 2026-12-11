FROM golang:1.26-alpine AS build
RUN go install github.com/pressly/goose/v3/cmd/goose@v3.30.2

FROM alpine:3.20
COPY --from=build /go/bin/goose /usr/local/bin/goose
COPY *.sql /migrations/
ENV GOOSE_DRIVER=postgres GOOSE_MIGRATION_DIR=/migrations
CMD ["goose", "up"]
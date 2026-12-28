FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/sefaz-mock ./cmd/sefaz-mock

FROM scratch
COPY --from=builder /out/sefaz-mock /sefaz-mock
EXPOSE 8099
ENTRYPOINT ["/sefaz-mock"]

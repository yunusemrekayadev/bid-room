FROM golang:1.26.4-alpine AS base
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY api ./api

FROM base AS verify
RUN apk add --no-cache gcc musl-dev
CMD ["sh", "-ec", "go vet ./... && go test -race -v -coverpkg=./... -coverprofile=/tmp/coverage.out ./... && go tool cover -func=/tmp/coverage.out | tail -1"]

FROM base AS compile
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /bin/bid-room ./cmd/bid-room

FROM alpine:3.24 AS runtime
COPY --from=compile /bin/bid-room /usr/local/bin/bid-room
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["bid-room"]

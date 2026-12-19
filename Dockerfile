FROM golang:1.26.12-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/game .

FROM alpine:3.24
RUN apk add --no-cache ca-certificates && \
    addgroup -S game && \
    adduser -S -G game game
WORKDIR /app
COPY --from=build /out/game /app/game
USER game:game
EXPOSE 8087
ENTRYPOINT ["/app/game"]

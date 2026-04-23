FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o dashboard ./cmd/dashboard
RUN CGO_ENABLED=0 GOOS=linux go build -o example  ./cmd/example

FROM gcr.io/distroless/static:nonroot AS dashboard
COPY --from=builder /app/dashboard /dashboard
ENTRYPOINT ["/dashboard"]

FROM gcr.io/distroless/static:nonroot AS example
COPY --from=builder /app/example /example
ENTRYPOINT ["/example"]

FROM golang:1.24-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY *.go ./
RUN CGO_ENABLED=0 go build -o /capturer .

FROM alpine:3.21

COPY --from=builder /capturer /capturer
ENTRYPOINT ["/capturer"]

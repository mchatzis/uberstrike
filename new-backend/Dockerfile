FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/robot-sniper-backend ./cmd/server

FROM alpine:3.22
RUN adduser -D -H -u 10001 appuser
USER appuser
COPY --from=build /out/robot-sniper-backend /robot-sniper-backend
ENV ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/robot-sniper-backend"]


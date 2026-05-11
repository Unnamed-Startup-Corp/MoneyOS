FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN go test ./... && go build -o /out/moneyos-api ./cmd/moneyos-api

FROM alpine:3.20
WORKDIR /app
COPY --from=build /out/moneyos-api /usr/local/bin/moneyos-api
COPY docs ./docs
COPY migrations ./migrations
RUN adduser -D -H moneyos && mkdir -p /app/data/uploads && chown -R moneyos:moneyos /app
USER moneyos
EXPOSE 8080
ENTRYPOINT ["moneyos-api"]

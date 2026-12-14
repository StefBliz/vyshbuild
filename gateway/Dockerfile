FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod .
COPY internal ./internal
COPY gateway ./gateway
RUN CGO_ENABLED=0 go build -o /app ./gateway

FROM scratch
COPY gateway/index.html /gateway/index.html
COPY --from=build /app /app
ENTRYPOINT ["/app"]

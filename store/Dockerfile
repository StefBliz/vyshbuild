FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod .
COPY internal ./internal
COPY store ./store
RUN CGO_ENABLED=0 go build -o /app ./store

FROM scratch
COPY --from=build /app /app
ENTRYPOINT ["/app"]

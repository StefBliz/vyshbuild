FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod .
COPY internal ./internal
COPY analyze ./analyze
RUN CGO_ENABLED=0 go build -o /app ./analyze

FROM scratch
COPY --from=build /app /app
ENTRYPOINT ["/app"]

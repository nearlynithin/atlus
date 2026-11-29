FROM docker.io/library/golang:1.25-bookworm AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

RUN CGO_ENABLED=0 go build -o /out/atlus .
RUN CGO_ENABLED=0 go build -o /out/bootstrap ./cmd/bootstrap
RUN CGO_ENABLED=0 go build -o /out/relay ./cmd/relay
RUN CGO_ENABLED=0 go build -o /out/worker ./cmd/worker

WORKDIR /src/third_party/gawker
RUN go mod download
RUN CGO_ENABLED=0 go build -o /out/gawker-sandbox ./cmd/sandbox

FROM docker.io/library/debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates python3 g++ \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY --from=build /out/atlus /out/bootstrap /out/relay /out/worker /out/gawker-sandbox /app/
COPY static /app/static

EXPOSE 8000 8081
CMD ["/app/atlus"]

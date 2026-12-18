FROM golang:1.27

RUN apt-get update \
    && apt-get install -y --no-install-recommends postgresql-client \
    && rm -rf /var/lib/apt/lists/*

RUN go install github.com/pressly/goose/v3/cmd/goose@v3.24.1

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .

COPY --chmod=755 ./build/package/integration-tests/entry.sh /usr/local/bin/entry.sh

ENTRYPOINT ["/usr/local/bin/entry.sh"]
CMD ["go", "test", "-tags=integration", "-v", "-count=1", "./tests/..."]
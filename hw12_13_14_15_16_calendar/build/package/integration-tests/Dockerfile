FROM golang:1.27

RUN apt-get update \
    && apt-get install -y --no-install-recommends postgresql-client \
    && rm -rf /var/lib/apt/lists/*

# goose кладём рядом с Dockerfile, чтобы не тянуть модуль при каждой сборке.
COPY ./build/package/integration-tests/goose /usr/local/bin/goose
RUN chmod +x /usr/local/bin/goose

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .

COPY ./build/package/integration-tests/entry.sh /usr/local/bin/entry.sh
RUN chmod +x /usr/local/bin/entry.sh

ENTRYPOINT ["/usr/local/bin/entry.sh"]
CMD ["go", "test", "-tags=integration", "-v", "-count=1", "./tests/..."]
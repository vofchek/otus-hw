# Собираем в гошке
FROM golang:1.27 AS build

ENV BIN_FILE=/opt/calendar/calendar-api
ENV CODE_DIR=/app

WORKDIR ${CODE_DIR}

# Кэшируем слои с модулями
COPY ./go.mod .
COPY ./go.sum .
RUN go mod download

COPY . ${CODE_DIR}

# Собираем статический бинарник Go (без зависимостей на Си API - CGO_ENABLED=0),
# иначе он не будет работать в alpine образе.
ARG LDFLAGS
RUN CGO_ENABLED=0 go build \
        -ldflags "$LDFLAGS" \
        -o ${BIN_FILE} ./cmd/calendar

RUN CGO_ENABLED=0 GOBIN=/opt/tools \
    go install github.com/pressly/goose/v3/cmd/goose@v3.24.1        

# На выходе тонкий образ
FROM alpine:3.25.0

RUN apk add --no-cache make

# make нужен для entry.sh
ENV BIN_FILE=/opt/calendar/calendar-api
ENV CONFIG_FILE=/etc/calendar/config.yaml

WORKDIR /app

COPY --from=build ${BIN_FILE} ${BIN_FILE}
# всё что ниже - для миграций
COPY --from=build /opt/tools/goose /usr/local/bin/goose
COPY --from=build /app/Makefile /app/Makefile
COPY --from=build /app/migrations /app/migrations
COPY --from=build /app/seeds /app/seeds

COPY ./configs/config.yaml ${CONFIG_FILE}
COPY ./build/package/calendar/entry.sh /usr/local/bin/entry.sh
RUN chmod +x /usr/local/bin/entry.sh

ENTRYPOINT ["/usr/local/bin/entry.sh"]

# Собираем в гошке
FROM golang:1.27 AS build

ENV BIN_FILE=/opt/calendar/calendar-scheduler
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
        -o ${BIN_FILE} ./cmd/scheduler

# На выходе тонкий образ
FROM alpine:3.25.0

RUN apk add --no-cache make

# make нужен для entry.sh
ENV BIN_FILE=/opt/calendar/calendar-scheduler
ENV CONFIG_FILE=/etc/calendar/config.yaml

WORKDIR /app

COPY --from=build ${BIN_FILE} ${BIN_FILE}

COPY ./configs/config.yaml ${CONFIG_FILE}
CMD ${BIN_FILE} -config ${CONFIG_FILE}

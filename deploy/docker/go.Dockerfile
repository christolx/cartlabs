FROM golang:1.26.12-alpine AS build

ARG APP
# One-shot commands owned by APP's service, shipped in the same image and run
# by overriding the command (for example /usr/local/bin/migrate).
ARG EXTRA_APPS=""
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY apps ./apps
COPY internal ./internal
RUN for app in ${APP} ${EXTRA_APPS}; do \
        CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o "/out/$app" "./apps/$app" || exit 1; \
    done \
    && mv "/out/${APP}" /out/app

FROM alpine:3.22 AS runtime

RUN apk upgrade --no-cache \
    && apk add --no-cache ca-certificates \
    && addgroup -S cartlabs \
    && adduser -S -G cartlabs cartlabs

WORKDIR /app
COPY --from=build /out/ /usr/local/bin/
COPY --chown=cartlabs:cartlabs migrations ./migrations
COPY --chown=cartlabs:cartlabs seeds ./seeds

USER cartlabs
ENTRYPOINT ["/usr/local/bin/app"]

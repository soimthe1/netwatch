# Run with host networking so discovery can reach your LAN:
#   docker run -d --name netwatch --network host -v netwatch:/data ghcr.io/soimthe1/netwatch
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /netwatch .

FROM alpine:3.20
# iputils provides ping; net-tools provides arp for MAC lookup
RUN apk add --no-cache iputils net-tools ca-certificates && adduser -D -H netwatch && mkdir /data && chown netwatch /data
COPY --from=build /netwatch /usr/local/bin/netwatch
USER netwatch
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["netwatch", "-addr", ":8080", "-data", "/data"]

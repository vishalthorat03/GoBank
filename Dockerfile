FROM golang:1.26.12 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY migrations migrations
COPY examples examples
RUN CGO_ENABLED=0 go build -trimpath -o /gobank .
FROM scratch
COPY --from=build /gobank /gobank
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
USER 65532:65532
ENV LISTEN=:8090
ENTRYPOINT ["/gobank"]

FROM golang:1.27-alpine AS build
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod ./
COPY . .
RUN go mod tidy && CGO_ENABLED=0 go build -o /out/runledger ./cmd/runledger

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=build /out/runledger /usr/local/bin/runledger
RUN mkdir -p /data
ENV RUNLEDGER_DATA=/data
EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["/usr/local/bin/runledger"]
CMD ["serve", "--data", "/data", "--addr", ":8080"]

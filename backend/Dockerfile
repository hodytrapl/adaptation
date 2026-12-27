FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /bin/task-server ./cmd/task-server

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=build /bin/task-server /bin/task-server
EXPOSE 8080
ENTRYPOINT ["/bin/task-server"]
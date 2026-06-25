FROM golang:1.22-alpine AS build

WORKDIR /app
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/users-service .

FROM alpine:3.20

RUN adduser -D appuser
USER appuser

COPY --from=build /bin/users-service /users-service
EXPOSE 8081

ENTRYPOINT ["/users-service"]

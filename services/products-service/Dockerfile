FROM golang:1.22-alpine AS build

WORKDIR /app
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/products-service .

FROM alpine:3.20

RUN adduser -D appuser
USER appuser

COPY --from=build /bin/products-service /products-service
EXPOSE 8082

ENTRYPOINT ["/products-service"]

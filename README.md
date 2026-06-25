# Sistema de Gestion de E-commerce con Microservicios

Ejemplo simplificado con 3 microservicios en Go, comunicados por REST y ejecutados con Docker Compose.

## Arquitectura

- `users-service`: gestiona perfiles de usuario y guarda datos en PostgreSQL.
- `products-service`: gestiona catalogo e inventario y guarda datos en MongoDB.
- `orders-service`: orquesta pedidos consultando usuarios y productos, y reserva stock.

## Puertos

- Usuarios: `http://localhost:8081`
- Productos: `http://localhost:8082`
- Pedidos: `http://localhost:8083`
- PostgreSQL: `localhost:5433`
- MongoDB: `localhost:27017`

## Requisitos

- Docker
- Docker Compose

## Ejecutar

```bash
cp .env.example .env
docker compose up --build
```

Tambien puedes usar:

```bash
make up
```

## Probar el flujo

Crear usuario:

```bash
curl -X POST http://localhost:8081/users \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"Mateo\",\"email\":\"mateo@example.com\"}"
```

Crear producto:

```bash
curl -X POST http://localhost:8082/products \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"Teclado mecanico\",\"description\":\"Switches azules\",\"price\":79.99,\"stock\":10}"
```

Crear pedido:

```bash
curl -X POST http://localhost:8083/orders \
  -H "Content-Type: application/json" \
  -d "{\"user_id\":1,\"items\":[{\"product_id\":\"ID_DEL_PRODUCTO\",\"quantity\":2}]}"
```

Listar pedidos:

```bash
curl http://localhost:8083/orders
```

## Endpoints principales

### Usuarios

- `GET /health`
- `POST /users`
- `GET /users`
- `GET /users/{id}`

### Productos

- `GET /health`
- `POST /products`
- `GET /products`
- `GET /products/{id}`
- `POST /products/{id}/reserve`

### Pedidos

- `GET /health`
- `POST /orders`
- `GET /orders`
- `GET /orders/{id}`

## Detener

```bash
docker compose down
```

Para eliminar tambien los volumenes:

```bash
docker compose down -v
```

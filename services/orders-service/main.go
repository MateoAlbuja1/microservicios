package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type User struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type Product struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Price       float64 `json:"price"`
	Stock       int     `json:"stock"`
}

type OrderItemRequest struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
}

type CreateOrderRequest struct {
	UserID int64              `json:"user_id"`
	Items  []OrderItemRequest `json:"items"`
}

type OrderItem struct {
	ProductID   string  `json:"product_id"`
	ProductName string  `json:"product_name"`
	Quantity    int     `json:"quantity"`
	UnitPrice   float64 `json:"unit_price"`
	Subtotal    float64 `json:"subtotal"`
}

type Order struct {
	ID        int64       `json:"id"`
	User      User        `json:"user"`
	Items     []OrderItem `json:"items"`
	Total     float64     `json:"total"`
	Status    string      `json:"status"`
	CreatedAt time.Time   `json:"created_at"`
}

type reserveRequest struct {
	Quantity int `json:"quantity"`
}

type apiError struct {
	StatusCode int
	Message    string
}

func (e apiError) Error() string {
	return e.Message
}

var (
	usersServiceURL    string
	productsServiceURL string
	httpClient         = &http.Client{Timeout: 5 * time.Second}
	ordersMu           sync.RWMutex
	orders                   = map[int64]Order{}
	nextOrderID        int64 = 1
)

func main() {
	usersServiceURL = strings.TrimRight(env("USERS_SERVICE_URL", "http://localhost:8081"), "/")
	productsServiceURL = strings.TrimRight(env("PRODUCTS_SERVICE_URL", "http://localhost:8082"), "/")

	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/orders", ordersHandler)
	mux.HandleFunc("/orders/", orderByIDHandler)

	port := env("HTTP_PORT", "8083")
	log.Printf("orders-service listening on :%s", port)
	if err := http.ListenAndServe(":"+port, logRequest(mux)); err != nil {
		log.Fatal(err)
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "orders"})
}

func ordersHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		listOrders(w, r)
	case http.MethodPost:
		createOrder(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func orderByIDHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	id, err := idFromPath(r.URL.Path, "/orders/")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ordersMu.RLock()
	order, ok := orders[id]
	ordersMu.RUnlock()
	if !ok {
		writeError(w, http.StatusNotFound, "order not found")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func listOrders(w http.ResponseWriter, r *http.Request) {
	ordersMu.RLock()
	result := make([]Order, 0, len(orders))
	for _, order := range orders {
		result = append(result, order)
	}
	ordersMu.RUnlock()

	writeJSON(w, http.StatusOK, result)
}

func createOrder(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	var request CreateOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if request.UserID <= 0 || len(request.Items) == 0 {
		writeError(w, http.StatusBadRequest, "user_id and at least one item are required")
		return
	}

	user, err := getUser(request.UserID)
	if err != nil {
		writeUpstreamError(w, err, "could not validate user")
		return
	}

	orderItems := make([]OrderItem, 0, len(request.Items))
	var total float64
	for _, item := range request.Items {
		if item.Quantity <= 0 || strings.TrimSpace(item.ProductID) == "" {
			writeError(w, http.StatusBadRequest, "each item needs product_id and quantity greater than zero")
			return
		}

		product, err := getProduct(item.ProductID)
		if err != nil {
			writeUpstreamError(w, err, "could not validate product")
			return
		}
		if product.Stock < item.Quantity {
			writeError(w, http.StatusConflict, fmt.Sprintf("not enough stock for product %s", item.ProductID))
			return
		}

		if err := reserveProduct(item.ProductID, item.Quantity); err != nil {
			writeUpstreamError(w, err, "could not reserve product")
			return
		}

		subtotal := product.Price * float64(item.Quantity)
		total += subtotal
		orderItems = append(orderItems, OrderItem{
			ProductID:   product.ID,
			ProductName: product.Name,
			Quantity:    item.Quantity,
			UnitPrice:   product.Price,
			Subtotal:    subtotal,
		})
	}

	ordersMu.Lock()
	id := nextOrderID
	nextOrderID++
	order := Order{
		ID:        id,
		User:      user,
		Items:     orderItems,
		Total:     total,
		Status:    "confirmed",
		CreatedAt: time.Now().UTC(),
	}
	orders[id] = order
	ordersMu.Unlock()

	writeJSON(w, http.StatusCreated, order)
}

func getUser(id int64) (User, error) {
	var user User
	err := getJSON(fmt.Sprintf("%s/users/%d", usersServiceURL, id), &user)
	return user, err
}

func getProduct(id string) (Product, error) {
	var product Product
	err := getJSON(fmt.Sprintf("%s/products/%s", productsServiceURL, id), &product)
	return product, err
}

func reserveProduct(id string, quantity int) error {
	body, err := json.Marshal(reserveRequest{Quantity: quantity})
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/products/%s/reserve", productsServiceURL, id)
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return apiError{StatusCode: response.StatusCode, Message: "product reservation failed"}
	}
	return nil
}

func getJSON(url string, target any) error {
	response, err := httpClient.Get(url)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return apiError{StatusCode: response.StatusCode, Message: "upstream request failed"}
	}
	return json.NewDecoder(response.Body).Decode(target)
}

func writeUpstreamError(w http.ResponseWriter, err error, fallback string) {
	var upstream apiError
	if errors.As(err, &upstream) {
		if upstream.StatusCode == http.StatusNotFound {
			writeError(w, http.StatusNotFound, fallback)
			return
		}
		if upstream.StatusCode == http.StatusConflict {
			writeError(w, http.StatusConflict, fallback)
			return
		}
	}
	writeError(w, http.StatusBadGateway, fallback)
}

func idFromPath(path string, prefix string) (int64, error) {
	value := strings.TrimPrefix(path, prefix)
	if value == "" || strings.Contains(value, "/") {
		return 0, errors.New("invalid id")
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func env(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

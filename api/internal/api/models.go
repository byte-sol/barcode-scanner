package api

import "encoding/json"

// The request and response bodies the API speaks. Field names are camelCase in
// JSON and match the spec.

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type userJSON struct {
	ID          string  `json:"id"`
	FullName    string  `json:"fullName"`
	Username    string  `json:"username"`
	Role        string  `json:"role"`
	CompanyKey  string  `json:"companyKey,omitempty"`
	CompanyName string  `json:"companyName,omitempty"`
	IsActive    bool    `json:"isActive"`
	LastLoginAt *string `json:"lastLoginAt,omitempty"`
}

type loginResponse struct {
	Token     string   `json:"token"`
	ExpiresAt string   `json:"expiresAt"`
	User      userJSON `json:"user"`
}

// customerJSON is who the order is for. The address is three lines of at most
// 125 characters each: line 1 is required, lines 2 and 3 are optional.
type customerJSON struct {
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Address1 string `json:"address1"`
	Address2 string `json:"address2"`
	Address3 string `json:"address3"`
}

type itemInput struct {
	Barcode  string      `json:"barcode"`
	Quantity json.Number `json:"quantity"`
	Rate     json.Number `json:"rate"`
}

type createOrderRequest struct {
	ClientRef string       `json:"clientRef"`
	Customer  customerJSON `json:"customer"`
	Items     []itemInput  `json:"items"`
}

type updateOrderRequest struct {
	Customer customerJSON `json:"customer"`
	Items    []itemInput  `json:"items"`
}

type billRequest struct {
	BillNumber string      `json:"billNumber"`
	BillAmount json.Number `json:"billAmount"`
}

type totalsJSON struct {
	ItemCount     int    `json:"itemCount"`
	TotalQuantity int    `json:"totalQuantity"`
	TotalValue    string `json:"totalValue"`
}

type itemJSON struct {
	ID       string `json:"id"`
	Barcode  string `json:"barcode"`
	Quantity int    `json:"quantity"`
	Rate     string `json:"rate"`
	Value    string `json:"value"`
}

type billJSON struct {
	Status string  `json:"status"`
	Number *string `json:"number"`
	Amount *string `json:"amount"`
}

type creatorJSON struct {
	ID       string `json:"id"`
	FullName string `json:"fullName"`
}

type orderDetailJSON struct {
	ID          string       `json:"id"`
	OrderNumber int64        `json:"orderNumber"`
	ClientRef   string       `json:"clientRef"`
	Customer    customerJSON `json:"customer"`
	Bill        billJSON     `json:"bill"`
	Items       []itemJSON   `json:"items"`
	Totals      totalsJSON   `json:"totals"`
	CreatedBy   *creatorJSON `json:"createdBy"`
	CreatedAt   string       `json:"createdAt"`
	UpdatedAt   string       `json:"updatedAt"`
}

type orderRowJSON struct {
	ID            string       `json:"id"`
	OrderNumber   int64        `json:"orderNumber"`
	CustomerName  string       `json:"customerName"`
	BillStatus    string       `json:"billStatus"`
	BillNumber    *string      `json:"billNumber"`
	BillAmount    *string      `json:"billAmount"`
	ItemCount     int          `json:"itemCount"`
	TotalQuantity int          `json:"totalQuantity"`
	TotalValue    string       `json:"totalValue"`
	CreatedBy     *creatorJSON `json:"createdBy,omitempty"`
	CreatedAt     string       `json:"createdAt"`
	UpdatedAt     string       `json:"updatedAt"`
}

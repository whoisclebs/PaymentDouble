package pagbank

type Amount struct {
	Value    int    `json:"value"`
	Currency string `json:"currency,omitempty"`
}

type Holder struct {
	Name string `json:"name,omitempty"`
}

type Card struct {
	Number       string `json:"number,omitempty"`
	ExpMonth     string `json:"exp_month,omitempty"`
	ExpYear      string `json:"exp_year,omitempty"`
	SecurityCode string `json:"security_code,omitempty"`
	Holder       Holder `json:"holder,omitempty"`
	Store        bool   `json:"store,omitempty"`
}

type PaymentMethod struct {
	Type           string `json:"type"`
	Installments   int    `json:"installments"`
	Capture        bool   `json:"capture"`
	SoftDescriptor string `json:"soft_descriptor,omitempty"`
	Card           Card   `json:"card,omitempty"`
}

type Charge struct {
	Id              string           `json:"id,omitempty"`
	ReferenceId     string           `json:"reference_id,omitempty"`
	Status          string           `json:"status,omitempty"`
	CreatedAt       string           `json:"created_at,omitempty"`
	Amount          Amount           `json:"amount"`
	PaymentMethod   PaymentMethod    `json:"payment_method"`
	PaymentResponse *PaymentResponse `json:"payment_response,omitempty"`
}

type PaymentResponse struct {
	Code      string `json:"code,omitempty"`
	Message   string `json:"message,omitempty"`
	Reference string `json:"reference,omitempty"`
}

type OrderRequest struct {
	ReferenceId string   `json:"reference_id,omitempty"`
	Charges     []Charge `json:"charges"`
}

type OrderResponse struct {
	Id          string   `json:"id"`
	ReferenceId string   `json:"reference_id,omitempty"`
	CreatedAt   string   `json:"created_at"`
	Charges     []Charge `json:"charges"`
}

type CaptureRequest struct {
	Amount Amount `json:"amount"`
}

type RefundRequest struct {
	Amount Amount `json:"amount"`
}

type ErrorMessage struct {
	Description string `json:"description"`
}

type ErrorResponse struct {
	ErrorMessages []ErrorMessage `json:"error_messages"`
}

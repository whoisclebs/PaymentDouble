package rede

type TokenRequest struct {
	GrantType string `json:"grant_type"`
}

type TokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	Scope       string `json:"scope"`
}

type TransactionRequest struct {
	Capture         bool   `json:"capture"`
	Kind            string `json:"kind"`
	Reference       string `json:"reference"`
	Amount          int    `json:"amount"`
	Installments    int    `json:"installments"`
	CardholderName  string `json:"cardholderName"`
	CardNumber      string `json:"cardNumber"`
	ExpirationMonth string `json:"expirationMonth"`
	ExpirationYear  string `json:"expirationYear"`
	SecurityCode    string `json:"securityCode"`
	SoftDescriptor  string `json:"softDescriptor"`
}

type TransactionResponse struct {
	ReturnCode        string `json:"returnCode"`
	ReturnMessage     string `json:"returnMessage"`
	Tid               string `json:"tid"`
	Nsu               string `json:"nsu"`
	AuthorizationCode string `json:"authorizationCode"`
	DateTime          string `json:"dateTime"`
	Amount            int    `json:"amount"`
	Installments      int    `json:"installments"`
	Status            string `json:"status"`
	Reference         string `json:"reference"`
}

type RefundRequest struct {
	Amount int `json:"amount"`
}

type RefundResponse struct {
	ReturnCode    string `json:"returnCode"`
	ReturnMessage string `json:"returnMessage"`
	RefundId      string `json:"refundId"`
	Tid           string `json:"tid"`
	Amount        int    `json:"amount"`
	Date          string `json:"date"`
	Status        string `json:"status"`
}

type WebhookPayload struct {
	Event     string `json:"event"`
	Tid       string `json:"tid"`
	Reference string `json:"reference,omitempty"`
	Status    string `json:"status"`
	Amount    int    `json:"amount"`
	DateTime  string `json:"dateTime"`
}

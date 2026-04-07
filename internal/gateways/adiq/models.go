package adiq

type TokenRequest struct {
	CardNumber string `json:"cardNumber"`
}

type TokenResponse struct {
	NumberToken string `json:"numberToken"`
}

type PaymentRequest struct {
	Payment struct {
		TransactionType string `json:"transactionType"`
		Amount          int    `json:"amount"`
		CurrencyCode    string `json:"currencyCode"`
		ProductType     string `json:"productType"`
		Installments    int    `json:"installments"`
		CaptureType     string `json:"captureType"`
	} `json:"payment"`

	CardInfo struct {
		NumberToken     string `json:"numberToken"`
		CardNumber      string `json:"cardNumber,omitempty"` // For testing without token
		CardholderName  string `json:"cardholderName"`
		SecurityCode    string `json:"securityCode"`
		Brand           string `json:"brand"`
		ExpirationMonth string `json:"expirationMonth"`
		ExpirationYear  string `json:"expirationYear"`
	} `json:"cardInfo"`
}

type PaymentAuthorization struct {
	ReturnCode        string `json:"returnCode"`
	Description       string `json:"description"`
	PaymentId         string `json:"paymentId"`
	AuthorizationCode string `json:"authorizationCode"`
	Amount            int    `json:"amount"`
}

type PaymentResponse struct {
	PaymentAuthorization PaymentAuthorization `json:"paymentAuthorization,omitempty"`
}

// Errors from Adiq comes in an array for 400 responses
type ErrorItem struct {
	Tag                string `json:"tag"`
	Description        string `json:"description"`
	MerchantAdviceCode string `json:"merchantAdviceCode,omitempty"`
	Brand              string `json:"brand,omitempty"`
}

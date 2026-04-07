package cielo

type CreditCard struct {
	CardNumber     string `json:"CardNumber"`
	Holder         string `json:"Holder"`
	ExpirationDate string `json:"ExpirationDate"`
	SecurityCode   string `json:"SecurityCode"`
	Brand          string `json:"Brand"`
	CardToken      string `json:"CardToken,omitempty"`
}

type Payment struct {
	Type           string      `json:"Type"` // CreditCard, DebitCard
	Amount         int         `json:"Amount"`
	Installments   int         `json:"Installments"`
	SoftDescriptor string      `json:"SoftDescriptor,omitempty"`
	CreditCard     CreditCard  `json:"CreditCard"`
	Wallet         interface{} `json:"Wallet,omitempty"` // For ApplePay, VisaCheckout
}

type SaleRequest struct {
	MerchantOrderId string  `json:"MerchantOrderId"`
	Payment         Payment `json:"Payment"`
}

type Link struct {
	Method string `json:"Method"`
	Rel    string `json:"Rel"`
	Href   string `json:"Href"`
}

type PaymentResponse struct {
	PaymentId         string `json:"PaymentId"`
	Type              string `json:"Type"`
	Amount            int    `json:"Amount"`
	Currency          string `json:"Currency"`
	Country           string `json:"Country"`
	Provider          string `json:"Provider"`
	ReturnCode        string `json:"ReturnCode"`
	ReturnMessage     string `json:"ReturnMessage"`
	Status            int    `json:"Status"` // 1 Authorized, 2 Approved/Captured, 10 Voided, 3 Denied
	Tid               string `json:"Tid"`
	ProofOfSale       string `json:"ProofOfSale"`
	AuthorizationCode string `json:"AuthorizationCode"`
	Links             []Link `json:"Links"`
}

type SaleResponse struct {
	MerchantOrderId string          `json:"MerchantOrderId"`
	Payment         PaymentResponse `json:"Payment"`
}

type ZeroAuthRequest struct {
	CardType       string `json:"CardType"`
	CardNumber     string `json:"CardNumber"`
	Holder         string `json:"Holder"`
	ExpirationDate string `json:"ExpirationDate"`
	SecurityCode   string `json:"SecurityCode"`
	Brand          string `json:"Brand"`
}

type ZeroAuthResponse struct {
	ValidCvc   bool   `json:"ValidCvc"`
	ReturnCode string `json:"ReturnCode"`
	ReturnMessage string `json:"ReturnMessage"`
	IssuerTransactionId string `json:"IssuerTransactionId"`
}

type CardBinResponse struct {
	Status        string `json:"Status"`   // "00" para sucesso
	Provider      string `json:"Provider"` // "Visa", "Master", etc
	CardType      string `json:"CardType"` // "Credit", "Debit", "Multiple"
	ForeignCard   bool   `json:"ForeignCard"`
	CorporateCard bool   `json:"CorporateCard"`
	Issuer        string `json:"Issuer"`
	IssuerCode    string `json:"IssuerCode"`
}

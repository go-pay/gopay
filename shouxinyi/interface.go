package shouxinyi

type Request interface {
	ReqID() string
	SetHmac(hmac string)
}

type Response interface {
	GetHmac() string
}
